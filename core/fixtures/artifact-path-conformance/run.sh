#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# artifact-path-conformance — validate-artifact-paths.sh holds a consumer's REAL filenames to
# the declared grammar, blocks on exactly the set the migration would move, and reports the rest
# rather than wedging a tree nobody can clean.
#
# WHAT THIS EXISTS TO CATCH, and the first two were measured on the reference consumer while the
# validator was being written -- neither was found by reading it.
#
#  - THE SLOT RESOLVED AGAINST DECLARED AREAS ALONE. 92 already-conforming paths under areas the
#    consumer had never declared (`_bmad-output/brainstorming/s166/…`) were reported as
#    violations, on a tree whose migration planned ZERO moves. An undeclared area is a paperwork
#    gap the migration REPORTS; it is not a path defect, and blocking on it would have wedged
#    first contact on a tree whose operator had already done everything core asked.
#  - A PREDICATE THAT CANNOT FIRE. The whole verdict rides on one expression resolved at runtime
#    out of a file on disk. An expression matching nothing returns the same empty blocking set as
#    a fully-migrated tree. The validator therefore probes itself every run.
#  - AN EMPTY SUBJECT SPELLED LIKE A PASS. A greenfield consumer has no artifact under any scan
#    root. Failing it makes the grammar unadoptable; printing PASS is a zero-verification pass.
#
# THE VERDICT IS NEVER TAKEN FROM THE SUMMARY LINE. The blocking set is read row by row and
# joined against what the MIGRATION actually moved, in both directions, so neither program can
# drift into disagreeing with the other about which paths this convention governs.
#
# Usage: run.sh
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
pick() { for c in "$@"; do [ -n "$c" ] && [ -f "$c" ] && { printf '%s' "$c"; return; }; done; }

# install.sh maps core/scripts/<x> -> scripts/ai-dlc/<x>; core/skills/ai-dlc/ -> .claude/skills/ai-dlc/.
VAL="$(pick "$HERE/../../scripts/validate-artifact-paths.sh" \
            "$HERE/../../../scripts/ai-dlc/validate-artifact-paths.sh" \
            "$HERE/../../core/scripts/validate-artifact-paths.sh")"
MIG="$(pick "$HERE/../../scripts/migrate-artifact-paths.sh" \
            "$HERE/../../../scripts/ai-dlc/migrate-artifact-paths.sh" \
            "$HERE/../../core/scripts/migrate-artifact-paths.sh")"
CONFIG="$(pick "$HERE/../../scripts/artifact-path-config.sh" \
               "$HERE/../../../scripts/ai-dlc/artifact-path-config.sh" \
               "$HERE/../../core/scripts/artifact-path-config.sh")"
GRAMMAR="$(pick "$HERE/../../skills/ai-dlc/artifact-path-grammar.md" \
                "$HERE/../../../.claude/skills/ai-dlc/artifact-path-grammar.md" \
                "$HERE/../../core/skills/ai-dlc/artifact-path-grammar.md")"
HOOK="$(pick "$HERE/../../hooks/ai-dlc-artifact-path-guard.sh" \
             "$HERE/../../../.claude/hooks/ai-dlc-artifact-path-guard.sh")"
[ -n "$VAL" ] && [ -n "$MIG" ] && [ -n "$CONFIG" ] && [ -n "$GRAMMAR" ] \
  || { echo "FIXTURE ERROR: cannot locate validate-artifact-paths.sh, migrate-artifact-paths.sh, artifact-path-config.sh and/or artifact-path-grammar.md" >&2; exit 2; }

[ -n "$HOOK" ] || { echo "FIXTURE ERROR: cannot locate ai-dlc-artifact-path-guard.sh; section 6 cannot judge the write guard" >&2; exit 2; }

# The two roles that produce gate evidence, for section 7. install.sh maps
# core/team-roles/ -> .claude/team-roles/, so both layouts are candidates.
#
# ABSENT IS A REFUSAL, NEVER A SKIP. A consumer gets both of these from every install; a
# tree missing one is a broken install, and section 7 going quiet over it would be the
# check-that-cannot-fire this fixture exists to prevent one layer out.
ROLE_CR="$(pick "$HERE/../../team-roles/code-reviewer.md" \
                "$HERE/../../../.claude/team-roles/code-reviewer.md")"
ROLE_QA="$(pick "$HERE/../../team-roles/qa.md" \
                "$HERE/../../../.claude/team-roles/qa.md")"
[ -n "$ROLE_CR" ] && [ -n "$ROLE_QA" ] \
  || { echo "FIXTURE ERROR: cannot locate team-roles/code-reviewer.md and/or team-roles/qa.md; section 7 cannot judge a prescription it cannot read" >&2; exit 2; }

# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE ERROR: lib/mutant.sh not found" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }

# IN PROCESS (BL-878). Four subjects are asked in this process and started as programs only in the cells of cells.decl.
# The validator is SOURCED ONCE into this shell by src_vap (its guard returns after defining vap_main), and every drive
# calls vap_main inside the `$( )` or `( )` that captures it, so its `exit`, `cd "$ROOT"` and EXIT trap stay there.
# The migration, the resolver and the write guard go through ipf, which is lib/inproc.sh's inproc_run: the file is
# sourced inside a subshell made to look like a fresh `bash <subject>`, so none of this shell's options or functions
# reach it. In both forms BASH_SOURCE[0] is the subject's own path, so a sibling it calls is the one beside it.
#
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT: a subject with neither its `<p>_main() {` line nor the column-0 source
# guard predates the wrap, and sourcing it would run its whole body. The whole fixture then reads SKIP through
# fx_skip_exit (exit 0 on a consumer, FIXTURE BROKEN in the distribution; never an ok). Exactly one half is a
# respelled subject and FAILs. One gate call per subject, each before the first load.
wrap_gate() { # wrap_gate <subject> <entry>
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  case "$d$g" in
    11) return 0 ;;
    00) echo "SKIP: $1 predates the in-process wrap"; fx_skip_exit "$HERE" ;;
    01) echo "  FAIL  $1 carries the column-0 source guard but no \`$2() {\` line -- a respelled subject this fixture cannot drive" ;;
    *)  echo "  FAIL  $1 defines \`$2() {\` but carries no column-0 source guard -- a respelled subject; sourcing it would run $2 in this shell" ;;
  esac
  echo "artifact-path-conformance: 1 of 1 assertion(s) FAILED" >&2; exit 1
}
wrap_gate "$VAL" vap_main
wrap_gate "$MIG" map_main
wrap_gate "$CONFIG" apc_main
wrap_gate "$HOOK" apg_main
# The REQUIRED inputs of inputs.decl, printed only once every gate has passed: every assertion below drives one of the
# four subjects, and a run the gate ends as SKIP prints none of them.
echo "HERMETIC-CONSUMED core/scripts/validate-artifact-paths.sh"
echo "HERMETIC-CONSUMED core/scripts/migrate-artifact-paths.sh"
echo "HERMETIC-CONSUMED core/scripts/artifact-path-config.sh"
echo "HERMETIC-CONSUMED core/hooks/ai-dlc-artifact-path-guard.sh"
echo "HERMETIC-CONSUMED core/fixtures/lib/mutant.sh"

EQ="$(mktemp -d "${TMPDIR:-/tmp}/apconf-eq-XXXXXX")" || exit 2
# ip_mark <subject>: in the pass's own subshell, the `#inproc` parent marker (scripts/validate-fixture-invocations.sh,
# "AN IN-PROCESS PARENT"). The validator, the migration and the guard each start the resolver as a program; the marker
# names the pass as that start's parent, and the nested rows of cells.decl cover it. EVERY pass carries one (the
# judge's marker-row equality). The id comes from a counter FILE, since a pass runs in a subshell.
echo 0 > "$EQ/marks"
ip_mark() {
  local n
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  read -r n < "$EQ/marks"; echo "$((n + 1))" > "$EQ/marks"
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$n" "${FXCOUNT_PARENT:-}" "$1" 2> /dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.$n"
}
ipf() { # ipf <subject> <entry> [args...] -> the entry's stdout, stderr and exit, one in-process pass of <subject>
  ( ip_mark "$1"; inproc_run "$@" )
}
# ip_ran <rc> <what>: 125, 126 and 127 are the harness's own statuses (lib/inproc.sh), never an answer of a subject.
# Called in the PARENT shell: an `exit` inside the capturing `$( )` would end only that subshell.
ip_ran() {
  case "$1" in 125|126|127) echo "FIXTURE BROKEN: the in-process call of $2 never ran its subject (exit $1)" >&2; exit 2 ;; esac
}

src_vap() { # src_vap <validator>
  unset -f vap_main
  . "$1" || { echo "FIXTURE BROKEN: sourcing $1 failed" >&2; exit 2; }
  declare -F vap_main > /dev/null || { echo "FIXTURE BROKEN: sourcing $1 defined no vap_main" >&2; exit 2; }
  VAP_SOURCED="$1"
}
VAP_SOURCED=""
vreal() { # vreal <args...> -- one in-process call of the SHIPPED validator, from inside a subshell; refuses if another copy is sourced
  [ "$VAP_SOURCED" = "$VAL" ] || { echo "FIXTURE BROKEN: a shipped-validator drive while ${VAP_SOURCED:-nothing} is sourced" >&2; return 2; }
  ip_mark "$VAL"
  fx_inproc "$VAL" && vap_main "$@"
}
src_vap "$VAL"

# --- the validator's cli cells (cells.decl): the shipped validator run as a PROGRAM once per distinct CLI outcome ------------
# Outcomes, by exit: 1 BLOCKING (cli-block, run by a RELATIVE path, which is also section 5's question); 0 VERDICT:
# PASS (cli-pass); 0 the --help text read from the file itself (cli-help, the equivalence proof of the $0 ->
# BASH_SOURCE[0] port); 2 an unknown option (cli-usage). NOT-APPLICABLE, the greenfield exit 0, has no cli cell:
# every validator run starts the resolver seven times or more, so a cell costs eight starts or more, and cells may be fewer than
# outcomes. One `FXCELL=<id> bash` start each, compared byte for byte (stdout, stderr, exit) with the in-process call
# from the same directory on the same tree; the validator only reads, so the two sides see one state. cli-pass
# compares against section 2's own in-process run of the migrated tree rather than repeating it. Each cell also
# asserts its own outcome. The resolver's and the write guard's cells are in section 6, beside their worlds.
eqv() { # eqv <cell-id> <dir> <program path, as typed from <dir>> <args...>
  local id="$1" dir="$2" prog="$3"; shift 3
  ( cd "$dir" && vreal "$@" ) > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  eqv_cl "$id" "$dir" "$prog" "$@"
}
eqv_cl() { # eqv_cl <cell-id> <dir> <program path> <args...> -- the program side only, against $EQ/<id>.ip.* already written
  local id="$1" dir="$2" prog="$3"; shift 3
  ( cd "$dir" && FXCELL="$id" bash "$prog" "$@" ) > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  eq_same "$id"
}
eq_same() { # eq_same <cell-id> -> 0 when stdout, stderr and exit are each byte-identical
  cmp -s "$EQ/$1.ip.out" "$EQ/$1.cl.out" && cmp -s "$EQ/$1.ip.err" "$EQ/$1.cl.err" && cmp -s "$EQ/$1.ip.rc" "$EQ/$1.cl.rc"
}
eq_rc() { cat "$EQ/$1.cl.rc"; }
eq_twin() { printf 'in-process rc=%s out=[%s] err=[%s] / program rc=%s out=[%s] err=[%s]' "$(cat "$EQ/$1.ip.rc")" \
  "$(head -c 300 "$EQ/$1.ip.out")" "$(head -c 300 "$EQ/$1.ip.err")" "$(cat "$EQ/$1.cl.rc")" "$(head -c 300 "$EQ/$1.cl.out")" "$(head -c 300 "$EQ/$1.cl.err")"; }

# The validator prints one indented path per blocking row. Read the PATHS, never the count line.
blocking_of() { sed -n '/^BLOCKING —/,/^$/p' <<<"$1" | sed -n 's/^  \([^ ].*\)$/\1/p' | grep -v '^(' | sort; }

echo "artifact-path-conformance:"

# ONE seeded non-empty world, cloned per question. seed.sh (git init, ~20 files, a commit) is a pure
# function of the grammar; every arm that wants the standard tree wants a pristine copy of it. The
# --empty world is a different state and is still seeded on its own (section 3).
TPL="$(bash "$HERE/seed.sh" "$GRAMMAR")" || { echo "FIXTURE ERROR: seed failed" >&2; exit 2; }
clone_world() {
  local d; d="$(mktemp -d "${TMPDIR:-/tmp}/apconf-cl-XXXXXX")" || return 1
  cp -R "$TPL/." "$d" || return 1
  printf '%s\n' "$d"
}

# =============================================================================
# 1. A PRE-MIGRATION TREE. Every class must land in the right one, and the three
#    that must NOT block are as load-bearing as the ones that must.
# =============================================================================
W="$(clone_world)"
OUT="$(vreal --root "$W" 2>&1)"; RC=$?

[ "$RC" -eq 1 ] && ok "a tree with migratable violations exits 1" \
                || bad "expected exit 1 on a non-conforming tree, got $RC"

# $1 path  $2 expected substring context  — asserted against the BLOCKING block, not the summary
blocks() {
  if grep -qxF "$1" <<<"$(blocking_of "$OUT")"; then ok "BLOCKS  $1 — $2"
  else bad "did NOT block  $1 — $2"; fi
}
allows() {
  if grep -qxF "$1" <<<"$(blocking_of "$OUT")"; then bad "BLOCKED  $1 — $2, so it must not block"
  else ok "allows  $1 — $2"; fi
}

blocks "_bmad-output/planning-artifacts/s301-research-notes.md"                  "basename token in the prefix position"
blocks "_bmad-output/implementation-artifacts/gate-log-archive-s301.md"          "basename token in the SUFFIX position, which a whole-component match misses"
blocks "docs/retro/sprint-301.md"                                                "the sprint-<N> word form"
blocks "docs/reviews/S301-1-code-review.md"                                      "uppercase S, which a case-sensitive read would miss"
blocks "_bmad-output/implementation-artifacts/sprint-301/smoke-evidence/shot.png" "a DIRECTORY token, with a clean basename inside"
blocks "_bmad-output/planning-artifacts/s301/s301-cycle-1/notes.md"              "a token BELOW a correct slot: the exemption is positional, not per-spelling"

allows "_bmad-output/planning-artifacts/s301/architecture-context.md"            "conforming under a DECLARED area"
allows "docs/retro/s300/retro.md"                                                "conforming under a DECLARED area"
allows "_bmad-output/brainstorming/s301/discovery-brainstorming.md"              "conforming under an INFERRED area — the 92-false-positive case"
allows "_bmad-output/planning-artifacts/prd.md"                                  "durable at an area root, no sprint anywhere"
allows "_bmad-output/implementation-artifacts/gate-log-archive-s298-s299.md"     "AMBIGUOUS: the migration refuses it, so nothing here can clear it"
allows "_bmad-output/s177/wave-1-dispatch-status.md"                             "NO-AREA: the migration refuses it, so nothing here can clear it"
allows "_bmad-output/planning-artifacts/stories/bug-mobile-layout.md"            "STORY-NO-SPRINT: the migration cannot place it, so nothing here can clear it"
allows "_bmad-output/planning-artifacts/s299/stories/story-299-3-gamma.md"       "a conforming story under s<N>/ — its leading number is not a sprint slot"

blocks "_bmad-output/planning-artifacts/stories/story-S301-1-alpha.md"           "a story outside the slot, explicit token"
blocks "_bmad-output/planning-artifacts/stories/story-297-1-beta.md"             "and its BARE-number sibling, or the corpus blocks by half"

# The non-blocking classes are REPORTED. Silence about them is this repo's own named defect one
# layer out, so each is asserted to appear with its own name.
for cls in AMBIGUOUS NO-AREA STORY-NO-SPRINT; do
  grep -q "$cls" <<<"$OUT" && ok "$cls is reported by name, not silently exempted" \
                           || bad "$cls does not appear in the output at all"
done

# THE CONTROL ON EVERY ZERO ABOVE. A run that read no file would produce the same 'allows'
# verdicts, and they would all be vacuous.
grep -qE 'under the scan roots:   *[1-9]' <<<"$OUT" \
  && ok "the subject count is reported and non-zero — the control on every 'allows' above" \
  || bad "no non-zero subject count: every negative assertion above could be an empty read"

# =============================================================================
# 2. THE JOIN WITH THE MIGRATION, DERIVED IN BOTH DIRECTIONS. These are two
#    programs reading one grammar; the failure that matters is not either being
#    wrong on its own but the two disagreeing, which leaves a push blocked on a
#    path its remedy will not move.
# =============================================================================
BLOCK_SET="$(blocking_of "$OUT")"
ipf "$MIG" map_main --root "$W" --apply >/dev/null 2>&1; ip_ran $? "the migration (--apply)"
MOVED_SET="$(cd "$W" && git status --porcelain -M | sed -n 's/^R[ M]*\(.*\) -> .*$/\1/p' | sort)"

n_block="$(grep -c . <<<"$BLOCK_SET")"; n_moved="$(grep -c . <<<"$MOVED_SET")"
if [ "$n_block" -gt 0 ] && [ "$n_moved" -gt 0 ]; then
  ok "both sides of the join are non-empty ($n_block blocked, $n_moved moved) — the control on the comparison below"
else
  bad "one side of the join is EMPTY ($n_block blocked, $n_moved moved); set equality would hold vacuously"
fi
if [ "$BLOCK_SET" = "$MOVED_SET" ]; then
  ok "every path the validator blocked is one the migration moved, and vice versa"
else
  bad "the validator and the migration disagree about the governed set"
  diff <(printf '%s\n' "$BLOCK_SET") <(printf '%s\n' "$MOVED_SET") | sed 's/^/        /'
fi

# ...and after the remedy has run, the gate is green. A blocking arm whose own remedy does not
# clear it is a gate with no exit.
# Captured as two streams, because this run is also cli-pass's in-process side; the arms below read for presence.
( vreal --root "$W" ) > "$EQ/cli-pass.ip.out" 2> "$EQ/cli-pass.ip.err"; RC2=$?; echo "$RC2" > "$EQ/cli-pass.ip.rc"
OUT2="$(cat "$EQ/cli-pass.ip.out" "$EQ/cli-pass.ip.err")"
[ "$RC2" -eq 0 ] && ok "after the migration applies, the validator exits 0 — the remedy clears the gate" \
                 || { bad "the migration ran and the validator still exits $RC2"; blocking_of "$OUT2" | sed 's/^/        /'; }
grep -q 'VERDICT: PASS' <<<"$OUT2" && ok "...and says PASS in its own words" \
                                   || bad "exit 0 without a PASS verdict line"
# The refusals and the deferral are STILL reported after the migration. That is the state the
# reference consumer is in, and a validator that went quiet about 1072 non-conforming files the
# moment it stopped blocking would be worse than one that never mentioned them.
grep -q 'REPORTED —' <<<"$OUT2" \
  && ok "the refused and deferred classes are still reported on a green run" \
  || bad "a green run went silent about the paths the migration could not move"
if eqv_cl cli-pass "$PWD" "$VAL" --root "$W" && [ "$(eq_rc cli-pass)" = 0 ] && grep -q 'VERDICT: PASS' "$EQ/cli-pass.cl.out"; then
  ok "cli-pass: the program passes the migrated tree exactly as the in-process call does (stdout, stderr, exit 0)"
else bad "cli-pass: the program and the in-process call differ, or the outcome is not exit 0 with VERDICT: PASS ($(eq_twin cli-pass))"; fi

# =============================================================================
# 3. AN EMPTY SUBJECT IS NOT A PASS. A greenfield consumer, first push.
# =============================================================================
WE="$(bash "$HERE/seed.sh" "$GRAMMAR" --empty)"
OUTE="$(vreal --root "$WE" 2>&1)"; RCE=$?
[ "$RCE" -eq 0 ] && ok "a tree with no artifact under any scan root does not FAIL" \
                 || bad "a greenfield consumer exits $RCE, which makes the grammar unadoptable"
grep -q 'NOT-APPLICABLE' <<<"$OUTE" && ok "...and says NOT-APPLICABLE rather than PASS" \
                                    || bad "an empty subject was spelled like a verified pass"
grep -q 'VERDICT: PASS' <<<"$OUTE" && bad "an empty subject printed a PASS verdict it did not earn" \
                                   || ok "no PASS verdict is printed over an empty subject"

# =============================================================================
# 3b. A RESOLVER THAT FAILS ENDS THE RUN (BL-1389). cfg()'s `exit 2` ends only its own `$( )`. A run that went on with an
#     empty SCAN_ROOTS read no file and answered NOT-APPLICABLE, exit 0, over a project it refuses. The grammar here has
#     its scan-roots fence misspelt, so --scan-roots fails. The near-miss is the same project with the good grammar.
#     The project is section 3's empty world with one misplaced file added.
# =============================================================================
SRP=docs/retro/sprint-301.md
( mkdir -p "$WE/${SRP%/*}" && printf 'x\n' > "$WE/$SRP" && git -C "$WE" add -- "$SRP" \
  && sed 's/^```scan-roots$/```scan-rootz/' "$GRAMMAR" > "$EQ/scan-rootz.md" && grep -qxF '```scan-rootz' "$EQ/scan-rootz.md" ) >/dev/null 2>&1 \
  || { echo "FIXTURE BROKEN: the failed-resolver project could not be built" >&2; exit 2; }
SROUT="$(vreal --root "$WE" --grammar "$EQ/scan-rootz.md" 2>&1)"; SRRC=$?
if [ "$SRRC" -eq 2 ] && grep -qF 'extracted ZERO scan roots' <<<"$SROUT" && ! grep -qE 'VERDICT|NOT-APPLICABLE' <<<"$SROUT"; then
  ok "resolver-failure-stops: --scan-roots fails, so the validator exits 2 with the resolver's message and gives no verdict"
else bad "resolver-failure-stops: rc=$SRRC; want exit 2, the resolver's message and no verdict, got: $(grep -E 'ZERO|VERDICT|NOT-APPLICABLE' <<<"$SROUT" | tr '\n' ';')"; fi
SROUT="$(vreal --root "$WE" --grammar "$GRAMMAR" 2>&1)"; SRRC=$?
if [ "$SRRC" -eq 1 ] && grep -qF 'VERDICT: FAIL — 1 blocking' <<<"$SROUT"; then
  ok "resolver-good-near-miss: the same project with the good grammar exits 1 on its one misplaced file"
else bad "resolver-good-near-miss: rc=$SRRC; want exit 1 and 'VERDICT: FAIL — 1 blocking', got: $(grep -E 'ZERO|VERDICT|NOT-APPLICABLE' <<<"$SROUT" | tr '\n' ';')"; fi

# =============================================================================
# 4. --report ADDS DETAIL AND CHANGES NO VERDICT. A reporting flag that also
#    relaxes the gate is a gate with an off switch in its own usage line.
# =============================================================================
W3="$(clone_world)"
( vreal --root "$W3" ) >/dev/null 2>&1; R_PLAIN=$?
R_OUT="$(vreal --root "$W3" --report 2>&1)"; R_REP=$?
[ "$R_PLAIN" -eq "$R_REP" ] && ok "--report leaves the exit code alone ($R_PLAIN both ways)" \
                            || bad "--report changed the exit code: $R_PLAIN -> $R_REP"
grep -q 'REPORT —' <<<"$R_OUT" && ok "--report actually adds the census" \
                               || bad "--report added nothing, so the flag is inert"
grep -q 'Story-corpus spelling split' <<<"$R_OUT" \
  && ok "the census names the story-corpus spelling split the migration has to read" \
  || bad "the census omits the story spelling split"
rm -rf "$W3"

# =============================================================================
# 5. RELATIVE INVOCATION. The resolver is found BESIDE this script, and resolving
#    that after the cd into the consumer looks for it inside a tree it does not
#    live in. Measured on the migration: the absolute call a fixture makes worked
#    and the relative call every operator types died at `cd: core/scripts`.
# =============================================================================
W4="$(clone_world)"
VDIR="$(dirname "$VAL")"; VBASE="$(basename "$VAL")"; MBASE="$(basename "$MIG")"
# The relative run is the cli-block cell: the program typed as `./<name>` from its own directory, compared with the
# in-process call from that directory on the same tree.
eqv cli-block "$VDIR" "./$VBASE" --root "$W4"; EQB=$?; RREL="$(eq_rc cli-block)"
[ "$RREL" -eq 1 ] && ok "the validator run by a RELATIVE path still judges the tree (exit 1)" \
                  || bad "relative invocation of the validator gave $RREL, expected 1"
if [ "$EQB" -eq 0 ] && grep -q '^BLOCKING —' "$EQ/cli-block.cl.out"; then
  ok "cli-block: the program blocks the pre-migration tree exactly as the in-process call does (stdout, stderr, exit 1)"
else bad "cli-block: the program and the in-process call differ, or no BLOCKING block was printed ($(eq_twin cli-block))"; fi
eqv cli-usage "$VDIR" "$VAL" --no-such-option; EQU=$?
if [ "$EQU" -eq 0 ] && [ "$(eq_rc cli-usage)" = 2 ] && [ ! -s "$EQ/cli-usage.cl.out" ] \
   && grep -qF "unknown option '--no-such-option'" "$EQ/cli-usage.cl.err"; then
  ok "cli-usage: the program refuses an unknown option exactly as the in-process call does (stderr, exit 2)"
else bad "cli-usage: the program and the in-process call differ, or the outcome is not exit 2 naming the option ($(eq_twin cli-usage))"; fi
eqv cli-help "$VDIR" "$VAL" --help; EQH=$?
if [ "$EQH" -eq 0 ] && [ "$(eq_rc cli-help)" = 0 ] && grep -q '^validate-artifact-paths.sh' "$EQ/cli-help.cl.out"; then
  ok "cli-help: --help prints the validator's own header in process exactly as the program does (the \$0 port; exit 0)"
else bad "cli-help: --help differs in process, or does not print the validator's header ($(eq_twin cli-help))"; fi
# In process, and still the same question: inproc_run sources the RELATIVE path, so the migration's BASH_SOURCE[0] is
# relative when it looks for the resolver beside itself. The marker names the subject by its full path.
MREL="$(cd "$VDIR/.." || exit 125; ip_mark "$MIG"; inproc_run "$(basename "$VDIR")/$MBASE" map_main --root "$W4" 2>&1)"; RREL2=$?
ip_ran "$RREL2" "the migration (relative path)"
MRELN="$(sed -n 's/^  moves planned: *//p' <<<"$MREL")"
if [ "$RREL2" -eq 0 ] && grep -qF 'DRY RUN' <<<"$MREL" && [ "${MRELN:-0}" -gt 0 ]; then
  ok "the migration run by a relative path from one level up still plans ($MRELN moves, exit 0)"
else bad "relative invocation of the migration gave $RREL2 and planned '${MRELN:-none}' moves, expected exit 0 and a non-empty DRY RUN plan"; fi
rm -rf "$W4"

# =============================================================================
# 6. NOT-SPRINT-IDS (BL-1317). A consumer's domain ids (`s93-2`, `s3`) carry the sprint-token
#    shape; declared under the consumer file's `not-sprint-ids:` block, the validator and the
#    write guard read past them. Each acquittal has a near-miss twin that must still be judged:
#    an id the declaration does not cover (`s93-20`: a declared id's prefix, no right boundary),
#    an undeclared cross-sprint path, a component that is WHOLLY a declared token (`s3/` under
#    `s5/`: the mask never hides a slot-shaped component), and a declared id beside a real token (`s3-s317`: 317 still
#    counts). The equality join with the migration is re-taken on this declared tree, and the
#    unreadable entries are named in the same run.
# =============================================================================
NW="$(clone_world)"
( cd "$NW" || exit 1
  for f in docs/retro/s326/s93-2-zero-price-analysis.md docs/retro/s327/s93-20-near.md \
           docs/retro/s312/evidence/s297-64-ids.lst docs/retro/s5/s3/kind.md \
           docs/retro/s320/rootcause-s3-s317-x.md docs/reviews/s300-x/s93-2-y.md; do
    mkdir -p "${f%/*}" && printf 'x\n' > "$f" || exit 1
  done
  printf 'not-sprint-ids:\n  s93-2\n  S3\n   s77\n  docs/s3\n  foo\nnot-sprint-ids: s9\nnot-sprint-ids: \n  s88\n' > .claude/skills/ai-dlc/artifact-paths.md
  # The guard's installed layout: the resolver at scripts/ai-dlc/, the install marker.
  mkdir -p scripts/ai-dlc && cp "$CONFIG" scripts/ai-dlc/artifact-path-config.sh && : > .claude/.ai-dlc-version
  git add -A && git commit -qm "declared ids" ) >/dev/null 2>&1 \
  || { echo "FIXTURE ERROR: the not-sprint-ids world did not build" >&2; exit 2; }

# THE RESOLVER'S CLI CELLS: one passing input and one refused one, each asked in process and once as a program.
cfg_cell() { # cfg_cell <cell-id> <args...> -> 0 when the two sides are identical
  local id="$1"; shift
  ipf "$CONFIG" apc_main "$@" > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  ip_ran "$(cat "$EQ/$id.ip.rc")" "the resolver ($id)"
  FXCELL="$id" bash "$CONFIG" "$@" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  eq_same "$id"
}
cfg_cell cli-cfg-ids --not-sprint-ids --root "$NW"; EQC=$?
NSI_RC="$(cat "$EQ/cli-cfg-ids.ip.rc")"; NSI_IDS="$(cat "$EQ/cli-cfg-ids.ip.out" "$EQ/cli-cfg-ids.ip.err")"
if [ "$EQC" -eq 0 ] && [ "$(eq_rc cli-cfg-ids)" = 0 ] && [ -s "$EQ/cli-cfg-ids.cl.out" ]; then
  ok "cli-cfg-ids: the resolver answers --not-sprint-ids as a program exactly as in process (stdout, stderr, exit 0)"
else bad "cli-cfg-ids: the program and the in-process call differ, or the outcome is not exit 0 with ids ($(eq_twin cli-cfg-ids))"; fi
cfg_cell cli-cfg-usage --no-such-option; EQC=$?
if [ "$EQC" -eq 0 ] && [ "$(eq_rc cli-cfg-usage)" = 2 ] && [ ! -s "$EQ/cli-cfg-usage.cl.out" ] \
   && grep -qF "unknown option '--no-such-option'" "$EQ/cli-cfg-usage.cl.err"; then
  ok "cli-cfg-usage: the resolver refuses an unknown option as a program exactly as in process (stderr, exit 2)"
else bad "cli-cfg-usage: the program and the in-process call differ, or the outcome is not exit 2 naming the option ($(eq_twin cli-cfg-usage))"; fi
[ "$NSI_RC" -eq 0 ] && [ "$NSI_IDS" = $'s93-2\ns3' ] \
  && ok "--not-sprint-ids prints the two readable ids, lowercased, and drops the unreadable ones (exit 0)" \
  || bad "--not-sprint-ids rc=$NSI_RC printed [$(tr '\n' ' ' <<<"$NSI_IDS")], want exactly [s93-2 s3]"

NOUT="$(vreal --root "$NW" --report 2>&1)"; NRC=$?
NBLOCK="$(blocking_of "$NOUT")"
# census_has <CLASS> <dir>: the --report census row for that class and directory is present.
census_has() { grep -qE "^ +[0-9]+ $1"$'\t'"$2\$" <<<"$NOUT"; }
[ "$NRC" -eq 1 ] && census_has AMBIGUOUS docs/retro/s5/s3 \
  && ok "ids: a component that is WHOLLY a declared token (s3/ under s5/, s3 declared) is still a sprint: AMBIGUOUS -- the mask never hides a slot" \
  || bad "ids: docs/retro/s5/s3/kind.md is not AMBIGUOUS (rc=$NRC) -- a declaration hid a slot-shaped component"
grep -qxF 'docs/reviews/s300-x/s93-2-y.md' <<<"$NBLOCK" \
  && ok "ids: s300-x/s93-2-y.md BLOCKS on its one sprint (300): the declared s93-2 below it is not a second one" \
  || bad "ids: docs/reviews/s300-x/s93-2-y.md did not block -- the declared s93-2 was read as a second sprint"
if census_has AMBIGUOUS docs/retro/s327 && ! census_has AMBIGUOUS docs/retro/s326 \
   && ! census_has NONCONFORMING docs/retro/s326; then
  ok "ids: the declared s93-2 under s326/ is acquitted, while the undeclared s93-20 under s327/ is still AMBIGUOUS"
else bad "ids: the s326/s327 pair did not split (s326 must be absent from the census, s327 AMBIGUOUS): $(grep -E 'docs/retro/s32[67]' <<<"$NOUT" | tr '\n' ';')"; fi
census_has AMBIGUOUS docs/retro/s312/evidence \
  && ok "ids: the undeclared cross-sprint s312/evidence/s297-64-ids.lst is still reported AMBIGUOUS" \
  || bad "ids: the undeclared cross-sprint s297 path is no longer reported AMBIGUOUS"
census_has AMBIGUOUS docs/retro/s320 \
  && ok "ids: rootcause-s3-s317-x.md under s320/ is still AMBIGUOUS with s3 declared -- 317 still counts beside the masked id" \
  || bad "ids: rootcause-s3-s317-x.md under s320/ is not AMBIGUOUS -- masking s3 swallowed the s317 beside it"
# The two mis-shaped headers (an inline value, a trailing space) and the one three-space entry are each named,
# and nothing else is: the exact header and its two-space entries (s93-2, S3) are the near-miss, held by the counts.
N_HDR="$(grep -cF "header line 'not-sprint-ids:" <<<"$NOUT")" || N_HDR=0
N_SHP="$(grep -cF "is not read: an entry is indented exactly two spaces" <<<"$NOUT")" || N_SHP=0
if grep -qF "header line 'not-sprint-ids: s9' that is not exactly" <<<"$NOUT" \
   && grep -qF "header line 'not-sprint-ids: ' that is not exactly" <<<"$NOUT" \
   && grep -qF "'not-sprint-ids:' line '   s77' is not read" <<<"$NOUT" \
   && [ "$N_HDR" -eq 2 ] && [ "$N_SHP" -eq 1 ] \
   && grep -qF "'not-sprint-ids:' entry 'docs/s3' is not read" <<<"$NOUT" \
   && grep -qF "'not-sprint-ids:' entry 'foo' is not read" <<<"$NOUT" \
   && ! grep -qF "entry 's93-2'" <<<"$NOUT" && grep -q '^DECLARATION —' <<<"$NOUT"; then
  ok "ids: the DECLARATION row names the inline-valued header, the trailing-space header, the three-space entry, the entry with a '/' and the entry with no token shape, and not the well-formed header or the readable s93-2"
else bad "ids: the DECLARATION row is missing, misses an unreadable line (headers=$N_HDR want 2, shape=$N_SHP want 1), or names a readable one: $(grep -F 'UNREADABLE' <<<"$NOUT" | cut -c1-120 | tr '\n' ';')"; fi

# THE JOIN, ON THE DECLARED TREE: the blocking set equals the set the migration moves.
ipf "$MIG" map_main --root "$NW" --apply >/dev/null 2>&1; ip_ran $? "the migration (--apply, declared tree)"
NMOVED="$(cd "$NW" && git status --porcelain -M | sed -n 's/^R[ M]*\(.*\) -> .*$/\1/p' | sort)"
if [ -n "$NBLOCK" ] && [ "$NBLOCK" = "$NMOVED" ] && grep -qxF 'docs/reviews/s300-x/s93-2-y.md' <<<"$NMOVED"; then
  ok "ids: on the declared tree the validator's blocking set equals the migration's move set ($(grep -c . <<<"$NBLOCK") paths, the declared-id path among them)"
else
  bad "ids: on the declared tree the validator and the migration disagree about the governed set"
  diff <(printf '%s\n' "$NBLOCK") <(printf '%s\n' "$NMOVED") | sed 's/^/        /'
fi

# THE WRITE GUARD. A deny is a JSON decision on stdout; an allow is silence. Each allow has a
# deny twin one property apart in the same world, so a guard that never answers fails here.
# Asked in process; the allow, the deny and the Bash report are also its cli cells. The hook exits 0 on every path, so any other
# status in process means the harness, not the hook, answered: FIXTURE BROKEN. The deny's provenance nonce is read from
# the world's own store, which the first deny writes, so the two sides carry the same one.
# A payload argument starting with `{` is passed as it is; anything else is the path of a Write.
guard_in() { case "$1" in '{'*) printf '%s' "$1" ;; *) printf '{"tool_name":"Write","tool_input":{"file_path":"%s"}}' "$1" ;; esac; }
guard() { # guard <id> <path> -> $EQ/<id>.ip.{out,err,rc}, in process
  local rc
  guard_in "$2" | CLAUDE_PROJECT_DIR="$NW" ipf "$HOOK" apg_main > "$EQ/$1.ip.out" 2> "$EQ/$1.ip.err"; rc=$?
  echo "$rc" > "$EQ/$1.ip.rc"
  [ "$rc" -eq 0 ] || { echo "FIXTURE BROKEN: the in-process guard call $1 exited $rc; the hook only ever exits 0: $(head -c 300 "$EQ/$1.ip.err")" >&2; exit 2; }
}
guard_cl() { # guard_cl <cell-id> <path> -> 0 when the hook started as a program gives the in-process answer
  guard_in "$2" | FXCELL="$1" CLAUDE_PROJECT_DIR="$NW" bash "$HOOK" > "$EQ/$1.cl.out" 2> "$EQ/$1.cl.err"; echo "$?" > "$EQ/$1.cl.rc"
  eq_same "$1"
}
guard cli-guard-allow docs/reviews/s93-2-x.md;  G_ID="$(cat "$EQ/cli-guard-allow.ip.out")"
guard cli-guard-deny docs/reviews/s93-20-x.md;  G_NEAR="$(cat "$EQ/cli-guard-deny.ip.out")"
guard guard-two docs/reviews/s3-s317-x.md;      G_N4="$(cat "$EQ/guard-two.ip.out")"
if guard_cl cli-guard-allow docs/reviews/s93-2-x.md && [ "$(eq_rc cli-guard-allow)" = 0 ] && [ ! -s "$EQ/cli-guard-allow.cl.out" ]; then
  ok "cli-guard-allow: the hook started as a program allows s93-2-x.md exactly as in process (silent stdout, stderr, exit 0)"
else bad "cli-guard-allow: the program and the in-process call differ, or the outcome is not a silent exit 0 ($(eq_twin cli-guard-allow))"; fi
if guard_cl cli-guard-deny docs/reviews/s93-20-x.md && [ "$(eq_rc cli-guard-deny)" = 0 ] \
   && grep -qF '"permissionDecision": "deny"' "$EQ/cli-guard-deny.cl.out"; then
  ok "cli-guard-deny: the hook started as a program denies s93-20-x.md exactly as in process (stdout, stderr, exit 0)"
else bad "cli-guard-deny: the program and the in-process call differ, or the outcome is not a deny at exit 0 ($(eq_twin cli-guard-deny))"; fi
if [ -z "$G_ID" ] && grep -qF '"permissionDecision": "deny"' <<<"$G_NEAR"; then
  ok "guard: a Write of the declared s93-2-x.md is allowed, and its undeclared twin s93-20-x.md is denied"
else bad "guard: declared s93-2-x.md gave [$(head -c 120 <<<"$G_ID")], undeclared s93-20-x.md gave [$(head -c 120 <<<"$G_NEAR")]"; fi
grep -qF 'docs/reviews/s317/s3-x.md' <<<"$G_N4" \
  && ok "guard: s3-s317-x.md with s3 declared is denied for sprint 317 and told docs/reviews/s317/s3-x.md, the id kept" \
  || bad "guard: s3-s317-x.md was not denied toward docs/reviews/s317/s3-x.md: [$(head -c 200 <<<"$G_N4")]"

# THE BASH BRANCH (PostToolUse). Four untracked files in the same world: one the command names, one only the response's
# stdout names, a declared-id twin the command names (exempt), and a blamed one the call names nowhere. The report
# lists exactly the first two, and each claim leaves a marker.
for f in s41-cmd s42-out s93-2-twin s43-unnamed; do : > "$NW/docs/reviews/$f.md" || { echo "FIXTURE ERROR: cannot seed $f.md" >&2; exit 2; }; done
G_POST='{"hook_event_name":"PostToolUse","tool_name":"Bash","tool_input":{"command":"touch docs/reviews/s41-cmd.md docs/reviews/s93-2-twin.md"},"tool_response":{"stdout":"wrote docs/reviews/s42-out.md","stderr":""}}'
G_MARKS="$NW/.git/ai-dlc-artifact-path-reported"
G_WANT=$'docs/reviews/s41-cmd.md\ndocs/reviews/s42-out.md'
marked() { cat "$G_MARKS"/*/path 2>/dev/null | sort; }
guard guard-report "$G_POST"
G_LIST="$(jq -r 'select(.decision == "block") | .reason' < "$EQ/guard-report.ip.out" 2>/dev/null | sed -n 's/^- \(.*\)    remedy: .*$/\1/p' | sort)"
[ "$G_LIST" = $'docs/reviews/s41-cmd.md -> docs/reviews/s41/cmd.md\ndocs/reviews/s42-out.md -> docs/reviews/s42/out.md' ] && [ "$(marked)" = "$G_WANT" ] \
  && ok "guard-report: a Bash call is told the file its command names and the file its stdout names, each with its destination, and both are marked; the declared-id twin and the unnamed file are not listed" \
  || bad "guard-report: listed [$(tr '\n' ';' <<<"$G_LIST")], marked [$(marked | tr '\n' ';')]"
guard guard-again "$G_POST"
[ ! -s "$EQ/guard-again.ip.out" ] && [ ! -s "$EQ/guard-again.ip.err" ] && [ "$(marked)" = "$G_WANT" ] \
  && ok "guard-again: the same call again is silent, and both markers are still there" \
  || bad "guard-again: the repeat was not silent or the markers changed (out=[$(head -c 200 "$EQ/guard-again.ip.out")], marked [$(marked | tr '\n' ';')])"
for x in out err rc; do cp "$EQ/guard-report.ip.$x" "$EQ/cli-guard-report.ip.$x" || { echo "FIXTURE ERROR: cannot copy guard-report.ip.$x" >&2; exit 2; }; done
rm -rf "$G_MARKS"
if guard_cl cli-guard-report "$G_POST" && [ "$(eq_rc cli-guard-report)" = 0 ] \
   && grep -qF 'docs/reviews/s42-out.md' "$EQ/cli-guard-report.cl.out"; then
  ok "cli-guard-report: the hook started as a program reports the same two files exactly as in process (stdout, stderr, exit 0)"
else bad "cli-guard-report: the program and the in-process call differ, or the outcome is not a report at exit 0 ($(eq_twin cli-guard-report))"; fi
rm -rf "$NW"

# =============================================================================
# 7. CORE'S OWN GATE-EVIDENCE PRESCRIPTIONS. Sections 1-6 hold a CONSUMER's real
#    filenames to the grammar. This section holds the two prescriptions that
#    PRODUCE those filenames, and it exists because the consumer's four-position
#    mess was core's own prose faithfully executed: `code-reviewer.md` said
#    `docs/reviews/<story-id>-review.md`, which places no slot, and `qa.md` said
#    nothing at all — so the role invented a path and put the sprint where a
#    reader can see it, in the basename.
#
#    THREE ARMS, AND THE FIRST IS THE ONE THE OTHER TWO CANNOT COVER.
#      * PRESENCE. An arm that only looks for a BAD path scores a file
#        prescribing NOTHING as clean, and that was QA's exact pre-fix state.
#        The absence is the defect. It is asserted per role file, BY NAME,
#        because an absence has no other owner to be asserted against — a
#        corpus-wide scan cannot report a prescription that is not in it.
#      * THE SLOT IS PLACED. Fires on a revert to a basename-only prescription.
#      * NO TOKEN OUTSIDE THE SLOT. Fires on a revert to a sprint-carrying
#        basename, in any of the four positions measured in the tree.
#
#    NOTHING HERE READS A BASENAME SPELLING, and that is a requirement rather
#    than a nicety. `<story-index>-code-review.md` and `code-review-<story-index>.md`
#    are both correct under the grammar; a fixture rejecting a competent author's
#    other phrasing is as broken as one accepting the regression. The arms are
#    keyed on the reserved SLOT and on the sprint-token ERE, both RESOLVED from
#    artifact-path-config.sh, and the near-miss probes below are that claim's proof.
#
#    THERE IS DELIBERATELY NO LEDGER EXEMPTION HERE, unlike the corpus-wide
#    invariant that reads the same grammar. The ledger is empty, so reading it
#    would be a guard with no subject; and gate evidence is the one class whose
#    re-ledgering should cost an operator a red fixture rather than a quiet
#    carve-out. If a migration ever needs one, this arm is where that decision
#    surfaces.
# =============================================================================
GP_TOK_RE="$(ipf "$CONFIG" apc_main --token-re-prescribed 2>/dev/null)"; ip_ran $? "the resolver (--token-re-prescribed)"
GP_SLOT_RE="$(ipf "$CONFIG" apc_main --slot-re-prescribed 2>/dev/null)"; ip_ran $? "the resolver (--slot-re-prescribed)"
# A REFUSAL, never a fallback to a local literal. An empty ERE makes `grep -qE`
# match every component: the slot expression would exempt everything and the token
# expression would flag everything, and the first of those is a silent clean run.
[ -n "$GP_TOK_RE" ] && [ -n "$GP_SLOT_RE" ] \
  || { echo "FIXTURE ERROR: artifact-path-config.sh answered neither --token-re-prescribed nor --slot-re-prescribed; section 7 has no predicate" >&2; exit 2; }

# The reviews area is the LOCATION this section is keyed on, and it is required to be
# a live entry in the grammar's own `areas:` block. Renaming the area out from under
# this section makes it fail loudly here rather than scan an empty set and report PASS.
# `--root` is pointed at an empty directory on purpose: this asks what CORE declares,
# which must be the same answer in both install layouts.
GP_EMPTY="$(mktemp -d "${TMPDIR:-/tmp}/apconf-gp-root-XXXXXX")"
GP_AREAS="$(ipf "$CONFIG" apc_main --areas --root "$GP_EMPTY" --grammar "$GRAMMAR" 2>/dev/null)"; ip_ran $? "the resolver (--areas)"
GP_AREA="$(grep -x 'docs/reviews' <<<"$GP_AREAS" || true)"
if [ -n "$GP_AREA" ]; then
  ok "the reviews area '$GP_AREA' is declared in the grammar's areas: block — the control on every arm in this section"
else
  bad "the grammar declares no 'docs/reviews' area (it declares: $(tr '\n' ' ' <<<"$GP_AREAS")); every arm below would scan an empty set and report a pass it did not earn"
  GP_AREA='docs/reviews'
fi

# Every path a rule file prescribes STRICTLY BELOW the reviews area root, one per line.
# The bare area root is excluded by the trailing `/.` requirement: an area is durable by
# definition and naming one is not a prescription of an artifact.
gp_prescribed() {
  grep -ohE "${GP_AREA}/[A-Za-z0-9_./<>{}*-]+" "$1" 2>/dev/null \
    | sed -e 's/[.,)]*$//' -e 's#/*$##' | grep -E "^${GP_AREA}/." | sort -u
}

# One finding per line over one file; silence means the file conforms.
#   NO-PRESCRIPTION      nothing under the area at all
#   NO-SLOT <path>       prescribed, but no component spells the reserved slot
#   TOKEN <path> <comp>  a component outside the slot carries a sprint token
gp_findings() {
  local p c rest slot n=0
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    n=$((n+1)); slot=0; rest="$p"
    while [ -n "$rest" ]; do
      c="${rest%%/*}"
      if [ "$c" = "$rest" ]; then rest=""; else rest="${rest#*/}"; fi
      [ -n "$c" ] || continue
      if grep -qE "$GP_SLOT_RE" <<<"$c"; then slot=1
      elif grep -qE "$GP_TOK_RE" <<<"$c"; then printf 'TOKEN %s %s\n' "$p" "$c"; fi
    done
    [ "$slot" -eq 1 ] || printf 'NO-SLOT %s\n' "$p"
  done < <(gp_prescribed "$1")
  [ "$n" -gt 0 ] || printf 'NO-PRESCRIPTION\n'
}

# --- THE PROBE, AND IT RUNS BEFORE THE CORPUS -------------------------------------
# Both directions, in a tree that is not the corpus. A scan that flags everything and a
# scan that discriminates produce the same three `ok` lines from the offenders alone.
GP_PROBE="$(mktemp -d "${TMPDIR:-/tmp}/apconf-gp-XXXXXX")"
# OFFENDER: the spelling code-reviewer.md actually carried. Places no slot at all.
printf 'For each review, create a file at `%s/<story-id>-review.md`:\n' "$GP_AREA" > "$GP_PROBE/no-slot.md"
# OFFENDER: the sprint in the BASENAME. It places the slot correctly, and that is
# deliberate — the two arms below overlap on the expanded form a role invents when it is
# handed no slot at all (`docs/reviews/s306-story-1-gate1.md` is BOTH slotless and
# token-bearing), and a probe scoring two arms at once proves neither of them discriminates.
# The no-slot probe above owns the missing-slot case; this one owns the token case alone.
printf 'Write the verdict to `%s/s<N>/s306-gate2-qa.md` when done.\n' "$GP_AREA" > "$GP_PROBE/token.md"
# OFFENDER: prescribes nothing under the area. qa.md's exact pre-fix state, and the case
# a "no bad path" scan passes.
printf 'Message **lead** when all tasks for a story are validated.\n' > "$GP_PROBE/absent.md"
# NEAR-MISS: conforming, and DELIBERATELY not the basename core ships. If this fires, the
# arms are reading a filename rather than the grammar, which is a fixture that would
# reject the next competent author.
printf 'For each review, create a file at `%s/s<N>/code-review-<story-index>.md`:\n' "$GP_AREA" > "$GP_PROBE/other-spelling.md"
# NEAR-MISS: the all-sprints slot is the SAME reserved slot quantified over every sprint,
# and a digit-led STORY INDEX in the basename is not a sprint token.
printf 'Read `%s/s*/2-gate2-qa.md` across sprints.\n' "$GP_AREA" > "$GP_PROBE/all-sprints.md"

# $1 probe basename  $2 finding kind that must appear, empty = must stay silent  $3 claim
gp_probe() {
  local got; got="$(gp_findings "$GP_PROBE/$1.md")"
  if [ -z "$2" ]; then
    if [ -z "$got" ]; then ok "$(printf 'PROBE quiet on %-15s %s' "$1" "$3")"
    else bad "$(printf 'PROBE fired on the CONFORMING %s — %s; got: %s' "$1" "$3" "$(tr '\n' ';' <<<"$got")")"; fi
  else
    if grep -q "^$2" <<<"$got"; then ok "$(printf 'PROBE flags %-15s %s' "$1" "$3")"
    else bad "$(printf 'PROBE did NOT flag %s as %s — %s; got: %s' "$1" "$2" "$3" "${got:-<nothing>}")"; fi
  fi
}
gp_probe no-slot        NO-SLOT         "a prescription placing no s<N>/ slot is reported"
gp_probe token          TOKEN           "a sprint token in the basename is reported"
gp_probe absent         NO-PRESCRIPTION "a role file prescribing NOTHING is reported — the absence is the defect"
gp_probe other-spelling ""              "a conforming path whose basename is spelled the OTHER way is accepted"
gp_probe all-sprints    ""              "the s*/ slot and a digit-led story index are accepted"

# --- CWD-INVARIANCE, asserted here rather than inherited from how the suite drives ---
# this file. Both sides are required NON-EMPTY before they are compared: two empty
# answers are equal and establish nothing.
gp_a="$(gp_findings "$GP_PROBE/token.md")"; gp_b="$( cd / && gp_findings "$GP_PROBE/token.md" )"
if [ -n "$gp_a" ] && [ "$gp_a" = "$gp_b" ]; then
  ok "the scan answers identically from / and from the invoking cwd (non-empty both ways)"
else
  bad "the scan is cwd-dependent or empty: '$(tr '\n' ';' <<<"$gp_a")' here vs '$(tr '\n' ';' <<<"$gp_b")' from /"
fi

# --- THE CORPUS -------------------------------------------------------------------
for gp_role in "code-reviewer:$ROLE_CR" "qa:$ROLE_QA"; do
  gp_name="${gp_role%%:*}"; gp_file="${gp_role#*:}"
  gp_n="$(gp_prescribed "$gp_file" | grep -c .)"
  gp_got="$(gp_findings "$gp_file")"
  if [ "$gp_n" -eq 0 ]; then
    # Both arms below are SKIPPED, not passed. Printing `ok` here is exactly the
    # zero-verification pass section 3 refuses one layer out.
    bad "$gp_name prescribes NO gate-evidence path under $GP_AREA/ — the role will invent one, and the two conformance arms below are SKIPPED rather than passed"
    continue
  fi
  ok "$gp_name prescribes $gp_n path(s) under $GP_AREA/ — the control on both arms below"
  if grep -q '^NO-SLOT' <<<"$gp_got"; then
    bad "$gp_name prescribes a gate-evidence path that places no reserved slot:"$'\n'"$(grep '^NO-SLOT' <<<"$gp_got" | sed 's/^/          /')"
  else
    ok "...every one of them spells the reserved s<N>/ slot, whatever the basename is called"
  fi
  if grep -q '^TOKEN' <<<"$gp_got"; then
    bad "$gp_name prescribes a gate-evidence path carrying a sprint token outside the slot:"$'\n'"$(grep '^TOKEN' <<<"$gp_got" | sed 's/^/          /')"
  else
    ok "...and none of them carries a sprint token outside it"
  fi
done
if ! cmp -s "$EQ/cli-pass.cl.rc" "$EQ/cli-block.cl.rc" && ! cmp -s "$EQ/cli-block.cl.rc" "$EQ/cli-usage.cl.rc" \
   && ! cmp -s "$EQ/cli-pass.cl.out" "$EQ/cli-help.cl.out"; then
  ok "cli cells discriminate: pass, block and usage exit 0, 1 and 2, and the two exit-0 cells print different text"
else bad "cli cells do not discriminate: two of cli-pass, cli-block, cli-usage share an exit, or cli-pass printed what cli-help did"; fi
rm -rf "$GP_PROBE" "$GP_EMPTY" "$TPL" "$W" "$WE" "$EQ"

echo
report_end artifact-path-conformance
