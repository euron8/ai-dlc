#!/usr/bin/env bash
# gate-resume/run.sh — prove the gate-slice / gate-checkpoint / recover-hook resume path:
# a gate interrupted by a compaction resumes the SLICED plan minus already-settled checks,
# rather than restarting gate-validation.md from its own manifest by hand.
#
# THREE SUBJECTS, ONE JOIN. `gate-slice.sh` derives the READ PLAN for a declared gate type
# from GATE_MANIFEST + `<!-- CHECK_LOADED: id -->` anchors. `gate-checkpoint.sh` is the
# per-nonce ledger of which checks already reached a verdict. `ai-dlc-recover.sh` is what
# tells a compacted lead, at the moment of recovery, that a gate ledger exists and how to
# resume it with the other two. A fixture that proved only one leg would prove nothing about
# whether a compacted lead actually resumes instead of re-running the gate from zero.
#
# SLICE and CKPT are NEW scripts and may not have arrived yet on a consumer one pull behind
# this fixture (consumer-boundary.md) — seed.sh resolves them to "" rather than dying, and
# every arm below reports SKIP (HARD FAIL only in this distribution, where they exist).
#
set -uo pipefail

for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
WORK="$(bash "$HERE/seed.sh")" || { echo "FIXTURE ERROR: seed failed" >&2; exit 2; }
trap 'rm -rf "$WORK"' EXIT
# shellcheck source=/dev/null
. "$WORK/env.sh"

# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
skip() { # skip <what> <why>
  if [ "${IS_DIST:-0}" = 1 ]; then bad "$1 -- $2 (HARD in the distribution: the subject must be present here)"
  else printf '  SKIP  %s -- %s\n' "$1" "$2"; fi
}
# shellcheck source=/dev/null
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE ERROR: lib/mutant.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/layout.sh" || { echo "FIXTURE ERROR: lib/layout.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }

# IN PROCESS (BL-878, BL-1164). gate-slice.sh and gate-checkpoint.sh are asked through gsl_f / gck_f, which hand the
# file (the subject, or a copy placed in a world) to lib/inproc.sh's inproc_run: nothing is loaded into this shell, so
# inproc_run sources the file inside its own fresh-bash subshell and calls the entry function there, logged under
# INPROC_LOADED, which names the subject for a copy's pass (story-provenance's ipc form), so a copy's pass is a pass of
# the subject it copies (the `inproc:` rows). The three hooks have the same shape: hed_f, rec_f and rgt_f. THE OPERAND IS
# A LITERAL TAIL, "${_f%/*}/gate-slice.sh": in a fixture that declares an unguarded bash subject, arm P2 of
# scripts/validate-fixture-invocations.sh rows an inproc_run whose operand no literal path resolves, and the tail keeps
# every operand here resolvable whatever inputs.decl declares (the producing line, :1013, "the operand of ... which no
# literal path, same-file assignment or caller in the population resolves", and :1026, which never pairs an
# unresolvable operand). inproc.sh's own source lines are exempt at the library (the INPX block), never the cause. The
# wrapper refuses (125) a file whose basename is not the subject's, so the tail can never substitute a sibling. The
# programs run only in the cells of cells.decl.
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. A present subject with neither the `<p>_main() {` line nor the column-0
# source guard predates the wrap, and sourcing it would run its whole body: SKIP and exit 0 (FIXTURE BROKEN in the
# distribution), never an ok. Exactly one half is a respelled subject this fixture cannot drive, which FAILS. An
# unreadable subject is FIXTURE ERROR. An ABSENT subject keeps this fixture's own absent path (seed.sh resolves it
# to "", and every arm naming it reports SKIP).
gr_halves() { # gr_halves <file> <entry> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_gr_pre=""
gr_check() { # gr_check <file> <entry>
  [ -n "$1" ] || return 0
  _gh="$(gr_halves "$1" "$2")" || exit 2
  case "$_gh" in
    11) : ;;
    00) _gr_pre="$_gr_pre $1" ;;
    *) bad "$1 carries one half of the in-process wrap ($2 line, column-0 source guard: $_gh) -- a respelled subject this fixture cannot drive"
       report_end gate-resume ;;
  esac
}
gr_check "$SLICE" gsl_main
gr_check "$CKPT" gck_main
gr_check "$HED" hed_main
gr_check "$HOOK" hrec_main
gr_check "$RGATE" hrcg_main
if [ -n "$_gr_pre" ]; then echo "SKIP: gate-resume:$_gr_pre predate(s) the in-process wrap"; fx_skip_exit "$HERE"; fi
# gr_mark <subject path>: in the pass's own subshell, the #inproc parent marker (scripts/validate-fixture-invocations.sh, "AN IN-PROCESS
# PARENT"): a child the subject starts as a program (--self-probe) is logged under it, and cells.decl's nested rows cover it. EVERY
# pass of a subject carries one (the judge's marker-row equality). The id comes from a counter FILE, since a pass may run in a $( ).
GRDPF="$WORK/dpn"; : > "$GRDPF"
gr_mark() {
  local _n
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  _n="$(wc -l < "$GRDPF" | tr -d ' ')"; echo x >> "$GRDPF"
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$_n" "${FXCOUNT_PARENT:-}" "$1" 2> /dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.$_n"
}
gsl_f() { # gsl_f <file> [args...] -> gsl_main's stdout, stderr and exit, logged as a pass of $SLICE
  local _f="$1"; shift
  case "$_f" in */gate-slice.sh) ;; *) echo "FIXTURE BROKEN: gsl_f was handed $_f, not a gate-slice.sh" >&2; return 125 ;; esac
  ( [ "$_f" = "$SLICE" ] || INPROC_LOADED="$SLICE"; gr_mark "$SLICE"; inproc_run "${_f%/*}/gate-slice.sh" gsl_main "$@" )
}
gck_f() { # gck_f <file> [args...] -> gck_main's stdout, stderr and exit, logged as a pass of $CKPT
  local _f="$1"; shift
  case "$_f" in */gate-checkpoint.sh) ;; *) echo "FIXTURE BROKEN: gck_f was handed $_f, not a gate-checkpoint.sh" >&2; return 125 ;; esac
  ( [ "$_f" = "$CKPT" ] || INPROC_LOADED="$CKPT"; gr_mark "$CKPT"; inproc_run "${_f%/*}/gate-checkpoint.sh" gck_main "$@" )
}
hed_f() { # hed_f <file> -> hed_main's stdout, stderr and exit (stdin is the payload), logged as a pass of $HED
  local _f="$1"; shift
  case "$_f" in */ai-dlc-handoff-entry.sh) ;; *) echo "FIXTURE BROKEN: hed_f was handed $_f, not an ai-dlc-handoff-entry.sh" >&2; return 125 ;; esac
  ( [ "$_f" = "$HED" ] || INPROC_LOADED="$HED"; gr_mark "$HED"; inproc_run "${_f%/*}/ai-dlc-handoff-entry.sh" hed_main "$@" )
}
rec_f() { # rec_f <file> -> hrec_main's stdout, stderr and exit (stdin is the payload), logged as a pass of $HOOK
  local _f="$1"; shift
  case "$_f" in */ai-dlc-recover.sh) ;; *) echo "FIXTURE BROKEN: rec_f was handed $_f, not an ai-dlc-recover.sh" >&2; return 125 ;; esac
  ( [ "$_f" = "$HOOK" ] || INPROC_LOADED="$HOOK"; gr_mark "$HOOK"; inproc_run "${_f%/*}/ai-dlc-recover.sh" hrec_main "$@" )
}
# rgt_f: CALL IT AS A PIPELINE ELEMENT (`printf ... | rgt_f <file> > out`) or as `( rgt_f <file> ) > out`. The hook prints
# its whole-Read rewrite from an EXIT trap, and bash 3.2 runs that trap after undoing a redirect written on the call: inside a
# `$( )`, a call that is neither shape sends the rewrite to the `$( )` and leaves the redirect's file empty.
rgt_f() { # rgt_f <file> -> hrcg_main's stdout, stderr and exit (stdin is the payload), logged as a pass of $RGATE
  local _f="$1"; shift
  case "$_f" in */ai-dlc-recover-gate.sh) ;; *) echo "FIXTURE BROKEN: rgt_f was handed $_f, not an ai-dlc-recover-gate.sh" >&2; return 125 ;; esac
  ( [ "$_f" = "$RGATE" ] || INPROC_LOADED="$RGATE"; gr_mark "$RGATE"; inproc_run "${_f%/*}/ai-dlc-recover-gate.sh" hrcg_main "$@" )
}
gsl() { gsl_f "$SLICE" "$@"; }
gck() { gck_f "$CKPT" "$@"; }

echo "gate-resume:"

# ============================================================================
# 0. CWD INVARIANCE. CLAUDE.md: a fixture that is green only from the repo root may be
# asserting nothing (core/fixtures/check-3b-locked-anchor/run.sh:105). HERE and WORK are
# resolved from $0 and mktemp, never from $PWD; prove a real subject call agrees driven
# from two different working directories before trusting anything else below.
# ============================================================================
if [ -n "$SLICE" ]; then
  echo "HERMETIC-CONSUMED core/scripts/gate-slice.sh"
  _cwd_a="$(cd "$ROOT" && gsl --type planning --file "$GATEFILE" --format plan 2>/dev/null)"
  _cwd_b="$(cd "$HERE" && gsl --type planning --file "$GATEFILE" --format plan 2>/dev/null)"
  if [ -n "$_cwd_a" ] && [ "$_cwd_a" = "$_cwd_b" ]; then
    ok "gate-slice.sh's plan is byte-identical driven from the repo root and from this fixture's own directory"
  else
    bad "gate-slice.sh's plan differs (or is empty) between cwd=repo-root and cwd=fixture-dir -- this fixture would assert nothing from one of them"
  fi
else
  skip "cwd invariance" "gate-slice.sh is not present in this tree"
fi

# ============================================================================
# A. SELF-PROBES, and the control that a real call still refuses on real bad input.
# ============================================================================
# Both self-probes run IN PROCESS (gsl and gck): each starts its own subject as a program on its probe seed, and the nested
# rows of cells.decl cover those child starts through the #inproc parent marker gr_mark logs for every pass.
if [ -n "$SLICE" ]; then
  if gsl --self-probe >/dev/null 2>&1; then
    ok "gate-slice.sh --self-probe exits 0 (its own two-direction probe passed)"
  else
    bad "gate-slice.sh --self-probe FAILED -- every derived-plan assertion below is unproven"
  fi
  _empty="$WORK/empty-gate.md"; : > "$_empty"
  gsl --type planning --file "$_empty" >/dev/null 2>&1; _rc=$?
  if [ "$_rc" -eq 2 ]; then
    ok "control: gate-slice.sh --type planning --file <empty> exits 2 -- the self-probe's PASS above is not \"the tool exits 0 no matter what\" (the probe builds its own seed)"
  else
    bad "control: gate-slice.sh --type planning --file <empty> exited ${_rc}, expected 2"
  fi
else
  skip "gate-slice.sh self-probe" "gate-slice.sh is not present in this tree"
fi

if [ -n "$CKPT" ]; then
  echo "HERMETIC-CONSUMED core/scripts/gate-checkpoint.sh"
  if gck --self-probe >/dev/null 2>&1; then
    ok "gate-checkpoint.sh --self-probe exits 0 (its own thirteen-direction probe passed)"
  else
    bad "gate-checkpoint.sh --self-probe FAILED -- every checkpoint assertion below is unproven"
  fi
else
  skip "gate-checkpoint.sh self-probe" "gate-checkpoint.sh is not present in this tree"
fi

# ============================================================================
# B. THE REQUIRED SET, PARSED INDEPENDENTLY. Not a second implementation of gate-slice.sh's
# own regex — a fresh awk-shaped table split, compared against the tool's own JSON.
# ============================================================================
cat > "$WORK/derive.py" <<'PY'
import re, sys, json

def manifest_table(src):
    a = src.find("GATE_MANIFEST v1")
    b = src.find("GATE_MANIFEST_END")
    block = src[a:b] if (a >= 0 and b > a) else ""
    table = {}
    for line in block.splitlines():
        line = line.strip()
        if not line.startswith("|"):
            continue
        cells = [c.strip() for c in line.strip("|").split("|")]
        if len(cells) < 2:
            continue
        gt = cells[0]
        if gt == "Gate type" or (gt and set(gt) <= {"-"}):
            continue
        ids = [c.strip() for c in cells[1].split(",") if c.strip()]
        table[gt] = ids
    return table

def required_set(table, gtype):
    universal = table.get("universal", [])
    row = table.get(gtype, [])
    out = []
    for x in universal + row:
        if x not in out:
            out.append(x)
    return out

def spans_of(lines):
    ANCHOR = re.compile(r"^<!-- CHECK_LOADED: (\S+) -->[ \t]*$")
    HEADING = re.compile(r"^#{1,6}[ \t]+")
    anchored = [(i, m.group(1)) for i, l in enumerate(lines) if (m := ANCHOR.match(l))]
    spans = {}
    for k, (idx, cid) in enumerate(anchored):
        start = idx
        for j in range(idx, -1, -1):
            if HEADING.match(lines[j]):
                start = j; break
        if k + 1 < len(anchored):
            nxt = anchored[k + 1][0]
            end = nxt
            for j in range(nxt, -1, -1):
                if HEADING.match(lines[j]):
                    end = j; break
        else:
            end = len(lines)
        spans[cid] = (start + 1, end)
    preamble_end = anchored[0][0] if anchored else 0
    for j in range((anchored[0][0] if anchored else 0), -1, -1):
        if HEADING.match(lines[j]):
            preamble_end = j
            break
    return spans, preamble_end

cmd, path = sys.argv[1], sys.argv[2]
src = open(path, encoding="utf-8", errors="replace").read()
lines = src.split("\n")

if cmd == "required":
    gtype = sys.argv[3]
    table = manifest_table(src)
    print(",".join(sorted(required_set(table, gtype))))
elif cmd == "coverage":
    gtype, reads_json = sys.argv[3], sys.argv[4]
    table = manifest_table(src)
    required = required_set(table, gtype)
    spans, preamble_end = spans_of(lines)
    missing = [c for c in required if c not in spans]
    if missing:
        print("MISSING-ANCHOR:" + ",".join(missing)); sys.exit(0)
    need = set()
    for c in required:
        s, e = spans[c]
        need.update(range(s, e))
    need.update(range(1, preamble_end + 1))
    real = json.load(open(reads_json))
    have = set()
    for r in real["reads"]:
        have.update(range(r["offset"], r["offset"] + r["limit"]))
    uncovered = sorted(need - have)
    print("UNCOVERED:" + ",".join(str(x) for x in uncovered[:20]) if uncovered else "OK")
PY

if [ -n "$SLICE" ]; then
  for t in planning story implementation sprint-review retro; do
    _derived="$(python3 "$WORK/derive.py" required "$GATEFILE" "$t")"
    _real_json="$(gsl --type "$t" --format json 2>/dev/null)"
    _real="$(printf '%s' "$_real_json" | python3 -c 'import json,sys;print(",".join(sorted(json.load(sys.stdin)["required"])))' 2>/dev/null)"
    if [ -n "$_real" ] && [ "$_derived" = "$_real" ]; then
      ok "gate-slice.sh's required set for '${t}' equals universal ∪ ${t} parsed independently ($(printf '%s' "$_real" | tr ',' ' '))"
    else
      bad "gate-slice.sh's required set for '${t}' (${_real}) disagrees with the manifest parsed independently (${_derived})"
    fi

    # C. Span coverage: the union of this type's planned reads covers every line of every
    # required check's body, and the preamble.
    printf '%s' "$_real_json" > "$WORK/reads-${t}.json"
    _cov="$(python3 "$WORK/derive.py" coverage "$GATEFILE" "$t" "$WORK/reads-${t}.json")"
    case "$_cov" in
      OK) ok "gate-slice.sh's planned reads for '${t}' cover every line of every required check's body, and the preamble" ;;
      MISSING-ANCHOR:*) bad "FIXTURE STALE: the shipped gate file is missing an anchor gate-slice.sh itself refuses on, for '${t}': ${_cov#MISSING-ANCHOR:}" ;;
      UNCOVERED:*) bad "gate-slice.sh's plan for '${t}' does not cover line(s) ${_cov#UNCOVERED:} of a required check's body or the preamble" ;;
      *) bad "FIXTURE STALE: the coverage check for '${t}' produced no verdict" ;;
    esac
  done
else
  skip "required-set derivation (all 5 types)" "gate-slice.sh is not present in this tree"
  skip "span coverage (all 5 types)" "gate-slice.sh is not present in this tree"
fi

# ============================================================================
# D. --done removes exactly the named ids and nothing else; an unrequired id WARNS and is
# ignored, exit 0.
# ============================================================================
if [ -n "$SLICE" ]; then
  _req="$(gsl --type planning --format json 2>/dev/null | python3 -c 'import json,sys;print("\n".join(json.load(sys.stdin)["required"]))')"
  _id1="$(printf '%s\n' "$_req" | sed -n 1p)"
  _id2="$(printf '%s\n' "$_req" | sed -n 2p)"
  if [ -z "$_id1" ] || [ -z "$_id2" ]; then
    bad "FIXTURE STALE: the planning row has fewer than 2 required ids; the --done arm needs two"
  else
    _dout="$(gsl --type planning --done "${_id1},${_id2},zzz-bogus-id" --format json 2>"$WORK/done.stderr")"; _drc=$?
    _planned="$(printf '%s' "$_dout" | python3 -c 'import json,sys;print(",".join(sorted(json.load(sys.stdin)["planned"])))' 2>/dev/null)"
    # LC_ALL=C: Python's sorted() (used on $_planned above) orders by byte value, where
    # uppercase 'H' (0x48) sorts before lowercase 'f' (0x66). The locale-aware `sort`
    # this repo's interactive shell defaults to orders alphabetically case-insensitive,
    # putting "failure" before "H1"/"H2" -- a false mismatch with no defect behind it.
    _expected="$(printf '%s\n' "$_req" | grep -vx -e "$_id1" -e "$_id2" | LC_ALL=C sort | paste -sd, -)"
    if [ "$_drc" -eq 0 ] && [ "$_planned" = "$_expected" ]; then
      ok "--done removes exactly ${_id1} and ${_id2} from the plan and nothing else, exit 0"
    else
      bad "--done removed the wrong set: got [${_planned}] expected [${_expected}] (rc=${_drc})"
    fi
    if grep -q 'WARNING' "$WORK/done.stderr" 2>/dev/null && grep -q 'zzz-bogus-id' "$WORK/done.stderr" 2>/dev/null; then
      ok "an unrequired --done id (zzz-bogus-id) is WARNED on stderr and ignored, not fatal"
    else
      bad "an unrequired --done id was not warned about on stderr"
    fi
  fi
else
  skip "--done semantics" "gate-slice.sh is not present in this tree"
fi

# ============================================================================
# E. gate-checkpoint.sh: PASS/SKIP settle a resume, FAIL/PENDING do not; a fresh nonce
# reads empty; `current` answers from the explicit OPEN marker (open/close), never from
# a directory mtime scan -- the script's own header names the two-way regression that
# fixed: a settled-but-unopened ledger from a previous sprint, or a concurrent session's
# newer ledger of another gate type, must NOT become "current" by virtue of being newest.
# ============================================================================
if [ -n "$CKPT" ]; then
  _eroot="$WORK/ckpt-e"; mkdir -p "$_eroot/_bmad-output"
  _n1="planning-20260101T000000Z"

  # current with NOTHING opened yet is empty, exit 0 -- even though this nonce's ledger
  # does not exist yet either, this is the state before 'open' is ever called.
  _ecur0="$(gck --root "$_eroot" current 2>/dev/null)"; _ercc0=$?
  if [ -z "$_ecur0" ] && [ "$_ercc0" -eq 0 ]; then
    ok "'current' before any 'open' call is empty, exit 0"
  else
    bad "'current' before any open returned '${_ecur0}' rc=${_ercc0}, expected empty/0"
  fi

  gck --root "$_eroot" --nonce "$_n1" open >/dev/null 2>&1
  _ecur="$(gck --root "$_eroot" current 2>/dev/null)"
  if [ "$_ecur" = "$_n1" ]; then
    ok "'current' names the OPENED nonce (${_n1})"
  else
    bad "'current' returned '${_ecur}', expected '${_n1}' after 'open ${_n1}'"
  fi

  gck --root "$_eroot" --nonce "$_n1" record 1 PASS    >/dev/null 2>&1
  gck --root "$_eroot" --nonce "$_n1" record 2 SKIP "ui n/a" >/dev/null 2>&1
  gck --root "$_eroot" --nonce "$_n1" record 3 FAIL "bad"    >/dev/null 2>&1
  gck --root "$_eroot" --nonce "$_n1" record 4 PENDING >/dev/null 2>&1
  _edone="$(gck --root "$_eroot" --nonce "$_n1" done 2>/dev/null)"
  if [ "$_edone" = "1,2" ]; then
    ok "recording PASS,SKIP,FAIL,PENDING at one nonce: 'done' returns exactly the PASS and SKIP ids (1,2)"
  else
    bad "'done' returned '${_edone}', expected exactly '1,2' (PASS+SKIP only)"
  fi

  _n2="planning-20260101T000001Z"
  _edone2="$(gck --root "$_eroot" --nonce "$_n2" done 2>/dev/null)"
  if [ -z "$_edone2" ]; then
    ok "a fresh nonce's 'done' is empty"
  else
    bad "a fresh nonce's 'done' returned '${_edone2}', expected empty"
  fi

  # A NEWER LEDGER THAT WAS NEVER OPENED must not become current -- this is the exact
  # regression the script's header documents as fixed (a concurrent session's ledger of
  # another gate type, newer by mtime, must not narrow this gate).
  # The ORDER is stamped, never slept to (BL-868): `touch -c -t` gives the opened ledger an older
  # mtime and the unopened one a newer one, and the order is asserted before the arm reads it, so
  # the arm discriminates against an mtime scan however long each record took. `-c` never creates
  # a file, so a wrong ledger path is caught by the order check rather than stamped into being.
  gck --root "$_eroot" --nonce "$_n2" record 9 PASS >/dev/null 2>&1
  _eld="$_eroot/_bmad-output/.gate-checkpoint"
  touch -c -t 202601010000.00 "$_eld/${_n1}.tsv"; touch -c -t 202601010001.00 "$_eld/${_n2}.tsv"
  if ! [ "$_eld/${_n2}.tsv" -nt "$_eld/${_n1}.tsv" ]; then
    echo "FIXTURE BROKEN: the stamped ledgers ${_n1}.tsv/${_n2}.tsv under $_eld are not in mtime order, so the arm below cannot tell the OPEN marker from an mtime scan" >&2; exit 2
  fi
  _ecur_after="$(gck --root "$_eroot" current 2>/dev/null)"
  if [ "$_ecur_after" = "$_n1" ]; then
    ok "'current' still names ${_n1} after an unopened newer ledger (${_n2}) is written"
  else
    bad "'current' returned '${_ecur_after}' after an unopened newer ledger was written, expected '${_n1}' to still hold"
  fi

  # close: only the nonce that is open may close it.
  gck --root "$_eroot" --nonce "$_n2" close >/dev/null 2>&1; _wrongclose_rc=$?
  if [ "$_wrongclose_rc" -eq 2 ]; then
    ok "closing a nonce that is not the open one refuses, exit 2"
  else
    bad "closing the wrong nonce exited ${_wrongclose_rc}, expected 2"
  fi

  gck --root "$_eroot" --nonce "$_n1" close >/dev/null 2>&1
  _ecur_closed="$(gck --root "$_eroot" current 2>/dev/null)"
  if [ -z "$_ecur_closed" ]; then
    ok "'current' is empty after 'close ${_n1}'"
  else
    bad "'current' returned '${_ecur_closed}' after close, expected empty"
  fi
  if [ -f "$_eroot/_bmad-output/.gate-checkpoint/${_n1}.tsv" ]; then
    ok "'close' drops the OPEN marker but the settled ledger survives on disk (history, never deleted)"
  else
    bad "'close' deleted the ledger; it must only drop the OPEN marker"
  fi

  _eroot2="$WORK/ckpt-e-empty"; mkdir -p "$_eroot2/_bmad-output"
  _ecur2="$(gck --root "$_eroot2" current 2>/dev/null)"; _ercc2=$?
  if [ -z "$_ecur2" ] && [ "$_ercc2" -eq 0 ]; then
    ok "'current' against a directory with no ledger prints nothing and exits 0"
  else
    bad "'current' against an empty dir returned '${_ecur2}' rc=${_ercc2}, expected empty/0"
  fi
else
  skip "checkpoint PASS/SKIP/FAIL/PENDING + open/close/current semantics" "gate-checkpoint.sh is not present in this tree"
fi

# ============================================================================
# F. REFUSALS, each rc=2.
# ============================================================================
if [ -n "$SLICE" ]; then
  gsl --type qqq-unknown --file "$GATEFILE" >/dev/null 2>&1; _rc=$?
  [ "$_rc" -eq 2 ] && ok "an unknown gate type exits 2" || bad "unknown gate type exited ${_rc}, expected 2"

  gsl --type universal --file "$GATEFILE" >/dev/null 2>&1; _rc=$?
  [ "$_rc" -eq 2 ] && ok "'universal' as a declared --type exits 2 (it is the always-loaded row, never a declarable type)" \
    || bad "--type universal exited ${_rc}, expected 2"

  gsl --file "$GATEFILE" >/dev/null 2>&1; _rc=$?
  [ "$_rc" -eq 2 ] && ok "an omitted --type exits 2" || bad "omitted --type exited ${_rc}, expected 2"
else
  skip "gate-slice.sh refusals (unknown type / universal / empty type)" "gate-slice.sh is not present in this tree"
fi

if [ -n "$CKPT" ]; then
  _froot="$WORK/ckpt-f"; mkdir -p "$_froot/_bmad-output"
  gck --root "$_froot" --nonce f1 record 1 PROBABLY >/dev/null 2>&1; _rc=$?
  [ "$_rc" -eq 2 ] && ok "an unknown verdict token exits 2" || bad "unknown verdict token exited ${_rc}, expected 2"

  gck --root "$_froot" --nonce f1 record 1 >/dev/null 2>&1; _rc=$?
  [ "$_rc" -eq 2 ] && ok "a verdictless record exits 2" || bad "verdictless record exited ${_rc}, expected 2"

  gck --root "$_froot" --nonce "a/b" record 1 PASS >/dev/null 2>&1; _rc=$?
  [ "$_rc" -eq 2 ] && ok "a nonce carrying a slash exits 2" || bad "slash-nonce exited ${_rc}, expected 2"
else
  skip "gate-checkpoint.sh refusals (unknown verdict / verdictless / slash-nonce)" "gate-checkpoint.sh is not present in this tree"
fi

# ============================================================================
# F2. `open` ADMITS ONLY THE CANONICAL NONCE (BL-518). A local lead minted
# `implementation-2026-10-11T083048Z` from `date -u +%Y-%m-%dT…` and `open` took it with
# exit 0. Now `open` refuses before any write, `current` keeps naming the gate that was
# open, and every other action is unchanged -- `record` at a free-form nonce must still
# land, because a ledger keyed before this change must stay readable. The regex text in
# the script must equal the schema's `patterns.gate_nonce` (with `\d` spelled `[0-9]`).
# FP set: 94/94 real reference-consumer opens and 87/87 of its checkpoint ledgers carry
# the strict form; the 2 non-canonical opens are true positives.
# ============================================================================
f2_canon_open() { # f2_canon_open <ckpt> <root> -> rc of a canonical sprint-review open
  gck_f "$1" --root "$2" --nonce "sprint-review-20261011T083048Z" open >/dev/null 2>&1
}
if [ -n "$CKPT" ]; then
  _f2root="$WORK/ckpt-f2"; mkdir -p "$_f2root/_bmad-output"
  _f2ctl="implementation-20261011T083048Z"
  gck --root "$_f2root" --nonce "$_f2ctl" open >/dev/null 2>&1
  _f2err="$(gck --root "$_f2root" --nonce "implementation-2026-10-11T083048Z" open 2>&1 >/dev/null)"; _f2rc=$?
  _f2cur="$(gck --root "$_f2root" current 2>/dev/null)"
  case "$_f2err" in
    *'<gate_type>-YYYYMMDDTHHMMSSZ'*'date -u +%Y%m%dT%H%M%SZ'*) _f2named=1 ;;
    *) _f2named=0 ;;
  esac
  if [ "$_f2rc" -eq 2 ] && [ "$_f2named" = 1 ] && [ "$_f2cur" = "$_f2ctl" ]; then
    ok "BL-518 (a): 'open' refuses the hyphenated-date nonce, exit 2, names the canonical form and the mint rule, and 'current' still names ${_f2ctl}"
  else
    bad "BL-518 (a): hyphenated-date open rc=${_f2rc} (want 2), names-canonical=${_f2named} (want 1), current='${_f2cur}' (want ${_f2ctl})"
  fi

  gck --root "$_f2root" --nonce "deploy-validate-s304-20260822T005500Z" open >/dev/null 2>&1; _rc=$?
  [ "$_rc" -eq 2 ] && ok "BL-518 (b): 'open' refuses a nonce whose gate type is outside the schema's closed list (deploy-validate-s304-...), exit 2" \
    || bad "BL-518 (b): deploy-validate-s304-20260822T005500Z open exited ${_rc}, expected 2"

  f2_canon_open "$CKPT" "$_f2root"; _rc=$?
  _f2cur="$(gck --root "$_f2root" current 2>/dev/null)"
  if [ "$_rc" -eq 0 ] && [ "$_f2cur" = "sprint-review-20261011T083048Z" ]; then
    ok "BL-518 (c): a canonical nonce with a hyphenated gate type (sprint-review-...) opens, exit 0, and becomes current"
  else
    bad "BL-518 (c): canonical sprint-review open rc=${_rc} current='${_f2cur}', expected 0 and that nonce"
  fi

  gck --root "$_f2root" --nonce f1 record 1 PASS >/dev/null 2>&1; _rc=$?
  [ "$_rc" -eq 0 ] && ok "BL-518 (d): 'record' at a non-canonical nonce (f1) still exits 0 -- only 'open' is gated" \
    || bad "BL-518 (d): non-canonical record exited ${_rc}, expected 0 (the refusal must not reach record)"

  # (e) the script's regex text equals the schema's pattern. The schema lands at
  # core/schemas/ here and .claude/schemas/ on a consumer; resolve both.
  f2_regex_of() { sed -n "s/^NONCE_RE='\\(.*\\)'\$/\\1/p" "$1"; }
  _f2schema=""
  for _c in "$ROOT/core/schemas/gate-adjudication-verdict.json" "$ROOT/.claude/schemas/gate-adjudication-verdict.json"; do
    [ -f "$_c" ] && { _f2schema="$_c"; break; }
  done
  if [ -n "$_f2schema" ]; then
    echo "HERMETIC-CONSUMED core/schemas/gate-adjudication-verdict.json"
    _f2want="$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["patterns"]["gate_nonce"].replace("\\d","[0-9]"))' "$_f2schema" 2>/dev/null)"
    _f2have="$(f2_regex_of "$CKPT")"
    if [ -n "$_f2want" ] && [ -n "$_f2have" ] && [ "$_f2want" = "$_f2have" ]; then
      ok "BL-518 (e): gate-checkpoint.sh's NONCE_RE equals the schema's patterns.gate_nonce (\\d as [0-9])"
    else
      bad "BL-518 (e): NONCE_RE='${_f2have}' differs from (or either is empty) the schema's '${_f2want}'"
    fi
  else
    skip "BL-518 (e) regex/schema equality" "gate-adjudication-verdict.json is not present in this tree"
  fi
else
  skip "BL-518 canonical-nonce open refusal (a)-(e)" "gate-checkpoint.sh is not present in this tree"
fi

# ============================================================================
# G. END TO END: seed a scratch consumer tree, record 3 PASS at nonce N, drive
# ai-dlc-recover.sh with source=compact, and assert the resume text names the nonce and
# gate-slice.sh, under the 10000-char cliff. Control: no ledger dir -> "no gate in flight".
# ============================================================================
# THE THREE HOOKS RUN IN PROCESS (hed_f, rec_f, rgt_f; arms G, G2, G3 and BL-457), each call on the world's own copy under
# .claude/hooks/ with its payload on stdin. The world copy is the file sourced, so the hook finds its siblings, and the
# world's own scripts/ai-dlc/gate-checkpoint.sh, where an installed hook finds them; the pass is logged under the
# core/hooks/ path. The only program starts are the cli cells at the end, one per distinct outcome of each hook. The
# checkpoint starts a hook makes are covered by the nested rows, through the pass's #inproc marker or the program's own
# start. Every checkpoint call this fixture makes itself is in process.
# The recover hook sources its two libraries from ITS OWN directory, so they are copied from
# beside $HOOK, which seed.sh resolved in both layouts. A `${ROOT}/core/hooks/` source exists
# only in the distribution: on a consumer the copy failed silently, the hook fell back to its
# no-op provenance wrap, and arm G and the BL-457 arms measured an unwrapped hook. A missing
# library is therefore FIXTURE BROKEN with the path named, never a quiet skip.
_HOOKDIR="$(dirname "$HOOK")"
echo "HERMETIC-CONSUMED core/hooks/ai-dlc-recover.sh"
echo "HERMETIC-CONSUMED core/skills/ai-dlc/steps/gate-validation.md"
_cp_hook_libs() { # _cp_hook_libs <consumer-dir>
  for _lib in ai-dlc-handoff-pending.sh ai-dlc-context-provenance.sh; do
    if [ ! -f "$_HOOKDIR/$_lib" ] || ! cp "$_HOOKDIR/$_lib" "$1/.claude/hooks/"; then
      echo "FIXTURE BROKEN: cannot copy the recover hook's library $_HOOKDIR/$_lib into $1/.claude/hooks/" >&2
      exit 2
    fi
  done
}
if [ -n "$CKPT" ]; then
  _mkconsumer() { # _mkconsumer <dir>
    mkdir -p "$1/_bmad-output" "$1/.claude/skills/ai-dlc/steps" "$1/.claude/hooks" "$1/scripts/ai-dlc"
    cp "$HOOK" "$1/.claude/hooks/ai-dlc-recover.sh"; chmod +x "$1/.claude/hooks/ai-dlc-recover.sh"
    _cp_hook_libs "$1"
    cp "$CKPT" "$1/scripts/ai-dlc/gate-checkpoint.sh"; chmod +x "$1/scripts/ai-dlc/gate-checkpoint.sh"
    cat > "$1/_bmad-output/pipeline-snapshot.md" <<'MD'
# Pipeline Snapshot

## Pipeline Position
current_step_file: `architecture.md`
last_gate_passed: planning-gate-2 @ 2026-08-04T10:00:00Z
current_branch: main

## Sprint Context
sprint_id: 300
MD
    printf '# Architecture\n\nstep body\n' > "$1/.claude/skills/ai-dlc/steps/architecture.md"
  }
  fire_recover() { # fire_recover <dir> -> additionalContext
    printf '{"source":"compact","session_id":"fixture"}' \
      | CLAUDE_PROJECT_DIR="$1" rec_f "$1/.claude/hooks/ai-dlc-recover.sh" 2>/dev/null \
      | python3 -c 'import sys,json
try: print(json.load(sys.stdin)["hookSpecificOutput"]["additionalContext"])
except Exception: pass'
  }

  _groot="$WORK/e2e"; _mkconsumer "$_groot"
  _gnonce="planning-20260921T120000Z"
  gck --root "$_groot" --nonce "$_gnonce" open >/dev/null 2>&1
  gck --root "$_groot" --nonce "$_gnonce" record 1 PASS >/dev/null 2>&1
  gck --root "$_groot" --nonce "$_gnonce" record 2 PASS >/dev/null 2>&1
  gck --root "$_groot" --nonce "$_gnonce" record 3 PASS >/dev/null 2>&1
  _ctx="$(fire_recover "$_groot")"

  if grep -qF "$_gnonce" <<<"$_ctx" && grep -q 'gate-slice\.sh' <<<"$_ctx"; then
    ok "post-compact recovery names the in-flight gate's nonce (${_gnonce}) and gate-slice.sh"
  else
    bad "post-compact recovery does not name the in-flight gate's nonce and gate-slice.sh in its resume text"
  fi
  _glen="$(printf '%s' "$_ctx" | wc -c | tr -d ' ')"
  if [ -n "$_ctx" ] && [ "$_glen" -lt 10000 ]; then
    ok "the emitted additionalContext is ${_glen} chars, under the 10000-char cliff"
  else
    bad "the emitted additionalContext is ${_glen} chars, at/over the 10000-char cliff (or empty)"
  fi

  # CONTROL: no ledger directory at all. The shipped hook OMITS the gate-resume section
  # entirely in this case (GATE_RESUME="") rather than emitting a "no gate in flight"
  # sentence -- Rule 21 already carries the slicing instruction for the next gate the
  # lead reaches, per the hook's own comment. So the control is that the section heading
  # and the nonce-carrying instructions are ABSENT, not that some other sentence is present.
  _groot2="$WORK/e2e-noledger"; _mkconsumer "$_groot2"
  _ctx2="$(fire_recover "$_groot2")"
  if ! grep -q 'RESUME it, do not restart it' <<<"$_ctx2" && ! grep -q 'gate-checkpoint.sh --nonce' <<<"$_ctx2"; then
    ok "control: with no ledger directory at all, the gate-resume section is omitted (no nonce, no resume instructions) rather than fabricating one"
  else
    bad "control: with no ledger directory, the recovery block still emits gate-resume instructions with no real nonce"
  fi
else
  skip "end-to-end gate resume through ai-dlc-recover.sh" "gate-checkpoint.sh is not present in this tree"
fi

# ============================================================================
# G2. A GATE THE LEAD LEFT WITHOUT `close` (BL-1009). The marker names planning-20260921T130000Z in
# every world and the hook is handed a transcript. Each world enters architecture.md, opens the gate
# at 13:00:01Z, reads a gate-validation slice and runs a resume `done`, then:
#   left     reads stories-test-strategy.md whole -> no RESUME block, the closed note, no marker
#   live     nothing more (a `done` inside a live gate)  -> RESUME block, marker kept
#   return   leaves, then reads a gate-validation slice   -> RESUME block, marker kept
#   wholeM   reads architecture.md (the step at the open) whole again -> RESUME block, marker kept
#   record   leaves, then runs `gate-checkpoint.sh … record` -> RESUME block, marker kept (a lead on
#            the reference consumer recorded checks after reading the next step whole)
#   other    as left, but its open was at 11:00:00Z with an 11:00 nonce: the marker was minted by
#            another session after this transcript's open -> RESUME block, marker kept
#   nolines  a transcript with no gate or step line -> RESUME block, marker kept
#   handoff  as left, but the whole Read after the `done` is handoff.md -> RESUME block, marker kept
#   route    as left, but the whole Read after the `done` is route.md   -> RESUME block, marker kept
#   older    as left, but its open (a gate-transition.sh … 3) was at 14:00:01Z, an hour after the
#            marker was minted: a refused transition left another session's marker -> RESUME, kept
#   arms     as left, but opened by `gate-run.sh arms` and no `done` -> closed (the gate-run.sh path)
#   armsneg  as arms, plus `gate-run.sh close` before the leave (a refused close) -> RESUME, kept
#   armsnear as arms, but `gate-run.sh --help arms` (first argument is not a verb) -> RESUME, kept
# TOKEN per world: <resume y|n><note y|n><marker y|n>. The subject is the hook's GATE_LEFT rule: a hook
# without it is SKIP (HARD in the distribution).
# ============================================================================
if [ -n "$CKPT" ] && grep -q 'GATE_LEFT' "$HOOK"; then
  _GL_N=1
  _gl_rd() { printf '{"type":"assistant","timestamp":"2026-09-21T13:05:00.000Z","message":{"content":[{"type":"tool_use","id":"x","name":"Read","input":{"file_path":"/p/.claude/skills/ai-dlc/steps/%s.md"%s}}]}}\n' "$1" "${2:-}"; }
  _gl_bs() { printf '{"type":"assistant","timestamp":"%s","message":{"content":[{"type":"tool_use","id":"x","name":"Bash","input":{"command":"%s"}}]}}\n' "${2:-2026-09-21T13:05:00.000Z}" "$1"; }
  _gl_nonce="planning-20260921T130000Z"
  gl_battery() { # gl_battery <hook> <tag> [worlds] -> "<world>:<tok> ..." (default: all seven)
    local hook="$1" tag="$2" w d c r k m out=""
    for w in ${3:-left live return wholeM record other nolines older handoff route arms armsneg armsnear}; do
      d="$WORK/g2-$tag-$w"; _mkconsumer "$d"
      cp "$hook" "$d/.claude/hooks/ai-dlc-recover.sh"
      gck --root "$d" --nonce "$_gl_nonce" open >/dev/null 2>&1
      if [ "$w" = nolines ]; then
        printf '{"type":"assistant","timestamp":"2026-09-21T13:05:00.000Z","message":{"content":[{"type":"text","text":"no tool"}]}}\n' > "$d/t.jsonl"
      else
      { _gl_rd architecture
        if [ "$w" = older ]; then
          _gl_bs 'scripts/ai-dlc/gate-transition.sh s1 3' 2026-09-21T14:00:01.000Z
        elif [ "$w" = arms ] || [ "$w" = armsneg ]; then
          _gl_bs 'scripts/ai-dlc/gate-run.sh arms --gate planning --sprint 1 --step architecture.md' 2026-09-21T13:00:01.000Z
        elif [ "$w" = armsnear ]; then
          _gl_bs 'scripts/ai-dlc/gate-run.sh --help arms' 2026-09-21T13:00:01.000Z
        elif [ "$w" = other ]; then
          _gl_bs 'N=planning-20260921T110000Z; scripts/ai-dlc/gate-checkpoint.sh --nonce \"$N\" open' 2026-09-21T11:00:00.000Z
        else
          _gl_bs "N=$_gl_nonce; scripts/ai-dlc/gate-checkpoint.sh --nonce \\\"\$N\\\" open" 2026-09-21T13:00:01.000Z
        fi
        _gl_rd gate-validation ',"offset":1,"limit":40'
        case "$w" in arms|armsneg|armsnear) ;; *) _gl_bs 'scripts/ai-dlc/gate-checkpoint.sh --nonce \"$N\" done' ;; esac
        case "$w" in
          arms|armsnear) _gl_rd stories-test-strategy ;;
          armsneg) _gl_bs "scripts/ai-dlc/gate-run.sh close --gate planning --nonce $_gl_nonce --sprint 1 --step architecture.md"; _gl_rd stories-test-strategy ;;
          left|other|older) _gl_rd stories-test-strategy ;;
          return) _gl_rd stories-test-strategy; _gl_rd gate-validation ',"offset":40,"limit":10' ;;
          record) _gl_rd stories-test-strategy; _gl_bs 'scripts/ai-dlc/gate-checkpoint.sh --nonce \"$N\" record 15 PASS' ;;
          wholeM) _gl_rd architecture ;;
          handoff) _gl_rd handoff ;;
          route) _gl_rd route ;;
        esac; } > "$d/t.jsonl"
      fi
      c="$(printf '{"source":"compact","session_id":"fixture","transcript_path":"%s"}' "$d/t.jsonl" \
        | CLAUDE_PROJECT_DIR="$d" rec_f "$d/.claude/hooks/ai-dlc-recover.sh" 2>/dev/null \
        | python3 -c 'import sys,json
try: print(json.load(sys.stdin)["hookSpecificOutput"]["additionalContext"])
except Exception: pass')"
      r=n; grep -q 'RESUME it, do not restart it' <<<"$c" && r=y
      k=n; grep -q 'A gate left open was closed' <<<"$c" && grep -qF "$_gl_nonce" <<<"$c" && k=y
      m=n; [ "$(gck --root "$d" current 2>/dev/null)" = "$_gl_nonce" ] && m=y
      out="$out $w:$r$k$m"
    done
    printf '%s' "${out# }"
  }
  _gl_want="left:nyn live:yny return:yny wholeM:yny record:yny other:yny nolines:yny older:yny handoff:yny route:yny arms:nyn armsneg:yny armsnear:yny"
  _gl_got="$(gl_battery "$HOOK" ship)"
  if [ "$_gl_got" = "$_gl_want" ]; then
    ok "a gate left at a whole read of another step is closed and not resumed; a live gate, a return to it by a read or a record, a re-read of its own step, a marker minted outside 120 s of this transcript's open on either side, a transcript with no gate line, and a whole Read of handoff.md or route.md after the open still resume [$_gl_got]"
  else
    bad "gate-left battery: expected [$_gl_want], got [$_gl_got]"
  fi
else
  skip "a gate left without close is closed, not resumed (BL-1009)" "gate-checkpoint.sh or the recover hook's GATE_LEFT rule is not present in this tree"
fi

# ============================================================================
# G3. THE NEXT STEP'S ENTRY CLOSES A GATE THE LEAD LEFT, A RETURN RE-OPENS IT, AND THE RECOVER
# HOOK CARRIES THE WAY BACK ONCE (BL-1009's two remainders). Three subjects: the PostToolUse Read
# hook ai-dlc-handoff-entry.sh (M1: STEP, the close, LEFT, the one note), gate-checkpoint.sh (M2:
# `record`/`done` at LEFT's nonce re-open; `list` does not; `close` clears LEFT) and the recover
# hook (M3: with no OPEN it reports LEFT once, then marks it `noted`).
#
# Every world copies one of two templates built ONCE with the shipped files: T0 (a prior gate made
# `.gate-checkpoint/`, session S whole-read create-story.md -> STEP, then `open` at N) and TL (T0
# after S whole-read dev-story.md -> the leave: OPEN gone, LEFT = N). The three subject files are then
# copied over the world's own.
#   leave            S whole-reads dev-story; the recover hook on a transcript with no gate line
#   left-compact-twice  as leave, the recover hook twice: the note once, then neither note nor RESUME
#   own gv route under slice sub   S whole-reads create-story / gate-validation / route / _x; S reads
#                    dev-story with offset+limit; a teammate (agent_id) whole-reads dev-story -> kept
#   handoff          S whole-reads handoff.md -> kept, and `.handoff-in-progress` armed
#   nostep / nodir   no STEP -> kept; no `.gate-checkpoint/` -> a Read writes nothing and makes no dir
#   forced           the REAL chain: the recover hook (compact), then ai-dlc-recover-gate.sh PreToolUse on
#                    the snapshot Read and on the step Read (it writes `.recover-satisfied` naming
#                    dev-story.md), then the handoff-entry PostToolUse on that same Read -> kept, the
#                    breadcrumb consumed; a SECOND whole Read of dev-story closes. The second Read's
#                    PreToolUse is not driven: with `.recover-fired` gone recover-gate exits at its marker test.
#   forced-offset1   as forced, both forced hooks see offset 1 (recover-gate's is_full_read accepts it)
#   forced-noopen    T0 with N closed (STEP create-story, no OPEN), then the real chain's compelled
#                    Read of dev-story: STEP becomes dev-story; `open` N, a whole re-read of dev-story
#                    keeps N, and a whole Read of code-review closes it
#   backstop-left    T0 driven by the recover hook alone over a transcript showing the leave (G2's shape):
#                    its backstop closes N and writes LEFT `noted`; a second recovery emits no note;
#                    `record c1 PASS` at N re-opens N
#   forced-statedir  as forced, with AI_DLC_STATE_DIR=state exported to every hook and the state left in
#                    _bmad-output: recover-gate reads `.recover-fired` there, arms, and writes the breadcrumb
#                    there; the compelled Read keeps N and consumes it; a whole Read of code-review closes N;
#                    no `state` exists at the end (E)
#   sub-forced       as forced, a teammate's PostToolUse on the forced Read lands before the lead's
#   chunk-close      recover-gate arms S's read-intent record on a whole Read of dev-story (the denied
#                    attempt), then S's executed chunks 1-2 and 3 complete it -> closed, LEFT, one note
#   chunk-forced     as chunk-close, with `.recover-satisfied` naming dev-story before the first chunk (the
#                    producer's form; a narrowed mandate needs a Resume table, so it is seeded) -> the
#                    forced chunk drops the record, and the last chunk keeps N
#   chunk-only       no whole-Read attempt: S's executed chunks 1-2 and 3 of dev-story -> the first arms
#                    the record (no hint), the last closes N, LEFT, one note
#   offset1-whole    dev-story read with offset 1 and no limit, 1498 of 1499 lines (the last is empty) -> closed
#   offset1-nocounts the same Read with no line counts in its response -> closed
#   offset1-partial  the same Read returning 800 of 1499 lines -> N and STEP kept; then 801 to the end -> closed
#   snapchunk        the recover hook (compact, marker naming dev-story), recover-gate PreToolUse on S's
#                    chunk 1-3 of dev-story at stage snapshot (allowed, no breadcrumb), then that chunk's
#                    PostToolUse -> no record armed, N kept
#   stale            N closed; recover-gate arms dev-story's record, S reads chunk 1-2, whole-reads
#                    create-story (STEP, which drops the dev-story record), `open` N, then one tail
#                    chunk of dev-story -> kept
#   new-session      session T whole-reads dev-story -> kept (STEP is bound to S)
#   rebind           T whole-reads create-story (rebinds), then dev-story -> closed
#   return-own       TL, `record` at N, then a whole Read of create-story (the gate's own step) keeps N
#                    because the re-open restored STEP from LEFT's third field; code-review then closes
#   return return-done other transition-close close-clears   TL, then `record c1 PASS` / `done` at N,
#                    `record` at N2, `list` at N, `close` at N
# BL-868: fixed nonces, sessions and paths; no sleep, no clock.
# ============================================================================
_G3_SKIP=""
[ -n "$CKPT" ] || _G3_SKIP="gate-checkpoint.sh is not present in this tree"
if [ -z "$_G3_SKIP" ] && { [ -z "$HED" ] || [ -z "$RGATE" ]; }; then
  _G3_SKIP="ai-dlc-handoff-entry.sh or ai-dlc-recover-gate.sh is not present beside the recover hook"
fi
if [ -z "$_G3_SKIP" ] && ! grep -q 'gate-checkpoint' "$HED"; then
  _G3_SKIP="the handoff-entry hook under test predates the gate-leave close (it never names gate-checkpoint)"
fi
if [ -z "$_G3_SKIP" ]; then
  echo "HERMETIC-CONSUMED core/hooks/ai-dlc-handoff-entry.sh"
  echo "HERMETIC-CONSUMED core/hooks/ai-dlc-recover-gate.sh"
  _G3_N=33

  # --- the step regex: one copy in each of the two hooks, byte-identical, and no third ---------
  g3_rx_join() { # g3_rx_join <hook dir> -> ok | differ | copies <n>
    local l n=0 first="" v=ok
    while IFS= read -r l; do
      [ -n "$l" ] || continue
      n=$((n+1)); l="${l#*:}"
      if [ -z "$first" ]; then first="$l"; elif [ "$l" != "$first" ]; then v=differ; fi
    done <<<"$(grep -o 'capture("skills/ai-dlc[^"]*")' "$1"/*.sh 2>/dev/null)"
    [ "$n" -eq 2 ] || v="copies $n"
    printf '%s' "$v"
  }
  _rx_real="$(g3_rx_join "$_HOOKDIR")"
  if [ "$_rx_real" = ok ]; then
    ok "g3-regex: the step regex in ai-dlc-handoff-entry.sh and ai-dlc-recover.sh is byte-identical, and no third hook carries one"
  else
    bad "g3-regex: the step regex join over $_HOOKDIR read [$_rx_real], expected [ok]"
  fi

  # --- the worlds -------------------------------------------------------------------------------
  _g3N="story-20261113T000000Z"; _g3N2="story-20261113T000500Z"; _g3N0="story-20261112T000000Z"
  _g3_sd="" # the AI_DLC_STATE_DIR every hook and the checkpoint run under; the state is read at _bmad-output whatever it says
  g3_mk() { # g3_mk <dir> -- a consumer tree carrying the shipped subjects
    mkdir -p "$1/_bmad-output" "$1/.claude/skills/ai-dlc/steps" "$1/.claude/hooks" "$1/scripts/ai-dlc"
    cp "$HOOK" "$1/.claude/hooks/ai-dlc-recover.sh"
    cp "$HED" "$1/.claude/hooks/ai-dlc-handoff-entry.sh"
    cp "$RGATE" "$1/.claude/hooks/ai-dlc-recover-gate.sh"
    _cp_hook_libs "$1"
    cp "$CKPT" "$1/scripts/ai-dlc/gate-checkpoint.sh"; chmod +x "$1/scripts/ai-dlc/gate-checkpoint.sh"
    printf '# Pipeline Snapshot\n\n## Pipeline Position\ncurrent_step_file: `dev-story.md`\ncurrent_branch: main\n\n## Sprint Context\nsprint_id: 300\n' \
      > "$1/_bmad-output/pipeline-snapshot.md"
    for _s in create-story dev-story code-review route handoff gate-validation _x; do
      printf '# %s\n\nstep body\n' "$_s" > "$1/.claude/skills/ai-dlc/steps/$_s.md"
    done
  }
  g3_pl() { # g3_pl <dir> <step> <session> [extra tool_input] [agent_id] -> the PostToolUse payload of that Read
    local a=""; [ -n "${5:-}" ] && a=",\"agent_id\":\"$5\""
    printf '{"session_id":"%s","hook_event_name":"PostToolUse","tool_name":"Read","tool_input":{"file_path":"%s/.claude/skills/ai-dlc/steps/%s.md"%s},"tool_response":{}%s}' \
      "$3" "$1" "$2" "${4:-}" "$a"
  }
  g3_rd() { # g3_rd <g3_pl args> -> the PostToolUse hook's stdout
    g3_pl "$@" | CLAUDE_PROJECT_DIR="$1" AI_DLC_STATE_DIR="$_g3_sd" hed_f "$1/.claude/hooks/ai-dlc-handoff-entry.sh" 2>/dev/null
  }
  g3_o1() { # g3_o1 <dir> <step> <start> <num> -> session S's executed Read with that offset and no limit, of a file of 1499 lines
    printf '{"session_id":"S","hook_event_name":"PostToolUse","tool_name":"Read","tool_input":{"file_path":"%s/.claude/skills/ai-dlc/steps/%s.md","offset":%s},"tool_response":{"type":"text","file":{"filePath":"x","content":"x","startLine":%s,"numLines":%s,"totalLines":1499}}}' \
      "$1" "$2" "$3" "$3" "$4" \
      | CLAUDE_PROJECT_DIR="$1" AI_DLC_STATE_DIR="$_g3_sd" hed_f "$1/.claude/hooks/ai-dlc-handoff-entry.sh" 2>/dev/null
  }
  g3_ch() { # g3_ch <dir> <step> <start> <num> -> session S's executed chunk (totalLines 4: the 3-line file plus one trailing empty line)
    printf '{"session_id":"S","hook_event_name":"PostToolUse","tool_name":"Read","tool_input":{"file_path":"%s/.claude/skills/ai-dlc/steps/%s.md","offset":%s,"limit":%s},"tool_response":{"type":"text","file":{"filePath":"x","content":"x","startLine":%s,"numLines":%s,"totalLines":4}}}' \
      "$1" "$2" "$3" "$4" "$3" "$4" \
      | CLAUDE_PROJECT_DIR="$1" AI_DLC_STATE_DIR="$_g3_sd" hed_f "$1/.claude/hooks/ai-dlc-handoff-entry.sh" 2>/dev/null
  }
  g3_ri() { # g3_ri <dir> -> y when session S's lead read-intent record of a step file stands
    local f v=n
    for f in "$1/_bmad-output/.read-intent/S__lead__"*steps_*; do [ -f "$f" ] && v=y; done
    printf '%s' "$v"
  }
  g3_pre() { # g3_pre <dir> <abs path> [extra tool_input] -- recover-gate's PreToolUse on session S's Read
    printf '{"session_id":"S","hook_event_name":"PreToolUse","tool_name":"Read","tool_input":{"file_path":"%s"%s}}' "$2" "${3:-}" \
      | CLAUDE_PROJECT_DIR="$1" AI_DLC_STATE_DIR="$_g3_sd" rgt_f "$1/.claude/hooks/ai-dlc-recover-gate.sh" >/dev/null 2>&1
  }
  g3_fire() { # g3_fire <dir> [transcript] -> N<note>R<resume> from the recover hook (compact, session S)
    local tp="" c; [ -n "${2:-}" ] && tp=",\"transcript_path\":\"$2\""
    c="$(printf '{"source":"compact","session_id":"S"%s}' "$tp" \
      | CLAUDE_PROJECT_DIR="$1" AI_DLC_STATE_DIR="$_g3_sd" rec_f "$1/.claude/hooks/ai-dlc-recover.sh" 2>/dev/null)"
    local n=n r=n
    case "$c" in *'A gate left open was closed'*"$_g3N"*'record|done'*) n=y ;; esac
    case "$c" in *'RESUME it, do not restart it'*) r=y ;; esac
    printf 'N%sR%s' "$n" "$r"
  }
  g3_ck() { local d="$1"; shift; AI_DLC_STATE_DIR="$_g3_sd" gck_f "$d/scripts/ai-dlc/gate-checkpoint.sh" --root "$d" "$@" >/dev/null 2>&1; }
  g3_ol() { # g3_ol <dir> -> O<y|n|x>L<y|n|x>: OPEN / LEFT name N (y), are absent (n), or name another (x)
    local g="$1/_bmad-output/.gate-checkpoint" o=n l=n v="" rest
    if [ -f "$g/OPEN" ]; then read -r v < "$g/OPEN"; if [ "$v" = "$_g3N" ]; then o=y; else o=x; fi; fi
    if [ -f "$g/LEFT" ]; then IFS=$'\t' read -r v rest < "$g/LEFT"; if [ "$v" = "$_g3N" ]; then l=y; else l=x; fi; fi
    printf 'O%sL%s' "$o" "$l"
  }
  g3_st() { # g3_st <dir> <hook stdout> [step the note must name, default dev-story] -> O?L?J<notes>S<STEP step>.<STEP session>
    local g="$1/_bmad-output/.gate-checkpoint" pat='"hookEventName": "PostToolUse"' rem j st="-" ss="" nx="${3:-dev-story}"
    rem="${2//"$pat"/}"; j=$(( (${#2} - ${#rem}) / ${#pat} ))
    if [ "$j" -gt 0 ]; then case "$2" in *"$_g3N"*"$nx.md"*'record|done'*) : ;; *) j="X$j" ;; esac; fi
    [ -f "$g/STEP" ] && IFS=$'\t' read -r st ss < "$g/STEP"
    printf '%sJ%sS%s.%s' "$(g3_ol "$1")" "$j" "$st" "$ss"
  }
  g3_bc() { # g3_bc <dir> -> y when a breadcrumb stands under _bmad-output
    if [ -f "$1/_bmad-output/.recover-satisfied" ]; then printf y; else printf n; fi
  }
  _g3_tp="$WORK/g3-nolines.jsonl"
  # backstop-left's transcript: G2's `left` shape at this arm's nonce -- create-story whole, the open at
  # 00:00:01Z (1 s after N's mint time), a gate-validation slice, a `done`, then dev-story whole.
  _g3_tb="$WORK/g3-backstop.jsonl"
  {
    _g3_l() { printf '{"type":"assistant","timestamp":"%s","message":{"content":[{"type":"tool_use","id":"x","name":"%s","input":%s}]}}\n' "$1" "$2" "$3"; }
    _g3_l 2026-11-13T00:05:00.000Z Read '{"file_path":"/p/.claude/skills/ai-dlc/steps/create-story.md"}'
    _g3_l 2026-11-13T00:00:01.000Z Bash "{\"command\":\"N=$_g3N; scripts/ai-dlc/gate-checkpoint.sh --nonce \\\"\$N\\\" open\"}"
    _g3_l 2026-11-13T00:05:00.000Z Read '{"file_path":"/p/.claude/skills/ai-dlc/steps/gate-validation.md","offset":1,"limit":40}'
    _g3_l 2026-11-13T00:05:00.000Z Bash '{"command":"scripts/ai-dlc/gate-checkpoint.sh --nonce \"$N\" done"}'
    _g3_l 2026-11-13T00:05:00.000Z Read '{"file_path":"/p/.claude/skills/ai-dlc/steps/dev-story.md"}'
  } > "$_g3_tb"
  printf '{"type":"assistant","timestamp":"2026-11-13T00:05:00.000Z","message":{"content":[{"type":"text","text":"no tool"}]}}\n' > "$_g3_tp"
  # T0 and TL, built once with the shipped subjects.
  _g3_T0="$WORK/g3-T0"; g3_mk "$_g3_T0"
  g3_ck "$_g3_T0" --nonce "$_g3N0" open; g3_ck "$_g3_T0" --nonce "$_g3N0" close
  g3_rd "$_g3_T0" create-story S >/dev/null
  g3_ck "$_g3_T0" --nonce "$_g3N" open
  _g3_t0="$(g3_st "$_g3_T0" "")"
  _g3_TL="$WORK/g3-TL"; cp -R "$_g3_T0" "$_g3_TL"
  _g3_tl="$(g3_st "$_g3_TL" "$(g3_rd "$_g3_TL" dev-story S)")"
  if [ "$_g3_t0" = "OyLnJ0Screate-story.S" ] && [ "$_g3_tl" = "OnLyJ1Sdev-story.S" ]; then
    ok "g3-seed: T0 holds STEP create-story bound to S with N open, and TL (S whole-read dev-story) closed N, wrote LEFT and printed one note [$_g3_t0 -> $_g3_tl]"
  else
    bad "g3-seed: templates read [$_g3_t0 -> $_g3_tl], expected [OyLnJ0Screate-story.S -> OnLyJ1Sdev-story.S] -- every world below copies them"
  fi

  G3_WORLDS="leave left-compact-twice own gv route handoff under slice sub nostep nodir forced forced-offset1 forced-noopen forced-statedir backstop-left sub-forced chunk-close chunk-forced chunk-only offset1-whole offset1-nocounts offset1-partial snapchunk stale new-session rebind return return-own return-done other transition-close close-clears"
  g3_battery() { # g3_battery <hed> <ckpt> <recover> <tag> <world...> -> "<world>=<token> ..."
    local hed="$1" ck="$2" rec="$3" tag="$4" w d o t ex out=""; shift 4
    for w in "$@"; do
      d="$WORK/g3-$tag-$w"; _g3_sd=""
      case "$w" in
        nodir) g3_mk "$d" ;;
        return|return-own|return-done|other|transition-close|close-clears) cp -R "$_g3_TL" "$d" ;;
        *) cp -R "$_g3_T0" "$d" ;;
      esac
      cp "$hed" "$d/.claude/hooks/ai-dlc-handoff-entry.sh"; cp "$rec" "$d/.claude/hooks/ai-dlc-recover.sh"
      cp "$ck" "$d/scripts/ai-dlc/gate-checkpoint.sh"; chmod +x "$d/scripts/ai-dlc/gate-checkpoint.sh"
      case "$w" in
        leave) o="$(g3_rd "$d" dev-story S)"; t="$(g3_st "$d" "$o")/$(g3_fire "$d" "$_g3_tp")" ;;
        left-compact-twice)
          g3_rd "$d" dev-story S >/dev/null
          t="$(g3_fire "$d" "$_g3_tp")/$(g3_fire "$d" "$_g3_tp")/$(g3_ol "$d")" ;;
        own) t="$(g3_st "$d" "$(g3_rd "$d" create-story S)")" ;;
        gv) t="$(g3_st "$d" "$(g3_rd "$d" gate-validation S)")" ;;
        route) t="$(g3_st "$d" "$(g3_rd "$d" route S)")" ;;
        under) t="$(g3_st "$d" "$(g3_rd "$d" _x S)")" ;;
        handoff)
          o="$(g3_rd "$d" handoff S)"; t="$(g3_st "$d" "$o")/H"
          if [ -f "$d/_bmad-output/.handoff-in-progress" ]; then t="${t}y"; else t="${t}n"; fi ;;
        slice) t="$(g3_st "$d" "$(g3_rd "$d" dev-story S ',"offset":1,"limit":40')")" ;;
        sub) t="$(g3_st "$d" "$(g3_rd "$d" dev-story S '' agent-1)")" ;;
        nostep) rm -f "$d/_bmad-output/.gate-checkpoint/STEP"; t="$(g3_st "$d" "$(g3_rd "$d" dev-story S)")" ;;
        nodir)
          g3_rd "$d" create-story S >/dev/null
          if [ -e "$d/_bmad-output/.gate-checkpoint" ]; then t=Dy; else t=Dn; fi ;;
        forced|forced-offset1|sub-forced)
          ex=',"offset":1,"limit":2000'; [ "$w" = forced-offset1 ] && ex=',"offset":1'
          t="$(g3_fire "$d")"
          g3_pre "$d" "$d/_bmad-output/pipeline-snapshot.md" ',"offset":1,"limit":2000'
          g3_pre "$d" "$d/.claude/skills/ai-dlc/steps/dev-story.md" "$ex"
          t="$t/B$(g3_bc "$d")"
          if [ "$w" = sub-forced ]; then
            t="$t/$(g3_st "$d" "$(g3_rd "$d" dev-story S "$ex" agent-1)")/b$(g3_bc "$d")"
          fi
          t="$t/$(g3_st "$d" "$(g3_rd "$d" dev-story S "$ex")")/b$(g3_bc "$d")"
          [ "$w" = sub-forced ] || t="$t/$(g3_st "$d" "$(g3_rd "$d" dev-story S)")" ;;
        forced-noopen)
          g3_ck "$d" --nonce "$_g3N" close
          t="$(g3_fire "$d")"
          g3_pre "$d" "$d/_bmad-output/pipeline-snapshot.md" ',"offset":1,"limit":2000'
          g3_pre "$d" "$d/.claude/skills/ai-dlc/steps/dev-story.md" ',"offset":1,"limit":2000'
          t="$t/B$(g3_bc "$d")"
          t="$t/$(g3_st "$d" "$(g3_rd "$d" dev-story S)")/b$(g3_bc "$d")"
          g3_ck "$d" --nonce "$_g3N" open
          t="$t/$(g3_st "$d" "$(g3_rd "$d" dev-story S)")"
          t="$t/$(g3_st "$d" "$(g3_rd "$d" code-review S)" code-review)" ;;
        backstop-left)
          t="$(g3_fire "$d" "$_g3_tb")/L"
          if [ -f "$d/_bmad-output/.gate-checkpoint/LEFT" ]; then
            IFS=$'\t' read -r o ex ex o < "$d/_bmad-output/.gate-checkpoint/LEFT"; t="$t${ex:--}${o:--}"
          else t="${t}-"; fi
          t="$t/$(g3_fire "$d" "$_g3_tb")"
          g3_ck "$d" --nonce "$_g3N" record c1 PASS; t="$t/$(g3_ol "$d")" ;;
        forced-statedir)
          _g3_sd=state
          t="$(g3_fire "$d")"
          g3_pre "$d" "$d/_bmad-output/pipeline-snapshot.md" ',"offset":1,"limit":2000'
          g3_pre "$d" "$d/.claude/skills/ai-dlc/steps/dev-story.md" ',"offset":1,"limit":2000'
          t="$t/B$(g3_bc "$d")"
          t="$t/$(g3_st "$d" "$(g3_rd "$d" dev-story S)")/b$(g3_bc "$d")"
          t="$t/$(g3_st "$d" "$(g3_rd "$d" code-review S)" code-review)"
          if [ -e "$d/state" ]; then t="$t/Ey"; else t="$t/En"; fi ;;
        chunk-close|chunk-forced)
          cp "$_HOOKDIR/ai-dlc-protected-set.sh" "$d/.claude/hooks/"
          g3_pre "$d" "$d/.claude/skills/ai-dlc/steps/dev-story.md"
          t="R$(g3_ri "$d")"
          [ "$w" = chunk-forced ] && printf 'step_file=.claude/skills/ai-dlc/steps/dev-story.md\n' > "$d/_bmad-output/.recover-satisfied"
          g3_ch "$d" dev-story 1 2 >/dev/null
          t="$t/$(g3_ol "$d")R$(g3_ri "$d")b$(g3_bc "$d")"
          t="$t/$(g3_st "$d" "$(g3_ch "$d" dev-story 3 1)")" ;;
        chunk-only)
          cp "$_HOOKDIR/ai-dlc-protected-set.sh" "$d/.claude/hooks/"
          t="$(g3_st "$d" "$(g3_ch "$d" dev-story 1 2)")R$(g3_ri "$d")"
          t="$t/$(g3_st "$d" "$(g3_ch "$d" dev-story 3 1)")" ;;
        offset1-whole)
          cp "$_HOOKDIR/ai-dlc-protected-set.sh" "$d/.claude/hooks/"
          t="$(g3_st "$d" "$(g3_o1 "$d" dev-story 1 1498)")" ;;
        offset1-nocounts) t="$(g3_st "$d" "$(g3_rd "$d" dev-story S ',"offset":1')")" ;;
        offset1-partial)
          cp "$_HOOKDIR/ai-dlc-protected-set.sh" "$d/.claude/hooks/"
          t="$(g3_st "$d" "$(g3_o1 "$d" dev-story 1 800)")"
          t="$t/$(g3_st "$d" "$(g3_o1 "$d" dev-story 801 699)")" ;;
        snapchunk)
          cp "$_HOOKDIR/ai-dlc-protected-set.sh" "$d/.claude/hooks/"
          t="$(g3_fire "$d")"
          g3_pre "$d" "$d/.claude/skills/ai-dlc/steps/dev-story.md" ',"offset":1,"limit":3'
          t="$t/B$(g3_bc "$d")"
          t="$t/$(g3_st "$d" "$(g3_ch "$d" dev-story 1 3)")R$(g3_ri "$d")" ;;
        stale)
          cp "$_HOOKDIR/ai-dlc-protected-set.sh" "$d/.claude/hooks/"
          g3_ck "$d" --nonce "$_g3N" close
          g3_pre "$d" "$d/.claude/skills/ai-dlc/steps/dev-story.md"
          g3_ch "$d" dev-story 1 2 >/dev/null
          t="R$(g3_ri "$d")"
          g3_rd "$d" create-story S >/dev/null
          t="$t/R$(g3_ri "$d")"
          g3_ck "$d" --nonce "$_g3N" open
          t="$t/$(g3_st "$d" "$(g3_ch "$d" dev-story 3 1)")" ;;
        new-session) t="$(g3_st "$d" "$(g3_rd "$d" dev-story T)")" ;;
        rebind)
          t="$(g3_st "$d" "$(g3_rd "$d" create-story T)")"
          t="$t/$(g3_st "$d" "$(g3_rd "$d" dev-story T)")" ;;
        return) g3_ck "$d" --nonce "$_g3N" record c1 PASS; t="$(g3_ol "$d")" ;;
        return-own)
          g3_ck "$d" --nonce "$_g3N" record c1 PASS
          t="$(g3_st "$d" "$(g3_rd "$d" create-story S)")"
          t="$t/$(g3_st "$d" "$(g3_rd "$d" code-review S)" code-review)" ;;
        return-done) g3_ck "$d" --nonce "$_g3N" done; t="$(g3_ol "$d")" ;;
        other) g3_ck "$d" --nonce "$_g3N2" record c1 PASS; t="$(g3_ol "$d")" ;;
        transition-close) g3_ck "$d" --nonce "$_g3N" list; t="$(g3_ol "$d")" ;;
        close-clears) g3_ck "$d" --nonce "$_g3N" close; t="$(g3_ol "$d")" ;;
        *) t="UNKNOWN-WORLD" ;;
      esac
      _g3_sd=""
      out="$out $w=$t"
    done
    printf '%s' "${out# }"
  }
  g3_tok() { # g3_tok <battery output> <world> -> that world's token
    local p
    for p in $1; do case "$p" in "$2="*) printf '%s' "${p#*=}"; return ;; esac; done
  }
  # The shipped expectation per world, and the reason each holds.
  g3_want() {
    case "$1" in
      leave) echo "OnLyJ1Sdev-story.S/NyRn|S's whole Read of dev-story closed N, wrote LEFT, printed one note; the recover hook then names N as closed and does not resume it" ;;
      left-compact-twice) echo "NyRn/NnRn/OnLy|the first compaction after the leave carries the closed note, the second carries neither note nor RESUME, and LEFT stays for a return" ;;
      own) echo "OyLnJ0Screate-story.S|a whole re-read of the gate's own step keeps N open" ;;
      gv) echo "OyLnJ0Screate-story.S|a whole Read of gate-validation.md keeps N open" ;;
      route) echo "OyLnJ0Screate-story.S|a whole Read of route.md keeps N open and STEP unchanged" ;;
      handoff) echo "OyLnJ0Screate-story.S/Hy|a whole Read of handoff.md keeps N open and still arms .handoff-in-progress" ;;
      under) echo "OyLnJ0Screate-story.S|a whole Read of an underscore step keeps N open" ;;
      slice) echo "OyLnJ0Screate-story.S|a sliced Read of another step keeps N open" ;;
      sub) echo "OyLnJ0Screate-story.S|a teammate's whole Read of another step keeps N open" ;;
      nostep) echo "OyLnJ0S-.|with no STEP record a whole Read of another step keeps N open and writes none" ;;
      nodir) echo "Dn|with no .gate-checkpoint/ a step Read creates no pipeline state" ;;
      forced|forced-offset1) echo "NnRy/By/OyLnJ0Screate-story.S/bn/OnLyJ1Sdev-story.S|the real recover-gate wrote the breadcrumb on the compelled Read, the entry hook kept N and consumed it, and the next whole Read of dev-story closed N" ;;
      forced-noopen) echo "NnRn/By/OnLnJ0Sdev-story.S/bn/OyLnJ0Sdev-story.S/OnLyJ1Scode-review.S|with no gate open the compelled Read of dev-story records STEP there, so after N opens a whole re-read of dev-story keeps it, and a whole Read of code-review closes it" ;;
      backstop-left) echo "NyRn/Lcreate-storynoted/NnRn/OyLn|the recover hook's transcript backstop closed a gate the lead left, wrote LEFT already noted, a second recovery emits no note, and a record at N re-opens N" ;;
      forced-statedir) echo "NnRy/By/OyLnJ0Screate-story.S/bn/OnLyJ1Scode-review.S/En|with AI_DLC_STATE_DIR=state exported recover-gate still arms on the marker under _bmad-output and writes the breadcrumb there, the entry hook keeps N on the compelled Read and consumes it, a whole Read of code-review closes N, and nothing is created at state/" ;;
      sub-forced) echo "NnRy/By/OyLnJ0Screate-story.S/by/OyLnJ0Screate-story.S/bn|a teammate's Read leaves the breadcrumb and N in place for the lead's compelled Read, which then consumes it" ;;
      chunk-close) echo "Ry/OyLnRybn/OnLyJ1Sdev-story.S|after recover-gate armed S's read-intent record on a whole Read of dev-story, S's executed chunks to the end close N, write LEFT and print one note" ;;
      chunk-forced) echo "Ry/OyLnRnbn/OyLnJ0Screate-story.S|a forced chunk of dev-story consumes the breadcrumb and drops S's read-intent record, so S's later chunks to the end keep N open" ;;
      chunk-only) echo "OyLnJ0Screate-story.SRy/OnLyJ1Sdev-story.S|with no whole-Read attempt, S's executed chunk of dev-story from line 1 arms a read-intent record and prints no hint, and S's chunk to the end closes N, writes LEFT and prints one note" ;;
      offset1-whole) echo "OnLyJ1Sdev-story.S|a Read of dev-story with offset 1 that reached the end of the file closed N, wrote LEFT and printed one note" ;;
      offset1-nocounts) echo "OnLyJ1Sdev-story.S|a Read of dev-story with offset 1 whose response carries no line counts is whole and closed N" ;;
      offset1-partial) echo "OyLnJ0Screate-story.S/OnLyJ1Sdev-story.S|a Read of dev-story with offset 1 that returned 800 of 1499 lines keeps N and STEP, and the Read of the rest closes N" ;;
      snapchunk) echo "NnRy/Bn/OyLnJ0Screate-story.SRn|after a compaction whose marker names dev-story, S's chunk 1-3 of dev-story at stage snapshot (allowed, no breadcrumb) arms no read-intent record and keeps N open" ;;
      stale) echo "Ry/Rn/OyLnJ0Screate-story.S|a read-intent record of dev-story left partly read is dropped when S's whole Read of create-story records STEP, so after N opens one tail chunk of dev-story keeps N" ;;
      new-session) echo "OyLnJ0Screate-story.S|another session's whole Read of another step keeps N open" ;;
      rebind) echo "OyLnJ0Screate-story.T/OnLyJ1Sdev-story.T|session T's whole Read of the gate's step rebinds STEP to T, and T's whole Read of dev-story then closes N" ;;
      return-own) echo "OyLnJ0Screate-story.S/OnLyJ1Scode-review.S|after the leave and a record at N, STEP is back on the gate's own step: a whole re-read of create-story keeps N, and a whole Read of code-review closes it" ;;
      return|return-done) echo "OyLn|after the leave, a $1 at N re-opens N and removes LEFT" ;;
      other) echo "OnLy|after the leave, a record at another nonce re-opens nothing and LEFT stays" ;;
      transition-close) echo "OnLy|after the leave, list at N re-opens nothing" ;;
      close-clears) echo "OnLn|after the leave, close at N removes LEFT" ;;
    esac
  }
  _g3_got="$(g3_battery "$HED" "$CKPT" "$HOOK" ship $G3_WORLDS)"
  _g3_okn=0; _g3_wn=0
  for _w in $G3_WORLDS; do
    _g3_wn=$((_g3_wn+1))
    _wv="$(g3_want "$_w")"; _wt="$(g3_tok "$_g3_got" "$_w")"
    if [ "$_wt" = "${_wv%%|*}" ]; then
      _g3_okn=$((_g3_okn+1)); ok "g3-$_w: ${_wv#*|} [$_wt]"
    else
      bad "g3-$_w: expected [${_wv%%|*}], got [$_wt]"
    fi
  done
  if [ "$_g3_okn" -eq "$_g3_wn" ] && [ "$_g3_wn" -eq 33 ]; then
    ok "g3-battery: all $_g3_wn worlds held under the shipped subjects"
  else
    bad "g3-battery: $_g3_okn of $_g3_wn worlds held (33 declared)"
  fi
else
  skip "g3: the next step's entry closes a gate the lead left, and a return re-opens it (BL-1009)" "$_G3_SKIP"
fi

# ============================================================================
# H. BOTH LAYOUTS: gate-slice.sh copied to a consumer's scripts/ai-dlc/ +
# .claude/skills/ai-dlc/steps/ layout resolves the SAME plan, byte for byte.
# ============================================================================
if [ -n "$SLICE" ]; then
  _hroot="$WORK/consumer-layout"
  mkdir -p "$_hroot/scripts/ai-dlc" "$_hroot/.claude/skills/ai-dlc/steps"
  cp "$SLICE" "$_hroot/scripts/ai-dlc/gate-slice.sh"; chmod +x "$_hroot/scripts/ai-dlc/gate-slice.sh"
  cp "$GATEFILE" "$_hroot/.claude/skills/ai-dlc/steps/gate-validation.md"
  _out_dist="$(gsl --type planning --file "$GATEFILE" --format plan 2>/dev/null)"
  _out_cons="$(AI_DLC_PROJECT_ROOT="$_hroot" gsl_f "$_hroot/scripts/ai-dlc/gate-slice.sh" --type planning --format plan 2>/dev/null)"
  if [ -n "$_out_dist" ] && [ "$_out_dist" = "$_out_cons" ]; then
    ok "gate-slice.sh produces byte-identical plans run from core/scripts/ here and copied to a consumer's scripts/ai-dlc/ + .claude/skills/ai-dlc/steps/ layout"
  else
    bad "gate-slice.sh's plan differs between the distribution layout and the consumer layout"
  fi
else
  skip "both-layout equivalence" "gate-slice.sh is not present in this tree"
fi

# ============================================================================
# I. BL-457: THE CLIFF IS MEASURED ON THE STRING THE HOOK EMITS.
#
# The harness stubs an additionalContext of >= 10000 characters, and what it measures is the
# provenance-WRAPPED block. The hook used to budget, trim and decide `degraded` on the block
# before the wrap, so a block the wrap carried to 10000-10128 was stubbed while `.recover-fired`
# said `degraded=no`. Seven arms, one vector per hook:
#   S0  an over-cliff world carries no droppable part (the sidecar note), and the drop fires;
#   S1  every world at/over the cliff records degraded=yes, and injected_bytes IS the emitted
#       length -- with worlds required IN the wrap band [10000, 10000+wrap), the only band
#       where a pre-wrap decision and a post-wrap one disagree;
#   S2  a world far under every bound records degraded=no (owns "yes unconditionally");
#   S3  worlds between the excerpt bound and the cliff record degraded=no -- stands down when
#       S2's world says yes, because then S2 owns the case;
#   WC  the worst real gate-in-flight case -- a 31-char `implementation-<UTC>` nonce, a
#       sidecar, an unresolvable step file -- emits under 10000 - WC_MARGIN (10255 before
#       BL-457) AND still carries the sidecar note (BL-735, see WC_MARGIN below);
#   RB  with AI_DLC_HOOK_EXCERPT_RESERVE=50 the fitted excerpt stays under LIMIT-50 EMITTED,
#       and the emitted length is over LIMIT-500, which the default reserve cannot produce --
#       the tell that the hook received the setting rather than a scrubbed default;
#   NC  one fire mints ONE provenance nonce, and the marker carries that nonce: the wrap is
#       measured without a second mint.
# WC and the wrap probe seed their nonce through the REAL gate-checkpoint.sh `open`, never a
# stub, so a nonce the script refuses leaves no gate section and the stale-guards below say
# so. The cliff SWEEP is the exception: its padded nonce (`...Zxxx`) is deliberately not
# canonical, and `open` refuses it (BL-518), so the sweep writes it straight into
# `.gate-checkpoint/OPEN` -- its subject is the recover hook's byte budget, not `open`.
# ============================================================================
# WC_MARGIN (BL-735): the author-time headroom WC demands below the 10000 cliff. What it
# protects is the sidecar note, the compacted lead's one pointer to the pre-compaction branch
# and gate-log tail. ai-dlc-recover.sh:752-754 drops that note once ${#BARE} + WRAP_OVERHEAD
# reaches CONTEXT_LIMIT, and the emission then FALLS by the note's ~225 bytes -- so a bound on
# the length alone never sees the drop, and WC asserts the note itself as well. Measured on
# this world by one direct fire: 9976 emitted with the note at bf0b3f0bf (24 bytes from the
# drop), 9683 after BL-735 cut three restating sentences from the hook.
WC_MARGIN=200
if [ -n "$CKPT" ]; then
  _mkc457() { # _mkc457 <dir> <hookfile> <step:res|unres> <sidecar:yes|no> <nonce|""> <posbytes>
    mkdir -p "$1/_bmad-output" "$1/.claude/skills/ai-dlc/steps" "$1/.claude/hooks" "$1/scripts/ai-dlc"
    cp "$2" "$1/.claude/hooks/ai-dlc-recover.sh"
    _cp_hook_libs "$1"
    cp "$CKPT" "$1/scripts/ai-dlc/gate-checkpoint.sh"; chmod +x "$1/scripts/ai-dlc/gate-checkpoint.sh"
    [ "$3" = res ] && printf '# Implementation\n\nstep body\n' > "$1/.claude/skills/ai-dlc/steps/implementation.md"
    {
      printf '# Pipeline Snapshot\n\n## Pipeline Position\n- **Current step file:** `implementation.md`\n'
      [ "$6" -gt 0 ] && awk -v n="$6" 'BEGIN { s = ""; while (length(s) < n) s = s "- position detail line, recorded at the last gate\n"; printf "%s", substr(s, 1, n) }'
      printf '\n## Sprint Context\nsprint_id: 300\n'
    } > "$1/_bmad-output/pipeline-snapshot.md"
    [ "$4" = yes ] && printf '# precompact sidecar\nbranch: main\n' > "$1/_bmad-output/pipeline-snapshot.precompact.md"
    [ -n "$5" ] && gck --root "$1" --nonce "$5" open >/dev/null 2>&1
    return 0
  }
  # _fire457 <dir> [reserve] -> "<emitted-len> <injected_bytes> <degraded> <sidecar-note:0|1> <excerpt:0|1> <gate-section:0|1>"
  _fire457() {
    if [ -n "${2:-}" ]; then
      printf '{"source":"compact","session_id":"fixture"}' \
        | AI_DLC_HOOK_EXCERPT_RESERVE="$2" CLAUDE_PROJECT_DIR="$1" rec_f "$1/.claude/hooks/ai-dlc-recover.sh" > "$1/out.json" 2>/dev/null
    else
      printf '{"source":"compact","session_id":"fixture"}' \
        | CLAUDE_PROJECT_DIR="$1" rec_f "$1/.claude/hooks/ai-dlc-recover.sh" > "$1/out.json" 2>/dev/null
    fi
    python3 -c 'import sys,json
try: c = json.load(open(sys.argv[1]))["hookSpecificOutput"]["additionalContext"]
except Exception: c = None
if c is None: print("none"); sys.exit(0)
open(sys.argv[2], "w").write(c)
print(len(c), int("Mechanical state captured immediately before this compaction" in c),
      int("## Pipeline Position (excerpt" in c), int("RESUME it, do not restart it" in c))' \
      "$1/out.json" "$1/out.ctx" > "$1/out.py"
    _p="$(cat "$1/out.py")"
    _i="$(sed -n 's/^injected_bytes=//p' "$1/_bmad-output/.recover-fired" 2>/dev/null)"
    _d="$(sed -n 's/^degraded=//p' "$1/_bmad-output/.recover-fired" 2>/dev/null)"
    set -- $_p
    printf '%s %s %s %s %s %s\n' "${1:-none}" "${_i:-none}" "${_d:-none}" "${2:-x}" "${3:-x}" "${4:-x}"
  }
  # The wrap's overhead as the fixture sees it: one marker line, read from a real fire below.
  B457_WRAP_PROBE=""
  _mkc457 "$WORK/b457-probe" "$HOOK" res no "" 0
  _fire457 "$WORK/b457-probe" >/dev/null
  B457_WRAP_PROBE="$(sed -n '1p' "$WORK/b457-probe/out.ctx" 2>/dev/null)x"
  case "$B457_WRAP_PROBE" in
    '[AI-DLC-HOOK-PROVENANCE'*) ok "BL-457 probe: the recover hook's emission opens with the provenance marker (${#B457_WRAP_PROBE} chars with its newline)" ;;
    *) bad "FIXTURE BROKEN: BL-457 probe -- the recover hook's emission carries no provenance marker line, so the wrap band below is unmeasurable" ;;
  esac

  # THE WORLDS. Each world is built and fired ONCE per hook file (tag) and its result kept in
  # $WORK/b457-<tag>/<world>.res; every arm that reads a world reads that record. The sweep is
  # unresolvable step file + sidecar + a real nonce growing across the cliff; each step adds 24
  # emitted bytes (the nonce is named twice), and S1 needs worlds at/over 10000, which after the
  # note drops start near n=276 on the shipped hook (9683 + 2n - 225 >= 10000), so 336 reaches the
  # wrap band with five worlds in it. B457_SWEEP_DENSE is the full sweep and the SHIPPED hook is
  # scored on it on every push (the live evidence is never narrowed). It is also scored on the
  # four-world subset B457_SWEEP, so subset and dense must agree. The subset's worlds: 168 the first world past the note drop (under the cliff, note gone), 264 the last
  # world under the cliff (in [9500,10000) and above the 9950 trim bound), 276 and 324 the wrap band.
  B457_SWEEP_DENSE=""; _sn=0
  while [ "$_sn" -le 336 ]; do B457_SWEEP_DENSE="$B457_SWEEP_DENSE $_sn"; _sn=$((_sn + 12)); done
  B457_SWEEP="168 264 276 324"
  b457_world() { # b457_world <hookfile> <tag> <world:swN|low|wc|rb> -> the world's _fire457 vector
    local H="$1" D="$WORK/b457-$2" W="$3" r n
    if [ -f "$D/$W.res" ]; then cat "$D/$W.res"; return 0; fi
    case "$W" in
      sw*) n="${W#sw}"
           _mkc457 "$D/$W" "$H" unres yes "" 0
           mkdir -p "$D/$W/_bmad-output/.gate-checkpoint"
           printf '%s\n' "implementation-20261006T120000Z$(printf '%*s' "$n" '' | tr ' ' x)" > "$D/$W/_bmad-output/.gate-checkpoint/OPEN"
           r="$(_fire457 "$D/$W")" ;;
      low) _mkc457 "$D/low" "$H" res no "" 0; r="$(_fire457 "$D/low")" ;;
      wc)  _mkc457 "$D/wc" "$H" unres yes "implementation-20261006T120000Z" 0; r="$(_fire457 "$D/wc")" ;;
      rb)  _mkc457 "$D/rb" "$H" res no "" 1200; r="$(_fire457 "$D/rb" 50)" ;;
    esac
    printf '%s\n' "$r" > "$D/$W.res"; printf '%s\n' "$r"
  }
  # b457_sweep <hookfile> <tag> "<n list>" -> "s0 s1 s3" over those worlds (cached per list)
  b457_sweep() {
    local H="$1" T="$2" L="$3" s0=1 s1=1 s3=1 hi=0 band=0 dropped=0 under=0 n r key W low
    key="$WORK/b457-$T/sweep-$(printf '%s' "$L" | tr -c '0-9' '_').vec"
    mkdir -p "$WORK/b457-$T"
    if [ -f "$key" ]; then cat "$key"; return 0; fi
    W=$(( ${#B457_WRAP_PROBE} ))
    for n in $L; do
      r="$(b457_world "$H" "$T" "sw$n")"; set -- $r
      if [ "$1" = none ] || [ "$6" != 1 ]; then s0=0; s1=0; s3=0
      else
        [ "$2" = "$1" ] || s1=0
        if [ "$1" -ge 10000 ]; then
          hi=$((hi + 1)); [ "$3" = yes ] || s1=0
          [ "$1" -lt $((10000 + W)) ] && band=$((band + 1))
          [ "$4" = 1 ] && s0=0
        else
          [ "$4" = 0 ] && dropped=$((dropped + 1))
          if [ "$1" -ge 9500 ]; then under=$((under + 1)); [ "$3" = no ] || s3=0; fi
        fi
      fi
    done
    [ "$hi" -gt 0 ] && [ "$band" -gt 0 ] || s1=0
    [ "$dropped" -gt 0 ] || s0=0
    [ "$under" -gt 0 ] || s3=0
    # S3 stands down when S2's world says yes, because then S2 owns the case.
    low="$(b457_world "$H" "$T" low)"; set -- $low
    [ "$1" != none ] && [ "$1" -lt 9500 ] && [ "$3" = no ] || s3=1
    printf '%s %s %s\n' "$s0" "$s1" "$s3" | tee "$key"
  }
  # b457_arm <hookfile> <tag> <arm> <sweep list> -> 1 when the arm holds, 0 when it is broken
  b457_arm() {
    local H="$1" T="$2" A="$3" L="$4" r st lines mark
    case "$A" in
      S0) set -- $(b457_sweep "$H" "$T" "$L"); echo "$1" ;;
      S1) set -- $(b457_sweep "$H" "$T" "$L"); echo "$2" ;;
      S3) set -- $(b457_sweep "$H" "$T" "$L"); echo "$3" ;;
      S2) r="$(b457_world "$H" "$T" low)"; set -- $r
          if [ "$1" != none ] && [ "$1" -lt 9500 ] && [ "$3" = no ]; then echo 1; else echo 0; fi ;;
      NC) b457_world "$H" "$T" low >/dev/null
          st="$WORK/b457-$T/low/_bmad-output/.ai-dlc-context-nonce"
          lines="$(grep -c . "$st" 2>/dev/null)" || lines=0
          mark="$(sed -n '1s/.* nonce=\([0-9a-f]*\) .*/\1/p' "$WORK/b457-$T/low/out.ctx" 2>/dev/null)"
          if [ "$lines" = 1 ] && [ -n "$mark" ] && [ "$mark" = "$(awk '{print $NF}' "$st")" ]; then echo 1; else echo 0; fi ;;
      WC) r="$(b457_world "$H" "$T" wc)"; set -- $r
          # $4 is the sidecar-note flag in _fire457's field order (len injected degraded NOTE excerpt gate).
          local wc=1
          [ "$1" != none ] && [ "$6" = 1 ] && [ "$4" = 1 ] && [ "$1" -lt $((10000 - WC_MARGIN)) ] || wc=0
          echo "$wc" ;;
      RB) r="$(b457_world "$H" "$T" rb)"; set -- $r
          if [ "$1" != none ] && [ "$5" = 1 ] && [ "$1" -gt 9500 ] && [ "$1" -lt 9950 ]; then echo 1; else echo 0; fi ;;
    esac
  }

  # The shipped hook: seven arms, each one ok line. Scored on the dense sweep AND the subset on
  # every push (same tag, so the subset's worlds are the dense run's cached records).
  for _arm in S0 S1 S2 S3 WC RB NC; do
    _vs="$(b457_arm "$HOOK" fix "$_arm" "$B457_SWEEP")"
    _vd="$(b457_arm "$HOOK" fix "$_arm" "$B457_SWEEP_DENSE")"
    if [ "$_vd" = 1 ] && [ "$_vs" = 1 ]; then
      case "$_arm" in
        S0) ok "BL-457 S0: no world at/over the cliff still carries the droppable sidecar note, and the note IS dropped in a world it would have pushed over" ;;
        S1) ok "BL-457 S1: every swept world at/over 10000 EMITTED records degraded=yes, worlds land inside the wrap band, and injected_bytes equals the emitted length in every world" ;;
        S2) ok "BL-457 S2: a world under every bound records degraded=no" ;;
        S3) ok "BL-457 S3: worlds between the excerpt bound (9500) and the cliff record degraded=no -- the threshold is the cliff, not the trim bound" ;;
        WC) ok "BL-457 WC: the worst real gate-in-flight case (31-char implementation-<UTC> nonce, sidecar, unresolvable step file) keeps the sidecar note and emits under $((10000 - WC_MARGIN)) (WC_MARGIN=${WC_MARGIN})" ;;
        RB) ok "BL-457 RB: with AI_DLC_HOOK_EXCERPT_RESERVE=50 the hook received it (emitted > 9500) and the fitted excerpt stays under 9950 EMITTED" ;;
        NC) ok "BL-457 NC: one fire mints ONE provenance nonce and the emitted marker carries it -- the wrap is measured without a second mint" ;;
      esac
    else
      bad "BL-457 arm ${_arm} FAILED on the shipped hook (subset=${_vs}, dense=${_vd}; see $WORK/b457-fix)"
    fi
  done
  _PC_N=1
  if ( grep -qF 'round state' "$WORK/b457-fix/wc/out.ctx" ); then ok "WC note: the worst-case emission's sidecar note names the round state"
  else bad "WC note: the worst-case emission does not name the sidecar's round state"; fi

  # WT: THE TIMED-DECISION SECTION UNDER THE CLIFF (BL-972). The WC world (gate in flight, step file unresolved, sidecar) with
  # n open timed entries, and with x characters padded onto the nonce to spend the headroom. What must hold: under the cliff in every
  # world, and the section never gone. The order it gives way in: the list to its count line, then the sidecar note.
  #   two   2 entries: listed, note kept        many  5 entries: count line, note kept
  #   tight 2 entries, x=24: count line, note kept        last  2 entries, x=84: count line, note dropped
  if ! grep -qF 'TIMED_LIST=' "$HOOK"; then
    skip "WT timed-decision budget arms" "the recovery hook lists no timed decisions; this fixture ships one pull ahead of its subject"
  else
    wt_world() { # wt_world <name> <entries> <x> -> "<under the cliff:0|1> <degraded> <note:0|1> <gate:0|1> <listed> <count line>"
      local d="$WORK/wt-$1" i r; _mkc457 "$d" "$HOOK" unres yes "" 0
      mkdir -p "$d/docs/escalations" "$d/_bmad-output/.gate-checkpoint"
      printf '%s\n' "implementation-20261006T120000Z$(printf '%*s' "$3" '' | tr ' ' x)" > "$d/_bmad-output/.gate-checkpoint/OPEN"
      for ((i = 1; i <= $2; i++)); do
        printf '## [2026-10-06T12:00:00Z] Entry\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, x\n**Veto window:** open \342\200\224 DP-300-1%s\n**Proceeds at:** 2026-10-06T12:35:00Z\n\n' "$i"
      done > "$d/docs/escalations/pending.md"
      r="$(_fire457 "$d")"; set -- $r "$2"
      i="$(grep -cE '^- DP-300-1[0-9] \*\*Proceeds at:\*\* 2026-10-06T12:35:00Z$' "$d/out.ctx")" || i=0
      r="$(sed -n 's/ open timed decisions: read docs\/escalations\/pending\.md$/ open/p' "$d/out.ctx")"
      printf '%s %s %s %s %s %s\n' "$([ "$1" != none ] && [ "$1" -lt 10000 ] && echo 1 || echo 0)" "$3" "$4" "$6" "$i" "${r:-none}"
    }
    _wt=""
    wt_is() { _wg="$(wt_world "$1" "$2" "$3")"; [ "$_wg" = "$4" ] || _wt="$_wt $1=[$_wg]-not-[$4]"; }
    wt_is two 2 0 '1 no 1 1 2 none'
    wt_is many 5 0 '1 no 1 1 0 5 open'
    wt_is tight 2 24 '1 no 1 1 0 2 open'
    wt_is last 2 84 '1 no 0 1 0 2 open'
    # The position names two step files, with none, two and five open entries; `names` has five position files of 60
    # characters. No mandate names a path here, so its two sentences are asserted in every world, with both candidates.
    wa_world() { # wa_world <name> <entries> [long] -> "<under the cliff> <gate> <first mandate> <second mandate> <says how many> <listed> <count line>"
      local d="$WORK/wa-$1" i r t m f s; _mkc457 "$d" "$HOOK" res yes "implementation-20261006T120000Z" 0
      m="$(printf 'research-requirements.md\ndeep-codebase-analysis.md\n')"
      [ -z "${3:-}" ] || m="$(for i in 1 2 3 4 5; do printf 's%056d.md\n' "$i"; done)"
      { printf '# Pipeline Snapshot\n\n## Pipeline Position\n'; while IFS= read -r t; do printf -- '- current_step_file: %s\n' "$t"; done <<<"$m"
        printf '\n## Sprint Context\nsprint_id: 300\n'; } > "$d/_bmad-output/pipeline-snapshot.md"
      mkdir -p "$d/docs/escalations"
      for ((i = 1; i <= $2; i++)); do
        printf '## [2026-10-06T12:00:00Z] Entry\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, x\n**Veto window:** open \342\200\224 DP-300-1%s\n**Proceeds at:** 2026-10-06T12:35:00Z\n\n' "$i"
      done > "$d/docs/escalations/pending.md"
      r="$(_fire457 "$d")"; set -- $r; t="$(tr '\n' ' ' < "$d/out.ctx")"
      i="$(grep -c '^- DP-300-1[0-9] ' "$d/out.ctx")" || i=0
      r="$(sed -n 's/ open timed decisions: read docs\/escalations\/pending\.md$/ open/p' "$d/out.ctx")"
      f="$(grep -cF 'Your FIRST tool call MUST be `Read _bmad-output/pipeline-snapshot.md` in full' <<<"$t")" || f=0
      s="$(grep -cF 'SECOND tool call MUST be `Read <that path>` in full' <<<"$t")" || s=0
      printf '%s %s %s %s %s %s %s\n' "$([ "$1" != none ] && [ "$1" -lt 10000 ] && echo 1 || echo 0)" "$6" \
        "$f" "$s" "$(sed -n 's/.*Position names \([0-9]*\) DIFFERENT step files.*/\1/p' <<<"$t")" "$i" "${r:-none}"
    }
    _wa=""
    wa_is() { _wg="$(wa_world "$1" "$2" "${4:-}")"; [ "$_wg" = "$3" ] || _wa="$_wa $1=[$_wg $(sed -n 's/^injected_bytes=//p' "$WORK/wa-$1/_bmad-output/.recover-fired") chars]-not-[$3]"; }
    wa_is none 0 '1 1 1 1 2 0 none'
    wa_is two 2 '1 1 1 1 2 0 2 open'
    wa_is many 5 '1 1 1 1 2 0 5 open'
    wa_is names 5 '1 1 1 1 5 0 5 open' long
    if [ -z "$_wa" ]; then ok "WA: with a gate in flight and a position naming two step files (or five long ones), the block is under the cliff and keeps both mandates, the resume section and the timed section, with no, two and five open timed decisions"
    else bad "WA: the ambiguous-position block with a gate in flight:$_wa"; fi
    if [ -z "$_wt" ]; then ok "WT: with a gate in flight and the step file unresolved, two open timed decisions are listed beside the sidecar note, five become the count line, and as the headroom goes the list shortens to its count line before the note is dropped -- under the cliff each time, the section never absent"
    else bad "WT: the timed-decision section is not held under the cliff in its stated order:$_wt"; fi
  fi
else
  skip "BL-457 cliff arms" "gate-checkpoint.sh is not present in this tree"
fi

# ============================================================================
# PC. THE PRE-COMPACTION HOOK'S ROUND BLOCK. One world, copied per state of look.sh: absent (today's sidecar, the
# baseline every other state is compared with), the real one, one that answers only ABSENT rows, one that fails after a
# good row, and one that never returns; and a sprint-status.sh that never returns. The hook runs as a program from the
# world's .claude/hooks/. NO ARM READS A CLOCK: every world has its own `sleep` on PATH. In the worlds that must finish it
# never returns, so no bound of the hook can expire however slow the box is (/bin/sh, which starts no counted bash: a
# sleeper may be ended before its first command); in the two that hang it returns when the hung
# program has said it is running. EVERY PROCESS THE HOOK STARTS holds descriptor 9, so the $( ) in pc_fire returns when
# they are all gone, and a stub that outlived the hook is released by the lines written to `never` and prints LEFT.
# KNOWN LIMIT: a real hang of look.sh in the `real` world hangs the fixture, since no arm reads a clock.
# ============================================================================
PRE="$_HOOKDIR/ai-dlc-precompact.sh"; _pcs="$ROOT/core/scripts"; [ -f "$_pcs/look.sh" ] || _pcs="$ROOT/scripts/ai-dlc"
_pcsc="$ROOT/core/schemas"; [ -d "$_pcsc" ] || _pcsc="$ROOT/.claude/schemas"
if [ -f "$PRE" ] && grep -qF 'round_block() {' "$PRE" && grep -qF 'lk_round_dir() {' "$_pcs/look.sh" 2>/dev/null; then
  echo "HERMETIC-CONSUMED core/hooks/ai-dlc-precompact.sh"
  _PC_N=$((_PC_N + 6))
  PB="$WORK/pc/base"; PBS="_bmad-output/planning-artifacts/s7/shards"
  mkdir -p "$PB/.claude/hooks" "$PB/.claude/skills/ai-dlc" "$PB/scripts/ai-dlc" "$PB/docs/escalations" "$PB/$PBS/demo-p1" "$PB/$PBS/demo-repair-p1" \
    "$PB/$PBS/demo-p2" "$PB/_bmad-output/planning-artifacts/s7/rounds/r1" "$PB/_bmad-output/implementation-artifacts" && mkdir -p "$PB/.claude/schemas" \
    && cp "$_pcs/sprint-status.sh" "$PB/scripts/ai-dlc/" && cp "$_pcsc/sprint-status.json" "$PB/.claude/schemas/" && cp "$PRE" "$PB/.claude/hooks/" && cp "$(dirname "$GATEFILE")/../escalations.md" "$PB/.claude/skills/ai-dlc/" \
    || { echo "FIXTURE ERROR: cannot build $PB" >&2; exit 2; }
  printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step_file: implementation.md\n' > "$PB/_bmad-output/pipeline-snapshot.md"
  printf 'sprint: 7\nstatus: in-progress\n' > "$PB/_bmad-output/implementation-artifacts/sprint-status.yaml"
  printf '### F-1 — MAJOR\n- disposition: repaired\n\nrepair-complete: x\n' > "$PB/$PBS/demo-repair-p1/1.md"
  printf 'the beat over %s/demo-repair-p1/1.md\n' "$PBS" > "$PB/_bmad-output/planning-artifacts/s7/rounds/r1/join.cmd"
  printf '# Pending\n\n## [ESC-ZERO] [lead] - 2026-01-01T00:00:00Z\n**Status:** DECIDED_AUTONOMOUSLY\n\n## [ESC-ONE] [lead] - 2026-01-02T00:00:00Z\n**Status:** OPERATOR_DECISION\n\n## [ESC-TWO] [lead] - 2026-01-03T00:00:00Z\n**Status:** RESOLVED\n' > "$PB/docs/escalations/pending.md"
  # An open entry whose header runs past the 200-byte cut in two- and three-byte characters (8 bytes a group: the cut falls
  # inside one), and one inline id, of no known status, on two lines.
  { printf '\n## [ESC-LONG] [lead] - 2026-01-04T00:00:00Z x'; printf 'é—あ%.0s' 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30
    printf '\n**Status:** DECIDED_AUTONOMOUSLY\n\n**[ESC-IN]** Status: NOSUCH once.\n\n**[ESC-IN]** Status: NOSUCH again.\n'; } >> "$PB/docs/escalations/pending.md"
  mkfifo "$WORK/pc/never" && mkdir -p "$WORK/pc/quiet.bin" || { echo "FIXTURE ERROR: cannot build the sleep stub" >&2; exit 2; }
  printf '#!/bin/sh\nread -r _ < "%s"; echo LEFT >&9\n' "$WORK/pc/never" > "$WORK/pc/quiet.bin/sleep"; chmod +x "$WORK/pc/quiet.bin/sleep"
  pc_hang() { # pc_hang <world> <script>: that program prints a directory row, says it is running and never returns
    mkfifo "$1.up" && mkdir -p "$1.bin" || { echo "FIXTURE ERROR: cannot build $1" >&2; exit 2; }
    printf '#!/bin/bash\necho "$4/ seats=1 marked=1 kind=repair"; echo ran > "%s.ran"; printf "1\\n2\\n3\\n4\\n" > "%s.up"; read -r _ < "%s"; echo LEFT >&9\n' "$1" "$1" "$WORK/pc/never" > "$1/scripts/ai-dlc/$2"
    printf '#!/bin/sh\nread -r _ < "%s.up"\n' "$1" > "$1.bin/sleep"; chmod +x "$1.bin/sleep"
  }
  pc_fire() { # pc_fire <world> <sleep dir> -> <world>.side (captured_at blanked), .out, .rc, and .left (stubs and temp files that outlived it)
    # demo-repair-p1 is the newest directory and neither first nor last by name.
    touch -t 202601010000 "$1/$PBS/demo-p1"; touch -t 202601020000 "$1/$PBS/demo-p2"; touch -t 202601030000 "$1/$PBS/demo-repair-p1"
    mkdir -p "$1.tmp"
    _left="$( {
      [ ! -p "$1.up" ] || exec 7<> "$1.up"   # held open, so a second sleeper finds its line however late it comes
      printf '{"trigger":"auto","session_id":"fixture"}' | PATH="$2:$PATH" TMPDIR="$1.tmp" CLAUDE_PROJECT_DIR="$1" FXCELL="hk-pre-pc.${1##*/}-1" \
        bash "$1/.claude/hooks/ai-dlc-precompact.sh" > "$1.out" 2>/dev/null; echo "$?" > "$1.rc"
      exec 8<> "$WORK/pc/never"; printf '%s\n' 1 2 3 4 5 6 7 8 >&8
    } 9>&1 )"
    printf '%s%s' "$_left" "$(ls -A "$1.tmp")" > "$1.left"
    sed 's/^- captured_at: .*/- captured_at:/' "$1/_bmad-output/pipeline-snapshot.precompact.md" > "$1.side"
  }
  pc_same() { # pc_same <world>: exit 0, the baseline's stdout and the baseline's sidecar, byte for byte, and nothing left behind
    [ "$(cat "$1.rc")" = 0 ] && cmp -s "$1.out" "$PB.out" && cmp -s "$1.side" "$PB.side" && [ ! -s "$1.left" ]
  }
  for _w in real absent fails hang stuck; do cp -R "$PB" "$WORK/pc/$_w" || exit 2; done
  pc_fire "$PB" "$WORK/pc/quiet.bin"
  cp "$_pcs/look.sh" "$_pcs/wait-for-deliverable.sh" "$_pcs/wfd-start-of.sh" "$_pcs/validate-escalation-status-vocabulary.sh" "$WORK/pc/real/scripts/ai-dlc/" || exit 2
  pc_fire "$WORK/pc/real" "$WORK/pc/quiet.bin"
  _pr="$WORK/pc/real.side"; _pn="$(wc -l < "$PB.side" | tr -d ' ')"
  if [ "$(cat "$WORK/pc/real.rc")" = 0 ] && cmp -s "$WORK/pc/real.out" "$PB.out" && grep -q '^An AI/DLC pipeline' "$PB.out" \
     && grep -qxF '# Pre-Compact Sidecar' "$PB.side" && ! grep -q '^## Round state' "$PB.side" && head -n "$_pn" "$_pr" | cmp -s - "$PB.side" \
     && grep -qxF '## Round state' "$_pr" && grep -qxF "shard dir $PBS/demo-repair-p1 (newest by mtime of 3 under $PBS/; next demo-p2)" "$_pr" \
     && grep -qxF "$PBS/demo-repair-p1/ seats=1 marked=1 kind=repair" "$_pr" && grep -qxF "the beat over $PBS/demo-repair-p1/1.md" "$_pr" \
     && [ ! -s "$WORK/pc/real.left" ] \
     && [ "$(awk '/^## Open escalations \(docs\/escalations\/pending.md\)$/ { f = 1 } f && NF && !/ESC-LONG/' "$_pr")" = "$(printf '%s\n' '## Open escalations (docs/escalations/pending.md)' 'OPEN-UNACTED DECIDED_AUTONOMOUSLY 2' \
       'OPEN-UNACTED OPERATOR_DECISION 1' 'OPEN-UNACTED NOSUCH 1' 'OPEN 4 of 5' 'L6-8 OPERATOR_DECISION ## [ESC-ONE] [lead] - 2026-01-02T00:00:00Z' 'L3-5 DECIDED_AUTONOMOUSLY ## [ESC-ZERO] [lead] - 2026-01-01T00:00:00Z' \
       '1 entry(ies) with no status, or one outside the vocabulary (every entry: scripts/ai-dlc/validate-escalation-status-vocabulary.sh --open-entries docs/escalations/pending.md)')" ]; then
    ok "PC with a round: today's sidecar, then the newest shard directory's own row, its beat command, then the open escalations counted and listed, the operator's first, with nothing left running; and the summarizer's instructions unchanged; with no look.sh, today's sidecar alone"
  else bad "PC with a round: rc=$(cat "$WORK/pc/real.rc") left=[$(cat "$WORK/pc/real.left")] baseline=[$(cat "$PB.side")] sidecar=[$(cat "$_pr")]"; fi
  # python3 is the decoder: strict UTF-8 over the whole sidecar, then the long row, a prefix of its entry and
  # short of 200 bytes, which it is only when the cut fell inside a character.
  _pu="$(python3 -c '
import sys
side = open(sys.argv[1], "rb").read().decode("utf-8").split("\n")
head = [l for l in open(sys.argv[2], encoding="utf-8").read().split("\n") if "[ESC-LONG]" in l][0]
row = [l for l in side if "[ESC-LONG]" in l]
text = row[0].split(" ", 2)[2] if len(row) == 1 else ""
print("whole" if len(text) > 60 and len(row[0].encode()) in range(196, 200) and text != head and head.startswith(text) else "bad: %r" % row)
' "$WORK/pc/real/_bmad-output/pipeline-snapshot.precompact.md" "$WORK/pc/real/docs/escalations/pending.md" 2>&1 | tail -n 1)"
  if [ "$_pu" = whole ]; then ok "PC with a header longer than a row in two- and three-byte characters: the row is there, cut, and the sidecar decodes as UTF-8"
  else bad "PC long header: [$_pu]"; fi
  printf '#!/bin/bash\necho "ABSENT shard dir x"; echo "look: 1 rows, 1 unresolved"; echo ran > "%s"; exit 0\n' "$WORK/pc/absent.ran" > "$WORK/pc/absent/scripts/ai-dlc/look.sh"
  pc_fire "$WORK/pc/absent" "$WORK/pc/quiet.bin"
  if [ -s "$WORK/pc/absent.ran" ] && pc_same "$WORK/pc/absent"; then ok "PC with a look.sh that exits 0 on ABSENT rows alone: the sidecar is byte-identical to the one without look.sh"
  else bad "PC absent rows: rc=$(cat "$WORK/pc/absent.rc") sidecar=[$(cat "$WORK/pc/absent.side")]"; fi
  printf '#!/bin/bash\necho "$4/ seats=1 marked=1 kind=repair"; echo ran > "%s"; exit 1\n' "$WORK/pc/fails.ran" > "$WORK/pc/fails/scripts/ai-dlc/look.sh"
  pc_fire "$WORK/pc/fails" "$WORK/pc/quiet.bin"
  if [ -s "$WORK/pc/fails.ran" ] && pc_same "$WORK/pc/fails"; then ok "PC with a look.sh that fails after its directory row: the sidecar is byte-identical to the one without look.sh"
  else bad "PC failing look.sh: rc=$(cat "$WORK/pc/fails.rc") sidecar=[$(cat "$WORK/pc/fails.side")]"; fi
  for _w in "hang look.sh" "stuck sprint-status.sh"; do
    _ph="$WORK/pc/${_w%% *}"
    if [ "${_w%% *}" = stuck ]; then cp "$_pcs/look.sh" "$_ph/scripts/ai-dlc/" || exit 2; fi
    pc_hang "$_ph" "${_w#* }"; pc_fire "$_ph" "$_ph.bin"
    if [ -s "$_ph.ran" ] && pc_same "$_ph"; then ok "PC with a ${_w#* } that never returns: the hook ends it at its bound and exits, nothing is left running or on disk, and the sidecar is byte-identical to the one without look.sh"
    else bad "PC hung ${_w#* }: ran=[$(cat "$_ph.ran" 2>/dev/null)] rc=$(cat "$_ph.rc") left=[$(cat "$_ph.left")] sidecar=[$(cat "$_ph.side")]"; fi
  done
else
  skip "the pre-compaction round block" "ai-dlc-precompact.sh or look.sh predates it in this tree"
fi

# ============================================================================
# THE CLI CELLS (cells.decl): each subject run as a PROGRAM once per distinct CLI outcome, exit 0 and the exit-2
# refusal, each compared with the in-process call on the same input: stdout, stderr and exit, byte for byte. Every
# input is read-only (a plan, a `done` with no LEFT, an `open` refused before any write), so both twins read one
# world. Each cell also asserts its own exit code and a line of output, so two runs that both printed nothing cannot
# read as equivalent.
# ============================================================================
EQ="$WORK/eq"; mkdir -p "$EQ" || { echo "FIXTURE ERROR: mkdir eq" >&2; exit 2; }
eqv() { # eqv <cell-id> <file> <in-process fn> [args...] -> $EQ/<id>.{ip,cl}.{out,err,rc}; 0 when all three agree
  local id="$1" f="$2" fn="$3"; shift 3
  "$fn" "$@" > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  FXCELL="$id" bash "$f" "$@" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc"
}
eq_twin() { printf 'in-process rc=%s out=[%s] err=[%s] / program rc=%s out=[%s] err=[%s]' "$(cat "$EQ/$1.ip.rc")" \
  "$(head -1 "$EQ/$1.ip.out")" "$(head -1 "$EQ/$1.ip.err")" "$(cat "$EQ/$1.cl.rc")" "$(head -1 "$EQ/$1.cl.out")" "$(head -1 "$EQ/$1.cl.err")"; }
_GR_EQ=0
if [ -n "$SLICE" ]; then
  _GR_EQ=$((_GR_EQ + 2))
  if eqv cli-slice-plan "$SLICE" gsl --type planning --file "$GATEFILE" --format plan && [ "$(cat "$EQ/cli-slice-plan.cl.rc")" = 0 ] \
     && [ "$(head -1 "$EQ/cli-slice-plan.cl.out" | cut -f1)" = 1 ] && grep -q '^gate-slice: planning gate' "$EQ/cli-slice-plan.cl.err"; then
    ok "cli-slice-plan: the program emits the planning plan from line 1 and its summary line, exit 0, exactly as the in-process call does"
  else bad "cli-slice-plan: the program and the in-process call differ, or the outcome is not exit 0 with a plan ($(eq_twin cli-slice-plan))"; fi
  if eqv cli-slice-refuse "$SLICE" gsl --type qqq-unknown --file "$GATEFILE" --format plan && [ "$(cat "$EQ/cli-slice-refuse.cl.rc")" = 2 ] \
     && [ -s "$EQ/cli-slice-refuse.cl.err" ] && [ ! -s "$EQ/cli-slice-refuse.cl.out" ]; then
    ok "cli-slice-refuse: the program refuses an unknown gate type on stderr with no plan, exit 2, exactly as the in-process call does"
  else bad "cli-slice-refuse: the program and the in-process call differ, or the outcome is not exit 2 on stderr alone ($(eq_twin cli-slice-refuse))"; fi
fi
if [ -n "$CKPT" ]; then
  _GR_EQ=$((_GR_EQ + 2))
  _qroot="$WORK/ckpt-eq"; mkdir -p "$_qroot/_bmad-output"; _qn="story-20261113T010000Z"
  gck --root "$_qroot" --nonce "$_qn" open >/dev/null 2>&1
  gck --root "$_qroot" --nonce "$_qn" record 1 PASS >/dev/null 2>&1
  gck --root "$_qroot" --nonce "$_qn" record 2 SKIP >/dev/null 2>&1
  if eqv cli-ckpt-done "$CKPT" gck --root "$_qroot" --nonce "$_qn" done && [ "$(cat "$EQ/cli-ckpt-done.cl.rc")" = 0 ] \
     && [ "$(cat "$EQ/cli-ckpt-done.cl.out")" = "1,2" ]; then
    ok "cli-ckpt-done: the program answers 'done' with the settled ids (1,2), exit 0, exactly as the in-process call does"
  else bad "cli-ckpt-done: the program and the in-process call differ, or the outcome is not exit 0 printing 1,2 ($(eq_twin cli-ckpt-done))"; fi
  if eqv cli-ckpt-refuse "$CKPT" gck --root "$_qroot" --nonce "story-2026-11-13T010000Z" open && [ "$(cat "$EQ/cli-ckpt-refuse.cl.rc")" = 2 ] \
     && grep -q 'refusing to open non-canonical nonce' "$EQ/cli-ckpt-refuse.cl.err" && [ "$(gck --root "$_qroot" current 2>/dev/null)" = "$_qn" ]; then
    ok "cli-ckpt-refuse: the program refuses a non-canonical open on stderr, exit 2, exactly as the in-process call does, and the open gate is unchanged"
  else bad "cli-ckpt-refuse: the program and the in-process call differ, or the outcome is not the exit-2 refusal ($(eq_twin cli-ckpt-refuse))"; fi
fi
if [ -z "$_G3_SKIP" ]; then
  # The hook writes, so each twin runs on its own copy of T0; both copies carry one provenance nonce, which the hook reuses.
  # Its exit is 0 on every path, so its two outcomes are the printed note (the leave) and silence (handoff.md, armed).
  _GR_EQ=$((_GR_EQ + 2))
  _hqi="$WORK/hed-eq-ip"; _hqc="$WORK/hed-eq-cl"
  for _d in "$_hqi" "$_hqc"; do
    cp -R "$_g3_T0" "$_d" && printf '2026-11-13T00:00:00Z 0123456789abcdef\n' > "$_d/_bmad-output/.ai-dlc-context-nonce" \
      || { echo "FIXTURE ERROR: cannot build $_d" >&2; exit 2; }
  done
  hq_st() { # hq_st <dir> -> OPEN/LEFT/STEP as g3_st reads them, and H when .handoff-in-progress stands
    printf '%s' "$(g3_st "$1" "")"; [ ! -f "$1/_bmad-output/.handoff-in-progress" ] || printf H
  }
  heqv() { # heqv <cell-id> <step> -> 0 when the program and the in-process call agree on stdout, stderr, exit and the state left
    g3_pl "$_hqi" "$2" S | CLAUDE_PROJECT_DIR="$_hqi" hed_f "$_hqi/.claude/hooks/ai-dlc-handoff-entry.sh" > "$EQ/$1.ip.out" 2> "$EQ/$1.ip.err"; echo "$?" > "$EQ/$1.ip.rc"
    g3_pl "$_hqc" "$2" S | CLAUDE_PROJECT_DIR="$_hqc" FXCELL="$1" bash "$_hqc/.claude/hooks/ai-dlc-handoff-entry.sh" > "$EQ/$1.cl.out" 2> "$EQ/$1.cl.err"; echo "$?" > "$EQ/$1.cl.rc"
    cmp -s "$EQ/$1.ip.out" "$EQ/$1.cl.out" && cmp -s "$EQ/$1.ip.err" "$EQ/$1.cl.err" && cmp -s "$EQ/$1.ip.rc" "$EQ/$1.cl.rc" \
      && [ "$(hq_st "$_hqi")" = "$(hq_st "$_hqc")" ]
  }
  if heqv cli-hed-quiet handoff && [ "$(cat "$EQ/cli-hed-quiet.cl.rc")" = 0 ] && [ ! -s "$EQ/cli-hed-quiet.cl.out" ] \
     && [ "$(hq_st "$_hqc")" = "OyLnJ0Screate-story.SH" ]; then
    ok "cli-hed-quiet: the program prints nothing on a whole Read of handoff.md, keeps N open and arms .handoff-in-progress, exit 0, exactly as the in-process call does"
  else bad "cli-hed-quiet: the program and the in-process call differ, or the outcome is not a silent arm [$(hq_st "$_hqi") / $(hq_st "$_hqc")] ($(eq_twin cli-hed-quiet))"; fi
  if heqv cli-hed-note dev-story && [ "$(cat "$EQ/cli-hed-note.cl.rc")" = 0 ] && grep -qF "$_g3N" "$EQ/cli-hed-note.cl.out" \
     && grep -q 'nonce=0123456789abcdef' "$EQ/cli-hed-note.cl.out" && [ "$(hq_st "$_hqc")" = "OnLyJ0Sdev-story.SH" ]; then
    ok "cli-hed-note: the program closes N on a whole Read of dev-story, writes LEFT and prints the one note, exit 0, exactly as the in-process call does"
  else bad "cli-hed-note: the program and the in-process call differ, or the outcome is not the close and its note [$(hq_st "$_hqi") / $(hq_st "$_hqc")] ($(eq_twin cli-hed-note))"; fi
fi

# THE RECOVER AND RECOVER-GATE CELLS. Both hooks exit 0 with an empty stderr on every path driven here, so their outcomes
# differ in stdout and in the files left. Each side of a pair runs on a fresh `cp -Rp` of one template, at the SAME path one
# after the other, so a path or a file time in the output or the state is the same on both sides and is compared as it is.
# What a run mints is masked: the UTC second, the credit file's `<pid>.<random>` suffix, the provenance store's value and,
# for the recover hook alone, which mints one per SessionStart, the marker's nonce, and that only where it equals the
# nonce the same side stored: a marker carrying any other value stays in the output and the pair differs.
HKW="$EQ/hk-world"
hk_st() { # hk_st <dir> -> every file under _bmad-output, name and content, with what a run mints masked
  ( cd "$1/_bmad-output" && find . -type f | LC_ALL=C sort | while IFS= read -r _hf; do printf '== %s\n' "$_hf"; cat "$_hf"; done ) \
    | sed -E -e 's/[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z/<utc>/g' -e 's/^(<utc>) [0-9a-f]{8,}$/\1 <nonce>/' \
          -e 's/^(== .*\/\.recover-credit\.[a-z]+)\.[0-9]+\.[0-9]+$/\1.<run>/'
}
hk_side() { # hk_side <cell-id> <template> <rec|rgt> <ip|cl>: payload $EQ/<id>.in -> $EQ/<id>.<side>.{out,err,rc,st}
  local o="$EQ/$1.$4"
  cp -Rp "$2" "$HKW" || { echo "FIXTURE ERROR: cannot build $HKW" >&2; exit 2; }
  case "$3.$4" in
    rec.ip) cat "$EQ/$1.in" | CLAUDE_PROJECT_DIR="$HKW" rec_f "$HKW/.claude/hooks/ai-dlc-recover.sh" > "$o.out" 2> "$o.err"; echo "$?" > "$o.rc" ;;
    rec.cl) cat "$EQ/$1.in" | CLAUDE_PROJECT_DIR="$HKW" FXCELL="$1" bash "$HKW/.claude/hooks/ai-dlc-recover.sh" > "$o.out" 2> "$o.err"; echo "$?" > "$o.rc" ;;
    rgt.ip) cat "$EQ/$1.in" | CLAUDE_PROJECT_DIR="$HKW" rgt_f "$HKW/.claude/hooks/ai-dlc-recover-gate.sh" > "$o.out" 2> "$o.err"; echo "$?" > "$o.rc" ;;
    rgt.cl) cat "$EQ/$1.in" | CLAUDE_PROJECT_DIR="$HKW" FXCELL="$1" bash "$HKW/.claude/hooks/ai-dlc-recover-gate.sh" > "$o.out" 2> "$o.err"; echo "$?" > "$o.rc" ;;
  esac
  [ "$3" != rec ] || { sed "s/ nonce=$(awk 'END { print $NF }' "$HKW/_bmad-output/.ai-dlc-context-nonce" 2>/dev/null) / nonce=<nonce> /" "$o.out" > "$o.out.n" && mv "$o.out.n" "$o.out"; }
  hk_st "$HKW" > "$o.st"
  mv "$HKW" "$o.world" || { echo "FIXTURE ERROR: cannot set $HKW aside" >&2; exit 2; }
}
hk_eqv() { # hk_eqv <cell-id> <template> <rec|rgt> -> 0 when both sides agree on stdout, stderr, exit 0 and the state left
  local x
  hk_side "$1" "$2" "$3" ip; hk_side "$1" "$2" "$3" cl
  for x in out err rc st; do cmp -s "$EQ/$1.ip.$x" "$EQ/$1.cl.$x" || return 1; done
  [ "$(cat "$EQ/$1.cl.rc")" = 0 ] && [ ! -s "$EQ/$1.cl.err" ] && [ -s "$EQ/$1.cl.st" ]
}
hk_has() { # hk_has <cell-id> <out|st> <fixed string>... -> 0 when BOTH sides' file holds every string
  local f="$1" x="$2" t; shift 2
  for t in "$@"; do grep -qF -- "$t" "$EQ/$f.ip.$x" && grep -qF -- "$t" "$EQ/$f.cl.$x" || return 1; done
}
if [ -n "$CKPT" ]; then
  # Arm G's world, not yet recovered: a planning gate open with one PASS on record.
  _GR_EQ=$((_GR_EQ + 2))
  _hkr="$EQ/tmpl-rec"; _mkconsumer "$_hkr"
  gck --root "$_hkr" --nonce "$_gnonce" open >/dev/null 2>&1
  gck --root "$_hkr" --nonce "$_gnonce" record 1 PASS >/dev/null 2>&1
  printf '{"source":"compact","session_id":"fixture"}' > "$EQ/cli-rec-context.in"
  printf '{"source":"startup","session_id":"fixture"}' > "$EQ/cli-rec-silent.in"
  if hk_eqv cli-rec-context "$_hkr" rec && hk_has cli-rec-context out '"hookEventName": "SessionStart"' ' nonce=<nonce> ' "$_gnonce" gate-slice.sh \
     && hk_has cli-rec-context st '== ./.recover-fired' 'session_id=fixture' 'degraded=no'; then
    ok "cli-rec-context: the program emits the recovery context naming the open gate and writes .recover-fired, exit 0, exactly as the in-process call does"
  else bad "cli-rec-context: the program and the in-process call differ, or the outcome is not the recovery context ($(eq_twin cli-rec-context))"; fi
  # Silence alone is also what a hook that does nothing gives, so this cell needs the context the SAME world gave above.
  if hk_eqv cli-rec-silent "$_hkr" rec && [ ! -s "$EQ/cli-rec-silent.cl.out" ] && ! grep -qF .recover-fired "$EQ/cli-rec-silent.cl.st" \
     && hk_has cli-rec-silent st "$_gnonce" && hk_has cli-rec-context out "$_gnonce"; then
    ok "cli-rec-silent: on the world the compact source recovers, a startup source gets nothing and no .recover-fired, exit 0, from the program exactly as from the in-process call"
  else bad "cli-rec-silent: the program and the in-process call differ, or a startup source was not silent on a world a compact one recovers ($(eq_twin cli-rec-silent))"; fi
fi
if [ -z "$_G3_SKIP" ]; then
  # rewrite runs on T0 with the protected-set library beside the hook; silent and deny on the same world once the recover
  # hook has armed it. All three write or print something, so none can pass on a hook that does nothing.
  _GR_EQ=$((_GR_EQ + 3))
  _hkg="$EQ/tmpl-rgt"; _hka="$EQ/tmpl-rgt-armed"
  cp -R "$_g3_T0" "$_hkg" && cp "$_HOOKDIR/ai-dlc-protected-set.sh" "$_hkg/.claude/hooks/" && cp -Rp "$_hkg" "$_hka" \
    || { echo "FIXTURE ERROR: cannot build $_hkg" >&2; exit 2; }
  _g3_sd=""; g3_fire "$_hka" >/dev/null
  hk_rd() { printf '{"session_id":"S","hook_event_name":"PreToolUse","tool_name":"Read","tool_input":{"file_path":"%s"%s}}' "$1" "${2:-}"; }
  hk_rd "$HKW/_bmad-output/pipeline-snapshot.md" ',"offset":1,"limit":2000' > "$EQ/cli-rgt-silent.in"
  hk_rd "$HKW/.claude/skills/ai-dlc/steps/dev-story.md" > "$EQ/cli-rgt-rewrite.in"
  printf '{"session_id":"S","hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"ls"}}' > "$EQ/cli-rgt-deny.in"
  if hk_eqv cli-rgt-silent "$_hka" rgt && [ ! -s "$EQ/cli-rgt-silent.cl.out" ] && hk_has cli-rgt-silent st '== ./.recover-credit.snap.<run>'; then
    ok "cli-rgt-silent: the program allows the mandated snapshot Read without a word and records its credit, exit 0, exactly as the in-process call does"
  else bad "cli-rgt-silent: the program and the in-process call differ, or the outcome is not a silent credit ($(eq_twin cli-rgt-silent))"; fi
  if hk_eqv cli-rgt-rewrite "$_hkg" rgt && hk_has cli-rgt-rewrite out '"updatedInput"' '"offset":1' "$HKW/.claude/skills/ai-dlc/steps/dev-story.md" \
     && hk_has cli-rgt-rewrite st '== ./.read-intent/S__lead__'; then
    ok "cli-rgt-rewrite: the program gives a whole Read of a step file offset 1 through updatedInput and records the intent, exit 0, exactly as the in-process call does"
  else bad "cli-rgt-rewrite: the program and the in-process call differ, or the outcome is not the updatedInput rewrite ($(eq_twin cli-rgt-rewrite))"; fi
  if hk_eqv cli-rgt-deny "$_hka" rgt && hk_has cli-rgt-deny out '"permissionDecision": "deny"' _bmad-output/pipeline-snapshot.md; then
    ok "cli-rgt-deny: the program denies a Bash call before the mandated Reads and names the snapshot, exit 0, exactly as the in-process call does"
  else bad "cli-rgt-deny: the program and the in-process call differ, or the outcome is not the deny ($(eq_twin cli-rgt-deny))"; fi
fi

# 41, plus the gate-left assertion (G2), the 30 gate-leave assertions (G3) and the cli cells when their subjects are
# present and the arms ran.
EXPECTED_ASSERTIONS=$((41 + ${_GL_N:-0} + ${_G3_N:-0} + _GR_EQ + ${_PC_N:-0}))
echo
if [ $((oks + fails)) -lt "$EXPECTED_ASSERTIONS" ]; then
  bad "only $((oks + fails)) assertion(s) ran, below the ${EXPECTED_ASSERTIONS}-assertion floor -- an arm silently failed to fire rather than to pass"
fi
report_end gate-resume
