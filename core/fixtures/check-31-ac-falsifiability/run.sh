#!/usr/bin/env bash
# Exercise validate-ac-falsifiability.sh (gate-validation Check 31).
#
# Exit 0 iff:
#   - bad-unbounded.md      FAILS (1)  -- a forbidden term on the AC header line
#   - bad-continuation.md   FAILS (1)  -- forbidden term on a CONTINUATION line;
#                                         a line-scoped check misses this one
#   - dangling-evidence.md  FAILS (1)  -- prior_evidence path not on disk
#   - dangling-anchor.md    FAILS (1)  -- path resolves, anchor absent
#   - good-bounded.md       PASSES (0) -- OVER-FIRE CONTROL. An AC entirely about
#                                         covering a set, correctly bounded, using
#                                         no forbidden term. Proves the check
#                                         discriminates on the word, not the topic.
#   - good-evidence.md      PASSES (0) -- OVER-FIRE CONTROL, resolvable citation
#   - waiver.md             PASSES (0) -- waiver path reachable, AND the waiver is
#                                         REPORTED on stdout (suppresses the FAIL,
#                                         never the report)
#   - undeclared-form.md    DISARMS (2) -- declares ACs, presents none in the form
#                                          stories-test-strategy.md mandates. Must
#                                          NOT exit 0: an AC the checker cannot read
#                                          is not an AC that passed.
#   - an empty term list    DISARMS (2) -- FAIL-CLOSED control. A zero-term lexicon
#                                          reports every story clean and prints the
#                                          same shape of line as a real pass.
#
# THE SUBJECT IS ASKED IN PROCESS. It is loadable (acf_main), so every case is one inproc_run pass. Five program starts
# remain (the twin cells at the end), each compared byte for byte (stdout, stderr, exit) with an in-process pass on the
# same input.
set -u
DIR="$(cd "$(dirname "$0")" && pwd)"

V=""
for cand in \
  "$DIR/../../scripts/validate-ac-falsifiability.sh" \
  "$DIR/../../../scripts/ai-dlc/validate-ac-falsifiability.sh" \
  "$DIR/../../core/scripts/validate-ac-falsifiability.sh"; do
  [ -f "$cand" ] && V="$cand" && break
done
[ -n "$V" ] || { echo "run.sh: could not locate validate-ac-falsifiability.sh" >&2; exit 2; }

# The lexicon lives in the step file, not in the validator. Resolve it explicitly so
# the fixture drives the same list the pipeline does.
LEX=""
for cand in \
  "$DIR/../../skills/ai-dlc/steps/stories-test-strategy.md" \
  "$DIR/../../../.claude/skills/ai-dlc/steps/stories-test-strategy.md" \
  "$DIR/../../core/skills/ai-dlc/steps/stories-test-strategy.md"; do
  [ -f "$cand" ] && LEX="$cand" && break
done
[ -n "$LEX" ] || { echo "run.sh: could not locate stories-test-strategy.md (the lexicon home)" >&2; exit 2; }

# shellcheck source=/dev/null
. "$DIR/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$DIR/../lib/layout.sh" || { echo "FIXTURE ERROR: lib/layout.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$DIR/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/scripts/validate-ac-falsifiability.sh"

# THE PRE-WRAP GATE. A subject with neither half of the wrap (`acf_main() {`, the column-0 source guard) predates it and
# SKIPs; exactly one half is a respelled subject this fixture cannot drive, and FAILs before anything is loaded.
acf_halves() { # acf_halves <file> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF 'acf_main() {' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_ph="$(acf_halves "$V")" || exit 2
case "$_ph" in
  11) : ;;
  00) echo "SKIP: check-31-ac-falsifiability: $V predates the in-process wrap. Nothing was asserted."; fx_skip_exit "$DIR" ;;
  *) bad "$V carries one half of the in-process wrap (acf_main line, column-0 source guard: $_ph) -- a respelled subject this fixture cannot drive"
     report_end check-31-ac-falsifiability ;;
esac
# The load sources the subject in THIS shell: a top-level `exit 0` in it would end the fixture green with nothing asserted.
# WORK and its own EXIT trap come after the load, so clearing this trap never drops the cleanup.
trap 'echo "FIXTURE BROKEN: loading $V ended the run" >&2; exit 2' EXIT
inproc_load "$V" || { echo "FIXTURE BROKEN: inproc_load of $V failed" >&2; exit 2; }
trap - EXIT

WORK="$(mktemp -d "${TMPDIR:-/tmp}/check-31.XXXXXX")" || { echo "FIXTURE BROKEN: mktemp failed" >&2; exit 2; }
trap 'rm -rf "$WORK"' EXIT

echo "check-31-ac-falsifiability:"

# Never `out=$(...)` for the verdict: command substitution moves the validator's
# status into the assignment's, and a fixture that reads the wrong status proves
# nothing. Run it, then read $?.
expect() { # <expected-rc> <payload, in $DIR unless absolute> <label> [<twin cell that reads this pass>]
  local p="$DIR/$2" t="$WORK/t-${4:-none}" got
  case "$2" in /*) p="$2" ;; esac
  ( cd "$DIR" && inproc_run "$V" acf_main --lexicon-from "$LEX" "$p" ) > "$t.out" 2> "$t.err"
  got=$?; echo "$got" > "$t.rc"
  if [ "$got" -eq "$1" ]; then ok "$3"; else bad "$3 (expected rc=$1, got rc=$got)"; fi
}

# keep_pass <cell> <out> <err> <rc>: hold a pass whose files the next run overwrites, for the twin of that name.
keep_pass() {
  cp "$2" "$WORK/t-$1.out" && cp "$3" "$WORK/t-$1.err" && echo "$4" > "$WORK/t-$1.rc" \
    || { echo "FIXTURE BROKEN: could not keep the in-process pass of $1" >&2; exit 2; }
}
# ran <rc> <what>: inproc_run's own refusals (125 redefined function, 126 unloadable, 127 no entry) are non-zero without the
# subject having run, so an arm that asks only for a non-zero exit reads its status through this first.
ran() {
  case "$1" in 125|126|127) echo "FIXTURE BROKEN: $2: the in-process pass did not run (exit $1)" >&2; exit 2 ;; esac
}
# good-bounded.md is read from a path with a space, so the program's call line must hand its arguments on quoted.
SPACED="$WORK/a spaced story.md"
cp "$DIR/good-bounded.md" "$SPACED" || { echo "FIXTURE BROKEN: could not copy good-bounded.md" >&2; exit 2; }

expect 1 bad-unbounded.md     "a forbidden term on the AC header is rejected" fail
expect 1 bad-continuation.md  "a forbidden term on a CONTINUATION line is rejected (block scope, not line scope)"
expect 1 dangling-evidence.md "an unresolvable prior_evidence path is rejected"
expect 1 dangling-anchor.md   "a resolvable path with an absent anchor is rejected"
expect 0 "$SPACED"            "OVER-FIRE CONTROL: a correctly-bounded set-covering AC passes" pass
expect 0 good-evidence.md     "OVER-FIRE CONTROL: a resolvable prior_evidence citation passes"
expect 2 undeclared-form.md   "a story declaring ACs in an undeclared form DISARMS (never exits 0)" disarm

# REAL bmad-create-epics-and-stories OUTPUT FORM. Its stories carry a BOLD INLINE
# `**Acceptance Criteria:**` label and unnumbered Given/When/Then blocks, and contain
# ZERO `AC` tokens. The first disarm predicate tested only for an Acceptance-Criteria
# HEADING or an `acceptance_criteria:` field, so against this real shape the script
# reported PASS with "0 AC block(s)" on criteria containing BOTH `definitively` and
# `exhaustive` — a silent false pass, which is the defect class this check removes.
expect 2 bmad-gwt-form.md      "PIN: BMAD's real Given/When/Then AC form DISARMS, never passes silently"

# FENCE RULE (BL-1298). A fenced line is never a heading, an AC header or a DISARM trigger.
# fence-heading.md: a fenced `## ` inside AC1, the banned term after it in the same fence;
# the term must still be read as AC1's body. fence-nearmiss.md: the same lines UNFENCED, so
# the `## ` closes AC1 and the term is outside every AC. fence-trigger.md: a fenced
# `## Acceptance Criteria` and `**Given**` in a story with no ACs; bmad-gwt-form.md above is
# its unfenced twin (DISARMS). fence-evidence.md: a fenced `prior_evidence:` example naming a
# path not on disk inside AC1; a fenced line is never a citation, so it is not checked.
# dangling-evidence.md above is its unfenced twin (FAILS). One run per state: the three
# rc-0 stories share one run. fence-unclosed.md: a fence opened at line 4, before the
# Acceptance Criteria heading, and never closed, so every AC below it reads as fenced and its
# 'exhaustive' is never judged; it must FAIL naming the opener. It shares the rc-1 run with
# fence-heading.md, whose fence is closed and must not draw that FAIL.
FH_ERR="$( cd "$DIR" && inproc_run "$V" acf_main --lexicon-from "$LEX" "$DIR/fence-heading.md" "$DIR/fence-unclosed.md" 2>&1 >/dev/null )"; FH_RC=$?
if [ "$FH_RC" -eq 1 ] && grep -qF "FAIL: $DIR/fence-heading.md AC1 states its predicate with 'exhaustive'" <<<"$FH_ERR"; then
  ok "fhd: a fenced '## ' line does not close the AC block; the fenced 'exhaustive' FAILS AC1"
else
  bad "fhd: fenced '## ' closed the AC block (rc=$FH_RC, no AC1 'exhaustive' FAIL line)"
fi
if grep -qF "FAIL: $DIR/fence-unclosed.md: a fence opened at line 4 is never closed" <<<"$FH_ERR" \
   && ! grep -qF "FAIL: $DIR/fence-heading.md: a fence opened at line" <<<"$FH_ERR"; then
  ok "fuc: a fence never closed FAILS naming its opener line; a closed fence does not"
else
  bad "fuc: no 'fence opened at line 4 is never closed' FAIL for fence-unclosed.md, or one for the closed fence in fence-heading.md"
fi
FN_OUT="$( cd "$DIR" && inproc_run "$V" acf_main --lexicon-from "$LEX" "$DIR/fence-evidence.md" "$DIR/fence-nearmiss.md" "$DIR/fence-trigger.md" 2>"$WORK/fn.err" )"; FN_RC=$?
if [ "$FN_RC" -eq 0 ] && grep -qF ': PASS (3 story file(s), 4 AC block(s),' <<<"$FN_OUT"; then
  ok "fnm: an UNFENCED '## ' still closes the AC block, a fenced Acceptance Criteria heading does not DISARM, a fenced prior_evidence is not a citation"
else
  bad "fnm: near-miss, fenced DISARM trigger or fenced citation misread (rc=$FN_RC, expected PASS over 3 stories, 4 AC blocks)"
fi
if grep -qF "FAIL: $DIR/fence-evidence.md AC1 cites 'prior_evidence:" "$WORK/fn.err"; then
  bad "fev: a fenced prior_evidence example was checked as AC1's citation"
elif grep -qF "$DIR/fence-evidence.md" <<<"$FN_OUT"; then
  ok "fev: a fenced prior_evidence example is not checked as a citation (story read: named on the PASS run)"
else
  bad "fev: fence-evidence.md was not named in the run's output"
fi

# The waiver must still be REPORTED. A waiver that silences the report is a hole
# nobody can audit.
# ONE run of waiver.md answers both questions: it used to be run twice, once for the exit code
# (`expect 0`) and once for the stdout line. The exit code and the stdout are captured together
# (never `cmd | grep`, which would take grep's status).
W_OUT="$( cd "$DIR" && inproc_run "$V" acf_main --lexicon-from "$LEX" "$DIR/waiver.md" 2>/dev/null )"; W_RC=$?
if [ "$W_RC" -eq 0 ]; then ok "a declared falsifiability_waiver suppresses the FAIL"
else bad "a declared falsifiability_waiver suppresses the FAIL (expected rc=0, got rc=$W_RC)"; fi
if grep -q 'waiver' <<<"$W_OUT"; then
  ok "the waiver is printed, not silently honoured"
else
  bad "waiver.md passed but printed no waiver line — a suppressed FAIL with no record"
fi

# --- FAIL-CLOSED control ------------------------------------------------------
# An empty lexicon must not be able to report a clean scan.
printf '<!-- AC_UNBOUNDED_TERMS v1 -->\n<!-- AC_UNBOUNDED_TERMS_END -->\n' > "$WORK/empty-lex.md"
( cd "$DIR" && inproc_run "$V" acf_main --lexicon-from "$WORK/empty-lex.md" "$DIR/bad-unbounded.md" ) >/dev/null 2>&1
if [ $? -eq 2 ]; then
  ok "FAIL-CLOSED: a zero-term lexicon exits 2, not 0"
else
  bad "a zero-term lexicon did not exit 2 — the check can be disarmed into a silent pass"
fi
( cd "$DIR" && inproc_run "$V" acf_main --lexicon-from "$WORK/no-such-file.md" "$DIR/bad-unbounded.md" ) >/dev/null 2>&1
if [ $? -eq 2 ]; then
  ok "FAIL-CLOSED: an unreadable lexicon exits 2, not 0"
else
  bad "an unreadable lexicon did not exit 2"
fi

# THE `echo "$@"` ATTACK IS OPEN HERE AND THAT IS RECORDED RATHER THAN PAPERED OVER. The
# lexicon arrives through `--lexicon-from` and the stories are positionals, so a fix echoing
# its arguments rather than what it RESOLVED would satisfy every arm below -- for a
# caller-supplied flag with no defaulted form the two strings are identical and no observation
# here can separate them. `validate-ac-falsifiability.sh` DOES default its lexicon when the
# flag is omitted (it walks candidates), so the arm that would close this drives the validator
# with NO `--lexicon-from` and requires the DEFAULTED path to appear. That arm is not built;
# the gap is stated so the next author knows it is a gap and not a covered case.
# --- CORPUS IDENTITY on the PASS line -----------------------------------------
# THE DEFECT. Both inputs are caller-supplied — the lexicon through `--lexicon-from`, the
# stories as positional arguments — and the PASS line reported only a TALLY:
# `PASS (1 story file(s), 2 AC block(s), 9 term(s) loaded, 0 waiver(s))`. Two runs over two
# different trees holding identical bytes were therefore BYTE-IDENTICAL. The lexicon is the
# consequential half: it is the term list the whole check is, and `9 term(s) loaded` is a
# COUNT, which is exactly what cannot distinguish this sprint's list from another's.
#
# THE ARM IS KEYED ON DISCRIMINATION, NOT ON A SPELLING. The pair is driven twice over two
# mktemp corpora seeded with the same bytes; the outputs must DIFFER **and** each must carry
# ITS OWN two paths. Those halves are separate requirements and the second is load-bearing:
# a nonce, a PID or a timestamp makes two runs differ while naming nothing. No label text is grepped, so re-wording `lexicon:` leaves the arm
# working; what it demands is the resolved path, and the roots are mktemp names, so no
# implementation can hardcode the literal it needs.
#
# IT IS PRESENCE-SHAPED — two paths must APPEAR in a run that reached the PASS emitter — so
# a subject replaced by `exit 0` fails it by construction.
AC_IDENT_WHY=""
ac_ident_corpus() {   # -> prints a fresh corpus root holding a copy of the passing pair
  local d
  d="$(mktemp -d "$WORK/ident.XXXXXX")" || return 1
  cp "$LEX"                 "$d/lexicon.md" || return 1
  cp "$DIR/good-bounded.md" "$d/story.md"   || return 1
  printf '%s\n' "$d"
}
ac_ident_holds() {   # <validator>
  local v="$1" a b oa ob ra rb
  AC_IDENT_WHY=""
  a="$(ac_ident_corpus)" || { AC_IDENT_WHY="could not build corpus A"; return 1; }
  b="$(ac_ident_corpus)" || { AC_IDENT_WHY="could not build corpus B"; return 1; }
  oa="$(inproc_run "$v" acf_main --lexicon-from "$a/lexicon.md" "$a/story.md" 2>&1)"; ra=$?
  ob="$(inproc_run "$v" acf_main --lexicon-from "$b/lexicon.md" "$b/story.md" 2>&1)"; rb=$?
  if [ "$ra" != "0" ] || [ "$rb" != "0" ]; then
    AC_IDENT_WHY="rc=$ra/$rb, expected 0/0 — the run never reached the PASS emitter"; return 1
  fi
  if ! grep -qF ': PASS (' <<<"$oa"; then
    AC_IDENT_WHY="no PASS line — this arm did not reach the emitter it claims to guard"; return 1
  fi
  if [ "$oa" = "$ob" ]; then
    AC_IDENT_WHY="two different trees holding identical bytes produced byte-identical output"
    return 1
  fi
  if ! grep -qF "$a/lexicon.md" <<<"$oa" || ! grep -qF "$a/story.md" <<<"$oa"; then
    AC_IDENT_WHY="run A names neither the lexicon it loaded nor the story file it scanned"
    return 1
  fi
  if ! grep -qF "$b/lexicon.md" <<<"$ob" || ! grep -qF "$b/story.md" <<<"$ob"; then
    AC_IDENT_WHY="run B names neither the lexicon it loaded nor the story file it scanned"
    return 1
  fi
  if grep -qF "$b" <<<"$oa"; then
    AC_IDENT_WHY="run A's output carries run B's root — the paths are not the ones it resolved"
    return 1
  fi
  return 0
}

if ac_ident_holds "$V"; then
  ok "IDENTITY: the PASS line names the lexicon it loaded and the story files it scanned, and two identical corpora in different trees are distinguishable"
else
  bad "IDENTITY: the PASS line carries no corpus identity — $AC_IDENT_WHY. A scan against another sprint's term list reports the same green tally as one against this sprint's"
fi

# --- CLAUSE (c): RUN WINDOW INSIDE THE PLANNED CLOSE ---------------------------------
# Three project roots, each a canonical sprint-status.yaml plus Check 28's spec-adoption
# declaration, driven through AI_DLC_PROJECT_ROOT. The floor is validate-spec-adoption.sh, the
# validator's SIBLING.
#   IN  -- s320, floor s300 (in force), planned_close 2026-10-28T21:00:00Z
#   AT  -- s299, floor s299 (equal is IN-FORCE: --verdict refuses only below), no planned_close
#   BLW -- s298, floor s299 (below), no planned_close
rw_world() { # <name> <sprint> <floor> [planned_close]
  local w="$WORK/rw-$1"
  mkdir -p "$w/_bmad-output/implementation-artifacts" "$w/_bmad-output/planning-artifacts" || return 1
  { printf 'sprint: %s\nname: "rw-probe"\nstatus: in_progress\n' "$2"
    [ -n "${4:-}" ] && printf 'planned_close: %s   # written at planning\n' "$4"
    printf 'stories:\n  story-%s-1:\n    status: ready-for-dev\n' "$2"
  } > "$w/_bmad-output/implementation-artifacts/sprint-status.yaml" || return 1
  printf '<!-- SPEC_ADOPTION v1 -->\nadopted_from_sprint: %s\ndeclared_at_sha: abc1234\nrationale: probe floor\n' "$3" \
    > "$w/_bmad-output/planning-artifacts/spec-adoption.md" || return 1
  printf '%s\n' "$w"
}
RW_IN="$(rw_world in 320 300 2026-10-28T21:00:00Z)"; RW_AT="$(rw_world at 299 299)"; RW_BLW="$(rw_world blw 298 299)"
[ -n "$RW_IN" ] && [ -n "$RW_AT" ] && [ -n "$RW_BLW" ] || { echo "FIXTURE BROKEN: a clause (c) world could not be built" >&2; exit 2; }
# The --stories-dir worlds are BUILT here from flat seeds, never shipped as subdirectories:
# install.sh copies a fixture with a non-recursive `cp <fixture>/*`, so a seed subdirectory
# would not reach a consumer and w6/w6n would DISARM there while passing here.
RW_WAVE="$WORK/rw-wave"; RW_NOWIN="$WORK/rw-nowin"
mkdir -p "$RW_WAVE" "$RW_NOWIN" || { echo "FIXTURE BROKEN: could not build the --stories-dir worlds" >&2; exit 2; }
for _s in a-early b-max c-deferred-later d-mid; do
  cp "$DIR/rw-wave-$_s.md" "$RW_WAVE/$_s.md" || { echo "FIXTURE BROKEN: seed rw-wave-$_s.md missing" >&2; exit 2; }
done
cp "$DIR/rw-none.md" "$RW_NOWIN/a-none.md" || { echo "FIXTURE BROKEN: seed rw-none.md missing" >&2; exit 2; }
RW_SIB="$(dirname "$V")/validate-spec-adoption.sh"
[ -f "$RW_SIB" ] || { echo "FIXTURE BROKEN: validate-spec-adoption.sh is not beside $V; clause (c) has no floor to read" >&2; exit 2; }

RW_OUT="$WORK/rw.out"; RW_ERR="$WORK/rw.err"
rw_run() { # <validator> <root> <args...> -> rc; stdout/stderr in RW_OUT/RW_ERR
  local v="$1" r="$2"; shift 2
  ( cd "$WORK" && AI_DLC_PROJECT_ROOT="$r" inproc_run "$v" acf_main --lexicon-from "$LEX" "$@" ) > "$RW_OUT" 2> "$RW_ERR"
}
# Each arm is PRESENCE-shaped: it demands a specific line, so a subject replaced by `exit 0`
# fails every one of them.
rw_w1()  { rw_run "$1" "$RW_IN" "$DIR/rw-after.md"; [ $? -eq 1 ] && grep -q "^REFUSED run-window-after-close $DIR/rw-after.md AC2 " "$RW_ERR"; }
rw_w2()  { rw_run "$1" "$RW_IN" "$DIR/rw-deferred.md"; [ $? -eq 0 ] && grep -q ': PASS (' "$RW_OUT" && ! grep -q REFUSED "$RW_ERR"; }
rw_w3()  { rw_run "$1" "$RW_IN" "$DIR/rw-before.md"; [ $? -eq 0 ] && grep -q ': PASS (' "$RW_OUT"; }
rw_w4()  { rw_run "$1" "$RW_BLW" "$DIR/rw-after.md"; [ $? -eq 0 ] && grep -q '^SKIP RUN-WINDOW (below floor) s298' "$RW_OUT" && grep -q ': PASS (' "$RW_OUT"; }
rw_w4b() { rw_run "$1" "$RW_AT" "$DIR/rw-after.md"; [ $? -eq 1 ] && grep -q "^REFUSED planned-close-missing $DIR/rw-after.md " "$RW_ERR"; }
rw_w4n() { rw_run "$1" "$RW_AT" "$DIR/rw-none.md"; [ $? -eq 0 ] && grep -q ': PASS (' "$RW_OUT" && ! grep -q 'planned-close' "$RW_ERR"; }
rw_w5()  { rw_run "$1" "$RW_IN" "$DIR/rw-malformed.md"; [ $? -eq 1 ] && grep -q "^REFUSED run-window-malformed $DIR/rw-malformed.md AC2 .*2026-10-29 09:36" "$RW_ERR"; }
rw_w5d() { rw_run "$1" "$RW_IN" "$DIR/rw-bad-defer.md"; [ $? -eq 1 ] && grep -q "^REFUSED defers-to-malformed $DIR/rw-bad-defer.md AC2 .*next sprint" "$RW_ERR"; }
# w6 reads the EARLIEST-CLOSE line and NOT the exit: that line is independent of the clause (c)
# verdict by contract, so asserting rc=0 here would tie w6 to the other arms.
rw_w6()  { rw_run "$1" "$RW_IN" --stories-dir "$RW_WAVE"; keep_pass close "$RW_OUT" "$RW_ERR" $?; [ "$(grep -c '^EARLIEST-CLOSE ' "$RW_OUT")" = 1 ] && grep -qx 'EARLIEST-CLOSE 2026-10-28T12:00:00Z' "$RW_OUT"; }
rw_w6n() { rw_run "$1" "$RW_IN" --stories-dir "$RW_NOWIN"; [ $? -eq 0 ] && grep -qx 'EARLIEST-CLOSE none' "$RW_OUT"; }
RW_ARMS="w1 w2 w3 w4 w4b w4n w5 w5d w6 w6n"
rw_label() {
  case "$1" in
    w1)  echo "(w1) s320 1.3 AC4 shape: a window after planned_close with no defers_to is REFUSED run-window-after-close" ;;
    w2)  echo "(w2) the same window with defers_to: CO-S320-... is accepted" ;;
    w3)  echo "(w3) a window before planned_close is accepted" ;;
    w4)  echo "(w4) below the floor with no planned_close prints SKIP RUN-WINDOW (below floor), exit unchanged" ;;
    w4b) echo "(w4b) at the floor, no planned_close, a window present: REFUSED planned-close-missing" ;;
    w4n) echo "(w4n) NEAR-MISS: at the floor, no planned_close, no window: accepted, nothing about planned_close" ;;
    w5)  echo "(w5) a malformed run_not_before is REFUSED, naming the text" ;;
    w5d) echo "(w5d) a defers_to that is not a CO-S<N>-<descriptor> id is REFUSED, naming the text" ;;
    w6)  echo "(w6) --stories-dir EARLIEST-CLOSE is the max non-deferred window; a later deferred one does not count" ;;
    w6n) echo "(w6n) --stories-dir with no window prints EARLIEST-CLOSE none" ;;
  esac
}

for a in $RW_ARMS; do
  if "rw_$a" "$V"; then ok "$(rw_label "$a")"
  else bad "$(rw_label "$a") — rc/out: $(head -2 "$RW_ERR" | cut -c1-160)"; fi
done
# --list-defers: the id source sprint-status.sh check-stories reads for its J1 REPORT. A story shaped
# like rw-deferred.md prints exactly `<story>\tAC2\tCO-...` and exits 0; a story with no defers_to
# prints nothing and exits 0. The two are asserted in one cell so the empty half cannot pass for a
# listing that never ran.
LD_TAB="$(printf '\t')"
ld_run() { # <story> -> LD_OUT LD_RC
  ( cd "$WORK" && AI_DLC_PROJECT_ROOT="$RW_IN" inproc_run "$V" acf_main --list-defers "$1" ) > "$WORK/ld.out" 2> "$WORK/ld.err"; LD_RC=$?
  LD_OUT="$(cat "$WORK/ld.out")"
}
ld_run "$DIR/rw-deferred.md"; ld_yes_out="$LD_OUT"; ld_yes_rc=$LD_RC
keep_pass defers "$WORK/ld.out" "$WORK/ld.err" "$LD_RC"
ld_run "$DIR/rw-none.md"; ld_no_out="$LD_OUT"; ld_no_rc=$LD_RC
if [ "$ld_yes_rc" -eq 0 ] && [ "$ld_yes_out" = "$DIR/rw-deferred.md${LD_TAB}AC2${LD_TAB}CO-S320-HODL-PRESS-LIVE-DISCHARGE" ] \
   && [ "$ld_no_rc" -eq 0 ] && [ -z "$ld_no_out" ]; then
  ok "(ld) --list-defers prints <story>/AC2/CO for a defers_to story and nothing for one without, both exit 0"
else
  bad "(ld) --list-defers rc/out wrong: yes rc=$ld_yes_rc out='$ld_yes_out'; none rc=$ld_no_rc out='$ld_no_out'"
fi
# A fence never closed hides every AC below it. --list-defers must not exit 0 on that story (its
# caller, sprint-status.sh J1, reads rc 0 with no line as "no defers_to"), and --stories-dir must
# print `EARLIEST-CLOSE unknown`, never `none`: the hidden AC3 carries a window and no defers_to.
# The closed-fence controls are (ld) and w6n above, over the same shapes with the fence closed.
RW_OPEN="$WORK/rw-open"
mkdir -p "$RW_OPEN" || { echo "FIXTURE BROKEN: could not build the open-fence world" >&2; exit 2; }
printf -- '---\nstory_id: story-320-4\n---\n## Acceptance Criteria\n\n- **AC1 (UNIVERSAL, unit).** The parser returns exactly 3 rows.\n\n```text\nexample\n\n- **AC2 (EXISTENTIAL, live_ops).** The read records each kept row id.\n  defers_to: CO-S320-OPEN-FENCE\n\n- **AC3 (EXISTENTIAL, live_ops).** The read records each kept row id.\n  run_not_before: 2026-10-20T00:00:00Z\n' \
  > "$RW_OPEN/a-open.md" || { echo "FIXTURE BROKEN: could not write the open-fence story" >&2; exit 2; }
ld_run "$RW_OPEN/a-open.md"; ran "$LD_RC" "(ldu)"
if [ "$LD_RC" -ne 0 ] && [ -z "$LD_OUT" ] && grep -qF "FAIL: $RW_OPEN/a-open.md: a fence opened at line 8 is never closed" "$WORK/ld.err"; then
  ok "(ldu) --list-defers on a story with a fence never closed exits non-zero and names the fence on stderr"
else
  bad "(ldu) --list-defers over an unclosed fence: rc=$LD_RC out='$LD_OUT' err='$(head -1 "$WORK/ld.err" | cut -c1-160)'"
fi
rw_run "$V" "$RW_IN" --stories-dir "$RW_OPEN"; rwu_rc=$?; ran "$rwu_rc" "(w6u)"
if [ "$rwu_rc" -ne 0 ] && [ "$(grep -c '^EARLIEST-CLOSE ' "$RW_OUT")" = 1 ] && grep -qx 'EARLIEST-CLOSE unknown' "$RW_OUT"; then
  ok "(w6u) --stories-dir over a story with a fence never closed prints EARLIEST-CLOSE unknown and exits non-zero"
else
  bad "(w6u) --stories-dir over an unclosed fence: rc=$rwu_rc out='$(grep '^EARLIEST-CLOSE' "$RW_OUT")'"
fi

# --- THE PROGRAM STARTS, EACH AGAINST ITS IN-PROCESS PASS ------------------------------
# twin <cell> <exit> <out|err> <text> <dir> [args...]: the subject as a program under FXCELL=cli-<cell>, run from <dir> as
# the pass kept in $WORK/t-<cell>.{out,err,rc} was. Holds when stdout, stderr and exit are each byte-identical, the exit is
# <exit>, and the program's named stream carries <text>, so two runs that both said nothing cannot agree.
twin() {
  local c="$1" want="$2" st="$3" text="$4" d="$5" p="$WORK/t-$1" k r=""; shift 5
  ( cd "$d" && FXCELL="cli-$c" bash "$V" "$@" ) > "$p.cli.out" 2> "$p.cli.err"; echo $? > "$p.cli.rc"
  for k in out err rc; do cmp -s "$p.$k" "$p.cli.$k" || r="$r $k-differs"; done
  [ "$(cat "$p.cli.rc")" = "$want" ] || r="$r exit-$(cat "$p.cli.rc")-not-$want"
  grep -qF -- "$text" "$p.cli.$st" || r="$r $st-lacks-the-text"
  if [ -z "$r" ]; then
    ok "cli-$c the subject started as a program exits $want and is byte-identical to its in-process pass on stdout, stderr and exit"
  else
    bad "cli-$c the subject started as a program and its in-process pass:$r"
    for k in out err rc; do diff "$p.$k" "$p.cli.$k" | sed 's/^/        /'; done
  fi
}
twin pass 0 out ': PASS (1 story file(s),' "$DIR" --lexicon-from "$LEX" "$SPACED"
twin fail 1 err "FAIL: $DIR/bad-unbounded.md AC" "$DIR" --lexicon-from "$LEX" "$DIR/bad-unbounded.md"
twin disarm 2 err "DISARMED — $DIR/undeclared-form.md presents" "$DIR" --lexicon-from "$LEX" "$DIR/undeclared-form.md"
AI_DLC_PROJECT_ROOT="$RW_IN" twin defers 0 out "${LD_TAB}AC2${LD_TAB}CO-S320-" "$WORK" --list-defers "$DIR/rw-deferred.md"
AI_DLC_PROJECT_ROOT="$RW_IN" twin close 0 out 'EARLIEST-CLOSE 2026-10-28T12:00:00Z' "$WORK" --lexicon-from "$LEX" --stories-dir "$RW_WAVE"

echo
report_end check-31-ac-falsifiability
