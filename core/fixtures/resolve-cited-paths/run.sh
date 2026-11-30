#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/preamble.sh"
# resolve-cited-paths -- core/scripts/resolve-cited-paths.sh resolves every path a subject's files cite against the
# repository's tracked file list, so a seat brief can carry the real path in place of a guessed one.
#
# Usage: run.sh        Exit: 0 = every assertion holds, 1 = a regression, 2 = fixture broken.
#
# ONE WORLD, ONE ANSWER. A scratch repository tracks src/app/{execution,config}.py, lib/config.py and
# tests/test_x.py, and ignores .claude/, which holds an on-disk file. Two subject files cite one of each class: a
# path found as cited (with a `:<line>` and a `::<test>` suffix, a tracked directory, an ignored file on disk), a
# bare name and a two-component tail each matching ONE tracked file (SUFFIX), a basename matching two (AMBIGUOUS),
# a path matching nothing (ABSENT), and spans that are not paths (a range, a `<rev>:<path>`, a glob, a placeholder,
# a URL, a dotted identifier, a flag). The expected output is a literal. The discriminating ABSENT and AMBIGUOUS
# rows are not first, and a repeated citation across the two files must print once.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
SUBJ=""
for c in "$HERE/../../scripts/resolve-cited-paths.sh" "$HERE/../../../scripts/ai-dlc/resolve-cited-paths.sh"; do
  [ -f "$c" ] && { SUBJ="$c"; break; }
done
[ -n "$SUBJ" ] || { echo "FIXTURE ERROR: cannot locate resolve-cited-paths.sh in either layout" >&2; exit 2; }
SUBJ="$(cd "$(dirname "$SUBJ")" && pwd)/$(basename "$SUBJ")"
echo "HERMETIC-CONSUMED $SUBJ"
command -v git >/dev/null 2>&1 || { echo "FIXTURE BROKEN: git not on PATH" >&2; exit 2; }

WORK="$(mktemp -d)" || { echo "FIXTURE BROKEN: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd)"
trap 'rm -rf "$WORK"' EXIT

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/report.sh"
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/world.sh"
# A literal-tail path, never `. "$VAR"`: in a fixture opted in by an inproc: row, P1 reads an opaque source as a drive.
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/mutant.sh"

# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT only in the sense that both arrive on one pull: the subject is new with
# this fixture, so there is no pre-wrap shape to SKIP. Both halves of the wrap are required.
grep -qxF 'rcp_main() {' "$SUBJ"; g1=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SUBJ"; g2=$?
[ "$g1" -le 1 ] && [ "$g2" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $SUBJ" >&2; exit 2; }
if [ "$g1$g2" != 00 ]; then
  bad "$SUBJ lacks the in-process wrap (rcp_main line: rc $g1, column-0 source guard: rc $g2)"
  report_end resolve-cited-paths
fi
fx_inproc "$SUBJ"
. "$SUBJ" || { echo "FIXTURE BROKEN: sourcing $SUBJ failed" >&2; exit 2; }
declare -F rcp_main >/dev/null || { echo "FIXTURE BROKEN: sourcing $SUBJ defined no rcp_main" >&2; exit 2; }
# Every in-process call is one fx_inproc pass (the inproc: row counts them).
rcp_ip() {
  fx_inproc "$SUBJ"
  rcp_main "$@"
}

# --- the world ------------------------------------------------------------------------------------------------------
R="$WORK/repo"
world_repo "$R" >/dev/null || { echo "FIXTURE BROKEN: world_repo failed" >&2; exit 2; }
mkdir -p "$R/src/app" "$R/lib" "$R/tests" "$R/.claude/ext/checks" "$R/plan"
printf 'x\n' > "$R/src/app/execution.py"
printf 'x\n' > "$R/src/app/config.py"
printf 'x\n' > "$R/lib/config.py"
printf 'x\n' > "$R/tests/test_x.py"
printf '.claude/\nplan/\n' > "$R/.gitignore"
world_commit "$R" "seed" || { echo "FIXTURE BROKEN: world_commit failed" >&2; exit 2; }
printf 'x\n' > "$R/.claude/ext/checks/domain.md"
[ -d "$R/.git" ] || { echo "FIXTURE BROKEN: $R is not a repository" >&2; exit 2; }
[ "$(cd "$R" && world_git ls-files | grep -c .)" = 5 ] || { echo "FIXTURE BROKEN: the world does not track exactly 5 files" >&2; exit 2; }

cat > "$R/plan/a.md" <<'EOF'
# Subject one
Read `src/app/execution.py:12` and `execution.py`, then `sys.path.insert` and `main..HEAD`.
The base is `abc123:src/x.py`; never `src/*.py`, `<dir>/x.py`, `https://example.com/a/b` or `--out/x`.
See `rebalancer/db.py`, `config.py`, `app/execution.py` and `src/app/`.
EOF
cat > "$R/plan/b.md" <<'EOF'
# Subject two
Also `tests/test_x.py::test_a`, `.claude/ext/checks/domain.md`, `execution.py` again, and `lib/config.py`.
EOF

EXPECT='cited-paths: 2 subject file(s), 9 cited, 5 found, 2 resolved by suffix, 1 ambiguous, 1 absent
SUFFIX execution.py src/app/execution.py
ABSENT rebalancer/db.py
AMBIGUOUS config.py 2
SUFFIX app/execution.py src/app/execution.py'

# --- in process: one call per distinct state ------------------------------------------------------------------------
OUT="$(cd "$R" && rcp_ip plan/a.md plan/b.md 2>"$WORK/pass.err")"; RC=$?
if [ "$RC" -eq 0 ] && [ "$OUT" = "$EXPECT" ] && [ ! -s "$WORK/pass.err" ]; then
  ok "the world resolves to the literal: found rows omitted, SUFFIX, AMBIGUOUS and ABSENT in first-citation order"
else bad "the world's answer differs: rc=$RC out=[$OUT] err=[$(cat "$WORK/pass.err")]"; fi

OUT="$(cd "$R" && rcp_ip plan/a.md plan/missing.md 2>&1)"; RC=$?
case "$OUT" in *"cannot read subject file: plan/missing.md"*) m=1 ;; *) m=0 ;; esac
if [ "$RC" -eq 2 ] && [ "$m" = 1 ]; then ok "an unreadable subject file is refused with exit 2, naming it"
else bad "unreadable subject: rc=$RC out=[$OUT]"; fi

mkdir -p "$WORK/notrepo"; cp "$R/plan/a.md" "$WORK/notrepo/a.md"
OUT="$(cd "$WORK/notrepo" && GIT_CEILING_DIRECTORIES="$WORK" rcp_ip a.md 2>&1)"; RC=$?
case "$OUT" in *"not inside a git work tree"*) m=1 ;; *) m=0 ;; esac
if [ "$RC" -eq 2 ] && [ "$m" = 1 ]; then ok "outside a git work tree it refuses with exit 2 rather than call every path ABSENT"
else bad "outside a work tree: rc=$RC out=[$OUT]"; fi

# --- the cli cells (cells.decl): the subject run as a PROGRAM once per distinct CLI outcome --------------------------
EQ="$WORK/eq"; mkdir -p "$EQ"
eqv() { # <cell-id> <args...> -> $EQ/<id>.{ip,cl}.{out,err,rc}
  local id="$1"; shift
  ( cd "$R" && rcp_ip "$@" ) > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  ( cd "$R" && FXCELL="$id" bash "$SUBJ" "$@" ) > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc"
}
if eqv cli-pass plan/a.md plan/b.md && [ "$(cat "$EQ/cli-pass.cl.rc")" = 0 ] \
   && [ "$(cat "$EQ/cli-pass.cl.out")" = "$EXPECT" ]; then
  ok "cli-pass: the program prints the literal exactly as the in-process call does (stdout, stderr, exit 0)"
else bad "cli-pass: program rc=$(cat "$EQ/cli-pass.cl.rc") out=[$(cat "$EQ/cli-pass.cl.out")] in-process rc=$(cat "$EQ/cli-pass.ip.rc")"; fi
if eqv cli-usage && [ "$(cat "$EQ/cli-usage.cl.rc")" = 2 ] && [ ! -s "$EQ/cli-usage.cl.out" ] \
   && [ "$(cat "$EQ/cli-usage.cl.err")" = "usage: resolve-cited-paths.sh <subject-file> [<subject-file> ...]" ]; then
  ok "cli-usage: no argument is refused with the usage line and exit 2, as the in-process call does"
else bad "cli-usage: program rc=$(cat "$EQ/cli-usage.cl.rc") err=[$(cat "$EQ/cli-usage.cl.err")] in-process rc=$(cat "$EQ/cli-usage.ip.rc")"; fi

# --- show-cites.sh (BL-819 item 10): sourced in process, one call per distinct state --------------------------------
# It sources the SAME file's span rule (rcp_span_scan), so the arms prove the wiring: one world, three findings. F-3 carries a
# resolving span, a quote found once and a cite to an absent file; F-30 comes FIRST as the near-miss for the heading match (F-3 must not
# slice it); F-5 carries an out-of-range span and a quote found twice.
SCS=""
for c in "$HERE/../../scripts/show-cites.sh" "$HERE/../../../scripts/ai-dlc/show-cites.sh"; do
  [ -f "$c" ] && { SCS="$c"; break; }
done
[ -n "$SCS" ] || { echo "FIXTURE ERROR: cannot locate show-cites.sh in either layout" >&2; exit 2; }
SCS="$(cd "$(dirname "$SCS")" && pwd)/$(basename "$SCS")"
echo "HERMETIC-CONSUMED $SCS"
grep -qxF 'sc_main() {' "$SCS"; g1=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SCS"; g2=$?
[ "$g1" -le 1 ] && [ "$g2" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $SCS" >&2; exit 2; }
if [ "$g1$g2" != 00 ]; then
  bad "$SCS lacks the in-process wrap (sc_main line: rc $g1, column-0 source guard: rc $g2)"
  report_end resolve-cited-paths
fi
fx_inproc "$SCS"
. "$SCS" || { echo "FIXTURE BROKEN: sourcing $SCS failed" >&2; exit 2; }
declare -F sc_main >/dev/null || { echo "FIXTURE BROKEN: sourcing $SCS defined no sc_main" >&2; exit 2; }
scs_ip() { fx_inproc "$SCS"; ( sc_main "$@" ); }
SC="$WORK/sc"; mkdir -p "$SC"
for i in 1 2 3 4 5 6 7 8 9 10; do printf 'line %s\n' "$i"; done > "$SC/a.md"
printf 'twice here\nfiller\ntwice here\n' > "$SC/dup.md"
cat > "$SC/f.md" <<'MD'
## Findings
### F-30 — MAJOR — second
See `a.md:9`.
### F-3 — MAJOR — first
stories: 01
See `a.md:4-5` and `gone.md:3`.
quote: a: line 6
### F-5 — MAJOR — third
Past the end: `a.md:9-12`.
quote: dup: twice here
## Probes
Not a finding: `a.md:1`.
MD
SC_EXPECT='CITE a.md:4-5
4: line 4
5: line 5
UNRESOLVED gone.md:3 absent
CITE a.md:6
6: line 6
show-cites: 3 examined, 2 printed, 1 unresolved'
OUT="$(scs_ip "$SC/f.md" --finding F-3 --root "$SC" 2>&1)"; RC=$?
if [ "$RC" -eq 0 ] && [ "$OUT" = "$SC_EXPECT" ]; then
  ok "show-cites F-3: a span and a quote print their numbered lines, the absent file is UNRESOLVED, and the counts read 3 examined, 2 printed, 1 unresolved"
else bad "show-cites F-3: rc=$RC out=[$OUT]"; fi
OUT="$(scs_ip "$SC/f.md" --finding F-30 --root "$SC" 2>&1)"; RC=$?
if [ "$RC" -eq 0 ] && [ "$OUT" = "CITE a.md:9
9: line 9
show-cites: 1 examined, 1 printed, 0 unresolved" ]; then
  ok "show-cites F-30: its own cite prints and F-3's do not (the id match stops at a digit)"
else bad "show-cites F-30: rc=$RC out=[$OUT]"; fi
OUT="$(scs_ip "$SC/f.md" --finding F-5 --root "$SC" 2>&1)"; RC=$?
if [ "$RC" -eq 0 ] && [ "$(grep -c '^UNRESOLVED a.md:9-12 out of range' <<<"$OUT")" = 1 ] \
   && [ "$(grep -c '^UNRESOLVED quote:dup quote found 2 times' <<<"$OUT")" = 1 ] \
   && [ "$(tail -1 <<<"$OUT")" = "show-cites: 2 examined, 0 printed, 2 unresolved" ]; then
  ok "show-cites F-5: an out-of-range span and a quote found twice are each UNRESOLVED with a reason, never skipped"
else bad "show-cites F-5: rc=$RC out=[$OUT]"; fi
OUT="$(scs_ip 2>&1)"; RC=$?
if [ "$RC" -eq 2 ] && grep -qF 'usage: show-cites.sh' <<<"$OUT"; then ok "show-cites with no argument is refused with the usage line and exit 2"
else bad "show-cites usage: rc=$RC out=[$OUT]"; fi

# --- look.sh cites (BL-819 N4): show-cites.sh sourced and run unchanged, --cite for several spans in one call, and a
# cite into a protected file withheld as a Read plan. The same world, given the protected-set library at its root and
# a protected file (docs/escalations/pending.md) the plain show-cites run would print.
LKS=""
for c in "$HERE/../../scripts/look.sh" "$HERE/../../../scripts/ai-dlc/look.sh"; do
  [ -f "$c" ] && { LKS="$c"; break; }
done
[ -n "$LKS" ] || { echo "FIXTURE ERROR: cannot locate look.sh in either layout" >&2; exit 2; }
LKS="$(cd "$(dirname "$LKS")" && pwd)/$(basename "$LKS")"
echo "HERMETIC-CONSUMED $LKS"
PSET=""
for c in "$HERE/../../hooks/ai-dlc-protected-set.sh" "$HERE/../../../.claude/hooks/ai-dlc-protected-set.sh"; do
  [ -f "$c" ] && { PSET="$c"; break; }
done
[ -n "$PSET" ] || { echo "FIXTURE BROKEN: cannot locate ai-dlc-protected-set.sh in either layout" >&2; exit 2; }
grep -qxF 'lk_main() {' "$LKS"; g1=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$LKS"; g2=$?
[ "$g1" -le 1 ] && [ "$g2" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $LKS" >&2; exit 2; }
if [ "$g1$g2" != 00 ]; then
  bad "$LKS lacks the in-process wrap (lk_main line: rc $g1, column-0 source guard: rc $g2)"
  report_end resolve-cited-paths
fi
fx_inproc "$LKS"
. "$LKS" || { echo "FIXTURE BROKEN: sourcing $LKS failed" >&2; exit 2; }
declare -F lk_main >/dev/null || { echo "FIXTURE BROKEN: sourcing $LKS defined no lk_main" >&2; exit 2; }
lkc_ip() { fx_inproc "$LKS"; ( lk_main "$@" ); }
mkdir -p "$SC/.claude/hooks" "$SC/docs/escalations" && cp "$PSET" "$SC/.claude/hooks/ai-dlc-protected-set.sh" \
  && printf 'protected line one\nprotected line two\n' > "$SC/docs/escalations/pending.md" \
  || { echo "FIXTURE BROKEN: cannot seed the protected file" >&2; exit 2; }
OUT="$(lkc_ip --root "$SC" cites "$SC/f.md" --finding F-3 2>&1)"; RC=$?
if [ "$RC" -eq 0 ] && [ "$OUT" = "$SC_EXPECT
look: 7 rows, 1 unresolved" ]; then
  ok "look.sh cites F-3: show-cites.sh's own output, unchanged, then the closing count line"
else bad "look.sh cites F-3: rc=$RC out=[$OUT]"; fi
OUT="$(cd "$WORK" && lkc_ip --root "$SC" cites --cite a.md:4-5,gone.md:3,docs/escalations/pending.md:1-2 2>&1)"; RC=$?
if [ "$RC" -eq 0 ] && [ "$OUT" = "CITE a.md:4-5
4: line 4
5: line 5
UNRESOLVED gone.md:3 absent
UNRESOLVED docs/escalations/pending.md:1-2 protected
PLAN docs/escalations/pending.md offset=1 limit=2
show-cites: 3 examined, 2 printed, 1 unresolved (1 withheld as protected)
look: 7 rows, 2 unresolved" ]; then
  ok "look.sh cites --cite: three spans in one call; the absent file is UNRESOLVED, the protected one is a Read plan and none of its lines print"
else bad "look.sh cites --cite: rc=$RC out=[$OUT]"; fi
# A quote cite into a protected story file: show-cites.sh prints subj/stories/1-2-x.md (found by name under the subject
# dir); in the decoy world an unprotected 1-2-x.md sits at the root's top level. Both worlds withhold the story's line.
for w in qdecoy qctl; do
  mkdir -p "$WORK/$w/.claude/hooks" "$WORK/$w/subj/stories" && cp "$PSET" "$WORK/$w/.claude/hooks/ai-dlc-protected-set.sh" \
    && printf 'story secret line\n' > "$WORK/$w/subj/stories/1-2-x.md" \
    && printf '### F-1 — MAJOR — q\n- quote: 1-2-x: story secret line\n' > "$WORK/$w/f.md" \
    || { echo "FIXTURE BROKEN: cannot seed the $w world" >&2; exit 2; }
done
printf 'story secret line\n' > "$WORK/qdecoy/1-2-x.md" || { echo "FIXTURE BROKEN: cannot seed the decoy" >&2; exit 2; }
Q_EXPECT='UNRESOLVED 1-2-x.md:1 protected
PLAN subj/stories/1-2-x.md offset=1 limit=1
show-cites: 1 examined, 1 printed, 0 unresolved (1 withheld as protected)
look: 3 rows, 1 unresolved'
for w in qdecoy qctl; do
  OUT="$(lkc_ip --root "$WORK/$w" cites "$WORK/$w/f.md" --subject-dir "$WORK/$w/subj" 2>&1)"; RC=$?
  if [ "$RC" -eq 0 ] && [ "$OUT" = "$Q_EXPECT" ]; then
    ok "look.sh cites quote ($w): the stem file show-cites printed is the one checked; the protected story line is withheld"
  else bad "look.sh cites quote ($w): rc=$RC out=[$OUT]"; fi
done

report_end resolve-cited-paths 13
