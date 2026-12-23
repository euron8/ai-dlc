#!/usr/bin/env bash
# Prove I39 can FAIL.
#
# WHY THIS FIXTURE EXISTS. I39 joins `ledger-reverify.sh`'s emitted status set to the set
# SKILL.md step 3f documents, in both directions, plus the subset emit-report.sh's push-candidate
# heading names, plus — the reader that ACTS — the disposition SKILL.md step 8 gives each status
# that heading announces. It passes on this repo and will pass on every well-formed tree — the
# state this repo names as its recurring defect. Its whole value is the half-done rename it
# rejects, and a green with no mutant behind it is indistinguishable from an extraction that
# stopped matching.
#
# THE MUTANT IS THE INPUT, NOT THE VALIDATOR. I39 resolves both its inputs against $REPO_ROOT,
# which is derived from the validator's own location, so there is no tunable to point it at a
# seeded file — and adding one would be a surface for weakening the gate, because unlike I36
# BOTH of I39's sides are mutable, so an override could hand it two agreeing empty sets. Instead
# the files I39 reads are copied to a temp tree at their working-tree content and the mutation is made THERE. The COPIED check holds
# the copy to exactly that set, so a failure is I39's and not an incomplete copy's.
#
# Each mutant is a COPY guarded by `cmp -s`, asserts a POSITIVE outcome (the specific I39 message
# appears), and asserts the run produced EXACTLY ONE failure line — except half-rename, whose
# subject is a rename that genuinely breaks both directions at once and which therefore asserts
# both tokens by name. That count is how this file proves the assertions are not entangled, and
# a mutant that starts reporting two is a signal about the VALIDATOR, not about this number.
#
# Every assertion is
# PRESENCE-shaped, so none of them can be satisfied by a validator that emits nothing: measured
# with `validate-enforcement-map.sh` replaced by `exit 0`, ten of the eleven fail and only the
# clean-copy twin passes.
set -u
# Clear every inherited AI_DLC_* tunable and CLAUDE_PROJECT_DIR so a bare run judges the code, not the caller environment.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset CLAUDE_PROJECT_DIR
DIR="$(cd "$(dirname "$0")" && pwd)"
. "$DIR/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }

# Any argument is a usage error, never a silent run.
case "${1:-}" in
  "") ;;
  *) echo "ledger-status-vocabulary: usage: run.sh" >&2; exit 2 ;;
esac

# I10 — a fixture must not inherit an ambient tunable that changes what it measures.
unset AI_DLC_LAYER_CONTRACT

# This validator is distribution-only (scripts/, not core/scripts/), so a consumer tree does not
# have it and the fixture declares itself inapplicable rather than failing.
VAL="$DIR/../../../scripts/validate-enforcement-map.sh"
if [ ! -f "$VAL" ]; then
  echo "ledger-status-vocabulary: SKIP — validate-enforcement-map.sh is distribution-only and is not installed in a consumer tree."
  fx_skip_exit "$DIR"
fi
echo "HERMETIC-CONSUMED scripts/validate-enforcement-map.sh"
# ok, bad and report_end come from lib/report.sh, sourced before lib/mutant.sh. fx_inproc (one row per in-process
# vem_entry pass, BL-982) comes from lib/mutant.sh; it is exported because every pass runs in an xargs bash -c worker
# below.
# shellcheck source=/dev/null
. "$DIR/../lib/report.sh" || { echo "ledger-status-vocabulary: FIXTURE ERROR -- lib/report.sh not found beside $DIR" >&2; exit 2; }
[ -f "$DIR/../lib/mutant.sh" ] || { echo "ledger-status-vocabulary: FIXTURE ERROR -- lib/mutant.sh not found beside $DIR" >&2; exit 2; }
. "$DIR/../lib/mutant.sh"
export -f fx_inproc
echo "HERMETIC-CONSUMED core/fixtures/lib/mutant.sh"
REPO="$(cd "$(dirname "$VAL")/.." && pwd)"

TMP="$(mktemp -d "${TMPDIR:-/tmp}/ledger-status-vocab-XXXXXX")"
trap 'rm -rf "$TMP"' EXIT

BASE="$TMP/base"
mkdir -p "$BASE"
# THE SET IS THE FILES `--arms I39` OPENS, NOT A TREE. The validator's preamble reads the five core/skills manifests
# (gate-validation.md, enforcement-map.yaml, core-manifest.md, setup-sites.md, fixture-manifest.md) and, for the arm
# selection, scripts/render-invariant-index.sh; the I39 span (scripts/validate-enforcement-map.sh) reads the five
# ai-dlc-update files named below. Every run is `--arms I39` (:279), so no other file is opened. The copy lives in
# $BASE, so the validator resolves its root there and never the distribution. A file added to this list is a file
# the validator newly reads; the COPIED check below holds the list to the tree.
LSV_FILES="scripts/validate-enforcement-map.sh
scripts/render-invariant-index.sh
core/skills/ai-dlc/steps/gate-validation.md
core/skills/ai-dlc/enforcement-map.yaml
core/skills/ai-dlc/core-manifest.md
core/skills/ai-dlc-update/reconcile/setup-sites.md
core/skills/ai-dlc-update/fixture-manifest.md
core/skills/ai-dlc-update/SKILL.md
core/skills/ai-dlc-update/reconcile/ledger-statuses.md
core/skills/ai-dlc-update/reconcile/ledger-close.md
core/skills/ai-dlc-update/reconcile/ledger-reverify.sh
core/skills/ai-dlc-update/reconcile/emit-report.sh"
LSV_NFILES="$(printf '%s\n' "$LSV_FILES" | grep -c .)"
printf '%s\n' "$LSV_FILES" | (cd "$REPO" && tar -cf - -T - 2>/dev/null) | tar -xf - -C "$BASE"
# CLAUDE.md is a scanned-corpus member of the validator (the I108/I121-I124 walks read it for copies of a
# taught passage), never a subject of these assertions. A fixed sample stands in for the live file, so the
# repository's CLAUDE.md is neither declared nor read here and its edits cannot move any verdict.
printf '# Sample CLAUDE.md\n\nA seeded stand-in for the repository file; it carries no rule text.\n' > "$BASE/CLAUDE.md"
COPIED="$(find "$BASE" -type f | wc -l | tr -d ' ')"
if [ "$COPIED" -ne $((LSV_NFILES + 1)) ]; then
  echo "ledger-status-vocabulary: FIXTURE ERROR — copied $COPIED files, expected $((LSV_NFILES + 1)); an incomplete tree fails every invariant and would score every mutant as a kill." >&2
  exit 2
fi

LR="core/skills/ai-dlc-update/reconcile/ledger-reverify.sh"
SK="core/skills/ai-dlc-update/SKILL.md"
# I39 reads step 3f and step 8 of SKILL.md together with their on-need files, reconcile/ledger-statuses.md and
# reconcile/ledger-close.md (copied above). Every mutation below hits a bullet still resident in SKILL.md, and the
# near-miss precondition reads the acting region the way I39's step-8 arm does: SKILL.md's step 8 plus
# ledger-close.md from its first bold-led bullet on.
LC="core/skills/ai-dlc-update/reconcile/ledger-close.md"
ER="core/skills/ai-dlc-update/reconcile/emit-report.sh"

BROKEN=0
ASSERTIONS=0

echo "ledger-status-vocabulary fixture"
echo

# EVERY RUN IS INDEPENDENT, SO THEY GO THROUGH A POOL. Each assertion below copies the file list
# run.sh names, mutates one file in the copy and runs `validate-enforcement-map.sh` over it — one run
# per assertion, sharing nothing. The pre-push suite is POLE-BOUND: its makespan tracks its
# single longest unit, so an internally-serial fixture sets the wall clock for the whole push
# whatever AI_DLC_FIXTURE_JOBS says.
#
# THE COST STEPS AT EACH MULTIPLE OF LSV_JOBS, NOT PER RUN. Eight runs and eleven runs are one
# wave and two, so the eleventh assertion is free and the ninth was not. Measured standalone
# from the repo root: 31s at seven runs (one wave), 49-53s at eleven (two). Read the LOADED cost
# from `.git/ai-dlc-fixture-durations`, never this comment, and compare it against the top of
# that file before adding a twelfth — a cost recorded there is measured under the 16-way pool
# and is a different number from anything measured here.
#
# Three phases. The call sites in the middle are UNCHANGED from the serial version —
# `seed_fires` now REGISTERS a run instead of performing it, and a third phase evaluates the
# registry in DECLARATION order, which is what keeps this fixture's stdout byte-comparable
# against the version it replaces.
RUNS="$TMP/runs"; : > "$RUNS"
MUTD="$TMP/seds"; mkdir -p "$MUTD"
OUTD="$TMP/out";  mkdir -p "$OUTD"

# THE PASSING CLI TWIN: a clean copy judged by I39 alone, answered in-process and by the program
# (cells.decl cli-pass); the refusing twin rides on emit-undocumented's own run.
ASSERTIONS=$((ASSERTIONS + 1))
: > "$MUTD/cli-pass.sed"
printf 'twinpass\t%s\t\t\t\n' "cli-pass" >> "$RUNS"

# $1 label  $2 file-to-seed  $3 sed-expr  $4 substring that MUST appear  $5 expected FAIL count  $6 why
#
# The sed program goes to a FILE rather than into the registry: these programs carry
# backslashes and both quote characters, and one that arrived at the worker subtly re-quoted
# would still apply, still satisfy `cmp -s`, and prove something other than what its call site
# says.
seed_fires() {
  local label="$1" file="$2" expr="$3" want="$4" want_n="$5" why="$6"
  ASSERTIONS=$((ASSERTIONS + 1))
  printf '%s' "$expr" > "$MUTD/$label.sed"
  printf 'fires\t%s\t%s\t%s\t%s\t%s\n' "$label" "$file" "$want" "$want_n" "$why" >> "$RUNS"
}

# --- Forward: the emitter produces a status step 3f does not document -----------------
# The silent half. The operator is handed a verdict the step governing the ledger does not
# explain, and the pull looks complete.
seed_fires "emit-undocumented" "$LR" \
  's/^\(  na=""; nam=""\)$/  emit NAMED-PHANTOM "x" "y"\n\1/' \
  "emits 'NAMED-PHANTOM' but SKILL.md step 3f never documents it" 1 \
  "a status with no entry in step 3f reaches the operator with no stated handling"

# --- Reverse: step 3f documents a status nothing emits --------------------------------
seed_fires "documented-unemitted" "$SK" \
  's/^   - `HAND-REVIEW` → /   - `PHANTOM-STATUS` → nothing emits this.\n   - `HAND-REVIEW` → /' \
  "documents 'PHANTOM-STATUS' but ledger-reverify.sh never emits it" 1 \
  "the step describes a row no run can produce, which an operator reads as nothing to do"

# --- The zero guards. Both sides going empty must FAIL, never agree vacuously ----------
# Two empty sets are equal, so without these the check reports agreement the moment either
# extraction stops matching — the exact shape of a check that cannot fire. The emitter mutation
# widens `emit ` to `emit  `, which bash runs identically and the extraction cannot see.
seed_fires "emitter-zero" "$LR" \
  's/^\([[:space:]]*\)emit \([A-Z]\)/\1emit  \2/' \
  "I39 found NO statuses in ledger-reverify.sh" 1 \
  "an extraction that stopped matching must fail loudly, not report two empty sets in agreement"

seed_fires "skill-zero" "$SK" \
  's/^3f\. \*\*/3z. **/' \
  "I39 found NO documented statuses in ai-dlc-update/SKILL.md step 3f" 1 \
  "renumbering the step must fail loudly rather than silently retiring the reverse direction"

# --- The report heading is the third reader -------------------------------------------
# It names a SUBSET by design, so only one direction is checkable: a heading promising a section
# whose status nothing emits promises the operator rows that can never arrive.
#
# THIS MUTANT ONCE FIRED TWO ARMS, AND THE FIX WAS THE VALIDATOR, NOT THE COUNT. When the step-8
# arm landed it iterated the heading set unfiltered, so a phantom heading status was reported
# twice: once as a section that can never have rows, once as a duty with no actor. Reshaping the
# MUTANT could not fix it — derived over this tree, every backtick-delimited status in step 8's
# acting region is also emitted, so no phantom token exists that trips the emitter arm and
# leaves the step-8 arm quiet. The step-8 loop was therefore narrowed to iterate
# `er_sts ∩ lr_emitted`: a status the emitter cannot produce owes the operator no disposition,
# and the arm above already reports it.
#
# SO THE `want_n 1` BELOW IS LOAD-BEARING AND IS NOT A TOLERANCE. Re-widening that loop makes
# this mutant report 2 and fails here. Do not "fix" that by raising the number — the second
# finding is the vacuous one, which is the whole of `fixture-mutants.md`'s two-failures rule.
seed_fires "heading-phantom" "$ER" \
  's/Push-candidate ledger — CLOSE-CANDIDATE/Push-candidate ledger — GONE-CANDIDATE/' \
  "heading names 'GONE-CANDIDATE', which ledger-reverify.sh does not emit" 1 \
  "the report promises a section that can never have rows in it"

# --- The fourth reader is the one that ACTS: step 8 --------------------------------------
# A status the report puts in front of the operator and step 8 gives no disposition to is a duty
# with no actor, and it fails in the CLOSING direction: the reader executing step 8 literally
# leaves the row unannotated and it re-reports forever. Removing one status from step 8's
# disposition list is the whole defect, in one line.
seed_fires "step8-undisposed" "$SK" \
  's/, `INPUT-UNRESOLVED`//' \
  "heading puts 'INPUT-UNRESOLVED' in front of the operator, but SKILL.md step 8" 1 \
  "a status the report announces and step 8 never names is a duty with no actor"

# --- THE DECISIVE ARM: the substring near-miss --------------------------------------------
# The step-8 arm matches BACKTICK-DELIMITED, and the delimiters are the whole of its
# false-positive narrowing. They are also invisible: drop them and every other arm in this file
# stays green, because `NAMED-UPSTREAM` is a proper substring of `NAMED-UPSTREAM-AMBIGUOUS` — a
# DIFFERENT status, deliberately not attributed, carrying a different duty.
#
# So this mutant deletes step 8's `NAMED-UPSTREAM` bullet and LEAVES the AMBIGUOUS one standing.
# The mutated tree therefore still contains the bare substring while owing an unfilled duty, and
# a bare-substring predicate is satisfied by it. The delimited predicate is not. The kind gets
# its own evaluator below because half the arm is the PRECONDITION: if a later edit also removes
# the AMBIGUOUS bullet this stops being a near-miss and silently degenerates into a second copy
# of step8-undisposed, so the precondition is asserted rather than assumed.
#
# The address is anchored on FIVE leading spaces. Step 3f's own bullet for the same status sits
# at three, and an unanchored range would swallow it and take out the 3f arms with it — measured
# while building this: the loose form deleted 16 lines of step 3f as well.
NEAR_MISS_SED='/^     - `NAMED-UPSTREAM` /,/^     - `NAMED-UPSTREAM-AMBIGUOUS` /{/^     - `NAMED-UPSTREAM-AMBIGUOUS` /!d;}'
ASSERTIONS=$((ASSERTIONS + 1))
printf '%s' "$NEAR_MISS_SED" > "$MUTD/near-miss.sed"
printf 'near-miss\t%s\t%s\t\t\n' "near-miss" "$SK" >> "$RUNS"

# --- The step-8 arm's two zero guards, each driven -----------------------------------------
# Both are "a zero silently retires the check" guards, and a guard nobody has fired is a guard
# that may not fire. The heading side goes empty by breaking the literal the extraction anchors
# on; the SKILL side goes empty by renumbering the step, exactly as skill-zero does for 3f.
# Neither may be allowed to read as agreement: an empty heading set makes the two arms above
# vacuous, and an empty step-8 region retires the acting-reader check while everything else
# still passes.
seed_fires "heading-zero" "$ER" \
  's/Push-candidate ledger/Push-candidate LEDGER/' \
  "push-candidate heading yielded NO statuses" 1 \
  "an empty heading set makes both heading arms vacuous, which reads exactly like agreement"

seed_fires "step8-zero" "$SK" \
  's/^8\. \*\*Deliver/8z. **Deliver/' \
  "I39 could not locate SKILL.md's step 8 acting region" 1 \
  "renumbering step 8 must fail loudly rather than silently retiring the acting-reader check"

# --- THE DEFECT THIS INVARIANT SHIPPED FOR: a half-done rename ------------------------
# v0.186.0 renamed the NAMED-* status across five files. Reverting the SKILL.md half alone
# leaves a tree where the emitter and the rulebook speak different vocabularies, and every other
# check in the repo passes on it. TWO failures here is the correct outcome and not entanglement:
# a rename genuinely breaks both directions at once, and an assertion naming only one of them
# would pass on a rename that had been reverted in the other direction.
ASSERTIONS=$((ASSERTIONS + 1))
printf '%s' 's/NAMED-UPSTREAM/NAMED-ABSORBED/g' > "$MUTD/half-rename.sed"
printf 'half-rename\t%s\t%s\t\t\n' "half-rename" "$SK" >> "$RUNS"

# ==================== PHASE 2: build and drive every copy, in a pool ====================
# The zero guard is this fixture's own subject one level out: a registration grammar that
# stopped filling yields an empty list, and an empty list passes every assertion it never made.
N_RUNS="$(grep -c . "$RUNS" || true)"
if [ "$N_RUNS" -ne "$ASSERTIONS" ]; then
  echo "ledger-status-vocabulary: FIXTURE ERROR — registered $N_RUNS run(s) for $ASSERTIONS assertion(s); the registry and the counter disagree, so the report below would be scoped to whichever is smaller." >&2
  exit 2
fi

# EIGHT, AND FIXED RATHER THAN TUNABLE — the same number and reasoning the sibling pools state
# in place: this pool nests inside the pre-push suite's own, so a knob here multiplies against
# the knob there and the PRODUCT is what lands on the machine.
#
# The `cmp -s` guard stays INSIDE the worker, where the copy is made. It is what stops a sed
# that matched nothing from scoring as a kill, and moving it to the parent would put it on the
# wrong side of the thing it checks.
#
# EVERY RUN IS `--arms I39`. Each seeded input touches only I39's inputs and every message
# asserted below is emitted inside I39, so a run needs I39's unit alone. want_n counts `^FAIL:` lines, and under `--arms` that counts only I39's lines where
# a full run counts every arm; the entanglement want_n guards lives inside I39. Measured by a
# one-off probe over all ten mutations, each on a copy, full run against `--arms I39`, the
# sorted `^FAIL:` sets diffed: in every one the sets were identical (1 line each, 18 for
# half-rename), with no line present in the full run and absent from the selected one.
LSV_JOBS=8
LSV_BASE="$BASE" LSV_MUTD="$MUTD" LSV_OUT="$OUTD" LSV_WORK="$TMP" LSV_RUNS="$RUNS" \
  xargs -P "$LSV_JOBS" -I{} bash -c '
    l="$1"
    sel="--arms I39"
    f="$(awk -F"\t" -v k="$l" "\$2==k{print \$3}" "$LSV_RUNS")"
    work="$LSV_WORK/w-$l"
    rm -rf "$work"
    if ! cp -R "$LSV_BASE" "$work"; then
      printf "BROKEN copying the base tree failed" > "$LSV_OUT/$l.state"
      printf done > "$LSV_OUT/$l.done"; exit 0
    fi
    if [ -n "$f" ]; then
      if ! sed -f "$LSV_MUTD/$l.sed" "$LSV_BASE/$f" > "$work/$f" 2> "$LSV_OUT/$l.sederr"; then
        printf "BROKEN sed failed: %s" "$(head -1 "$LSV_OUT/$l.sederr")" > "$LSV_OUT/$l.state"
        printf done > "$LSV_OUT/$l.done"
        rm -rf "$work"; exit 0
      fi
      if cmp -s "$LSV_BASE/$f" "$work/$f"; then
        printf UNMUTATED > "$LSV_OUT/$l.state"
        printf done      > "$LSV_OUT/$l.done"
        rm -rf "$work"; exit 0
      fi
    fi
    # IN-PROCESS: the copy`s own validator is sourced ONCE by absolute path (defines vem_entry, runs
    # nothing) and every run below is a vem_entry subshell. Only the two cli cells start it as a program.
    . "$work/scripts/validate-enforcement-map.sh"
    fx_inproc "$work/scripts/validate-enforcement-map.sh"
    ( vem_entry $sel ) > "$LSV_OUT/$l.so" 2> "$LSV_OUT/$l.se"
    printf %s $? > "$LSV_OUT/$l.rc"
    cat "$LSV_OUT/$l.so" "$LSV_OUT/$l.se" > "$LSV_OUT/$l.out"
    # THE CLI TWINS (cells.decl cli-pass / cli-refuse): the same answer from the program, byte for byte on
    # stdout, stderr and exit, on a passing input (the clean copy) and a refusing one (emit-undocumented).
    case "$l" in cli-pass) tag=cli-pass ;; emit-undocumented) tag=cli-refuse ;; *) tag="" ;; esac
    if [ -n "$tag" ]; then
      FXCELL="$tag" bash "$work/scripts/validate-enforcement-map.sh" $sel > "$LSV_OUT/$l.cso" 2> "$LSV_OUT/$l.cse"
      crc=$?
      printf %s "$crc" > "$LSV_OUT/$l.crc"
      if cmp -s "$LSV_OUT/$l.so" "$LSV_OUT/$l.cso" && cmp -s "$LSV_OUT/$l.se" "$LSV_OUT/$l.cse" && [ "$crc" = "$(cat "$LSV_OUT/$l.rc")" ]; then
        printf same > "$LSV_OUT/$l.twin"
      else
        printf "DIFF rc=%s/%s" "$(cat "$LSV_OUT/$l.rc")" "$crc" > "$LSV_OUT/$l.twin"
      fi
    fi
    printf done  > "$LSV_OUT/$l.done"
    rm -rf "$work"
  ' _ {} < <(cut -f2 "$RUNS")

# ================= PHASE 3: evaluate, serially, in DECLARATION order =================

show_run() { # <exit status> <output>: the evidence every miss prints, whole
  local nl=$'\n'
  printf '      | exit status: %s\n' "$1"
  if [ -z "$2" ]; then printf '      | the captured output was EMPTY\n'; return 0; fi
  printf '      | %s\n' "${2//$nl/$nl      | }"
}
# A RUN IS JUDGED ONLY WHEN IT PRINTED ITS OWN VERDICT: exit 0 with the OK: line and no line starting FAIL:, or
# exit 1 with a line starting FAIL:. Anything else is a run that answered nothing (a failed tool, a kill, a lost
# write), so it is FIXTURE BROKEN and never a miss of I39.
no_verdict() { # <exit status> <output> -> 0 with the reason in NOV when the run gave no verdict
  local nl=$'\n'; NOV=""
  case "$1" in
    0) case "$nl$2" in
         *"${nl}FAIL:"*) NOV="exited 0 with a FAIL: line in its output, so its exit status did not count a finding it printed" ;;
         *"${nl}OK: enforcement-map.yaml in sync with"*) ;;
         *) NOV="exited 0 without its OK: line, so its output does not carry its verdict" ;;
       esac ;;
    1) case "$nl$2" in
         *"${nl}FAIL:"*) ;;
         *) NOV="exited 1 without a FAIL: line, so the finding it counted is not in its output" ;;
       esac ;;
    2) NOV="exited 2, a selection, usage or tool failure and never an invariant finding" ;;
    *) NOV="exited $1, which is not one of its verdicts" ;;
  esac
  [ -n "$NOV" ]
}

while IFS=$'\t' read -r kind label file want want_n why; do
  [ -n "$label" ] || continue

  # A MISSING VERDICT IS A FAILURE, not a gap. `.done` is written after the run, so its
  # absence means the pool dropped the job — which otherwise contributes exactly what a
  # passing assertion contributes: nothing.
  if [ ! -f "$OUTD/$label.done" ]; then
    bad "$(printf '%-20s produced no verdict — the pool dropped work, and a short green run reads exactly like a passing one' "$label")"
    continue
  fi

  # BROKEN is the harness failing, not the mutation matching nothing: nothing was tested, so it is
  # exit 2 after the loop and kept apart from the UNMUTATED FAIL path below.
  if [ -f "$OUTD/$label.state" ] && [ "$(cut -c1-6 "$OUTD/$label.state")" = "BROKEN" ]; then
    BROKEN=$((BROKEN + 1))
    printf '  FIXTURE BROKEN %s: %s\n' "$label" "$(cut -c8- "$OUTD/$label.state")"
    continue
  fi

  if [ -f "$OUTD/$label.state" ]; then
    case "$kind" in
      half-rename) bad "$(printf '%-20s the rename revert matched nothing — SKILL.md no longer carries the status this asserts on' "$label")" ;;
      *)           bad "$(printf '%-20s the mutation matched nothing, so this assertion is unproven' "$label")" ;;
    esac
    continue
  fi

  out="$(cat "$OUTD/$label.out" 2>/dev/null)"
  rc="$(cat "$OUTD/$label.rc" 2>/dev/null)"
  if no_verdict "$rc" "$out"; then
    BROKEN=$((BROKEN + 1))
    printf '  FIXTURE BROKEN %s: the validator %s\n' "$label" "$NOV"
    show_run "$rc" "$out"
    continue
  fi
  n="$(printf '%s\n' "$out" | grep -c '^FAIL:' || true)"

  case "$kind" in
    twinpass)
      if [ "$rc" = "0" ] && [ "$n" -eq 0 ] && [ "$(cat "$OUTD/$label.twin" 2>/dev/null)" = same ] && grep -q '^OK: ' "$OUTD/$label.cso"; then
        ok "$(printf '%-20s the program answers a clean copy exactly as the in-process entry does  (stdout, stderr, exit)' "$label")"
      else
        bad "$(printf '%-20s the passing CLI twin differs from the in-process answer (%s) or is not a pass' "$label" "$(cat "$OUTD/$label.twin" 2>/dev/null)")"
        show_run "$rc" "$out"
        printf '      the program printed:\n'
        show_run "$(cat "$OUTD/$label.crc" 2>/dev/null)" "$(cat "$OUTD/$label.cso" "$OUTD/$label.cse" 2>/dev/null)"
      fi ;;
    fires)
      if [ "$label" = emit-undocumented ]; then
        ASSERTIONS=$((ASSERTIONS + 1))
        if [ "$(cat "$OUTD/$label.twin" 2>/dev/null)" = same ] && [ "$rc" = 1 ] && grep -qF "$want" <<<"$(cat "$OUTD/$label.cso" "$OUTD/$label.cse")"; then
          ok "$(printf '%-20s twin: the program refuses a mutant exactly as the in-process entry does  (stdout, stderr, exit 1)' "cli-refuse")"
        else
          bad "$(printf '%-20s the refusing CLI twin differs from the in-process answer (%s)' "cli-refuse" "$(cat "$OUTD/$label.twin" 2>/dev/null)")"
          show_run "$rc" "$out"
          printf '      the program printed:\n'
          show_run "$(cat "$OUTD/$label.crc" 2>/dev/null)" "$(cat "$OUTD/$label.cso" "$OUTD/$label.cse" 2>/dev/null)"
        fi
      fi
      if ! grep -qF "$want" <<<"$out"; then
        bad "$(printf '%-20s I39 did NOT fire  (%s)' "$label" "$why")"
        show_run "$rc" "$out"
      elif [ -n "$want_n" ] && [ "$n" -ne "$want_n" ]; then
        bad "$(printf '%-20s fired, but the run produced %s failures (want %s) — the assertions are entangled and one of them is vacuous' "$label" "$n" "$want_n")"
        show_run "$rc" "$out"
      else
        ok "$(printf '%-20s fires  (%s)' "$label" "$why")"
      fi ;;

    near-miss)
      # THE PRECONDITION IS HALF THE ARM, and it is checked FIRST. Recomputed from the same sed
      # program over the same input the worker mutated, so it describes the tree the validator
      # actually read. The mutated acting region must still CONTAIN the bare substring and must
      # NOT contain it backtick-delimited; that pair is the only thing separating this mutant
      # from step8-undisposed, and neither the validator's output nor `cmp -s` can see it.
      m8="$(sed -f "$MUTD/near-miss.sed" "$BASE/$SK" \
            | awk '/^8\. \*\*Deliver/{on=1} on && /^9\. \*\*Safety/{exit} on'; awk '/^   - \*\*/{f=1} f' "$BASE/$LC")"
      bare=0; delim=0
      grep -qF 'NAMED-UPSTREAM'   <<<"$m8" && bare=1
      grep -qF '`NAMED-UPSTREAM`' <<<"$m8" && delim=1
      # The quotes in the wanted message are load-bearing the same way the backticks are:
      # "puts 'NAMED-UPSTREAM' in front" cannot be satisfied by a message about
      # 'NAMED-UPSTREAM-AMBIGUOUS', because the closing quote follows the token immediately.
      if [ "$bare" -ne 1 ] || [ "$delim" -ne 0 ]; then
        bad "$(printf '%-20s this is no longer a NEAR-MISS (bare substring present=%s, backticked present=%s) — it now proves only what step8-undisposed proves, and the delimiters are unguarded' "$label" "$bare" "$delim")"
        show_run "$rc" "$out"
      elif ! grep -qF "heading puts 'NAMED-UPSTREAM' in front of the operator, but SKILL.md step 8" <<<"$out"; then
        bad "$(printf '%-20s I39 did NOT report NAMED-UPSTREAM undispositioned while step 8 disposes only NAMED-UPSTREAM-AMBIGUOUS. If the other arms above fired, the step-8 predicate has lost its backtick delimiters and is now closing on a disposition written for a different row; if they went quiet too, read the control first' "$label")"
        show_run "$rc" "$out"
      elif [ "$n" -ne 1 ]; then
        bad "$(printf '%-20s fired, but the run produced %s failures (want 1) — the assertions are entangled and one of them is vacuous' "$label" "$n")"
        show_run "$rc" "$out"
      else
        ok "$(printf '%-20s fires  (a step 8 disposing only NAMED-UPSTREAM-AMBIGUOUS still owes NAMED-UPSTREAM, which a bare-substring predicate cannot say)' "$label")"
      fi ;;

    half-rename)
      fwd=0; rev=0
      grep -qF "emits 'NAMED-UPSTREAM' but SKILL.md step 3f never documents it" <<<"$out" && fwd=1
      grep -qF "documents 'NAMED-ABSORBED' but ledger-reverify.sh never emits it" <<<"$out" && rev=1
      if [ "$fwd" -eq 1 ] && [ "$rev" -eq 1 ]; then
        ok "$(printf '%-20s both directions fire and name both tokens  (the half-done rename is rejected)' "$label")"
      else
        bad "$(printf '%-20s half-done rename not fully caught (forward=%s reverse=%s)' "$label" "$fwd" "$rev")"
        show_run "$rc" "$out"
      fi ;;
  esac
done < "$RUNS"

echo
if [ "$BROKEN" -gt 0 ]; then
  echo "FIXTURE BROKEN: $BROKEN run(s) could not be built or gave no verdict, so those assertions tested nothing." >&2
  exit 2
fi
report_end ledger-status-vocabulary 12
