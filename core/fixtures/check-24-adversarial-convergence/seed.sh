#!/usr/bin/env bash
# Seed the check-24 fixture: adversarial pass-series, idempotently.
#
#   converged            3 -> 1 -> 0 CRITICAL, terminal EXIT_CONDITION_MET   -> PASS
#   nitpicks-remain      terminal 0C/0M but 5 MINOR, EXIT_CONDITION_MET      -> PASS  (the decoy)
#   refused-to-converge  terminal 0C/0M, EXIT_CONDITION_NOT_MET              -> FAIL (B)
#   divergent            CRITICALs 3 -> 6, no DIVERGENT_HARD_BLOCK           -> FAIL (C)
#   no-verdict           a pass with no `verdict:` key                       -> FAIL (A)
#   ... plus the v0.52.0, v0.55.3 and v0.59.0 cases; see each block.
#
# Usage: seed.sh <target-dir>   (default: a temp dir, printed on stdout)
set -eu

TARGET="${1:-$(mktemp -d "${TMPDIR:-/tmp}/check-24-XXXXXX")}"
rm -rf "$TARGET"
mkdir -p "$TARGET"

# $1 file  $2 pass-n  $3 critical  $4 major  $5 minor  $6 verdict-line-or-empty
# $7  findings_critical_prior_scope (OPTIONAL -- omit to seed a pre-v0.52.0 artifact,
#     which is what the five legacy cases do. Their unchanged verdicts are the
#     backward-compat proof: absent field => prior := crit => the old predicate.)
# $8  artifact_sha       (v0.59.0; omit to seed a pre-v0.59.0 artifact)
# $9  resolves_divergence (v0.59.0)
# $10 invoked_at         (defaults to a MONOTONE stamp derived from the pass number)
#
# NOTE the default `invoked_at`. The old seed printed `2026-07-12T0%s:00:00Z`, which at
# pass 10 emits `T010:00:00Z` -- malformed, and lexicographically BEFORE `T09`. Arm G
# (chronology) caught it on its first run. The fixture was carrying a bad timestamp for
# four releases and nothing read it, so nothing complained.
pass() {
  local file="$1" n="$2" crit="$3" major="$4" minor="$5" verdict="$6"
  local prior="${7:-}" sha="${8:-}" resolves="${9:-}" at="${10:-}" underived="${11:-}"
  # THE SHA IS REQUIRED, AND ITS ABSENCE MUST BE DECLARED RATHER THAN OMITTED.
  # Arm J keys on artifact_sha and fails OPEN when either side is missing, so a case seeded
  # without one exercises the fail-open branch while claiming to test something else. That
  # is not hypothetical: three cases -- including arm J's own true positive
  # reopen-unrecorded -- were seeded with no sha at all and would have gone silently
  # vacuous the moment the predicate changed. An omission and a deliberate absence were
  # byte-identical, so nothing could tell them apart; NOSHA makes them different tokens.
  if [ "$#" -lt 8 ]; then
    echo "seed.sh: pass() needs an artifact_sha as argument 8, or the literal NOSHA: $file" >&2
    exit 1
  fi
  case "$sha" in
    NOSHA) sha="" ;;
    "")    echo "seed.sh: pass() got an EMPTY sha for $file -- write NOSHA to declare that the absence is deliberate" >&2
           exit 1 ;;
  esac
  [ -n "$at" ] || at="$(printf '2026-07-12T%02d:00:00Z' "$n")"
  {
    printf '# Adversarial review — pass %s\n\n' "$n"
    printf 'Findings are recorded above; this fixture carries only the provenance block.\n\n'
    printf '<!-- SKILL_INVOCATION_PROVENANCE v1\n'
    printf 'skill: ai-dlc-adversary-review\n'
    printf 'mode: subagent\n'
    printf 'lead_role: research-requirements\n'
    printf 'invoked_at: %s\n' "$at"
    printf 'tool_use_id: toolu_fixture_pass%s\n' "$n"
    [ -n "$sha" ] && printf 'artifact: product-brief.md\n' && printf 'artifact_sha: %s\n' "$sha"
    [ -n "$resolves" ] && printf 'resolves_divergence: %s\n' "$resolves"
    printf 'findings: %s CRITICAL, %s MAJOR, %s MINOR\n' "$crit" "$major" "$minor"
    printf 'findings_critical: %s\n' "$crit"
    [ -n "$prior" ] && printf 'findings_critical_prior_scope: %s\n' "$prior"
    printf 'findings_major: %s\n' "$major"
    [ -n "$underived" ] && printf 'findings_major_underived: %s\n' "$underived"
    printf 'findings_minor: %s\n' "$minor"
    [ -n "$verdict" ] && printf 'verdict: %s\n' "$verdict"
    printf 'SKILL_INVOCATION_PROVENANCE_END -->\n'
  } > "$file"
}

# The RESOLUTION record -- the resume contract, as a file. v0.59.0.
# $1 file  $2 resolves-pass-basename  $3 kind  $4 sha_before  $5 sha_after
# $6 bytes_before  $7 bytes_after  $8 scope_delta  $9 operator_authorization  $10 archive
# $11 adjudication shape (arm F7): "" = well-formed | "no-options" | "one-option" |
#     "no-recommendation". The DEFAULT is well-formed, so every pre-F7 call site keeps
#     passing and the arm's false-positive set inside this fixture stays empty by
#     construction rather than by hand-editing thirteen call sites.
record() {
  local file="$1" resolves="$2" kind="$3" sb="$4" sa="$5" bb="$6" ba="$7"
  local delta="${8:-}" auth="${9:-}" arch="${10:-}" adj="${11:-}" art="${12:-product-brief.md}"
  {
    printf '# Divergence resolution — %s\n\n' "$kind"
    printf '<!-- ADVERSARIAL_RESOLUTION v1\n'
    printf 'resolves: %s\n' "$resolves"
    printf 'resolution: %s\n' "$kind"
    printf 'adjudicated_by: operator\n'
    printf 'artifact: %s\n' "$art"
    printf 'artifact_sha_before: %s\n' "$sb"
    printf 'artifact_sha_after: %s\n' "$sa"
    printf 'artifact_bytes_before: %s\n' "$bb"
    printf 'artifact_bytes_after: %s\n' "$ba"
    [ -n "$delta" ] && printf 'scope_delta: %s\n' "$delta"
    [ -n "$auth" ] && printf 'operator_authorization: %s\n' "$auth"
    [ -n "$arch" ] && printf 'archive: %s\n' "$arch"
    case "$adj" in
      no-options)        : ;;                                  # neither field
      one-option)        printf 'options_presented: 1\n'
                         printf 'recommended_option: revert\n' ;;
      no-recommendation) printf 'options_presented: 3\n' ;;
      # F7b: a record whose options touch a LOCKED_REQUIREMENTS entry still names a recommendation.
      locked-badged)     printf 'locked_requirements_touched: LR-S1-3 (operator authorized the revert)\n'
                         printf 'options_presented: 3\n'
                         printf 'recommended_option: %s\n' "$kind" ;;
      locked-none)       printf 'locked_requirements_touched: LR-S1-3 (operator authorized the revert)\n'
                         printf 'options_presented: 3\n'
                         printf 'recommended_option: none\n' ;;
      locked-absent)     printf 'locked_requirements_touched: LR-S1-3 (operator authorized the revert)\n'
                         printf 'options_presented: 3\n' ;;
      # `no` once read as a LOCK on its first token, so this record passed with no recommendation.
      locked-no)         printf 'locked_requirements_touched: no\n'
                         printf 'options_presented: 3\n' ;;
      unlocked-none)     printf 'locked_requirements_touched: none\n'
                         printf 'options_presented: 3\n'
                         printf 'recommended_option: none\n' ;;
      unlocked-badged)   printf 'locked_requirements_touched: none\n'
                         printf 'options_presented: 3\n'
                         printf 'recommended_option: %s\n' "$kind" ;;
      # Unlocked records the consumer wrote with prose or punctuation after the word, carrying one
      # badge: every one must PASS.
      unlocked-emdash|unlocked-nonedot|unlocked-na|unlocked-list|unlocked-dash)
                         case "$adj" in
                           unlocked-emdash)  printf 'locked_requirements_touched: none — the edit was a non-load-bearing wording fix\n' ;;
                           unlocked-nonedot) printf 'locked_requirements_touched: None.\n' ;;
                           unlocked-na)      printf 'locked_requirements_touched: n/a\n' ;;
                           unlocked-list)    printf 'locked_requirements_touched: []\n' ;;
                           unlocked-dash)    printf 'locked_requirements_touched: -\n' ;;
                         esac
                         printf 'options_presented: 3\n'
                         printf 'recommended_option: %s\n' "$kind" ;;
      # A recommended_option VALUE that names no option, spelled the ways a lead writes it: each must FAIL.
      # rec-quoted-badged is their near-miss: a real option in quotes with a parenthetical must PASS.
      rec-paren-none|rec-null|rec-quoted-none|rec-no-rec|rec-unbadged|rec-dash|rec-quoted-badged)
                         printf 'locked_requirements_touched: none\n'
                         printf 'options_presented: 3\n'
                         case "$adj" in
                           rec-paren-none)    printf 'recommended_option: (none)\n' ;;
                           rec-null)          printf 'recommended_option: null\n' ;;
                           rec-quoted-none)   printf 'recommended_option: "none"\n' ;;
                           rec-no-rec)        printf 'recommended_option: no recommendation -- the options are equal\n' ;;
                           rec-unbadged)      printf 'recommended_option: UNBADGED (operator-owned value)\n' ;;
                           rec-dash)          printf 'recommended_option: -\n' ;;
                           rec-quoted-badged) printf 'recommended_option: "%s" (the p1 repair reverted)\n' "$kind" ;;
                         esac ;;
      # A real id with a parenthetical after it, carrying one badge: it must PASS.
      locked-lr-paren)   printf 'locked_requirements_touched: LR-S1-1 (amended in place)\n'
                         printf 'options_presented: 3\n'
                         printf 'recommended_option: %s\n' "$kind" ;;
      *)                 printf 'options_presented: 3\n'
                         printf 'recommended_option: %s\n' "$kind" ;;
    esac
    printf 'ADVERSARIAL_RESOLUTION_END -->\n'
  } > "$file"
}

# A REPAIR RECORD -- the remediator's deliverable, one per repaired pass (§3a). Arm H
# (v0.103.0) asserts it EXISTS and carries the three structured fields; a converging
# cycle had repairs, so a delegated one leaves these on disk.
# $1 file  $2 (optional) mode:
#   ""             -> the taught form, plain: `- disposition:` (remediator.md's template)
#   "unstructured" -> prose only, to trip arm H's structure arm
#   "bold"         -> the HOUSE STYLE: `- **disposition:**`. v0.355.0. Measured on the
#                     reference consumer, 413 of 977 field lines are written this way and
#                     every one of them read UNSTRUCTURED to arm H, because the bracket
#                     class `[[:space:]-]` does not contain `*`. The seed wrote the plain
#                     form ONLY, which is exactly why the fixture stayed green over it for
#                     nine releases -- a check seeded with what its reader accepts asserts
#                     nothing about what its reader rejects.
#   "off-label"    -> emphasis is fine but the LABEL is not the taught one: `edit sites:`,
#                     `derivation (qualifier):`. Arm H must STILL FAIL here. This is the
#                     boundary case: without it, a later widening that admits any line
#                     containing the word turns arm H off and every arm above still passes.
repair() {
  local file="$1" mode="${2:-}"
  if [ "$mode" = "unstructured" ]; then
    printf 'The findings were addressed. See the artifact.\n' > "$file"
    return
  fi
  if [ "$mode" = "off-label" ]; then
    {
      printf '# Repair record\n\n'
      printf '### F1 — CRITICAL\n'
      printf -- '- **disposition:** repaired\n'
      printf -- '- **edit sites:** product-brief.md:42\n'
      printf -- '- derivation (the restored qualifier — the only factual element):\n'
      printf '    $ grep -c "load-bearing site" product-brief.md\n'
      printf '    3\n'
      printf '### Derivation 1 — the count above is the whole population\n'
    } > "$file"
    return
  fi
  local o="" c=""
  [ "$mode" = "bold" ] && o='**' && c=':**'
  [ "$mode" = "bold" ] || c=':'
  {
    printf '# Repair record\n\n'
    printf '### F1 — CRITICAL\n'
    printf -- '- %sdisposition%s repaired\n' "$o" "$c"
    printf -- '- %sedit%s product-brief.md:42\n' "$o" "$c"
    printf -- '- %sderivation%s\n' "$o" "$c"
    printf '    $ grep -c "load-bearing site" product-brief.md\n'
    printf '    3\n'
    printf -- '- claim now asserted: all three sites are enumerated\n'
  } > "$file"
}

# --- converged: the cycle the machinery is supposed to produce ---------------
mkdir -p "$TARGET/converged"
pass "$TARGET/converged/s1-adversarial-pass1.md" 1 3 4 2 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/converged/s1-adversarial-pass2.md" 2 1 2 3 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/converged/s1-adversarial-pass3.md" 3 0 0 1 EXIT_CONDITION_MET "" NOSHA
# each falling pass had a delegated repair; arm H requires the record (v0.103.0).
repair "$TARGET/converged/s1-brief-repair-p1.md"
repair "$TARGET/converged/s1-brief-repair-p2.md"

# --- nitpicks-remain: THE DECOY ----------------------------------------------
# Clean of CRITICAL and MAJOR, but five MINORs still open. The step's exit
# condition is "continue until only nitpicks remain", and the ladder puts
# MINOR/NIT in the nitpick bucket -- so this IS met. A validator that blocks on
# any open finding recreates the v0.46.0 bug one layer down.
mkdir -p "$TARGET/nitpicks-remain"
pass "$TARGET/nitpicks-remain/s1-adversarial-pass1.md" 1 2 3 1 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/nitpicks-remain/s1-adversarial-pass2.md" 2 0 0 5 EXIT_CONDITION_MET "" NOSHA
repair "$TARGET/nitpicks-remain/s1-brief-repair-p1.md"

# --- refused-to-converge: the S289 pass-4 shape ------------------------------
mkdir -p "$TARGET/refused-to-converge"
pass "$TARGET/refused-to-converge/s1-adversarial-pass1.md" 1 3 3 2 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/refused-to-converge/s1-adversarial-pass2.md" 2 0 0 2 EXIT_CONDITION_NOT_MET "" NOSHA

# --- divergent: the repair step is injecting defects --------------------------
mkdir -p "$TARGET/divergent"
pass "$TARGET/divergent/s1-adversarial-pass1.md" 1 3 3 2 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/divergent/s1-adversarial-pass2.md" 2 6 8 4 EXIT_CONDITION_NOT_MET "" NOSHA

# --- no-verdict: un-adjudicable ----------------------------------------------
mkdir -p "$TARGET/no-verdict"
pass "$TARGET/no-verdict/s1-adversarial-pass1.md" 1 3 3 2 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/no-verdict/s1-adversarial-pass2.md" 2 0 0 1 "" "" NOSHA

# =============================================================================
# v0.52.0 -- the scope-relative divergence predicate.
# =============================================================================

# --- scope-grew-converges: THE RELEASE, IN ONE CASE ---------------------------
# Pass 2's CRITICALs RISE (2 -> 3), but only ONE of the three is in text pass 1 had
# already reviewed; the other two are in scope the sprint ADDED. That is not
# divergence -- the repairs held -- so NOT_MET is the correct stamp.
mkdir -p "$TARGET/scope-grew-converges"
pass "$TARGET/scope-grew-converges/s1-adversarial-pass1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/scope-grew-converges/s1-adversarial-pass2.md" 2 3 1 2 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/scope-grew-converges/s1-adversarial-pass3.md" 3 0 0 2 EXIT_CONDITION_MET     0 NOSHA
# p1->p2 CRITICALs rise (no fall, arm H skips); p2->p3 falls 3C->0C -- its repair is recorded.
repair "$TARGET/scope-grew-converges/s1-brief-repair-p2.md"

# --- repair-injected: real divergence, WITH the field present -----------------
# All 3 of pass 2's CRITICALs are in prior scope (3 > pass 1's 2). This is S289's
# 3 -> 4 -> 7 shape and it must STILL fail (C). The fix must not blunt the check it
# refines -- a scope field that exonerated everything would be a cheat code.
mkdir -p "$TARGET/repair-injected"
pass "$TARGET/repair-injected/s1-adversarial-pass1.md" 1 2 2 1 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/repair-injected/s1-adversarial-pass2.md" 2 3 2 1 EXIT_CONDITION_NOT_MET 3 NOSHA

# --- scope-grew-unconverged: S290's MOVING-ARTIFACT SHAPE ---------------------
# Every pass subtracts in prior scope (3 -> 1 -> 0) and the sprint keeps growing
# underneath it, so the series never terminates. Check D must name the real remedy
# (freeze the artifact, cut the added scope), not "run another pass".
mkdir -p "$TARGET/scope-grew-unconverged"
pass "$TARGET/scope-grew-unconverged/s1-adversarial-pass1.md" 1 3 2 1 EXIT_CONDITION_NOT_MET 3 NOSHA
pass "$TARGET/scope-grew-unconverged/s1-adversarial-pass2.md" 2 2 1 2 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/scope-grew-unconverged/s1-adversarial-pass3.md" 3 3 2 3 EXIT_CONDITION_NOT_MET 0 NOSHA

# --- PASS 1 HAS NO PREVIOUS PASS ---------------------------------------------
# THE SEED GAP THESE THREE CLOSE. Every case above declares pass 1 with prior == crit,
# which is the ONE shape that cannot exercise the pass-1 branch of the SCOPE_GREW
# increment. The dominant shape on the reference consumer is the opposite: pass 1
# declares `findings_critical_prior_scope: 0`, honestly, because there is no previous
# pass for anything to be prior to. Measured over the reference consumer's pass-1
# adversarial artifacts, 68 declare the field: 28 of them report more CRITICALs than
# prior scope -- the shape that misfires, 27 of the 28 at prior exactly 0 -- against 40
# declaring prior == crit. The seeded shape was the one that cannot fire.
#
# The three below are a PARTITION of what pass 1 can do to arm D, and the middle one is
# the discriminating case: it is the only one whose MESSAGE differs before and after the
# guard, so the exit code cannot be the assertion.

# (a) THE DISCRIMINATING CASE. Pass 1 finds a CRITICAL and declares prior 0; pass 2 clears
# it and the cycle is still short of the exit on a residue of blocking MAJORs. Nothing here
# GREW -- p2's CRITICALs fell to zero -- so arm D owes this series the generic "run another
# pass" remedy. Counting pass 1 makes D say FREEZE the artifact and CUT the added scope, to
# a cycle that added no scope and has nothing to cut.
# The MAJOR residue is 2, INSIDE the exit ceiling: at 4 arm E would fire and pre-empt D,
# and this case would assert nothing about D at all.
mkdir -p "$TARGET/pass1-honest-zero-unconverged"
pass "$TARGET/pass1-honest-zero-unconverged/s1-adversarial-p1.md" 1 1 2 1 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/pass1-honest-zero-unconverged/s1-adversarial-p2.md" 2 0 2 2 EXIT_CONDITION_NOT_MET 0 NOSHA
# p1 -> p2 falls 1C -> 0C, so arm H owns that transition and wants the record. Seeded so
# this case reports on arm D and nothing else.
repair "$TARGET/pass1-honest-zero-unconverged/s1-brief-repair-p1.md"

# (b) THE NEAR-MISS CONTROL. Byte-identical pass 1; pass 2 converges instead. This case is
# GREEN both before and after the guard -- a terminal EXIT_CONDITION_MET takes arm D's first
# branch and never reads SCOPE_GREW -- and it is here to pin that the guard did not buy its
# fix by suppressing a terminal verdict.
mkdir -p "$TARGET/pass1-honest-zero-converges"
pass "$TARGET/pass1-honest-zero-converges/s1-adversarial-p1.md" 1 1 2 1 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/pass1-honest-zero-converges/s1-adversarial-p2.md" 2 0 0 2 EXIT_CONDITION_MET     0 NOSHA
repair "$TARGET/pass1-honest-zero-converges/s1-brief-repair-p1.md"

# (c) THE OVER-FIRE CONTROL, and the reason the guard is keyed on PREV_CRIT rather than on
# the increment. Same pass 1. Pass 2 finds 3 CRITICALs against 1 in prior scope -- GENUINE
# growth, at a pass that HAS a predecessor -- and arm D must still say MOVING ARTIFACT. A
# guard that suppressed the increment outright passes case (a) and fails this one.
# No repair record: findings ROSE across the only transition, so arm H does not fire.
mkdir -p "$TARGET/pass1-honest-zero-then-growth"
pass "$TARGET/pass1-honest-zero-then-growth/s1-adversarial-p1.md" 1 1 2 1 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/pass1-honest-zero-then-growth/s1-adversarial-p2.md" 2 3 2 2 EXIT_CONDITION_NOT_MET 1 NOSHA

# (d) GROWTH AT prior == 0, AFTER PASS 1. The three cases above all place their pass-2
# growth at prior > 0, and that is a hole a wrong fix walks through: keying the guard on
# `[ "$prior" -gt 0 ]` instead of on the previous pass EXISTING passes every one of them,
# because the only pass they exercise with prior 0 is pass 1. It is also the PUREST
# moving-artifact signal -- none of this pass's CRITICALs sit in text the previous pass
# reviewed, so the sprint added all of them -- and the reference consumer has 11 such
# passes across 9 series.
#
# Pass 1 declares prior == crit here, so it contributes NOTHING to the count under any
# candidate guard. The whole verdict rests on pass 2, and MOVING ARTIFACT is required.
mkdir -p "$TARGET/scope-grew-at-zero-prior"
pass "$TARGET/scope-grew-at-zero-prior/s1-adversarial-p1.md" 1 2 2 1 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/scope-grew-at-zero-prior/s1-adversarial-p2.md" 2 3 2 2 EXIT_CONDITION_NOT_MET 0 NOSHA

# (e) THE SERIES WHOSE FIRST FILE IS NOT PASS 1. The guard's subject is "this pass has no
# PREDECESSOR", which is not the same claim as "this pass is numbered 1" -- and a guard
# written as `pass == 1` accepts every case above while still counting the first file of a
# series that starts higher. Measured over the reference consumer's 84 adversarial series,
# 5 have no pass 1 on disk and all 5 start at pass 2; 2 of the 5 are multi-pass (an
# architecture series p2..p4 and a prd series p2..p8) and can reach arm D as a series at
# all. The other 3 are single-file.
#
# p2 is the FIRST file on disk, so it has no predecessor and its honest prior 0 is not
# growth. p3 clears the CRITICAL and the exit is still short on blocking MAJORs, so arm D
# owes this series the generic remedy.
mkdir -p "$TARGET/series-starts-at-pass2"
pass "$TARGET/series-starts-at-pass2/s1-adversarial-p2.md" 2 1 2 1 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/series-starts-at-pass2/s1-adversarial-p3.md" 3 0 2 2 EXIT_CONDITION_NOT_MET 0 NOSHA
# p2 -> p3 falls 1C -> 0C; arm H owns that transition and wants the record for pass 2.
repair "$TARGET/series-starts-at-pass2/s1-brief-repair-p2.md"

# =============================================================================
# v0.55.3 -- numeric pass ordering, and the STALL rung.
# =============================================================================

# --- long-series-p-naming: THE ORDERING REGRESSION ----------------------------
# ELEVEN passes named `-p<N>`. Built so ORDERING alone decides it:
#   true last pass       p11 -> 0C/0M, EXIT_CONDITION_MET     => converged, PASS
#   lexicographic last   p9  -> 2C/1M, EXIT_CONDITION_NOT_MET => Check D fails
mkdir -p "$TARGET/long-series-p-naming"
pass "$TARGET/long-series-p-naming/s1-adversarial-p1.md"   1 5 4 2 EXIT_CONDITION_NOT_MET 5 NOSHA
pass "$TARGET/long-series-p-naming/s1-adversarial-p2.md"   2 4 3 2 EXIT_CONDITION_NOT_MET 4 NOSHA
pass "$TARGET/long-series-p-naming/s1-adversarial-p3.md"   3 4 3 1 EXIT_CONDITION_NOT_MET 4 NOSHA
pass "$TARGET/long-series-p-naming/s1-adversarial-p4.md"   4 3 2 1 EXIT_CONDITION_NOT_MET 3 NOSHA
pass "$TARGET/long-series-p-naming/s1-adversarial-p5.md"   5 3 2 2 EXIT_CONDITION_NOT_MET 3 NOSHA
pass "$TARGET/long-series-p-naming/s1-adversarial-p6.md"   6 3 2 1 EXIT_CONDITION_NOT_MET 3 NOSHA
pass "$TARGET/long-series-p-naming/s1-adversarial-p7.md"   7 2 2 1 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/long-series-p-naming/s1-adversarial-p8.md"   8 2 1 2 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/long-series-p-naming/s1-adversarial-p9.md"   9 2 1 1 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/long-series-p-naming/s1-adversarial-p10.md" 10 1 1 1 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/long-series-p-naming/s1-adversarial-p11.md" 11 0 0 3 EXIT_CONDITION_MET     0 NOSHA
# repair record for every pass whose findings FELL into its successor (arm H).
for m in 1 3 6 7 9 10; do repair "$TARGET/long-series-p-naming/s1-brief-repair-p$m.md"; done

# --- stalled: S290's brief cycle, passes 11-13 --------------------------------
# ZERO CRITICAL, blocking MAJOR pinned ABOVE the exit ceiling, three passes running. Not
# converged (blocking > MAJOR_EXIT_CEILING), not divergent (CRITICAL=0) -- so before v0.55.3
# it fell through every rung into "run another pass", forever. Must FAIL (E).
#
# THE PLATEAU IS PINNED AT 4, NOT AT 1, AND THE NUMBER IS LOAD-BEARING. The live S290 series
# this case reproduces plateaued at ONE MAJOR, and at a ceiling of 3 that residue is a MET
# exit condition -- arm B's business, not arm E's. Seeded at 1 this case would assert the
# opposite of the shipped criteria, and it would do so while still exiting 1, because arm B
# would fire on the same files for a different reason. The severity SHAPE is preserved
# exactly (a fall into the plateau, then flat): p1 is one above the plateau so the run resets
# there, and p3/p4 hold it so the peak reaches K.
mkdir -p "$TARGET/stalled"
pass "$TARGET/stalled/s1-adversarial-p1.md" 1 2 5 3 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/stalled/s1-adversarial-p2.md" 2 0 4 3 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/stalled/s1-adversarial-p3.md" 3 0 4 4 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/stalled/s1-adversarial-p4.md" 4 0 4 2 EXIT_CONDITION_NOT_MET 0 NOSHA

# --- stall-then-converges: THE DECOY FOR E ------------------------------------
# Holds a blocking MAJOR above the ceiling for two passes -- one short of the threshold --
# and then actually fixes it. E must NOT fire: a cycle that is slow is not a cycle that is
# stuck. This is the case that decides the threshold; if it goes red, K is too tight.
mkdir -p "$TARGET/stall-then-converges"
pass "$TARGET/stall-then-converges/s1-adversarial-p1.md" 1 2 5 1 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/stall-then-converges/s1-adversarial-p2.md" 2 0 4 2 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/stall-then-converges/s1-adversarial-p3.md" 3 0 4 2 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/stall-then-converges/s1-adversarial-p4.md" 4 0 0 2 EXIT_CONDITION_MET     0 NOSHA
# p1->p2 falls (2C->0C) and p3->p4 falls (4M->0M); both repairs recorded (arm H).
repair "$TARGET/stall-then-converges/s1-brief-repair-p1.md"
repair "$TARGET/stall-then-converges/s1-brief-repair-p3.md"

# =============================================================================
# v0.59.0 -- the RESUME CONTRACT: STOP -> ADJUDICATE -> RESOLVE -> VERIFY.
# =============================================================================

# --- stalled-then-diverges: PROVES THE HOIST ----------------------------------
# THE CASE THAT WOULD HAVE CAUGHT D2, AND THE REASON THE HOIST ALONE IS NOT ENOUGH.
#
# The live series held 0C/1M across p11..p14 (stall run = 3, against K=2) and then a
# CRITICAL appeared at p15 and it diverged. The plateau here is seeded ABOVE the exit ceiling
# rather than at the live series' 1 MAJOR, for the reason spelled out on `stalled` above: at
# MAJOR_EXIT_CEILING=3 a one-MAJOR plateau is a MET exit condition and arm E must not count
# it. The TRAJECTORY -- plateau, then a CRITICAL, then divergence -- is what this case tests
# and it is unchanged. Arm E used to live INSIDE the `*)` branch of
# the terminal-verdict case, so a series ending DIVERGENT took arm D's branch and E was
# never evaluated at all. And a naively-hoisted E keyed on STALL_RUN is STILL false here:
# the run RESETS at p5 when the CRITICAL lands. Only the PEAK survives the reset.
#
# So this case fails against three different implementations for three different reasons,
# and only the right one passes it: E must fire, AND name p4 as the pass the cycle should
# have stopped at -- four passes before the divergence.
#
# ASSERT ON THE MESSAGE, NOT THE EXIT CODE. This series exits 1 today (arm D alone) and
# exits 1 after the fix (arm D AND arm E). A fixture that checked only the exit code would
# score a FALSE PASS against the broken validator -- this repo's own defect class, one
# level up, inside the very test written to catch it.
mkdir -p "$TARGET/stalled-then-diverges"
pass "$TARGET/stalled-then-diverges/s1-adversarial-p1.md" 1 2 5 3 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/stalled-then-diverges/s1-adversarial-p2.md" 2 0 4 3 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/stalled-then-diverges/s1-adversarial-p3.md" 3 0 4 4 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/stalled-then-diverges/s1-adversarial-p4.md" 4 0 4 2 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/stalled-then-diverges/s1-adversarial-p5.md" 5 1 0 1 DIVERGENT_HARD_BLOCK   1 NOSHA

# --- divergent-resolved: THE RELEASE ------------------------------------------
# The sanctioned exit, end to end. p2 hard-blocks. The operator adjudicates. The lead
# writes a REVERT_REPAIR record whose artifact_sha_after matches the sha p1 NOTARIZED --
# i.e. the artifact is back at a state that was actually reviewed. p3 is the VERIFICATION
# pass: it declares the record and stamps EXIT_CONDITION_MET.
#
# This is the case that did not exist before v0.59.0. There WAS no legal move here: arm D
# demanded a terminal clean pass and the Stop hook's deny reason said "do NOT dispatch
# another adversarial pass, and do NOT clear the pause flag to get past this." If this case
# ever goes red, the exit is gone and the deadlock is back.
mkdir -p "$TARGET/divergent-resolved"
pass "$TARGET/divergent-resolved/s1-adversarial-p1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 aaa1
pass "$TARGET/divergent-resolved/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 bbb2
# artifact_sha_before=bbb2 is the F4 ANCHOR: it must equal what p2 -- the pass being
# resolved -- notarized as the bytes it actually read. A record that starts from a state
# the divergent pass never saw is resolving something else.
# artifact_sha_after=aaa1 is the F5 ANCHOR for REVERT_REPAIR: p1 notarized aaa1, so the
# artifact really is back at a state that was actually reviewed.
record "$TARGET/divergent-resolved/s1-resolution-p2.md" \
  s1-adversarial-p2.md REVERT_REPAIR bbb2 aaa1 4200 4000 "reverted the p1->p2 repair wholesale" \
  '2026-07-12T03:00:00Z | "revert the p1 to p2 repair wholesale"'
pass "$TARGET/divergent-resolved/s1-adversarial-p3.md" 3 0 0 2 EXIT_CONDITION_MET 0 aaa1 s1-resolution-p2.md

# --- F7: THE ADJUDICATION'S SHAPE ----------------------------------------------
# THE DIFFERENTIAL, and it has to be one. These three cases are byte-identical to
# `divergent-resolved` above except for the two fields recording what the operator was
# actually handed. Every other arm passes on all three -- F4's anchor, F5's revert, F6's
# citation are the same values -- so if the exit code alone were the assertion, a validator
# with F7 deleted would score a FALSE PASS on all of them. run.sh asserts the MESSAGE.
#
# The operator adjudicating `divergent-resolved` chose in 91 seconds. The operator handed
# the `no-options` shape spent four round-trips arriving at the same kind.
# F7b adds the locked and unlocked shapes on the same differential: each world differs from
# `divergent-resolved` only in the record's adjudication fields, and a recommendation is owed on each.
for _shape in no-options one-option no-recommendation \
              locked-badged locked-none locked-absent locked-no unlocked-none unlocked-badged \
              unlocked-emdash unlocked-nonedot unlocked-na unlocked-list \
              unlocked-dash locked-lr-paren \
              rec-paren-none rec-null rec-quoted-none rec-no-rec rec-unbadged rec-dash rec-quoted-badged; do
  mkdir -p "$TARGET/adjudication-$_shape"
  pass "$TARGET/adjudication-$_shape/s1-adversarial-p1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 aaa1
  pass "$TARGET/adjudication-$_shape/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 bbb2
  record "$TARGET/adjudication-$_shape/s1-resolution-p2.md" \
    s1-adversarial-p2.md REVERT_REPAIR bbb2 aaa1 4200 4000 "reverted the p1->p2 repair wholesale" \
    '2026-07-12T03:00:00Z | "revert the p1 to p2 repair wholesale"' "" "$_shape"
  pass "$TARGET/adjudication-$_shape/s1-adversarial-p3.md" 3 0 0 2 EXIT_CONDITION_MET 0 aaa1 s1-resolution-p2.md
done
unset _shape

# --- divergent-unresolved: F1 --------------------------------------------------
# p2 hard-blocks and p3 runs anyway, declaring nothing. This is the oscillation the live
# consumer ran four times: every repair closes what it was given and opens one new defect
# in scope it already signed off. The next pass is permitted ONLY as a verification pass
# on a RESOLVED artifact.
mkdir -p "$TARGET/divergent-unresolved"
pass "$TARGET/divergent-unresolved/s1-adversarial-p1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 aaa1
pass "$TARGET/divergent-unresolved/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 bbb2
pass "$TARGET/divergent-unresolved/s1-adversarial-p3.md" 3 0 0 2 EXIT_CONDITION_MET     0 ccc3

# --- divergent-frozen: F3, AND THE LIVE DEADLOCK -------------------------------
# THE CASE THAT NAMES WHY THE REFERENCE CONSUMER PARKED. The lead's starred recommendation
# was "freeze the brief and ship it"; the operator authorized it, in those words. It could
# not pass the gate -- and no wording of it ever could, because DIVERGENT_HARD_BLOCK means
# CRITICALs rose in text that is ALREADY FROZEN. Freezing it again removes nothing.
#
# Before v0.59.0 no arm said this. The enum containing FREEZE_SCOPE is the bug; the enum
# omitting it is the fix. An enum member that cannot fire reads exactly like one that passes.
mkdir -p "$TARGET/divergent-frozen"
pass "$TARGET/divergent-frozen/s1-adversarial-p1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 aaa1
pass "$TARGET/divergent-frozen/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 bbb2
record "$TARGET/divergent-frozen/s1-resolution-p2.md" \
  s1-adversarial-p2.md FREEZE_SCOPE bbb2 bbb2 4200 4200 "froze the brief on operator authority"
pass "$TARGET/divergent-frozen/s1-adversarial-p3.md" 3 0 0 2 EXIT_CONDITION_MET 0 bbb2 s1-resolution-p2.md

# --- divergent-laundered-cut: F5, closed by ARITHMETIC --------------------------
# The record says CUT_SCOPE. The artifact GREW. A repair that rewrites prose cannot claim
# to be a cut, because a cut removes bytes and this one added 200 of them.
# (Measured shape: the live cycle's pass-17 "repair" added 101 lines and deleted 12, on a
# sprint whose theme was SUBTRACTION and whose divergence remedy is "shrink the artifact".)
mkdir -p "$TARGET/divergent-laundered-cut"
pass "$TARGET/divergent-laundered-cut/s1-adversarial-p1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 aaa1
pass "$TARGET/divergent-laundered-cut/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 bbb2
record "$TARGET/divergent-laundered-cut/s1-resolution-p2.md" \
  s1-adversarial-p2.md CUT_SCOPE bbb2 ccc3 4000 4200 "cut story 3"
pass "$TARGET/divergent-laundered-cut/s1-adversarial-p3.md" 3 0 0 2 EXIT_CONDITION_MET 0 ccc3 s1-resolution-p2.md

# --- divergent-laundered-revert: F5, closed by CONSTRUCTION ----------------------
# The record says REVERT_REPAIR, but artifact_sha_after matches NO earlier pass in the
# series. A genuine revert lands on a state some pass actually notarized. This one lands
# somewhere new -- which makes it an edit, and an edit is a repair, and a repair is what
# diverged.
mkdir -p "$TARGET/divergent-laundered-revert"
pass "$TARGET/divergent-laundered-revert/s1-adversarial-p1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 aaa1
pass "$TARGET/divergent-laundered-revert/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 bbb2
record "$TARGET/divergent-laundered-revert/s1-resolution-p2.md" \
  s1-adversarial-p2.md REVERT_REPAIR bbb2 zzz9 4200 4100 "reverted (allegedly)"
pass "$TARGET/divergent-laundered-revert/s1-adversarial-p3.md" 3 0 0 2 EXIT_CONDITION_MET 0 zzz9 s1-resolution-p2.md

# --- sharded-revert-*: F4/F5 on a SHARDED series ---------------------------------
# A pass merge-adversarial-shards.sh joined carries `artifact_sha: <stem>=<sha> ...`, one pair
# per story in ordinal order. The resolution record is written by the lead, who may list the
# stories in any order. The old reader ran `tr -cd '0-9a-fA-F'` over the whole value, which
# concatenates the hex letters of the stem NAMES with the shas, so a record listing the same
# stories in another order read as a state the divergent pass never saw (F4), and a genuine
# revert of a sharded hard block could not clear it.
#   reordered   before/after list the SAME pairs as p2/p1, stories in reverse order  -> PASS
#   partial     after reverts story 1 only; story 2 lands on a sha no pass notarized -> FAIL (F5)
#   atform      reordered, but both passes write `<stem>@<sha>` and the record writes `=`: the
#               two separators key alike, so F4 and F5 join across forms                  -> PASS
_s1a=$(printf 'a%.0s' $(seq 64)); _s2a=$(printf 'b%.0s' $(seq 64))
_s1b=$(printf 'c%.0s' $(seq 64)); _s2b=$(printf 'd%.0s' $(seq 64)); _s2z=$(printf 'e%.0s' $(seq 64))
for _c in reordered partial atform; do
  mkdir -p "$TARGET/sharded-revert-$_c"
  _p='='; [ "$_c" = atform ] && _p='@'
  pass "$TARGET/sharded-revert-$_c/s1-adversarial-p1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 "story-1-a$_p$_s1a story-2-b$_p$_s2a"
  pass "$TARGET/sharded-revert-$_c/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 "story-1-a$_p$_s1b story-2-b$_p$_s2b"
  # partial lists `before` in ORDINAL order, so it reaches F5 under either reader.
  if [ "$_c" = reordered ] || [ "$_c" = atform ]; then
    _before="story-2-b=$_s2b story-1-a=$_s1b"; _after="story-2-b=$_s2a story-1-a=$_s1a"
  else
    _before="story-1-a=$_s1b story-2-b=$_s2b"; _after="story-1-a=$_s1a story-2-b=$_s2z"
  fi
  record "$TARGET/sharded-revert-$_c/s1-resolution-p2.md" \
    s1-adversarial-p2.md REVERT_REPAIR "$_before" "$_after" 4200 4000 "reverted the p1->p2 repair wholesale" \
    '2026-07-12T03:00:00Z | "revert the p1 to p2 repair wholesale"'
  pass "$TARGET/sharded-revert-$_c/s1-adversarial-p3.md" 3 0 0 2 EXIT_CONDITION_MET 0 "$_after" s1-resolution-p2.md
done
unset _c _p _before _after _s1a _s2a _s1b _s2b _s2z

# --- restart-cycle: D4, THE DEAD CYCLE'S TAIL -----------------------------------
# Rule 8's own remedy for a moving artifact is "freeze scope, shrink the sprint, RESTART" --
# and nothing implemented restart. A lead that restarts writes p1, p2, p3 over the dead
# cycle's files. The dead cycle ran to p6. Passes p4, p5, p6 ARE STILL ON DISK.
#
# The glob chains them onto the new passes; arm D reads dead-p6 as the terminal artifact;
# and the gate fails with "the series ends at p6 with DIVERGENT_HARD_BLOCK" -- over a cycle
# that converged cleanly at new-p3. Every artifact named in the failure is real, so the
# lead cannot diagnose it.
#
# Arm G catches it WITHOUT needing any record: the new p3 was written on the 13th, the dead
# p4 on the 12th. A pass cannot follow a pass that was written after it.
mkdir -p "$TARGET/restart-cycle"
pass "$TARGET/restart-cycle/s1-adversarial-p1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 n11 "" 2026-07-13T09:00:00Z
pass "$TARGET/restart-cycle/s1-adversarial-p2.md" 2 1 1 1 EXIT_CONDITION_NOT_MET 1 n22 "" 2026-07-13T10:00:00Z
pass "$TARGET/restart-cycle/s1-adversarial-p3.md" 3 0 0 2 EXIT_CONDITION_MET     0 n33 "" 2026-07-13T11:00:00Z
# the corpse:
pass "$TARGET/restart-cycle/s1-adversarial-p4.md" 4 1 2 1 EXIT_CONDITION_NOT_MET 1 d44 "" 2026-07-12T09:00:00Z
pass "$TARGET/restart-cycle/s1-adversarial-p5.md" 5 0 4 1 EXIT_CONDITION_NOT_MET 0 d55 "" 2026-07-12T10:00:00Z
pass "$TARGET/restart-cycle/s1-adversarial-p6.md" 6 2 4 1 DIVERGENT_HARD_BLOCK   2 d66 "" 2026-07-12T11:00:00Z

# --- chrono-fraction-*: arm G across the two stamped forms (BL-371) ---------------
# The reference consumer stamps `invoked_at` to the second AND, on 4 of 317 real passes, with a
# fractional second. Three two-pass series, each pair inside ONE second, so only the ordering KEY
# separates them -- a different-second pair orders the same under every comparison:
#   forward   19Z      then 19.497Z   497 ms later         G must be SILENT (raw string fires)
#   backward  19.497Z  then 19Z       497 ms EARLIER       G must FIRE      (raw string is silent)
#   equal     19.000Z  then 19Z       the SAME instant     G must be SILENT (stripped-Z fires)
for _c in forward:2026-09-27T15:08:19Z:2026-09-27T15:08:19.497Z \
          backward:2026-09-27T15:08:19.497Z:2026-09-27T15:08:19Z \
          equal:2026-09-27T15:08:19.000Z:2026-09-27T15:08:19Z; do
  _n="${_c%%:*}"; _r="${_c#*:}"; _a1="${_r%%Z:*}Z"; _a2="${_r#*Z:}"
  mkdir -p "$TARGET/chrono-fraction-$_n"
  pass "$TARGET/chrono-fraction-$_n/s1-adversarial-p1.md" 1 1 0 0 EXIT_CONDITION_NOT_MET "" NOSHA "" "$_a1"
  pass "$TARGET/chrono-fraction-$_n/s1-adversarial-p2.md" 2 0 0 0 EXIT_CONDITION_MET     "" NOSHA "" "$_a2"
  repair "$TARGET/chrono-fraction-$_n/s1-brief-repair-p1.md"
done

# --- counts-omitted: arm A, and arm E's free bypass -----------------------------
# A pass that declares a verdict but no derivable MAJOR count. severity_count returns
# empty, the empty count RESETS the stall run, and arm E goes DARK for the whole series --
# silently, with the gate still green. Arm A used to require only `verdict:`.
# A check you can switch off by omitting a field is not a check.
mkdir -p "$TARGET/counts-omitted"
pass "$TARGET/counts-omitted/s1-adversarial-p1.md" 1 2 5 3 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/counts-omitted/s1-adversarial-p2.md" 2 0 4 3 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/counts-omitted/s1-adversarial-p3.md" 3 0 4 4 EXIT_CONDITION_NOT_MET 0 NOSHA
# strip BOTH the structured field and the free-text fallback severity_count reads
sed -i.bak -e '/^findings_major:/d' -e 's/^findings: .*/findings: see prose/' \
  "$TARGET/counts-omitted/s1-adversarial-p3.md"
rm -f "$TARGET/counts-omitted/s1-adversarial-p3.md.bak"

# --- in-progress: the --cycle-state DECOY ---------------------------------------
# A HEALTHY running cycle. CRITICALs falling, MAJORs falling, terminal NOT_MET -- because
# it is not finished yet. That is what "in progress" looks like.
#
# THIS IS THE CASE THAT MAKES THE SHELL-OUT SAFE. --cycle-state must NOT run arm D. A hook
# that called the validator in gate mode would get exit 1 here -- on every healthy cycle,
# on every turn -- and pause the pipeline continuously. A guard that fires on COMPLIANCE is
# worse than no guard: it gets switched off, and then nothing is watching.
mkdir -p "$TARGET/in-progress"
pass "$TARGET/in-progress/s1-adversarial-p1.md" 1 3 2 1 EXIT_CONDITION_NOT_MET 3 NOSHA
pass "$TARGET/in-progress/s1-adversarial-p2.md" 2 1 1 2 EXIT_CONDITION_NOT_MET 1 NOSHA

# --- divergent-terminal / -resolved: the RESUME, at runtime ----------------------
# The exact moment the reference consumer is parked at: the terminal pass hard-blocks and
# the operator has not yet adjudicated. --cycle-state -> DIVERGENT, exit 3, and the
# PreToolUse hook denies the next dispatch.
#
# Then the operator adjudicates and the lead writes the record -- the ONE write the pause
# is waiting for, and the one the acknowledge hook carves out. --cycle-state -> RESOLVED,
# exit 0, and the verification pass is permitted. Same series, same bytes, one new file.
mkdir -p "$TARGET/divergent-terminal"
pass "$TARGET/divergent-terminal/s1-adversarial-p1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 aaa1
pass "$TARGET/divergent-terminal/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 bbb2

mkdir -p "$TARGET/divergent-terminal-resolved"
pass "$TARGET/divergent-terminal-resolved/s1-adversarial-p1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 aaa1
pass "$TARGET/divergent-terminal-resolved/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 bbb2
record "$TARGET/divergent-terminal-resolved/s1-resolution-p2.md" \
  s1-adversarial-p2.md REVERT_REPAIR bbb2 aaa1 4200 4000 "reverted the p1->p2 repair wholesale" \
  '2026-07-12T03:00:00Z | "revert the p1 to p2 repair wholesale"'

# =============================================================================
# v0.103.0 -- arm H, the repair-record. THREE cases, and the first two are a
# DIFFERENTIAL: identical pass series, differing ONLY in whether the repair records
# exist. A validator that does not stat the record cannot separate them.
# =============================================================================

# --- repaired-inline-no-record: THE S295 DEFECT -- MUST FAIL (H) --------------
# A clean converging series (2C/1M -> 0C/1M -> 0C/0M MET). Findings FELL at p1->p2 and
# p2->p3, so a repair happened before each -- but NO repair record exists. That is the
# lead having repaired the artifact inline: every other arm passes, and only reading the
# record for a file that is not there tells the difference.
mkdir -p "$TARGET/repaired-inline-no-record"
pass "$TARGET/repaired-inline-no-record/s1-adversarial-pass1.md" 1 2 5 1 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/repaired-inline-no-record/s1-adversarial-pass2.md" 2 0 4 2 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/repaired-inline-no-record/s1-adversarial-pass3.md" 3 0 0 2 EXIT_CONDITION_MET "" NOSHA

# --- repaired-delegated: THE PASS TWIN -- MUST PASS ---------------------------
# Byte-identical pass series to repaired-inline-no-record. The ONLY difference is that
# the two repairs left structured records on disk. Arm H passes; the differential is the
# proof arm H stats the record rather than reading the series.
mkdir -p "$TARGET/repaired-delegated"
pass "$TARGET/repaired-delegated/s1-adversarial-pass1.md" 1 2 5 1 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/repaired-delegated/s1-adversarial-pass2.md" 2 0 4 2 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/repaired-delegated/s1-adversarial-pass3.md" 3 0 0 2 EXIT_CONDITION_MET "" NOSHA
repair "$TARGET/repaired-delegated/s1-brief-repair-p1.md"
repair "$TARGET/repaired-delegated/s1-brief-repair-p2.md"

# --- repair-record-empty: STRUCTURE, isolated -- MUST FAIL (H) ----------------
# Same series again. p2's record is present and structured; p1's record EXISTS but is
# narrative prose -- no disposition/edit/derivation. Isolates the structure arm from bare
# existence: a stub file is not a repair record.
mkdir -p "$TARGET/repair-record-empty"
pass "$TARGET/repair-record-empty/s1-adversarial-pass1.md" 1 2 5 1 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/repair-record-empty/s1-adversarial-pass2.md" 2 0 4 2 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/repair-record-empty/s1-adversarial-pass3.md" 3 0 0 2 EXIT_CONDITION_MET "" NOSHA
repair "$TARGET/repair-record-empty/s1-brief-repair-p1.md" unstructured
repair "$TARGET/repair-record-empty/s1-brief-repair-p2.md"

# --- repaired-delegated-bold: THE HOUSE STYLE -- MUST PASS (v0.355.0) ---------
# The SAME byte-identical pass series a third time. Records are structured and complete;
# the only difference from repaired-delegated is that the three field headings carry the
# bold emphasis markdown puts on a field name. A human reads all three fields; arm H before
# v0.355.0 read none of them and blocked the gate.
#
# THIS CASE IS RED AT 0.354.0 AND THAT IS THE POINT. It pairs with repair-record-empty the
# way repaired-delegated pairs with repaired-inline-no-record: if the reader is ever
# re-narrowed to the plain form, this goes red; if it is ever widened to "any line
# mentioning the word", repair-record-off-label below goes red. Neither can move alone.
mkdir -p "$TARGET/repaired-delegated-bold"
pass "$TARGET/repaired-delegated-bold/s1-adversarial-pass1.md" 1 2 5 1 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/repaired-delegated-bold/s1-adversarial-pass2.md" 2 0 4 2 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/repaired-delegated-bold/s1-adversarial-pass3.md" 3 0 0 2 EXIT_CONDITION_MET "" NOSHA
repair "$TARGET/repaired-delegated-bold/s1-brief-repair-p1.md" bold
repair "$TARGET/repaired-delegated-bold/s1-brief-repair-p2.md" bold

# --- repair-record-off-label: THE BOUNDARY -- MUST FAIL (H) (v0.355.0) --------
# Same series again. p1's record is emphasised the same way repaired-delegated-bold's is,
# but its labels are NOT the taught ones: `edit sites:`, `derivation (qualifier):`, and a
# `### Derivation 1 —` heading in place of the field. remediator.md teaches that the gate
# reads the label literally; a record that renames the field is off-template and arm H is
# RIGHT to fail it. Measured on the reference consumer: 12 of 74 records look like this, and
# admitting them would require a predicate that also matches ordinary prose.
mkdir -p "$TARGET/repair-record-off-label"
pass "$TARGET/repair-record-off-label/s1-adversarial-pass1.md" 1 2 5 1 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/repair-record-off-label/s1-adversarial-pass2.md" 2 0 4 2 EXIT_CONDITION_NOT_MET "" NOSHA
pass "$TARGET/repair-record-off-label/s1-adversarial-pass3.md" 3 0 0 2 EXIT_CONDITION_MET "" NOSHA
repair "$TARGET/repair-record-off-label/s1-brief-repair-p1.md" off-label
repair "$TARGET/repair-record-off-label/s1-brief-repair-p2.md" bold

# The harness-owned transcript the RESOLUTION citations verify against (v0.61.0). A resolution
# clears an operator-gated HARD_BLOCK, so its operator_authorization must quote a GENUINE
# operator message at or after the divergent pass (p2 invoked_at 2026-07-12T02:00:00Z). One
# real operator turn here backs both REVERT_REPAIR records above.
cat > "$TARGET/operator-transcript.jsonl" <<'JSONL'
{"type":"user","timestamp":"2026-07-12T01:00:00Z","message":{"content":"/ai-dlc Sprint 1. Kick off the cycle."}}
{"type":"assistant","timestamp":"2026-07-12T02:00:00Z","message":{"content":[{"type":"text","text":"p2 stamped DIVERGENT_HARD_BLOCK; pausing for your adjudication."}]}}
{"type":"user","timestamp":"2026-07-12T03:00:00Z","message":{"content":"Revert the p1 to p2 repair wholesale — it made the check unfalsifiable."}}
{"type":"assistant","timestamp":"2026-07-12T04:00:00Z","message":{"content":[{"type":"text","text":"A second series has held a nonzero MAJOR at zero CRITICAL for three passes -- arm E calls that a STALL. Another pass is not the remedy."}]}}
JSONL

# A SECOND SESSION'S TRANSCRIPT, in the same directory. The stall was adjudicated HERE,
# not in the session that later asks permission -- which is the whole defect. A resolution
# record outlives the session that wrote it, and `transcript_path` is always the session
# ASKING, never the one in which the operator spoke. A single-file check therefore made
# every record unverifiable across a handoff or /clear.
cat > "$TARGET/prior-session-transcript.jsonl" <<'JSONL'
{"type":"user","timestamp":"2026-07-12T05:00:00Z","message":{"content":"Cut the claim and re-verify — if it cannot be checked cheaply it is not load-bearing."}}
JSONL

# THE RE-OPEN AUTHORIZATIONS. Arm J's door validates the record a re-open cites (F2-F7), so a
# REOPEN_AFTER_MET record's operator_authorization must quote a genuine operator turn exactly
# as a hard block's does. Before the door validated anything, `reopen-recorded` cited words no
# transcript here carried, and passed.
cat > "$TARGET/reopen-session-transcript.jsonl" <<'JSONL'
{"type":"user","timestamp":"2026-07-12T03:00:00Z","message":{"content":"Yes -- re-open the series and carry the elicitation edits."}}
{"type":"user","timestamp":"2026-09-29T11:30:00Z","message":{"content":"Amend the spec: re-open it on the record for the CAP-2 wording change."}}
JSONL

printf '%s\n' "$TARGET"

# --- stalled-resolved: THE SANCTIONED EXIT FROM A STALL ------------------------
# `RESOLVED_TERMINAL` was assigned in ONE place, inside a loop whose first line is
# `[ "${P_VERDICT[$i]}" = "DIVERGENT_HARD_BLOCK" ] || continue`. A stalled terminal pass
# stamps EXIT_CONDITION_NOT_MET, so it was continue'd past and the flag stayed 0 forever
# -- making `RESOLVED` unreachable for a stall and that emit branch dead code.
#
# The cost was a DEADLOCK. Arm E's remedy says "resolve on the record and run ONE
# verification pass"; ai-dlc-acknowledge.sh denies every dispatch on rc 3. So the lead
# wrote the record arm E asked for, the state stayed STALLED/rc 3, and the pass the remedy
# named could not be dispatched. The only way out was forging the terminal verdict.
#
# Identical severity trajectory to `stalled` above -- the ONLY difference is the record.
# That pairing is the assertion: same series, one file, opposite states.
mkdir -p "$TARGET/stalled-resolved"
pass "$TARGET/stalled-resolved/s1-adversarial-p1.md" 1 2 5 3 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/stalled-resolved/s1-adversarial-p2.md" 2 0 4 3 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/stalled-resolved/s1-adversarial-p3.md" 3 0 4 4 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/stalled-resolved/s1-adversarial-p4.md" 4 0 4 2 EXIT_CONDITION_NOT_MET 0 ddd4
record "$TARGET/stalled-resolved/s1-resolution-p4.md" \
  s1-adversarial-p4.md CHANGE_APPROACH ddd4 ddd5 4000 4200 \
  "cut the unverifiable universal the MAJORs kept falsifying" \
  '2026-07-12T05:00:00Z | "Cut the claim and re-verify"'

# --- stalled-record-invalid: an INVALID record legalises NOTHING ----------------
# The over-fire control for the arm above. If a malformed record cleared a stall, the
# resume would be reachable by writing any file at all and the notarization would be
# decoration.
mkdir -p "$TARGET/stalled-record-invalid"
pass "$TARGET/stalled-record-invalid/s1-adversarial-p1.md" 1 2 5 3 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/stalled-record-invalid/s1-adversarial-p2.md" 2 0 4 3 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/stalled-record-invalid/s1-adversarial-p3.md" 3 0 4 4 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/stalled-record-invalid/s1-adversarial-p4.md" 4 0 4 2 EXIT_CONDITION_NOT_MET 0 eee4
record "$TARGET/stalled-record-invalid/s1-resolution-p4.md" \
  s1-adversarial-p4.md CHANGE_APPROACH WRONGSHA eee5 4000 4200 \
  "sha_before does not match the pass it claims to resolve" \
  '2026-07-12T05:00:00Z | "Cut the claim and re-verify"'

# --- cdiv-*: AN ARM-C DIVERGENCE NOBODY STAMPED IS RESOLVABLE ON THE RECORD -----
# A pass whose prior-scope CRITICALs rose (1 -> 2) and which stamps EXIT_CONDITION_NOT_MET is
# DIVERGING by arm C's predicate. A sharded pass lands here by construction: the merge stamps
# DIVERGENT_HARD_BLOCK only when a shard declared it, and a rise visible only in the summed
# count is one no shard saw. Arm C used to raise and latch inline, and arm F -- the only
# reader of resolution records -- skipped every unstamped pass, so a valid record changed
# nothing: DIVERGENT/3 before the verification pass, and DIVERGENT/3 again after it.
#
# Six series, one trajectory. p1 1/1 -> p2 2/2, both NOT_MET; what varies is the record and
# whether a verification pass follows:
#   cdiv-terminal             no record                          -> DIVERGENT/3
#   cdiv-terminal-resolved    a valid CUT_SCOPE record            -> RESOLVED/0 (the resume)
#   cdiv-record-invalid       a record whose bytes GREW           -> DIVERGENT/3
#   cdiv-verified             valid record + p3 MET declaring it  -> CONVERGED/0, gate 0
#   cdiv-verified-unresolved  p3 MET, no resolves_divergence      -> DIVERGENT/3, gate 1 (C)
#   cdiv-verified-invalid     p3 MET declaring the invalid record -> DIVERGENT/3, gate 1 (C, F)
cdiv_head() {
  mkdir -p "$TARGET/$1"
  pass "$TARGET/$1/s1-adversarial-p1.md" 1 1 1 1 EXIT_CONDITION_NOT_MET 1 aaa1
  pass "$TARGET/$1/s1-adversarial-p2.md" 2 2 1 1 EXIT_CONDITION_NOT_MET 2 bbb2
}
cdiv_record() {  # $1 case  $2 bytes_before  $3 bytes_after
  record "$TARGET/$1/s1-resolution-p2.md" \
    s1-adversarial-p2.md CUT_SCOPE bbb2 ccc3 "$2" "$3" \
    "cut the unverifiable claim the prior-scope CRITICALs kept landing in" \
    '2026-07-12T05:00:00Z | "Cut the claim and re-verify"'
}
cdiv_verify() {  # $1 case  $2 resolves_divergence (empty = declares none)
  pass "$TARGET/$1/s1-adversarial-p3.md" 3 0 0 1 EXIT_CONDITION_MET 0 ccc3 "$2" 2026-07-12T06:00:00Z
}
cdiv_head cdiv-terminal
cdiv_head cdiv-terminal-resolved;   cdiv_record cdiv-terminal-resolved 4200 4000
cdiv_head cdiv-record-invalid;      cdiv_record cdiv-record-invalid 4000 4200
cdiv_head cdiv-verified;            cdiv_record cdiv-verified 4200 4000
cdiv_verify cdiv-verified s1-resolution-p2.md
cdiv_head cdiv-verified-unresolved; cdiv_verify cdiv-verified-unresolved ""
cdiv_head cdiv-verified-invalid;    cdiv_record cdiv-verified-invalid 4000 4200
cdiv_verify cdiv-verified-invalid s1-resolution-p2.md

# =============================================================================
# ARM J -- RE-OPEN: a pass ran after the series already stamped EXIT_CONDITION_MET.
# =============================================================================

# --- reopen-unrecorded: the measured case ------------------------------------
# One consumer's research-requirements series reached MET at pass 2 and was re-opened by
# an Advanced Elicitation run that edited the artifact AFTER convergence, buying a
# five-pass sub-cycle nobody scheduled. J must fire, and the state must be REOPENED so
# the hooks deny the dispatch.
#
# THE SHAS ARE LOAD-BEARING AND WERE ABSENT UNTIL v0.413.0. The arm keys on
# artifact_sha, and it fails OPEN where either side is missing -- so this case, seeded
# with no shas at all, would have stopped firing silently the moment the predicate
# changed. p2 -> p3 must differ for the re-open to be expressible here.
mkdir -p "$TARGET/reopen-unrecorded"
pass "$TARGET/reopen-unrecorded/s1-adversarial-p1.md" 1 4 2 1 EXIT_CONDITION_NOT_MET 0 aaa1
pass "$TARGET/reopen-unrecorded/s1-adversarial-p2.md" 2 0 0 0 EXIT_CONDITION_MET     0 aaa2
pass "$TARGET/reopen-unrecorded/s1-adversarial-p3.md" 3 1 2 1 EXIT_CONDITION_NOT_MET 0 aaa3
repair "$TARGET/reopen-unrecorded/s1-brief-repair-p1.md"

# --- reopen-same-bytes: THE DECOY FOR J ---------------------------------------
# A pass that re-reviews the SAME artifact_sha after a MET pass. The same bytes under the
# same contract yield the same residue, so it can learn nothing and cost nothing, and
# SKILL.md Rule 8 permits running more passes than the cycle needed. Seeded from a REAL
# trajectory: s292-stories p1 MET -> p2 MET, both at artifact_sha 307b013da152, 0
# findings. The naive arm ("a MET pass followed by any pass") fires here and must not.
#
# Until v0.413.0 this case was called `reopen-floor-pass` and carried NO shas, so it
# exercised the absent-sha branch rather than the same-bytes one -- a decoy testing an arm
# other than the one it named. `reopen-sha-absent` below now owns that branch.
mkdir -p "$TARGET/reopen-same-bytes"
pass "$TARGET/reopen-same-bytes/s1-adversarial-p1.md" 1 0 0 2 EXIT_CONDITION_MET 0 bbb1
pass "$TARGET/reopen-same-bytes/s1-adversarial-p2.md" 2 0 0 1 EXIT_CONDITION_MET 0 bbb1

# --- reopen-moved-clean: THE CATCH THE OLD PREDICATE MISSED -------------------
# A pass that ran after MET against DIFFERENT bytes and happened to find nothing. The
# artifact moved after it was notarised, which is a re-open whatever the successor
# reported -- the old `blocking > 0` form let it through for finding nothing.
#
# Seeded from a REAL trajectory: s290-discovery p1 MET at artifact_sha 0db9fd8392bf ->
# p2 MET at cd1450150cd7, same `artifact: product-brief.md`, 0 findings. The old arm's
# own comment named this series as a FALSE fire; re-measuring the shas showed it was a
# true one. This case is why the predicate moved off the residue.
mkdir -p "$TARGET/reopen-moved-clean"
pass "$TARGET/reopen-moved-clean/s1-adversarial-p1.md" 1 0 0 2 EXIT_CONDITION_MET 0 ddd1
pass "$TARGET/reopen-moved-clean/s1-adversarial-p2.md" 2 0 0 1 EXIT_CONDITION_MET 0 ddd2

# --- reopen-sha-absent: the fail-open, pinned ---------------------------------
# artifact_sha postdates the earliest passes, and an arm that ERRORS on pre-migration data
# is one the operator turns off. So an absent sha on either side exempts, and this case
# pins that so it cannot be withdrawn silently.
#
# IT IS DELIBERATELY THE SHAPE THAT WOULD OTHERWISE FIRE: p1 MET, then a successor
# reporting 1 CRITICAL / 2 MAJOR. Under the old `blocking > 0` predicate this FAILS; under
# the sha predicate it passes, because there is no evidence either way and guessing is
# worse than abstaining. That is the cost of the tolerance, stated as a test rather than
# as a sentence. p3 returns the series to MET so arm D is not the thing being measured.
mkdir -p "$TARGET/reopen-sha-absent"
pass "$TARGET/reopen-sha-absent/s1-adversarial-p1.md" 1 0 0 2 EXIT_CONDITION_MET     0 NOSHA
pass "$TARGET/reopen-sha-absent/s1-adversarial-p2.md" 2 1 2 1 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/reopen-sha-absent/s1-adversarial-p3.md" 3 0 0 1 EXIT_CONDITION_MET     0 NOSHA
repair "$TARGET/reopen-sha-absent/s1-brief-repair-p2.md"

# --- reopen-recorded: the sanctioned exit ------------------------------------
# A declared re-open resumes, exactly as a resolved hard block does. Without this case
# the arm would be a trap with no door: every real re-open would need the operator to
# delete a pass file.
mkdir -p "$TARGET/reopen-recorded"
pass "$TARGET/reopen-recorded/s1-adversarial-p1.md" 1 4 2 1 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/reopen-recorded/s1-adversarial-p2.md" 2 0 0 0 EXIT_CONDITION_MET     0 ccc1
record "$TARGET/reopen-recorded/s1-resolution-p2.md" \
  s1-adversarial-p2.md REOPEN_AFTER_MET ccc1 ccc2 4000 4300 \
  "advanced elicitation edited the artifact after it was notarised" \
  '2026-07-12T03:00:00Z | "re-open the series and carry the elicitation edits"'
pass "$TARGET/reopen-recorded/s1-adversarial-p3.md" 3 1 2 1 EXIT_CONDITION_NOT_MET 0 ccc2 s1-resolution-p2.md
pass "$TARGET/reopen-recorded/s1-adversarial-p4.md" 4 0 0 1 EXIT_CONDITION_MET         0 ccc3
repair "$TARGET/reopen-recorded/s1-brief-repair-p1.md"
repair "$TARGET/reopen-recorded/s1-brief-repair-p3.md"

# --- reopen-record-missing: the door names a record that was never written ----------------
# `reopen-recorded` with the record gone. Arm J's door used to accept the FIELD, so this passed:
# a citation of nothing was a sanctioned exit. It must FAIL (J), and the hooks must deny.
mkdir -p "$TARGET/reopen-record-missing"
pass "$TARGET/reopen-record-missing/s1-adversarial-p1.md" 1 4 2 1 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/reopen-record-missing/s1-adversarial-p2.md" 2 0 0 0 EXIT_CONDITION_MET     0 ccc1
pass "$TARGET/reopen-record-missing/s1-adversarial-p3.md" 3 1 2 1 EXIT_CONDITION_NOT_MET 0 ccc2 s1-resolution-p2.md
pass "$TARGET/reopen-record-missing/s1-adversarial-p4.md" 4 0 0 1 EXIT_CONDITION_MET         0 ccc3
repair "$TARGET/reopen-record-missing/s1-brief-repair-p1.md"
repair "$TARGET/reopen-record-missing/s1-brief-repair-p3.md"

# --- drift-spec-no-cap: a SPEC.md re-open whose scope_delta names no capability ----------
# F5's REOPEN_AFTER_MET arm. The same series as reopen-recorded; the record's artifact is a
# SPEC.md and its scope_delta names neither a CAP-<n> nor an FR-S<N>-<n>. Must FAIL (J).
mkdir -p "$TARGET/drift-spec-no-cap"
pass "$TARGET/drift-spec-no-cap/s1-adversarial-p1.md" 1 4 2 1 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/drift-spec-no-cap/s1-adversarial-p2.md" 2 0 0 0 EXIT_CONDITION_MET     0 ccc1
record "$TARGET/drift-spec-no-cap/s1-resolution-p2.md" \
  s1-adversarial-p2.md REOPEN_AFTER_MET ccc1 ccc2 4000 4300 \
  "the elicitation edits reworded the intent" \
  '2026-07-12T03:00:00Z | "re-open the series and carry the elicitation edits"' "" "" \
  _bmad-output/specs/s1/x/SPEC.md
pass "$TARGET/drift-spec-no-cap/s1-adversarial-p3.md" 3 1 2 1 EXIT_CONDITION_NOT_MET 0 ccc2 s1-resolution-p2.md
pass "$TARGET/drift-spec-no-cap/s1-adversarial-p4.md" 4 0 0 1 EXIT_CONDITION_MET         0 ccc3
repair "$TARGET/drift-spec-no-cap/s1-brief-repair-p1.md"
repair "$TARGET/drift-spec-no-cap/s1-brief-repair-p3.md"

# --- drift-spec-cap: THE NEAR-MISS, one property from the case above --------------------
# The same SPEC.md record naming CAP-2 in its scope_delta. Must PASS: the SPEC rule refuses a
# delta that names nothing, never a SPEC.md re-open as such.
mkdir -p "$TARGET/drift-spec-cap"
pass "$TARGET/drift-spec-cap/s1-adversarial-p1.md" 1 4 2 1 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/drift-spec-cap/s1-adversarial-p2.md" 2 0 0 0 EXIT_CONDITION_MET     0 ccc1
record "$TARGET/drift-spec-cap/s1-resolution-p2.md" \
  s1-adversarial-p2.md REOPEN_AFTER_MET ccc1 ccc2 4000 4300 \
  "the elicitation edits reworded the CAP-2 intent" \
  '2026-07-12T03:00:00Z | "re-open the series and carry the elicitation edits"' "" "" \
  _bmad-output/specs/s1/x/SPEC.md
pass "$TARGET/drift-spec-cap/s1-adversarial-p3.md" 3 1 2 1 EXIT_CONDITION_NOT_MET 0 ccc2 s1-resolution-p2.md
pass "$TARGET/drift-spec-cap/s1-adversarial-p4.md" 4 0 0 1 EXIT_CONDITION_MET         0 ccc3
repair "$TARGET/drift-spec-cap/s1-brief-repair-p1.md"
repair "$TARGET/drift-spec-cap/s1-brief-repair-p3.md"

# =============================================================================
# ARM I -- RESOLUTION CEILING: the sanctioned exit, taken more than once.
# =============================================================================
# All four cases carry the SAME five passes and differ only in the resolution records
# beside them. That is deliberate and it is the assertion: arms C, D and E all read the
# series, and the series is identical across every case here. Only a rung that reads the
# RECORDS can separate them, which is why neutralizing arm I collapses them together.
#
# Each series takes the exit TWICE -- p2 diverges and is resolved, p4 diverges and is
# resolved -- while the divergence contract sanctions ONE. Every record is VALID: this is
# not a malformed-record case (that is `stalled-record-invalid`), it is the sanctioned
# path used repeatedly, which every other rung reports as RESOLVED.

# --- ceiling-unanchored: THE CATCH -------------------------------------------
# Both releases declare CHANGE_APPROACH -- the kind F5 says out loud "cannot be anchored
# arithmetically". Two unanchored releases and the cycle is still not converged.
mkdir -p "$TARGET/ceiling-unanchored"
pass "$TARGET/ceiling-unanchored/s1-adversarial-p1.md" 1 2 1 3 EXIT_CONDITION_NOT_MET 2 c001
pass "$TARGET/ceiling-unanchored/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 c002
record "$TARGET/ceiling-unanchored/s1-resolution-p2.md" \
  s1-adversarial-p2.md CHANGE_APPROACH c002 c003 4000 4100 \
  "reframed the disputed section" \
  '2026-07-12T03:00:00Z | "Revert the p1 to p2 repair wholesale"'
pass "$TARGET/ceiling-unanchored/s1-adversarial-p3.md" 3 1 1 2 EXIT_CONDITION_NOT_MET 1 c003 s1-resolution-p2.md
pass "$TARGET/ceiling-unanchored/s1-adversarial-p4.md" 4 2 1 2 DIVERGENT_HARD_BLOCK   2 c004
record "$TARGET/ceiling-unanchored/s1-resolution-p4.md" \
  s1-adversarial-p4.md CHANGE_APPROACH c004 c005 4100 4200 \
  "reframed it again" \
  '2026-07-12T05:00:00Z | "Cut the claim and re-verify"'
pass "$TARGET/ceiling-unanchored/s1-adversarial-p5.md" 5 1 1 2 EXIT_CONDITION_NOT_MET 1 c005 s1-resolution-p4.md

# --- ceiling-anchored-release: THE DOOR --------------------------------------
# BYTE-IDENTICAL passes to the case above; the ONLY difference on disk is that the
# second release declares CUT_SCOPE, whose bytes must FALL (4100 -> 3900) and cannot be
# obtained by editing the kind field.
#
# WITHOUT THIS CASE THE ARM HAS NO EXIT AND WEDGES EVERY TWICE-RESOLVED CYCLE -- the
# deadlock v0.247.0/v0.248.0 fixed for the stall path, reopened one arm over. It is here
# for the same reason `divergent-resolved` is here for arm C.
mkdir -p "$TARGET/ceiling-anchored-release"
pass "$TARGET/ceiling-anchored-release/s1-adversarial-p1.md" 1 2 1 3 EXIT_CONDITION_NOT_MET 2 c001
pass "$TARGET/ceiling-anchored-release/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 c002
record "$TARGET/ceiling-anchored-release/s1-resolution-p2.md" \
  s1-adversarial-p2.md CHANGE_APPROACH c002 c003 4000 4100 \
  "reframed the disputed section" \
  '2026-07-12T03:00:00Z | "Revert the p1 to p2 repair wholesale"'
pass "$TARGET/ceiling-anchored-release/s1-adversarial-p3.md" 3 1 1 2 EXIT_CONDITION_NOT_MET 1 c003 s1-resolution-p2.md
pass "$TARGET/ceiling-anchored-release/s1-adversarial-p4.md" 4 2 1 2 DIVERGENT_HARD_BLOCK   2 c004
record "$TARGET/ceiling-anchored-release/s1-resolution-p4.md" \
  s1-adversarial-p4.md CUT_SCOPE c004 c005 4100 3900 \
  "dropped the contested clause" \
  '2026-07-12T05:00:00Z | "Cut the claim and re-verify"'
pass "$TARGET/ceiling-anchored-release/s1-adversarial-p5.md" 5 1 1 2 EXIT_CONDITION_NOT_MET 1 c005 s1-resolution-p4.md

# --- ceiling-single-resolution: THE DECOY ------------------------------------
# ONE unanchored release, still unconverged. This is the SANCTIONED exit, and it must
# cost nothing. A naive "an unanchored resolution is suspicious" reading fails it and
# turns the contract's own single sanctioned resolution into a violation.
mkdir -p "$TARGET/ceiling-single-resolution"
pass "$TARGET/ceiling-single-resolution/s1-adversarial-p1.md" 1 2 1 3 EXIT_CONDITION_NOT_MET 2 c001
pass "$TARGET/ceiling-single-resolution/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 c002
record "$TARGET/ceiling-single-resolution/s1-resolution-p2.md" \
  s1-adversarial-p2.md CHANGE_APPROACH c002 c003 4000 4100 \
  "reframed the disputed section" \
  '2026-07-12T03:00:00Z | "Revert the p1 to p2 repair wholesale"'
pass "$TARGET/ceiling-single-resolution/s1-adversarial-p3.md" 3 1 1 2 EXIT_CONDITION_NOT_MET 1 c003 s1-resolution-p2.md

# --- ceiling-converged: SUPPRESSED BY THE TERMINAL VERDICT -------------------
# The `ceiling-unanchored` series plus a sixth pass that converges. Two unanchored
# releases, and the arm stays silent -- it exists to stop cycles that do not terminate,
# not to punish one that did. Without this, every already-shipped cycle that used the
# exit twice would fail its gate retroactively.
mkdir -p "$TARGET/ceiling-converged"
pass "$TARGET/ceiling-converged/s1-adversarial-p1.md" 1 2 1 3 EXIT_CONDITION_NOT_MET 2 c001
pass "$TARGET/ceiling-converged/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 c002
record "$TARGET/ceiling-converged/s1-resolution-p2.md" \
  s1-adversarial-p2.md CHANGE_APPROACH c002 c003 4000 4100 \
  "reframed the disputed section" \
  '2026-07-12T03:00:00Z | "Revert the p1 to p2 repair wholesale"'
pass "$TARGET/ceiling-converged/s1-adversarial-p3.md" 3 1 1 2 EXIT_CONDITION_NOT_MET 1 c003 s1-resolution-p2.md
pass "$TARGET/ceiling-converged/s1-adversarial-p4.md" 4 2 1 2 DIVERGENT_HARD_BLOCK   2 c004
record "$TARGET/ceiling-converged/s1-resolution-p4.md" \
  s1-adversarial-p4.md CHANGE_APPROACH c004 c005 4100 4200 \
  "reframed it again" \
  '2026-07-12T05:00:00Z | "Cut the claim and re-verify"'
pass "$TARGET/ceiling-converged/s1-adversarial-p5.md" 5 1 1 2 EXIT_CONDITION_NOT_MET 1 c005 s1-resolution-p4.md
pass "$TARGET/ceiling-converged/s1-adversarial-p6.md" 6 0 0 1 EXIT_CONDITION_MET      0 c006
repair "$TARGET/ceiling-converged/s1-brief-repair-p5.md"

# =============================================================================
# FILES BESIDE THE PASSES, AND THE AFTER-STATE OF A RESOLUTION RECORD
# =============================================================================
# --- capped-*: a CAPPED series with a file beside it that carries a pass number and is no pass ---
# p3 does not stamp EXIT_CONDITION_MET and nothing diverges or stalls, so the cap (arm M) alone holds the stop.
# The cap binds under the era token in the installed rulebook; outside git the token alone binds it.
#   focus-md    `...-p3-focus.md`: only the `*-focus.*` skip covers it
#   txt         `...-p4.txt`: only the `.md` test covers it
#   focus-stem  NEAR-MISS: the artifact is NAMED focus, so every PASS carries `-focus-`. A skip keyed on the bare
#               word drops the whole series and answers un-adjudicable.
capped() { # <case> <stem>
  mkdir -p "$TARGET/$1/.claude/skills/ai-dlc/steps"
  printf 'A p3 that does not stamp `EXIT_CONDITION_MET` is a STOP.\n' > "$TARGET/$1/.claude/skills/ai-dlc/steps/_gate-procedures.md"
  pass "$TARGET/$1/$2-adversarial-p1.md" 1 2 1 1 EXIT_CONDITION_NOT_MET 2 f001
  pass "$TARGET/$1/$2-adversarial-p2.md" 2 1 1 1 EXIT_CONDITION_NOT_MET 1 f002
  pass "$TARGET/$1/$2-adversarial-p3.md" 3 1 1 1 EXIT_CONDITION_NOT_MET 1 f003
}
capped capped-focus-md s1
printf 'Focus for the next pass: the two sections p3 left open.\n' > "$TARGET/capped-focus-md/s1-adversarial-p3-focus.md"
capped capped-txt s1
printf 'Focus for p4: the two sections p3 left open.\n' > "$TARGET/capped-txt/s1-adversarial-p4.txt"
capped capped-focus-stem s1-focus
# capped-prefix: the record resolving the capped p3 fails on its after value alone. capped-prefix-walked: the same
# record on p4, with p3 capped and walked past by a p4 that declares nothing -- filling the record would not lift that.
capped capped-prefix s1
record "$TARGET/capped-prefix/s1-resolution-p3.md" s1-adversarial-p3.md CHANGE_APPROACH f003 PENDING-REPAIR-000 4000 4100 \
  "reframed the disputed section" '2026-07-12T05:00:00Z | "Cut the claim and re-verify"'
capped capped-prefix-walked s1
pass "$TARGET/capped-prefix-walked/s1-adversarial-p4.md" 4 1 1 1 EXIT_CONDITION_NOT_MET 1 f004
record "$TARGET/capped-prefix-walked/s1-resolution-p4.md" s1-adversarial-p4.md CHANGE_APPROACH f004 PENDING-REPAIR-000 4000 4100 \
  "reframed the disputed section" '2026-07-12T05:00:00Z | "Cut the claim and re-verify"'

# --- timed-*: a capped p3 whose record is released by a decision that proceeded on its timer --------------------
# Each case is a project of its own (its `_bmad-output/`, its pending entry, its transcript directory `t/`), all on fixed
# past times: p3 at 03:00Z, the block at 04:00Z, its stated time 04:30Z, the record written at 04:40Z. p3 carries a
# CRITICAL, so the cap is the live stop. Each refused case is one property from timed-ok.
timed_line() { # <ts> <stop_reason> <content json> -> one lead record
  printf '{"type":"assistant","timestamp":"%s","entrypoint":"cli","message":{"stop_reason":"%s","content":[%s]}}\n' "$1" "$2" "$3"; }
timed_case() { # <case> <heading: yes|no> <badged kind> <record written at>
  local d="$TARGET/$1" e
  e="$(printf '\342\200\224')"
  capped "$1" s1
  mkdir -p "$d/_bmad-output" "$d/docs/escalations" "$d/t"
  record "$d/s1-resolution-p3.md" s1-adversarial-p3.md CHANGE_APPROACH f003 f004 4000 4100 "reframed the disputed section" ""
  awk '{ print } /^resolution: / { print "timed_decision: DP-1-1" }' "$d/s1-resolution-p3.md" > "$d/r" && mv "$d/r" "$d/s1-resolution-p3.md"
  printf '# Pending\n\n## [S1-1] lead\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation -- how p3 resolves\n**Veto window:** open %s DP-1-1\n**Proceeds at:** 2026-07-12T04:30:00Z\n' "$e" \
    > "$d/docs/escalations/pending.md"
  { timed_line 2026-07-12T03:30:00Z tool_use '{"type":"text","text":"p3 is in."}'
    [ "$2" = no ] || timed_line 2026-07-12T04:00:00Z end_turn "{\"type\":\"text\",\"text\":\"The cap stands on \`s1-adversarial-p3.md\`.\\n\\nDECISION PENDING $e DP-1-1 $e proceeding on (Recommended) at 04:30Z unless you answer\\n- $3: the one I recommend (Recommended)\\n- REVERT_REPAIR: the other\"}"
    timed_line "$4" tool_use '{"type":"tool_use","id":"w1","name":"Write","input":{"file_path":"/p/s1-resolution-p3.md"}}'
  } > "$d/t/lead.jsonl"
}
timed_case timed-ok       yes CHANGE_APPROACH 2026-07-12T04:40:00Z
timed_case timed-nohead   no  CHANGE_APPROACH 2026-07-12T04:40:00Z
timed_case timed-kind     yes CUT_SCOPE       2026-07-12T04:40:00Z
timed_case timed-earlyact yes CHANGE_APPROACH 2026-07-12T04:05:00Z
timed_case timed-twice    yes CHANGE_APPROACH 2026-07-12T04:40:00Z
sed 's/s1-adversarial-p3\.md/s1-adversarial-p2.md/' "$TARGET/timed-twice/s1-resolution-p3.md" > "$TARGET/timed-twice/s1-resolution-p2.md"
# The gate reads a record only once a later pass declares it, so these four carry a converged p4 citing theirs.
timed_p4() { pass "$TARGET/$1/s1-adversarial-p4.md" 4 0 0 0 EXIT_CONDITION_MET 0 f004 s1-resolution-p3.md 2026-07-12T04:50:00Z; }
timed_case timed-gnohead  no  CHANGE_APPROACH 2026-07-12T04:40:00Z; timed_p4 timed-gnohead
timed_case timed-late     yes CHANGE_APPROACH 2026-07-12T04:40:00Z
printf '## 2026-07-12T05:00:00Z -- (none)\n- Session: s\n- Pending decision: DP-1-1\n\n```text\nno, revert it\n```\n' > "$TARGET/timed-late/_bmad-output/operator-requests-history.md"
timed_p4 timed-late
timed_case timed-gate     yes CHANGE_APPROACH 2026-07-12T04:40:00Z; timed_p4 timed-gate
timed_case timed-reversed yes CHANGE_APPROACH 2026-07-12T04:40:00Z; timed_p4 timed-reversed
printf '**Reversed:** 2026-07-12T05:10:00Z\n' >> "$TARGET/timed-reversed/docs/escalations/pending.md"

# --- after-*: the record's after fields ------------------------------------------------------------------
# after_head writes p1 and a hard-blocked p2; after_rec writes the record resolving p2. The two operator quotes are
# the ones the ceiling cases cite. Each refused case has a twin that differs from it in the after value alone.
AFTER_A2='2026-07-12T03:00:00Z | "Revert the p1 to p2 repair wholesale"'
AFTER_A4='2026-07-12T05:00:00Z | "Cut the claim and re-verify"'
after_head() { # <case>
  mkdir -p "$TARGET/$1"
  pass "$TARGET/$1/s1-adversarial-p1.md" 1 2 1 3 EXIT_CONDITION_NOT_MET 2 c001
  pass "$TARGET/$1/s1-adversarial-p2.md" 2 3 1 2 DIVERGENT_HARD_BLOCK   3 "${2:-c002}"
}
after_rec() { # <case> <kind> <sha after> <bytes after> [archive] [sha before]
  record "$TARGET/$1/s1-resolution-p2.md" s1-adversarial-p2.md "$2" "${6:-c002}" "$3" 4000 "$4" \
    "reframed the disputed section" "$AFTER_A2" "${5:-}"
}
after_p3() { # <case> <artifact_sha|NOSHA> [verdict]
  if [ "${3:-}" = MET ]; then pass "$TARGET/$1/s1-adversarial-p3.md" 3 0 0 2 EXIT_CONDITION_MET 0 "$2" s1-resolution-p2.md
  else pass "$TARGET/$1/s1-adversarial-p3.md" 3 1 1 2 EXIT_CONDITION_NOT_MET 1 "$2" s1-resolution-p2.md; fi
}
# The record on the TERMINAL pass.
after_head after-term-change;       after_rec after-term-change       CHANGE_APPROACH PENDING PENDING
after_head after-term-cut;          after_rec after-term-cut          CUT_SCOPE       PENDING PENDING
after_head after-term-filled;       after_rec after-term-filled       CHANGE_APPROACH c003 4100
after_head after-term-revert;       after_rec after-term-revert       REVERT_REPAIR   PENDING PENDING
after_head after-term-restart;      mkdir -p "$TARGET/after-term-restart/archive"
after_rec after-term-restart RESTART_CYCLE PENDING PENDING "$TARGET/after-term-restart/archive"
after_head after-term-prefix-sha;   after_rec after-term-prefix-sha   CHANGE_APPROACH PENDING-REPAIR-000 4100
after_head after-term-prefix-bytes; after_rec after-term-prefix-bytes CUT_SCOPE       c003 PENDING-REPAIR-000
# The same refused after value under a citation no operator typed: the record has a second failure, so filling it lifts nothing.
after_head after-term-falsecite
record "$TARGET/after-term-falsecite/s1-resolution-p2.md" s1-adversarial-p2.md CHANGE_APPROACH c002 PENDING-REPAIR-000 4000 4100 \
  "reframed the disputed section" '2026-07-12T03:00:00Z | "Ship the brief exactly as it stands"'
# A verification pass followed. after-next-filled is the accepting twin of every UNFILLED case here.
after_head after-next-filled;   after_rec after-next-filled   CHANGE_APPROACH c003 4100;    after_p3 after-next-filled c003
after_head after-next-pending;  after_rec after-next-pending  CHANGE_APPROACH PENDING 4100; after_p3 after-next-pending c003
after_head after-next-bytes;    after_rec after-next-bytes    CUT_SCOPE c003 PENDING;       after_p3 after-next-bytes c003
after_head after-next-mismatch; after_rec after-next-mismatch CHANGE_APPROACH c009 4100;    after_p3 after-next-mismatch c003
# No artifact_sha on the verification pass: nothing to compare, exempt. One property from after-next-mismatch.
after_head after-next-nosha;    after_rec after-next-nosha    CHANGE_APPROACH c009 4100;    after_p3 after-next-nosha NOSHA
# The verification pass read the BEFORE bytes: the pass is what must be redone, not the record.
after_head after-next-unrepaired; after_rec after-next-unrepaired CHANGE_APPROACH PENDING PENDING; after_p3 after-next-unrepaired c002
# A sharded artifact: the pass lists `<stem>@<sha>` in ordinal order, the record `<stem>=<sha>` in reverse.
_a=$(printf 'a%.0s' $(seq 64)); _b=$(printf 'b%.0s' $(seq 64)); _c=$(printf 'c%.0s' $(seq 64)); _d=$(printf 'd%.0s' $(seq 64))
for _w in "after-list-match $_d" "after-list-mismatch $_a"; do
  after_head "${_w% *}" "story-1-a@$_a story-2-b@$_b"
  after_rec "${_w% *}" CHANGE_APPROACH "story-2-b=${_w#* } story-1-a=$_c" 4100 "" "story-2-b=$_b story-1-a=$_a"
  after_p3 "${_w% *}" "story-1-a@$_c story-2-b@$_d"
done
unset _a _b _c _d _w
# REVERT_REPAIR back to p1's bytes (c001). read-ok: the pass read them. read-other: it read bytes no earlier pass
# notarized, so its sha is not the value to write. pending: the pass read them and the record was never filled.
after_head after-revert-read-ok;    after_rec after-revert-read-ok    REVERT_REPAIR c001 4100;    after_p3 after-revert-read-ok c001
after_head after-revert-read-other; after_rec after-revert-read-other REVERT_REPAIR c001 4100;    after_p3 after-revert-read-other c005
after_head after-revert-pending;    after_rec after-revert-pending    REVERT_REPAIR PENDING 4100; after_p3 after-revert-pending c001
# A record on a pass that neither hard-blocks, stalls nor caps: no arm reads it at the gate. pending and filled differ
# in the after values alone; the delegated repair records keep arm H quiet, so the after-state is the only finding.
for _w in "pending PENDING PENDING" "filled c003 4100"; do
  set -- $_w; _n="after-unread-$1"; mkdir -p "$TARGET/$_n"
  pass "$TARGET/$_n/s1-adversarial-p1.md" 1 2 1 3 EXIT_CONDITION_NOT_MET 2 c001
  pass "$TARGET/$_n/s1-adversarial-p2.md" 2 1 1 2 EXIT_CONDITION_NOT_MET 1 c002
  after_rec "$_n" CHANGE_APPROACH "$2" "$3"; after_p3 "$_n" c003 MET
  repair "$TARGET/$_n/s1-brief-repair-p1.md"; repair "$TARGET/$_n/s1-brief-repair-p2.md"
done
set --; unset _w _n
# The verification pass MET: the gate would close the series over an unfilled record.
after_head after-met-pending; after_rec after-met-pending CHANGE_APPROACH PENDING PENDING; after_p3 after-met-pending c003 MET
after_head after-met-filled;  after_rec after-met-filled  CHANGE_APPROACH c003 4100;       after_p3 after-met-filled c003 MET
# Two unanchored releases, the second on the terminal p4: over the ceiling. The three differ only in the after values.
#   unfilled  p2's record PENDING with p3 behind it, p4's PENDING -> UNFILLED, never CEILING
#   filled    p2's record filled, p4's PENDING                     -> CEILING
#   refused   p2's record filled, p4's after value refused         -> CEILING still: a refused after-state is a
#             release all the same, so leaving a record unfilled never lowers the count
for _w in "unfilled PENDING PENDING" "filled c003 PENDING" "refused c003 PENDING-REPAIR-000"; do
  set -- $_w; _n="after-ceiling-$1"
  after_head "$_n"; after_rec "$_n" CHANGE_APPROACH "$2" 4100; after_p3 "$_n" c003
  pass "$TARGET/$_n/s1-adversarial-p4.md" 4 2 1 2 DIVERGENT_HARD_BLOCK 2 c004
  record "$TARGET/$_n/s1-resolution-p4.md" s1-adversarial-p4.md CHANGE_APPROACH c004 "$3" 4100 4200 \
    "reframed it again" "$AFTER_A4"
done
set --; unset _w _n
# CUT_SCOPE's second proof: the bytes GREW, and scope_delta quotes a span of the snapshot p4 reviewed. Two releases, so a
# record of an unanchored kind on p4 is over the ceiling. One property apart:
#   gone     the 43-byte quoted span is in the before snapshot and not in the after one -> the cut stands
#   kept     the quoted 43-byte span is still there, and the one that did go is 15 bytes -> refused
#   relabel  `gone` with its kind reading CHANGE_APPROACH -> CEILING
#   nosnap   `gone` with no snapshot of the reviewed bytes, the cut subject on disk -> the byte rule alone, refused
#   recovered  `nosnap` in a git repository whose history holds the reviewed bytes -> the cut stands
#   moved    two files: the span left the first and is in the SECOND after the repair -> not removed, refused
_b='The contested withdrawal window clause here'; _k='A short goner'
printf 'Kept line.\n%s\n%s.\n' "$_b" "$_k" > "$TARGET/.cut-before"
printf 'Kept line.\nA replacement paragraph that is longer than both of the lines it stands in for.\n' > "$TARGET/.cut-gone"
printf 'Kept line.\n%s\nA replacement paragraph that is longer than the line it stands in for.\n' "$_b" > "$TARGET/.cut-kept"
_s0="$(shasum -a 256 < "$TARGET/.cut-before")"; _s0="${_s0%% *}"
for _w in "gone CUT_SCOPE" "kept CUT_SCOPE" "relabel CHANGE_APPROACH" "nosnap CUT_SCOPE" "recovered CUT_SCOPE"; do
  set -- $_w; _n="after-cut-$1"; _f="$TARGET/.cut-gone"; [ "$1" != kept ] || _f="$TARGET/.cut-kept"
  _s1="$(shasum -a 256 < "$_f")"; _s1="${_s1%% *}"
  after_head "$_n"; after_rec "$_n" CHANGE_APPROACH c003 4100; after_p3 "$_n" c003; mkdir -p "$TARGET/$_n/adversarial-snapshots"
  case "$1" in
    recovered)
      cp "$TARGET/.cut-before" "$TARGET/$_n/product-brief.md"
      ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
        cd "$TARGET/$_n" && git init -q . >/dev/null && git add product-brief.md \
          && git -c user.email=fixture@example.invalid -c user.name=fixture -c commit.gpgsign=false \
               -c core.hooksPath=/dev/null -c maintenance.auto=false commit -q -m reviewed ) || exit 1 ;;
  esac
  case "$1" in
    nosnap|recovered) cp "$_f" "$TARGET/$_n/product-brief.md" ;;
    *) cp "$TARGET/.cut-before" "$TARGET/$_n/adversarial-snapshots/$_s0" ;;
  esac
  cp "$_f" "$TARGET/$_n/adversarial-snapshots/$_s1"
  pass "$TARGET/$_n/s1-adversarial-p4.md" 4 2 1 2 DIVERGENT_HARD_BLOCK 2 "$_s0"
  record "$TARGET/$_n/s1-resolution-p4.md" s1-adversarial-p4.md "$2" "$_s0" "$_s1" 70 91 \
    "removed \"$_b\" and \"$_k.\"" "$AFTER_A4"
done
_n=after-cut-moved
after_head "$_n"; after_rec "$_n" CHANGE_APPROACH c003 4100; after_p3 "$_n" c003; mkdir -p "$TARGET/$_n/adversarial-snapshots"
printf 'Other line.\n' > "$TARGET/.cut-other"; printf 'Other line.\n%s\n' "$_b" > "$TARGET/.cut-moved"
_s1=""
for _w in before other gone moved; do
  _f="$(shasum -a 256 < "$TARGET/.cut-$_w")"; _f="${_f%% *}"; cp "$TARGET/.cut-$_w" "$TARGET/$_n/adversarial-snapshots/$_f"
  _s1="$_s1 $_f"
done
set -- $_s1
pass "$TARGET/$_n/s1-adversarial-p4.md" 4 2 1 2 DIVERGENT_HARD_BLOCK 2 "s1=$1 s2=$2"
record "$TARGET/$_n/s1-resolution-p4.md" s1-adversarial-p4.md CUT_SCOPE "s1=$1 s2=$2" "s1=$3 s2=$4" 82 147 \
  "removed \"$_b\"" "$AFTER_A4"
set --; unset _w _n _f _b _k _s0 _s1
# REOPEN_AFTER_MET takes no PENDING: `reopen-recorded` with its record's after sha unfilled.
mkdir -p "$TARGET/after-reopen"; cp "$TARGET"/reopen-recorded/*.md "$TARGET/after-reopen/"
record "$TARGET/after-reopen/s1-resolution-p2.md" s1-adversarial-p2.md REOPEN_AFTER_MET ccc1 PENDING 4000 4300 \
  "advanced elicitation edited the artifact after it was notarised" \
  '2026-07-12T03:00:00Z | "re-open the series and carry the elicitation edits"'

# =============================================================================
# THE MAJOR SPLIT -- findings_major_underived.
#
# `adversary.md` grades an underived factual claim a MAJOR "whether or not you can yet
# falsify it", and the exit condition reads findings_major. So UNPROVEN blocked the exit
# exactly as hard as WRONG, and the discharge for unproven is to ADD a derivation -- an
# edit, which is what the next pass reviews. The split lets an underived-but-unfalsified
# MAJOR be RECORDED without blocking; a MAJOR shown WRONG still blocks.
#
# THE FIVE CASES ARE A PARTITION OF THE WAYS THIS CAN GO WRONG, and the last one is the
# migration proof.
#
# ALL FIVE CARRY SEVEN MAJORs, NOT THREE, AND THE COUNT IS WHAT MAKES THEM DISCRIMINATE.
# At MAJOR_EXIT_CEILING=3 a residue of three MAJORs meets the exit condition whether or not
# any of them is underived -- so seeded at 3 these cases would all pass for a reason that has
# nothing to do with the split, and `underived-exits` in particular would score a MET against
# a validator that ignored findings_major_underived entirely. Above the ceiling the SPLIT is
# the only thing that can produce a legal MET, which is the property the partition is for.
# =============================================================================

# All seven MAJORs are underived: 0 blocking, so MET is the honest verdict.
mkdir -p "$TARGET/underived-exits"
pass "$TARGET/underived-exits/s1-adversarial-p1.md" 1 2 3 1 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/underived-exits/s1-adversarial-p2.md" 2 0 7 1 EXIT_CONDITION_MET     0 NOSHA "" "" 7
repair "$TARGET/underived-exits/s1-brief-repair-p1.md"

# TWO of seven underived: FIVE blocking MAJORs remain -- above the ceiling -- so MET is a
# false convergence.
# This is the arm that stops the split becoming a free exit.
mkdir -p "$TARGET/underived-partial-blocks"
pass "$TARGET/underived-partial-blocks/s1-adversarial-p1.md" 1 2 3 1 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/underived-partial-blocks/s1-adversarial-p2.md" 2 0 7 1 EXIT_CONDITION_MET     0 NOSHA "" "" 2
repair "$TARGET/underived-partial-blocks/s1-brief-repair-p1.md"

# The partition EXCEEDS the whole: 8 underived of 7 MAJOR. Refused rather than clamped --
# inflating this field is the single edit that would buy EXIT_CONDITION_MET outright.
mkdir -p "$TARGET/underived-exceeds"
pass "$TARGET/underived-exceeds/s1-adversarial-p1.md" 1 2 3 1 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/underived-exceeds/s1-adversarial-p2.md" 2 0 7 1 EXIT_CONDITION_MET     0 NOSHA "" "" 8
repair "$TARGET/underived-exceeds/s1-brief-repair-p1.md"

# 0 blocking and it still stamps NOT_MET -- the S289 pass-4 shape, one level down. The
# residue IS the exit condition and the field the gate reads must say so.
mkdir -p "$TARGET/underived-refuses"
pass "$TARGET/underived-refuses/s1-adversarial-p1.md" 1 2 3 1 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/underived-refuses/s1-adversarial-p2.md" 2 0 7 1 EXIT_CONDITION_NOT_MET 0 NOSHA "" "" 7
repair "$TARGET/underived-refuses/s1-brief-repair-p1.md"

# THE MIGRATION PROOF: the SAME residue with NO field at all still blocks. Absent means
# ZERO here -- the opposite of prior_scope's default, and the reason no block written
# before this field existed can change verdict.
mkdir -p "$TARGET/underived-absent-still-blocks"
pass "$TARGET/underived-absent-still-blocks/s1-adversarial-p1.md" 1 2 3 1 EXIT_CONDITION_NOT_MET 2 NOSHA
pass "$TARGET/underived-absent-still-blocks/s1-adversarial-p2.md" 2 0 7 1 EXIT_CONDITION_MET     0 NOSHA
repair "$TARGET/underived-absent-still-blocks/s1-brief-repair-p1.md"

# =============================================================================
# THE EXIT CEILING -- 0 CRITICAL and at most 3 BLOCKING MAJOR.
# =============================================================================
# The criteria used to be 0 CRITICAL / 0 MAJOR and were the literal `0` written into arm B
# twice and arm E's accumulator once. They are now CRITICAL_EXIT_CEILING /
# MAJOR_EXIT_CEILING in the validator, and these four cases are the seed that discriminates
# the new value from the old one. Three of the four are RED against the previous validator,
# which is what makes them a test of the change rather than a restatement of it.
#
# THE BOUNDARY IS SEEDED ON BOTH SIDES OF ITSELF, IN THE SAME DIRECTORY SET. A ceiling
# asserted only from below is satisfied by "any MAJOR count converges", and one asserted
# only from above is satisfied by the old zero. AT the limit must PASS and ONE ABOVE it must
# FAIL, or the number 3 is not established -- only the existence of some ceiling is.

# AT the ceiling: 0C and exactly 3 blocking MAJOR, stamped MET. MUST PASS.
# This is the headline case and the one the operator's change is for. Against the previous
# validator it is RED: arm B refused any nonzero blocking MAJOR under a MET.
mkdir -p "$TARGET/ceiling-at-limit"
pass "$TARGET/ceiling-at-limit/s1-adversarial-p1.md" 1 2 6 1 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/ceiling-at-limit/s1-adversarial-p2.md" 2 0 3 2 EXIT_CONDITION_MET     0 NOSHA
repair "$TARGET/ceiling-at-limit/s1-brief-repair-p1.md"

# ONE ABOVE the ceiling: 0C and 4 blocking MAJOR, stamped MET. MUST FAIL (B).
# The over-fire control. Without it the case above is satisfied by a validator that dropped
# the MAJOR half of arm B altogether, which is a strictly larger change than the one asked
# for and would read identically on every other case in this fixture.
mkdir -p "$TARGET/ceiling-above-limit"
pass "$TARGET/ceiling-above-limit/s1-adversarial-p1.md" 1 2 6 1 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/ceiling-above-limit/s1-adversarial-p2.md" 2 0 4 2 EXIT_CONDITION_MET     0 NOSHA
repair "$TARGET/ceiling-above-limit/s1-brief-repair-p1.md"

# A MID-CYCLE NOT_MET BELOW THE CEILING IS LEGAL, AND THIS IS THE REGRESSION GUARD.
# 0C / 2 blocking MAJOR at p2, stamped NOT_MET, terminal MET at p3. MUST PASS.
#
# THIS EXACT SHAPE IS 32 OF THE REFERENCE CONSUMER'S 75 ADVERSARIAL SERIES. The first cut of
# the ceiling made arm B a biconditional -- NOT_MET at or below the ceiling was an error -- and
# driven over that consumer's own history it turned all 32 from PASS to FAIL, with 0 going the
# other way. Every one was a mid-cycle pass stamping NOT_MET at 1-3 blocking MAJOR, correct
# under the criteria in force when it was written. The ceiling LICENSES an exit; it does not
# compel one, so declining it is the reviewer's call and not an error. If this case ever goes
# red, the biconditional is back and every consumer's history is retroactively non-conforming.
mkdir -p "$TARGET/ceiling-midcycle-below"
pass "$TARGET/ceiling-midcycle-below/s1-adversarial-p1.md" 1 2 6 1 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/ceiling-midcycle-below/s1-adversarial-p2.md" 2 0 2 2 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/ceiling-midcycle-below/s1-adversarial-p3.md" 3 0 0 2 EXIT_CONDITION_MET     0 NOSHA
repair "$TARGET/ceiling-midcycle-below/s1-brief-repair-p1.md"
repair "$TARGET/ceiling-midcycle-below/s1-brief-repair-p2.md"

# A PLATEAU BELOW THE CEILING IS NOT A STALL -- the arm E half of the reconciliation.
# 0C / 2 blocking MAJOR held flat across p2, p3 and p4, then a CRITICAL at p5 diverges. The
# divergence is there so the terminal verdict is NOT EXIT_CONDITION_MET, because a MET terminal
# SUPPRESSES arm E and would make this case silent for the wrong reason.
#
# Under the OLD accumulator (any nonzero blocking MAJOR) the run reaches STALL_PEAK 2 against
# K=2 and arm E fires. Under the new one it never starts: the exit at 1-3 is OPEN, so the cycle
# is not one that cannot terminate, which is the only thing arm E is for.
#
# THE EXIT CODE PROVES NOTHING HERE -- arms C and D fire on the divergence either way -- so
# run.sh asserts on the MESSAGE, in three parts: C must speak, E must be SILENT, and B must be
# SILENT. The last of those is the same regression guard as the case above, seeded on a plateau
# rather than a single pass, because a biconditional would fire on all three plateau passes.
mkdir -p "$TARGET/ceiling-plateau-below"
pass "$TARGET/ceiling-plateau-below/s1-adversarial-p1.md" 1 2 6 1 EXIT_CONDITION_NOT_MET 1 NOSHA
pass "$TARGET/ceiling-plateau-below/s1-adversarial-p2.md" 2 0 2 3 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/ceiling-plateau-below/s1-adversarial-p3.md" 3 0 2 3 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/ceiling-plateau-below/s1-adversarial-p4.md" 4 0 2 3 EXIT_CONDITION_NOT_MET 0 NOSHA
pass "$TARGET/ceiling-plateau-below/s1-adversarial-p5.md" 5 2 0 1 DIVERGENT_HARD_BLOCK   2 NOSHA
# p1->p2 and p4->p5 both FALL, so arm H owns those two transitions and wants a record for each.
# Seeded, deliberately: without them arm H fires and this case reports two findings that have
# nothing to do with the ceiling.
repair "$TARGET/ceiling-plateau-below/s1-brief-repair-p1.md"
repair "$TARGET/ceiling-plateau-below/s1-brief-repair-p4.md"

# --- ARM K: the SHARD arm keys on the TERMINAL pass ---------------------------------------
# Arm K first shipped reading EVERY pass of a post-stamp series, so one whole-subject pass
# failed its series forever: its own remedy -- re-run sharded, written as the next pass
# number -- added a sharded pass and left the unsharded one on disk to be re-read. These three
# cases pin the terminal keying from both sides and the legacy PENDING branch beside them.
#
# Each case is its OWN git repository, because arm K dates the series against the first
# commit stamping `.claude/.ai-dlc-version` at its release, walking up from the pass file.
# The git environment a hook exports is unset first, exactly as the validator does, or the
# stamp commit would land in whatever repository is running this seed. `pass()` hardcodes a
# single-file artifact, so the block below is written here, shaped on what
# merge-adversarial-shards.sh emits (`shard_tool_use_ids:` with no space, then
# ` <ordinal>=<id> ... cross=<id>`).
k_world() {  # $1 case dir -> a repo stamped at 0.663.0, 2026-09-29T10:00:00Z, two stories
  mkdir -p "$1/.claude" "$1/stories"
  printf 'version: 0.663.0\n' > "$1/.claude/.ai-dlc-version"
  printf 'a\n' > "$1/stories/story-1-a.md"
  printf 'b\n' > "$1/stories/story-2-b.md"
  ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
    cd "$1" || exit 1
    git init -q . >/dev/null
    git add .claude/.ai-dlc-version
    GIT_COMMITTER_DATE=2026-09-29T10:00:00Z GIT_AUTHOR_DATE=2026-09-29T10:00:00Z \
      git -c user.email=fixture@example.invalid -c user.name=fixture -c commit.gpgsign=false \
          -c core.hooksPath=/dev/null commit -q -m stamp >/dev/null
  ) || { echo "seed.sh: k_world could not build the stamped repo at $1" >&2; exit 1; }
}
k_pass() {  # $1 file  $2 n  $3 major  $4 verdict  $5 invoked_at  $6 shard ids ("" = unsharded)
  {
    printf '# stories -- adversarial pass %s\n\n' "$2"
    printf '<!-- SKILL_INVOCATION_PROVENANCE v1\n'
    printf 'skill: ai-dlc-adversary-review\n'
    printf 'invoked_at: %s\n' "$5"
    printf 'tool_use_id: toolu_fixture_k%s\n' "$2"
    [ -n "$6" ] && printf 'shard_tool_use_ids:%s\n' "$6"
    printf 'mode: subagent\n'
    printf 'lead_role: architect\n'
    printf 'artifact: stories/\n'
    printf 'findings_critical: 0\n'
    printf 'findings_critical_prior_scope: 0\n'
    printf 'findings_major: %s\n' "$3"
    printf 'findings_major_underived: 0\n'
    printf 'findings_minor: 0\n'
    printf 'verdict: %s\n' "$4"
    printf 'SKILL_INVOCATION_PROVENANCE_END -->\n'
  } > "$1"
}
K_IDS=' 1=toolu_fixture_s1 2=toolu_fixture_s2 cross=toolu_fixture_x'

# shard-recovered -- THE RECOVERY. p1 is a whole-subject pass after the stamp; p2 is the
# sharded merge the remedy prescribes, MET, with the repair record arm H owes for the fall
# from 5 MAJOR to 0. Must PASS. Under every-pass keying it fails on p1 forever.
k_world "$TARGET/shard-recovered"
k_pass "$TARGET/shard-recovered/stories-adversarial-p1.md" 1 5 EXIT_CONDITION_NOT_MET 2026-09-29T11:00:00Z ""
k_pass "$TARGET/shard-recovered/stories-adversarial-p2.md" 2 0 EXIT_CONDITION_MET     2026-09-29T12:00:00Z "$K_IDS"
repair "$TARGET/shard-recovered/stories-repair-p1.md"

# shard-recovered-call -- THE LOCAL-MODEL LEAD (BL-597): the same recovery, every shard id in the
# `call_` shape a local model's harness writes into a subagent meta. Must PASS; a toolu_-only arm K
# read the merged line as carrying no ids. shard-recovered-xyz is its control: ids in no declared
# shape, which arm K must still FAIL.
K_IDS_CALL=' 1=call_00000000000000000000000000000001 2=call_00000000000000000000000000000002 cross=call_00000000000000000000000000000003'
k_world "$TARGET/shard-recovered-call"
k_pass "$TARGET/shard-recovered-call/stories-adversarial-p1.md" 1 5 EXIT_CONDITION_NOT_MET 2026-09-29T11:00:00Z ""
k_pass "$TARGET/shard-recovered-call/stories-adversarial-p2.md" 2 0 EXIT_CONDITION_MET     2026-09-29T12:00:00Z "$K_IDS_CALL"
repair "$TARGET/shard-recovered-call/stories-repair-p1.md"
k_world "$TARGET/shard-recovered-xyz"
k_pass "$TARGET/shard-recovered-xyz/stories-adversarial-p1.md" 1 5 EXIT_CONDITION_NOT_MET 2026-09-29T11:00:00Z ""
k_pass "$TARGET/shard-recovered-xyz/stories-adversarial-p2.md" 2 0 EXIT_CONDITION_MET     2026-09-29T12:00:00Z ' 1=xyz_1 2=xyz_2 cross=xyz_3'
repair "$TARGET/shard-recovered-xyz/stories-repair-p1.md"

# shard-terminal-unsharded -- THE OFFENDER, one property from the case above: the sharding is
# on p1 and the TERMINAL pass is the whole-subject one. Must FAIL (K). A validator keyed on the
# FIRST pass, or on "any pass is sharded", passes it.
k_world "$TARGET/shard-terminal-unsharded"
k_pass "$TARGET/shard-terminal-unsharded/stories-adversarial-p1.md" 1 5 EXIT_CONDITION_NOT_MET 2026-09-29T11:00:00Z "$K_IDS"
k_pass "$TARGET/shard-terminal-unsharded/stories-adversarial-p2.md" 2 0 EXIT_CONDITION_MET     2026-09-29T12:00:00Z ""
repair "$TARGET/shard-terminal-unsharded/stories-repair-p1.md"

# shard-legacy -- the series OPENED before the stamp (09:00 < 10:00), both passes unsharded.
# PENDING, printed and not counted: the date branch, not the no-stamp branch, because the
# repo carries the stamp.
k_world "$TARGET/shard-legacy"
k_pass "$TARGET/shard-legacy/stories-adversarial-p1.md" 1 5 EXIT_CONDITION_NOT_MET 2026-09-29T09:00:00Z ""
k_pass "$TARGET/shard-legacy/stories-adversarial-p2.md" 2 0 EXIT_CONDITION_MET     2026-09-29T12:00:00Z ""
repair "$TARGET/shard-legacy/stories-repair-p1.md"

# --- ARM K2: the SECTIONS arm -- one shardable document, reviewed whole ---------------------
# Each case is its OWN git repository stamped at K2's release, for arm K's reason. The pass is
# a single MET pass at zero counts, so no other arm has anything to say and every cell below is
# K2's alone. `artifact:` names a FILE beside the pass, which arm K's directory resolver cannot
# see, so arm K stays silent on every one of them. The shardable document has four balanced
# `## ` sections; the SERIAL one has a single `## ` heading, which partition-document.sh maps
# to exit 3. `artifact_sha` is the document's own sha256 except where the case moves it.
k2_world() {  # $1 case dir  $2 serial|shardable -> a repo stamped at 0.665.0, 2026-09-29T10:00:00Z
  mkdir -p "$1/.claude"
  printf 'version: 0.665.0\n' > "$1/.claude/.ai-dlc-version"
  if [ "$2" = serial ]; then
    printf '# PRD\n\n## Only\n\none\ntwo\nthree\n' > "$1/prd.md"
  else
    printf '# PRD\n\n## One\n\nalpha alpha\n\n## Two\n\nbravo bravo\n\n## Three\n\ncharlie charlie\n\n## Four\n\ndelta delta\n' > "$1/prd.md"
  fi
  ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
    cd "$1" || exit 1
    git init -q . >/dev/null
    git add .claude/.ai-dlc-version
    GIT_COMMITTER_DATE=2026-09-29T10:00:00Z GIT_AUTHOR_DATE=2026-09-29T10:00:00Z \
      git -c user.email=fixture@example.invalid -c user.name=fixture -c commit.gpgsign=false \
          -c core.hooksPath=/dev/null commit -q -m stamp >/dev/null
  ) || { echo "seed.sh: k2_world could not build the stamped repo at $1" >&2; exit 1; }
}
k2_sha() {
  if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1
  else sha256sum "$1" | cut -d' ' -f1; fi
}
k2_pass() {  # $1 case dir  $2 invoked_at  $3 artifact_sha  $4 shard ids ("" = whole-document)
  {
    printf '# prd -- adversarial pass 1\n\n'
    printf '<!-- SKILL_INVOCATION_PROVENANCE v1\n'
    printf 'skill: ai-dlc-adversary-review\n'
    printf 'invoked_at: %s\n' "$2"
    printf 'tool_use_id: toolu_fixture_k2\n'
    [ -n "$4" ] && printf 'shard_tool_use_ids:%s\n' "$4"
    printf 'mode: subagent\n'
    printf 'lead_role: pm\n'
    printf 'artifact: prd.md\n'
    printf 'artifact_sha: %s\n' "$3"
    printf 'findings_critical: 0\n'
    printf 'findings_critical_prior_scope: 0\n'
    printf 'findings_major: 0\n'
    printf 'findings_major_underived: 0\n'
    printf 'findings_minor: 0\n'
    printf 'verdict: EXIT_CONDITION_MET\n'
    printf 'SKILL_INVOCATION_PROVENANCE_END -->\n'
  } > "$1/prd-adversarial-p1.md"
}
K2_IDS=' 1=toolu_fixture_d1 2=toolu_fixture_d2 cross=toolu_fixture_dx'

# k2-shardable-post -- THE OFFENDER: a whole-document pass over a shardable document, the
# series opened after the stamp, disk bytes == notarized bytes. Must FAIL (K2).
k2_world "$TARGET/k2-shardable-post" shardable
k2_pass "$TARGET/k2-shardable-post" 2026-09-29T11:00:00Z "$(k2_sha "$TARGET/k2-shardable-post/prd.md")" ""

# k2-shardable-pre -- the same bytes, the series opened BEFORE the stamp. PENDING (Legacy).
k2_world "$TARGET/k2-shardable-pre" shardable
k2_pass "$TARGET/k2-shardable-pre" 2026-09-29T09:00:00Z "$(k2_sha "$TARGET/k2-shardable-pre/prd.md")" ""

# k2-serial -- one `##` section, so the map says SERIAL: Rule 28's exception 4. Passes, silent.
k2_world "$TARGET/k2-serial" serial
k2_pass "$TARGET/k2-serial" 2026-09-29T11:00:00Z "$(k2_sha "$TARGET/k2-serial/prd.md")" ""

# k2-sharded -- the offender with the merge's `shard_tool_use_ids:` line. Passes, silent.
k2_world "$TARGET/k2-sharded" shardable
k2_pass "$TARGET/k2-sharded" 2026-09-29T11:00:00Z "$(k2_sha "$TARGET/k2-sharded/prd.md")" "$K2_IDS"

# k2-sha-moved -- the offender after a repair wrote the document: the pass notarized bytes
# that are no longer on disk. PENDING, never judged on unreviewed bytes.
k2_world "$TARGET/k2-sha-moved" shardable
k2_pass "$TARGET/k2-sha-moved" 2026-09-29T11:00:00Z "$(k2_sha "$TARGET/k2-sha-moved/prd.md")" ""
printf '\n## Five\n\necho echo\n' >> "$TARGET/k2-sha-moved/prd.md"

# BL-1208: the carry-over evaluation's pass 2 and later are ONE final adversary (steps/carry-over-evaluation.md), so K2
# owes them no shard ids; its pass 1 and every other series stay owed. One builder, the stem, the document and the
# pass count the only differences: <stem>-adversarial-p1 sharded (one MAJOR, NOT_MET, a repair record) then a single
# whole-document p2 (MET); npass 1 is a single whole-document MET p1.
k2c_pass() {  # $1 dir $2 stem $3 n $4 invoked_at $5 doc $6 ids ("" = whole-document) $7 maj $8 verdict
  {
    printf '# %s -- adversarial pass %s\n\n<!-- SKILL_INVOCATION_PROVENANCE v1\nskill: ai-dlc-adversary-review\n' "$2" "$3"
    printf 'invoked_at: %s\ntool_use_id: toolu_fixture_k2c_p%s\n' "$4" "$3"
    [ -n "$6" ] && printf 'shard_tool_use_ids:%s\n' "$6"
    printf 'mode: subagent\nlead_role: pm\nartifact: %s\nartifact_sha: %s\n' "$5" "$(k2_sha "$1/$5")"
    printf 'findings_critical: 0\nfindings_critical_prior_scope: 0\nfindings_major: %s\nfindings_major_underived: 0\nfindings_minor: 0\n' "$7"
    printf 'verdict: %s\nSKILL_INVOCATION_PROVENANCE_END -->\n' "$8"
  } > "$1/$2-adversarial-p$3.md"
}
k2c_case() {  # $1 case $2 stem $3 doc $4 npass $5 pass-1 shape: sharded (default) | single | serial-then-grown
  local d="$TARGET/$1" ids="$K2_IDS"
  k2_world "$d" shardable
  [ "$3" = prd.md ] || cp "$d/prd.md" "$d/$3"
  if [ "$4" -eq 1 ]; then
    k2c_pass "$d" "$2" 1 2026-09-29T11:00:00Z "$3" "" 0 EXIT_CONDITION_MET
    return 0
  fi
  [ "${5:-sharded}" = sharded ] || ids=""
  if [ "${5:-}" = serial-then-grown ]; then  # pass 1 reviewed a one-section document (the map says SERIAL), committed; then it grew
    cp "$TARGET/k2-serial/prd.md" "$d/$3"
  fi
  k2c_pass "$d" "$2" 1 2026-09-29T11:00:00Z "$3" "$ids" 1 EXIT_CONDITION_NOT_MET
  printf '# Repair record\n\n### F1 -- MAJOR\n- disposition: repaired\n- edit: %s:5\n- derivation:\n    $ grep -c "alpha" %s\n    1\n- claim now asserted: one site\n' "$3" "$3" > "$d/$2-repair-p1.md"
  if [ "${5:-}" = serial-then-grown ]; then
    ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
      cd "$d" || exit 1
      git add -A . >/dev/null || exit 1
      GIT_COMMITTER_DATE=2026-09-29T11:30:00Z GIT_AUTHOR_DATE=2026-09-29T11:30:00Z \
        git -c user.email=fixture@example.invalid -c user.name=fixture -c commit.gpgsign=false \
            -c core.hooksPath=/dev/null commit -q -m "pass 1 over the one-section document" >/dev/null
    ) || { echo "seed.sh: k2c_case could not commit the pass-1 bytes at $d" >&2; exit 1; }
    cp "$TARGET/k2-sharded/prd.md" "$d/$3"
  fi
  k2c_pass "$d" "$2" 2 2026-09-29T12:00:00Z "$3" "" 0 EXIT_CONDITION_MET
}
k2c_case k2-coe-p2 coe carry-over-evaluation.md 2
k2c_case k2-coe-p1u coe carry-over-evaluation.md 2 single
k2c_case k2-coe-p1s coe carry-over-evaluation.md 2 serial-then-grown
k2c_case k2-coe-p1 coe carry-over-evaluation.md 1
k2c_case k2-noncoe-p2 prd prd.md 2

# --- ARM J2: TERMINAL DRIFT -- a notarized sprint artifact moved after MET ------------------
# Each case is its OWN git repository with TWO stamp commits: 0.663.0 at 09:00 (at or above
# arm K's release, below J2's) and 0.669.0 at 10:00 (J2's). A series opened at 11:00 is owed;
# one opened at 09:30 is legacy under J2's release and would be owed under K's -- the one world
# in which a J2 that forgot to rebind K_RELEASE reads a different stamp. The subject is a
# SPEC.md at the consumer's real path, one `##` section so partition-document.sh calls it SERIAL
# and arm K2 stays silent on the terminal pass. Pass files and repair records sit in
# `_bmad-output/planning-artifacts/s1/`, where the gate reads them.
j2_spec() {  # $1 version -> SPEC.md bytes; each version one line longer
  printf '# SPEC\n\n## Capabilities\n\n'
  i=1; while [ "$i" -le "$1" ]; do printf 'CAP-%s intent, revision %s\n' "$i" "$1"; i=$((i + 1)); done
}
j2_world() {  # $1 case dir -> the repo, with SPEC.md at v1
  mkdir -p "$1/.claude" "$1/_bmad-output/specs/s1/x" "$1/_bmad-output/planning-artifacts/s1"
  j2_spec 1 > "$1/_bmad-output/specs/s1/x/SPEC.md"
  ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
    cd "$1" || exit 1
    git init -q . >/dev/null
    for st in '0.663.0 2026-09-29T09:00:00Z' '0.669.0 2026-09-29T10:00:00Z'; do
      printf 'version: %s\n' "${st% *}" > .claude/.ai-dlc-version
      git add .claude/.ai-dlc-version
      GIT_COMMITTER_DATE="${st#* }" GIT_AUTHOR_DATE="${st#* }" \
        git -c user.email=fixture@example.invalid -c user.name=fixture -c commit.gpgsign=false \
            -c core.hooksPath=/dev/null commit -q -m "stamp ${st% *}" >/dev/null || exit 1
    done
  ) || { echo "seed.sh: j2_world could not build the stamped repo at $1" >&2; exit 1; }
}
j2_v() {  # $1 case dir  $2 version -> the sha256 of that version
  j2_spec "$2" > "$1/.v$2"; k2_sha "$1/.v$2"; rm -f "$1/.v$2"
}
j2_pass() {  # $1 case dir  $2 n  $3 invoked_at  $4 artifact_sha  $5 resolves ("" = none)  $6 artifact
  {
    printf '# spec -- adversarial pass %s\n\n' "$2"
    printf '<!-- SKILL_INVOCATION_PROVENANCE v1\n'
    printf 'skill: ai-dlc-adversary-review\n'
    printf 'invoked_at: %s\n' "$3"
    printf 'tool_use_id: toolu_fixture_j2p%s\n' "$2"
    printf 'mode: subagent\n'
    printf 'lead_role: pm\n'
    printf 'artifact: %s\n' "${6:-_bmad-output/specs/s1/x/SPEC.md}"
    printf 'artifact_sha: %s\n' "$4"
    [ -n "$5" ] && printf 'resolves_divergence: %s\n' "$5"
    printf 'findings_critical: 0\n'
    printf 'findings_critical_prior_scope: 0\n'
    printf 'findings_major: 0\n'
    printf 'findings_major_underived: 0\n'
    printf 'findings_minor: 0\n'
    printf 'verdict: EXIT_CONDITION_MET\n'
    printf 'SKILL_INVOCATION_PROVENANCE_END -->\n'
  } > "$1/_bmad-output/planning-artifacts/s1/spec-adversarial-p$2.md"
}
# A REPAIR LINK, in the form remediator.md teaches: the record header names the file and its
# whole-file sha256 before and after, then the per-finding block arm H reads. $4 "unstructured"
# drops the derivation line, so the record carries both shas and is still not a link.
j2_link() {  # $1 file  $2 before  $3 after  $4 mode
  {
    printf '# Repair record\n\n'
    printf -- '- artifact: `_bmad-output/specs/s1/x/SPEC.md`\n'
    printf -- '- artifact_sha_before: %s\n' "$2"
    printf -- '- artifact_sha_after: %s\n\n' "$3"
    printf '### G1 — MAJOR\n'
    printf -- '- **disposition:** repaired\n'
    printf -- '- **edit:** `_bmad-output/specs/s1/x/SPEC.md:5`\n'
    [ "${4:-}" = unstructured ] || printf -- '- **derivation:** n/a (no factual claim)\n'
  } > "$1"
}
J2D=_bmad-output/planning-artifacts/s1
j2_disk() {  # $1 case dir  $2 version -> SPEC.md on disk at that version
  j2_spec "$2" > "$1/_bmad-output/specs/s1/x/SPEC.md"
}

# drift-same-bytes -- THE DECOY: the file on disk IS the notarized bytes. PASS, silent.
J2T="$TARGET/drift-same-bytes"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""

# drift-unrecorded -- THE OFFENDER: v1 notarized, v2 on disk, nothing on the record. FAIL (J2).
J2T="$TARGET/drift-unrecorded"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""
j2_disk "$J2T" 2

# drift-pre-stamp -- the offender's bytes, series opened at 09:30: after K's stamp, before J2's.
# PENDING (Legacy). A J2 reading K's release would date it at 09:00 and FAIL it.
J2T="$TARGET/drift-pre-stamp"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T09:30:00Z "$(j2_v "$J2T" 1)" ""
j2_disk "$J2T" 2

# drift-repair-linked -- one structured link v1 -> v2. PASS.
J2T="$TARGET/drift-repair-linked"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""
j2_link "$J2T/$J2D/gate-planning-repair-p1.md" "$(j2_v "$J2T" 1)" "$(j2_v "$J2T" 2)"
j2_disk "$J2T" 2

# drift-repair-chain-two-links -- the consumer's shape: v1 -> v2 -> v3 through two records, the
# SECOND-read record holding the first link, so a walk that reads records in glob order and
# stops is not the walk this passes. PASS.
J2T="$TARGET/drift-repair-chain-two-links"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""
j2_link "$J2T/$J2D/gate-planning-repair-p1.md" "$(j2_v "$J2T" 2)" "$(j2_v "$J2T" 3)"
j2_link "$J2T/$J2D/gate-planning-repair-p2.md" "$(j2_v "$J2T" 1)" "$(j2_v "$J2T" 2)"
j2_disk "$J2T" 3

# drift-chain-broken -- the chain above with its first link missing: v2 -> v3 only. FAIL (J2).
J2T="$TARGET/drift-chain-broken"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""
j2_link "$J2T/$J2D/gate-planning-repair-p1.md" "$(j2_v "$J2T" 2)" "$(j2_v "$J2T" 3)"
j2_disk "$J2T" 3

# drift-repair-fork -- two records both start at v1: p1 v1 -> v3 (the bytes on disk), p2
# v1 -> v2. The glob reads p1 first, so a walk that takes the first link and ignores the second
# reaches the disk sha and PASSES. FAIL (J2), naming both.
J2T="$TARGET/drift-repair-fork"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""
j2_link "$J2T/$J2D/gate-planning-repair-p1.md" "$(j2_v "$J2T" 1)" "$(j2_v "$J2T" 3)"
j2_link "$J2T/$J2D/gate-planning-repair-p2.md" "$(j2_v "$J2T" 1)" "$(j2_v "$J2T" 2)"
j2_disk "$J2T" 3

# drift-repair-unstructured -- the link's two shas are right and it carries no derivation line.
# A record arm H would call unstructured is not a link. FAIL (J2).
J2T="$TARGET/drift-repair-unstructured"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""
j2_link "$J2T/$J2D/gate-planning-repair-p1.md" "$(j2_v "$J2T" 1)" "$(j2_v "$J2T" 2)" unstructured
j2_disk "$J2T" 2

# The REOPEN path. The record is the one _gate-procedures.md teaches, citing the operator turn
# in reopen-session-transcript.jsonl (11:30, after p1 opened the window at 11:00).
J2_AUTH='2026-09-29T11:30:00Z | "re-open it on the record for the CAP-2 wording change"'
j2_reopen() {  # $1 case dir
  record "$1/$J2D/spec-resolution-p1.md" spec-adversarial-p1.md REOPEN_AFTER_MET \
    "$(j2_v "$1" 1)" "$(j2_v "$1" 2)" 120 160 "CAP-2 intent reworded by the architecture step" \
    "$J2_AUTH" "" "" _bmad-output/specs/s1/x/SPEC.md
}
# drift-reopen-verified -- v1 MET, REOPEN v1 -> v2, ONE verify pass notarizing v2. PASS: the
# verify pass is terminal and its sha is the disk sha; arm J validates the record.
J2T="$TARGET/drift-reopen-verified"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""
j2_reopen "$J2T"
j2_pass "$J2T" 2 2026-09-29T12:00:00Z "$(j2_v "$J2T" 2)" spec-resolution-p1.md
j2_disk "$J2T" 2

# drift-reopen-no-verify -- the record written, the verify pass never run. A resolution record
# is not a repair link. FAIL (J2).
J2T="$TARGET/drift-reopen-no-verify"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""
j2_reopen "$J2T"
j2_disk "$J2T" 2

# drift-reopen-after-not-disk -- re-opened and verified at v2, then moved again to v3 with no
# record. The verify pass is terminal and v3 is not what it notarized. FAIL (J2).
J2T="$TARGET/drift-reopen-after-not-disk"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""
j2_reopen "$J2T"
j2_pass "$J2T" 2 2026-09-29T12:00:00Z "$(j2_v "$J2T" 2)" spec-resolution-p1.md
j2_disk "$J2T" 3

# drift-cumulative -- RESIDUE: prd.md is edited by every sprint and is not in the subject. The
# offender's shape over _bmad-output/planning-artifacts/prd.md. PASS, J2 silent.
J2T="$TARGET/drift-cumulative"; j2_world "$J2T"
j2_spec 1 > "$J2T/_bmad-output/planning-artifacts/prd.md"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" "" _bmad-output/planning-artifacts/prd.md
j2_spec 2 > "$J2T/_bmad-output/planning-artifacts/prd.md"

# drift-list -- RESIDUE: the consumer's comma-list spelling, whose FIRST member is an in-subject
# file that moved. A list names several files and one sha each; it is not one file. PASS, silent.
J2T="$TARGET/drift-list"; j2_world "$J2T"
j2_spec 1 > "$J2T/_bmad-output/planning-artifacts/prd.md"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1),$(j2_v "$J2T" 1)" "" \
  "_bmad-output/specs/s1/x/SPEC.md,_bmad-output/planning-artifacts/prd.md"
j2_disk "$J2T" 2

# A SECOND TRIPLE IN ONE RECORD. A record that repaired a file twice, or two files, carries one triple per repair,
# each followed by its own disposition/edit/derivation entry. j2_more appends one to a record j2_link opened.
# $5 mode: "" the triple then its own entry | "fenced" the triple inside a code fence, its entry after the fence |
# "bare" the triple and no entry. $1 may not exist yet: the record then OPENS with this triple.
j2_more() {  # $1 file  $2 before  $3 after  $4 artifact ("" = SPEC.md)  $5 mode
  local art="${4:-_bmad-output/specs/s1/x/SPEC.md}"
  [ -f "$1" ] || printf '# Repair record\n' > "$1"
  {
    printf '\n'
    [ "${5:-}" = fenced ] && printf '```\n'
    printf -- '- artifact: `%s`\n' "$art"
    printf -- '- artifact_sha_before: %s\n' "$2"
    printf -- '- artifact_sha_after: %s\n' "$3"
    [ "${5:-}" = fenced ] && printf '```\n'
    [ "${5:-}" = bare ] || { printf '\n### G2 — MAJOR\n'
      printf -- '- **disposition:** repaired\n- **edit:** `%s:6`\n- **derivation:** n/a (no factual claim)\n' "$art"; }
  } >> "$1"
}
# drift-triples-*: ONE record, v1 -> v2 with its entry, then v2 -> v3; the pass notarized v1 and the disk holds v3.
#   own     the second triple has its own entry -> PASS
#   fenced  the second triple is quoted in a code fence -> FAIL (J2)
#   bare    the second triple has no entry of its own; the first one's does not cover it -> FAIL (J2)
for _m in own fenced bare; do
  J2T="$TARGET/drift-triples-$_m"; j2_world "$J2T"
  j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""
  j2_link "$J2T/$J2D/gate-planning-repair-p1.md" "$(j2_v "$J2T" 1)" "$(j2_v "$J2T" 2)"
  j2_more "$J2T/$J2D/gate-planning-repair-p1.md" "$(j2_v "$J2T" 2)" "$(j2_v "$J2T" 3)" "" "${_m#own}"
  j2_disk "$J2T" 3
done
unset _m
# drift-triples-shortcut: record A opens with v1 -> v3; B and C each open with ANOTHER file's triple and carry
# v1 -> v2 and v2 -> v3 as their second. A alone reaches the disk, so the later triples must not read as a fork. PASS.
J2T="$TARGET/drift-triples-shortcut"; j2_world "$J2T"
j2_pass "$J2T" 1 2026-09-29T11:00:00Z "$(j2_v "$J2T" 1)" ""
j2_link "$J2T/$J2D/gate-planning-repair-p1.md" "$(j2_v "$J2T" 1)" "$(j2_v "$J2T" 3)"
for _m in "2 1 2" "3 2 3"; do
  set -- $_m
  j2_more "$J2T/$J2D/gate-planning-repair-p$1.md" "$(j2_v "$J2T" 4)" "$(j2_v "$J2T" 5)" _bmad-output/planning-artifacts/prd.md
  j2_more "$J2T/$J2D/gate-planning-repair-p$1.md" "$(j2_v "$J2T" "$2")" "$(j2_v "$J2T" "$3")"
done
set --; unset _m
j2_disk "$J2T" 3

# drift-empty-sprint -- a sprint directory holding no adversarial series. Check 24 skips the
# sprint; this case pins WHY that skip is in the procedure: a bare --series matching nothing
# exits 1.
mkdir -p "$TARGET/drift-empty-sprint/_bmad-output/planning-artifacts/s1"
