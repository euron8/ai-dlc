#!/usr/bin/env bash
# fork-profile.sh -- count the external commands one run of a shell script actually spawns,
# and attribute them to source lines and to invariant arms.
#
# WHY THIS EXISTS. scripts/validate-enforcement-map.sh states its own cost in a comment above
# `in_lines`: "One run of it forks 1582 external commands -- 643 of them `grep`". Nothing read
# that sentence. Re-measured with this instrument the number is an order of magnitude larger,
# and the suite runs that script well over a hundred times per full push, so its fork count is
# a large fraction of everything the fixture suite computes. A number a file states about
# itself and no program checks is a number that decays silently and reads identically to a
# fresh one. This is the reader; the budget it feeds lives beside the comment that decayed.
#
# WHY DYNAMIC AND NOT STATIC. The subject embeds awk programs and python heredocs carrying
# their own `for`/`while` keywords, so a shell-shaped static parser mis-nests it; and a static
# token count under-reports runtime invocations by an order of magnitude, because the
# multipliers are corpus-derived loop trip counts that only exist at run time.
#
# WHY `@N@` AND NOT `BASH_XTRACEFD`. BASH_XTRACEFD arrived in bash 4.1 and this box has 3.2
# (`/bin/bash --version`). So xtrace and the subject's own stderr share fd 2 and cannot be
# separated by fd. They are separated by SHAPE instead: `PS4='+@${LINENO}@ '` makes every
# trace line start with a run of `+` (bash repeats PS4's first character once per subshell
# depth), then `@`, the source line, `@`, a space. The subject's own `err()` output is
# `FAIL: ...` and cannot match that.
#
# THE KNOWN UNDERCOUNT, STATED SO NOBODY RE-DERIVES IT. Each `$( )` costs a subshell fork
# PLUS the traced inner command, and only the inner one is visible in the trace; a bare
# `( ... )` subshell is likewise invisible. It is a constant-shape bias -- it does not affect
# the RANKING of lines or arms, and it cancels in a like-for-like comparison, which is all the
# budget gate ever asks. Do not chase it.
#
# Usage: fork-profile.sh [--target <script>] [--section total|by-line|by-arm|all]
#                        [--stable] [--dump <dir>] [--probe-only]
#        --stable   accepted and ignored. It once re-profiled until a total repeated; one reading
#                   is now exact, and MARKERS beside TRACELINES is the check (see THE CORPUS).
# Exit:  0 = profiled, 1 = a self-probe failed, 2 = usage or environment.
# fp_main is the whole command-line body: sourcing this file defines it and returns at the guard below; running it calls it.
fp_main() {
set -uo pipefail

TARGET=""
SECTION=all
DUMP=""
USAGE="usage: $(basename "${BASH_SOURCE[0]}") [--target <script>] [--section total|by-line|by-arm|all] [--stable] [--dump <dir>] [--probe-only]"
while [ "$#" -gt 0 ]; do
  case "$1" in
    --target)  TARGET="${2:-}"; shift 2 || exit 2 ;;
    --section) SECTION="${2:-}"; shift 2 || exit 2 ;;
    --dump)    DUMP="${2:-}"; shift 2 || exit 2 ;;
    --stable)  shift ;;
    --probe-only) SECTION=probe-only; shift ;;
    *) echo "$USAGE" >&2; exit 2 ;;
  esac
done
case "$SECTION" in total|by-line|by-arm|all|probe-only) : ;; *)
  echo "fork-profile: unknown --section '$SECTION'" >&2; exit 2 ;;
esac

# ROOT BY WALKING UP FOR A MARKER, never by counting `..` hops, so this answers identically
# from the repo root, from a subdirectory, and from a sandbox that copied it.
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
while [ ! -f "$ROOT/VERSION" ] && [ "$ROOT" != "/" ]; do ROOT="$(dirname "$ROOT")"; done
if [ ! -f "$ROOT/VERSION" ]; then
  echo "fork-profile: no VERSION marker above $(dirname "${BASH_SOURCE[0]}") -- cannot locate the repo root." >&2
  exit 2
fi
[ -n "$TARGET" ] || TARGET="$ROOT/scripts/validate-enforcement-map.sh"
[ -f "$TARGET" ] || { echo "fork-profile: no such target: $TARGET" >&2; exit 2; }

RENDERER="$ROOT/scripts/render-invariant-index.sh"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

# ---------------------------------------------------------------------------------------
# THE CLASSIFIER. Token 1 after the marker, against three sets:
#   * bash builtins and keywords, derived with `compgen -b` / `compgen -k` -- never a hand
#     list, because a hand list of builtins is one more thing that goes stale;
#   * the target script's OWN function names, derived from the target;
#   * everything else = one fork.
# So `in_lines`, `in_body` and `i87_readable` -- the fork-free helpers the subject added for
# exactly this reason -- score zero, which is the whole point of measuring rather than
# counting call sites.
#
# AN ASSIGNMENT-SHAPED TOKEN 1 ENDS THE LINE AT ZERO, and that is a measurement rather than a
# convenience. On bash 3.2 an assignment NEVER shares a traced line with the command it
# prefixes: `a=1 b=2` traces as two lines, `LC_ALL=C /usr/bin/true` traces as `LC_ALL=C` then
# `/usr/bin/true`, and `x=$(cmd)` traces the inner command at depth+1 and then `x=<value>`.
# So there is nothing after an assignment to look at -- and looking anyway is WRONG, because
# `c="hello world"` traces as `c='hello world'` and whitespace-splitting makes `world'` the
# second field. Counting token 1 blindly instead would score every assignment as a fork.
#
# WHAT COUNTS AS ASSIGNMENT-SHAPED is `is_assign` below: a NAME, optionally one subscript whose
# brackets BALANCE at any depth, then `=` or `+=`. Both halves were once missing, and each cost
# phantom forks on the real subject. A subscript class that refused any `]` inside the brackets
# scored `a[${#a[@]}]=x` -- the idiomatic array append -- as an external command, once per
# append; and an `=`-only tail scored every `a+=(x)` and `s+=1` the same way. Measured on
# validate-enforcement-map.sh: 72 of 3210 forks were those two shapes, 47 from one `+=` append
# loop and 25 from one `[${#a[@]}]` append loop. The assignment probe below carries one line of
# each shape and a near-miss that must still count, so a regression in either half fails the
# self-probe rather than inflating the budget.
#
# KNOWN LIMIT: A SUBSCRIPT CONTAINING A SPACE. xtrace prints the subscript as written and does
# not quote it, so `a[$i + 1]=x` arrives as the word `a[$i` and is scored as a fork. Measured:
# no line of the default target has that shape. A subject that adopts it will read high, never
# low -- the error direction a budget ceiling can see.
#
# TOKEN 1 IS UNQUOTED FIRST. bash quotes any traced word containing a metacharacter, so the
# `[` builtin appears as `'['` and would otherwise be scored as an external command -- once
# per loop iteration. That single omission read as 81 forks on a probe built to produce 50.
#
# REDIRECTIONS NEED NO HANDLING: measured, they do not appear in the trace at all. `: > f`
# traces as `:` and `cmd > f` traces as `cmd`. A guard for them would have no subject.
# ---------------------------------------------------------------------------------------
CLASSIFY_AWK='
BEGIN { total = 0; ntrace = 0; maxline = 0; displaced = 0 }
# A NAME, then an optional subscript whose brackets balance, then = or +=. An unbalanced
# subscript walks i past the end of the word, where both tail tests read the empty string.
function is_assign(w,   n, i, d, c) {
  if (!match(w, /^[A-Za-z_][A-Za-z0-9_]*/)) return 0
  n = length(w)
  i = RLENGTH + 1
  if (substr(w, i, 1) == "[") {
    for (d = 0; i <= n; i++) {
      c = substr(w, i, 1)
      if (c == "[") d++
      else if (c == "]") { d--; if (d == 0) break }
    }
    i++
  }
  if (substr(w, i, 1) == "=") return 1
  if (substr(w, i, 2) == "+=") return 1
  return 0
}
NR == FNR { known[$1] = 1; next }
# EVERY MARKER ON A LINE IS A RECORD, NOT ONLY ONE IN FIELD 1. The stages of one pipeline share
# fd 2, and bash writes a long trace line in more than one write, so a sibling stage`s whole
# record can land INSIDE it: `++@7766@ grep -rhoE ... <args>++@7766@ sed ...` on one physical line,
# the rest of the grep line on the next one with no marker. A field-1 reader skips the spliced
# record and reads one fork low. Measured on six profiles of one unchanged tree, two at a time:
# every trace the same byte size and every one carrying 90452 markers, but 90450-90452 of them at
# the START of a line, and totals 3399-3401 tracking that count exactly. Scanned anywhere, all six
# read one total. MARKERS, counted by a second reader in `profile`, is what proves no record was
# skipped.
#
# BUT ONE SPLICE SHAPE BOTH READERS AGREE ON, and it is counted separately rather than assumed
# away. bash writes the marker and each word in separate writes, so a sibling record can land
# BETWEEN the host`s marker and its first word: `++@7@ ++@7@ sed ...` on one line, `grep ...` on the
# next with no marker. Both markers are records, so TRACELINES still equals MARKERS, and the host`s
# command is displaced onto a line nothing reads -- one fork low, silently. Its signature is a
# record with NO command word, which no well-formed record has; DISPLACED counts those, and the
# caller reads any as BROKEN. Measured: 0 bare-marker or marker-then-marker lines in the six
# saved traces, against 59840 marker-then-word lines in one of them.
#
# KNOWN LIMIT: AN ARGUMENT CARRYING `+@<n>@ ` IS READ AS A RECORD. A spliced marker follows any
# byte, so nothing here can tell it from a traced word that happens to spell one. Measured: no
# line of the default target emits that shape (the unspliced trace scores identically under the
# field-1 reader and this one). A subject that adopts it reads high, never low -- the error
# direction a budget ceiling can see.
{
  s = $0
  while (match(s, /\++@[0-9]+@([ \t]|$)/)) {
    ln = substr(s, RSTART, RLENGTH)
    s = substr(s, RSTART + RLENGTH)
    sub(/^\++@/, "", ln)
    sub(/@[ \t]*$/, "", ln)
    ln = ln + 0
    ntrace++
    if (ln > maxline) maxline = ln
    cmd = s
    sub(/^[ \t]+/, "", cmd)
    sub(/\++@[0-9]+@([ \t].*)?$/, "", cmd)
    sub(/[ \t].*$/, "", cmd)
    if (cmd == "") { displaced++; continue }
    sub(/^\$?\047/, "", cmd)
    sub(/\047$/, "", cmd)
    if (is_assign(cmd)) continue
    if (cmd in known) continue
    # KEYED ON (line, command), NOT ON LINE. A pipeline`s stages are separate processes and
    # bash emits their trace lines in whatever order they start, so `grep ... | sort` on one
    # source line writes `grep` and `sort` in a nondeterministic order. Recording one label per
    # line made the COUNTS stable and the LABELS flap -- which is precisely the shape that turns
    # a gate into the flaky thing people push past. One row per pair, and the sort key is total.
    forks[ln SUBSEP cmd]++
    total++
  }
}
END {
  for (k in forks) { split(k, p, SUBSEP); printf "%d %d %s\n", forks[k], p[1], p[2] }
  printf "META %d %d %d %d\n", total, ntrace, maxline, displaced > metafile
}
'

# ---------------------------------------------------------------------------------------
# AMBIGUOUS ATTRIBUTION, MARKED RATHER THAN LEFT FOR A READER TO TAKE. On bash 3.2 the commands
# inside a process substitution `<( ... )` nested in an if/elif/fi chain trace with the LINENO
# of the chain's CLOSING line, not the line the substitution is written on. Measured on a
# seeded script: `done < <(printf ... | tr ...)` on line 8 traced `printf` and `tr` at line 9,
# a bare `fi`. So a by-line row can name a line that cannot fork, and the by-arm table buckets
# it into whichever arm's range holds that closer.
#
# The instrument cannot recover the true line, but it can say when the reported one is not a
# fork site: a line that is nothing but `fi`, `done`, `esac`, `}` or `;;` (after blanks and a
# trailing comment are stripped) executes no command. Every by-line row naming such a line
# carries a fourth field, AMBIGUOUS, in the printed section AND in the `--dump` file, and the
# summary reports how many rows and forks carry it. Before scoping a cut from a marked row,
# find the `<(` whose chain that closer ends -- the fork is written there.
#
# THE MARK IS A FOURTH FIELD so every existing reader, which reads fields 1-3, is unaffected.
# ---------------------------------------------------------------------------------------
AMBIG_AWK='
NR == FNR {
  s = $0
  sub(/[[:blank:]]+#.*$/, "", s)
  gsub(/^[[:blank:]]+|[[:blank:]]+$/, "", s)
  if (s ~ /^(fi|done|esac|\}|;;)$/) closer[FNR] = 1
  next
}
{ if (($2 + 0) in closer) print $0 " AMBIGUOUS"; else print }
'

# `compgen` is a bash builtin and is available non-interactively. Both lists are DERIVED, never
# hand-written, because a hand list of bash builtins is one more thing that silently goes stale.
# THE GUARD AGAINST AN EMPTY LIST IS THE NEGATIVE PROBE, not a count here: with no builtins the
# fork-free probe's `printf`, `case` and `[[` all score as forks and it reports more than 0,
# which is exactly the reading that probe exists to refuse.
known_set() { # <script> -> the names that are NOT a fork, one per line
  { compgen -b; compgen -k; } 2>/dev/null
  # BLANKS-TOLERANT, for the same reason the arm-header grammar is: an indented definition is
  # still a definition, and a reader anchored to column 0 silently scores its calls as forks.
  # `function name()` (awk) and `def name():` (python) inside the embedded programs cannot
  # match, because both put a keyword before the name.
  grep -oE '^[[:blank:]]*[A-Za-z_][A-Za-z0-9_-]*\(\)' "$1" | tr -d '[:blank:]()'
}

profile() { # <script> <outdir> -> outdir/{trace,by-line,meta}; echoes nothing
  local src="$1" out="$2"
  mkdir -p "$out"
  known_set "$src" | LC_ALL=C sort -u > "$out/known"
  # NO PIPE. The exit status of a pipeline's first stage is unavailable in the shell this is
  # driven from, and `grep -q` fed from a pipe answers with the writer's EPIPE. The trace goes
  # to a file and is read from the file.
  PS4='+@${LINENO}@ ' bash -x "$src" >/dev/null 2>"$out/trace"
  echo "$?" > "$out/rc"
  awk -v metafile="$out/meta" "$CLASSIFY_AWK" "$out/known" "$out/trace" \
    | LC_ALL=C sort -k1,1nr -k2,2n -k3,3 > "$out/by-line.raw"
  # A trace file with no META line means awk never reached END -- fail closed rather than
  # letting a missing file read as zero.
  [ -s "$out/meta" ] || { echo "fork-profile: classifier produced no META for $src" >&2; return 2; }
  marker_count "$out/trace" > "$out/markers"
  awk "$AMBIG_AWK" "$src" "$out/by-line.raw" > "$out/by-line" \
    || { echo "fork-profile: the ambiguity marker failed on $src" >&2; return 2; }
  return 0
}

meta_field() { awk -v f="$2" '$1 == "META" { print $(f + 1) }' "$1/meta"; }

# THE SECOND READER. Every `+@<n>@` in the trace, wherever it sits on a line, counted by grep rather
# than by the classifier -- so a record the classifier skipped is a difference between two numbers
# from ONE reading, not a disagreement between two readings that could both miss it the same way.
marker_count() { grep -oE '\++@[0-9]+@' "$1" | wc -l | tr -d ' '; }

# ---------------------------------------------------------------------------------------
# SELF-PROBE, BEFORE THE CORPUS, IN BOTH DIRECTIONS. A profiler reporting "10,400 forks"
# without first proving it can report a number it was told in advance has established that it
# ran, not that it counts. Probe trees are mktemp'd; the target is never mutated.
# ---------------------------------------------------------------------------------------
probe_fail() { echo "fork-profile SELF-PROBE FAILED: $1" >&2; exit 1; }

mkdir -p "$WORK/probe"
# POSITIVE: exactly 50 forks, 30 of them from a loop, so a classifier that reads the source
# statically rather than the trace cannot get the number right. Everything else in the file --
# the `while`, the `[`, the arithmetic assignment, the function call, the here-string, the
# `printf` -- must score zero.
{
  echo 'set -u'
  echo 'helper() { /usr/bin/true; }'   # 1 fork per call, and `helper` itself must score 0
  echo 'i=0'
  echo 'while [ "$i" -lt 30 ]; do /usr/bin/true; i=$((i+1)); done'
  echo 'x="abc"'
  echo 'case "$x" in a*) printf "%s\n" "${x#a}" >/dev/null ;; esac'
  echo 'helper'
  n=0; while [ "$n" -lt 19 ]; do echo '/usr/bin/true'; n=$((n + 1)); done
} > "$WORK/probe/pos.sh"

profile "$WORK/probe/pos.sh" "$WORK/probe/pos" || probe_fail "the positive probe did not profile"
pos_n="$(meta_field "$WORK/probe/pos" 1)"
[ "$pos_n" = "50" ] || probe_fail "the positive probe must report exactly 50 forks (30 in a loop, 1 via a function, 19 straight-line), got '$pos_n'. Either the marker stopped matching or the builtin/function sets are wrong."

# NEGATIVE: a script that forks NOTHING must report exactly 0. Without this direction a
# classifier that matched no trace line at all would look identical to one that discriminates.
{
  echo 'set -u'
  echo 'x="abc-def"'
  echo 'y="${x%%-*}"'
  echo 'case "$y" in abc) z=1 ;; *) z=2 ;; esac'
  echo 'if [[ "$z" -eq 1 ]]; then printf "%s\n" "$y" >/dev/null; fi'
  echo 'for w in 1 2 3; do : ; done'
  echo 'in_lines() { case "$2" in *"$1"*) return 0 ;; esac; return 1; }'
  echo 'in_lines abc "$x" || true'
} > "$WORK/probe/neg.sh"

profile "$WORK/probe/neg.sh" "$WORK/probe/neg" || probe_fail "the negative probe did not profile"
neg_n="$(meta_field "$WORK/probe/neg" 1)"
[ "$neg_n" = "0" ] || probe_fail "the fork-free probe must report exactly 0 forks, got '$neg_n'. Something in the builtin/keyword/function sets is not being recognised: $(head -3 "$WORK/probe/neg/by-line" | tr '\n' ';')"
# The negative probe must still have TRACED. A trace of zero lines also reports 0 forks, and
# that is the reading this direction exists to rule out.
neg_t="$(meta_field "$WORK/probe/neg" 2)"
[ "${neg_t:-0}" -ge 8 ] || probe_fail "the fork-free probe traced only ${neg_t:-0} line(s); 0 forks out of no trace is not evidence of 0 forks."

# ASSIGNMENT: every shape `is_assign` must admit scores 0, and three NEAR-MISSES that really
# fork score exactly one each. It is a SEPARATE probe, not lines added to the positive one, so
# PROBEPOS keeps meaning what it always meant and this reading carries its own expected count.
#
# THE NEAR-MISSES ARE REAL EXECUTABLES NAMED LIKE ASSIGNMENTS. `a[1]x` and `a[1]x=3` are
# symlinks to /usr/bin/true on a probe-local PATH, so bash runs them as commands and traces
# them as command words. `a[1]x=3` carries every property a too-wide classifier would key on --
# a name, balanced brackets, an `=` -- and differs from an assignment only in what follows the
# closing bracket. `grep` reads /dev/null, never stdin, so the probe cannot wait on a caller.
#
# THE SET IS ASSERTED, NOT ONLY THE COUNT. A classifier that dropped a near-miss AND scored one
# assignment would still total 3; the forked commands must be exactly the three near-misses.
mkdir -p "$WORK/probe/bin"
ln -s /usr/bin/true "$WORK/probe/bin/a[1]x"
ln -s /usr/bin/true "$WORK/probe/bin/a[1]x=3"
{
  echo 'PATH="'"$WORK/probe/bin"':$PATH"'
  echo 'a=(); b=(1 2); c=(z)'
  echo 'a[3]=x'
  echo 'a[${#a[@]}]=x'
  echo 'a[${b[${#c[@]}]}]=x'
  echo 'a[1]+=q'
  echo 's=1; s+=2'
  echo 'a+=(r)'
  echo 'grep -c x /dev/null >/dev/null'
  echo 'a[1]x'
  echo 'a[1]x=3'
  echo '[[ -n "$s" ]]'
} > "$WORK/probe/asg.sh"

profile "$WORK/probe/asg.sh" "$WORK/probe/asg" || probe_fail "the assignment probe did not profile"
asg_n="$(meta_field "$WORK/probe/asg" 1)"
asg_t="$(meta_field "$WORK/probe/asg" 2)"
asg_set="$(awk '{ print $3 }' "$WORK/probe/asg/by-line" | LC_ALL=C sort | tr '\n' ' ')"
[ "${asg_t:-0}" -ge 14 ] || probe_fail "the assignment probe traced only ${asg_t:-0} line(s); a classifier scoring 0 assignments out of no trace has shown nothing."
[ "$asg_n" = "3" ] && [ "$asg_set" = "a[1]x a[1]x=3 grep " ] \
  || probe_fail "the assignment probe must score exactly its three near-misses (a[1]x, a[1]x=3, grep) and none of its assignments, got $asg_n fork(s): '$asg_set'. is_assign has stopped admitting a balanced nested subscript or a += tail, or has widened to a word that is not an assignment."

# SPLICE: a trace whose sibling record landed INSIDE a long host line must count both, and the
# two readers must agree on it. It is a hand-built TRACE, not a script under `bash -x`, because a
# splice cannot be forced: it is how the kernel interleaves two writers, which is the point.
#   line 1  host `grep` with a spliced `sed` record in mid-argument -- 2 forks
#   line 2  the host's argument tail, carrying no marker -- 0 records
#   line 3  NEAR-MISS: `@9@` with no `+` run is an argument, not a record -- 1 fork (`cat`), 1 record
#   line 4  DISPLACED: a sibling record between the host's marker and its first word -- 2 records,
#           1 fork (`sed`), 1 displaced
#   line 5  the displaced host's command, carrying no marker -- 0 records
# Expected: 4 forks (cat grep sed sed), 5 records, MARKERS 5, DISPLACED 1. A field-1 reader loses
# line 1's sed; a widened marker scores `bar`; a reader that drops the empty record misses line 4.
mkdir -p "$WORK/probe/spl"
# NEVER EMPTY: with an empty first file `NR == FNR` holds for the trace too, and every record is
# swallowed as a known name -- a probe reading 0 for a reason that is not the classifier.
printf '%s\n' ':' > "$WORK/probe/spl/known"
{
  printf '%s\n' '++@7@ grep -rhoE x /a/very/long/argu++@7@ sed -e s/x/y/'
  printf '%s\n' 'ment/tail /b/c'
  printf '%s\n' '+@8@ cat foo@9@ bar'
  printf '%s\n' '++@6@ ++@6@ sed x'
  printf '%s\n' 'grep y'
} > "$WORK/probe/spl/trace"
awk -v metafile="$WORK/probe/spl/meta" "$CLASSIFY_AWK" "$WORK/probe/spl/known" "$WORK/probe/spl/trace" \
  | awk '{ print $3 }' | LC_ALL=C sort | tr '\n' ' ' > "$WORK/probe/spl/set"
spl_n="$(meta_field "$WORK/probe/spl" 1)"
spl_t="$(meta_field "$WORK/probe/spl" 2)"
spl_m="$(marker_count "$WORK/probe/spl/trace")"
spl_set="$(cat "$WORK/probe/spl/set")"
spl_d="$(meta_field "$WORK/probe/spl" 4)"
[ "$spl_n" = "4" ] && [ "$spl_t" = "5" ] && [ "$spl_m" = "5" ] && [ "$spl_d" = "1" ] && [ "$spl_set" = "cat grep sed sed " ] \
  || probe_fail "the splice probe must score cat, grep, sed and sed (4 forks, 5 records, 1 displaced) with MARKERS 5, got $spl_n fork(s) '$spl_set', $spl_t record(s), ${spl_d:-?} displaced, $spl_m marker(s). A classifier reading only field 1 skips the spliced sed; one reading \`@<n>@\` without its \`+\` run scores the near-miss argument as a record; one that drops a record with no command word cannot report a displaced host."

# EVERY PROBE READING IS REPORTED FROM THE SAME INVOCATION that reports TOTAL, so a caller
# cannot end up asserting a probe from one run against a corpus number from another.
printf 'PROBEPOS %s\n' "$pos_n"
printf 'PROBENEG %s\n' "$neg_n"
printf 'PROBENEGTRACE %s\n' "$neg_t"
printf 'PROBEASG %s\n' "$asg_n"
printf 'PROBESPLICE %s\n' "$spl_n"
if [ "$SECTION" = probe-only ]; then exit 0; fi

# ---------------------------------------------------------------------------------------
# THE CORPUS.
#
# ONE READING, CHECKED INSIDE ITSELF. Readings of one unchanged tree used to disagree by a few
# forks, and the remedy was to re-read until a total repeated. MEASURED, the disagreement was never
# a lost line: six profiles of one tree, two at a time, every trace the same byte size and every one
# carrying 90452 `+@<n>@` markers, while the classifier -- which then read only field 1 -- saw
# 90450-90452 of them, because a pipeline sibling's record lands INSIDE a long host line on the
# shared fd 2. Totals 3399-3401 tracked that count exactly; the by-line rows only in the high
# reading were the spliced stages (I82's `sed`, I93's `tr`). Re-classified offline with every marker
# read, all six give 3401, and the unspliced trace gives the same by-line file under either reader.
#
# So the reading is exact, and a second one buys nothing. What replaces the comparison is stronger:
# MARKERS is a second reader over the SAME trace, and TRACELINES must equal it. Two readings could
# miss the same shape the same way and agree; a record skipped here is a gap between two numbers
# from one file. The caller asserts the equality; this program reports both.
RUN="$WORK/run1"
profile "$TARGET" "$RUN" || exit 2

TOTAL="$(meta_field "$RUN" 1)"
NTRACE="$(meta_field "$RUN" 2)"
MAXLINE="$(meta_field "$RUN" 3)"
RC="$(cat "$RUN/rc")"
NFUNC="$(grep -c . "$RUN/known")"

# The arm join. THE GRAMMAR IS SERVED BY THE RENDERER, never re-grepped here: a column-0
# pattern finds 83 of the header-shaped lines in the subject and the shipped grammar finds 91,
# and the ones it drops are silently merged into the preceding arm's bucket. `--arm-lines`
# runs the renderer's own self-probe and totality assertions before it answers, so a grammar
# that stopped parsing fails closed instead of attributing every fork to the prologue.
LASTARM=0
ARMS="$WORK/arms"
: > "$ARMS"
if [ -x "$RENDERER" ] || [ -f "$RENDERER" ]; then
  if bash "$RENDERER" --arm-lines 2>"$WORK/arms.err" \
       | sed 's/[[:blank:]]*\/[[:blank:]]*/\//g' | tr '\t' ' ' > "$ARMS"; then :; fi
fi
if [ -s "$ARMS" ]; then
  LASTARM="$(awk 'END { print $1 }' "$ARMS")"
fi

emit_by_arm() {
  if [ ! -s "$ARMS" ]; then
    echo "fork-profile: no arm map available (${RENDERER} --arm-lines produced nothing); by-arm suppressed rather than reported as one bucket." >&2
    return 1
  fi
  awk '
    NR == FNR { n++; al[n] = $1 + 0; ids[n] = $2; next }
    {
      c = $1 + 0; ln = $2 + 0; k = 0
      for (i = 1; i <= n; i++) { if (al[i] <= ln) k = i; else break }
      a = (k == 0) ? "<prologue>" : ids[k]
      byarm[a] += c
      if ($4 == "AMBIGUOUS") amb[a] += c
    }
    END {
      # An arm whose count includes forks traced at a bare closer may be holding a NEIGHBOUR
      # arm`s cost; the third column says how many, so the swap is visible rather than silent.
      for (a in byarm) {
        if (amb[a] > 0) printf "%d\t%s\tambiguous=%d\n", byarm[a], a, amb[a]
        else printf "%d\t%s\n", byarm[a], a
      }
    }
  ' "$ARMS" "$RUN/by-line" | LC_ALL=C sort -k1,1nr
}

if [ -n "$DUMP" ]; then
  mkdir -p "$DUMP"
  cp "$RUN/by-line" "$DUMP/by-line"
  cp "$RUN/trace"   "$DUMP/trace"
  cp "$RUN/known"   "$DUMP/known"
fi

printf 'TOTAL %s\n' "$TOTAL"
printf 'EXIT %s\n' "$RC"
printf 'TRACELINES %s\n' "$NTRACE"
printf 'MAXLINE %s\n' "$MAXLINE"
printf 'LASTARM %s\n' "$LASTARM"
printf 'KNOWN %s\n' "$NFUNC"
printf 'MARKERS %s\n' "$(cat "$RUN/markers")"
printf 'DISPLACED %s\n' "$(meta_field "$RUN" 4)"
printf 'TARGET %s\n' "$TARGET"
# rows, then forks, whose reported line is a bare closer -- see AMBIG_AWK.
printf 'AMBIGUOUS %s\n' "$(awk '$4 == "AMBIGUOUS" { r++; f += $1 } END { print r + 0, f + 0 }' "$RUN/by-line")"

# THE BY-LINE SECTION IS A PREVIEW, AND IT SAYS SO ON THE HEADER LINE. `by-arm` below is
# unbounded, so without a count the two sections read as the same run at two granularities
# when only one of them is whole. Measured: the printed 60 rows summed into arm ranges gave
# I82=642 where the untruncated file gives 657 -- byte-identical to the by-arm column -- and the
# 15-fork gap was read as a real misattribution. `--dump <dir>` writes the whole file.
BYLINE_MAX=60
BYLINE_N="$(grep -c . "$RUN/by-line")" || BYLINE_N=0
case "$SECTION" in
  by-line|all)
    if [ "$BYLINE_N" -gt "$BYLINE_MAX" ]; then
      printf -- '--- forks-by-line (TRUNCATED: %s of %s rows shown; --dump <dir> writes all) ---\n' "$BYLINE_MAX" "$BYLINE_N"
    else
      printf -- '--- forks-by-line (all %s rows) ---\n' "$BYLINE_N"
    fi
    awk -v max="$BYLINE_MAX" 'NR <= max' "$RUN/by-line"
    ;;
esac
case "$SECTION" in
  by-arm|all)
    printf -- '--- forks-by-arm ---\n'
    emit_by_arm || true
    ;;
esac
exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
fp_main "$@"
