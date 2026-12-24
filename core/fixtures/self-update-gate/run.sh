#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# Exercise reconcile/self-update-gate.sh.
#
# THE DIFFERENTIAL IS THE WHOLE MECHANISM. `gate-defer`, `gate-broken` and `gate-agree` all exit
# non-zero on the incoming side. A gate reading the incoming exit code alone calls them the same
# thing — and calling a pre-existing failure a "defer" strands the machinery slice for a reason
# unrelated to the pull. Only comparing against the consumer's CURRENT copy separates a new finding
# from an old one, and the mutation below removes exactly that comparison.
#
# The three then split by what the comparison SAYS: 0 -> 1 is a new finding (DEFER), 1 -> 1 is
# agreement and therefore no signal at all (OK, v0.297.0), 1 -> 2 is a real change nobody can
# attribute (UNDECIDED).
#
set -u
# HERMETIC (I10): the gate reads AI_DLC_* tunables (e.g. AI_DLC_GATE_IN_SAFE_STOP in
# gate_record_open), so an operator's exported value would change what every cell measures.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
DIR="$(cd "$(dirname "$0")" && pwd)"
. "$DIR/../lib/hook-drive.sh" || { echo "FIXTURE BROKEN: cannot source lib/hook-drive.sh" >&2; exit 2; }
. "$DIR/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$DIR/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
# sg_hook: prints the physical path of the CONSUMER pre-push hook, or nothing when this tree has none. One candidate per
# layout: in the distribution core/git-hooks/pre-push, never .githooks/pre-push, which there is the distribution's own
# runner; on a consumer the installed .githooks/pre-push.
sg_hook() {
  local h="$DIR/../../../.githooks/pre-push"
  ! fx_dist_layout "$DIR" || h="$DIR/../../git-hooks/pre-push"
  [ ! -f "$h" ] || printf '%s/pre-push\n' "$(cd "$(dirname "$h")" && pwd -P)"
}

GATE=""; LOOKED=""
for cand in \
  "$DIR/../../skills/ai-dlc-update/reconcile/self-update-gate.sh" \
  "$DIR/../../../core/skills/ai-dlc-update/reconcile/self-update-gate.sh" \
  "$DIR/../../../.claude/skills/ai-dlc-update/reconcile/self-update-gate.sh"; do
  LOOKED="$LOOKED  $cand
"
  [ -f "$cand" ] && GATE="$cand" && break
done
[ -n "$GATE" ] || { printf 'FAIL: cannot locate self-update-gate.sh from %s. Looked in:\n%s' "$DIR" "$LOOKED"; exit 1; }
# Reached only once the gate resolved. The gate's own closure is five files of its directory: it
# loads preclassify.sh, which sources consumer-read.sh and lib.sh and reads setup-sites.md. Every
# engine copy below takes that closure by name (sg_copy), never the directory by glob.
# Every shard requires setup-sites.md, which every engine reads.
echo "HERMETIC-CONSUMED $(cd "$(dirname "$GATE")" && pwd -P)/setup-sites.md"
SG_CLOSURE="self-update-gate.sh preclassify.sh consumer-read.sh lib.sh setup-sites.md"
# Checked here, at top level: sg_copy runs inside $( ) in sc_engine and mp_engine, where an exit
# ends only the subshell.
for _sgf in $SG_CLOSURE; do
  [ -f "$(dirname "$GATE")/$_sgf" ] || { echo "FIXTURE BROKEN: $_sgf is not beside the gate in $(dirname "$GATE")" >&2; exit 2; }
done
sg_copy() { # sg_copy <dest dir> <file>... -> copies the named siblings of the gate (each checked above)
  local d="$1" f; shift
  for f in "$@"; do cp "$(dirname "$GATE")/$f" "$d/"; done
}

# ---------------------------------------------------------------------------- shards ----
# THIS FILE IS FOUR SHARDS OF ONE FIXTURE, AND THE SPLIT IS A SCHEDULING BOUNDARY, NOT A SUBJECT
# BOUNDARY. Every section below is a UNIT guarded by `if sg <unit>; then ... fi`; `--group <x>` runs
# the units dealt to shard <x>. The three siblings `self-update-gate-{b,c,d}/run.sh` are one-line
# drivers that `exec bash` this file with their group (the check-24 shape), so the pre-push pool can
# start each on its own and the suite's makespan stops tracking one 4700-line directory. No `--group`
# runs shard 'a', so `bash core/fixtures/self-update-gate/run.sh` is shard a.
#
# THE SEED, THE GATE LOOKUP, THE SAFE-STOP WORLD AND THE HELPERS MORE THAN ONE UNIT CALLS ARE NOT
# UNITS: every shard pays them, because a shard that skipped them would score its cases against a
# harness that never ran. `hu` is two units (hu1, hu2) over ONE set of worlds, built under a compound
# guard that the coverage join deliberately does not read as a unit.
#
# THE COVERAGE JOIN runs in EVERY shard before anything else: the declared units are DERIVED from this
# file's own `if sg <unit>; then` lines, the dealt lists must be disjoint and their union must equal the
# declared set exactly, so no unit can fall out of every shard, and every declared shard must have a
# driver directory. The join proves it can fire first, on a seeded duplicate and a seeded omission.
#   a  base ss sc ac su pp stg  the seed rows and the differential, --safe-stop and its stamp and marker
#                         arms, arm C's carry refusal, arm C, arm D's preclassify, the push-hook layouts, the staging-write refusal
#   b  vr pl hu1 sh       the verdict record, the pre-written miniature, the unchanged-script hook
#                         worlds, the hook shapes the scan must not misread
#   c  pu hu2 gl          the push wrapper (self-update-push.sh), the second half of the hook-world
#                         arms and the real-hook depth probe, the hook's for-list glob syntax route,
#                         the library files behind an unchanged hook-named script
#   d  qw mp hk av        the quoting cells, the failed-producer worlds, the hook-the-push-runs worlds,
#                         the hook's own argv and the remedy
SHARDS="a b c d"
UNITS_a="base ss sc ac su pp stg"
UNITS_b="vr pl hu1 sh"
UNITS_c="pu hu2 gl lb"
UNITS_d="qw mp hk av"
GROUP=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --group)
      GROUP="${2:-}"
      [ -n "$GROUP" ] || { echo "FIXTURE ERROR: --group needs a shard name" >&2; exit 2; }
      shift 2 ;;
    *) echo "FIXTURE ERROR: unknown argument '$1'" >&2; exit 2 ;;
  esac
done
[ -n "$GROUP" ] || GROUP=a
case " $SHARDS " in
  *" $GROUP "*) ;;
  *) echo "FIXTURE ERROR: unknown shard '$GROUP' (known: $SHARDS)" >&2; exit 2 ;;
esac
eval "MINE=\"\${UNITS_$GROUP:-}\""
NAME="self-update-gate"; [ "$GROUP" = a ] || NAME="self-update-gate-$GROUP"
broken() { printf '  FAIL  %s\n' "$1" >&2; echo "$NAME: FIXTURE BROKEN" >&2; exit 2; }
[ -n "$MINE" ] || broken "shard '$GROUP' has no UNITS_$GROUP list; a shard dealt nothing passes everything it never checked"
sg() { case " $MINE " in *" $1 "*) return 0 ;; esac; return 1; }
SELF="$0"
[ -f "$SELF" ] || broken "cannot read $SELF for the coverage join"
partition_ok() { # <declared ids file> <dealt ids file> -> 0 when dealt is disjoint and covers declared exactly
  local dup miss extra
  dup="$(sort "$2" | uniq -d | tr '\n' ' ')"
  miss="$(sort -u "$2" | comm -23 <(sort -u "$1") - | tr '\n' ' ')"
  extra="$(sort -u "$2" | comm -13 <(sort -u "$1") - | tr '\n' ' ')"
  [ -z "$dup$miss$extra" ] && return 0
  echo "dealt twice: {${dup% }} dealt to no shard: {${miss% }} dealt but not declared: {${extra% }}"
  return 1
}
JW="$(mktemp -d "${TMPDIR:-/tmp}/sug-join.XXXXXX")" || broken "mktemp failed"
printf '%s\n' u1 u2 u3 > "$JW/pd"; printf '%s\n' u1 u2 u2 u3 > "$JW/pdup"; printf '%s\n' u1 u3 > "$JW/pmiss"; printf '%s\n' u3 u1 u2 > "$JW/pok"
if partition_ok "$JW/pd" "$JW/pdup" >/dev/null || partition_ok "$JW/pd" "$JW/pmiss" >/dev/null \
   || ! partition_ok "$JW/pd" "$JW/pok" >/dev/null; then
  rm -rf "$JW"; broken "the coverage join's self-probe did not discriminate (duplicate, omission, exact)"
fi
sed -n 's/^[[:space:]]*if sg \([a-z0-9_][a-z0-9_]*\); then$/\1/p' "$SELF" > "$JW/declared"
for _s in $SHARDS; do eval "printf '%s\n' \${UNITS_$_s}" | tr ' ' '\n'; done | grep . > "$JW/dealt"
ndecl="$(grep -c . "$JW/declared")" || ndecl=0
ndupdecl="$(sort "$JW/declared" | uniq -d | grep -c .)" || ndupdecl=0
if [ "$ndecl" -eq 0 ] || [ "$ndupdecl" -ne 0 ]; then
  rm -rf "$JW"; broken "$ndecl unit guards derived from $SELF ($ndupdecl declared twice)"
fi
if ! _why="$(partition_ok "$JW/declared" "$JW/dealt")"; then
  rm -rf "$JW"; broken "the shard partition does not cover the guarded units exactly -- $_why"
fi
for _s in $SHARDS; do
  [ "$_s" = a ] && continue
  _drv="$DIR/../self-update-gate-$_s/run.sh"
  if [ ! -f "$_drv" ] || ! grep -qF -- "--group $_s" "$_drv"; then
    rm -rf "$JW"; broken "shard '$_s' is declared but $_drv does not drive it"
  fi
done
rm -rf "$JW"
echo "  [J0] coverage join: $ndecl units derived from the sg guards, dealt disjointly across {$SHARDS}, union exact; this shard runs {$MINE}"

# The seed's exit status is its only failure signal and a process substitution discards it, so a
# failed seed used to arrive as four empty variables and `rm -rf "$(dirname "")"` in the trap below.
# Capture it, and check the four fields and the mktemp prefix BEFORE that trap is armed.
# SG_SEED overrides the seed path for the seed-fails arm; unset, it is the shipped seed.
seed_out="$(bash "${SG_SEED:-$DIR/seed.sh}")" || { echo "FIXTURE BROKEN: seed exited $?" >&2; exit 2; }
read -r DIST BASE THEIRS CONS <<< "$seed_out"
for _f in DIST BASE THEIRS CONS; do
  [ -n "${!_f}" ] || { echo "FIXTURE BROKEN: seed printed no value for $_f" >&2; exit 2; }
done
case "$DIST" in
  "${TMPDIR:-/tmp}"/self-update-gate-fx-*/dist) [ -d "$DIST" ] || { echo "FIXTURE BROKEN: seed's DIST is not a directory: $DIST" >&2; exit 2; } ;;
  *) echo "FIXTURE BROKEN: seed's DIST is not under ${TMPDIR:-/tmp}/self-update-gate-fx-*: $DIST" >&2; exit 2 ;;
esac
trap 'rm -rf "$(dirname "$DIST")"' EXIT
# Every assertion site reports through lib/report.sh's ok or bad, exactly once, so oks + fails is the number of
# assertion sites that ran; a column-aligned label is formatted with printf -v first.
echo "self-update-gate fixture"
echo "MODE: PUSH"
echo
# BL-827: a seed that exits 1 must read FIXTURE BROKEN: seed exited and exit 2, and not fall
# through to assertions on four empty variables. It drives THIS fixture whole, with SG_SEED pointing at
# a failing seed, so the run reaches the seed check past the real J0 join and the real sibling files;
# a copied run.sh alone would die at J0 before the seed was read and pass for the wrong reason. The
# control is a seed that exits 0 and prints junk: the same harness must then NOT print "seed exited",
# so the text is the failing status and not something the harness always emits.
if [ "$GROUP" = a ] && [ -z "${SG_SEED:-}" ]; then
  _sm="$(mktemp -d "${TMPDIR:-/tmp}/bl827-seed-XXXXXX")"
  printf '#!/bin/sh\nexit 1\n' > "$_sm/fail.sh"
  printf '#!/bin/sh\necho garbage\n' > "$_sm/junk.sh"
  _smo="$(SG_SEED="$_sm/fail.sh" bash "$DIR/run.sh" --group a 2>&1)"; _smr=$?
  _sco="$(SG_SEED="$_sm/junk.sh" bash "$DIR/run.sh" --group a 2>&1)"; _scr=$?
  rm -rf "$_sm"
  if [ "$_smr" = 2 ] && grep -qF 'FIXTURE BROKEN: seed exited' <<< "$_smo"; then
    printf -v _m '%-22s a seed that exits 1 reads FIXTURE BROKEN: seed exited, exit 2' "seed-fails"; ok "$_m"
  else
    printf -v _m '%-22s rc=%s want 2 and the text FIXTURE BROKEN: seed exited' "seed-fails" "$_smr"; bad "$_m"
  fi
  if [ "$_scr" = 2 ] && grep -qF 'FIXTURE BROKEN' <<< "$_sco" && ! grep -qF 'seed exited' <<< "$_sco"; then
    printf -v _m '%-22s a seed that exits 0 with junk reads BROKEN without seed exited (the harness discriminates)' "seed-fails-ctl"; ok "$_m"
  else
    printf -v _m '%-22s rc=%s want 2, FIXTURE BROKEN and no seed exited' "seed-fails-ctl" "$_scr"; bad "$_m"
  fi
fi

SS="$(dirname "$DIST")/ss"; rm -rf "$SS"
mkdir -p "$SS/dist/core/skills/ai-dlc/steps" "$SS/cons/.claude/skills/ai-dlc/steps" "$SS/dist/core/rules"
gvv() { printf '# gate\n'; for a in "$@"; do printf '<!-- CHECK_LOADED: %s -->\n' "$a"; done; }
gvv 1 2 > "$SS/cons/.claude/skills/ai-dlc/steps/gate-validation.md"
# The consumer's hook is the authority on what can block ITS push, and its ABSENCE is
# UNDECIDED, not OK — correctly, since a gate that cannot see the hook cannot say what the
# self-update would install. Without this the whole section ran on UNDECIDED and two arms
# passed for a reason unrelated to what they assert; the precondition arms below exist
# because that is exactly what happened.
mkdir -p "$SS/cons/.githooks"
printf '#!/usr/bin/env bash\n# invokes no scripts/ai-dlc/ validator, so the gating set is empty\nexit 0\n' > "$SS/cons/.githooks/pre-push"
git -C "$SS/dist" init -q
printf '1.0.0\n' > "$SS/dist/VERSION"; gvv 1 2 > "$SS/dist/core/skills/ai-dlc/steps/gate-validation.md"
# A MACHINERY PATH AT BASE, AND IT IS A PRECONDITION RATHER THAN DECORATION. Arm C resolves its
# population by `eval`ing `machinery_paths()` out of preclassify.sh, and reports
# SELF-UPDATE-UNDECIDED when that set comes back EMPTY -- correctly, since a membership test over
# an empty set rejects every path and its silence is byte-identical to a clean pull. A dist tree
# holding only VERSION and a rulebook file resolves to nothing, so without this file every arm
# below runs against an UNDECIDED verdict it never asked for.
#
# NO CARRY ROW CAN BE BUILT IN THIS WORLD, and every arm reading the carry state relies on that.
# ss.md is never touched again, so it enters no base..theirs diff. The machinery r1 and r3 DO
# change (ss-r1.md, ss-r3.md, so the walk has something to keep) is ADDED upstream and absent on
# the consumer, which preclassify buckets UPSTREAM-ONLY-ADD -- a pure apply carrying no
# `->CLASSIFY` marker. A CARRY row needs consumer state on a path the range changes, and this
# consumer holds no copy of any machinery path at all.
printf 'ss machinery\n' > "$SS/dist/core/rules/ss.md"
git -C "$SS/dist" add -A >/dev/null 2>&1; git -C "$SS/dist" -c user.email=f@x -c user.name=f commit -qm base >/dev/null 2>&1
SS_BASE="$(git -C "$SS/dist" rev-parse HEAD)"
# r1 — a release that moves VERSION and nothing the consumer's rulebook is joined against, and
# that LANDS MACHINERY: the walk keeps only a candidate whose slice changes a machinery path, so a
# VERSION-only r1 is no longer a safe stop (the ss-nomach world below owns that case). The path is
# NEW upstream and absent on the consumer, so preclassify buckets it UPSTREAM-ONLY-ADD -- a pure
# apply, no `->CLASSIFY` marker, no CARRY row. Touching ss.md instead would not do: the consumer
# holds no copy of it, so a modification reads as upstream-modified/consumer-deleted, which IS a
# CARRY row and would move every arm that reads the carry state.
printf '1.1.0\n' > "$SS/dist/VERSION"; printf 'ss r1 machinery\n' > "$SS/dist/core/rules/ss-r1.md"
git -C "$SS/dist" add -A >/dev/null 2>&1; git -C "$SS/dist" -c user.email=f@x -c user.name=f commit -qm r1 >/dev/null 2>&1
SS_R1="$(git -C "$SS/dist" rev-parse HEAD)"
# r2 — a release that declares a check anchor the consumer's rulebook does not carry (ARM R1).
printf '1.2.0\n' > "$SS/dist/VERSION"; gvv 1 2 3 > "$SS/dist/core/skills/ai-dlc/steps/gate-validation.md"
git -C "$SS/dist" add -A >/dev/null 2>&1; git -C "$SS/dist" -c user.email=f@x -c user.name=f commit -qm r2 >/dev/null 2>&1
SS_R2="$(git -C "$SS/dist" rev-parse HEAD)"
# r3 — the coupling is gone again, so base→r3 is a CLEAN single hop even though base→r2 is not.
# This is the shape that proves the walk evaluates every candidate instead of stopping at the
# first defer: r3 lands strictly more than r1 and an early-stopping walk can never name it.
# It adds its own new machinery path for the reason r1 does, so base→r3's machinery is not only
# r1's.
printf '1.3.0\n' > "$SS/dist/VERSION"; gvv 1 2 > "$SS/dist/core/skills/ai-dlc/steps/gate-validation.md"
printf 'ss r3 machinery\n' > "$SS/dist/core/rules/ss-r3.md"
git -C "$SS/dist" add -A >/dev/null 2>&1; git -C "$SS/dist" -c user.email=f@x -c user.name=f commit -qm r3 >/dev/null 2>&1
SS_R3="$(git -C "$SS/dist" rev-parse HEAD)"
# d3 — a NON-release commit after the last clean release, and the only reason it exists.
# The candidate set is release commits because the stamp records a VERSION, so a mid-release
# stop is not a state a consumer can hold. Without a commit that is clean, later than r3 and
# NOT a release, "candidates are releases" and "candidates are all commits" pick the same ref
# and the property is untestable — a mutation widening the candidate set came back green until
# this commit existed.
printf 'docs only, no VERSION change\n' > "$SS/dist/NOTES.md"
git -C "$SS/dist" add -A >/dev/null 2>&1; git -C "$SS/dist" -c user.email=f@x -c user.name=f commit -qm d3 >/dev/null 2>&1
# r4 — THEIRS. Needed so r3 is an INTERMEDIATE candidate rather than the target itself.
printf '1.4.0\n' > "$SS/dist/VERSION"; gvv 1 2 3 4 > "$SS/dist/core/skills/ai-dlc/steps/gate-validation.md"
git -C "$SS/dist" add -A >/dev/null 2>&1; git -C "$SS/dist" -c user.email=f@x -c user.name=f commit -qm r4 >/dev/null 2>&1
SS_R4="$(git -C "$SS/dist" rev-parse HEAD)"

ss_assert() { # ss_assert <label> <got> <want> <why>
  local _m
  if [ "$2" = "$3" ]; then printf -v _m '%-16s %s' "$1" "$4"; ok "$_m"
  else printf -v _m '%-16s got=[%s] want=[%s]  %s' "$1" "$2" "$3" "$4"; bad "$_m"; fi
}
ss_stamp() { # ss_stamp <skill_commit|-> ; `-` removes the stamp
  if [ "$1" = "-" ]; then rm -f "$SS/cons/.claude/.ai-dlc-version"
  else printf 'version: 1.0.0\ncommit: %s\nskill_version: 1.1.0\nskill_commit: %s\n' "$SS_BASE" "$1" \
         > "$SS/cons/.claude/.ai-dlc-version"; fi
}
ss_marker() { # ss_marker on|off -- the interrupted-apply marker on the seeded consumer
  if [ "$1" = on ]; then : > "$SS/cons/.claude/.ai-dlc-applying"
  else rm -f "$SS/cons/.claude/.ai-dlc-applying"; fi
}
# ss_ack <gate> <theirs> runs the gate; ss_ack_of <captured 2>&1 output> reads one capture. Both print "row=<0|1> acq=<n> wh=<n> pf=<n>" off the SAFE-STOP row's DETAIL.
#
# `pf` KEYS ON "its slice self-updates cleanly", NOT ON "pull to ... FIRST". The withheld wording
# opens with that same phrase on purpose -- it is still telling the operator to pull first -- so
# the shorter token cannot separate the withheld row from the untouched one and arm C, whose
# whole job is that separation, would have passed against a guard sited anywhere.
ss_ack() { ss_ack_of "$(bash "$1" "$SS/dist" "$SS_BASE" "$2" "$SS/cons" 2>&1)"; }
ss_ack_of() {
  local d
  d="$(ss_detail_of "$1")"
  printf 'row=%s acq=%s wh=%s pf=%s\n' \
    "$([ -n "$d" ] && printf 1 || printf 0)" \
    "$(printf '%s' "$d" | grep -c 'SPLIT BUYS NOTHING')" \
    "$(printf '%s' "$d" | grep -c 'ACQUITTAL IS WITHHELD')" \
    "$(printf '%s' "$d" | grep -c 'its slice self-updates cleanly')"
}
ss_detail_of() { # ss_detail_of <captured gate output> -> the SAFE-STOP row's DETAIL field
  awk -F'\t' '$1=="SELF-UPDATE-SAFE-STOP" {print $3; exit}' <<< "$1"
}
# THE UNMUTATED GATE OVER THE SEED'S OWN CONSUMER, ONE RUN PER SHARD. Units base, pp and stg read it, and a unit
# may be dealt to another shard, so each calls seed_run in the PARENT shell and the first call runs the gate; a
# call inside `$( )` would lose the capture. SEED_OUT is stdout alone, SEED_ERR stderr, SEED_RC the gate's status.
SEED_RAN=""; SEED_OUT=""; SEED_ERR=""; SEED_RC=""
seed_run() {
  local e
  [ -z "$SEED_RAN" ] || return 0
  e="$(dirname "$DIST")/seed-run.err"
  SEED_OUT="$(bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$CONS" 2>"$e")"
  SEED_RC=$?
  SEED_ERR="$(cat "$e")"
  SEED_RAN=1
}
SU_PC="$(dirname "$GATE")/preclassify.sh"
# SHARED: the machinery lister the `vr` unit reads (the `su` unit builds its own copy under $SU).
MACHD="$(dirname "$DIST")/mach"; rm -rf "$MACHD"; mkdir -p "$MACHD"
sg_copy "$MACHD" preclassify.sh setup-sites.md
cat > "$MACHD/list-machinery.sh" <<'MACHEOF2'
DIST="$1"; BASE="$2"; THEIRS="$3"
eval "$(awk '/^machinery_paths\(\) \{/,/^\}/' "$(dirname "$0")/preclassify.sh")"
machinery_paths
MACHEOF2
su_carry() { printf '%s\n' "$1" | awk -F'\t' '$1 == "SELF-UPDATE-CARRY" {print $2}' | sort | tr '\n' ','; }
VR="$(dirname "$DIST")/vr"
rm -rf "$VR"; mkdir -p "$VR"
vr_cons() { # vr_cons <name> -> a fresh consumer copy with an EMPTY record directory
  rm -rf "$VR/$1"
  cp -R "$CONS" "$VR/$1"
  rm -rf "$VR/$1/_bmad-output"
  printf '%s\n' "$VR/$1"
}
vr_dir() { printf '%s\n' "$1/_bmad-output/ai-dlc-update"; }
vr_n() { # vr_n <consumer> -> how many record files exist
  local n
  n="$(ls "$(vr_dir "$1")"/self-update-gate-*.md 2>/dev/null | grep -c .)" || n=0
  printf '%s\n' "$n"
}
vr_newest() { ls -t "$(vr_dir "$1")"/self-update-gate-*.md 2>/dev/null | head -1; }
# TRAILERS, NOT FILES, IS THE COUNT THAT SURVIVES THE FILENAME COLLISION. The record's name
# carries a whole-second timestamp, so a nested invocation firing inside the same second reuses
# the name and TRUNCATES the top-level's record instead of adding a file -- one file, two
# `# verdict:` lines, and a file count of 1 that reads exactly like the guard working. This is
# the observable the nested-write mutant below is scored on for that reason.
vr_trailers() {
  local n
  n="$(cat "$(vr_dir "$1")"/self-update-gate-*.md 2>/dev/null | grep -c '^# verdict:')" || n=0
  printf '%s\n' "$n"
}
vr_in() { sed -n 's/^# input: //p' "${1:-/dev/null}"; }
vr_in_h() { vr_in "$1" | awk -F'\t' -v p="$2" '$1 == p {print $2; exit}'; }
vr_in_c() { vr_in "$1" | awk -F'\t' -v p="$2" '$1 == p {print $3; exit}'; }
AV="$(mktemp -d "${TMPDIR:-/tmp}/su-gate-av.XXXXXX")"
trap 'rm -rf "$(dirname "$DIST")" "$AV"' EXIT
av_git() { git -C "$1" -c user.email=f@x -c user.name=f -c commit.gpgsign=false "${@:2}"; }
# av_render <file> <body> <comment> -- a renderer-shaped stub: bare exits 2, --root writes the body,
# --check --root compares it.
av_render() {
  { printf '#!/usr/bin/env bash\n# %s\n' "$3"
    printf 'm=w; r=""\nwhile [ $# -gt 0 ]; do\n  case "$1" in --check) m=c ;; --root) shift; r="${1:-}" ;; *) exit 2 ;; esac\n  shift\ndone\n'
    printf '[ -n "$r" ] || exit 2\nb=%s\n' "'$2'"
    printf 'if [ "$m" = w ]; then mkdir -p "$r/.claude/agents" && printf "%%s\\n" "$b" > "$r/.claude/agents/dev.md"; exit; fi\n'
    printf '[ "$(cat "$r/.claude/agents/dev.md" 2>/dev/null)" = "$b" ] || exit 1\n'; } > "$1"
}
# av_scripts <dir> <side:base|theirs> <kind:A|B>
av_scripts() {
  local d="$1"
  mkdir -p "$d"
  if [ "$2" = theirs ] && [ "$3" = A ]; then
    av_render "$d/render-agent-definitions.sh" 'FIRST action, before any other work.' 'renderer stub'
  elif [ "$2" = theirs ]; then
    av_render "$d/render-agent-definitions.sh" 'FIRST action before any other work.' 'renderer stub; reworded'
  else
    av_render "$d/render-agent-definitions.sh" 'FIRST action before any other work.' 'renderer stub'
  fi
  if [ "$2" = theirs ] && [ "$3" = A ]; then
    printf '#!/bin/sh\ncase "${1:-}" in --fail-on=deterministic) exit 1 ;; *) exit 1 ;; esac\n' > "$d/audit-rule-files.sh"
    printf '#!/bin/sh\nexit 1\n' > "$d/derive-fixture-readsets.sh"
    printf '#!/bin/sh\n[ "${1:-}" = --trunk-push ] || exit 2\ngrep -q refs/heads/ && exit 1\nexit 0\n' > "$d/validate-audit-anchors.sh"
    printf '#!/bin/sh\n# reworded\n. "$(dirname "$0")/artifact-path-config.sh" || exit 2\nexit "$APC_RC"\n' > "$d/validate-artifact-paths.sh"
    printf 'APC_RC=1\n' > "$d/artifact-path-config.sh"
    printf '#!/bin/sh\n# reworded\nexit 0\n' > "$d/validate-rooted.sh"
    printf '#!/bin/sh\n# reworded\n[ "${1:-}" = --strays ] || exit 2\nexit 0\n' > "$d/validate-quiet.sh"
  else
    printf '#!/bin/sh\ncase "${1:-}" in --fail-on=deterministic) exit 0 ;; *) exit 1 ;; esac\n' > "$d/audit-rule-files.sh"
    printf '#!/bin/sh\nexit 0\n' > "$d/derive-fixture-readsets.sh"
    printf '#!/bin/sh\n[ "${1:-}" = --trunk-push ] || exit 2\ncat > /dev/null\nexit 0\n' > "$d/validate-audit-anchors.sh"
    printf '#!/bin/sh\n. "$(dirname "$0")/artifact-path-config.sh" || exit 2\nexit "$APC_RC"\n' > "$d/validate-artifact-paths.sh"
    printf 'APC_RC=0\n' > "$d/artifact-path-config.sh"
    printf '#!/bin/sh\nexit 0\n' > "$d/validate-rooted.sh"
    printf '#!/bin/sh\n[ "${1:-}" = --strays ] || exit 2\nexit 0\n' > "$d/validate-quiet.sh"
  fi
}
# av_world <dir> <kind:A|B> <consumer:clean|drift> -> <dir>/{dist,cons,B,T}
av_world() {
  local w="$1"
  mkdir -p "$w/dist/core/rules" "$w/cons/.githooks"
  git -C "$w/dist" init -q
  printf '1.0.0\n' > "$w/dist/VERSION"
  printf 'av machinery\n' > "$w/dist/core/rules/av.md"
  av_scripts "$w/dist/core/scripts" base "$2"
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm base >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/B"
  printf '1.1.0\n' > "$w/dist/VERSION"
  av_scripts "$w/dist/core/scripts" theirs "$2"
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm theirs >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/T"
  av_scripts "$w/cons/scripts/ai-dlc" base "$2"
  { printf '#!/usr/bin/env bash\nset -uo pipefail\nPUSH_REFS=""\n[ -t 0 ] || PUSH_REFS="$(cat)"\n'
    printf 'trunk_push() { printf '"'%%s'"' "$PUSH_REFS" | bash scripts/ai-dlc/validate-audit-anchors.sh --trunk-push; }\n'
    printf 'if [ -f scripts/ai-dlc/validate-audit-anchors.sh ]; then trunk_push; fi\n'
    printf 'if [ -f scripts/ai-dlc/audit-rule-files.sh ]; then\n  bash scripts/ai-dlc/audit-rule-files.sh --fail-on=deterministic\nfi\n'
    printf 'if [ -f scripts/ai-dlc/validate-artifact-paths.sh ]; then\n  bash scripts/ai-dlc/validate-artifact-paths.sh\nfi\n'
    printf 'bash scripts/ai-dlc/validate-rooted.sh --root "$ROOT"\n'
    printf 'bash scripts/ai-dlc/validate-quiet.sh --strays 2>"$LOG"\n'
    printf 'if [ -f scripts/ai-dlc/render-agent-definitions.sh ]; then\n  agent_definitions() {\n    local out rc\n'
    printf '    if [ ! -d .claude/agents ]; then\n      out="$(bash scripts/ai-dlc/render-agent-definitions.sh --root . 2>&1)"\n    fi\n'
    printf '    out="$(bash scripts/ai-dlc/render-agent-definitions.sh --check --root . 2>&1)"; rc=$?\n'
    printf '    case "$rc" in 0|3) return 0 ;; *) return 1 ;; esac\n  }\n  agent_definitions\nfi\n'
    printf '[ -f scripts/ai-dlc/derive-fixture-readsets.sh ] && printf present\n'; } > "$w/cons/.githooks/pre-push"
  chmod +x "$w/cons/.githooks/pre-push"
  bash "$w/cons/scripts/ai-dlc/render-agent-definitions.sh" --root "$w/cons" >/dev/null 2>&1
  [ "$3" = drift ] && printf 'a hand edit\n' > "$w/cons/.claude/agents/dev.md"
  # A COMMITTED BRANCH, NO REMOTE: the ref line can be formed, and arm P is skipped -- the state in
  # which the differential must still build its own stdin.
  git -C "$w/cons" init -q
  av_git "$w/cons" add -A >/dev/null 2>&1; av_git "$w/cons" commit -qm consumer >/dev/null 2>&1
}
# av_run <gate> <world> -> the gate's rows, against a FRESH copy of the world's consumer, then an
# `AGENTS same|moved` row for that copy's .claude/agents across the run. FRESH BY `mktemp -d`, never
# by a counter: av_run is called inside `$( )`, where a counter's increment is lost, and a reused
# copy hands one mutant's writes to the next run -- measured, a write-mode mutant's rendered
# definitions turned four later kills into the same wrong row.
av_run() {
  local c a0
  c="$(mktemp -d "$AV/run.XXXXXX")" || return 1
  c="$c/cons"
  cp -R "$2/cons" "$c" || return 1
  a0="$(cat "$c/.claude/agents/"* | cksum)"
  bash "$1" "$2/dist" "$(cat "$2/B")" "$(cat "$2/T")" "$c" 2>/dev/null
  if [ "$a0" = "$(cat "$c/.claude/agents/"* | cksum)" ]; then printf 'AGENTS\tsame\n'; else printf 'AGENTS\tmoved\n'; fi
}
av_st() { printf '%s\n' "$1" | awk -F'\t' -v s="$2" '$2 == s {print $1; exit}'; }
av_has() { printf '%s\n' "$1" | awk -F'\t' -v s="$2" -v re="$3" '$2 == s && $3 ~ re {f=1} END{print (f ? "yes" : "no")}'; }
av_ag() { printf '%s\n' "$1" | awk -F'\t' '$1 == "AGENTS" {print $2}'; }
av_ref() { printf '%s\n' "$1" | awk -F'\t' '$1 ~ /^SELF-UPDATE-(DEFER|UNDECIDED)$/' | grep -c .; }
# av_sig <rows> -> the whole world-A signature, one token per script
av_sig() {
  printf 'render=%s audit=%s derive=%s anchors=%s paths=%s rooted=%s quiet=%s agents=%s\n' \
    "$(av_st "$1" render-agent-definitions.sh)" "$(av_st "$1" audit-rule-files.sh)" \
    "$(av_st "$1" derive-fixture-readsets.sh)" "$(av_st "$1" validate-audit-anchors.sh)" \
    "$(av_st "$1" validate-artifact-paths.sh)" "$(av_st "$1" validate-rooted.sh)" \
    "$(av_st "$1" validate-quiet.sh)" "$(av_ag "$1")"
}
av_rc() { ( cd "$1" && bash "$2" ${3:+$3} >/dev/null 2>&1 < /dev/null ); printf '%s' "$?"; }
if sg base; then
seed_run
# $1 script  $2 expected STATUS (or ABSENT)  $3 why
row() {
  local s="$1" want="$2" why="$3" got _m
  got="$(printf '%s\n' "$SEED_OUT" | awk -F'\t' -v s="$s" '$2 == s {print $1; exit}')"
  if [ "$want" = ABSENT ]; then
    if [ -z "$got" ]; then
      printf -v _m '%-16s no row  (%s)' "$s" "$why"; ok "$_m"
    else
      printf -v _m '%-16s got=%s want=no-row  (%s)' "$s" "$got" "$why"; bad "$_m"
    fi
  elif [ "$got" = "$want" ]; then
    printf -v _m '%-16s %s  (%s)' "$s" "$got" "$why"; ok "$_m"
  else
    printf -v _m '%-16s got=%s want=%s  (%s)' "$s" "${got:-<none>}" "$want" "$why"; bad "$_m"
    printf '%s\n' "$SEED_OUT" "$SEED_ERR" | sed 's/^/          | /'
  fi
}

row gate-pass.sh   SELF-UPDATE-OK        "incoming passes against the consumer tree, so installing it cannot block the push"
row gate-defer.sh  SELF-UPDATE-DEFER     "current 0, incoming 1 — a genuinely new finding on pre-existing state"
# v0.297.0: agreement is not a differential signal, whatever the code. Both sides exit 1 here, so
# the incoming version fails nowhere the current one passes. Falsified by MUTANT C in
# self-update-join-gate, which narrows the arm back to 2-and-2 and watches 1,1 defer again.
row gate-broken.sh SELF-UPDATE-OK        "both exit 1 — equal codes carry no differential, and this bare probe cannot pass what the pre-push passes"
# ...and DISAGREEING non-zero codes are the only remaining route to UNDECIDED. Without this row
# that verdict would have no subject at all.
row gate-agree.sh  SELF-UPDATE-UNDECIDED "current 1, incoming 2 — two non-zero codes that DISAGREE, so the change is real but unattributable"

# The gating set comes from the HOOK, not from the changed-path list. not-invoked.sh changed AND its
# incoming version exits 1, so a gate deriving the set from the diff would emit a spurious defer.
row not-invoked.sh ABSENT "changed but the pre-push never invokes it, so it cannot block a push"
# ...and a script the hook DOES invoke but which this pull does not change is equally out of scope.
row unchanged.sh   ABSENT "invoked but unchanged base->theirs, so the self-update does not replace it"

# UNDECIDED must be treated as a defer, or the caller proceeds autonomously on a failure nobody
# could attribute — the one thing this gate exists to prevent.
if printf '%s\n' "$SEED_OUT" | awk -F'\t' '$1 == "SELF-UPDATE-DEFER" && $2 == "-" {f=1} END{exit !f}'; then
  printf -v _m '%-16s a summary DEFER row is emitted, so the caller cannot read past a per-script verdict' "summary-defer"; ok "$_m"
else
  printf -v _m '%-16s no summary DEFER row — a caller scanning only the last line would proceed' "summary-defer"; bad "$_m"
fi

# Classifier, not a gate: the CALLER decides. (layer-drift.sh shares the classifier posture but
# exits 2 when a row could not be written; this script has no such exit.)
if [ "$SEED_RC" -eq 0 ]; then
  printf -v _m '%-16s exit 0  (classifier never blocks; the caller decides)' "exit-code"; ok "$_m"
else
  printf -v _m '%-16s exit=%s want=0' "exit-code" "$SEED_RC"; bad "$_m"
fi


fi
if sg ss; then

# --- --safe-stop: a DEFER must name the ref that ends it -------------------------------
#
# A DEFER is correct and it is a dead end. The deferred slice lands at step 7, AFTER step 3's
# classify, so a classifier improvement anywhere in the range cannot classify the pull that
# delivers it — the operator gets a report written by the engine they were replacing. The way
# out is to stop at a release whose slice IS machinery-only, and that ref is derivable only by
# running this gate per release. These arms assert it is derived, and derived CORRECTLY.
#
# Own miniature distribution: the seeded one has no release history, and `--safe-stop`'s
# candidate set IS the release history.

# ONE RUN PER STATE, captured here in the parent shell and read by every arm about that state: base..r2 and
# base..r1 with no stamp and no marker (both `2>&1`), and the walk over base..r2 (stdout alone).
ss_stamp -; ss_marker off
SS_OUT_R2="$(bash "$GATE" "$SS/dist" "$SS_BASE" "$SS_R2" "$SS/cons" 2>&1)"
SS_OUT_R1="$(bash "$GATE" "$SS/dist" "$SS_BASE" "$SS_R1" "$SS/cons" 2>&1)"
SS_WALK_R2="$(bash "$GATE" --safe-stop "$SS/dist" "$SS_BASE" "$SS_R2" "$SS/cons" 2>/dev/null)"

# PRECONDITION FOR THE PRECONDITIONS. An empty machinery set makes every classify run here answer
# UNDECIDED, which the two arms below read as "defer" — they would then fail, or worse pass, for a
# reason that has nothing to do with the walk they exist to underwrite.
ss_assert "ss-machinery-set" \
  "$(grep -c 'SELF-UPDATE-UNDECIDED' <<< "$SS_OUT_R2")" \
  "0" "the seeded tree resolves a NON-empty machinery set, so no arm below runs against a set-empty UNDECIDED"

# PRECONDITION, or every arm below is vacuous: r2 must actually defer and r1 must not.
ss_assert "safe-stop-pre" \
  "$(awk -F'\t' '$1 ~ /DEFER/ {print "defer"; exit}' <<< "$SS_OUT_R2")" \
  "defer" "the seeded r2 really does defer (without this the walk has nothing to stop at)"
# POSITIVE CONJUNCT: this arm and safe-stop-quiet are the only readers of SS_OUT_R1 and both look for an absence,
# so this one also requires the run's SELF-UPDATE-OK row. An empty capture reads `silent` and fails.
ss_assert "safe-stop-pre2" \
  "$(awk -F'\t' '$1 ~ /DEFER|UNDECIDED/ {d=1} $1 == "SELF-UPDATE-OK" {k=1} END {print (d ? "defer" : (k ? "ok" : "silent"))}' <<< "$SS_OUT_R1")" \
  "ok" "and the seeded r1 does not — so a walk that returns r1 returned the CLEAN one"

ss_assert "safe-stop" "$SS_WALK_R2" \
  "$SS_R1" "the furthest cleanly-self-updating release in base..r2 is r1"

# CONTROL: it is not simply echoing the newest release, nor THEIRS itself. With r1 as the
# target there is no INTERMEDIATE release, so the honest answer is nothing.
ss_out="$(bash "$GATE" --safe-stop "$SS/dist" "$SS_BASE" "$SS_R1" "$SS/cons" 2>/dev/null)"; ss_rc=$?
ss_assert "safe-stop-none" "${ss_out}|${ss_rc}" "|1" \
  "with no intermediate release the walk returns nothing and rc 1, rather than naming THEIRS"

# The advisory reaches the caller on a DEFER, and names the ref rather than restating the problem.
ss_assert "safe-stop-row" \
  "$(awk -F'\t' '$1=="SELF-UPDATE-SAFE-STOP" {print $2; exit}' <<< "$SS_OUT_R2")" \
  "$SS_R1" "a DEFER carries a SELF-UPDATE-SAFE-STOP row naming the ref"

# CONTROL: a clean verdict must NOT carry one. Advice attached to every run is noise, and it
# would also mean the arm above fires regardless of the verdict it claims to accompany.
ss_assert "safe-stop-quiet" \
  "$(grep -c 'SELF-UPDATE-SAFE-STOP' <<< "$SS_OUT_R1")" \
  "0" "a SELF-UPDATE-OK verdict carries no advisory"

# THE LATEST CLEAN CANDIDATE WINS, NOT THE ONE BEFORE THE FIRST DEFER. base..r4 contains a
# clean r1, a deferring r2 and a clean r3. Each verdict is computed BASE→candidate, so r3 is a
# single clean hop that lands strictly more than r1 — a walk that stopped at the first defer
# would answer r1 and quietly cost the operator two releases of progress.
ss_assert "safe-stop-latest" "$(bash "$GATE" --safe-stop "$SS/dist" "$SS_BASE" "$SS_R4" "$SS/cons" 2>/dev/null)" \
  "$SS_R3" "the LATEST clean release wins, even with a deferring release before it"
ss_assert "safe-stop-latest-pre" \
  "$(o="$(bash "$GATE" "$SS/dist" "$SS_BASE" "$SS_R3" "$SS/cons" 2>&1)"; awk -F'\t' '$1 ~ /DEFER|UNDECIDED/ {print "defer"; exit}' <<< "$o")" \
  "" "and r3 really is clean from base — without this the arm above proves nothing"

# --safe-stop's stdout is a REF AND NOTHING ELSE, because the caller substitutes it into a
# command. A leaked TSV row — the advisory re-entering through a nested classify, say — would
# be pasted straight into `ai-dlc-update <ref>`.
#
# This replaced an assertion that compared "reached" to "reached", which passed whenever the
# fixture got that far and therefore asserted nothing. It was written to cover the advisory's
# re-entry guard; a mutant removing that guard came back GREEN, which is how the tautology was
# found. The guard is a COST measure — a nested walk covers a strictly shorter range, so the
# recursion terminates either way — and it is deliberately NOT covered by an assertion here,
# because no observable output distinguishes the two.
ss_assert "safe-stop-clean-stdout" \
  "$(grep -c 'SELF-UPDATE-' <<< "$SS_WALK_R2")" \
  "0" "stdout carries the ref alone, with no status row that could be pasted into a command"

# --- THE ROW IS DERIVED FROM THE RANGE, AND THE CONSUMER'S MACHINERY IS THE OTHER HALF -------
# `PC-S331-SAFE-STOP-IGNORES-THE-CONSUMERS-OWN-SKILL-COMMIT`. The row urges a split so the engine
# lands before it is used. On a consumer whose `skill_commit` is already at or past the named ref,
# the engine HAS landed and the split advances only the rulebook pair. Every arm above ran without
# a stamp at all, which is why none of them could see this.
ss_detail() { # ss_detail <theirs> -> the SAFE-STOP row's DETAIL field
  ss_detail_of "$(bash "$GATE" "$SS/dist" "$SS_BASE" "$1" "$SS/cons" 2>&1)"
}

# BASELINE, and it is the control that makes the next three readable: with no stamp the wording is
# unchanged from before this guard existed. SS_OUT_R2 was taken with no stamp and no marker.
ss_assert "ss-nostamp" "$(ss_detail_of "$SS_OUT_R2" | grep -c 'SPLIT BUYS NOTHING')" "0" \
  "no stamp: the row keeps its original 'pull FIRST' wording"

# AT the named ref. `--is-ancestor` is true for equality, which is the "at" in "at or past".
# SS_OUT_AT is the one run in this state (stamp at r1, no marker); ss-partial-B below reads it too.
ss_stamp "$SS_R1"
SS_OUT_AT="$(bash "$GATE" "$SS/dist" "$SS_BASE" "$SS_R2" "$SS/cons" 2>&1)"
ss_assert "ss-at" "$(ss_detail_of "$SS_OUT_AT" | grep -c 'SPLIT BUYS NOTHING')" "1" \
  "skill_commit AT the named ref: the row says the split buys nothing"
ss_assert "ss-at-ref" \
  "$(awk -F'\t' '$1=="SELF-UPDATE-SAFE-STOP"{print $2; exit}' <<< "$SS_OUT_AT")" \
  "$SS_R1" "and it still NAMES the ref — annotated, never suppressed, so the DEFER keeps a next step"

# PAST it — the reference consumer's actual shape: `skill_commit` was one commit beyond the
# release the row named, so an equality test alone would have missed the case that was filed.
ss_stamp "$SS_R3"
ss_assert "ss-past" "$(ss_detail "$SS_R2" | grep -c 'SPLIT BUYS NOTHING')" "1" \
  "skill_commit PAST the named ref: still annotated (equality alone would miss the filed case)"

# CONTROL: BEHIND it. This is the case the row was written for and it must be untouched.
ss_stamp "$SS_R1"
ss_assert "ss-behind" "$(ss_detail "$SS_R4" | grep -c 'SPLIT BUYS NOTHING')" "0" \
  "skill_commit BEHIND the ref the walk names (r3): the original advice stands"

# CONTROL: a ref this distribution cannot resolve tells us nothing, and must not be read as
# "at or past" — that would silence the advice on every consumer with a foreign stamp.
ss_stamp "0000000000000000000000000000000000000000"
ss_assert "ss-unresolvable" "$(ss_detail "$SS_R2" | grep -c 'SPLIT BUYS NOTHING')" "0" \
  "an unresolvable skill_commit falls back to the original advice"

# CONTROL: `skill_commit` == `commit` means no self-update hop has run, so there is no
# intermediate machinery ref and the guard must not fire off the rulebook sha.
ss_stamp "$SS_BASE"
ss_assert "ss-equals-base" "$(ss_detail "$SS_R2" | grep -c 'SPLIT BUYS NOTHING')" "0" \
  "skill_commit == commit (no self-update hop) falls back to the original advice"

# --- THE STAMP IS AHEAD AND THE TREE IS PARTIAL, SO THE ACQUITTAL IS WITHHELD -----------------
# Every arm above scores the acquittal on the stamp FIELD alone, which is all
# `machinery_at_or_past` reads -- a `merge-base --is-ancestor` against `skill_commit`. A FIELD
# THAT IS AHEAD IS NOT EVIDENCE THAT THE TREE MATCHING IT IS COMPLETE. `apply.sh` writes
# `.claude/.ai-dlc-applying` at the start of every apply and removes it only on the success path;
# a run that WITHHOLDS the re-stamp writes no stamp at all, leaves that marker deliberately in
# place, and calls the tree partial in as many words. Because such a run writes nothing, a
# `skill_commit` an earlier step 2 advanced survives beside a `commit` still at base -- split
# stamp plus marker on disk -- and in that state the acquittal FIRED on a partial tree.
#
# SCORED BY EFFECT, NOT BY ROW COUNT, AND THE `row=` CONJUNCT IS THE REASON. A gate replaced by
# `exit 0` scores acq=0 wh=0 pf=0, which is most of what the offender arm below wants to see;
# requiring the SAFE-STOP row to EXIST in the same tuple is what stops silence passing for
# discrimination. Measured, by running this fixture against such a gate: with the conjunct the
# three arms below fail, and every other cell of the tuple agrees with a clean run.

# A -- OFFENDER. `skill_commit` at r1, which is at-or-past the ref the walk names, and the
# interrupted-apply marker on disk.
ss_stamp "$SS_R1"; ss_marker on
ss_assert "ss-partial-A" "$(ss_ack "$GATE" "$SS_R2")" "row=1 acq=0 wh=1 pf=0" \
  "stamp ahead + .ai-dlc-applying on disk: the acquittal is replaced by the withheld row"

# B -- NEAR-MISS, ONE PROPERTY APART. Same stamp, no marker: the state SS_OUT_AT was taken in, so B reads
# that capture. Without this the guard could be refusing blanket and A would read identically.
ss_assert "ss-partial-B" "$(ss_ack_of "$SS_OUT_AT")" "row=1 acq=1 wh=0 pf=0" \
  "stamp ahead with no marker: the acquittal is untouched, so the guard reads the marker"

# C -- THE NEAR-MISS THAT SITES THE GUARD. Marker on disk, but `skill_commit` BEHIND the ref the
# walk names for r4, so `machinery_at_or_past` is false and the acquittal branch is never
# entered. A guard sited ABOVE that branch -- refusing on the marker alone -- would replace this
# pull-first row too, and A and B together cannot tell the two sitings apart.
ss_stamp "$SS_R1"; ss_marker on
ss_assert "ss-partial-C" "$(ss_ack "$GATE" "$SS_R4")" "row=1 acq=0 wh=0 pf=1" \
  "marker on disk but stamp BEHIND: the original pull-first advice stands, so the guard is INSIDE the acquittal branch"

ss_marker off
:
ss_marker off


ss_marker off
ss_stamp -

# --- A SAFE STOP MUST LAND MACHINERY, NOT MERELY FAIL TO DEFER --------------------------------
# The advisory says "its slice self-updates cleanly, so the engine lands". A release whose
# base..candidate slice changes no machinery path lands nothing, and the walk named one on a
# consumer anyway: not deferring was the whole test. Three worlds, each with r1 an intermediate
# release and r2 (THEIRS) deferring on an unmet check anchor, differing ONLY in what r1 changes:
#   nomach      VERSION alone                         -> no safe stop exists
#   classifier  a reconcile/*.sh that is not preclassify.sh -> r1 IS the safe stop. Its nested
#               verdict is the core/scripts/ OK row ("changes no core/scripts/ path"), so a keep
#               test keyed on core/scripts/ or on that row's text drops exactly the engine hop.
#   hook        core/git-hooks/pre-push alone         -> r1 IS the safe stop, and no core/scripts/
#               path moves, so a test keyed on the changed-scripts set drops it too.
# Own worlds rather than the SS one, because the SS world's r1 must now land machinery for the arms
# above to keep their meaning, and a VERSION-only r1 is precisely the case they no longer hold.
NM="$(dirname "$DIST")/nm"; rm -rf "$NM"
nm_git() { git -C "$1" -c user.email=f@x -c user.name=f -c commit.gpgsign=false "${@:2}"; }
nm_world() { # nm_world <kind:nomach|classifier|hook> -> <dir> holding dist cons B R1 R2
  local w="$NM/$1"
  mkdir -p "$w/dist/core/skills/ai-dlc/steps" "$w/dist/core/rules" "$w/dist/core/git-hooks" \
           "$w/cons/.claude/skills/ai-dlc/steps" "$w/cons/.githooks"
  gvv 1 2 > "$w/cons/.claude/skills/ai-dlc/steps/gate-validation.md"
  printf '#!/usr/bin/env bash\n# invokes no scripts/ai-dlc/ validator, so the gating set is empty\nexit 0\n' \
    > "$w/cons/.githooks/pre-push"
  git -C "$w/dist" init -q
  printf '1.0.0\n' > "$w/dist/VERSION"; gvv 1 2 > "$w/dist/core/skills/ai-dlc/steps/gate-validation.md"
  # The never-touched machinery path, for the reason ss.md exists above: an empty machinery set is
  # UNDECIDED on every nested run, and the walk would then skip r1 for the wrong reason.
  printf 'nm machinery\n' > "$w/dist/core/rules/nm.md"
  # The hook at base is byte-identical to the consumer's, so a change to it upstream buckets
  # UPSTREAM-ONLY (no CARRY row) and the push runs theirs, which still invokes nothing.
  cp "$w/cons/.githooks/pre-push" "$w/dist/core/git-hooks/pre-push"
  nm_git "$w/dist" add -A >/dev/null 2>&1; nm_git "$w/dist" commit -qm base >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/B"
  printf '1.1.0\n' > "$w/dist/VERSION"
  case "$1" in
    classifier) mkdir -p "$w/dist/core/skills/ai-dlc-update/reconcile"
                printf '#!/usr/bin/env bash\n# a classifier change\nexit 0\n' \
                  > "$w/dist/core/skills/ai-dlc-update/reconcile/nm-classify.sh" ;;
    hook)       printf '# reworded; still invokes nothing\n' >> "$w/dist/core/git-hooks/pre-push" ;;
  esac
  nm_git "$w/dist" add -A >/dev/null 2>&1; nm_git "$w/dist" commit -qm r1 >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/R1"
  printf '1.2.0\n' > "$w/dist/VERSION"; gvv 1 2 3 > "$w/dist/core/skills/ai-dlc/steps/gate-validation.md"
  nm_git "$w/dist" add -A >/dev/null 2>&1; nm_git "$w/dist" commit -qm r2 >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/R2"
  printf '%s\n' "$w"
}
nm_cls() { bash "$1" "$2/dist" "$(cat "$2/B")" "$(cat "$2/$3")" "$2/cons" 2>&1; }
nm_ss() { # nm_ss <gate> <world> -> r1 | none | other:<out>|<rc>
  local o r
  o="$(bash "$1" --safe-stop "$2/dist" "$(cat "$2/B")" "$(cat "$2/R2")" "$2/cons" 2>/dev/null)"; r=$?
  if [ "$o" = "$(cat "$2/R1")" ] && [ "$r" -eq 0 ]; then printf 'r1'
  elif [ -z "$o" ] && [ "$r" -eq 1 ]; then printf 'none'
  else printf 'other:%s|%s' "$o" "$r"; fi
}
NM_N="$(nm_world nomach)"; NM_C="$(nm_world classifier)"; NM_H="$(nm_world hook)"

# PRECONDITIONS, per world, or the arms below are vacuous: r2 really defers (so there is a walk at
# all) and r1 is clean from base (so a walk that skips r1 skipped it for the keep test, not for a
# verdict). The classifier world also proves the trap is live -- its r1 verdict IS the
# core/scripts/ OK row a text-keyed test would read as "nothing lands".
# Each world's two runs are kept as NM_R2_<kind> and NM_R1_<kind>; the arms after the loop read them.
for nm_w in "$NM_N" "$NM_C" "$NM_H"; do
  nm_k="$(basename "$nm_w")"
  nm_r2="$(nm_cls "$GATE" "$nm_w" R2)"; nm_r1="$(nm_cls "$GATE" "$nm_w" R1)"
  printf -v "NM_R2_$nm_k" '%s' "$nm_r2"; printf -v "NM_R1_$nm_k" '%s' "$nm_r1"
  ss_assert "ss-nm-pre-$nm_k" \
    "$(awk -F'\t' '$1 ~ /DEFER/ {print "defer"; exit}' <<< "$nm_r2")|$(awk -F'\t' '$1 ~ /DEFER|UNDECIDED/ {print "defer"; exit}' <<< "$nm_r1")" \
    "defer|" "$nm_k world: r2 defers and r1 is clean from base"
done
ss_assert "ss-classifier-only-pre" \
  "$(grep -c 'changes no core/scripts/ path' <<< "$NM_R1_classifier")" "1" \
  "the classifier-only r1's own verdict is the core/scripts/ OK row, so that row's text cannot be the keep test"

nm_out="$(bash "$GATE" --safe-stop "$NM_N/dist" "$(cat "$NM_N/B")" "$(cat "$NM_N/R2")" "$NM_N/cons" 2>/dev/null)"; nm_rc=$?
ss_assert "ss-nomach" "${nm_out}|${nm_rc}" "|1" \
  "a VERSION-only r1 lands no machinery, so the walk names nothing and exits 1 though r1 does not defer"
ss_assert "ss-nomach-row" \
  "$(awk -F'\t' '$1=="SELF-UPDATE-SAFE-STOP" {print $2; exit}' <<< "$NM_R2_nomach")" "-" \
  "and the advisory says no safe stop exists, instead of sending the operator to a ref that lands nothing"
ss_assert "ss-classifier-only" "$(nm_ss "$GATE" "$NM_C")" "r1" \
  "an r1 changing only a reconcile classifier IS the safe stop, though it changes no core/scripts/ path"
ss_assert "ss-hook-only" "$(nm_ss "$GATE" "$NM_H")" "r1" \
  "an r1 changing only core/git-hooks/pre-push IS the safe stop, though the changed-scripts set is empty"

fi
if sg sc; then
# --- THE STAMP IS AHEAD BECAUSE A PATH WAS CARRIED, SO THE ACQUITTAL IS WITHHELD -------------
# The sibling of the partial-tree guard above, and the two are decided on different facts. That
# one reads a MARKER `apply.sh` leaves on disk. This one reads a row THIS RUN emitted.
#
# Step 2 advances `skill_version`/`skill_commit` to `theirs` on every cycle it completes,
# INCLUDING one where arm C carried a machinery path out of the slice -- and a carried path is
# precisely the one the cycle deliberately did not write. No program corrects the stamp for it:
# `apply.sh`'s re-stamp and `install.sh` are the only writers of those fields, both at step 7 or
# install. So `machinery_at_or_past()`'s ancestry test comes back TRUE on a tree where a machinery
# path is still the consumer's own, and the acquittal it gates tells the operator "its machinery
# has already landed" about exactly the path that did not.
#
# ITS OWN MINIATURE DISTRIBUTION, AND THE REASON IS THE SEED AND NOT TIDINESS. The `$SS` tree
# above holds ONE machinery path (`core/rules/ss.md`) that is never touched again, so no
# base..theirs diff can reach it and no consumer edit to it can produce a bucket -- a CARRY row is
# unconstructible there, which is the state every arm above was written under. These arms need a
# CARRY row and a SAFE-STOP row in ONE output.
#
# THREE WORLDS, ONE STAMP. All three carry `skill_commit` at r1, which is at-or-past the ref the
# walk names, so every one of them ENTERS the acquittal branch on the unfixed gate and the only
# thing separating them is whether a path was carried.
SC="$(dirname "$DIST")/sc"; rm -rf "$SC"
mkdir -p "$SC/dist/core/skills/ai-dlc/steps" "$SC/dist/core/rules" \
         "$SC/dist/core/skills/ai-dlc-update/reconcile"
git -C "$SC/dist" init -q
sc_commit() { git -C "$SC/dist" add -A >/dev/null 2>&1
              git -C "$SC/dist" -c user.email=f@x -c user.name=f commit -qm "$1" >/dev/null 2>&1
              git -C "$SC/dist" rev-parse HEAD; }

printf '1.0.0\n'      > "$SC/dist/VERSION"
gvv 1 2               > "$SC/dist/core/skills/ai-dlc/steps/gate-validation.md"
printf 'carry base\n' > "$SC/dist/core/rules/sc-carry.md"
# THE LANDED PATH IS NOT DECORATION. Without a machinery path the consumer really is at, world B
# would be "no machinery moved" rather than "machinery moved and landed", and its acquittal would
# be right for a reason that has nothing to do with the guard under test.
printf 'landed base\n' > "$SC/dist/core/rules/sc-landed.md"
# `preclassify.sh` AS A CARRIED PATH IS ITS OWN WORLD, world C below. It is machinery by the
# `core/skills/ai-dlc-update/**` entry, and it is the case where the acquittal's sentence is at
# its most false: the row would be telling the operator that the classifier engine has landed
# while the consumer's copy of the classifier is the very path this run refused to write. The
# GATE resolves preclassify.sh beside ITSELF, in the distribution, so a consumer-side edit to it
# changes no derivation here -- only the bucket that edit produces.
printf 'preclassify base\n' > "$SC/dist/core/skills/ai-dlc-update/reconcile/preclassify.sh"
SC_BASE="$(sc_commit base)"

# r1 -- a release moving all three machinery paths. This is the ref the walk names, and the ref
# every consumer's `skill_commit` claims to be at.
printf '1.1.0\n'             > "$SC/dist/VERSION"
printf 'carry r1\n'          > "$SC/dist/core/rules/sc-carry.md"
printf 'landed r1\n'         > "$SC/dist/core/rules/sc-landed.md"
printf 'preclassify r1\n'    > "$SC/dist/core/skills/ai-dlc-update/reconcile/preclassify.sh"
SC_R1="$(sc_commit r1)"

# r2 -- THEIRS. Declares a CHECK_LOADED anchor the consumer's rulebook does not carry, so
# base..r2 DEFERS and the advisory runs at all. Without a DEFER there is no SAFE-STOP row and
# every arm below is an absence over an empty output.
printf '1.2.0\n' > "$SC/dist/VERSION"; gvv 1 2 3 > "$SC/dist/core/skills/ai-dlc/steps/gate-validation.md"
SC_R2="$(sc_commit r2)"

sc_cons() { # sc_cons <clean|carry|preclassify> -> a consumer at r1 with that path diverged
  local C="$SC/cons" mode="$1"
  rm -rf "$C"
  mkdir -p "$C/.claude/rules" "$C/.claude/skills/ai-dlc/steps" "$C/.githooks" \
           "$C/.claude/skills/ai-dlc-update/reconcile"
  gvv 1 2 > "$C/.claude/skills/ai-dlc/steps/gate-validation.md"
  printf '#!/usr/bin/env bash\n# invokes no scripts/ai-dlc/ validator, so the gating set is empty\nexit 0\n' \
    > "$C/.githooks/pre-push"
  # THE WHOLE CONSUMER STATE IS REWRITTEN EVERY TIME, never patched: a helper that only writes
  # what its mode changes leaves the previous world's files behind, and the next arm then reads a
  # shape nobody seeded.
  printf 'carry r1\n'       > "$C/.claude/rules/sc-carry.md"
  printf 'landed r1\n'      > "$C/.claude/rules/sc-landed.md"
  printf 'preclassify r1\n' > "$C/.claude/skills/ai-dlc-update/reconcile/preclassify.sh"
  case "$mode" in
    carry)       printf 'carry r1\nCONSUMER-OWNED LINE\n'       > "$C/.claude/rules/sc-carry.md" ;;
    preclassify) printf 'preclassify r1\nCONSUMER-OWNED LINE\n' > "$C/.claude/skills/ai-dlc-update/reconcile/preclassify.sh" ;;
  esac
  # THE STAMP IS ADVANCED IN ALL THREE, which is the point: step 2 advances it whether or not a
  # path was carried, so the stamp cannot be what separates these worlds.
  printf 'version: 1.0.0\ncommit: %s\nskill_version: 1.1.0\nskill_commit: %s\n' "$SC_BASE" "$SC_R1" \
    > "$C/.claude/.ai-dlc-version"
}

# sc_run <gate> -> the gate's stdout over base..r2 and the consumer as it stands.
sc_run() { bash "$1" "$SC/dist" "$SC_BASE" "$SC_R2" "$SC/cons" 2>/dev/null; }
# sc_ack_of <captured sc_run output> -> "row=<0|1> acq=<n> pf=<n> carry=<n>" off one run's rows.
#
# SCORED AS A TUPLE, AND `row=` AND `pf=` ARE BOTH POSITIVE CONJUNCTS. The property under test is
# an ABSENCE (`acq=0`), which is the shape a gate replaced by `exit 0` satisfies for free. So the
# same tuple demands the SAFE-STOP row EXIST and demands the honest pull-first wording be the
# thing that replaced the acquittal -- a subject that emits nothing fails on both.
#
# `pf` KEYS ON "its slice self-updates cleanly" for the reason `ss_ack` does: the acquittal's own
# text also tells the operator to pull, so the short token cannot separate the two rows.
sc_ack_of() {
  local o="$1" d
  d="$(printf '%s\n' "$o" | awk -F'\t' '$1=="SELF-UPDATE-SAFE-STOP" {print $3; exit}')"
  printf 'row=%s acq=%s pf=%s carry=%s\n' \
    "$([ -n "$d" ] && printf 1 || printf 0)" \
    "$(printf '%s' "$d" | grep -c 'SPLIT BUYS NOTHING')" \
    "$(printf '%s' "$d" | grep -c 'its slice self-updates cleanly')" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1=="SELF-UPDATE-CARRY"' | grep -c .)"
}

# PRECONDITION, and without it every arm below is vacuous in a way that reads as discrimination:
# the walk must NAME r1, since the acquittal compares `skill_commit` against the named ref and a
# walk answering anything else takes all three worlds out of the branch under test.
sc_cons clean
ss_assert "sc-walk-names-r1" \
  "$(bash "$GATE" --safe-stop "$SC/dist" "$SC_BASE" "$SC_R2" "$SC/cons" 2>/dev/null)" "$SC_R1" \
  "the walk names r1, which is the ref all three worlds' skill_commit sits at"

# B -- THE CONTROL, AND IT RUNS FIRST. No path carried, stamp at r1: the acquittal FIRES. Without
# this the withheld arms below are claims about a sentence that might never appear on this tree.
SC_OUT_CLEAN="$(sc_run "$GATE")"
ss_assert "sc-nocarry" "$(sc_ack_of "$SC_OUT_CLEAN")" "row=1 acq=1 pf=0 carry=0" \
  "no carry row and a stamp at or past the named ref: the acquittal fires, unchanged"

# A -- OFFENDER. One machinery path carried, same stamp, same range. The acquittal is withheld and
# the original pull-first advice stands in its place.
sc_cons carry
ss_assert "sc-carried" "$(sc_ack_of "$(sc_run "$GATE")")" "row=1 acq=0 pf=1 carry=1" \
  "a carried machinery path withholds the acquittal: the stamp is ahead of a path that did not land"

# C -- THE SAME GUARD ON THE SEED WHERE THE ROW'S RATIONALE IS MOST FALSE. `preclassify.sh` IS the
# classifier engine the acquittal claims has landed. Kept as its own world rather than folded into
# A because a fix keyed on the path's DIRECTORY -- `core/rules/` say -- passes A and fails here.
sc_cons preclassify
ss_assert "sc-carried-preclassify" "$(sc_ack_of "$(sc_run "$GATE")")" "row=1 acq=0 pf=1 carry=1" \
  "the carried path being preclassify.sh itself is withheld too -- the engine the row says landed"

# THE WALK IS UNAFFECTED, and this is the arm that would catch the refusal leaking into the nested
# classify runs. Arm C is suppressed under AI_DLC_GATE_IN_SAFE_STOP, so GATE_CARRY_STATE stays
# `cold` inside a walk and no candidate's verdict can move -- a refusal sited where the walk could
# see it would change which ref the operator is handed, which is a verdict and not advisory wording.
ss_assert "sc-walk-unmoved" \
  "$(bash "$GATE" --safe-stop "$SC/dist" "$SC_BASE" "$SC_R2" "$SC/cons" 2>/dev/null)" "$SC_R1" \
  "the walk still names r1 on the carried consumer -- the refusal is advisory-only"

# --- ARM C CANNOT DECIDE, AND UNKNOWN IS NOT CLEAN --------------------------------------------
# The arms above all run against an arm C that DECIDED. Arm C has two UNDECIDED terminals of its
# own, and on both of them it emits no CARRY row while a carried path may be sitting in the tree.
# A refusal keyed on the CARRY row alone therefore acquits exactly where the gate has just said it
# does not know -- the acquittal and the UNDECIDED row printed in the SAME output, contradicting
# each other. Measured before the three-state was built: with a carried path and an advanced
# stamp, an intact engine withheld and both UNDECIDED engines acquitted.
#
# ARM C FAILS CLOSED ON ITS OWN ROW AND THAT CLOSURE IS NOT INHERITED. The UNDECIDED rows are
# arm C being careful; a downstream reader keyed on the absence of a CARRY row converts that care
# into silence. So the state carries `undecided` as a value of its own and only `clean` acquits.
#
# THE ENGINE IS SABOTAGED, NEVER THE CONSUMER, and that is what makes these worlds the UNDECIDED
# ones rather than merely quiet: the consumer is byte-identical to the carried world above -- the
# same diverged path, the same advanced stamp -- so the ONLY difference is arm C's ability to see
# it. A seed that instead removed the divergence would test nothing, because a tree with nothing
# to carry has nothing to withhold.
sc_engine() { # sc_engine <name> <nomanifest|norows|nopre> -> a gate copy whose arm C cannot decide
  local E="$SC/eng-$1" mode="$2"
  rm -rf "$E"; mkdir -p "$E"
  sg_copy "$E" $SG_CLOSURE
  case "$mode" in
    # `machinery:` emptied -> machinery_paths() resolves EMPTY -> the setup-sites.md terminal.
    nomanifest) awk '/^machinery:/{print; skip=1; next} skip && /^[a-z_]+:/{skip=0} !skip' \
                  "$E/setup-sites.md" > "$E/.t" && mv "$E/.t" "$E/setup-sites.md" ;;
    # preclassify prints no rows while the range moves core/ -> the preclassify.sh terminal. Its
    # two eval'd functions are KEPT, or the machinery set resolves empty and this world collapses
    # into the one above -- two seeds reaching one terminal, which is one seed.
    norows)     printf '#!/usr/bin/env bash\n%s\n%s\nexit 0\n' \
                  "$(awk '/^machinery_paths\(\) \{/,/^\}/' "$E/preclassify.sh")" \
                  "$(awk '/^map_consumer\(\) \{/,/^\}/' "$E/preclassify.sh")" > "$E/preclassify.sh" ;;
    # the engine is absent outright -- the shape a partial install leaves.
    nopre)      rm -f "$E/preclassify.sh" ;;
  esac
  printf '%s\n' "$E/self-update-gate.sh"
}

# sc_und_of <captured sc_run output> -> "row=<0|1> acq=<n> pf=<n> und=<n>".
#
# PRESENCE-SHAPED ON BOTH HALVES. `und=1` demands arm C's UNDECIDED row be in the same output as
# the withheld advisory -- without it a gate that simply printed nothing would satisfy `acq=0`,
# and `pf=1` demands the honest pull-first wording actually replaced the acquittal.
sc_und_of() {
  local o="$1" d
  d="$(printf '%s\n' "$o" | awk -F'\t' '$1=="SELF-UPDATE-SAFE-STOP" {print $3; exit}')"
  printf 'row=%s acq=%s pf=%s und=%s\n' \
    "$([ -n "$d" ] && printf 1 || printf 0)" \
    "$(printf '%s' "$d" | grep -c 'SPLIT BUYS NOTHING')" \
    "$(printf '%s' "$d" | grep -c 'its slice self-updates cleanly')" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1=="SELF-UPDATE-UNDECIDED"' | grep -c .)"
}

SC_E_NOMAN="$(sc_engine noman nomanifest)"
SC_E_NOROW="$(sc_engine norow norows)"
SC_E_NOPRE="$(sc_engine nopre nopre)"

# SELF-PROBE FIRST: each sabotaged engine must actually reach an UNDECIDED terminal AND stop
# emitting the CARRY row. Without this the three arms below are absences over engines that might
# simply be working, and they would pass against a gate that never looked.
#
# ONE RUN PER ENGINE, kept as SC_OUT_<engine>: the probe and the offender arm on an engine read the same output.
sc_cons carry
for sc_p in "noman=$SC_E_NOMAN" "norow=$SC_E_NOROW" "nopre=$SC_E_NOPRE"; do
  sc_o="$(sc_run "${sc_p#*=}")"; printf -v "SC_OUT_${sc_p%%=*}" '%s' "$sc_o"
  ss_assert "sc-und-probe-${sc_p%%=*}" \
    "$(awk -F'\t' '$1=="SELF-UPDATE-UNDECIDED"{u++} $1=="SELF-UPDATE-CARRY"{c++}
                     END {printf "und=%d carry=%d", u+0, c+0}' <<< "$sc_o")" \
    "und=1 carry=0" "the sabotaged engine really cannot decide, and really emits no CARRY row"
done

# THE THREE OFFENDERS. Same consumer, same range, same advanced stamp -- only arm C's sight differs.
#
# TWO OF THEM NO LONGER REACH THE ACQUITTAL AT ALL, AND THAT IS THE WALK FAILING CLOSED. The
# --safe-stop walk runs from the same engine copy and keeps a candidate only when its slice changes
# a path in `machinery_paths()`. With `machinery:` emptied or preclassify.sh gone, that set cannot
# be resolved, the walk names nothing, and the advisory is the "no intermediate release" row --
# never the acquittal. Asserted PRESENCE-shaped: the row's ref is `-`, beside arm C's UNDECIDED.
# `norows` keeps machinery_paths intact, so it is the world that still reaches the acquittal branch.
sc_none_of() { awk -F'\t' '$1=="SELF-UPDATE-SAFE-STOP" {print $2; exit}' <<< "$1"; }
ss_assert "sc-und-nomanifest" "$(sc_und_of "$SC_OUT_noman") ref=$(sc_none_of "$SC_OUT_noman")" "row=1 acq=0 pf=0 und=1 ref=-" \
  "machinery set EMPTY: the walk cannot resolve machinery, names no stop, and no acquittal is printed beside the UNDECIDED row"
ss_assert "sc-und-norows" "$(sc_und_of "$SC_OUT_norow")" "row=1 acq=0 pf=1 und=1" \
  "bucket derivation returns no rows over a moving range: the acquittal is withheld beside the UNDECIDED row"
ss_assert "sc-und-nopre" "$(sc_und_of "$SC_OUT_nopre") ref=$(sc_none_of "$SC_OUT_nopre")" "row=1 acq=0 pf=0 und=1 ref=-" \
  "preclassify.sh absent entirely: no stop is named -- a partial install must not read as a landed one"

# THE CONTROL THAT SITES THE STATE RATHER THAN A BLANKET REFUSAL, and it is the one that would
# catch `machinery_at_or_past` simply returning 1. Intact engine, CLEAN consumer, same stamp: the
# acquittal must still FIRE. It reads the run `sc-nocarry` above took in that state, through the reader the
# three withholdings use, and adds that arm C's UNDECIDED row is absent there.
ss_assert "sc-und-clean-control" "$(sc_und_of "$SC_OUT_CLEAN")" "row=1 acq=1 pf=0 und=0" \
  "an intact engine on a clean consumer still acquits -- the refusal is keyed on the state, not blanket"

fi
if sg ac; then
# --- ARM C: SELF-UPDATE-CARRY, one row per machinery path the consumer diverged on ----
#
# Step 2 justifies its autonomy -- no operator gate, auto-merged PR -- on the claim that the
# skill's own files are overwrite-safe, and then writes the WHOLE machinery set from
# `theirs`. For a machinery path the consumer has edited that destroys the edit with nothing
# anywhere reporting it. Filed on the reference consumer as
# PC-S330-STEP-2-HAS-NO-DISPOSITION-FOR-A-CONSUMER-MODIFIED-MACHINERY-PATH after that tree's
# own `.githooks/pre-push` came back BOTH-CHANGED on a live pull.
#
# ITS OWN MINIATURE DISTRIBUTION, for the same reason --safe-stop needed one: the seeded tree
# above DEFERS, and an advisory that has only ever been seen beside a DEFER cannot show that
# it leaves the verdict alone. These arms need a CARRY row and a SELF-UPDATE-OK in one output.
#
# THE POPULATION IS THE SUBJECT, NOT THE STRING `BOTH-CHANGED`. Four buckets record a consumer
# divergence on a machinery path, and a fix keyed on the modified-both-sides one catches a
# quarter of them while reading as complete. All four are seeded, and one of them carries no
# `->CLASSIFY` marker at all:
#
#   core/git-hooks/pre-push   M  BOTH-CHANGED->CLASSIFY                        literal entry
#   core/rules/edited.md      M  BOTH-CHANGED->CLASSIFY                        GLOBBED entry
#   core/rules/doomed.md      D  UPSTREAM-DELETED+consumer-modified->CLASSIFY  absent at THEIRS
#   core/schemas/fresh.json   A  BOTH-ADDED->CLASSIFY                          absent at BASE
#   core/scripts/reloc.sh     R  RELOCATE-MOVE+consumer-edited                 no marker
#
# ...and TWO NEAR-MISSES, which are the arms that a check emitting unconditionally fails.
# Each differs from a real offender in exactly one respect, so neither can be excluded by an
# accident of the tree:
#
#   core/rules/steady.md            machinery and in the pull, but the consumer is UNTOUCHED
#   .../steps/gate-validation.md    diverged, same BOTH-CHANGED bucket, but NOT machinery
AC="$(dirname "$DIST")/armc"
rm -rf "$AC"
mkdir -p "$AC/dist/core/rules" "$AC/dist/core/git-hooks" "$AC/dist/core/schemas" \
         "$AC/dist/core/scripts" "$AC/dist/core/skills/ai-dlc/steps" \
         "$AC/cons/.claude/rules" "$AC/cons/.claude/schemas" "$AC/cons/scripts" \
         "$AC/cons/.claude/skills/ai-dlc/steps" "$AC/cons/.githooks" \
         "$AC/clean/.claude/rules" "$AC/clean/.claude/skills/ai-dlc/steps" "$AC/clean/.githooks" \
         "$AC/cwd/core/rules" "$AC/cwd/core/schemas" "$AC/cwd/core/scripts/ai-dlc"

# A DECOY WORKING DIRECTORY for carry-cwd-invariant. The manifest entries are git PATHSPECS; without `set -f` the
# shell expands them against whatever CWD the caller happened to be in, BEFORE git sees them, and that is invisible
# from a CWD with no `core/` in it. These three files give the expansion something to bite on.
printf 'decoy\n' > "$AC/cwd/core/rules/decoy.md"
printf '{}\n'    > "$AC/cwd/core/schemas/decoy.json"
printf 'decoy\n' > "$AC/cwd/core/scripts/ai-dlc/decoy.sh"

git -C "$AC/dist" init -q
printf '0.1.0\n'          > "$AC/dist/VERSION"
printf 'hook base\n'      > "$AC/dist/core/git-hooks/pre-push"
printf 'doomed base\n'    > "$AC/dist/core/rules/doomed.md"
printf 'edited base\n'    > "$AC/dist/core/rules/edited.md"
printf 'steady base\n'    > "$AC/dist/core/rules/steady.md"
printf 'reloc base\n'     > "$AC/dist/core/scripts/reloc.sh"
gvv 1                     > "$AC/dist/core/skills/ai-dlc/steps/gate-validation.md"
git -C "$AC/dist" add -A >/dev/null 2>&1
git -C "$AC/dist" -c user.email=f@x -c user.name=f commit -qm base >/dev/null 2>&1
AC_BASE="$(git -C "$AC/dist" rev-parse HEAD)"

printf '0.2.0\n'          > "$AC/dist/VERSION"
printf 'hook theirs\n'    > "$AC/dist/core/git-hooks/pre-push"
rm -f                       "$AC/dist/core/rules/doomed.md"
printf 'edited theirs\n'  > "$AC/dist/core/rules/edited.md"
printf 'steady theirs\n'  > "$AC/dist/core/rules/steady.md"
printf '{"v":"theirs"}\n' > "$AC/dist/core/schemas/fresh.json"
{ gvv 1; printf 'theirs prose\n'; } > "$AC/dist/core/skills/ai-dlc/steps/gate-validation.md"
git -C "$AC/dist" add -A >/dev/null 2>&1
git -C "$AC/dist" -c user.email=f@x -c user.name=f commit -qm theirs >/dev/null 2>&1
AC_THEIRS="$(git -C "$AC/dist" rev-parse HEAD)"

# The diverged consumer. `core/scripts/reloc.sh` is UNCHANGED base->theirs on purpose: its
# bucket is level-triggered off the consumer's un-migrated copy, and leaving it out of the
# range also keeps the gating set empty so the verdict below is a clean OK.
printf 'hook LOCAL EDIT\n'            > "$AC/cons/.githooks/pre-push"
printf 'doomed LOCAL EDIT\n'          > "$AC/cons/.claude/rules/doomed.md"
printf 'edited LOCAL EDIT\n'          > "$AC/cons/.claude/rules/edited.md"
printf 'steady base\n'                > "$AC/cons/.claude/rules/steady.md"
printf '{"v":"LOCAL"}\n'              > "$AC/cons/.claude/schemas/fresh.json"
printf 'reloc LOCAL EDIT\n'           > "$AC/cons/scripts/reloc.sh"
{ gvv 1; printf 'consumer prose\n'; } > "$AC/cons/.claude/skills/ai-dlc/steps/gate-validation.md"

# The undiverged consumer: every copy is BASE, so every bucket is a plain apply. It holds no
# `scripts/` and no `schemas/` at all, which is the ordinary state -- the relocation pass and
# the added-file arm both have nothing to say about it.
printf 'hook base\n'   > "$AC/clean/.githooks/pre-push"
printf 'doomed base\n' > "$AC/clean/.claude/rules/doomed.md"
printf 'edited base\n' > "$AC/clean/.claude/rules/edited.md"
printf 'steady base\n' > "$AC/clean/.claude/rules/steady.md"
gvv 1                  > "$AC/clean/.claude/skills/ai-dlc/steps/gate-validation.md"

ac_carry() { # ac_carry <gate> <consumer> <cwd> -> CARRY paths, sorted, comma-terminated
  ( cd "$3" && bash "$1" "$AC/dist" "$AC_BASE" "$AC_THEIRS" "$2" 2>/dev/null ) |
    awk -F'\t' '$1 == "SELF-UPDATE-CARRY" {print $2}' | sort | tr '\n' ','
}
AC_ALL='core/git-hooks/pre-push,core/rules/doomed.md,core/rules/edited.md,core/schemas/fresh.json,core/scripts/reloc.sh,'

# SELF-PROBE, AND IT RUNS BEFORE THE ARMS IT UNDERWRITES. Both absence arms below are claims
# about a path the bucket derivation DID see and did NOT carry. If preclassify never bucketed
# them at all, those arms are absences over an empty set: they pass, they read exactly like a
# discriminating check, and they would go on passing against a gate that emits nothing.
AC_PRE="$(bash "$(dirname "$GATE")/preclassify.sh" \
             "$AC/dist" "$AC_BASE" "$AC_THEIRS" "$AC/cons" 2>/dev/null)"
ac_bucket() { printf '%s\n' "$AC_PRE" | awk -F'\t' -v p="$1" '$2 == p {print $4; exit}'; }

ss_assert "carry-probe-untouched" "$(ac_bucket core/rules/steady.md)" "UPSTREAM-ONLY" \
  "the untouched machinery near-miss IS in the bucket set, so its missing CARRY row is a decision"
ss_assert "carry-probe-nonmach" "$(ac_bucket core/skills/ai-dlc/steps/gate-validation.md)" \
  "BOTH-CHANGED->CLASSIFY" \
  "the non-machinery near-miss carries a REAL offender's bucket, so only membership can separate them"

AC_OUT="$(bash "$GATE" "$AC/dist" "$AC_BASE" "$AC_THEIRS" "$AC/cons" 2>&1)"

# The row names the CORE path and its detail names the CONSUMER path -- an advisory the
# operator cannot act on without both is a dead end of the kind advise_safe_stop exists to
# remove.
ss_assert "carry-names-path" \
  "$(printf '%s\n' "$AC_OUT" | awk -F'\t' \
      '$1 == "SELF-UPDATE-CARRY" && $2 == "core/git-hooks/pre-push" && $3 ~ /\.githooks\/pre-push/ {print "named"; exit}')" \
  "named" "a consumer-modified machinery path produces a CARRY row naming that path and the consumer's copy"

# THE ARM THAT SEPARATES THE SHIPPED FIX FROM THE PLAUSIBLE WRONG ONE. Exact set, not a
# count: a check keyed on `BOTH-CHANGED` alone reaches one of these five and every other
# assertion here still passes.
ss_assert "carry-population" "$(printf '%s\n' "$AC_OUT" | awk -F'\t' \
      '$1 == "SELF-UPDATE-CARRY" {print $2}' | sort | tr '\n' ',')" "$AC_ALL" \
  "every divergence bucket carries -- deleted-upstream, added-both-sides and the relocation row that has no ->CLASSIFY marker"

ss_assert "carry-quiet-untouched" \
  "$(printf '%s\n' "$AC_OUT" | awk -F'\t' '$1 == "SELF-UPDATE-CARRY" && $2 == "core/rules/steady.md"' | grep -c .)" \
  "0" "a machinery path in the pull the consumer has NOT touched carries no row"

ss_assert "carry-not-machinery" \
  "$(printf '%s\n' "$AC_OUT" | awk -F'\t' '$1 == "SELF-UPDATE-CARRY" && $2 ~ /steps\/gate-validation/' | grep -c .)" \
  "0" "a diverged NON-machinery path carries no row; this gate decides the machinery self-update only"

# ADVISORY, NOT VERDICT. Asserted as the exact verdict set: OK present AND no DEFER or
# UNDECIDED anywhere. A CARRY row that moved the verdict would stop a cycle that the rest of
# the slice can complete perfectly well.
ss_assert "carry-verdict-ok" \
  "$(printf '%s\n' "$AC_OUT" | awk -F'\t' \
      '$1 == "SELF-UPDATE-OK" || $1 == "SELF-UPDATE-DEFER" || $1 == "SELF-UPDATE-UNDECIDED" {print $1}' \
      | sort -u | tr '\n' ',')" \
  "SELF-UPDATE-OK," "the CARRY rows sit beside an unchanged SELF-UPDATE-OK -- the advisory does not move the verdict"

# THE ZERO CARRIES ITS CONTROL IN THE SAME BREATH. An undiverged consumer must produce no row,
# and a gate that produced no rows for any other reason would satisfy that identically -- so
# the bucket count on the SAME tree is asserted non-zero beside it.
ss_assert "carry-clean-consumer" "$(ac_carry "$GATE" "$AC/clean" "$DIR")" "" \
  "a consumer that has diverged on nothing gets no CARRY row at all"
ss_assert "carry-clean-control" \
  "$(bash "$(dirname "$GATE")/preclassify.sh" "$AC/dist" "$AC_BASE" "$AC_THEIRS" "$AC/clean" 2>/dev/null \
     | grep -c . | awk '{print ($1 > 0) ? "buckets" : "none"}')" \
  "buckets" "...and that zero is a decision, not a derivation that never ran"

# COST GUARD WITH AN OBSERVABLE. --safe-stop reads only DEFER and UNDECIDED, so a CARRY row
# cannot change any answer it computes, and emitting one per release candidate in the range
# buys nothing. Unlike advise_safe_stop's re-entry guard this one IS observable, so it gets an
# assertion rather than a comment.
ss_assert "carry-safe-stop" \
  "$(AI_DLC_GATE_IN_SAFE_STOP=1 bash "$GATE" "$AC/dist" "$AC_BASE" "$AC_THEIRS" "$AC/cons" 2>/dev/null \
     | grep -c 'SELF-UPDATE-CARRY')" \
  "0" "the advisory is suppressed inside a --safe-stop walk, where it could change nothing"

# CWD-INVARIANCE, ASSERTED RATHER THAN INHERITED. The pre-push runner drives this fixture from the repo root, so
# the arms above only see one CWD. Same gate, same tree, a directory built to make pathspec expansion bite.
ss_assert "carry-cwd-invariant" "$(ac_carry "$GATE" "$AC/cons" "$AC/cwd")" "$AC_ALL" \
  "the shipped gate answers identically from a CWD whose own core/ would swallow every globbed entry"

fi
if sg su; then
# --- ARM D: THE THIRD SHA. A SPLIT PULL LEAVES THE CONSUMER AT A REF NEITHER ENDPOINT KNOWS --
#
# Arm C above reads preclassify's buckets and carries every machinery path that shows a consumer
# divergence. That is correct only if the bucket derivation can TELL a divergence from a carry.
# It could not. Every `ours_h` comparison in preclassify's M and A branches measured the consumer
# against `base` and `theirs` alone, and on a SPLIT pull step 2's autonomous self-update has
# already rewritten the machinery set from an INTERMEDIATE ref -- so the consumer's copy is
# byte-identical to the distribution at a THIRD sha, the stamp's `skill_commit`, and against that
# pair it reads as a consumer edit. The path fell to a `->CLASSIFY` bucket, arm C carried it, and
# `apply.sh`'s own `*CLASSIFY*` arm -- which never invokes this gate -- turned it into a
# `WORKLIST semantic-merge` row that WITHHELD the re-stamp. Filed by the reference consumer as
# `PC-S307-SELF-UPDATE-CARRY-ARM-HAS-NO-CORE-AT-SELF-UPDATE-SUPPRESSION`.
#
# THE SUBJECT IS preclassify.sh AND ARM C IS THE READER, which is why these arms live here rather
# than in a new directory: this fixture is the only one that drives both halves of that join in
# one run, and the assertion that matters is that arm C goes QUIET without a line of its own
# changing behaviour.
#
# THE PREDICATE IS `at_self_update`, NOT AN `elif`, and the mutants below are keyed on the
# function for that reason. It has THREE conjuncts and each is a separate way to be wrong:
# a self-update ref exists, the consumer's bytes match the distribution AT that ref, and the path
# is machinery or sits under `core/fixtures/` -- where a copy at upstream's own bytes for a ref
# neither endpoint names holds nothing consumer-authored. Two branch arms call it.
#
# ITS OWN MINIATURE DISTRIBUTION, WITH THREE REFS. Every tree above has exactly two, and a two-ref
# tree cannot express the defect at all -- the third sha IS the bug.
#
#   core/rules/carried.md    M  ours == dist@MID, differs at BASE and THEIRS  -> UPSTREAM-ONLY
#   core/rules/added.md      A  absent at BASE, ours == dist@MID              -> UPSTREAM-ONLY-ADD
#   core/rules/edited.md     M  ours matches NOTHING -- a real consumer edit   -> ->CLASSIFY
#   core/rules/steady.md     M  ours == BASE                                  -> UPSTREAM-ONLY
#   core/rules/indexed.md    M  ours == the dist repo INDEX and no ref         -> ->CLASSIFY
#   core/rules/doomed.md     D  deleted at THEIRS, ours == dist@MID           -> ->CLASSIFY
#   core/skills/ai-dlc/artifact-path-grammar.md
#                            M  ours == dist@MID but NOT machinery            -> ->CLASSIFY
#   core/session-driver/modeflip.sh  content fixed, 644->755, consumer HAS the bit -> ALREADY-AT-THEIRS
#   core/session-driver/modeneed.sh  same, consumer LACKS the bit                  -> UPSTREAM-ONLY
#   core/fixtures/fx-mod/run.sh   M  ours == dist@MID, NOT machinery            -> UPSTREAM-ONLY
#   core/fixtures/fx-add/run.sh   A  born at MID, changed at THEIRS, ours == MID -> UPSTREAM-ONLY-ADD
#   core/fixtures/fx-edit/run.sh  M  ours matches NOTHING -- a local fixture edit -> ->CLASSIFY
#
# THE NEGATIVES SIT IN THE SAME TREE AND THE SAME RUN AS THE POSITIVES, and there are three of
# them, each differing from a real carry in exactly ONE respect. `edited.md` differs in the BYTES.
# `artifact-path-grammar.md` differs only in MEMBERSHIP -- same status, same three-way hash
# relation, byte-identical to the distribution at the same ref, and not machinery. `doomed.md`
# differs only in STATUS. A near-miss run separately is an ADJACENT input: it can only ask whether
# the arm fires, never whether it fires on the RIGHT paths, and this repo has shipped that mistake
# and paid three rounds for it. Every arm scores one EXACT bucket set, so a mutant that widens the
# predicate cannot pass by satisfying the positives alone.
#
# `artifact-path-grammar.md` IS THE SCOPING SUBJECT AND NOTHING ELSE REACHES IT. Unscoped, a
# non-machinery core file at an intermediate ref is reclassified to UPSTREAM-ONLY and `apply.sh`
# writes theirs over it with no operator review -- an exemption with no reason attached, since
# only step 2's two terms have a story for how a file got to that ref. It is the ONLY seeded path
# that is neither machinery nor a fixture file, so dropping the `is_machinery` conjunct moves this
# cell and no other.
#
# THE THREE `core/fixtures/` SEEDS ARE THE FIXTURE DISJUNCT'S SUBJECT, and none of them is
# machinery (asserted below), so only that disjunct can carry `fx-mod` and `fx-add` out of
# ->CLASSIFY. `fx-edit` is the bytes near-miss inside the same scope: the disjunct must not
# exempt a fixture the consumer actually edited. `fx-add` changes again at THEIRS, or the
# `ours_h = theirs_h` arm would claim it before the predicate is reached. Filed by the reference
# consumer, where five fixture files held at the skill_commit blob read BOTH-CHANGED->CLASSIFY.
#
# `doomed.md` CARRIES THE DELIBERATE ABSENCE. There is no `D`-branch arm, measured rather than
# forgotten, and its verdict must stay `UPSTREAM-DELETED+consumer-modified->CLASSIFY`. Asserting
# it here means a D-branch arm added later cannot land silently.
#
# `indexed.md` IS THE INDEX HAZARD'S SUBJECT AND IT EXISTS FOR NOTHING ELSE. `self_update_hash`
# returns a sentinel rather than calling `blob_hash ""` because an empty rev makes the underlying
# `git rev-parse -q --verify ":<path>"` read the dist repo's INDEX, which resolves for every
# tracked path. The seed stages a content for that path that is committed at NO ref and gives the
# consumer the same bytes -- so a build that drops the sentinel matches on it and NOTHING ELSE
# does. Without that staged blob the hazard is unreachable: a clean index answers with THEIRS,
# which an earlier arm has already claimed.
#
# `modeflip.sh` IS THE ORDERING SUBJECT. All three content hashes are equal there, so the
# predicate holds -- and `ALREADY-AT-THEIRS`, which carries the `mode_at_theirs` conjunct, is the
# only arm that can tell a consumer holding the exec bit from one that still needs it. Moving the
# new arm above it answers UPSTREAM-ONLY for both, which is the regression the shipped comment
# warns about and which no other seeded path can see.
SU="$(dirname "$DIST")/su"
rm -rf "$SU"
mkdir -p "$SU/dist/core/rules" "$SU/dist/core/session-driver" "$SU/dist/core/skills/ai-dlc" \
         "$SU/dist/core/fixtures/fx-mod" "$SU/dist/core/fixtures/fx-add" "$SU/dist/core/fixtures/fx-edit" \
         "$SU/cons/.claude/rules" "$SU/cons/.claude/session-driver" "$SU/cons/.claude/skills/ai-dlc" "$SU/cons/.githooks" \
         "$SU/cons/tests/fixtures/fx-mod" "$SU/cons/tests/fixtures/fx-add" "$SU/cons/tests/fixtures/fx-edit" \
         "$SU/nostamp/.claude/rules" "$SU/nostamp/.claude/session-driver" "$SU/nostamp/.claude/skills/ai-dlc" "$SU/nostamp/.githooks" \
         "$SU/nostamp/tests/fixtures/fx-mod" "$SU/nostamp/tests/fixtures/fx-add" "$SU/nostamp/tests/fixtures/fx-edit"

# A probe repo is only a probe if git agrees. `GIT_DIR` outranks `git -C`, so an exported one
# would send every write below into whatever repository the caller was standing in.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE
git -C "$SU/dist" init -q
# Compared PHYSICALLY on both sides. `$TMPDIR` carries a trailing slash and macOS resolves it
# through /private, so a textual compare here fails on a probe that is perfectly isolated -- which
# would be an arm that fires on the state it exists to bless.
ss_assert "su-probe-isolated" "$(git -C "$SU/dist" rev-parse --absolute-git-dir 2>/dev/null)" \
  "$( cd "$SU/dist" && pwd -P )/.git" \
  "the probe repo is its own, so nothing below can reach the caller's repository"

su_commit() { git -C "$SU/dist" add -A >/dev/null 2>&1
              git -C "$SU/dist" -c user.email=f@x -c user.name=f commit -qm "$1" >/dev/null 2>&1
              git -C "$SU/dist" rev-parse HEAD; }

printf '0.1.0\n'        > "$SU/dist/VERSION"
printf 'carried base\n' > "$SU/dist/core/rules/carried.md"
printf 'edited base\n'  > "$SU/dist/core/rules/edited.md"
printf 'steady base\n'  > "$SU/dist/core/rules/steady.md"
printf 'indexed base\n' > "$SU/dist/core/rules/indexed.md"
printf 'doomed base\n'  > "$SU/dist/core/rules/doomed.md"
printf 'grammar base\n' > "$SU/dist/core/skills/ai-dlc/artifact-path-grammar.md"
printf 'driver body\n'  > "$SU/dist/core/session-driver/modeflip.sh"
printf 'driver body\n'  > "$SU/dist/core/session-driver/modeneed.sh"
printf 'fx-mod base\n'  > "$SU/dist/core/fixtures/fx-mod/run.sh"
printf 'fx-edit base\n' > "$SU/dist/core/fixtures/fx-edit/run.sh"
chmod 644 "$SU/dist/core/session-driver/modeflip.sh" "$SU/dist/core/session-driver/modeneed.sh"
SU_BASE="$(su_commit base)"

# MID -- the ref step 2's autonomous self-update wrote the machinery set from. A release commit,
# because a VERSION is the only state a stamp can record. `added.md` is born here, which is what
# puts it in the `A` branch with no `base_h` arm able to catch it.
printf '0.2.0\n'        > "$SU/dist/VERSION"
printf 'carried mid\n'  > "$SU/dist/core/rules/carried.md"
printf 'edited mid\n'   > "$SU/dist/core/rules/edited.md"
printf 'steady mid\n'   > "$SU/dist/core/rules/steady.md"
printf 'indexed mid\n'  > "$SU/dist/core/rules/indexed.md"
printf 'doomed mid\n'   > "$SU/dist/core/rules/doomed.md"
printf 'added mid\n'    > "$SU/dist/core/rules/added.md"
printf 'grammar mid\n'  > "$SU/dist/core/skills/ai-dlc/artifact-path-grammar.md"
printf 'fx-mod mid\n'   > "$SU/dist/core/fixtures/fx-mod/run.sh"
printf 'fx-add mid\n'   > "$SU/dist/core/fixtures/fx-add/run.sh"
printf 'fx-edit mid\n'  > "$SU/dist/core/fixtures/fx-edit/run.sh"
chmod 755 "$SU/dist/core/session-driver/modeflip.sh" "$SU/dist/core/session-driver/modeneed.sh"
SU_MID="$(su_commit mid)"

printf '0.3.0\n'          > "$SU/dist/VERSION"
printf 'carried theirs\n' > "$SU/dist/core/rules/carried.md"
printf 'edited theirs\n'  > "$SU/dist/core/rules/edited.md"
printf 'steady theirs\n'  > "$SU/dist/core/rules/steady.md"
printf 'indexed theirs\n' > "$SU/dist/core/rules/indexed.md"
printf 'added theirs\n'   > "$SU/dist/core/rules/added.md"
printf 'grammar theirs\n' > "$SU/dist/core/skills/ai-dlc/artifact-path-grammar.md"
printf 'fx-mod theirs\n'  > "$SU/dist/core/fixtures/fx-mod/run.sh"
printf 'fx-add theirs\n'  > "$SU/dist/core/fixtures/fx-add/run.sh"
printf 'fx-edit theirs\n' > "$SU/dist/core/fixtures/fx-edit/run.sh"
rm -f "$SU/dist/core/rules/doomed.md"
SU_THEIRS="$(su_commit theirs)"

# Committed at no ref, present only in the index. See `indexed.md` above.
printf 'indexed STAGED\n' > "$SU/dist/core/rules/indexed.md"
git -C "$SU/dist" add core/rules/indexed.md >/dev/null 2>&1

# A TREE sha resolves as an OBJECT and not as a COMMIT, and `<tree>:<path>` resolves a blob
# perfectly well -- so it is the input that separates the shipped `^{commit}` guard from its
# absence. An all-zeros sha cannot do that job: `blob_hash` answers MISSING for it either way.
SU_TREE="$(git -C "$SU/dist" rev-parse "${SU_MID}^{tree}")"

# Writes NO stamp. `$SU/nostamp` is this tree with nothing else done to it, and `$SU/cons` gets
# whichever stamp the arm under test needs; the two are byte-identical apart from that one file,
# so the gate differential below is the stamp read and nothing else.
su_seed_cons() {
  printf 'carried mid\n'       > "$1/.claude/rules/carried.md"
  printf 'edited LOCAL EDIT\n' > "$1/.claude/rules/edited.md"
  printf 'steady base\n'       > "$1/.claude/rules/steady.md"
  printf 'indexed STAGED\n'    > "$1/.claude/rules/indexed.md"
  printf 'added mid\n'         > "$1/.claude/rules/added.md"
  printf 'doomed mid\n'        > "$1/.claude/rules/doomed.md"
  printf 'grammar mid\n'       > "$1/.claude/skills/ai-dlc/artifact-path-grammar.md"
  printf 'fx-mod mid\n'        > "$1/tests/fixtures/fx-mod/run.sh"
  printf 'fx-add mid\n'        > "$1/tests/fixtures/fx-add/run.sh"
  printf 'fx-edit LOCAL EDIT\n' > "$1/tests/fixtures/fx-edit/run.sh"
  printf 'driver body\n' > "$1/.claude/session-driver/modeflip.sh"; chmod 755 "$1/.claude/session-driver/modeflip.sh"
  printf 'driver body\n' > "$1/.claude/session-driver/modeneed.sh"; chmod 644 "$1/.claude/session-driver/modeneed.sh"
  printf '#!/usr/bin/env bash\n# invokes no scripts/ai-dlc/ validator, so the gating set is empty\nexit 0\n' \
    > "$1/.githooks/pre-push"; chmod 755 "$1/.githooks/pre-push"
}
su_seed_cons "$SU/cons"
su_seed_cons "$SU/nostamp"

su_stamp() { # su_stamp <skill_commit> ; `-` removes the stamp, `+` writes one with no such field
  case "$1" in
    -) rm -f "$SU/cons/.claude/.ai-dlc-version" ;;
    +) printf 'version: 0.1.0\ncommit: %s\nskill_version: 0.2.0\n' "$SU_BASE" \
         > "$SU/cons/.claude/.ai-dlc-version" ;;
    *) printf 'version: 0.1.0\ncommit: %s\nskill_version: 0.2.0\nskill_commit: %s\n' "$SU_BASE" "$1" \
         > "$SU/cons/.claude/.ai-dlc-version" ;;
  esac
}

su_buckets() { # su_buckets <preclassify> <consumer> -> "<core-path>=<bucket>," sorted
  bash "$1" "$SU/dist" "$SU_BASE" "$SU_THEIRS" "$2" 2>/dev/null |
    awk -F'\t' '$2 ~ /^core\// {print $2 "=" $4}' | sort | tr '\n' ','
}

# Composed cell by cell rather than written out eight times: every expectation below differs from
# SU_LIVE in one or two cells, and spelling each set in full hides which cell a mutant moved.
SU_A_ADD='core/rules/added.md=UPSTREAM-ONLY-ADD,'
SU_A_CL='core/rules/added.md=BOTH-ADDED->CLASSIFY,'
SU_CA_UO='core/rules/carried.md=UPSTREAM-ONLY,'
SU_CA_CL='core/rules/carried.md=BOTH-CHANGED->CLASSIFY,'
SU_DO='core/rules/doomed.md=UPSTREAM-DELETED+consumer-modified->CLASSIFY,'
SU_ED_CL='core/rules/edited.md=BOTH-CHANGED->CLASSIFY,'
SU_IX_CL='core/rules/indexed.md=BOTH-CHANGED->CLASSIFY,'
SU_ST='core/rules/steady.md=UPSTREAM-ONLY,'
SU_MF_OK='core/session-driver/modeflip.sh=ALREADY-AT-THEIRS,'
SU_MN='core/session-driver/modeneed.sh=UPSTREAM-ONLY,'
SU_GR_CL='core/skills/ai-dlc/artifact-path-grammar.md=BOTH-CHANGED->CLASSIFY,'
# The fixture cells sort FIRST (`core/fixtures/` < `core/rules/`), so each set opens with them.
SU_FA_ADD='core/fixtures/fx-add/run.sh=UPSTREAM-ONLY-ADD,'
SU_FA_CL='core/fixtures/fx-add/run.sh=BOTH-ADDED->CLASSIFY,'
SU_FE_CL='core/fixtures/fx-edit/run.sh=BOTH-CHANGED->CLASSIFY,'
SU_FM_UO='core/fixtures/fx-mod/run.sh=UPSTREAM-ONLY,'
SU_FM_CL='core/fixtures/fx-mod/run.sh=BOTH-CHANGED->CLASSIFY,'
SU_FX_LIVE="${SU_FA_ADD}${SU_FE_CL}${SU_FM_UO}"                  # the disjunct reaches both fixture positives
SU_FX_INERT="${SU_FA_CL}${SU_FE_CL}${SU_FM_CL}"                  # no fixture is exempted
SU_TAIL="${SU_DO}${SU_ED_CL}${SU_IX_CL}${SU_ST}${SU_MF_OK}${SU_MN}${SU_GR_CL}"
SU_LIVE="${SU_FX_LIVE}${SU_A_ADD}${SU_CA_UO}${SU_TAIL}"          # both branch arms reach their subject
SU_INERT="${SU_FX_INERT}${SU_A_CL}${SU_CA_CL}${SU_TAIL}"         # the predicate is unreachable

# PRECONDITION. The mode seed is the whole subject of the ordering mutant, and git records a mode
# only if the filesystem carried one -- a tree where both refs read 100644 makes that mutant
# unkillable and reads exactly like a mutant that was scored.
ss_assert "su-seed-mode" \
  "$(git -C "$SU/dist" ls-tree "$SU_BASE" -- core/session-driver/modeflip.sh | cut -d' ' -f1)->$(git -C "$SU/dist" ls-tree "$SU_THEIRS" -- core/session-driver/modeflip.sh | cut -d' ' -f1)" \
  "100644->100755" "the seeded mode really flips base->theirs, so ALREADY-AT-THEIRS has a subject"

# PRECONDITION. The staged blob is the index hazard's only subject, and a `git add` that silently
# did nothing would leave the index answering THEIRS -- a value an earlier arm already claims.
ss_assert "su-seed-index" \
  "$(git -C "$SU/dist" rev-parse -q --verify ':core/rules/indexed.md')" \
  "$(git -C "$SU/dist" hash-object "$SU/cons/.claude/rules/indexed.md")" \
  "the dist INDEX holds the consumer's bytes for indexed.md at no ref at all"
ss_assert "su-seed-index-control" \
  "$(git -C "$SU/dist" rev-parse -q --verify ":core/rules/indexed.md" 2>/dev/null | grep -cx "$(git -C "$SU/dist" rev-parse "${SU_THEIRS}:core/rules/indexed.md")")" \
  "0" "...and it is NOT the blob at theirs, so a match on it can only have come from the index"

# PRECONDITION FOR THE SCOPING NEGATIVE. `artifact-path-grammar.md` separates the shipped arm from
# an unscoped one ONLY if it is genuinely outside the machinery set while every other seeded path
# is inside it. Both halves are derived from the shipped function rather than read off the
# manifest by eye, and both are asserted, because an arm that named a machinery path by mistake
# would score the unscoped mutant as surviving and read as a coverage gap.
#
# LOADED THE WAY THE GATE LOADS IT, out of a directory holding preclassify's siblings, and NOT by
# eval-ing into this shell. `machinery_paths()` resolves its manifest as `$(dirname "$0")/…`, and
# `$0` is not assignable — an eval here reads THIS fixture's directory, finds no setup-sites.md,
# returns EMPTY, and both arms below then score a zero that means nothing. Measured: the first cut
# did exactly that, and only the control arm caught it.
mkdir -p "$SU/mach"
sg_copy "$SU/mach" preclassify.sh setup-sites.md
cat > "$SU/mach/list-machinery.sh" <<'MACHEOF'
DIST="$1"; BASE="$2"; THEIRS="$3"
eval "$(awk '/^machinery_paths\(\) \{/,/^\}/' "$(dirname "$0")/preclassify.sh")"
machinery_paths
MACHEOF
SU_MACH="$(bash "$SU/mach/list-machinery.sh" "$SU/dist" "$SU_BASE" "$SU_THEIRS" 2>/dev/null)"
ss_assert "su-seed-scope" \
  "$(printf '%s\n' "$SU_MACH" | grep -cx 'core/skills/ai-dlc/artifact-path-grammar.md')" "0" \
  "the scoping near-miss is NOT machinery, so only the is_machinery conjunct can separate it"
ss_assert "su-seed-scope-control" \
  "$(printf '%s\n' "$SU_MACH" | grep -cx 'core/rules/carried.md')" "1" \
  "...and the carried path IS, so that zero is a membership decision rather than an empty set"
ss_assert "su-seed-fx-scope" \
  "$(printf '%s\n' "$SU_MACH" | grep -c '^core/fixtures/')" "0" \
  "no seeded fixture file is machinery, so only the core/fixtures disjunct can exempt one"

# THE POSITIVES AND THEIR THREE NEGATIVES, ONE EXACT SET, ONE RUN. Both branch arms, the D-branch
# deliberate absence, the bytes near-miss and the membership near-miss are all in this one cell
# comparison.
su_stamp "$SU_MID"
ss_assert "su-carried" "$(su_buckets "$SU_PC" "$SU/cons")" "$SU_LIVE" \
  "M and A both suppress a copy identical to the distribution at the stamp's skill_commit, while a real edit, a non-machinery path and a deleted path in the same tree all still reach ->CLASSIFY"

# THE THREE GUARDS ON THE STAMP READ, EACH WITH ITS OWN SUBJECT. In every one of them the arms must
# be unreachable and every OTHER bucket unchanged -- which is why the whole set is asserted rather
# than the two cells. A guard that also moved `steady.md` or `modeflip.sh` would be a regression
# wearing the shape of a fix.
ss_assert "su-guard-nostamp" "$(su_buckets "$SU_PC" "$SU/nostamp")" "$SU_INERT" \
  "no stamp at all: nothing to read, so both arms are inert and every other bucket is untouched"
su_stamp +
ss_assert "su-guard-nofield" "$(su_buckets "$SU_PC" "$SU/cons")" "$SU_INERT" \
  "a stamp with no skill_commit field -- the ordinary pre-split shape -- is inert too"
su_stamp "$SU_BASE"
ss_assert "su-guard-eqbase" "$(su_buckets "$SU_PC" "$SU/cons")" "$SU_INERT" \
  "skill_commit == commit: no self-update hop ran, so the question collapses into the base_h arm"
su_stamp "$SU_TREE"
ss_assert "su-guard-unresolvable" "$(su_buckets "$SU_PC" "$SU/cons")" "$SU_INERT" \
  "a skill_commit this distribution cannot resolve to a COMMIT compares against nothing"

# --- THE GATE GOES QUIET WITH NO CHANGE TO ITS OWN ARM --------------------------------
# The filing named arm C, and arm C's filter is not what was wrong. These two runs are the same
# gate over the same tree, differing only in whether the consumer's stamp records the ref.
su_stamp "$SU_MID"
SU_GATE_MID="$(bash "$GATE" "$SU/dist" "$SU_BASE" "$SU_THEIRS" "$SU/cons" 2>&1)"
SU_GATE_NO="$(bash "$GATE" "$SU/dist" "$SU_BASE" "$SU_THEIRS" "$SU/nostamp" 2>&1)"

ss_assert "su-gate-quiet" "$(su_carry "$SU_GATE_MID")" \
  'core/rules/doomed.md,core/rules/edited.md,core/rules/indexed.md,' \
  "both carried paths drop out of the advisory while the edited one, the deleted one and the non-machinery one behave exactly as before"
ss_assert "su-gate-differential" "$(su_carry "$SU_GATE_NO")" \
  'core/rules/added.md,core/rules/carried.md,core/rules/doomed.md,core/rules/edited.md,core/rules/indexed.md,' \
  "...and the SAME gate on a consumer with no stamp still carries both, so the quiet above is the stamp read and not a gate that went silent"

# THE ZERO CARRIES ITS CONTROL. A gate emitting nothing satisfies the absence above identically.
ss_assert "su-gate-verdict" \
  "$(printf '%s\n' "$SU_GATE_MID" | awk -F'\t' \
      '$1 == "SELF-UPDATE-OK" || $1 == "SELF-UPDATE-DEFER" || $1 == "SELF-UPDATE-UNDECIDED" {print $1}' \
      | sort -u | tr '\n' ',')" \
  "SELF-UPDATE-OK," "...and it still emits its own verdict, so the missing CARRY rows are a decision rather than a dead gate"

fi
if sg vr; then
# --- THE VERDICT RECORD: an autonomous decision that leaves an artifact ------------------
#
# Step 2 cuts a branch, writes the machinery slice, pushes and auto-merges with no operator.
# Until the record existed the only trace of the DECISION was the model's own PR-body prose, and
# `self-update-fixtures.sh` now REFUSES to run a fixture without a matching `# verdict: OK`
# record for its own range -- so a gate that silently stops recording turns every self-update
# into a refusal, and one that records the WRONG rows turns the runner's join into a rubber stamp.
#
# ITS OWN CONSUMER COPY PER WORLD, and that is a counting requirement rather than tidiness. Every
# gate invocation above has already written a record into whichever consumer it was handed, so
# `$CONS` holds an unknown number of them by the time this section runs; an arm asserting "exactly
# one" against that directory would be asserting about the whole fixture's history.


VR_C1="$(vr_cons c1)"
bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$VR_C1" > "$VR/c1.out" 2> "$VR/c1.err"
VR_REC1="$(vr_newest "$VR_C1")"

ss_assert "rec-written" "$(vr_n "$VR_C1")" "1" \
  "one classify run leaves exactly one record under the consumer's _bmad-output/ai-dlc-update"

# THE ROWS ARE THE STDOUT ROWS, BYTE FOR BYTE, and `cmp -s` is the arm rather than a row count.
# A second `printf` spelling the record's copy is a second grammar with nothing comparing the two:
# it agrees on the day it is written and drifts the first time a field gains a tab or a verdict
# gains a name. PRESENCE-shaped -- a record that was never written extracts to nothing and fails
# this outright, so a gate that stopped recording cannot pass it.
if [ -n "$VR_REC1" ]; then grep '^SELF-UPDATE-' "$VR_REC1" > "$VR/c1.rows" 2>/dev/null || : > "$VR/c1.rows"
else : > "$VR/c1.rows"; fi
ss_assert "rec-rows-identical" \
  "$(cmp -s "$VR/c1.rows" "$VR/c1.out" && printf identical || printf differ)|$(grep -c . "$VR/c1.out" || true)" \
  "identical|6" \
  "the recorded rows are byte-identical to stdout, and the run really did emit rows -- a gate emitting nothing satisfies an equality of two empty files"

# THE TRAILER IS DERIVED FROM THE ROWS. This seed DEFERS (asserted at the top of this fixture by
# the gate-defer.sh row), and the row count is taken from stdout at run time rather than written
# out here, so a gate that emits a different number of rows moves this cell instead of hiding
# behind a literal that happened to stay true.
ss_assert "rec-trailer" \
  "$(sed -n 's/^# verdict: *//p' "${VR_REC1:-/dev/null}" | head -1)|$(sed -n 's/^# rows: *//p' "${VR_REC1:-/dev/null}" | head -1)" \
  "DEFER|$(grep -c . "$VR/c1.out" || true)" \
  "the trailer's verdict is the rows' verdict (any DEFER wins) and its count is the number of rows emitted"

# THE RANGE ALONE DOES NOT IDENTIFY THE ANSWER, WHICH IS WHY THE RECORD NAMES ITS INPUTS.
# Measured: the same gate command flips DEFER to OK once step 2 has written the slice, because
# the differential runs the consumer's CURRENT copy of each gating script against the incoming
# one and the write replaces the current copy. A record keyed on base/theirs alone therefore
# accepts a post-write re-run as an approval of the pre-write question -- a record of INTENT
# rather than of the decision.
#
# THE DIGESTS ARE ASSERTED AGAINST `git hash-object` OF THE FILES THEMSELVES, not against a list
# spelled here: a hand-written expectation would go vacuous the release the seed gains a script,
# and the property is that the record agrees with the TREE.

# THE EXACT PATH SET, DERIVED FROM THE SEEDED TREE rather than spelled here: a literal list goes
# vacuous the release the seed gains a script, and the property is that the record covers the
# consumer files this verdict could read. The seed's machinery set over this miniature
# distribution is its `core/scripts/`, which `map_consumer` sends to `scripts/ai-dlc/`, so the
# union with the hook's named set is exactly the consumer's own script directory.
ss_assert "rec-inputs-set" "$(vr_in "$VR_REC1" | awk -F'\t' '{print $1}' | sort | tr '\n' ',')" \
  "$( { printf '.claude/.ai-dlc-applying\n.githooks/pre-push\n'
        ls "$VR_C1/scripts/ai-dlc" | sed 's|^|scripts/ai-dlc/|'; } | sort | tr '\n' ',')" \
  "one input line per consumer file the verdict could read: the hook, the interrupted-apply marker, and every script the hook names or the machinery set covers"

# THE STAMP IS NOT AN INPUT, AND ITS ABSENCE IS A DECISION RATHER THAN AN OVERSIGHT. Step 2
# rewrites `.claude/.ai-dlc-version` between this gate and the runner by design, so a row for it
# could never match at read time and would refuse every legitimate self-update. It also has no
# core origin, so the theirs-blob acceptance the other rows rely on cannot reach it.
ss_assert "rec-input-no-stamp" "$(vr_in "$VR_REC1" | awk -F'\t' '$1 == ".claude/.ai-dlc-version"' | grep -c .)" \
  "0" "the stamp step 2 rewrites mid-cycle is deliberately NOT recorded"
# ...AND THAT ZERO IS ABOUT THE STAMP, NOT ABOUT THE GATE READING THE `.claude/` DIRECTORY AT
# ALL: its sibling marker in the same directory IS recorded, in the same run.
ss_assert "rec-input-no-stamp-control" \
  "$(vr_in "$VR_REC1" | awk -F'\t' '$1 == ".claude/.ai-dlc-applying"' | grep -c .)" \
  "1" "...while the marker beside it in the same directory IS, so the zero above is that file and not the directory"

# COLUMN 3 IS THE CORE PATH, AND IT IS WHAT LETS THE RECORD SURVIVE STEP 2'S OWN WRITE. The
# digests are taken at gate time and the reader hashes at runner time, with the slice written in
# between; without a core path the reader has no theirs blob to accept the moved file against and
# refuses every legitimate self-update.
ss_assert "rec-input-core-col" \
  "$(vr_in_c "$VR_REC1" '.githooks/pre-push')|$(vr_in_c "$VR_REC1" 'scripts/ai-dlc/gate-defer.sh')|$(vr_in_c "$VR_REC1" '.claude/.ai-dlc-applying')" \
  "core/git-hooks/pre-push|core/scripts/gate-defer.sh|-" \
  "each row names the CORE path its consumer path maps from, and a file with no core origin carries a literal -"

# THE FALLBACK HOOK IS THE ONLY `-` IN COLUMN 1, and its column 3 is fixed. A consumer with no
# hook of its own is judged against the distribution's copy, which is not under the consumer root
# at all — so the reader is told where to look rather than left to resolve a consumer path that
# does not exist. Its own consumer, because $VR_C1 has a hook.
VR_NH="$(vr_cons nohook)"; rm -rf "$VR_NH/.githooks"
bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$VR_NH" >/dev/null 2>&1
VR_NHR="$(vr_newest "$VR_NH")"
ss_assert "rec-input-fallback-hook" \
  "$(vr_in "$VR_NHR" | awk -F'\t' '$1 == "-" {print $3}' | tr '\n' ',')" \
  "core/git-hooks/pre-push," \
  "a consumer with no hook records the distribution's fallback as a - row whose core path is the hook, and nothing else takes a - column 1"
# CONTROL: the consumer that HAS a hook produces no `-` row at all, so the row above is the
# fallback and not a shape every record carries.
ss_assert "rec-input-fallback-control" \
  "$(vr_in "$VR_REC1" | awk -F'\t' '$1 == "-"' | grep -c .)" "0" \
  "...and a consumer with its own hook has no - row, so column 1 marks the distribution read and only that"

# THE HOOK IS THE INPUT THE WHOLE GATING SET IS DERIVED FROM. Measured by the adversary: writing
# the hook alone flips OK to DEFER, and writing the scripts alone flips DEFER to OK.
ss_assert "rec-input-hook" "$(vr_in_h "$VR_REC1" '.githooks/pre-push')" \
  "$(git hash-object "$VR_C1/.githooks/pre-push")" \
  "the pre-push hook the gating set was derived from is recorded at its exact content digest"

# EVERY SCRIPT THE DIFFERENTIAL RAN AS THE CURRENT SIDE, and the one it did NOT run is here too:
# which scripts get rows is derived from the hook, so a record holding only the row-producing
# subset could not tell a hook that stopped naming a script from a script that stopped changing.
ss_assert "rec-input-current-side" \
  "$(vr_in_h "$VR_REC1" 'scripts/ai-dlc/gate-defer.sh')|$(vr_in_h "$VR_REC1" 'scripts/ai-dlc/unchanged.sh')" \
  "$(git hash-object "$VR_C1/scripts/ai-dlc/gate-defer.sh")|$(git hash-object "$VR_C1/scripts/ai-dlc/unchanged.sh")" \
  "a script that produced a DEFER row and one the pull never changed are both recorded -- the hook's membership is itself an input"

# AN ABSENT INPUT IS RECORDED AS ABSENT, NOT OMITTED. `.ai-dlc-applying` decides whether the
# SAFE-STOP acquittal is withheld, so its ARRIVAL changes the answer; an omitted line cannot
# express "this file was not there when the verdict was taken".
ss_assert "rec-input-absent" "$(vr_in_h "$VR_REC1" '.claude/.ai-dlc-applying')" "ABSENT" \
  "a file whose absence the verdict depended on is recorded as ABSENT rather than left out"

# THE DIGEST MOVES WITH THE FILE, which is the whole property. Editing a recorded input after the
# run makes the record disagree with the tree -- and the runner refuses on that disagreement.
printf '#!/usr/bin/env bash\n# edited after the verdict was taken\nexit 0\n' > "$VR_C1/.githooks/pre-push"
ss_assert "rec-input-detects-edit" \
  "$([ "$(vr_in_h "$VR_REC1" '.githooks/pre-push')" = "$(git hash-object "$VR_C1/.githooks/pre-push")" ] && printf still-matches || printf diverged)" \
  "diverged" \
  "editing a recorded input after the run makes the record disagree with the tree, which is the state the runner must refuse"
# CONTROL, IN THE SAME BREATH: an input NOT edited still matches, so the arm above reads the file
# rather than reporting divergence for everything.
ss_assert "rec-input-detects-edit-control" \
  "$([ "$(vr_in_h "$VR_REC1" 'scripts/ai-dlc/gate-defer.sh')" = "$(git hash-object "$VR_C1/scripts/ai-dlc/gate-defer.sh")" ] && printf still-matches || printf diverged)" \
  "still-matches" \
  "...while an untouched input still matches, so the divergence above is that one file and not the whole record"

# THE JOIN KEYS THE RUNNER READS. `self-update-fixtures.sh` compares FULL resolved shas, so a
# header carrying the caller's argument strings would let a short sha and its long form read as
# two different ranges. Derived here from the same rev-parse the runner uses.
ss_assert "rec-shas" \
  "$(sed -n 's/^# base-sha: *//p' "${VR_REC1:-/dev/null}" | head -1)|$(sed -n 's/^# theirs-sha: *//p' "${VR_REC1:-/dev/null}" | head -1)" \
  "$(git -C "$DIST" rev-parse "${BASE}^{commit}")|$(git -C "$DIST" rev-parse "${THEIRS}^{commit}")" \
  "the header carries the FULL resolved shas of both endpoints, which is what the runner joins on"

# THE STAMP AS THIS GATE SAW IT. Step 2 advances `skill_commit` to `theirs` before it invokes
# the runner, so the runner cannot learn the value from the stamp and the record is its only
# carrier; `self-update-fixtures.sh`'s PRE-WRITTEN arm reads this field to tell a legitimate
# split stamp from a gate re-run on an already-written tree.
#
# BOTH DIRECTIONS ARE SEEDED, AND THE PAIR IS THE ARM. The base consumer this fixture builds
# carries NO stamp, so a single arm here would only ever exercise the `-` path -- which is the
# value a gate that never learned to read the stamp also produces, and the two would be
# indistinguishable. The stamped world is constructed for that reason.
VR_SK_C1="$(vr_cons skc)"
mkdir -p "$VR_SK_C1/.claude"
printf 'version: 1.0.0\ncommit: %s\nskill_version: 1.1.0\nskill_commit: %s\n' \
  "$BASE" "$BASE" > "$VR_SK_C1/.claude/.ai-dlc-version"
bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$VR_SK_C1" > "$VR/skc.out" 2> "$VR/skc.err"
VR_SK_REC="$(vr_newest "$VR_SK_C1")"
# THE VALUE, PEELED, not the line count. An arm counting the line passes on a gate writing `-`
# forever -- the acquittal-free direction, which reads exactly like this working.
ss_assert "rec-skill-commit" \
  "$(sed -n 's/^# skill-commit: *//p' "${VR_SK_REC:-/dev/null}" | head -1)" \
  "$(git -C "$DIST" rev-parse "${BASE}^{commit}")" \
  "the header carries the consumer's skill_commit, PEELED, as the gate saw it -- the runner's only honest source for it"

# AND `-` WHERE THERE IS NO STAMP TO READ, rather than an omitted line. A reader keyed on a
# prefix cannot tell an absent line from an unparseable one, and `-` is a value that matches no
# blob, so an unreadable stamp yields the STRICT comparison rather than a lenient one. `$VR_C1`
# is the unstamped world -- the seed writes no stamp into it, which is asserted here rather than
# assumed, because a seed that GAINS one would make this arm silently test the other case.
ss_assert "rec-skill-commit-absent" \
  "$([ -f "$VR_C1/.claude/.ai-dlc-version" ] && printf 'stamped|' || printf 'no-stamp|')$(sed -n 's/^# skill-commit: *//p' "${VR_REC1:-/dev/null}" | head -1)" \
  "no-stamp|-" \
  "a consumer with no stamp records '-', so the field is always present and always comparable"

# A SPLIT STAMP, `commit:` at THEIRS and `skill_commit:` at BASE. In `$VR_SK_C1` both fields name
# BASE, so a gate reading `commit:` in place of `skill_commit:` records the same value there; here
# it would record THEIRS, and only this world tells the two fields apart.
VR_CTL_C="$(vr_cons skcctl)"
mkdir -p "$VR_CTL_C/.claude"
printf 'version: 1.0.0\ncommit: %s\nskill_version: 1.1.0\nskill_commit: %s\n' \
  "$THEIRS" "$BASE" > "$VR_CTL_C/.claude/.ai-dlc-version"
bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$VR_CTL_C" > "$VR/skcctl.out" 2> "$VR/skcctl.err"
vr_ctl_rec="$(vr_newest "$VR_CTL_C")"
VR_CTL_SKC="$(sed -n 's/^# skill-commit: *//p' "${vr_ctl_rec:-/dev/null}" | head -1)"
ss_assert "rec-skc-split-stamp" \
  "$VR_CTL_SKC" \
  "$(git -C "$DIST" rev-parse "${BASE}^{commit}")" \
  "on a split stamp (commit THEIRS, skill_commit BASE) the header carries skill_commit, not commit"

# THE PATH REACHES THE CALLER ON STDERR, because stdout is the TSV contract and every caller of
# this gate parses it by field. A record nobody can name is a record nobody commits.
ss_assert "rec-stderr-path" "$(sed -n 's/^record: *//p' "$VR/c1.err" | head -1)" "$VR_REC1" \
  "the record's path is announced on stderr, so step 2 can commit the file it just produced"
ss_assert "rec-stdout-tsv-only" \
  "$(awk '!/^SELF-UPDATE-/ {n++} END{print n+0}' "$VR/c1.out")" "0" \
  "...and NOTHING non-TSV reached stdout, so the announcement cannot be parsed as a row"

# NO RECORD UNDER --safe-stop. That mode prints a REF for the caller to substitute into a
# command; a record written there would name a candidate the operator never asked about.
VR_C2="$(vr_cons c2)"
bash "$GATE" --safe-stop "$DIST" "$BASE" "$THEIRS" "$VR_C2" >/dev/null 2>&1
ss_assert "rec-safestop-quiet" "$(vr_n "$VR_C2")" "0" \
  "--safe-stop writes no record at all"
# ...AND THAT ZERO IS A DECISION, NOT A CONSUMER THAT CANNOT BE WRITTEN TO. Same tree, same
# directory, one classify: a permissions problem would produce the same zero above.
bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$VR_C2" >/dev/null 2>&1
ss_assert "rec-safestop-control" "$(vr_n "$VR_C2")" "1" \
  "...and a classify against the SAME consumer records normally, so the zero above is the mode and not the tree"

# EXACTLY ONE RECORD PER TOP-LEVEL CLASSIFY, EVEN WHEN THE VERDICT SPAWNS A WALK. The seed above
# cannot see this: its range holds no INTERMEDIATE release, so `advise_safe_stop` classifies
# nothing. The $SS world does -- base..r2 carries r1 -- so a DEFER there really does spawn a
# nested classify, and without the guard that child writes a record of its OWN range which then
# becomes the newest one the runner reads.
#
# WHAT CARRIES THE PROPERTY IS THE `export` BEFORE THE WALK'S LOOP, not the write site. The child
# is a separate `bash` process; a guard the parent evaluates says nothing about what the child
# does, and only an EXPORTED variable reaches it. The mutant below is keyed on that export for
# that reason, and it is what proves this arm has a subject at all.
ss_stamp -; ss_marker off
VR_SS="$VR/sscons"; rm -rf "$VR_SS"; cp -R "$SS/cons" "$VR_SS"; rm -rf "$VR_SS/_bmad-output"
# PRECONDITION: the walk must actually have a candidate to classify, or the arm below counts one
# record because nothing nested ran and the guard was never exercised.
ss_assert "rec-nested-pre" "$(bash "$GATE" --safe-stop "$SS/dist" "$SS_BASE" "$SS_R2" "$SS/cons" 2>/dev/null)" \
  "$SS_R1" "the walk this DEFER spawns really does classify an intermediate candidate"
bash "$GATE" "$SS/dist" "$SS_BASE" "$SS_R2" "$VR_SS" >/dev/null 2>&1
ss_assert "rec-nested-one" "$(vr_trailers "$VR_SS")" "1" \
  "a DEFER that spawns a --safe-stop walk still leaves exactly ONE recorded verdict, the top-level one"

# AN UNRECORDABLE VERDICT IS UNDECIDED. The runner's doctrine for a join it could not run is a
# refusal; the classifier's half of that answer is a row, not a silent OK.
VR_C3="$(vr_cons c3)"
mkdir -p "$VR_C3/_bmad-output"; chmod 500 "$VR_C3/_bmad-output"
ss_assert "rec-unwritable-pre" "$([ -w "$VR_C3/_bmad-output" ] && printf writable || printf refused)" "refused" \
  "the seeded consumer's _bmad-output really does refuse a write, so the row below is the gate reading a failure"
VR_U="$(bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$VR_C3" 2>/dev/null)"
ss_assert "rec-unwritable-row" \
  "$(printf '%s\n' "$VR_U" | awk -F'\t' '$1=="SELF-UPDATE-UNDECIDED" && $3 ~ /could not be RECORDED/ {print $2; exit}')" \
  "$VR_C3/_bmad-output/ai-dlc-update" \
  "an unwritable record directory produces an UNDECIDED row naming it, rather than a verdict with no artifact"
chmod 700 "$VR_C3/_bmad-output"
# CONTROL, ONE PROPERTY APART: the same consumer with the mode restored emits no such row.
ss_assert "rec-unwritable-control" \
  "$(bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$VR_C3" 2>/dev/null | awk -F'\t' '$3 ~ /could not be RECORDED/' | grep -c .)" \
  "0" "...and with the directory writable that row is gone, so it reads the failure and not every run"

# --- A GATE THAT CANNOT READ ITS OWN RANGE MUST NOT RETURN OK ----------------------------
#
# Measured against this seed before the guard existed: `self-update-gate.sh <dist> <base>
# deadbeefcafe <cons>` printed `SELF-UPDATE-OK - this pull changes no core/scripts/ path`, and so
# did a bogus BASE. `git diff --name-only bad..X` fails, `CHANGED` reads EMPTY, and the empty-diff
# terminal acquits; arms R1, R2 and the CARRY arm are silent for the same reason, so the output is
# byte-indistinguishable from a genuinely clean pull. The gate's own header already said a gate
# that cannot read its own subject must not return OK.
#
# EACH RUN IS SCORED AS A TUPLE, not as a presence. `und=` alone cannot tell a guard that reads
# the ref from one that reports UNDECIDED unconditionally, and `ok=` alone cannot tell a refusal
# from a gate that emits nothing.
#
# ITS OWN CONSUMER, BUILT HERE. `$VR_C1` has had its hook REWRITTEN by the input-digest arm above
# — deliberately, since that arm's whole subject is a recorded input moving — and the hook decides
# the gating set, so no run below is made against it. `range-control` and `prewritten-control` ask about
# the seed's own consumer over the real range: that is c1's run, and `c1.out` was taken BEFORE the rewrite.
VR_RC="$(vr_cons rangecons)"
vr_range() { vr_range_of "$(bash "$1" "$4" "$2" "$3" "$VR_RC" 2>/dev/null)"; } # vr_range <gate> <base> <theirs> <dist>
vr_range_of() { # vr_range_of <captured gate output> -> "und=<n> f2=<first-undecided-subject> ok=<n>"
  local o="$1"
  printf 'und=%s f2=%s ok=%s\n' \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1=="SELF-UPDATE-UNDECIDED" {n++} END{print n+0}')" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1=="SELF-UPDATE-UNDECIDED" {print $2; exit}')" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1=="SELF-UPDATE-OK" {n++} END{print n+0}')"
}

# ONE RUN on an unresolvable THEIRS, in its own consumer: its rows are read here and its record by
# `range-recorded` below.
VR_C4="$(vr_cons c4)"
VR_OUT4="$(bash "$GATE" "$DIST" "$BASE" deadbeefcafe "$VR_C4" 2>/dev/null)"
ss_assert "range-bogus-theirs" "$(vr_range_of "$VR_OUT4")" \
  "und=1 f2=deadbeefcafe ok=0" \
  "an unresolvable THEIRS yields one UNDECIDED row NAMING that ref and no OK row at all"
ss_assert "range-bogus-base" "$(vr_range "$GATE" deadbeefcafe "$THEIRS" "$DIST")" \
  "und=1 f2=deadbeefcafe ok=0" \
  "and an unresolvable BASE likewise -- a guard on THEIRS alone leaves this one acquitting"
ss_assert "range-both-bogus" "$(vr_range "$GATE" nope-base nope-theirs "$DIST")" \
  "und=2 f2=nope-base ok=0" \
  "both endpoints are checked in one run, so a caller with two bad refs is told about both"

# A TREE OBJECT IS THE INPUT THAT SEPARATES `^{commit}` FROM A BARE EXISTENCE TEST, and it is the
# one a syntactically-valid-but-wrong sha actually looks like. A tree RESOLVES: `<tree>:<path>`
# reads blobs perfectly well, so before the peel this ref produced the full correct verdict set
# off a range endpoint that is not a commit at all. `deadbeefcafe` cannot make that distinction --
# it fails every test, so a guard written as `rev-parse -q --verify "$REF"` would pass on it and
# still admit the tree.
VR_TREE="$(git -C "$DIST" rev-parse "${THEIRS}^{tree}")"
ss_assert "range-tree-theirs" "$(vr_range "$GATE" "$BASE" "$VR_TREE" "$DIST")" \
  "und=1 f2=$VR_TREE ok=0" \
  "a THEIRS naming a TREE is refused: it resolves as an object, so only the ^{commit} peel can tell it from a range endpoint"

# THE CONTROL, AND IT IS THE ARM THAT SEPARATES A REFUSAL FROM A GATE THAT REFUSES EVERYTHING.
# The real range is the input the guard must NOT touch: it carries OK rows and exactly one
# UNDECIDED, gate-agree.sh's, which the differential arms at the top of this fixture already own.
VR_RANGE_GOT="$(vr_range_of "$(cat "$VR/c1.out")")"
ss_assert "range-control" "$VR_RANGE_GOT" \
  "und=1 f2=gate-agree.sh ok=2" \
  "the real range is untouched: two OK rows and the one UNDECIDED the differential produces"

# DIST IS NOT A REPOSITORY. Its own arm rather than a case of the ref check, because the two have
# different SUBJECTS: naming two perfectly good refs as unresolvable sends the operator after the
# range when the argument that is wrong is the path.
VR_NR="$VR/notarepo"; rm -rf "$VR_NR"; mkdir -p "$VR_NR"
ss_assert "range-not-a-repo" "$(vr_range "$GATE" "$BASE" "$THEIRS" "$VR_NR")" \
  "und=1 f2=$VR_NR ok=0" \
  "a DIST that is not a git repository is reported as ITSELF, once, with no OK row"

# THE REFUSAL IS STILL RECORDED. An UNDECIDED with no artifact is the same hole for the runner as
# an OK with no artifact, and the header must say which endpoint failed to resolve.
VR_REC4="$(vr_newest "$VR_C4")"
ss_assert "range-recorded" \
  "$(sed -n 's/^# theirs-sha: *//p' "${VR_REC4:-/dev/null}" | head -1)|$(sed -n 's/^# verdict: *//p' "${VR_REC4:-/dev/null}" | head -1)" \
  "unresolved|UNDECIDED" \
  "a refused range is recorded too, with the unresolvable endpoint marked rather than the line omitted"

# A RECORD WITH NO `# input:` LINE IS MALFORMED AND THE RUNNER REFUSES IT, so the earliest
# terminal must carry the inputs it could read. This is the refusal above -- it exits before any
# arm -- and it still names the hook and the marker.
ss_assert "range-recorded-inputs" \
  "$(vr_in "$VR_REC4" | awk -F'\t' '$1 == ".githooks/pre-push" {n++} END{print n+0}')|$(vr_in "$VR_REC4" | grep -c .)" \
  "1|2" \
  "the earliest terminal records the inputs it could read, so no record reaches the runner with an empty input set"

# --- A VERDICT TAKEN ON AN ALREADY-WRITTEN TREE ANSWERS A DIFFERENT QUESTION --------------
#
# Step 2's real order is: gate, WRITE the machinery slice (every gating script at theirs), run the
# derived fixtures, push. A gate run AFTER that write compares each script with ITSELF -- cur and
# new are the same bytes -- so every differential agrees and the equality arm reports OK. Measured
# on this seed: 2 DEFER rows before the write, 4 OK after, 2 DEFER again on revert. Nothing but
# the ORDER a human ran two commands in separated an honest verdict from that one.
#
# THE WRITE IS SIMULATED WITH THE DISTRIBUTION'S OWN BLOBS, not with invented content, because the
# property under test is byte-equality with theirs. Content of my own choosing would exercise a
# state step 2 never produces.
VR_PW="$(vr_cons prewritten)"
vr_write_slice() { # vr_write_slice <consumer> -- what step 2 writes: every CHANGED gating script at theirs
  local n
  for n in gate-pass gate-defer gate-broken gate-agree; do
    git -C "$DIST" show "${THEIRS}:core/scripts/${n}.sh" > "$1/scripts/ai-dlc/${n}.sh" 2>/dev/null
  done
}
# PRECONDITION. The simulation is only a simulation of step 2 if the bytes really land at theirs;
# a `git show` that silently wrote nothing would leave the tree at base and the arm below would
# pass for the reason it exists to refuse.
vr_write_slice "$VR_PW"
ss_assert "prewritten-pre" \
  "$(git hash-object "$VR_PW/scripts/ai-dlc/gate-defer.sh")" \
  "$(git -C "$DIST" rev-parse "${THEIRS}:core/scripts/gate-defer.sh")" \
  "the simulated write really put the consumer's copy at theirs, so the arm below has its subject"

vr_pw_scan_of() { # vr_pw_scan_of <captured gate output> -> "und=<n> ok=<n> pw=<n>"
  local o="$1"
  printf 'und=%s ok=%s pw=%s\n' \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1=="SELF-UPDATE-UNDECIDED" {n++} END{print n+0}')" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1=="SELF-UPDATE-OK" {n++} END{print n+0}')" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$3 ~ /ALREADY at theirs/ {n++} END{print n+0}')"
}

# FOUR GATING SCRIPTS, ALL AT THEIRS, ALL CHANGED IN THE RANGE: four UNDECIDED rows naming them
# and ZERO OK rows. The `pw=` cell is what separates this arm from a gate that went UNDECIDED for
# some other reason -- the range guard, an unreadable script, an empty machinery set all produce
# UNDECIDED too, and only this row's own wording says WHICH question could not be asked.
ss_assert "prewritten-refused" "$(vr_pw_scan_of "$(bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$VR_PW" 2>/dev/null)")" "und=4 ok=0 pw=4" \
  "a gate run after the slice was written refuses every gating script: cur and new are one file, so their agreement answers nothing"

# THE CONTROL, ONE PROPERTY APART. The same gate, the same range, a consumer whose copies are still at
# BASE -- c1's run, read from its stdout: the ordinary verdicts return untouched. Without this the arm
# above is satisfied by a gate that refuses everything.
VR_PWC_GOT="$(vr_pw_scan_of "$(cat "$VR/c1.out")")"
ss_assert "prewritten-control" "$VR_PWC_GOT" "und=1 ok=2 pw=0" \
  "...while the un-written consumer keeps its two OK rows and its one differential UNDECIDED, so the refusal reads the tree"

# --- THE NEAR-MISS THAT SITES THE SECOND CONJUNCT, IN ITS OWN MINIATURE DISTRIBUTION -----
#
# The second conjunct is `base blob != theirs blob`, and its subject is a script that IS in the
# gating set and whose content did NOT move. The main seed cannot express that, measured rather
# than assumed: `GATING` is `INVOKED` intersected with `git diff --name-only base..theirs --
# core/scripts/`, and `unchanged.sh` -- the obvious candidate -- is byte-identical at both refs,
# so the diff never lists it and the loop never reaches it. An arm aimed at it scores 0 whether
# the conjunct is there or not, which is how the first cut of this battery read a green mutant.
#
# A MODE-ONLY CHANGE IS THE INPUT THAT DISCRIMINATES. `git diff --name-only` lists a path whose
# mode moved 100644 -> 100755 while `rev-parse base:<p>` and `rev-parse theirs:<p>` return the
# SAME blob -- verified in this world below, because the whole arm rests on it. Such a script is
# in the gating set, its consumer copy equals theirs by construction, and only `base != theirs`
# separates it from a genuinely pre-written one.
PW="$(dirname "$DIST")/pw"
rm -rf "$PW"; mkdir -p "$PW/dist/core/scripts" "$PW/dist/core/rules" \
                       "$PW/cons/scripts/ai-dlc" "$PW/cons/.githooks"
git -C "$PW/dist" init -q
printf '0.1.0\n'            > "$PW/dist/VERSION"
printf 'pw machinery\n'     > "$PW/dist/core/rules/pw.md"
printf '#!/bin/sh\nexit 0\n' > "$PW/dist/core/scripts/moved.sh"
printf '#!/bin/sh\nexit 0\n' > "$PW/dist/core/scripts/modeonly.sh"
chmod 644 "$PW/dist/core/scripts/modeonly.sh"
git -C "$PW/dist" add -A >/dev/null 2>&1
git -C "$PW/dist" -c user.email=f@x -c user.name=f commit -qm base >/dev/null 2>&1
PW_BASE="$(git -C "$PW/dist" rev-parse HEAD)"
printf '0.2.0\n'                          > "$PW/dist/VERSION"
printf '#!/bin/sh\n# reworded\nexit 0\n'   > "$PW/dist/core/scripts/moved.sh"
chmod 755 "$PW/dist/core/scripts/modeonly.sh"
git -C "$PW/dist" add -A >/dev/null 2>&1
git -C "$PW/dist" -c user.email=f@x -c user.name=f commit -qm theirs >/dev/null 2>&1
PW_THEIRS="$(git -C "$PW/dist" rev-parse HEAD)"
# The consumer holds BOTH at theirs' content: the offender because step 2 wrote it, the near-miss
# because its content never moved. That is the whole point -- one property apart.
git -C "$PW/dist" show "${PW_THEIRS}:core/scripts/moved.sh"    > "$PW/cons/scripts/ai-dlc/moved.sh"
git -C "$PW/dist" show "${PW_THEIRS}:core/scripts/modeonly.sh" > "$PW/cons/scripts/ai-dlc/modeonly.sh"
printf '#!/usr/bin/env bash\nbash scripts/ai-dlc/moved.sh\nbash scripts/ai-dlc/modeonly.sh\n' \
  > "$PW/cons/.githooks/pre-push"
chmod +x "$PW/cons/.githooks/pre-push" "$PW/cons/scripts/ai-dlc"/*.sh

# PRECONDITION, AND THE ARM BELOW IS VACUOUS WITHOUT IT. A mode flip git did not record leaves
# the near-miss out of the gating set entirely, and its silence would then mean nothing.
ss_assert "prewritten-nm-seed" \
  "$(git -C "$PW/dist" diff --name-only "${PW_BASE}..${PW_THEIRS}" -- core/scripts/ | sort | tr '\n' ',')|$([ "$(git -C "$PW/dist" rev-parse "${PW_BASE}:core/scripts/modeonly.sh")" = "$(git -C "$PW/dist" rev-parse "${PW_THEIRS}:core/scripts/modeonly.sh")" ] && printf same-blob || printf moved)" \
  "core/scripts/modeonly.sh,core/scripts/moved.sh,|same-blob" \
  "the mode-only script IS in the range's changed set while its blob never moved, so it reaches the loop and only the second conjunct can excuse it"

# One run of this world; both arms below read it.
PW_OUT="$(bash "$GATE" "$PW/dist" "$PW_BASE" "$PW_THEIRS" "$PW/cons" 2>/dev/null)"
pw_rows_of() { # pw_rows_of <captured gate output> <script> -> "<status>|<pw-marker>"
  local o="$1"
  printf '%s|%s\n' \
    "$(printf '%s\n' "$o" | awk -F'\t' -v s="$2" '$2 == s {print $1; exit}')" \
    "$(printf '%s\n' "$o" | awk -F'\t' -v s="$2" '$2 == s && $3 ~ /ALREADY at theirs/ {print "pw"; exit}')"
}

ss_assert "prewritten-nm-offender" "$(pw_rows_of "$PW_OUT" moved.sh)" "SELF-UPDATE-UNDECIDED|pw" \
  "the script the range genuinely changed, held at theirs by the consumer, is refused"
ss_assert "prewritten-nearmiss" "$(pw_rows_of "$PW_OUT" modeonly.sh)" "SELF-UPDATE-OK|" \
  "...while the mode-only script beside it, at theirs for a reason the pull did not create, keeps its ordinary verdict"



# ONE ROW PER CONSUMER PATH, AND THE DEDUP IS LOAD-BEARING RATHER THAN COSMETIC. Two sites record
# a gating script: the hook-named loop and the machinery loop, which `map_consumer` sends to the
# same consumer path. Unmutated they emit BYTE-IDENTICAL rows -- same path, same digest, same core
# path -- and `sort -u` collapses them to one. A reader iterating rows would otherwise check the
# same file twice, and worse, two rows for one path that DISAGREED in any column would give it two
# answers with no rule for choosing. Measured on this seed: 8 lines, one per consumer file.
ss_assert "rec-inputs-unique" \
  "$(vr_in "$VR_REC1" | awk -F'\t' '{print $1}' | sort | uniq -d | grep -c .)" "0" \
  "no consumer path appears twice, so the two recording sites agree in every column and collapse"
# CONTROL: the dedup has a subject -- the machinery loop really does reach the same paths, so the
# zero above is agreement rather than a set the second site never touched.
# READ OFF `$CONS`, THE SEED'S OWN CONSUMER, AND NOT OFF `$VR_C1`. The edit-detection arm below
# REWRITES `$VR_C1`'s hook to a script naming nothing -- deliberately, that is its whole subject --
# and a hook naming no scripts intersects the machinery set in zero members, so this control would
# read `none` and fail while describing a tree nobody was asserting about.
# THE HOOK-NAME CLASS IS READ OUT OF THE GATE, never retyped here. An ASCII copy of it could not
# spell a hook-named `café.sh`, so the intersection below would come out short for exactly the
# names the gate's widened class records, and the two counts would disagree for a reason that is
# the fixture's. Extracted from the gate's own INVOKED line; an extraction that finds nothing is a
# broken fixture, not an empty hook.
VR_HOOK_CLASS="$(awk -v q="'" 'index($0,"INVOKED=\"$(grep -oE " q) == 1 { s = substr($0, length("INVOKED=\"$(grep -oE " q) + 1); e = index(s, q " \"$HOOK\""); if (e) print substr(s, 1, e - 1); exit }' "$GATE")"
VR_Q="'"; VR_QQ="'\"'\"'"
VR_HOOK_CLASS="${VR_HOOK_CLASS//$VR_QQ/$VR_Q}"
# PROBED BY WHAT IT CAPTURES, not by its spelling: the extracted class must take a non-ASCII hook
# name whole and stop at `;`. An extraction that found nothing reads the impossible default and
# captures 0; an ASCII class captures 0 too, which is the narrowing this replaced.
vr_cls_n="$(printf 'bash scripts/ai-dlc/caf\303\251.sh;\n' | grep -oE "${VR_HOOK_CLASS:-NO-CLASS-WAS-READ}" | grep -cx "scripts/ai-dlc/caf$(printf '\303\251').sh")" || vr_cls_n=0
ss_assert "rec-hook-class-read" "$vr_cls_n" "1" \
  "the hook-name class both intersections below use is the gate's own, extracted rather than retyped, and it spells a non-ASCII name"
ss_assert "rec-inputs-unique-control" \
  "$(bash "$MACHD/list-machinery.sh" "$DIST" "$BASE" "$THEIRS" 2>/dev/null \
     | sed -n 's|^core/scripts/||p' | sort -u \
     | grep -Fxf <(grep -oE "$VR_HOOK_CLASS" "$CONS/.githooks/pre-push" | sed 's|.*/||' | sort -u) \
     | grep -c . | awk '{print ($1 > 0) ? "overlap" : "none"}')" \
  "overlap" "...and the two recording sites really do overlap on some script, so the collapse is agreement rather than a set the second site never touched"

fi
if sg pl; then
# --- A SCRIPT A PRIOR SELF-UPDATE LANDED IS NOT ONE THIS CYCLE PRE-WROTE: THE `PL` MINIATURE ----
#
# The pre-written arm above refuses a consumer copy already at theirs, and its remedy is "re-run with
# the range the stamp names". A consumer whose PREVIOUS self-update wrote the script already did:
# step 2 passes the stamp's `commit`, which advances only at the gated apply, so base..theirs still
# spans the release that self-update took, and the copy is at theirs because that cycle wrote it.
# The gate acquits such a script (`landed by the prior self-update`) only when ALL six conjuncts
# hold: A1 the stamp's skill_commit peels to SK; A2 SK != theirs; A3 blob(SK) == the copy; A4 base
# <= SK <= theirs by ancestry; A5 no `.ai-dlc-applying`; A6 the copy is COMMITTED at HEAD. Every
# world below fails EXACTLY ONE conjunct, or none, and each conjunct has its own mutant.
#
# THE PW MINIATURE ABOVE CANNOT EXPRESS THIS, measured rather than assumed: it has no middle commit
# for a skill_commit to name and its consumer is not a git repository, so A6 fails on every world
# it can build and the acquittal is unreachable there. Hence a second distribution:
#   pre    moved.sh ALREADY at its final content        (behind base: a skill_commit there is off the range)
#   base   moved.sh rewritten, late.sh at its first content
#   mid   moved.sh reaches its FINAL content           (the prior self-update's skill_commit)
#   theirs VERSION bumped, late.sh changed               (moved.sh untouched: mid blob == theirs blob)
#   side   mid's TREE on a commit whose parent is base   (same blob, NOT an ancestor of theirs)
#
# EACH WORLD CARRIES ITS OWN REFS in `.B`/`.T` beside its consumer, and every drive reads those,
# never the globals. EACH DRIVE COPIES THE WORLD into a fresh directory, because the gate writes a
# record under the consumer's `_bmad-output/` on every run and a world re-driven by seven mutants
# would otherwise read a tree the previous drive changed.
PL="$(dirname "$DIST")/pl"
mkdir -p "$PL/dist/core/scripts" "$PL/dist/core/rules"
git -C "$PL/dist" init -q
pl_commit() { # pl_commit <msg> -> sha
  git -C "$PL/dist" add -A >/dev/null 2>&1
  git -C "$PL/dist" -c user.email=f@x -c user.name=f commit -qm "$1" >/dev/null 2>&1
  git -C "$PL/dist" rev-parse HEAD
}
printf '0.1.0\n'                > "$PL/dist/VERSION"
printf 'pl machinery\n'         > "$PL/dist/core/rules/pl.md"
printf '#!/bin/sh\n# landed by the prior cycle\nexit 0\n' > "$PL/dist/core/scripts/moved.sh"
printf '#!/bin/sh\n# late\nexit 0\n' > "$PL/dist/core/scripts/late.sh"
PL_PRE="$(pl_commit pre)"
printf '#!/bin/sh\nexit 0\n'    > "$PL/dist/core/scripts/moved.sh"
PL_BASE="$(pl_commit base)"
printf '#!/bin/sh\n# landed by the prior cycle\nexit 0\n' > "$PL/dist/core/scripts/moved.sh"
PL_MID="$(pl_commit mid)"
printf '0.2.0\n'                > "$PL/dist/VERSION"
printf '#!/bin/sh\n# late, reworded in mid..theirs\nexit 0\n' > "$PL/dist/core/scripts/late.sh"
PL_THEIRS="$(pl_commit theirs)"
# The side commit is built with `commit-tree`, so the dist's working tree and HEAD never move.
PL_SIDE="$(git -C "$PL/dist" -c user.email=f@x -c user.name=f commit-tree "${PL_MID}^{tree}" -p "$PL_BASE" -m side 2>/dev/null)"
git -C "$PL/dist" update-ref refs/heads/pl-side "$PL_SIDE" >/dev/null 2>&1

PL_HOOK_RUN='#!/usr/bin/env bash
bash scripts/ai-dlc/moved.sh || exit 1
bash scripts/ai-dlc/late.sh || exit 1
'
PL_HOOK_MENTION='#!/usr/bin/env bash
# scripts/ai-dlc/moved.sh is named here and never run, so its exit status gates nothing
bash scripts/ai-dlc/late.sh || exit 1
'
pl_world() { # pl_world <name> <moved-ref> <late-ref> <hook-text> -> world dir (consumer COMMITTED)
  local w="$PL/w-$1"
  mkdir -p "$w/cons/scripts/ai-dlc" "$w/cons/.githooks" "$w/cons/.claude"
  printf '%s\n' "$PL_BASE"   > "$w/.B"
  printf '%s\n' "$PL_THEIRS" > "$w/.T"
  git -C "$PL/dist" show "${2}:core/scripts/moved.sh" > "$w/cons/scripts/ai-dlc/moved.sh"
  git -C "$PL/dist" show "${3}:core/scripts/late.sh"  > "$w/cons/scripts/ai-dlc/late.sh"
  printf '%s' "$4" > "$w/cons/.githooks/pre-push"
  chmod +x "$w/cons/.githooks/pre-push" "$w/cons/scripts/ai-dlc"/*.sh
  git -C "$w/cons" init -q
  git -C "$w/cons" add -A >/dev/null 2>&1
  git -C "$w/cons" -c user.email=f@x -c user.name=f commit -qm seed >/dev/null 2>&1
  printf '%s\n' "$w"
}
pl_stamp() { # pl_stamp <world> <skill_commit> -- abbreviated to 8 chars, as the reference consumer writes it
  printf 'version: 0.1.0\ncommit: %s\nskill_version: 0.2.0\nskill_commit: %s\n' \
    "$(cat "$1/.B")" "$(printf '%s' "$2" | cut -c1-8)" > "$1/cons/.claude/.ai-dlc-version"
}
pl_drive() { # pl_drive <gate> <world> -> path of the gate's stdout, from a fresh copy of the consumer
  local d
  d="$(mktemp -d "$PL/drive.XXXXXX")"
  cp -R "$2/cons/." "$d/"
  bash "$1" "$PL/dist" "$(cat "$2/.B")" "$(cat "$2/.T")" "$d" > "$d.out" 2>/dev/null
  printf '%s\n' "$d.out"
}
# "<status>|<tags>", tags a `+`-joined subset of {landed, pw, ng}. Compared by EXACT equality, so a
# row carrying the acquittal marker AND the refusal marker cannot pass for either.
pl_row() { pl_row_of "$(pl_drive "$1" "$2")" "$3"; } # pl_row <gate> <world> <script>
pl_row_of() { # pl_row_of <file pl_drive named> <script>
  awk -F'\t' -v s="$2" '$2 == s {
      t = ""
      if ($3 ~ /landed by the prior self-update/) t = t (t == "" ? "" : "+") "landed"
      if ($3 ~ /ALREADY at theirs/)              t = t (t == "" ? "" : "+") "pw"
      if ($3 ~ /^not gating/)                    t = t (t == "" ? "" : "+") "ng"
      print $1 "|" t; exit }' "$1"
}

PL_W1="$(pl_world w1 "$PL_MID" "$PL_BASE" "$PL_HOOK_RUN")"; pl_stamp "$PL_W1" "$PL_MID"
PL_W2="$(pl_world w2 "$PL_MID" "$PL_BASE" "$PL_HOOK_RUN")"; pl_stamp "$PL_W2" "$PL_THEIRS"
# W3 is POST-WRITE, COMMITTED, PRE-STAMP: late.sh at theirs and committed, the stamp still at mid.
# Committed ON PURPOSE -- uncommitted, A6 would fail beside A3 and the A3 mutant could not kill.
PL_W3="$(pl_world w3 "$PL_MID" "$PL_THEIRS" "$PL_HOOK_RUN")"; pl_stamp "$PL_W3" "$PL_MID"
PL_W4="$(pl_world w4 "$PL_MID" "$PL_BASE" "$PL_HOOK_RUN")"; pl_stamp "$PL_W4" "$PL_MID"
: > "$PL_W4/cons/.claude/.ai-dlc-applying"
PL_W5="$(pl_world w5 "$PL_MID" "$PL_BASE" "$PL_HOOK_RUN")"; pl_stamp "$PL_W5" "$PL_SIDE"
PL_W6="$(pl_world w6 "$PL_MID" "$PL_BASE" "$PL_HOOK_RUN")"
# W7, THE HOLE: HEAD holds moved.sh at BASE, the working copy was overwritten with theirs' bytes
# after that commit and never committed, the stamp still at mid. A1-A5 all hold; only A6 sees it.
PL_W7="$(pl_world w7 "$PL_BASE" "$PL_BASE" "$PL_HOOK_RUN")"; pl_stamp "$PL_W7" "$PL_MID"
git -C "$PL/dist" show "${PL_THEIRS}:core/scripts/moved.sh" > "$PL_W7/cons/scripts/ai-dlc/moved.sh"
PL_W8="$(pl_world w8 "$PL_MID" "$PL_BASE" "$PL_HOOK_MENTION")"
# W9 is W1 with the stamp BEHIND base: pre carries theirs' bytes, and A2, A3, A5 and A6 all hold,
# as does SK <= theirs. Only A4's base <= SK half refuses it.
PL_W9="$(pl_world w9 "$PL_MID" "$PL_BASE" "$PL_HOOK_RUN")"; pl_stamp "$PL_W9" "$PL_PRE"

# PRECONDITIONS, AND EVERY WORLD BELOW IS VACUOUS WITHOUT THEM: both scripts are in the range's
# changed set; moved.sh moved in base..mid and NOT in mid..theirs (so mid's blob IS theirs'); the
# side commit holds that same blob and is not an ancestor of theirs; the run-hook READS both exit
# statuses; W7's HEAD really is at base while its working copy is at theirs.
pl_blob() { git -C "$PL/dist" rev-parse "${1}:core/scripts/${2}" 2>/dev/null; }
ss_assert "pl-seed" \
  "$(git -C "$PL/dist" diff --name-only "${PL_BASE}..${PL_THEIRS}" -- core/scripts/ | sort | tr '\n' ',')|$([ "$(pl_blob "$PL_BASE" moved.sh)" != "$(pl_blob "$PL_MID" moved.sh)" ] && printf moved || printf same)|$([ "$(pl_blob "$PL_MID" moved.sh)" = "$(pl_blob "$PL_THEIRS" moved.sh)" ] && printf mid=theirs || printf mid!=theirs)|$([ "$(pl_blob "$PL_SIDE" moved.sh)" = "$(pl_blob "$PL_MID" moved.sh)" ] && printf side=mid || printf side!=mid)|$(git -C "$PL/dist" merge-base --is-ancestor "$PL_SIDE" "$PL_THEIRS" 2>/dev/null && printf onrange || printf offrange)|runs=$(grep -c ' || exit 1$' "$PL_W1/cons/.githooks/pre-push" || :)|w7=$([ "$(git -C "$PL_W7/cons" rev-parse HEAD:scripts/ai-dlc/moved.sh 2>/dev/null)" = "$(pl_blob "$PL_BASE" moved.sh)" ] && [ "$(git hash-object "$PL_W7/cons/scripts/ai-dlc/moved.sh")" = "$(pl_blob "$PL_THEIRS" moved.sh)" ] && printf head-base,wc-theirs || printf other)|$(git -C "$PL/dist" merge-base --is-ancestor "$PL_PRE" "$PL_BASE" 2>/dev/null && printf pre-behind-base || printf pre-other)|$([ "$(pl_blob "$PL_PRE" moved.sh)" = "$(pl_blob "$PL_THEIRS" moved.sh)" ] && printf pre=theirs || printf pre!=theirs)" \
  "core/scripts/late.sh,core/scripts/moved.sh,|moved|mid=theirs|side=mid|offrange|runs=2|w7=head-base,wc-theirs|pre-behind-base|pre=theirs" \
  "both scripts are in the gating set, moved.sh's final bytes landed at mid, the side commit carries them off the range, W7's HEAD and working copy disagree, and pre sits behind base holding theirs' bytes"

# W1 CARRIES ITS OWN CONTROL ROW: late.sh, at base and gating, gets the ordinary OK with NO marker,
# so the two rows prove both scripts reached the differential side of the not-gating terminal.
PL_O1="$(pl_drive "$GATE" "$PL_W1")"
ss_assert "pl-w1-landed" "$(pl_row_of "$PL_O1" moved.sh);$(pl_row_of "$PL_O1" late.sh)" \
  "SELF-UPDATE-OK|landed;SELF-UPDATE-OK|" \
  "a gating script the prior self-update at mid wrote, committed, stamp still at mid, is acquitted as landed -- while its unwritten sibling keeps the ordinary verdict"
ss_assert "pl-w2-poststamp" "$(pl_row "$GATE" "$PL_W2" moved.sh)" "SELF-UPDATE-UNDECIDED|pw" \
  "...the same tree with the stamp rewritten to theirs is a post-write re-run, and is refused (A2)"
PL_O3="$(pl_drive "$GATE" "$PL_W3")"
ss_assert "pl-w3-prestamp" "$(pl_row_of "$PL_O3" late.sh);$(pl_row_of "$PL_O3" moved.sh)" \
  "SELF-UPDATE-UNDECIDED|pw;SELF-UPDATE-OK|landed" \
  "written and committed but not yet re-stamped: late.sh, which mid..theirs changes, is refused (A3) while moved.sh in the same run is acquitted"
ss_assert "pl-w4-applying" "$(pl_row "$GATE" "$PL_W4" moved.sh)" "SELF-UPDATE-UNDECIDED|pw" \
  "W1's tree with .ai-dlc-applying on disk is a partial apply, and the stamp does not vouch for it (A5)"
ss_assert "pl-w5-offrange" "$(pl_row "$GATE" "$PL_W5" moved.sh)" "SELF-UPDATE-UNDECIDED|pw" \
  "a skill_commit on a side branch holding the identical blob is not a self-update inside base..theirs (A4)"
ss_assert "pl-w6-nostamp" "$(pl_row "$GATE" "$PL_W6" moved.sh)" "SELF-UPDATE-UNDECIDED|pw" \
  "no stamp, no skill_commit, no acquittal (A1)"
ss_assert "pl-w7-dirty" "$(pl_row "$GATE" "$PL_W7" moved.sh)" "SELF-UPDATE-UNDECIDED|pw" \
  "the copy at theirs is UNCOMMITTED over a HEAD at base -- this cycle's write, not the prior one's -- and is refused (A6)"
ss_assert "pl-w8-notgating" "$(pl_row "$GATE" "$PL_W8" moved.sh)" "SELF-UPDATE-OK|ng" \
  "a pre-written script the hook only MENTIONS has no differential to refuse: OK, not gating, with no pre-written marker"
ss_assert "pl-w9-behindbase" "$(pl_row "$GATE" "$PL_W9" moved.sh)" "SELF-UPDATE-UNDECIDED|pw" \
  "a skill_commit BEHIND base carrying theirs' bytes is not a self-update inside base..theirs (A4, base <= SK)"

fi
if sg pp; then

# --- THE GATE NEVER RUNS THE PUSH HOOK; THE ENCLOSED LAYOUT IS STILL UNDECIDED -------------
#
# A push refusal that PREDATES the pull is outside every differential by construction. The gate
# used to answer it by running the consumer's whole pre-push hook on the UNWRITTEN tree, and step
# 2's bare `git push` then ran it again on the WRITTEN tree with the incoming hook: two whole-suite
# runs per self-update, the first measuring the wrong hook on the wrong tree. That question now
# belongs to `self-update-push.sh` (its battery is the next section), which runs the hook once, as
# the push. What stays here is (a) the gate runs NO hook -- an executable hook that writes a
# sentinel leaves none behind, with a control proving the hook can write it -- and (b) a
# consumer that is a SUBDIRECTORY of an enclosing repository is
# UNDECIDED on pre-push, because its push would run that repository's hook.
#
# THE WORLDS ARE REPOSITORIES, BECAUSE THE SEED'S CONSUMER IS NOT ONE. Every world above hands the
# gate a bare directory; the enclosed-layout arm keys on git's own answer, so it needs a real work
# tree, given a remote and armed through `core.hooksPath` -- the spelling install.sh documents.
#
# EACH WORLD'S HOOK IS THE SEED'S HOOK PLUS A TAIL. The seed's `.githooks/pre-push` names the
# gating scripts the DIFFERENTIAL reads its set from, so replacing it would empty the
# differential's subject and every summary row would vanish; the tail is appended instead.
PP="$(dirname "$DIST")/pp"
rm -rf "$PP"; mkdir -p "$PP"
PP_SEED_HOOK="$(cat "$CONS/.githooks/pre-push")"

# pp_world <name> <tail|""> <arm:hooksPath|dotgit|none> <remote:yes|no> -> consumer path
# A consumer copied from the seed's, made a repository with one commit, and given a remote unless
# told not to. The hook (seed + tail) lands at `.githooks/pre-push` (armed via core.hooksPath), at
# `.git/hooks/pre-push` (the shim spelling the reference consumer uses; the tracked hook stays the
# seed's), or nowhere.
pp_world() {
  local c="$PP/$1" tail="$2" arm="$3" remote="$4"
  rm -rf "$c"; cp -R "$CONS" "$c"; rm -rf "$c/_bmad-output"
  if [ -n "$tail" ] && [ "$arm" = "hooksPath" ]; then
    printf '%s\n%s\n' "$PP_SEED_HOOK" "$tail" > "$c/.githooks/pre-push"; chmod +x "$c/.githooks/pre-push"
  fi
  ( cd "$c" && git init -q . && git config user.email f@x && git config user.name f \
      && git config commit.gpgsign false && git add -A >/dev/null 2>&1 \
      && git commit -qm seed >/dev/null 2>&1 ) || { printf 'FIXTURE ERROR: pp_world %s init failed\n' "$1" >&2; return 1; }
  [ "$remote" = yes ] && git -C "$c" remote add origin "$PP/nowhere-$1.git"
  case "$arm" in
    hooksPath) git -C "$c" config core.hooksPath .githooks ;;
    dotgit)    mkdir -p "$c/.git/hooks"; printf '%s\n%s\n' "$PP_SEED_HOOK" "$tail" > "$c/.git/hooks/pre-push"; chmod +x "$c/.git/hooks/pre-push" ;;
    none)      ;;
  esac
  printf '%s\n' "$c"
}
# pp_mk <VAR> <pp_world args...> -- build a world and bind its path to VAR, or abort the fixture.
# THE BARE `VAR="$(pp_world ...)"` THIS REPLACES WAS THE RECURSION'S ROOT. pp_world prints its path
# only on success, so a failed build bound an EMPTY string, and `cd ""` in bash is a no-op that exits
# 0 -- the drive below then ran `.githooks/pre-push` from the fixture's own cwd, the repo root, which is
# the DISTRIBUTION hook over the real fixture tree, which runs this fixture again. A failed world is
# therefore fatal here, and no drive trusts a path it has not checked (pp_enter).
pp_mk() {
  local _v="$1" _p; shift
  _p="$(pp_world "$@")" && [ -n "$_p" ] && [ -d "$_p" ] \
    || { printf 'FIXTURE ERROR: pp_world %s produced no world; refusing to drive a hook from %s\n' "$1" "$(pwd -P)" >&2; exit 1; }
  printf -v "$_v" '%s' "$_p"
}
# pp_enter <world> -- cd into a world, REFUSING unless it is non-empty, a directory, and its own git
# toplevel. A world that is a plain subdirectory of an enclosing repository resolves that repository's
# toplevel instead, which is the same escape by a second route (the hook's own `cd "$(git rev-parse
# --show-toplevel)"`). Returns non-zero with a FIXTURE ERROR line; callers join it with `&&`.
pp_enter() {
  local w="$1" pfx
  [ -n "$w" ] && [ -d "$w" ] || { printf 'FIXTURE ERROR: pp_enter: world path [%s] is empty or not a directory\n' "$w" >&2; return 97; }
  # git's own prefix, not two `pwd -P` strings: those disagree in case on case-insensitive APFS.
  pfx="$(git -C "$w" rev-parse --show-prefix 2>/dev/null)" && [ -z "$pfx" ] \
    || { printf 'FIXTURE ERROR: pp_enter: world [%s] is not its own git toplevel (prefix [%s])\n' "$w" "$pfx" >&2; return 98; }
  cd "$w" || return 99
}
# THE ESCAPE, CONSTRUCTED. A stub "distribution" repo whose hook only records that it ran, and a
# drive standing in it -- the fixture's own cwd. Three worlds: an EMPTY path (what a failed pp_world
# binds), a plain subdirectory of that repo (git resolves the ENCLOSING toplevel), and a real world.
# The pp_enter drive must not reach the stub in the first two, and must still reach it in the real world
# (the ALLOW twin).
PP_ESC="$PP/escape"; rm -rf "$PP_ESC"; mkdir -p "$PP_ESC/repo/.githooks" "$PP_ESC/repo/sub/.githooks" "$PP_ESC/real/.githooks"
printf '#!/usr/bin/env bash\necho ran >> "%s/ran"\nexit 0\n' "$PP_ESC" > "$PP_ESC/repo/.githooks/pre-push"
cp "$PP_ESC/repo/.githooks/pre-push" "$PP_ESC/real/.githooks/pre-push"
# the subdirectory world carries a hook that resolves its toplevel the way the shipped hook does (line 31)
printf '#!/usr/bin/env bash
cd "$(git rev-parse --show-toplevel)" && exec .githooks/pre-push "$@"
' > "$PP_ESC/repo/sub/.githooks/pre-push"
chmod +x "$PP_ESC/repo/sub/.githooks/pre-push"
chmod +x "$PP_ESC/repo/.githooks/pre-push" "$PP_ESC/real/.githooks/pre-push"
( cd "$PP_ESC/repo" && git init -q . ) && ( cd "$PP_ESC/real" && git init -q . ) \
  || { printf 'FIXTURE ERROR: escape worlds did not init\n' >&2; exit 1; }
pp_esc_drive() { # pp_esc_drive <new> <world> -> number of times the stub hook ran
  rm -f "$PP_ESC/ran"
  ( cd "$PP_ESC/repo" && pp_enter "$2" && .githooks/pre-push origin x </dev/null >/dev/null 2>&1 ) 2>/dev/null
  if [ -f "$PP_ESC/ran" ]; then grep -c ran "$PP_ESC/ran"; else echo 0; fi
}
ss_assert "pp-escape-new-empty"  "$(pp_esc_drive new "")"               "0" "the guarded drive refuses an EMPTY world path and runs nothing"
ss_assert "pp-escape-new-subdir" "$(pp_esc_drive new "$PP_ESC/repo/sub")" "0" "the guarded drive refuses a world that is a subdirectory of an enclosing repository"
ss_assert "pp-escape-new-real"   "$(pp_esc_drive new "$PP_ESC/real")"    "1" "ALLOW twin: a real world that is its own repository is driven normally, once"

# pp_scan <gate> <consumer> -> "pp=<status|none> sum=<n summary DEFER rows> ss=<n SAFE-STOP rows> und=<n>"
pp_scan() { pp_scan_of "$(bash "$1" "$DIST" "$BASE" "$THEIRS" "$2" 2>/dev/null)"; }
pp_scan_of() { # pp_scan_of <captured gate output>: the scan over one capture, shared by every cell that reads it
  local o="$1"
  printf 'pp=%s sum=%s ss=%s und=%s\n' \
    "$(printf '%s\n' "$o" | awk -F'\t' '$2 == "pre-push" {print $1; exit} END{if (!NR) print "none"}' | { read -r x; printf '%s' "${x:-none}"; })" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-DEFER" && $2 == "-" {n++} END{print n+0}')" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-SAFE-STOP" {n++} END{print n+0}')" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-UNDECIDED" {n++} END{print n+0}')"
}
# The tail appended to the seed's hook, whose own last line exits 0.
PP_HOOK_GREEN='exit 0'

# 1. NO pre-push ROW ON A NON-REPOSITORY OR A HEALTHY REPOSITORY. The gate judges no push on either;
#    the differential's own DEFER/SAFE-STOP pair is what remains, so the scan is not reading a dead gate.
seed_run
ss_assert "pp-nonrepo-silent" "$(pp_scan_of "$SEED_OUT")" \
  "pp=none sum=1 ss=1 und=1" \
  "the seed's consumer is a bare directory: no pre-push row, and the differential's DEFER/SAFE-STOP pair is what remains"
pp_mk PP_GREEN green "$PP_HOOK_GREEN" hooksPath yes
ss_assert "pp-green" "$(pp_scan "$GATE" "$PP_GREEN")" \
  "pp=none sum=1 ss=1 und=1" \
  "a repository that is its own toplevel, with a remote and an armed hook: the gate emits no pre-push row (the push wrapper owns that question) and the differential's verdicts are untouched"

# ENCLOSED CONSUMER (PP-ENC BEGIN). A consumer that is a plain SUBDIRECTORY of an enclosing repository
# passes `--is-inside-work-tree`, and git's hook path then resolves the ENCLOSING repository's hook.
# The enclosing world has an executable hook that writes a sentinel, a hooksPath and a remote; the
# consumer is a copy of the seed's inside it. The gate must answer UNDECIDED on pre-push, naming
# the unsupported layout -- never the non-repository's silence, which would acquit a push that runs
# the enclosing hook unprobed -- and the sentinel must be ABSENT. The control, one property apart, is a real repository
# with the same hook: the sentinel IS written, so an absent sentinel is the guard and not a hook that
# cannot write.
PP_SENT_HOOK="$(printf 'touch "%s/sentinel"' "$PP/sent")"
rm -rf "$PP/sent"; mkdir -p "$PP/sent"
pp_mk PP_ENC enc "$PP_SENT_HOOK" hooksPath yes
rm -rf "$PP_ENC/sub"; cp -R "$CONS" "$PP_ENC/sub"; rm -rf "$PP_ENC/sub/.git" "$PP_ENC/sub/_bmad-output"
# pp_layout_of <captured gate output> -> count of pre-push UNDECIDED rows whose text NAMES the layout. Presence-
# shaped on the message, because a status count alone passes against any other UNDECIDED (an unborn
# HEAD, a detached one).
pp_layout_of() {
  printf '%s\n' "$1" \
    | awk -F'\t' '$1 == "SELF-UPDATE-UNDECIDED" && $2 == "pre-push" && $3 ~ /UNSUPPORTED LAYOUT/ && $3 ~ /subdirectory of the enclosing repository/ {n++} END{print n+0}'
}
# One run; both arms read it, and the sentinel is read after it.
pp_enc_out="$(bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$PP_ENC/sub" 2>/dev/null)"
pp_enc_row="$(pp_scan_of "$pp_enc_out")"; pp_enc_hit="$([ -e "$PP/sent/sentinel" ] && echo written || echo absent)"
ss_assert "pp-enclosed-undecided" "$pp_enc_row|$pp_enc_hit" "pp=SELF-UPDATE-UNDECIDED sum=0 ss=0 und=1|absent" \
  "a consumer that is a subdirectory of an enclosing repository is UNDECIDED on pre-push, which SKILL.md step 2 stops on, and the enclosing repository's hook is never run"
ss_assert "pp-enclosed-names-layout" "$(pp_layout_of "$pp_enc_out")" "1" \
  "...and the row names the unsupported layout, so the operator reads the remedy and not just a status"
rm -f "$PP/sent/sentinel"
# A HEALTHY CONSUMER REACHED BY A MISCASED PATH IS NOT ENCLOSED. On case-insensitive APFS bash's
# `pwd -P` keeps the case the caller typed while git answers the on-disk case, so a layout decided by
# comparing those two strings called this consumer enclosed and stopped its pull. The green world is
# re-spelled with its LAST path component -- the world directory itself -- uppercased. NOT the first:
# measured, the first component of a macOS TMPDIR is `/var`, a SYMLINK, and `pwd -P` resolves it to
# `/private/var` in the on-disk case, so the miscased input never reached the comparison and the mutant
# survived. The arm is DISCRIMINATING only where the miscased path resolves AND its `pwd -P` differs
# from git's toplevel; both are asserted before any verdict is read, and a case-sensitive filesystem
# SKIPs the arm with its reason rather than passing.
PP_GREEN_MIS="$(dirname "$PP_GREEN")/$(basename "$PP_GREEN" | tr '[:lower:]' '[:upper:]')"
if [ "$PP_GREEN_MIS" = "$PP_GREEN" ] || [ ! -d "$PP_GREEN_MIS" ]; then
  printf '  SKIP  %-16s the miscased spelling [%s] does not resolve here (case-sensitive filesystem, or no letter to re-case), so the case arm cannot be built\n' "pp-case" "$PP_GREEN_MIS"
else
  pp_case_typed="$(cd "$PP_GREEN_MIS" && pwd -P)"; pp_case_git="$(git -C "$PP_GREEN_MIS" rev-parse --show-toplevel 2>/dev/null)"
  ss_assert "pp-case-discriminates" "$([ "$pp_case_typed" != "$pp_case_git" ] && echo differ || echo same)" "differ" \
    "the miscased path's pwd -P [$pp_case_typed] differs from git's toplevel [$pp_case_git], so a string comparison WOULD misread it -- the input separates the two rules"
  ss_assert "pp-case-ok" "$(pp_scan "$GATE" "$PP_GREEN_MIS")" "pp=none sum=1 ss=1 und=1" \
    "the green consumer reached by a miscased path is its own toplevel: no pre-push row, not UNSUPPORTED LAYOUT"
fi
rm -f "$PP/sent/sentinel"
# THE GATE RUNS NO HOOK. The same sentinel hook in a consumer that IS its own repository, with a
# remote and an armed core.hooksPath -- every precondition the removed push arm needed to run it.
# The scan must still carry the differential's rows (so the gate ran to its end) and the sentinel
# must be absent. The control is that hook run by hand: it writes the sentinel, so its absence is
# the gate, not a hook that cannot write.
pp_mk PP_ENC_REAL encreal "$PP_SENT_HOOK" hooksPath yes
ss_assert "pp-gate-runs-no-hook" \
  "$(pp_scan "$GATE" "$PP_ENC_REAL")|$([ -e "$PP/sent/sentinel" ] && echo written || echo absent)" \
  "pp=none sum=1 ss=1 und=1|absent" \
  "a consumer that is its own repository, with a remote and an executable armed hook: the gate runs to its verdict and the hook never runs"
rm -f "$PP/sent/sentinel"
ss_assert "pp-enclosed-control" \
  "$( ( pp_enter "$PP_ENC_REAL" && .githooks/pre-push origin x </dev/null >/dev/null 2>&1 ); [ -e "$PP/sent/sentinel" ] && echo written || echo absent )" \
  "written" "...and the same hook run by hand writes the sentinel, so every absent sentinel in this section is the gate and not the hook"
rm -f "$PP/sent/sentinel"
rm -f "$PP/sent/sentinel"
# PP-ENC END
# pp_mk ITSELF REFUSES. Driven in a subshell with pp_world replaced: a failing one, and one that
# succeeds while printing nothing -- the two ways a bind goes empty. Each must exit 1 with the
# variable unbound, and a working one must bind it (ALLOW twin).
ss_assert "pp-mk-refuses-failed" "$( ( pp_world() { return 1; }; pp_mk PP_T x ) 2>/dev/null; echo "rc=$?")" "rc=1" \
  "pp_mk aborts the fixture when the world build fails, instead of binding an empty path"
ss_assert "pp-mk-refuses-empty" "$( ( pp_world() { :; }; pp_mk PP_T x ) 2>/dev/null; echo "rc=$?")" "rc=1" \
  "pp_mk aborts when the world build succeeds but prints no path"
ss_assert "pp-mk-binds" "$( ( pp_world() { printf '%s\n' "$PP"; }; pp_mk PP_T x; [ "$PP_T" = "$PP" ] && echo bound ) 2>/dev/null )" "bound" \
  "...and pp_mk binds the path a working build prints"

# 2. THE RECORD IS NOT IN THE TREE WHILE THE GATE RUNS. An earlier cut opened the verdict record
#    under `_bmad-output/` at the start of the run, and a consumer process running mid-gate then saw
#    an untracked path no fixture reads -- for a pre-push hook that defeats its read-set skip
#    (measured: 257s where the settled tree took 30s). The gate no longer runs a hook, but it still
#    runs the consumer's GATING SCRIPTS from the consumer root, and the record is still assembled
#    under `$TMP` and moved in at exit. The observer is the consumer's current copy of a gating
#    script the differential runs: it logs how many record files it can see, from the consumer root.
#    It must see none, have run at least once, and exactly one complete record must be in the tree
#    afterwards.
PP_LSREC="$(vr_cons pplsrec)"
PP_LSREC_LOG="$VR/pplsrec.log"
pp_lsrec_obs() { # pp_lsrec_obs <consumer> <log> -- install the observing gating script
  printf '#!/bin/sh\nn=$(ls _bmad-output/ai-dlc-update/self-update-gate-*.md 2>/dev/null | wc -l | tr -d " ")\necho "$n" >> "%s"\nexit 0\n' "$2" \
    > "$1/scripts/ai-dlc/gate-pass.sh"
  chmod +x "$1/scripts/ai-dlc/gate-pass.sh"
}
pp_lsrec_obs "$PP_LSREC" "$PP_LSREC_LOG"; : > "$PP_LSREC_LOG"
bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$PP_LSREC" >/dev/null 2>&1
ss_assert "pp-record-out-of-tree" \
  "seen=$(sort -u "$PP_LSREC_LOG" | tr '\n' ',')|n=$(vr_n "$PP_LSREC")|$(sed -n 's/^# verdict: *//p' "$(vr_newest "$PP_LSREC")" | head -1)" \
  "seen=0,|n=1|DEFER" \
  "a gating script the gate runs from the consumer root sees no record file while it runs, and exactly one complete record is in the tree afterwards"
# CONTROL: the same script, run by hand from the consumer root with a record-shaped file present,
# logs 1 -- so the 0 above is the record's absence and not a script that cannot see the directory.
: > "$PP_LSREC_LOG.ctl"
pp_lsrec_obs "$PP_LSREC" "$PP_LSREC_LOG.ctl"
( cd "$PP_LSREC" && bash scripts/ai-dlc/gate-pass.sh )
ss_assert "pp-record-control" "$(cat "$PP_LSREC_LOG.ctl")" "1" \
  "...and the same script with a record-shaped file present logs 1, so it really can see that directory (kept: it differs from every base drive, because the observer script is run BY HAND in the consumer root and the gate is not run at all)"

fi
if sg pu; then
# --- reconcile/self-update-push.sh: THE ONE HOOK RUN, AS THE PUSH ---------------------------
#
# Step 2 pushes through this wrapper. It runs the consumer's pre-push hook EXACTLY ONCE, as git
# would run it, and pushes with `--no-verify` only after that run exited 0. Every world is a work
# tree `W` with `main` pushed to a bare `R1` (a second bare `R2` beside it), on a branch `su` one
# commit ahead. The hook is installed at `.git/hooks/pre-push` -- the hook git resolves -- and
# appends a line to a COUNTER file on every run, then writes its argv and stdin to `run-<n>`. Its
# answer is chosen by marker files: refuse always, refuse when stdin carries a token, fail iff
# `yes | head -1` died of SIGPIPE, or commit before passing.
#
# REAL `git push` IS THE ORACLE wherever the wrapper claims to do what git does: the same world
# is pushed for real with a hook that refuses (so nothing moves), and the two `run-<n>` files are
# byte-compared. Every comparison carries a control that must DIFFER, so a comparison of two
# identical nothings cannot pass.
#
# HERMETIC GIT: the operator's global and system config are kept out, so a `push.followTags`, a
# `core.hooksPath` or a signing key there cannot decide a cell. Unset again at the section's end.
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
PU_SRC="$(dirname "$GATE")/self-update-push.sh"
PU_D="$(dirname "$DIST")/pu"; mkdir -p "$PU_D"
ss_assert "pu-located" "$([ -f "$PU_SRC" ] && echo present || echo absent)" "present" \
  "self-update-push.sh sits beside the gate, in the layout this fixture resolved the gate from"
PU_HOOK_BODY='echo run >> "$D/count"
n=$(grep -c . "$D/count")
f="$D/run-$n"
{ printf "ARGV:%s|%s\n" "$1" "$2"; cat; } > "$f"
if [ -f "$D/sigpipe" ]; then
  yes | head -1 >/dev/null
  [ "${PIPESTATUS[0]}" -eq 141 ] && { echo "hook: SIGPIPE ended yes"; exit 1; }
fi
[ -f "$D/refuse-all" ] && { printf "\n── artifact paths\n   FAIL\n\npre-push: BLOCKED.\n"; exit 1; }
if [ -f "$D/refuse-stdin" ] && grep -qF "$(cat "$D/refuse-stdin")" "$f"; then echo "hook: refuse stdin"; exit 1; fi
[ -f "$D/mutate" ] && git commit -q --allow-empty -m hook-made
exit 0'
# pu_world <name> [nohook] -> world dir. Aborts the fixture on a failed build: an empty path here
# would push from the caller's cwd.
pu_world() {
  local d="$PU_D/$1"
  mkdir "$d" 2>/dev/null \
    && git init -q --bare "$d/R1" && git init -q --bare "$d/R2" && git -c init.defaultBranch=main init -q "$d/W" \
    && ( cd "$d/W" && echo a > a && git add a && git commit -q -m base \
         && git remote add origin "$d/R1" && git push -q --no-verify origin main >/dev/null 2>&1 \
         && git checkout -q -b su && echo b > b && git add b && git commit -q -m su ) \
    && : > "$d/count" \
    || { printf 'FIXTURE ERROR: pu_world %s did not build\n' "$1" >&2; exit 1; }
  if [ "${2:-}" != nohook ]; then
    printf '#!/usr/bin/env bash\nD="%s"\n%s\n' "$d" "$PU_HOOK_BODY" > "$d/W/.git/hooks/pre-push"
    chmod +x "$d/W/.git/hooks/pre-push"
  fi
  printf '%s\n' "$d"
}
# THE GATE-RECORD CHECK RUNS BEFORE THE HOOK, so every world needs a range the checker accepts. ONE
# throwaway distribution serves them all, built on the checker's delivery-pull tolerance: its base
# carries a `self-update-gate.sh` with no record-writing site, its theirs a `core/fixtures` tree, and
# a world holds no `self-update-gate-*.md`, so the checker answers NOT-REQUIRED and the hook runs.
# A1 seeds a real OK record for the same range instead (its own comment says why).
PU_DIST="$PU_D/dist"
mkdir -p "$PU_DIST/core/skills/ai-dlc-update/reconcile" "$PU_DIST/core/fixtures/pu-fx" \
  && git -c init.defaultBranch=main init -q "$PU_DIST" \
  && printf '#!/usr/bin/env bash\n# a gate that records nothing\necho SELF-UPDATE-OK\n' > "$PU_DIST/core/skills/ai-dlc-update/reconcile/self-update-gate.sh" \
  && printf 'exit 0\n' > "$PU_DIST/core/fixtures/pu-fx/run.sh" \
  && git -C "$PU_DIST" add -A && git -C "$PU_DIST" commit -q -m base \
  && printf 'exit 0 # theirs\n' > "$PU_DIST/core/fixtures/pu-fx/run.sh" \
  && git -C "$PU_DIST" add -A && git -C "$PU_DIST" commit -q -m theirs \
  || { printf 'FIXTURE ERROR: the pu distribution did not build\n' >&2; exit 1; }
PU_DB="$(git -C "$PU_DIST" rev-parse HEAD~1)"; PU_DT="$(git -C "$PU_DIST" rev-parse HEAD)"
# pu_run <wrapper> <world> [prefix-cmd...] -> exit status; stdout/stderr kept in the world. Driven
# from `/`, so the wrapper cannot lean on its caller's cwd. A fresh <out> path each call.
# pu_run is called inside `$( )`, so a counter it bumps is lost; the <out> name it chose is written
# into the world instead, and pu_out reads it back.
pu_run() {
  local w="$1" d="$2" o; shift 2
  o="_bmad-output/ai-dlc-update/self-update-push-$(grep -c . "$d/count" 2>/dev/null)-$$-$RANDOM.md"
  printf '%s\n' "$o" > "$d/outname"
  ( cd / && "$@" bash "$w" "$d/W" origin su "$o" "$PU_DIST" "$PU_DB" "$PU_DT" ) > "$d/stdout" 2> "$d/stderr"
  printf '%s' "$?"
}
pu_out() { printf '%s\n' "$1/W/$(cat "$1/outname" 2>/dev/null)"; }
pu_n() { local n; n="$(grep -c . "$1/count" 2>/dev/null)" || n=0; printf '%s' "$n"; }
pu_at() { git --git-dir="$1/$2" rev-parse -q --verify "$3" 2>/dev/null || printf 'absent'; }
pu_landed() { # pu_landed <world> <R> -> landed | absent | other
  local r; r="$(pu_at "$1" "$2" refs/heads/su)"
  if [ "$r" = absent ]; then printf absent
  elif [ "$r" = "$(git -C "$1/W" rev-parse refs/heads/su)" ]; then printf landed
  else printf other; fi
}
pu_real() { ( cd "$1/W" && git push -u origin su ) >/dev/null 2>&1; printf '%s' "$?"; }
# pu-absent: no hook at all. git runs none, and neither does the wrapper; the push lands.
PU_W="$(pu_world absent nohook)"
ss_assert "pu-hook-absent" "rc=$(pu_run "$PU_SRC" "$PU_W")|$(pu_landed "$PU_W" R1)|stdout=$(wc -c < "$PU_W/stdout" | tr -d ' ')" \
  "rc=0|landed|stdout=0" "no pre-push hook: exit 0, the branch lands at the local sha, and stdout carries nothing"

# THE SCENARIOS. Each builds a fresh world and prints one summary line.
pu_sc_pass() { local d; d="$(pu_world "pass-$2")"
  printf 'rc=%s ref=%s n=%s' "$(pu_run "$1" "$d")" "$(pu_landed "$d" R1)" "$(pu_n "$d")"; }
pu_sc_refuse() { local d; d="$(pu_world "refuse-$2")"; : > "$d/refuse-all"
  printf 'rc=%s ref=%s n=%s' "$(pu_run "$1" "$d")" "$(pu_landed "$d" R1)" "$(pu_n "$d")"; }

PU_PASS="$(pu_sc_pass "$PU_SRC" shipped)"
ss_assert "pu-hook-passes" "$PU_PASS|stdout=$(wc -c < "$PU_D/pass-shipped/stdout" | tr -d ' ')|up=$(git -C "$PU_D/pass-shipped/W" rev-parse --abbrev-ref 'su@{upstream}' 2>/dev/null)" \
  "rc=0 ref=landed n=1|stdout=0|up=origin/su" \
  "a passing hook: the remote ref is created at the local sha, the hook ran EXACTLY once, stdout is empty, and the upstream is origin/su"
PU_REF="$(pu_sc_refuse "$PU_SRC" shipped)"
PU_REF_OUT="$(pu_out "$PU_D/refuse-shipped")"
ss_assert "pu-hook-refuses" \
  "$PU_REF|probe=$(grep -c '^# probe: ' "$PU_REF_OUT" 2>/dev/null)|blocked=$(grep -c '^# probe: pre-push: BLOCKED' "$PU_REF_OUT" 2>/dev/null)|stdout=$(grep -c . "$PU_D/refuse-shipped/stdout")/$(grep -c '^HOOK-REFUSED 1 artifact paths$' "$PU_D/refuse-shipped/stdout")|tracked=$(git -C "$PU_D/refuse-shipped/W" ls-files -- _bmad-output | grep -c .)" \
  "rc=3 ref=absent n=1|probe=6|blocked=1|stdout=1/1|tracked=0" \
  "a refusing hook: exit 3, nothing pushed, the hook ran once, the record holds the header plus the hook's 5 output lines as '# probe:', stdout is the one HOOK-REFUSED line naming the FAIL phase, and the record is untracked"

PU_W="$(pu_world prerecv)"
printf '#!/usr/bin/env bash\necho "remote: refused by pre-receive" >&2\nexit 1\n' > "$PU_W/R1/hooks/pre-receive"; chmod +x "$PU_W/R1/hooks/pre-receive"
ss_assert "pu-remote-refuses" "rc=$(pu_run "$PU_SRC" "$PU_W")|$(pu_landed "$PU_W" R1)|n=$(pu_n "$PU_W")|$(cat "$PU_W/stdout")" \
  "rc=4|absent|n=1|TRANSPORT 1" \
  "the hook passes and the remote's pre-receive refuses: exit 4, TRANSPORT on stdout, the hook ran once, nothing landed"

PU_W="$(pu_world notout)"; git -C "$PU_W/W" checkout -q main
ss_assert "pu-not-checked-out" "rc=$(pu_run "$PU_SRC" "$PU_W")|n=$(pu_n "$PU_W")|$(pu_landed "$PU_W" R1)" \
  "rc=2|n=0|absent" "the self-update branch is not checked out: exit 2 before the hook runs, nothing pushed"

# A DIVERGED REMOTE. R1 holds su at a commit that is not an ancestor of the local one.
pu_diverge() { local c
  c="$(git -C "$1/W" commit-tree -p main -m other "$(git -C "$1/W" rev-parse 'main^{tree}')")" \
    && git -C "$1/W" push -q --no-verify origin "$c:refs/heads/su" >/dev/null 2>&1; }
PU_W="$(pu_world divpass)"; pu_diverge "$PU_W"
ss_assert "pu-diverged-pass" "rc=$(pu_run "$PU_SRC" "$PU_W")|n=$(pu_n "$PU_W")|$(pu_landed "$PU_W" R1)" \
  "rc=4|n=1|other" "a remote that diverged, hook passing: the non-fast-forward push fails as TRANSPORT (exit 4) and the remote keeps its commit"
PU_W="$(pu_world divref)"; pu_diverge "$PU_W"; : > "$PU_W/refuse-all"
ss_assert "pu-diverged-refuse" "rc=$(pu_run "$PU_SRC" "$PU_W")|n=$(pu_n "$PU_W")|$(pu_landed "$PU_W" R1)" \
  "rc=3|n=1|other" "a remote that diverged, hook refusing: HOOK-REFUSED (exit 3) and nothing pushed"

# THE HOOK'S ARGV AND STDIN ARE THE REAL PUSH'S, with `remote.origin.pushurl` set to R2 while the
# fetch url stays R1. The hook refuses, so the real push moves nothing and the wrapper then sees the
# same world. CONTROL: the real push with the pushurl removed feeds a DIFFERENT argv, so the
# comparison can tell two pushes apart.
PU_BE="$(pu_world byteeq)"; : > "$PU_BE/refuse-all"
git -C "$PU_BE/W" config remote.origin.pushurl "$PU_BE/R2"
pu_real "$PU_BE" >/dev/null
PU_BE_REAL="$PU_BE/run-$(pu_n "$PU_BE")"
pu_be_rc="$(pu_run "$PU_SRC" "$PU_BE")"
PU_BE_WRAP="$PU_BE/run-$(pu_n "$PU_BE")"
ss_assert "pu-argv-stdin-as-git" \
  "rc=$pu_be_rc|n=$(pu_n "$PU_BE")|$(cmp -s "$PU_BE_REAL" "$PU_BE_WRAP" && echo byte-equal || echo differ)|$(grep -c "^ARGV:origin|$PU_BE/R2\$" "$PU_BE_WRAP")|$(grep -vc '^ARGV:' "$PU_BE_WRAP")" \
  "rc=3|n=2|byte-equal|1|1" \
  "the wrapper's hook argv (remote name, PUSH url) and its one stdin ref line are byte-equal to a real git push's to the same bare remote"
git -C "$PU_BE/W" config --unset remote.origin.pushurl
pu_real "$PU_BE" >/dev/null
ss_assert "pu-argv-control" "$(cmp -s "$PU_BE_REAL" "$PU_BE/run-$(pu_n "$PU_BE")" && echo byte-equal || echo differ)" "differ" \
  "control: a real push with the pushurl removed feeds a different argv, so byte-equality above is a comparison that can fail"

# PUSH URL, NOT FETCH URL, FOR THE REMOTE SIDE OF THE REF LINE. (1) The fetch remote R1 already
# holds the local sha while the push url R2 lacks it: git feeds the hook a ref line with a zero
# remote sha. Real push first, refusing, then the wrapper.
pu_sc_pushurl() { local d; d="$(pu_world "pushurl-$2")"
  git -C "$d/W" push -q --no-verify origin su >/dev/null 2>&1
  git -C "$d/W" config remote.origin.pushurl "$d/R2"; : > "$d/refuse-all"
  pu_real "$d" >/dev/null; local real="$d/run-$(pu_n "$d")" rc
  rc="$(pu_run "$1" "$d")"
  printf 'rc=%s R2=%s n=%s %s' "$rc" "$(pu_landed "$d" R2)" "$(( $(pu_n "$d") - 1 ))" \
    "$(cmp -s "$real" "$d/run-$(pu_n "$d")" && echo byte-equal || echo differ)"
}
PU_S_PUSHURL="$(pu_sc_pushurl "$PU_SRC" shipped)"
ss_assert "pu-pushurl-side" "$PU_S_PUSHURL|$(grep -c ' 0000000000000000000000000000000000000000$' "$PU_D/pushurl-shipped/run-2")" \
  "rc=3 R2=absent n=1 byte-equal|1" \
  "fetch url already at the local sha, push url lacking it, hook refusing: exit 3, nothing on the push url, the hook ran once, fed the zero-sha line a real push feeds"
# (2) The remote is already at the local sha: git still runs the hook, on EMPTY stdin.
pu_sc_current() { local d; d="$(pu_world "current-$2")"
  git -C "$d/W" push -q --no-verify origin su >/dev/null 2>&1; : > "$d/refuse-all"
  pu_real "$d" >/dev/null; local before; before="$(pu_n "$d")"; local real="$d/run-$before" rc
  rc="$(pu_run "$1" "$d")"
  if [ "$(pu_n "$d")" -gt "$before" ]; then
    printf 'rc=%s real=%s n=%s stdin=%s %s' "$rc" "$before" "$(( $(pu_n "$d") - before ))" \
      "$(grep -vc '^ARGV:' "$d/run-$(pu_n "$d")")" \
      "$(cmp -s "$real" "$d/run-$(pu_n "$d")" && echo byte-equal || echo differ)"
  else
    printf 'rc=%s real=%s n=0 stdin=none norun' "$rc" "$before"
  fi
}
PU_S_CURRENT="$(pu_sc_current "$PU_SRC" shipped)"
ss_assert "pu-remote-current" "$PU_S_CURRENT" \
  "rc=3 real=1 n=1 stdin=0 byte-equal" \
  "the remote already at the local sha: a real push runs the hook on empty stdin (real=1), and so does the wrapper -- exit 3 on a refusing hook, once, byte-equal"
# (3) The fetch url does not exist, the push url does: the push is decided on the push url alone.
pu_sc_nofetch() { local d; d="$(pu_world "nofetch-$2")"
  git -C "$d/W" config remote.origin.pushurl "$d/R2"
  git -C "$d/W" config remote.origin.url "$d/nonexistent.git"
  printf 'rc=%s R2=%s n=%s' "$(pu_run "$1" "$d")" "$(pu_landed "$d" R2)" "$(pu_n "$d")"
}
ss_assert "pu-fetch-url-missing" "$(pu_sc_nofetch "$PU_SRC" shipped)" "rc=0 R2=landed n=1" \
  "a fetch url that does not exist and a valid push url: exit 0, the branch lands on the push url, the hook ran once"

# SIGPIPE. `git push` runs hooks with SIGPIPE ignored, so a hook's `yes | head -1` sees EPIPE and
# not a 141. The wrapper ignores it the same way. Each drive RESETS the disposition to default
# first with perl, because this fixture may itself run under a `git push` hook with SIGPIPE
# already ignored, which would hide a wrapper that forgot to ignore it.
if ! command -v perl >/dev/null 2>&1; then
  printf '  SKIP  %-16s perl is not on PATH, so SIGPIPE cannot be reset to default and the arm cannot discriminate\n' "pu-sigpipe"
else
  pu_dfl() { perl -e '$SIG{PIPE} = "DEFAULT"; exec @ARGV or exit 127' "$@"; }
  pu_sc_sigpipe() { local d; d="$(pu_world "sigpipe-$2")"; : > "$d/sigpipe"
    printf 'rc=%s ref=%s n=%s' "$(pu_run "$1" "$d" pu_dfl)" "$(pu_landed "$d" R1)" "$(pu_n "$d")"; }
  PU_S_SIGPIPE="$(pu_sc_sigpipe "$PU_SRC" shipped)"
  ss_assert "pu-sigpipe" "$PU_S_SIGPIPE" "rc=0 ref=landed n=1" \
    "a hook that fails iff yes|head -1 died of SIGPIPE passes under the wrapper, driven with SIGPIPE at its default"
  PU_SP="$PU_D/sigpipe-shipped"
  ss_assert "pu-sigpipe-control" \
    "$( ( cd "$PU_SP/W" && pu_dfl .git/hooks/pre-push origin x </dev/null >/dev/null 2>&1 ); echo $? )|$( ( cd "$PU_SP/W" && perl -e '$SIG{PIPE} = "IGNORE"; exec @ARGV or exit 127' .git/hooks/pre-push origin x </dev/null >/dev/null 2>&1 ); echo $? )" \
    "1|0" "control: the same hook run by hand fails with SIGPIPE at default and passes with it ignored, so the cell above is the wrapper's trap"
fi

# X1. A CONFIGURED REFSPEC MAPS su ONTO main. A real push feeds the hook refs/heads/main (control)
#     and the hook refuses it; the wrapper pushes only the one ref its hook judged, so main does
#     not move.
pu_sc_x1() { local d m; d="$(pu_world "x1-$2")"
  git -C "$d/W" config remote.origin.push 'refs/heads/su:refs/heads/main'; printf 'refs/heads/main' > "$d/refuse-stdin"
  m="$(pu_at "$d" R1 refs/heads/main)"
  printf 'rc=%s main=%s su=%s n=%s up=%s' "$(pu_run "$1" "$d")" \
    "$([ "$(pu_at "$d" R1 refs/heads/main)" = "$m" ] && echo kept || echo moved)" "$(pu_landed "$d" R1)" "$(pu_n "$d")" \
    "$(git -C "$d/W" rev-parse --abbrev-ref 'su@{upstream}' 2>/dev/null || echo none)"
}
PU_S_X1="$(pu_sc_x1 "$PU_SRC" shipped)"
ss_assert "pu-x1-refspec" "$PU_S_X1" "rc=0 main=kept su=landed n=1 up=origin/su" \
  "remote.origin.push maps su onto main: the wrapper pushes refs/heads/su only, main is not moved, the upstream is origin/su"
PU_X="$(pu_world x1real)"; git -C "$PU_X/W" config remote.origin.push 'refs/heads/su:refs/heads/main'; printf 'refs/heads/main' > "$PU_X/refuse-stdin"
pu_x1_m="$(pu_at "$PU_X" R1 refs/heads/main)"; pu_x1_rc="$(pu_real "$PU_X")"
ss_assert "pu-x1-control" "rc=$pu_x1_rc|$(grep -c ' refs/heads/main ' "$PU_X/run-1")|$([ "$(pu_at "$PU_X" R1 refs/heads/main)" = "$pu_x1_m" ] && echo kept || echo moved)" \
  "rc=1|1|kept" "control: a real git push in the same world feeds the hook refs/heads/main, so the mapping is live and the hook can refuse it"

# X2. push.followTags WITH AN ANNOTATED TAG. A real push feeds the hook the tag (control); the
#     wrapper pushes no tag.
pu_sc_x2() { local d; d="$(pu_world "x2-$2")"
  git -C "$d/W" tag -a -m t v1 && git -C "$d/W" config push.followTags true; printf 'refs/tags/' > "$d/refuse-stdin"
  printf 'rc=%s tag=%s su=%s n=%s' "$(pu_run "$1" "$d")" "$([ "$(pu_at "$d" R1 refs/tags/v1)" = absent ] && echo absent || echo present)" \
    "$(pu_landed "$d" R1)" "$(pu_n "$d")"
}
PU_S_X2="$(pu_sc_x2 "$PU_SRC" shipped)"
ss_assert "pu-x2-followtags" "$PU_S_X2" "rc=0 tag=absent su=landed n=1" \
  "push.followTags and an annotated tag on the pushed commit: the branch lands and the tag does not"
PU_X="$(pu_world x2real)"; git -C "$PU_X/W" tag -a -m t v1; git -C "$PU_X/W" config push.followTags true; printf 'refs/tags/' > "$PU_X/refuse-stdin"
pu_x2_rc="$(pu_real "$PU_X")"
ss_assert "pu-x2-control" "rc=$pu_x2_rc|$(grep -c '^refs/tags/v1 ' "$PU_X/run-1")" "rc=1|1" \
  "control: a real git push in the same world feeds the hook refs/tags/v1, so the tag would have been pushed"

# X3. TWO PUSH URLS. git runs the hook once per url; the wrapper refuses before running it.
pu_sc_x3() { local d; d="$(pu_world "x3-$2")"
  git -C "$d/W" remote set-url --add --push origin "$d/R1"; git -C "$d/W" remote set-url --add --push origin "$d/R2"
  printf 'rc=%s n=%s R1=%s R2=%s' "$(pu_run "$1" "$d")" "$(pu_n "$d")" "$(pu_landed "$d" R1)" "$(pu_landed "$d" R2)"
}
PU_S_X3="$(pu_sc_x3 "$PU_SRC" shipped)"
PU_S_X3="$PU_S_X3 out=$(tr ' ' _ < "$PU_D/x3-shipped/stdout")"
ss_assert "pu-x3-multiurl" "${PU_S_X3% out=*}" "rc=2 n=0 R1=absent R2=absent" \
  "a remote with two push urls: exit 2, the hook never ran, nothing pushed to either url"
pu_real "$PU_D/x3-shipped" >/dev/null
ss_assert "pu-x3-control" "$(pu_n "$PU_D/x3-shipped")" "2" \
  "control: a real git push in the same world runs the hook twice, once per push url"

# X4. A HOOK THAT MOVES THE BRANCH. It judged one sha and committed another; nothing is pushed.
pu_sc_x4() { local d; d="$(pu_world "x4-$2")"; : > "$d/mutate"
  printf 'rc=%s n=%s su=%s' "$(pu_run "$1" "$d")" "$(pu_n "$d")" "$(pu_at "$d" R1 refs/heads/su | sed 's/^[0-9a-f]\{40\}$/present/')"
}
PU_S_X4="$(pu_sc_x4 "$PU_SRC" shipped)"
ss_assert "pu-x4-moved" "$PU_S_X4" "rc=2 n=1 su=absent" \
  "a hook that commits on the branch and passes: exit 2, the hook ran once, nothing pushed"

# A1. THE HOOK-REFUSED DISCARD SEQUENCE, END TO END, as SKILL.md step 2 spells it. The
#     self-update branch commits the slice and the gate record; the wrapper's gate-record check
#     accepts that record and the hook refuses; then: checkout the original branch, `git show` the
#     record back, the name-only check against the written set, `branch -D`. Afterwards HEAD is the
#     original branch, the self-update branch is gone, and both records are on disk and uncommitted.
#     The gate record is a REAL one for the pu range rather than the NOT-REQUIRED path the other
#     worlds take, because a committed record of any shape is what this world restores: a record the
#     checker could not match would be refused before the hook, and the HOOK-REFUSED path never run.
PU_A="$(pu_world a1)"; : > "$PU_A/refuse-all"
PU_A_GATE=_bmad-output/ai-dlc-update/self-update-gate-20990101T000000Z.md
PU_A_SLICE=scripts/ai-dlc/slice.sh
mkdir -p "$PU_A/W/_bmad-output/ai-dlc-update" "$PU_A/W/scripts/ai-dlc"
printf '# gate record\n# base-sha: %s\n# theirs-sha: %s\n# input: -\tABSENT\tcore/git-hooks/pre-push\n\n# verdict: OK\n' \
  "$PU_DB" "$PU_DT" > "$PU_A/W/$PU_A_GATE"
printf '#!/usr/bin/env bash\nexit 0\n' > "$PU_A/W/$PU_A_SLICE"
# The ORIGINAL branch is the commit the self-update branch was cut from, as in step 2.
git -C "$PU_A/W" branch -q orig
git -C "$PU_A/W" add -- "$PU_A_GATE" "$PU_A_SLICE" && git -C "$PU_A/W" commit -q -m self-update
pu_a_gate_blob="$(git -C "$PU_A/W" rev-parse "su:$PU_A_GATE")"
# A record the branch does NOT hold: a gate record written after the commit. The restore must leave
# it byte-identical; a bare `git show ... > <path>` truncates it before git fails, which is the
# defect this world exists for. Its name sorts BELOW the committed one, so the checker's newest-by-
# name pick still reads the committed record.
PU_A_UNC=_bmad-output/ai-dlc-update/self-update-gate-19990101T000001Z.md
printf '# gate record, written after the commit\n' > "$PU_A/W/$PU_A_UNC"
pu_a_unc_blob="$(git -C "$PU_A/W" hash-object "$PU_A_UNC")"
pu_a_rc="$(pu_run "$PU_SRC" "$PU_A")"
PU_A_PUSHREC="$(cat "$PU_A/outname")"
# THE RESTORE, AS SKILL.md SPELLS IT: through a temporary file, moved into place only on success.
pu_a_restore() { git -C "$PU_A/W" show "su:$1" > "$PU_A/W/$1.restore" 2>/dev/null && mv "$PU_A/W/$1.restore" "$PU_A/W/$1"; rm -f "$PU_A/W/$1.restore"; return 0; }
git -C "$PU_A/W" checkout -q orig \
  && pu_a_restore "$PU_A_GATE" && pu_a_restore "$PU_A_UNC"
pu_a_names="$(git -C "$PU_A/W" diff --name-only orig su | grep -c .)" || pu_a_names=0
pu_a_extra="$(git -C "$PU_A/W" diff --name-only orig su | grep -vxF -e "$PU_A_GATE" -e "$PU_A_SLICE" | grep -c .)" || pu_a_extra=0
[ "$pu_a_extra" -eq 0 ] && git -C "$PU_A/W" branch -q -D su
pu_a_file() { # pu_a_file <path> -> untracked | tracked | missing
  if [ ! -f "$PU_A/W/$1" ]; then printf missing
  elif git -C "$PU_A/W" ls-files --error-unmatch -- "$1" >/dev/null 2>&1; then printf tracked
  else printf untracked; fi
}
ss_assert "pu-a1-discard" \
  "rc=$pu_a_rc|names=$pu_a_names|extra=$pu_a_extra|head=$(git -C "$PU_A/W" symbolic-ref -q HEAD)|su=$(git -C "$PU_A/W" rev-parse -q --verify refs/heads/su >/dev/null && echo present || echo gone)|R1=$(pu_landed "$PU_A" R1)|gate=$(pu_a_file "$PU_A_GATE"),$([ "$(git -C "$PU_A/W" hash-object "$PU_A_GATE")" = "$pu_a_gate_blob" ] && echo same || echo changed)|push=$(pu_a_file "$PU_A_PUSHREC"),$(grep -c '^# probe: ' "$PU_A/W/$PU_A_PUSHREC" 2>/dev/null)|slice=$(pu_a_file "$PU_A_SLICE")|unc=$(pu_a_file "$PU_A_UNC"),$([ "$(git -C "$PU_A/W" hash-object "$PU_A_UNC")" = "$pu_a_unc_blob" ] && echo same || echo changed)|tmp=$(find "$PU_A/W/_bmad-output" -name '*.restore' | grep -c .)" \
  "rc=3|names=2|extra=0|head=refs/heads/orig|su=gone|R1=absent|gate=untracked,same|push=untracked,6|slice=missing|unc=untracked,same|tmp=0" \
  "after the gate-record check accepted the committed record, HOOK-REFUSED and the step-2 discard: HEAD is the original branch, the self-update branch is gone, nothing was pushed, the gate record is restored byte-for-byte and the push record carries its '# probe:' lines -- both uncommitted -- the slice left with the branch, and a record the branch never held is left byte-for-byte with no temporary file behind"
# CONTROL, ONE PROPERTY APART: the bare redirect the restore replaced empties that same record.
printf '# gate record, written after the commit\n' > "$PU_A/W/$PU_A_UNC.ctl"
git -C "$PU_A/W" show "orig:$PU_A_UNC.ctl" > "$PU_A/W/$PU_A_UNC.ctl" 2>/dev/null
ss_assert "pu-a1-restore-control" "bytes=$(wc -c < "$PU_A/W/$PU_A_UNC.ctl" | tr -d ' ')" "bytes=0" \
  "control: a bare redirect of git show straight onto a record the branch does not hold truncates it -- the hazard the temporary-file restore exists for is live here"

# --- THE READ-SET SKIP DECIDES THE SAME WHOEVER STARTS THE HOOK ------------------------------
# `git push` prepends git's exec-path to its hook's PATH and sets GIT_EXEC_PATH; this wrapper
# `exec`s the hook with neither. The pre-push hook's tool keys used to resolve on that PATH, so the
# same tree decided differently under the two, and each push reset the other's key records. The
# world's hook sources the RESOLVED hook's FIXTURE_POOL block and records `apply_readset_skip`'s
# decision; it runs once through the wrapper, under a plain PATH with no GIT_EXEC_PATH, and once
# through a real `git push`. The two `.kdec` and `.ftools` must be byte-equal, with the fixture
# skipped and its `git` row present. CONTROL, one property apart: the same drive with the block's
# tool dirs replaced by the inherited PATH must DIFFER, so the equality is one that can fail. The
# hook exits 0 so the wrapper writes no record into the tree it is judging.
# The hook is located by sg_hook, as the later arms locate it (from this file's own
# directory), never through the enclosing repository: `git rev-parse --show-toplevel` answers
# about whatever repository ENCLOSES the fixture, which in a sandbox is none, or a stranger's.
PU_TK_HOOK="$(sg_hook)"
[ -n "$PU_TK_HOOK" ] && echo "HERMETIC-CONSUMED $PU_TK_HOOK"
if [ -z "$PU_TK_HOOK" ] || ! grep -q '^readset_tools() ' "$PU_TK_HOOK"; then
  printf '  SKIP  pu-readset-*   no consumer pre-push hook with readset_tools in this tree\n'
  fx_dist_layout "$DIR" && fx_skip_exit "$DIR"
else
  PU_TK_P="$PU_D/tk.pool.sh"
  # pool_span's first line defaults the store to <world>.verdicts, so the world's pool run and its hook file no
  # record in the real verdict store.
  . "$DIR/../lib/pool-span.sh" || broken "cannot source lib/pool-span.sh"
  pool_span "$PU_TK_HOOK" "$PU_TK_P" FIXTURE_POOL || broken "pool_span could not extract the FIXTURE_POOL span from $PU_TK_HOOK"
  PU_TK_X="$(sed -n 's|^FXROOT="\([A-Za-z0-9_./-]*\)/"$|\1|p' "$PU_TK_P" | sort -u)"
  PU_TK_PLAIN="/usr/bin:/bin:/usr/sbin:/sbin"
  # pu_tk_world <name> <pool>: a pu world whose su commit adds fixture fa reading src/t.sh, a script
  # that names git; its key record is written once by the pool under the plain PATH.
  pu_tk_world() {
    local d; d="$(pu_world "$1")"
    mkdir -p "$d/W/$PU_TK_X/fa" "$d/W/src" \
      && printf 'exit 0\n' > "$d/W/$PU_TK_X/fa/run.sh" && printf 'git status\n' > "$d/W/src/t.sh" \
      && printf 'fa\tsrc/t.sh\n' > "$d/W/.ai-dlc-fixture-readsets.tsv" \
      && git -C "$d/W" add -A && git -C "$d/W" commit -q -m fixtures \
      || { printf 'FIXTURE ERROR: pu_tk_world %s did not build\n' "$1" >&2; exit 1; }
    ( cd "$d/W" && env -u GIT_EXEC_PATH PATH="$PU_TK_PLAIN" AI_DLC_READSET_LIVE_TRACE=0 AI_DLC_FIXTURE_JOBS=1 \
        bash -c '. "$1" 2>/dev/null; run_fixtures' _ "$2" ) >/dev/null 2>&1
    { printf '#!/usr/bin/env bash\nD="%s"; P="%s"\n' "$d" "$2"
      printf '%s\n' 'o="$D/tk.$(cat "$D/tag")"; mkdir -p "$o" || exit 1' 'printf "%s\n" "${PATH%%:*}" > "$o/path1"' \
        'cd "$(git rev-parse --show-toplevel)" || exit 1' '. "$P" 2>/dev/null' \
        'for f in "$FXROOT"*/; do [ -f "$f/run.sh" ] && printf "%s\n" "$f"; done > "$o/list"' \
        'apply_readset_skip "$o/list" "$o" > "$o/ann" 2>&1' 'exit 0'; } > "$d/W/.git/hooks/pre-push"
    chmod +x "$d/W/.git/hooks/pre-push"
    printf '%s\n' "$d"
  }
  # pu_tk_drive <world>: the wrapper, then a real push; prints both runs' summary.
  pu_tk_drive() {
    local d="$1" w r
    printf 'wrap\n' > "$d/tag"; w="$(pu_run "$PU_SRC" "$d" env -u GIT_EXEC_PATH PATH="$PU_TK_PLAIN")"
    printf 'real\n' > "$d/tag"; r="$(pu_real "$d")"
    printf 'rc=%s/%s first=%s kdec=%s ftools=%s fa=%s git=%s' "$w" "$r" \
      "$([ "$(cat "$d/tk.wrap/path1" 2>/dev/null)" != "$(cat "$d/tk.real/path1" 2>/dev/null)" ] && echo differ || echo same)" \
      "$(cmp -s "$d/tk.wrap/.kdec" "$d/tk.real/.kdec" && echo equal || echo differ)" \
      "$(cmp -s "$d/tk.wrap/.ftools" "$d/tk.real/.ftools" && echo equal || echo differ)" \
      "$(awk -F'\t' '$1 == "fa" { print $2 }' "$d/tk.real/.kdec" 2>/dev/null)" \
      "$(cut -f2 "$d/tk.real/.ftools" 2>/dev/null | grep -c '/git$')"
  }
  PU_TK_W="$(pu_tk_world tkfix "$PU_TK_P")"
  ss_assert "pu-readset-same" "$(pu_tk_drive "$PU_TK_W")" "rc=0/0 first=differ kdec=equal ftools=equal fa=skip git=1" \
    "the hook run through the wrapper (plain PATH) and through git push (exec-path first) decides the same skip set from the same tool keys, and the fixture whose script names git skips"
fi
unset GIT_CONFIG_NOSYSTEM GIT_CONFIG_GLOBAL GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL

fi
if sg stg; then
# --- A STAGING WRITE THAT FAILS IS UNDECIDED (BL-360) -------------------------------------
# Every loop in the gate reads a file `gate_stage` wrote into `$TMP`. The heredocs these replaced
# ran their loop ZERO times when bash 3.2 could not write the body's temp file, and at the
# differential loop zero iterations is `deferred=0` — no DEFER row, the OK this gate exists to
# withhold. FORCED, NEVER SAMPLED: a `mktemp` stub on PATH creates the gate's own `$TMP` and puts
# a DIRECTORY where `$TMP/gating` will be written, so exactly that one staging write fails
# (EISDIR) while the record and every other stage land. It claims only the gate's
# `self-update-gate-XXXXXX` call and logs each claim; the cell asserts it fired.
SG="$(mktemp -d "${TMPDIR:-/tmp}/su-gate-stage.XXXXXX")"
SG_REAL_MKTEMP="$(command -v mktemp)"
printf '#!/bin/bash\ncase "$*" in\n  *self-update-gate-XXXXXX*) d="$(%s "$@")" || exit $?; mkdir "$d/gating"; echo fired >> %s/fired; printf "%%s\\n" "$d" ;;\n  *) exec %s "$@" ;;\nesac\n' \
  "$SG_REAL_MKTEMP" "$SG" "$SG_REAL_MKTEMP" > "$SG/mktemp"
chmod +x "$SG/mktemp"
# sg_scan_of <captured gate output> -> "und=<n> defer=<n> fired=<n>" on the base seed. `fired` counts the
# stub's log, so each caller clears that log first.
#   und   UNDECIDED rows naming the gating-script set's staging
#   defer gate-defer.sh's own DEFER row, which only the differential loop can emit
sg_scan_of() {
  local o="$1"
  printf 'und=%s defer=%s fired=%s\n' \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-UNDECIDED" && $3 ~ /^the gating-script set could not be staged/' | grep -c .)" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-DEFER" && $2 == "gate-defer.sh"' | grep -c .)" \
    "$(grep -c . "$SG/fired" 2>/dev/null || echo 0)"
}
rm -f "$SG/fired"
sg_out="$(PATH="$SG:$PATH" bash "$GATE" "$DIST" "$BASE" "$THEIRS" "$CONS" 2>/dev/null)"
ss_assert "stage-gating-refused" "$(sg_scan_of "$sg_out")" "und=1 defer=0 fired=1" \
  "a gating-script set that cannot be staged is UNDECIDED, and the stub that broke it is shown to fire"
rm -f "$SG/fired"
seed_run
ss_assert "stage-gating-healthy" "$(sg_scan_of "$SEED_OUT")" "und=0 defer=1 fired=0" \
  "the same seed unstubbed reaches the differential and defers on gate-defer.sh, so the refusal is the staging write"
rm -rf "$SG"

fi
# --- SHARD d HELPER (qw mp av hk): sd_assert returns the verdict, 0 when got == want.
sd_assert() { # sd_assert <label> <got> <want> <why> -> 0 when got == want
  local _m
  if [ "$2" = "$3" ]; then printf -v _m '%-16s %s' "$1" "$4"; ok "$_m"; return 0; fi
  printf -v _m '%-16s got=[%s] want=[%s]  %s' "$1" "$2" "$3" "$4"; bad "$_m"; return 1
}
if sg qw; then
# --- A NON-ASCII PATH IS LISTED RAW AND READ BY ITS RAW NAME (BL-364) ---------------------------
# Under git's default `core.quotePath` a name carrying a byte above 0x7f is listed C-quoted —
# `"core/scripts/caf\303\251.sh"` — and every reader below compares that line against a raw name.
# Three listing sites and one hook-text derivation decide what this gate sees, and each loses the
# accented path in a different direction:
#   INVOKED  (the hook's script list)  an ASCII-only name class captured no `café.sh` at all;
#   CHANGED  (the core/scripts/ diff)  the quoted basename `caf\303\251.sh"` joins no hook name;
#   R2_CAND  (the rulebook candidates) `${r2p#core/}` strips nothing off a quoted line, so a
#            consumer that ALREADY holds theirs' `café.md` reads as missing it — a false DEFER.
# The first two fail in the ACQUITTING direction: a changed gating script the consumer's hook runs
# drops out of GATING and the gate says SELF-UPDATE-OK for the pull that replaces it.
#
# BOTH LOCALES, because the class fix is a claim about bytes: a bracket class behaves differently
# under UTF-8 and under C, and a cell run in one locale cannot speak for the other.
#
# The range-emptiness test at the bucket derivation (`[ -n "$(git … diff --name-only …)" ]`) carries
# the flag too but owes no cell: quoting changes a non-empty listing's bytes, never its emptiness.
QU="$(printf 'caf\303\251')"
QW="$(mktemp -d "${TMPDIR:-/tmp}/su-gate-quote.XXXXXX")"
qw_git() { git -C "$1" -c user.email=f@x -c user.name=f -c commit.gpgsign=false "${@:2}"; }
# qw_world <dir> <kind:script|rulebook> -> writes <dir>/{dist,cons} and <dir>/{B,T}
qw_world() {
  local w="$1"
  mkdir -p "$w/dist/core/rules" "$w/dist/core/scripts" "$w/cons/.githooks" "$w/cons/scripts/ai-dlc"
  git -C "$w/dist" init -q
  printf '1.0.0\n' > "$w/dist/VERSION"
  # One machinery path, never touched again: arm C resolves its population from it, and an
  # empty machinery set is UNDECIDED for every run (see the ss world above).
  printf 'qw machinery\n' > "$w/dist/core/rules/qw.md"
  if [ "$2" = script ]; then
    printf '#!/bin/sh\nexit 0\n' > "$w/dist/core/scripts/plain.sh"
    printf '#!/bin/sh\nexit 0\n' > "$w/dist/core/scripts/$QU.sh"
    printf '#!/bin/sh\nexit 0\n' > "$w/cons/scripts/ai-dlc/plain.sh"
    printf '#!/bin/sh\nexit 0\n' > "$w/cons/scripts/ai-dlc/$QU.sh"
    chmod +x "$w/cons/scripts/ai-dlc"/*.sh
    # NEAR-MISSES for the widened name class: a path ended by `;`, one inside double quotes, one
    # inside single quotes, and two on one line joined by `&&`. Each must yield exactly its own
    # name — an over-capture would emit one joined row, or a row carrying the delimiter.
    for nm in semi dq sq a1 a2 ca cb ka kb ea eb ha hb; do
      printf '#!/bin/sh\nexit 0\n' > "$w/dist/core/scripts/$nm.sh"
      printf '#!/bin/sh\nexit 0\n' > "$w/cons/scripts/ai-dlc/$nm.sh"
    done
    chmod +x "$w/cons/scripts/ai-dlc"/*.sh
    { printf '#!/usr/bin/env bash\nbash scripts/ai-dlc/plain.sh\nbash scripts/ai-dlc/%s.sh\n' "$QU"
      printf 'bash scripts/ai-dlc/semi.sh;\nbash "scripts/ai-dlc/dq.sh"\n'
      printf "bash 'scripts/ai-dlc/sq.sh'\n"
      printf 'bash scripts/ai-dlc/a1.sh && bash scripts/ai-dlc/a2.sh\n'
      # SEPARATOR near-misses: a name followed by `,` `:` `=` `#` must stop there. The second
      # member is a BARE name, because that is the shape that joins: before a `/` the old class
      # backtracks and splits correctly, so a full-path second member cannot discriminate.
      printf 'L=scripts/ai-dlc/ca.sh,cb.sh\n'
      printf 'P=scripts/ai-dlc/ka.sh:kb.sh\n'
      printf 'bash scripts/ai-dlc/ea.sh=eb.sh\n'
      printf 'bash scripts/ai-dlc/ha.sh#hb.sh\n'; } > "$w/cons/.githooks/pre-push"
  else
    printf '#!/usr/bin/env bash\n# invokes no scripts/ai-dlc/ validator\nexit 0\n' > "$w/cons/.githooks/pre-push"
    # A fixture whose non-comment code resolves a rulebook file in the live tree: both of R2's
    # patterns match it, so the arm's only remaining question is whether the rulebook changes.
    mkdir -p "$w/dist/core/fixtures/qw-coupled"
    printf '#!/usr/bin/env bash\ncat "$D_ROOT/core/skills/ai-dlc/steps/%s.md"\n' "$QU" > "$w/dist/core/fixtures/qw-coupled/run.sh"
    mkdir -p "$w/dist/core/skills/ai-dlc/steps"
    printf '# step at base\n' > "$w/dist/core/skills/ai-dlc/steps/$QU.md"
    # A rulebook path carrying a SPACE, changed in the range and already held at theirs by the
    # consumer. A `for` over the candidate list split it into `steps/a` and `b.md`, neither of
    # which is a consumer file, and the arm deferred a pull whose rulebook was already current.
    printf '# spaced step at base\n' > "$w/dist/core/skills/ai-dlc/steps/a b.md"
  fi
  chmod +x "$w/cons/.githooks/pre-push"
  qw_git "$w/dist" add -A >/dev/null 2>&1; qw_git "$w/dist" commit -qm base >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/B"
  printf '1.1.0\n' > "$w/dist/VERSION"
  if [ "$2" = script ]; then
    printf '#!/bin/sh\n# reworded, still passes\nexit 0\n' > "$w/dist/core/scripts/plain.sh"
    printf '#!/bin/sh\n# the new check finds something\nexit 1\n' > "$w/dist/core/scripts/$QU.sh"
    for nm in semi dq sq a1 a2 ca cb ka kb ea eb ha hb; do printf '#!/bin/sh\n# reworded\nexit 0\n' > "$w/dist/core/scripts/$nm.sh"; done
  else
    printf '# step at theirs\n' > "$w/dist/core/skills/ai-dlc/steps/$QU.md"
    # The consumer ALREADY holds theirs' copy, so the rulebook is NOT about to change for it.
    mkdir -p "$w/cons/.claude/skills/ai-dlc/steps"
    printf '# step at theirs\n' > "$w/cons/.claude/skills/ai-dlc/steps/$QU.md"
    printf '# spaced step at theirs\n' > "$w/dist/core/skills/ai-dlc/steps/a b.md"
    printf '# spaced step at theirs\n' > "$w/cons/.claude/skills/ai-dlc/steps/a b.md"
  fi
  qw_git "$w/dist" add -A >/dev/null 2>&1; qw_git "$w/dist" commit -qm theirs >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/T"
}
qw_world "$QW/s" script
qw_world "$QW/r" rulebook
# qw_run <gate> <world> <locale:utf8|c> -> the gate's stdout rows
qw_run() {
  if [ "$3" = c ]; then
    env -i PATH="$PATH" HOME="${HOME:-/}" LC_ALL=C bash "$1" "$2/dist" "$(cat "$2/B")" "$(cat "$2/T")" "$2/cons" 2>/dev/null
  else
    LC_ALL=en_US.UTF-8 bash "$1" "$2/dist" "$(cat "$2/B")" "$(cat "$2/T")" "$2/cons" 2>/dev/null
  fi
}
# qs_scan_of <captured qw_run output> -> "plain=<status> cafe=<status|none>" for the script world
qs_scan_of() {
  local o="$1"
  printf 'plain=%s cafe=%s\n' \
    "$(printf '%s\n' "$o" | awk -F'\t' '$2 == "plain.sh" {print $1; exit}')" \
    "$(printf '%s\n' "$o" | awk -F'\t' -v n="$QU.sh" '$2 == n {f=$1; exit} END {print (f == "" ? "none" : f)}')"
}
# qn_scan_of <captured qw_run output> -> the sorted set of per-script row subjects for the script world
qn_scan_of() {
  awk -F'\t' '$1 ~ /^SELF-UPDATE-(OK|DEFER|UNDECIDED)$/ && $2 != "-" && $2 !~ /[.]md$/ {print $2}' <<< "$1" \
    | LC_ALL=C sort -u | tr '\n' ','
}
# qr_scan <gate> <locale> -> "r2=<n> ok=<n>" for the rulebook world
qr_scan() {
  local o
  o="$(qw_run "$1" "$QW/r" "$2")"
  printf 'r2=%s ok=%s\n' \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-DEFER" && $2 == "rulebook-coupled-fixtures"' | grep -c .)" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-OK" && $2 == "-"' | grep -c .)"
}
for qloc in utf8 c; do
  qw_o="$(qw_run "$GATE" "$QW/s" "$qloc")" # one run of the script world per locale; the next two arms read it
  ss_assert "quote-script-$qloc" "$(qs_scan_of "$qw_o")" "plain=SELF-UPDATE-OK cafe=SELF-UPDATE-DEFER" \
    "($qloc) a changed gating script named café.sh is invoked, changed and deferred on, beside a plain one that passes"
  sd_assert "quote-names-$qloc" "$(qn_scan_of "$qw_o")" "a1.sh,a2.sh,ca.sh,$QU.sh,dq.sh,ea.sh,ha.sh,ka.sh,plain.sh,semi.sh,sq.sh," \
    "($qloc) every delimited hook name yields exactly its own row, two on one line yield two, and , : = # end a name"
  sd_assert "quote-r2-$qloc" "$(qr_scan "$GATE" "$qloc")" "r2=0 ok=1" \
    "($qloc) a consumer already holding theirs' café.md is not about to change it, so no rulebook DEFER"
done
# THE CONTROL THAT SAYS THE R2 CELL CAN FIRE: the same world with the consumer's copy removed IS
# about to change, and must defer on the raw name.
mv "$QW/r/cons/.claude/skills/ai-dlc/steps/$QU.md" "$QW/r/held.md"
ss_assert "quote-r2-control" "$(qr_scan "$GATE" utf8)" "r2=1 ok=0" \
  "with the consumer's café.md absent the rulebook IS about to change, so the arm defers"
mv "$QW/r/held.md" "$QW/r/cons/.claude/skills/ai-dlc/steps/$QU.md"


# A FAILED CANDIDATE LISTING IS UNDECIDED, NEVER "NO RULEBOOK CHANGE". The consumer's café.md is held
# out, so the rulebook IS about to change and the healthy answer is the DEFER `quote-r2-control`
# asserts; a listing that failed printed nothing, and nothing read as a pull that changes no rulebook.
# The shim fails ONLY the R2 listing (the one `diff --name-only` naming rule-authoring.md) and drops
# a marker, so the cell cannot pass on a shim that never ran.
QR_SH="$QW/r2shim"; mkdir -p "$QR_SH"
printf '#!/bin/bash\ncase "$*" in *" diff --name-only "*"rule-authoring.md"*) : > "%s/fired"; exit 128 ;; esac\nexec "%s" "$@"\n' \
  "$QR_SH" "$(command -v git)" > "$QR_SH/git"
chmod +x "$QR_SH/git"
qr_fail() { # qr_fail <gate> [locale] -> "und=<n> defer=<n> ok=<n> fired=<0|1>"
  local o
  rm -f "$QR_SH/fired"
  mv "$QW/r/cons/.claude/skills/ai-dlc/steps/$QU.md" "$QW/r/held.md"
  o="$(PATH="$QR_SH:$PATH" LC_ALL=en_US.UTF-8 bash "$1" "$QW/r/dist" "$(cat "$QW/r/B")" "$(cat "$QW/r/T")" "$QW/r/cons" 2>/dev/null)"
  mv "$QW/r/held.md" "$QW/r/cons/.claude/skills/ai-dlc/steps/$QU.md"
  printf 'und=%s defer=%s ok=%s fired=%s\n' \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-UNDECIDED" && $3 ~ /^the rulebook candidate listing/' | grep -c .)" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-DEFER" && $2 == "rulebook-coupled-fixtures"' | grep -c .)" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-OK" && $2 == "-"' | grep -c .)" \
    "$([ -f "$QR_SH/fired" ] && echo 1 || echo 0)"
}
sd_assert "quote-r2-diff-failed" "$(qr_fail "$GATE")" "und=1 defer=0 ok=0 fired=1" \
  "a rulebook candidate listing that failed is UNDECIDED, and the shim that failed it is shown to fire"

# --- THE GATE READS THEIRS' FIXTURES AND HOOK, NOT THE DIST CHECKOUT'S (BL-693) -----------------
# The coupling scan globbed `$DIST/core/fixtures/*/` and the fallback hook was
# `$DIST/core/git-hooks/pre-push`: both read whatever branch the dist had CHECKED OUT. The
# discriminating world is a dist whose checkout is on `main` while `theirs` is a release branch that
# ADDS a rulebook-coupled fixture and changes the step it reads: the old gate saw no fixture and said
# OK, and step 2 would push a slice that fixture turns red. A BARE clone of the same dist has no
# working tree at all, so the old glob saw zero directories (OK) and the old hook read was ABSENT
# (UNDECIDED, on a hook theirs carries).
BT="$QW/bt"; mkdir -p "$BT/dist/core/rules" "$BT/dist/core/skills/ai-dlc/steps" "$BT/dist/core/git-hooks" \
  "$BT/cons/.githooks" "$BT/cons/.claude/skills/ai-dlc/steps"
qw_git "$BT/dist" init -q
qw_git "$BT/dist" symbolic-ref HEAD refs/heads/main
printf '1.0.0\n' > "$BT/dist/VERSION"; printf 'bt machinery\n' > "$BT/dist/core/rules/bt.md"
printf '# step at base\n' > "$BT/dist/core/skills/ai-dlc/steps/bt.md"
printf '#!/usr/bin/env bash\nexit 0\n' > "$BT/dist/core/git-hooks/pre-push"
qw_git "$BT/dist" add -A >/dev/null 2>&1; qw_git "$BT/dist" commit -qm base >/dev/null 2>&1
git -C "$BT/dist" rev-parse HEAD > "$BT/B"
qw_git "$BT/dist" checkout -qb rel >/dev/null 2>&1
printf '1.1.0\n' > "$BT/dist/VERSION"; printf '# step at theirs\n' > "$BT/dist/core/skills/ai-dlc/steps/bt.md"
mkdir -p "$BT/dist/core/fixtures/bt-coupled"
printf '#!/usr/bin/env bash\ncat "$D_ROOT/core/skills/ai-dlc/steps/bt.md"\n' > "$BT/dist/core/fixtures/bt-coupled/run.sh"
qw_git "$BT/dist" add -A >/dev/null 2>&1; qw_git "$BT/dist" commit -qm theirs >/dev/null 2>&1
git -C "$BT/dist" rev-parse HEAD > "$BT/T"
qw_git "$BT/dist" checkout -q main >/dev/null 2>&1
git clone -q --bare "$BT/dist" "$BT/bare" >/dev/null 2>&1
printf '#!/usr/bin/env bash\nexit 0\n' > "$BT/cons/.githooks/pre-push"; chmod +x "$BT/cons/.githooks/pre-push"
printf '# step at base\n' > "$BT/cons/.claude/skills/ai-dlc/steps/bt.md"
# The hook world: no consumer hook, rulebook already at theirs, so the only open question is the hook.
cp -R "$BT/cons" "$BT/hcons"; rm -rf "$BT/hcons/.githooks"
printf '# step at theirs\n' > "$BT/hcons/.claude/skills/ai-dlc/steps/bt.md"
# bt_scan <gate> <dist:checkout|bare> -> "r2=<n> und=<n> ok=<n>" for the rulebook-coupled world
bt_scan() {
  local d="$BT/dist" o
  [ "$2" = bare ] && d="$BT/bare"
  o="$(bash "$1" "$d" "$(cat "$BT/B")" "$(cat "$BT/T")" "$BT/cons" 2>/dev/null)"
  printf 'r2=%s und=%s ok=%s\n' \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-DEFER" && $2 == "rulebook-coupled-fixtures"' | grep -c .)" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-UNDECIDED"' | grep -c .)" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-OK" && $2 == "-"' | grep -c .)"
}
bt_checkout() { bt_scan "$1" checkout; }
bt_bare() { bt_scan "$1" bare; }
# bt_hook <gate> -> "und=<n> ok=<n> rec=<same|other>" for a bare dist and a consumer with no hook;
# `rec` compares the record's distribution-side digest with theirs' hook blob id.
bt_hook() {
  local o r
  rm -rf "$BT/hcons/_bmad-output"
  o="$(bash "$1" "$BT/bare" "$(cat "$BT/B")" "$(cat "$BT/T")" "$BT/hcons" 2>/dev/null)"
  r="$(cat "$BT"/hcons/_bmad-output/ai-dlc-update/self-update-gate-*.md 2>/dev/null | awk -F'\t' '$1 == "# input: -" {print $2; exit}')"
  printf 'und=%s ok=%s rec=%s\n' \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-UNDECIDED"' | grep -c .)" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-OK" && $2 == "-"' | grep -c .)" \
    "$([ -n "$r" ] && [ "$r" = "$(git -C "$BT/bare" rev-parse "$(cat "$BT/T"):core/git-hooks/pre-push")" ] && echo same || echo other)"
}
sd_assert "theirs-fx-checkout" "$(bt_checkout "$GATE")" "r2=1 und=0 ok=0" \
  "a dist checked out on main while theirs adds a rulebook-coupled fixture still DEFERs: the scan reads theirs' tree"
sd_assert "theirs-fx-bare" "$(bt_bare "$GATE")" "r2=1 und=0 ok=0" \
  "a BARE dist, which has no working tree, yields the same DEFER"
sd_assert "theirs-hook-bare" "$(bt_hook "$GATE")" "und=0 ok=1 rec=same" \
  "with no consumer hook and a bare dist the fallback hook resolves from theirs, and the record carries theirs' blob id"
# THE CONTROL THAT SAYS THE CHECKOUT CELL DISCRIMINATES: the same world with the consumer's copy
# already at theirs is not about to change, so the arm must NOT defer.
printf '# step at theirs\n' > "$BT/cons/.claude/skills/ai-dlc/steps/bt.md"
ss_assert "theirs-fx-control" "$(bt_checkout "$GATE")" "r2=0 und=0 ok=1" \
  "with the consumer's rulebook already at theirs nothing is about to change, so no rulebook DEFER"
printf '# step at base\n' > "$BT/cons/.claude/skills/ai-dlc/steps/bt.md"

# --- A PULL THAT DELETES A FIXTURE FILE THE CONSUMER STILL HOLDS DEFERS (arm R3) ---------------
# Step 2 never deletes, so a fixture file theirs removes stays in the consumer beside its new
# siblings. The world: theirs deletes core/fixtures/x/b.sh and a spaced non-ASCII sibling, and
# rewords core/fixtures/x/a.sh; nothing else defers in it (no hook script, no rulebook), so the
# terminal `-` row is R3's to decide. Consumers, one property apart:
#   held    tests/fixtures/x/b.sh (map_consumer's path)  -> DEFER naming it
#   lack    neither file                                 -> no R3 row, OK
#   claude  only .claude/fixtures/x/b.sh (not the mapped path) -> no R3 row, OK
#   spaced  only tests/fixtures/x/s p café.sh             -> DEFER naming it whole
# The rename world moves b.sh to c.sh byte-identically, which git pairs as a rename unless the
# listing says --no-renames; the consumer holding b.sh still holds a file theirs removed.
DL="$QW/dl"
dl_world() { # dl_world <dir> <delete|rename> -> <dir>/{dist,B,T} and the four consumers
  local w="$1" c
  mkdir -p "$w/dist/core/rules" "$w/dist/core/fixtures/x"
  git -C "$w/dist" init -q
  printf '1.0.0\n' > "$w/dist/VERSION"
  printf 'dl machinery\n' > "$w/dist/core/rules/dl.md"
  printf '#!/bin/sh\nexit 0\n' > "$w/dist/core/fixtures/x/a.sh"
  printf '#!/bin/sh\necho stale-b\n' > "$w/dist/core/fixtures/x/b.sh"
  printf '#!/bin/sh\necho spaced\n' > "$w/dist/core/fixtures/x/s p $QU.sh"
  qw_git "$w/dist" add -A >/dev/null 2>&1; qw_git "$w/dist" commit -qm base >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/B"
  printf '1.1.0\n' > "$w/dist/VERSION"
  printf '#!/bin/sh\n# reworded\nexit 0\n' > "$w/dist/core/fixtures/x/a.sh"
  if [ "$2" = rename ]; then
    qw_git "$w/dist" mv core/fixtures/x/b.sh core/fixtures/x/c.sh >/dev/null 2>&1
  else
    qw_git "$w/dist" rm -q core/fixtures/x/b.sh "core/fixtures/x/s p $QU.sh" >/dev/null 2>&1
  fi
  qw_git "$w/dist" add -A >/dev/null 2>&1; qw_git "$w/dist" commit -qm theirs >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/T"
  for c in held lack claude spaced; do
    mkdir -p "$w/$c/.githooks" "$w/$c/tests/fixtures/x"
    printf '#!/usr/bin/env bash\nexit 0\n' > "$w/$c/.githooks/pre-push"; chmod +x "$w/$c/.githooks/pre-push"
    printf '#!/bin/sh\nexit 0\n' > "$w/$c/tests/fixtures/x/a.sh"
  done
  printf '#!/bin/sh\necho stale-b\n' > "$w/held/tests/fixtures/x/b.sh"
  mkdir -p "$w/claude/.claude/fixtures/x"; printf '#!/bin/sh\necho stale-b\n' > "$w/claude/.claude/fixtures/x/b.sh"
  printf '#!/bin/sh\necho spaced\n' > "$w/spaced/tests/fixtures/x/s p $QU.sh"
}
dl_world "$DL/del" delete
dl_world "$DL/ren" rename
# dl_run <gate> <world> <consumer> -> the gate's stdout rows
dl_run() {
  LC_ALL=en_US.UTF-8 bash "$1" --no-safe-stop-advice "$DL/$2/dist" "$(cat "$DL/$2/B")" "$(cat "$DL/$2/T")" "$DL/$2/$3" 2>/dev/null
}
# dl_scan <gate> <world> <consumer>, and dl_scan_of <captured dl_run output> -> "r3=<bracketed paths|none> term=<OK|DEFER|...>"
dl_scan() { dl_scan_of "$(dl_run "$1" "$2" "$3")"; }
dl_scan_of() {
  local o="$1" r t
  r="$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-DEFER" && $2 == "deletion-coupled-fixtures" {print $3; exit}' | grep -o '\[[^]]*\]' | tr -d '\n')"
  t="$(printf '%s\n' "$o" | awk -F'\t' '$1 ~ /^SELF-UPDATE-/ && $2 == "-" {sub(/^SELF-UPDATE-/, "", $1); print $1; exit}')"
  printf 'r3=%s term=%s\n' "${r:-none}" "${t:-none}"
}
# dl_msg_of <captured dl_run output> -> "cannot be green on its own" when the terminal DEFER row carries it, else "none"
dl_msg_of() {
  awk -F'\t' '$1 == "SELF-UPDATE-DEFER" && $2 == "-" && $3 ~ /cannot be green on its own/ {print "cannot be green on its own"; f=1; exit} END{if (!f) print "none"}' <<< "$1"
}
dl_o="$(dl_run "$GATE" del held)"
sd_assert "del-held" "$(dl_scan_of "$dl_o") $(dl_msg_of "$dl_o")" "r3=[tests/fixtures/x/b.sh] term=DEFER cannot be green on its own" \
  "a pull deleting core/fixtures/x/b.sh, which the consumer holds at tests/fixtures/x/b.sh, DEFERs naming it, and the terminal row says the slice cannot be green on its own"
sd_assert "del-lack" "$(dl_scan "$GATE" del lack)" "r3=none term=OK" \
  "the same pull against a consumer that already lacks every deleted file has no R3 row and stays OK"
sd_assert "del-claude" "$(dl_scan "$GATE" del claude)" "r3=none term=OK" \
  "a consumer holding b.sh only at .claude/fixtures/, which is not map_consumer's path, stays OK"
sd_assert "del-spaced" "$(dl_scan "$GATE" del spaced)" "r3=[tests/fixtures/x/s p $QU.sh] term=DEFER" \
  "a deleted path carrying a space and a non-ASCII byte is listed raw, read whole, and named in the DEFER"
sd_assert "del-rename" "$(dl_scan "$GATE" ren held)" "r3=[tests/fixtures/x/b.sh] term=DEFER" \
  "a byte-identical rename b.sh -> c.sh leaves the consumer's b.sh behind, so it DEFERs like a deletion"

# --- THE --safe-stop WALK STOPS BEFORE THE RELEASE THAT DELETES A HELD FIXTURE FILE ------------
# Five releases past base, every one moving core/rules/dl.md so each slice lands machinery and
# survives the walk's keep test. R2 deletes core/fixtures/x/gone.sh, which the consumer LACKS; R3
# deletes core/fixtures/x/b.sh, which it holds; R4 is theirs and never a candidate. The latest clean
# candidate is R2. R2's child has a deletion to map, so it is the nested child loading map_consumer
# itself: a child that cannot load it answers UNDECIDED and the walk falls back to R1. A gate without
# R3 names R3, the deleting release; an existence test that defers on any deletion names R1.
SW="$DL/walk"
mkdir -p "$SW/dist/core/rules" "$SW/dist/core/fixtures/x" "$SW/cons/.githooks" "$SW/cons/tests/fixtures/x"
git -C "$SW/dist" init -q
printf '1.0.0\n' > "$SW/dist/VERSION"; printf 'dl machinery 0\n' > "$SW/dist/core/rules/dl.md"
printf '#!/bin/sh\nexit 0\n' > "$SW/dist/core/fixtures/x/a.sh"
printf '#!/bin/sh\necho stale-b\n' > "$SW/dist/core/fixtures/x/b.sh"
printf '#!/bin/sh\necho gone\n' > "$SW/dist/core/fixtures/x/gone.sh"
qw_git "$SW/dist" add -A >/dev/null 2>&1; qw_git "$SW/dist" commit -qm base >/dev/null 2>&1
git -C "$SW/dist" rev-parse HEAD > "$SW/B"
for _r in 1 2 3 4; do
  printf '1.%s.0\n' "$_r" > "$SW/dist/VERSION"; printf 'dl machinery %s\n' "$_r" > "$SW/dist/core/rules/dl.md"
  [ "$_r" = 2 ] && qw_git "$SW/dist" rm -q core/fixtures/x/gone.sh >/dev/null 2>&1
  [ "$_r" = 3 ] && qw_git "$SW/dist" rm -q core/fixtures/x/b.sh >/dev/null 2>&1
  qw_git "$SW/dist" add -A >/dev/null 2>&1; qw_git "$SW/dist" commit -qm "R$_r" >/dev/null 2>&1
  git -C "$SW/dist" rev-parse HEAD > "$SW/R$_r"
done
printf '#!/usr/bin/env bash\nexit 0\n' > "$SW/cons/.githooks/pre-push"; chmod +x "$SW/cons/.githooks/pre-push"
printf '#!/bin/sh\nexit 0\n' > "$SW/cons/tests/fixtures/x/a.sh"
printf '#!/bin/sh\necho stale-b\n' > "$SW/cons/tests/fixtures/x/b.sh"
# sw_stop <gate> -> "stop=<R1..R4|none|unknown:<sha>>", the release the walk names, by exact sha
sw_stop() {
  local s n
  s="$(bash "$1" --safe-stop "$SW/dist" "$(cat "$SW/B")" "$(cat "$SW/R4")" "$SW/cons" 2>/dev/null)"
  [ -n "$s" ] || { echo "stop=none"; return 0; }
  for n in 1 2 3 4; do [ "$s" = "$(cat "$SW/R$n")" ] && { echo "stop=R$n"; return 0; }; done
  echo "stop=unknown:$s"
}
sd_assert "del-safe-stop" "$(sw_stop "$GATE")" "stop=R2" \
  "the walk names R2, the latest clean release before R3 deletes a held fixture file; R2's own deletion the consumer lacks"
rm -rf "$QW"

fi
if sg mp; then
# --- A FAILED MACHINERY PRODUCER IS NOT A NARROWER SET (BL-418) ---------------------------------
# `machinery_paths()` ran both `ls-files --with-tree` listings with their status unread, so a listing
# that failed at ONE ref returned the other ref's paths at rc 0 -- a NARROWER set, and non-empty, so
# the EMPTY guard never saw it. The discriminating input is a machinery path present at BASE and
# DELETED at theirs, consumer-modified: only the BASE listing carries it, so a shim failing only that
# listing drops its CARRY row and the gate says OK over a pull that deletes a consumer edit. Each
# caller is driven through the same shape of shim, and each shim leaves a marker it fired.
MP="$(mktemp -d "${TMPDIR:-/tmp}/su-gate-mp.XXXXXX")"
mp_git() { git -C "$1" -c user.email=f@x -c user.name=f -c commit.gpgsign=false "${@:2}"; }
mp_shim() { # mp_shim <dir> <ref> -- a git that fails only `ls-files --with-tree=<ref>`
  mkdir -p "$1"
  printf '#!/bin/bash\ncase "$*" in *"ls-files --with-tree=%s "*) : > "%s/fired"; exit 128 ;; esac\nexec "%s" "$@"\n' \
    "$2" "$1" "$(command -v git)" > "$1/git"
  chmod +x "$1/git"
}
# mp_engine <name> -> a copy of the gate's closure, so a mutant resolves its siblings
mp_engine() { rm -rf "$MP/e-$1"; mkdir -p "$MP/e-$1"; sg_copy "$MP/e-$1" $SG_CLOSURE; printf '%s' "$MP/e-$1"; }

# The gate world: kappa diverged-and-untouched, omega deleted at theirs and consumer-modified.
GD="$MP/gd"; GC="$MP/gc"; mkdir -p "$GD/core/rules" "$GC/.claude/rules" "$GC/.githooks"
git -C "$GD" init -q
printf 'omega base\n' > "$GD/core/rules/omega.md"; printf 'kappa base\n' > "$GD/core/rules/kappa.md"; printf '0.1.0\n' > "$GD/VERSION"
mp_git "$GD" add -A; mp_git "$GD" commit -qm base; MP_GB="$(git -C "$GD" rev-parse HEAD)"
rm -f "$GD/core/rules/omega.md"; printf 'kappa theirs\n' > "$GD/core/rules/kappa.md"; printf '0.2.0\n' > "$GD/VERSION"
mp_git "$GD" add -A; mp_git "$GD" commit -qm theirs; MP_GT="$(git -C "$GD" rev-parse HEAD)"
printf 'omega LOCAL EDIT\n' > "$GC/.claude/rules/omega.md"; printf 'kappa base\n' > "$GC/.claude/rules/kappa.md"
printf '#!/usr/bin/env bash\n# invokes no scripts/ai-dlc/ validator\nexit 0\n' > "$GC/.githooks/pre-push"; chmod +x "$GC/.githooks/pre-push"
mp_shim "$MP/gs" "$MP_GB"
mp_gate() { # mp_gate <gate> <shim-dir|-> -> "resolved=<n> empty=<n> carry=<paths> ok=<n> fired=<0|1>"
  local o p="$PATH"
  rm -f "$MP/gs/fired"; [ "$2" = - ] || p="$2:$PATH"
  o="$(PATH="$p" bash "$1" "$GD" "$MP_GB" "$MP_GT" "$GC" 2>/dev/null)"
  printf 'resolved=%s empty=%s carry=%s ok=%s fired=%s\n' \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-UNDECIDED" && $3 ~ /could not be RESOLVED/' | grep -c .)" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-UNDECIDED" && $3 ~ /resolved EMPTY/' | grep -c .)" \
    "$(su_carry "$o")" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "SELF-UPDATE-OK" && $2 == "-"' | grep -c .)" \
    "$([ -f "$MP/gs/fired" ] && echo 1 || echo 0)"
}
ss_assert "mp-gate-healthy" "$(mp_gate "$GATE" -)" "resolved=0 empty=0 carry=core/rules/omega.md, ok=1 fired=0" \
  "unshimmed, the path deleted upstream over a consumer edit is CARRIED and the gate goes on to OK"
sd_assert "mp-gate-basefail" "$(mp_gate "$GATE" "$MP/gs")" "resolved=1 empty=0 carry= ok=0 fired=1" \
  "the BASE listing failing is UNDECIDED with its own wording, not an OK over a set missing the carried path"
# THE HEALTHY-EMPTY CONTROL, under the gate's own `pipefail`: a manifest whose `machinery:` block is
# empty is an ANSWER, rc 0, and reaches the EMPTY row -- never the producer-failure row.
MP_EE="$(mp_engine empty)"
awk '/^machinery:/{print; skip=1; next} skip && /^[a-z_]+:/{skip=0} !skip' "$MP_EE/setup-sites.md" > "$MP_EE/.t" && mv "$MP_EE/.t" "$MP_EE/setup-sites.md"
sd_assert "mp-gate-empty" "$(mp_gate "$MP_EE/self-update-gate.sh" -)" "resolved=0 empty=1 carry= ok=1 fired=0" \
  "an empty machinery set from a readable manifest returns 0 under pipefail and reads as EMPTY, not as a failed producer"

# The preclassify world: `added.md` is born at the stamp's `skill_commit`, the consumer holds that
# copy, and the dist checkout has moved PAST theirs and dropped it -- so only the THEIRS listing puts
# it in the machinery set. Unshimmed it buckets UPSTREAM-ONLY-ADD; with that listing failing, the base
# scoped the arm to a set without it and bucketed BOTH-ADDED->CLASSIFY at rc 0.
PD="$MP/pd"; PCN="$MP/pc"; mkdir -p "$PD/core/rules" "$PCN/.claude/rules"
git -C "$PD" init -q
printf 'steady base\n' > "$PD/core/rules/steady.md"; printf '0.1.0\n' > "$PD/VERSION"
mp_git "$PD" add -A; mp_git "$PD" commit -qm base; MP_PB="$(git -C "$PD" rev-parse HEAD)"
printf 'added mid\n' > "$PD/core/rules/added.md"; printf '0.2.0\n' > "$PD/VERSION"
mp_git "$PD" add -A; mp_git "$PD" commit -qm mid; MP_PM="$(git -C "$PD" rev-parse HEAD)"
printf 'added theirs\n' > "$PD/core/rules/added.md"; printf '0.3.0\n' > "$PD/VERSION"
mp_git "$PD" add -A; mp_git "$PD" commit -qm theirs; MP_PT="$(git -C "$PD" rev-parse HEAD)"
rm -f "$PD/core/rules/added.md"; printf '0.4.0\n' > "$PD/VERSION"; mp_git "$PD" add -A; mp_git "$PD" commit -qm ahead
printf 'steady base\n' > "$PCN/.claude/rules/steady.md"; printf 'added mid\n' > "$PCN/.claude/rules/added.md"
printf 'version: 0.1.0\ncommit: %s\nskill_commit: %s\n' "$MP_PB" "$MP_PM" > "$PCN/.claude/.ai-dlc-version"
mp_shim "$MP/ps" "$MP_PT"
mp_pc() { # mp_pc <preclassify> <shim-dir|-> [consumer] -> "rc=<n> rows=<path=bucket,...> refused=<what> fired=<0|1>"
  local p="$PATH" rows rc
  rm -f "$MP/ps/fired"; [ "$2" = - ] || p="$2:$PATH"
  rows="$(PATH="$p" bash "$1" "$PD" "$MP_PB" "$MP_PT" "${3:-$PCN}" 2> "$MP/pc.err")"; rc=$?
  printf 'rc=%s rows=%s refused=%s fired=%s\n' "$rc" \
    "$(printf '%s\n' "$rows" | awk -F'\t' '$2 ~ /^core\// {print $2 "=" $4}' | sort | tr '\n' ',')" \
    "$(awk '/refusing to classify: the machinery path set/ {m=1} /refusing to classify: the setup-sited path set/ {s=1} END {print (m ? "machinery" : (s ? "sited" : "-"))}' "$MP/pc.err")" \
    "$([ -f "$MP/ps/fired" ] && echo 1 || echo 0)"
}
ss_assert "mp-pc-healthy" "$(mp_pc "$SU_PC" -)" "rc=0 rows=core/rules/added.md=UPSTREAM-ONLY-ADD, refused=- fired=0" \
  "unshimmed, the path born at skill_commit is suppressed by the machinery-scoped arm"
sd_assert "mp-pc-theirsfail" "$(mp_pc "$SU_PC" "$MP/ps")" "rc=2 rows= refused=machinery fired=1" \
  "the THEIRS listing failing refuses the run, never scopes the arm to a set without the added path"
MP_PE="$(mp_engine pcempty)"
awk '/^machinery:/{print; skip=1; next} skip && /^[a-z_]+:/{skip=0} !skip' "$MP_PE/setup-sites.md" > "$MP_PE/.t" && mv "$MP_PE/.t" "$MP_PE/setup-sites.md"
ss_assert "mp-pc-empty" "$(mp_pc "$MP_PE/preclassify.sh" -)" "rc=0 rows=core/rules/added.md=BOTH-ADDED->CLASSIFY, refused=- fired=0" \
  "an empty machinery set is an answer: rc 0, and the unscoped path classifies"
# THE SETUP-SITED SET, the other producer this file owns. No stamp, so the machinery set is never
# asked for and the sited read is the only thing that can refuse. A MISSING manifest refuses (it
# ships beside preclassify in both layouts, so its absence is a broken install); a manifest
# declaring no sited file is an answer. Removed rather than `chmod 000`: root reads a mode-000
# file, and a consumer suite run as root would score this cell red for a reason it does not own.
PCS="$MP/pcs"; mkdir -p "$PCS/.claude/rules"; cp "$PCN/.claude/rules/"* "$PCS/.claude/rules/"
MP_SU="$(mp_engine sitedgone)"; rm -f "$MP_SU/setup-sites.md"
sd_assert "mp-sited-missing" "$(mp_pc "$MP_SU/preclassify.sh" - "$PCS")" "rc=2 rows= refused=sited fired=0" \
  "a missing setup-sites.md refuses, never reads as a tree with no setup-sited file"
MP_SN="$(mp_engine sitednone)"
awk '!/^[ \t]*file:[ \t]*core\//' "$MP_SN/setup-sites.md" > "$MP_SN/.t" && mv "$MP_SN/.t" "$MP_SN/setup-sites.md"
ss_assert "mp-sited-none" "$(mp_pc "$MP_SN/preclassify.sh" - "$PCS" | cut -d' ' -f1,3)" "rc=0 refused=-" \
  "a manifest declaring no setup-sited file is an empty answer, rc 0"

# unregistered-drift: the same partial failure, and the carry derivation run ONCE (BL-425). Three
# machinery hooks the consumer edited, all in the range: omega deleted at theirs, kappa and sigma
# changed. Each reaches the carried test, so each row used to re-run the whole derivation inside
# `$( )` -- `bash preclassify.sh` included -- and leave an `ud-carry.*` directory behind. Counted
# through a `mktemp` shim in a private TMPDIR: every preclassify run makes one `preclassify-stage`
# directory and every derivation one `ud-carry`, so one log answers both counts.
UD="$MP/ud"; UDD="$UD/dist"; UDC="$UD/cons"; mkdir -p "$UDD/core/hooks" "$UDC/.claude/hooks" "$UD/tmp" "$UD/mk"
git -C "$UDD" init -q
for h in omega kappa sigma; do
  printf '#!/usr/bin/env bash\n# the %s hook records each dispatched beat exactly once in the sprint.\n' "$h" > "$UDD/core/hooks/ai-dlc-$h.sh"
done
printf '0.1.0\n' > "$UDD/VERSION"
mp_git "$UDD" add -A; mp_git "$UDD" commit -qm base; MP_UB="$(git -C "$UDD" rev-parse HEAD)"
rm -f "$UDD/core/hooks/ai-dlc-omega.sh"
for h in kappa sigma; do printf '# upstream added a line of its own to %s at theirs, long enough.\n' "$h" >> "$UDD/core/hooks/ai-dlc-$h.sh"; done
printf '0.2.0\n' > "$UDD/VERSION"
mp_git "$UDD" add -A; mp_git "$UDD" commit -qm theirs; MP_UT="$(git -C "$UDD" rev-parse HEAD)"
for h in omega kappa sigma; do
  git -C "$UDD" show "$MP_UB:core/hooks/ai-dlc-$h.sh" > "$UDC/.claude/hooks/ai-dlc-$h.sh"
  printf '# CONSUMER HARDENING on %s: a line the distribution never carried here.\n' "$h" >> "$UDC/.claude/hooks/ai-dlc-$h.sh"
done
printf '#!/bin/bash\nprintf "%%s\\n" "$*" >> "%s/log"\nexec "%s" "$@"\n' "$UD/mk" "$(command -v mktemp)" > "$UD/mk/mktemp"
chmod +x "$UD/mk/mktemp"
mp_shim "$MP/us" "$MP_UB"
mp_ud() { # mp_ud <unregistered-drift> <shim-dir|-> -> "rc=<n> rows=<status:path,...> refused=<0|1> fired=<0|1>"
  local p="$PATH" o rc
  rm -f "$MP/us/fired"; [ "$2" = - ] || p="$2:$PATH"
  o="$(PATH="$p" bash "$1" "$UDD" "$MP_UB" "$UDC" "$MP_UT" 2> "$MP/ud.err")"; rc=$?
  printf 'rc=%s rows=%s refused=%s fired=%s\n' "$rc" \
    "$(printf '%s\n' "$o" | awk -F'\t' 'NF >= 2 {print $1 ":" $2}' | sort | tr '\n' ',')" \
    "$(grep -c 'REFUSED.*the machinery path set (machinery_paths' "$MP/ud.err")" \
    "$([ -f "$MP/us/fired" ] && echo 1 || echo 0)"
}
mp_leak() { # mp_leak <unregistered-drift> -> "preclassify=<n> derived=<n> left=<n> carried=<n>"
  local o
  rm -rf "$UD/tmp"; mkdir -p "$UD/tmp"; : > "$UD/mk/log"
  o="$(PATH="$UD/mk:$PATH" TMPDIR="$UD/tmp/" bash "$1" "$UDD" "$MP_UB" "$UDC" "$MP_UT" 2>/dev/null)"
  printf 'preclassify=%s derived=%s left=%s carried=%s\n' \
    "$(grep -c 'preclassify-stage' "$UD/mk/log")" "$(grep -c 'ud-carry' "$UD/mk/log")" \
    "$(ls "$UD/tmp" | grep -c '^ud-carry')" \
    "$(printf '%s\n' "$o" | awk -F'\t' '$1 == "CORE-MACHINERY-CARRIED"' | grep -c .)"
}
MP_UD_CARRIED="rows=CORE-MACHINERY-CARRIED:hooks/ai-dlc-kappa.sh,CORE-MACHINERY-CARRIED:hooks/ai-dlc-omega.sh,CORE-MACHINERY-CARRIED:hooks/ai-dlc-sigma.sh,"
MP_UD_BASEFAIL="rows=CORE-MACHINERY-CARRIED:hooks/ai-dlc-kappa.sh,CORE-MACHINERY-CARRIED:hooks/ai-dlc-sigma.sh,HARD-UNREGISTERED-CORE-DRIFT:hooks/ai-dlc-omega.sh,"
ss_assert "mp-ud-healthy" "$(mp_ud "$(dirname "$GATE")/unregistered-drift.sh" -)" "rc=0 $MP_UD_CARRIED refused=0 fired=0" \
  "unshimmed, all three edited machinery hooks in the range are CARRIED"
sd_assert "mp-ud-basefail" "$(mp_ud "$(dirname "$GATE")/unregistered-drift.sh" "$MP/us")" "rc=2 rows= refused=1 fired=1" \
  "the BASE listing failing refuses the scan, never drops omega back to a HARD row whose remedy contradicts the worklist"
sd_assert "mp-ud-once" "$(mp_leak "$(dirname "$GATE")/unregistered-drift.sh")" "preclassify=1 derived=1 left=0 carried=3" \
  "three rows reach the carried test, and preclassify runs ONCE and its directory is removed by the trap"
chmod -R u+rwX "$MP" 2>/dev/null
rm -rf "$MP"

fi
if sg av; then
# --- EACH GATING SCRIPT RUNS WITH THE HOOK'S OWN ARGV (BL-456) --------------------------------
# The differential ran every hook-named script BARE. A script that needs arguments exits the same
# usage code on both sides, so an incoming renderer whose rendered BODY changed -- `--check --root .`
# going 0 to 1 on every consumer with pinned roles -- read SELF-UPDATE-OK, step 2 pushed into its own
# refusal, and the printed remedy re-ran the OLD renderer. The gate now derives the argv from the
# hook line whose exit status the hook reads, stages each side beside its own siblings, feeds both
# the ref line the push sends, and refuses an argv span it cannot resolve.
#
# STUBS, NOT THE SHIPPED SCRIPTS, so this section reads nothing outside its own world and behaves
# the same in both layouts. Each stub carries exactly the property its arm keys on; the real
# renderer and the real provenance validator are driven by the BL-456 receipt. The hook is a copy
# of the shipped hook's SHAPES (the agent-definitions function, the trunk-push pipe, the readset
# existence test), and it is only ever SCANNED here: the consumer has no remote, so arm P never runs it.
#
#   world A (one pull, seven changed gating scripts, a clean consumer)
#     render-agent-definitions.sh  rendered body changes: bare 2,2; hook argv 0,1        -> DEFER
#     audit-rule-files.sh          second argv-dependent script: bare 1,1; hook 0,1      -> DEFER
#     derive-fixture-readsets.sh   incoming exits 1, but the hook only TESTS it exists   -> OK, not gating
#     validate-audit-anchors.sh    incoming fails on the pushed ref read from STDIN      -> DEFER
#     validate-artifact-paths.sh   its SIBLING artifact-path-config.sh fails at theirs   -> DEFER
#     validate-rooted.sh           hook argv span holds `$ROOT`                          -> UNDECIDED
#     validate-quiet.sh            near-miss: its `$` is after `2>`, outside the span    -> OK
#   world B (one pull, the renderer's change is a COMMENT), consumer clean and consumer drifted
#     render-agent-definitions.sh  hook argv 0,0 clean and 1,1 drifted                   -> OK both
# The drifted consumer is the discriminating input for equal-non-zero: its renderer already fails
# under the hook's argv on both sides, which is a pre-existing failure and not this pull's.
av_world "$AV/a" A clean
av_world "$AV/b" B clean
av_world "$AV/d" B drift

# PRECONDITIONS, or every arm below asserts about a world that cannot express the defect: under
# the hook's argv the renderer and the audit stub really go 0 to 1 in world A while their BARE
# runs agree, and the drifted world's renderer really fails on both sides.
AVA="$AV/a"
git -C "$AVA/dist" show "$(cat "$AVA/T"):core/scripts/render-agent-definitions.sh" > "$AV/new-render.sh"
git -C "$AVA/dist" show "$(cat "$AVA/T"):core/scripts/audit-rule-files.sh" > "$AV/new-audit.sh"
ss_assert "av-pre" \
  "render hook $(av_rc "$AVA/cons" scripts/ai-dlc/render-agent-definitions.sh '--check --root .')$(av_rc "$AVA/cons" "$AV/new-render.sh" '--check --root .') bare $(av_rc "$AVA/cons" scripts/ai-dlc/render-agent-definitions.sh)$(av_rc "$AVA/cons" "$AV/new-render.sh"); audit hook $(av_rc "$AVA/cons" scripts/ai-dlc/audit-rule-files.sh --fail-on=deterministic)$(av_rc "$AVA/cons" "$AV/new-audit.sh" --fail-on=deterministic) bare $(av_rc "$AVA/cons" scripts/ai-dlc/audit-rule-files.sh)$(av_rc "$AVA/cons" "$AV/new-audit.sh"); drift hook $(av_rc "$AV/d/cons" scripts/ai-dlc/render-agent-definitions.sh '--check --root .')" \
  "render hook 01 bare 22; audit hook 01 bare 11; drift hook 1" \
  "the worlds express the defect: the hook's argv sees each change, a bare run cannot, and the drifted renderer already fails"

AV_A="$(av_run "$GATE" "$AV/a")"
AV_B="$(av_run "$GATE" "$AV/b")"
AV_D="$(av_run "$GATE" "$AV/d")"
AV_SIG_FIX="render=SELF-UPDATE-DEFER audit=SELF-UPDATE-DEFER derive=SELF-UPDATE-OK anchors=SELF-UPDATE-DEFER paths=SELF-UPDATE-DEFER rooted=SELF-UPDATE-UNDECIDED quiet=SELF-UPDATE-OK agents=same"
ss_assert "av-signature" "$(av_sig "$AV_A")" "$AV_SIG_FIX" "world A, every arm below in one row"
ss_assert "av-render-body" "$(av_st "$AV_A" render-agent-definitions.sh)" SELF-UPDATE-DEFER \
  "a renderer whose rendered body changes is refused: under --check --root . it goes 0 to 1, though a bare run exits 2 on both sides"
ss_assert "av-render-comment" "$(av_st "$AV_B" render-agent-definitions.sh) refusals=$(av_ref "$AV_B")" "SELF-UPDATE-OK refusals=0" \
  "a renderer whose only change is a comment is OK and the pull carries no refusal at all"
ss_assert "av-render-drift" "$(av_st "$AV_D" render-agent-definitions.sh) refusals=$(av_ref "$AV_D")" "SELF-UPDATE-OK refusals=0" \
  "the same comment-only pull on a consumer whose definitions already drifted is OK: 1,1 under the hook's argv predates the pull"
ss_assert "av-second-argv" "$(av_st "$AV_A" audit-rule-files.sh)" SELF-UPDATE-DEFER \
  "a SECOND argv-dependent script: --fail-on=deterministic goes 0 to 1 where its bare default exits 1 on both sides"
ss_assert "av-not-gating" "$(av_st "$AV_A" derive-fixture-readsets.sh) $(av_has "$AV_A" derive-fixture-readsets.sh '^not gating')" "SELF-UPDATE-OK yes" \
  "a script the hook only tests for existence is not gating, and says so, though its incoming copy exits 1"
ss_assert "av-agents-digest" "$(av_ag "$AV_A")" same \
  "the consumer's .claude/agents is byte-identical across the gate run: the hook's write-mode line is never run"
ss_assert "av-siblings" "$(av_st "$AV_A" validate-artifact-paths.sh)" SELF-UPDATE-DEFER \
  "the incoming script runs beside its OWN siblings at theirs, where artifact-path-config.sh now fails"
ss_assert "av-stdin" "$(av_st "$AV_A" validate-audit-anchors.sh)" SELF-UPDATE-DEFER \
  "both runs are fed the ref line the push sends, built though arm P is skipped, and the incoming check fires on it"
ss_assert "av-dollar" "$(av_st "$AV_A" validate-rooted.sh) $(av_has "$AV_A" validate-rooted.sh 'cannot resolve')" "SELF-UPDATE-UNDECIDED yes" \
  "an argv span holding \$ROOT cannot be derived, so the script is UNDECIDED rather than run with a guessed argv"
ss_assert "av-dollar-nearmiss" "$(av_st "$AV_A" validate-quiet.sh)" SELF-UPDATE-OK \
  "a \$ after 2> is outside the span, so that line is derived and run, not refused"


# --- THE REMEDY RUNS THE RENDERER THE CYCLE LEAVES INSTALLED (BL-456 claim 3) -------------------
# The filing's third claim: the hook's printed remedy re-renders with the consumer's OLD renderer, so
# the next cycle is refused again. That holds only on the OK path -- step 2 pushes, the hook refuses,
# the cycle is DISCARDED and the old renderer stays installed, so re-rendering writes the old text
# and the incoming --check fails exactly as before. On a DEFER the slice folds into the gated apply,
# which WRITES the incoming renderer before its push, so the same remedy re-renders with the incoming
# one and its --check clears. Claim 3 is therefore a consequence of claim 1's OK, not a defect of its
# own, and this arm pins that by DRIVING THE REAL APPLY: on a refusal it runs the shipped
# `apply.sh --carried-machinery-slice`, which is what step 7 runs for a deferred slice, and reads
# what apply itself reports and writes -- the renderer's RESOLVED pure-apply row, its WORKLIST
# agent-definitions row, the renderer it left installed -- then the remedy and the hook's --check
# before and after it. Nothing here writes the renderer; only apply does. The stub spells the
# remedy `--root .` where the real renderer walks up to the same root bare.
# c3_cycle <gate> <apply> <world> -> verdict, apply's rows, installed renderer, remedy, check before->after
c3_cycle() {
  local c rows v b t rc0 rc1 rr inst pa wl
  c="$(mktemp -d "$AV/c3.XXXXXX")" || return 1
  c="$c/cons"; cp -R "$3/cons" "$c" || return 1
  b="$(cat "$3/B")"; t="$(cat "$3/T")"
  rows="$(bash "$1" "$3/dist" "$b" "$t" "$c" 2>/dev/null)"
  v="$(av_st "$rows" render-agent-definitions.sh)"
  case "$v" in
    SELF-UPDATE-DEFER|SELF-UPDATE-UNDECIDED)
      printf 'version: 1.0.0\ncommit: %s\nskill_version: 1.0.0\nskill_commit: %s\ninstalled_at: 2026-01-01T00:00:00Z\nupstream: https://example.invalid/x\n' "$b" "$b" > "$c/.claude/.ai-dlc-version"
      av_git "$c" add -A >/dev/null 2>&1; av_git "$c" commit -qm stamp >/dev/null 2>&1
      rows="$(bash "$2" --carried-machinery-slice "$3/dist" "$b" "$c" "$t" 2>/dev/null)" ;;
    SELF-UPDATE-OK) rows="" ;;
    *) printf 'no-render-row'; return 0 ;;
  esac
  pa="$(printf '%s\n' "$rows" | awk -F'\t' '$1 == "RESOLVED" && $2 == "pure-apply" && $3 == "scripts/render-agent-definitions.sh" {f=1} END {print (f ? "yes" : "no")}')"
  wl="$(printf '%s\n' "$rows" | awk -F'\t' '$1 == "WORKLIST" && $2 == "agent-definitions" {f=1} END {print (f ? "yes" : "no")}')"
  if cmp -s "$AV/new-render.sh" "$c/scripts/ai-dlc/render-agent-definitions.sh"; then inst=theirs; else inst=current; fi
  ( cd "$c" && bash scripts/ai-dlc/render-agent-definitions.sh --check --root . >/dev/null 2>&1 < /dev/null ); rc0=$?
  ( cd "$c" && bash scripts/ai-dlc/render-agent-definitions.sh --root . >/dev/null 2>&1 < /dev/null ); rr=$?
  ( cd "$c" && bash scripts/ai-dlc/render-agent-definitions.sh --check --root . >/dev/null 2>&1 < /dev/null ); rc1=$?
  printf '%s pure-apply=%s worklist=%s installed=%s remedy=%s check=%s->%s' "${v#SELF-UPDATE-}" "$pa" "$wl" "$inst" "$rr" "$rc0" "$rc1"
}
C3_APPLY="$(dirname "$GATE")/apply.sh"
# PRECONDITION: world A expresses the loop. The remedy run with the OLD renderer leaves the incoming
# --check at 1; run with the incoming renderer it clears to 0. Without both, the arm below cannot
# separate a gate that leads to the loop from one that does not.
C3P="$(mktemp -d "$AV/c3p.XXXXXX")"; cp -R "$AV/a/cons" "$C3P/old"; cp -R "$AV/a/cons" "$C3P/new"
cp "$AV/new-render.sh" "$C3P/new/scripts/ai-dlc/render-agent-definitions.sh"
for c3s in old new; do ( cd "$C3P/$c3s" && bash scripts/ai-dlc/render-agent-definitions.sh --root . >/dev/null 2>&1 < /dev/null ); done
ss_assert "c3-pre" "old $(av_rc "$C3P/old" "$AV/new-render.sh" '--check --root .') new $(av_rc "$C3P/new" "$AV/new-render.sh" '--check --root .')" "old 1 new 0" \
  "the remedy clears the incoming check only when the incoming renderer is the one installed"
C3_WANT="DEFER pure-apply=yes worklist=yes installed=theirs remedy=0 check=1->0"
ss_assert "c3-remedy-after-defer" "$(c3_cycle "$GATE" "$C3_APPLY" "$AV/a")" "$C3_WANT" \
  "the gate defers; the real carried-slice apply installs theirs' renderer and reports it, names the re-render, and the remedy takes the hook's check from 1 to 0"
fi
if sg hk; then
# --- THE HOOK THE PUSH RUNS IS THEIRS' WHEN THE SLICE WRITES IT (BL-456, round 2) ----------------
# The gate scanned only the consumer's CURRENT hook, and its gating set was changed scripts that hook
# invokes. When theirs' hook adds the renderer's --check step, turns a discarded `--check || true`
# into a read one, or the consumer has no renderer at all ("ADDS it"), the render row read OK; step 2
# wrote theirs' hook, git ran it on the push, the push was refused and discarded, and the next run
# read OK again. Each world is one pull whose renderer's rendered body changes; only the hook pair and
# the consumer's renderer differ.
#   hk-adds    current hook has no renderer step, theirs' runs --check            -> DEFER (was OK)
#   hk-reads   current `--check --root . || true`, theirs' reads it                -> DEFER (was OK)
#   hk-absent  both hooks run --check, the pull ADDS the renderer (absent at base
#              and on the consumer)                                                 -> DEFER (was OK)
#   hk-same    both hooks run --check identically; the change is a renderer COMMENT -> OK (near-miss:
#              the hook moved elsewhere, so theirs' hook is in force and must not refuse on its own)
hk_hook() { # hk_hook <file> <none|discard|read> <extra comment>
  { printf '#!/usr/bin/env bash\nset -uo pipefail\n# %s\n' "$3"
    case "$2" in
      discard) printf 'bash scripts/ai-dlc/render-agent-definitions.sh --check --root . || true\n' ;;
      read) printf 'agent_definitions() {\n  local out rc\n  out="$(bash scripts/ai-dlc/render-agent-definitions.sh --check --root . 2>&1)"; rc=$?\n  return "$rc"\n}\nstep "agent definitions" agent_definitions\n' ;;
    esac; } > "$1"
  chmod +x "$1"
}
hk_world() { # hk_world <dir> <base-hook> <theirs-hook> <consumer-renderer:yes|no> <theirs-renderer:body|comment>
  local w="$1"
  mkdir -p "$w/dist/core/rules" "$w/dist/core/scripts" "$w/dist/core/git-hooks" "$w/cons/.githooks" "$w/cons/scripts/ai-dlc"
  git -C "$w/dist" init -q
  printf '1.0.0\n' > "$w/dist/VERSION"; printf 'hk machinery\n' > "$w/dist/core/rules/hk.md"
  # A consumer WITHOUT a renderer is seeded against a base that has none either: the pull ADDS it.
  # Absent at base and present at the consumer's base would be a consumer DELETION, which arm C
  # carries and step 2 never writes -- a different world, with no loop in it.
  [ "$4" = yes ] && av_render "$w/dist/core/scripts/render-agent-definitions.sh" 'FIRST action before any other work.' 'renderer stub'
  hk_hook "$w/dist/core/git-hooks/pre-push" "$2" base
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm base >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/B"
  printf '1.1.0\n' > "$w/dist/VERSION"
  if [ "$5" = body ]; then av_render "$w/dist/core/scripts/render-agent-definitions.sh" 'FIRST action, before any other work.' 'renderer stub'
  else av_render "$w/dist/core/scripts/render-agent-definitions.sh" 'FIRST action before any other work.' 'renderer stub; reworded'; fi
  hk_hook "$w/dist/core/git-hooks/pre-push" "$3" theirs
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm theirs >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/T"
  git -C "$w/dist" show "$(cat "$w/B"):core/git-hooks/pre-push" > "$w/cons/.githooks/pre-push"; chmod +x "$w/cons/.githooks/pre-push"
  if [ "$4" = yes ]; then
    git -C "$w/dist" show "$(cat "$w/B"):core/scripts/render-agent-definitions.sh" > "$w/cons/scripts/ai-dlc/render-agent-definitions.sh"
    bash "$w/cons/scripts/ai-dlc/render-agent-definitions.sh" --root "$w/cons" >/dev/null 2>&1
  else
    printf 'keep\n' > "$w/cons/scripts/ai-dlc/.keep"
  fi
  git -C "$w/cons" init -q
  av_git "$w/cons" add -A >/dev/null 2>&1; av_git "$w/cons" commit -qm consumer >/dev/null 2>&1
}
hk_world "$AV/hk-adds" none read yes body
hk_world "$AV/hk-reads" discard read yes body
hk_world "$AV/hk-absent" read read no body
hk_world "$AV/hk-same" read read yes comment
# hk-deleted: the renderer is present at base and the consumer DELETED it. Arm C carries it, step 2
# never writes it, and the push runs no renderer -- OK, "carried". The near-miss for hk-absent: one
# property apart (present at base), and the reason the absent-copy rule is scoped to an ADDED path.
hk_world "$AV/hk-deleted" read read yes body
git -C "$AV/hk-deleted/cons" rm -q scripts/ai-dlc/render-agent-definitions.sh
av_git "$AV/hk-deleted/cons" commit -qm "consumer deleted the renderer" >/dev/null 2>&1
# PRECONDITION: in every refusing world the push that theirs' hook gates would be refused -- theirs'
# renderer installed over the consumer's tree fails its own --check -- while the hook the consumer
# runs today does not run a status-read --check that fails.
hk_pre() { # hk_pre <world> -> <theirs-renderer --check rc on the consumer tree>
  git -C "$1/dist" show "$(cat "$1/T"):core/scripts/render-agent-definitions.sh" > "$1/new-render.sh"
  av_rc "$1/cons" "$1/new-render.sh" '--check --root .'
}
ss_assert "hk-pre" "adds $(hk_pre "$AV/hk-adds") reads $(hk_pre "$AV/hk-reads") absent $(hk_pre "$AV/hk-absent") same $(hk_pre "$AV/hk-same") cur-adds $(grep -c 'render-agent-definitions' "$AV/hk-adds/cons/.githooks/pre-push")" \
  "adds 1 reads 1 absent 1 same 0 cur-adds 0" \
  "theirs' renderer fails its own --check in the three refusing worlds and passes in the near-miss; today's hook in hk-adds runs no renderer at all"
hk_sig() { # hk_sig <gate> [worlds] -> one token per world (default: all five)
  local n out=""
  local r
  for n in ${2:-adds reads absent same deleted}; do
    r="$(av_run "$1" "$AV/hk-$n")"
    out="$out${out:+ }$n=$(av_st "$r" render-agent-definitions.sh | sed 's/^SELF-UPDATE-//')"
    [ "$(av_has "$r" render-agent-definitions.sh '^carried')" = yes ] && out="$out+carried"
  done
  printf '%s\n' "$out"
}
HK_SIG_FIX="adds=DEFER reads=DEFER absent=DEFER same=OK deleted=OK+carried"
ss_assert "hk-signature" "$(hk_sig "$GATE")" "$HK_SIG_FIX" \
  "the render row is judged against the hook the push will run, and an absent current copy is today's push passing"

fi
if sg hu1 || sg hu2; then
# --- AN UNCHANGED SCRIPT THE NEW HOOK ASKS IS JUDGED BY THE COPY THE PUSH RUNS (BL-456, round 3) ---
# Theirs' hook adds a step for validate-y.sh, which the RANGE DOES NOT CHANGE. Step 2 writes only
# the range diff, so after the write the push runs the CONSUMER'S copy of it, or nothing. Judging
# it by theirs' copy read a false OK where the consumer's copy fails the new step, and a false DEFER
# where the consumer's passes or the step is guarded away. Each world's expected verdict is the
# post-write hook's own exit, asserted first as a precondition.
#   hu-lfail     consumer's y exits 1, theirs' 0, unguarded step   post-write rc 1 -> DEFER (was OK)
#   hu-lpass     consumer's y exits 0, theirs' 1                   post-write rc 0 -> OK    (was DEFER)
#   hu-gdel      consumer deleted y, step under `if [ -f … ]`      post-write rc 0 -> OK    (was DEFER)
#   hu-udel      consumer deleted y, unguarded step                post-write rc 1 -> DEFER, the row
#                says ABSENT rather than blaming theirs' copy
hu_world() { # hu_world <dir> <consumer-y:fail|pass|none> <theirs-y-rc> <guarded|bare>
  local w="$1" step
  mkdir -p "$w/dist/core/rules" "$w/dist/core/scripts" "$w/dist/core/git-hooks" "$w/cons/.githooks" "$w/cons/scripts/ai-dlc"
  git -C "$w/dist" init -q
  printf '1.0.0\n' > "$w/dist/VERSION"; printf 'hu machinery\n' > "$w/dist/core/rules/hu.md"
  printf '#!/bin/sh\nexit 0\n' > "$w/dist/core/scripts/validate-x.sh"
  printf '#!/bin/sh\n[ "${1:-}" = --strict ] || exit 2\nexit %s\n' "$3" > "$w/dist/core/scripts/validate-y.sh"
  # keeptest: today's hook already guards the run with a block, so only the GUARD moves in theirs'
  local basestep=""
  [ "$4" = keeptest ] && basestep='if [ -f scripts/ai-dlc/validate-y.sh ]; then
  bash scripts/ai-dlc/validate-y.sh --strict || fail=1
fi'
  printf '#!/usr/bin/env bash\nfail=0\nbash scripts/ai-dlc/validate-x.sh || fail=1\n%s\nexit "$fail"\n' "$basestep" > "$w/dist/core/git-hooks/pre-push"
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm base >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/B"
  cp "$w/dist/core/git-hooks/pre-push" "$w/cons/.githooks/pre-push"; chmod +x "$w/cons/.githooks/pre-push"
  cp "$w/dist/core/scripts/validate-x.sh" "$w/cons/scripts/ai-dlc/"
  case "$2" in
    fail) printf '#!/bin/sh\n# consumer edit\nexit 1\n' > "$w/cons/scripts/ai-dlc/validate-y.sh" ;;
    pass) printf '#!/bin/sh\n# consumer edit\nexit 0\n' > "$w/cons/scripts/ai-dlc/validate-y.sh" ;;
  esac
  printf '1.1.0\n' > "$w/dist/VERSION"
  printf '#!/bin/sh\n# reworded\nexit 0\n' > "$w/dist/core/scripts/validate-x.sh"
  step='bash scripts/ai-dlc/validate-y.sh --strict || fail=1'
  case "$4" in
    guarded) step="if [ -f scripts/ai-dlc/validate-y.sh ]; then $step; fi" ;;
    andand)  step="[ -f scripts/ai-dlc/validate-y.sh ] && { $step; }" ;;
    andor)   step="[ -f scripts/ai-dlc/validate-y.sh ] && $step" ;;
    orecho)  step="[ -f scripts/ai-dlc/validate-y.sh ] || echo missing
$step" ;;
    block)   step="if [ -f scripts/ai-dlc/validate-y.sh ]; then
  $step
fi" ;;
    else)    step="if [ -f scripts/ai-dlc/validate-y.sh ]; then
  :
else
  $step
fi" ;;
    keeptest) step="[ -f scripts/ai-dlc/validate-y.sh ] || echo missing
$step" ;;
    awkif)   step="if [ -f scripts/ai-dlc/validate-y.sh ]; then
  awk '
    if (NR > 0) print
  ' /dev/null
fi
$step" ;;
  esac
  printf '#!/usr/bin/env bash\nfail=0\nbash scripts/ai-dlc/validate-x.sh || fail=1\n%s\nexit "$fail"\n' "$step" > "$w/dist/core/git-hooks/pre-push"
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm theirs >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/T"
  git -C "$w/cons" init -q
  av_git "$w/cons" add -A >/dev/null 2>&1; av_git "$w/cons" commit -qm consumer >/dev/null 2>&1
}
hu_world "$AV/hu-lfail" fail 0 bare
hu_world "$AV/hu-lpass" pass 1 bare
hu_world "$AV/hu-gdel" none 1 guarded
hu_world "$AV/hu-udel" none 1 bare
# THE GUARD IS TIED TO THE RUN (round 4). A test of the path elsewhere in the hook guards nothing:
#   hu-orecho  `[ -f y ] || echo missing`, then an unguarded run       post-write rc 1 -> DEFER+absent
#   hu-andand  `[ -f y ] && { bash y … || fail=1; }` on one line       post-write rc 0 -> OK
#   hu-andor   `[ -f y ] && bash y … || fail=1` -- the `||` also catches
#              the TEST failing, so an absent y fails the push          post-write rc 1 -> DEFER+absent
#   hu-block   a multi-line `if [ -f y ]; then` … `fi` block            post-write rc 0 -> OK
#   hu-else    the run sits in the ELSE branch of that test             post-write rc 1 -> DEFER+absent
# hu-gdel above is the one-line `if [ -f y ]; then …; fi`, still OK.
hu_world "$AV/hu-orecho" none 1 orecho
hu_world "$AV/hu-andand" none 1 andand
hu_world "$AV/hu-andor" none 1 andor
hu_world "$AV/hu-block" none 1 block
hu_world "$AV/hu-else" none 1 else
# ROUND 5. hu-keeptest: today's hook runs y inside `if [ -f y ]`, theirs' keeps a test of y but runs
# it bare -- kind and argv unchanged, only the guard column moves, so the hook-change key must carry
# it. hu-awkif: an awk `if (` inside a guard block must not open a shell frame, or the bare run after
# the block's `fi` reads as still guarded.                              post-write rc 1 -> DEFER+absent
hu_world "$AV/hu-keeptest" none 1 keeptest
hu_world "$AV/hu-awkif" none 1 awkif
HU_WORLDS="lfail lpass gdel udel orecho andand andor block else keeptest awkif"
# PRECONDITION: the truth each world asserts. A copy of the consumer gets step 2's write -- the range
# diff and nothing else -- and theirs' hook is run on it, as git runs it on the push.
hu_post() { # hu_post <world> -> the post-write hook's exit
  local c p
  c="$(mktemp -d "$AV/hup.XXXXXX")/cons"; cp -R "$1/cons" "$c"
  git -C "$1/dist" diff --name-only "$(cat "$1/B")" "$(cat "$1/T")" > "$c.slice"
  while IFS= read -r p; do
    case "$p" in
      core/git-hooks/*) git -C "$1/dist" show "$(cat "$1/T"):$p" > "$c/.githooks/${p#core/git-hooks/}" ;;
      core/scripts/*) git -C "$1/dist" show "$(cat "$1/T"):$p" > "$c/scripts/ai-dlc/${p#core/scripts/}" ;;
    esac
  done < "$c.slice"
  # The hook is hu_world's own stub, never core/git-hooks/pre-push: it is started from a name the invocation judge's
  # install map does not read (a `.githooks/pre-push` start counts against core/git-hooks/pre-push), same bytes, same cwd.
  cp "$c/.githooks/pre-push" "$c/.githooks/hu-stub-hook"
  hook_drive --hook .githooks/hu-stub-hook "$c" /dev/null -- origin x
}
hu_sig() { # hu_sig <gate> [<worlds>] -> one token per world, `+absent` when the row names the absence
  local n r out=""
  for n in ${2:-$HU_WORLDS}; do
    r="$(av_run "$1" "$AV/hu-$n")"
    out="$out${out:+ }$n=$(av_st "$r" validate-y.sh | sed 's/^SELF-UPDATE-//')"
    [ "$(av_has "$r" validate-y.sh '^ABSENT')" = yes ] && out="$out+absent"
  done
  printf '%s\n' "$out"
}
HU_SIG_FIX="lfail=DEFER lpass=OK gdel=OK udel=DEFER+absent orecho=DEFER+absent andand=OK andor=DEFER+absent block=OK else=DEFER+absent keeptest=DEFER+absent awkif=DEFER+absent"
fi
if sg hu1; then
ss_assert "hu-pre" "$(for n in $HU_WORLDS; do printf '%s=%s ' "$n" "$(hu_post "$AV/hu-$n")"; done)y-in-range=$(git -C "$AV/hu-lfail/dist" diff --name-only "$(cat "$AV/hu-lfail/B")" "$(cat "$AV/hu-lfail/T")" -- core/scripts/validate-y.sh | grep -c .)" \
  "lfail=1 lpass=0 gdel=0 udel=1 orecho=1 andand=0 andor=1 block=0 else=1 keeptest=1 awkif=1 y-in-range=0" \
  "the push theirs' hook gates fails exactly where the consumer's own copy fails or is missing unguarded, and the range never touches validate-y.sh"
ss_assert "hu-signature" "$(hu_sig "$GATE")" "$HU_SIG_FIX" \
  "an unchanged script the new hook asks is judged by the copy the push runs: the consumer's, or the hook's own guard over its absence"
fi
if sg hu2; then
# The signature, scored in THIS shard.
if [ "$(hu_sig "$GATE")" = "$HU_SIG_FIX" ]; then
  ok "hu2-signature    an unchanged script the new hook asks is judged by the copy the push runs, on every world the hu2 mutants are scored on"
else
  printf -v _m '%-16s hu_sig drifted from HU_SIG_FIX' "hu2-signature"; bad "$_m"
fi
# THE STACK BALANCES ON THE SHIPPED HOOK: scanning it ends at if-frame depth 0.
HU_REAL="$(sg_hook)"
[ -n "$HU_REAL" ] && echo "HERMETIC-CONSUMED $HU_REAL"
hu_depth() { # hu_depth <gate-file> -> the if-frame depth after scanning the shipped hook
  ( eval "$(awk '/^gate_argv_scan\(\) \{/,/^\}/' "$1" | sed 's/ifpost(r) } }$/ifpost(r) }; printf "DEPTH\\t%d\\n", NIF }/')"
    gate_argv_scan "$HU_REAL" render-agent-definitions.sh ) 2>/dev/null | awk -F'\t' '$1 == "DEPTH" {print $2}'
}
ss_assert "hu-stack-depth" "${HU_REAL:+found} shipped=$(hu_depth "$GATE")" "found shipped=0" \
  "scanning the shipped pre-push ends at if-frame depth 0"

fi
if sg sh; then
# --- HOOK SHAPES THE SCAN MUST NOT READ AS "NOT GATING" (BL-456, tip round) ----------------------
# Each shape below is one reformat away from the real hook, and before this round the first three
# scanned as a mention or a discarded capture, so a script whose incoming copy fails read
# SELF-UPDATE-OK "not gating" -- a false OK on the bootstrapping gate. World S is one pull in which
# EVERY stub exits 0 at base and 1 at theirs under any argv, so a script the scan reads as run with
# its status read DEFERs, and one it reads as not gating says so. Only the scan separates them.
#
#   sa-assign    V=scripts/ai-dlc/sa-assign.sh; bash "$V" --k             -> UNDECIDED (was OK)
#   sa-next      capture, then `rc=$?` on the next line                   -> DEFER     (was OK)
#   sa-fnlast    f() { out="$(bash …)"; } called through step             -> DEFER     (was OK)
#   sa-fnlast2   the same with `}` opening the next line                  -> DEFER     (was OK)
#   sa-w229      the real hook's write-mode lines 229-233, verbatim       -> OK, not gating (near-miss
#                for both arms above: its next line opens with `[` and only a FIRST-token `&&` counts)
#   sa-true      bash … || true                                           -> OK, not gating (was DEFER)
#   sa-exit      bash … || exit 1   (near-miss: one word apart)           -> DEFER
#   sa-step      step "x" bash scripts/ai-dlc/…   on one line             -> DEFER     (was UNDECIDED)
#   sa-steptrue  step "x" bash … || true   (step's own `if` read it)      -> DEFER     (was UNDECIDED)
SH_SCRIPTS="sa-assign sa-next sa-fnlast sa-fnlast2 sa-w229 sa-true sa-exit sa-step sa-steptrue"
sh_world() {
  local w="$1" n
  mkdir -p "$w/dist/core/rules" "$w/dist/core/scripts" "$w/cons/.githooks" "$w/cons/scripts/ai-dlc" "$w/cons/.claude/agents"
  git -C "$w/dist" init -q
  printf '1.0.0\n' > "$w/dist/VERSION"
  printf 'sh machinery\n' > "$w/dist/core/rules/sh.md"
  for n in $SH_SCRIPTS; do
    printf '#!/bin/sh\n# %s\nexit 0\n' "$n" > "$w/dist/core/scripts/$n.sh"
    cp "$w/dist/core/scripts/$n.sh" "$w/cons/scripts/ai-dlc/$n.sh"
  done
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm base >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/B"
  printf '1.1.0\n' > "$w/dist/VERSION"
  for n in $SH_SCRIPTS; do printf '#!/bin/sh\n# %s, incoming\nexit 1\n' "$n" > "$w/dist/core/scripts/$n.sh"; done
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm theirs >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/T"
  printf 'definitions\n' > "$w/cons/.claude/agents/dev.md"
  printf '%s\n' '#!/usr/bin/env bash' 'set -uo pipefail' \
    'V=scripts/ai-dlc/sa-assign.sh; bash "$V" --k' \
    'nxt() {' '  out="$(bash scripts/ai-dlc/sa-next.sh --check 2>&1)"' '  rc=$?' '  return $rc' '}' \
    'step "next" nxt' \
    'fnl() { out="$(bash scripts/ai-dlc/sa-fnlast.sh --q)"; }' 'step "fnlast" fnl' \
    'fnl2() {' '  out="$(bash scripts/ai-dlc/sa-fnlast2.sh --q 2>&1)"' '}' 'step "fnlast2" fnl2' \
    'w229() {' '  local out' '  if [ ! -d .claude/agents ]; then' \
    '      out="$(bash scripts/ai-dlc/sa-w229.sh --root . 2>&1)"' \
    '      [ -d .claude/agents ] \' \
    "        && printf '   .claude/agents/ was absent (a gitignored, derived directory), so it was rendered:\\n'" \
    "      printf '%s\\n' \"\$out\"" '  fi' '  return 0' '}' 'step "w229" w229' \
    'bash scripts/ai-dlc/sa-true.sh --t || true' \
    'bash scripts/ai-dlc/sa-exit.sh --t || exit 1' \
    'step "step" bash scripts/ai-dlc/sa-step.sh --s' \
    'step "steptrue" bash scripts/ai-dlc/sa-steptrue.sh --s || true' > "$w/cons/.githooks/pre-push"
  chmod +x "$w/cons/.githooks/pre-push"
  git -C "$w/cons" init -q
  av_git "$w/cons" add -A >/dev/null 2>&1; av_git "$w/cons" commit -qm consumer >/dev/null 2>&1
}
sh_world "$AV/s"
# sh_sig <rows> -> one token per script: its status, `+ng` when an OK row says "not gating"
sh_sig() {
  local n out=""
  for n in $SH_SCRIPTS; do
    out="$out${out:+ }${n#sa-}=$(av_st "$1" "$n.sh" | sed 's/^SELF-UPDATE-//')"
    [ "$(av_has "$1" "$n.sh" '^not gating')" = yes ] && out="$out+ng"
  done
  printf '%s\n' "$out"
}
# PRECONDITIONS: the hook carries the real write-mode lines byte-for-byte, and every stub really
# goes 0 to 1, so a scan reading a line as run-and-read would DEFER it.
# THE REAL HOOK TOO, in whichever layout this runs: the distribution's core/git-hooks/pre-push, or
# a consumer's installed .githooks/pre-push. Its write-mode renderer line must scan D and its
# --check line R, so the real-hook shape the near-miss copies is the one the scan actually sees.
SH_HOOK="$(sg_hook)"
[ -n "$SH_HOOK" ] && echo "HERMETIC-CONSUMED $SH_HOOK"
SH_RH="$( (eval "$(awk '/^gate_argv_scan\(\) \{/,/^\}/' "$GATE")"; gate_argv_scan "$SH_HOOK" render-agent-definitions.sh) 2>/dev/null \
  | awk -F'\t' '$1 == "D" || $1 == "R" {printf "%s%s[%s]", (n++ ? " " : ""), $1, $3}')"
ss_assert "sh-real-229" "${SH_HOOK:+found} $SH_RH" "found D[--root .] R[--check --root .]" \
  "the real hook's write-mode renderer capture stays D and its --check capture stays R"
# HIDDEN RUNS: a path reaching a run through `set --` (with or without a variable prefix), a `"$V/<path>"` at
# command position, or a `for` list item reads X. Twins one property apart: the same `"$V/<path>"` as an
# argument of `cat` stays U, and a `-f` test inside a `for` body (the path is no list item) stays M test.
# Also X, each with its twin: printf output in a function body, a capture or a pipe (top-level printf stays
# M text); a compare whose `$v` the hook runs (one whose variable only tests and printf read stays M eq); an
# array element, one line or several (a subshell run stays R); a heredoc body line (the run after its
# terminator stays R); a for-list item after an `echo` on the same line, or listed after an `echo` item (a
# lone echo stays M text, and a path after `echo hi;` is no printf text and reads U). No heredoc opens on an
# arithmetic `<<`, a quoted one or a `<<<` here-string (the run on the next line stays R), and printf text
# before `||` is unpiped.
SH_HID="$AV/hidden-hook"
cat > "$SH_HID" <<'HIDEOF'
if [ -f "$ct/t" ]; then set -- bash "$ct/scripts/ai-dlc/hid-set.sh" --root "$ct"; fi
set -- bash scripts/ai-dlc/hid-lit.sh --root .
bash "$ct/scripts/ai-dlc/hid-cmd.sh" --check
cat "$ct/scripts/ai-dlc/hid-near.sh"
for c in scripts/ai-dlc/hid-for.sh core/scripts/hid-for.sh; do hr="$c"; break; done
if bash "$hr" --root .; then :; fi
for c in a b; do [ -f scripts/ai-dlc/hid-fornear.sh ] && echo ok; done
d(){ printf '%s' scripts/ai-dlc/hid-fn.sh; }; if bash "$(d)"; then :; fi
hf() {
  printf '%s\n' scripts/ai-dlc/hid-fnb.sh
}
x="$(printf '%s' scripts/ai-dlc/hid-cap.sh)"; bash "$x"
printf '%s\n' scripts/ai-dlc/hid-pipe.sh | xargs bash
printf '%s\n' "scripts/ai-dlc/hid-text.sh"
[[ "$v" == "scripts/ai-dlc/hid-eq.sh" ]] && bash "$v"
[[ "$w" == "scripts/ai-dlc/hid-eqnear.sh" ]] && printf '%s\n' "$w"
if [ -n "$w" ]; then echo "$w"; fi
arr=( scripts/ai-dlc/hid-arr.sh --k ); "${arr[@]}"
local -a marr=(
  bash
  scripts/ai-dlc/hid-arrml.sh --k
)
"${marr[@]}"
( bash scripts/ai-dlc/hid-sub.sh --k )
bash <<EOF
scripts/ai-dlc/hid-here.sh --k
EOF
bash scripts/ai-dlc/hid-after.sh --k
echo hi; for c in scripts/ai-dlc/hid-forx.sh core/x.sh; do bash "$c"; done
echo "scripts/ai-dlc/hid-echo.sh"
echo hi; cat scripts/ai-dlc/hid-semi.sh
for c in echo scripts/ai-dlc/hid-forecho.sh; do bash "$c"; done
n=$((1<<2))
bash scripts/ai-dlc/hid-arith.sh
echo "a<<b"
bash scripts/ai-dlc/hid-qlt.sh
printf '%s\n' scripts/ai-dlc/hid-ortext.sh || exit 1
cat <<<hs
bash scripts/ai-dlc/hid-hs.sh
HIDEOF
SH_HIDK="$( (eval "$(awk '/^gate_argv_scan\(\) \{/,/^\}/' "$GATE")"; for n in hid-set hid-lit hid-cmd hid-near hid-for hid-fornear hid-fn hid-fnb hid-cap hid-pipe hid-text hid-eq hid-eqnear hid-arr hid-arrml hid-sub hid-here hid-after hid-forx hid-echo hid-semi hid-forecho hid-arith hid-qlt hid-ortext hid-hs; do printf '%s.sh=' "$n"; gate_argv_scan "$SH_HID" "$n.sh" | awk -F'\t' '{printf "%s%s", (k++ ? "," : ""), $1 ($1 == "M" ? ":" $3 : "")}'; printf ' '; done) 2>/dev/null)"
ss_assert "sh-hidden-runs" "$SH_HIDK" "hid-set.sh=X hid-lit.sh=X hid-cmd.sh=X hid-near.sh=U hid-for.sh=X hid-fornear.sh=M:test hid-fn.sh=X hid-fnb.sh=X hid-cap.sh=X hid-pipe.sh=X hid-text.sh=M:text hid-eq.sh=X hid-eqnear.sh=M:eq hid-arr.sh=X hid-arrml.sh=X hid-sub.sh=R hid-here.sh=X hid-after.sh=R hid-forx.sh=X hid-echo.sh=M:text hid-semi.sh=U hid-forecho.sh=X hid-arith.sh=R hid-qlt.sh=R hid-ortext.sh=M:text hid-hs.sh=R " \
  "set --, a command-position expansion, a for-list item (also after an echo on the same line), printf output in a function body, capture or pipe, a compare whose variable the hook runs, an array element and a heredoc body line read X; the same expansion as a cat argument stays U, an existence test inside a for body stays M test, top-level printf/echo text stays M text, a compare whose variable only tests and printf read stays M eq, a subshell run and a run after the heredoc terminator stay R"
SH_229='      out="$(bash scripts/ai-dlc/render-agent-definitions.sh --root . 2>&1)"'
SH_W="$(grep -n -A2 -F -- "$SH_229" "$SH_HOOK" 2>/dev/null | sed 's/^[0-9]*[:-]//' | sed 's/render-agent-definitions/sa-w229/')"
SH_S3="$(grep -n -A2 -F -- 'sa-w229.sh --root' "$AV/s/cons/.githooks/pre-push" | sed 's/^[0-9]*[:-]//')"
ss_assert "sh-pre-229" "$([ -n "$SH_W" ] && [ "$SH_W" = "$SH_S3" ] && echo same)" "same" \
  "world S carries the real hook's write-mode capture and the two lines after it verbatim, only the script name differs"
ss_assert "sh-pre-rc" \
  "$(av_rc "$AV/s/cons" scripts/ai-dlc/sa-next.sh)$(git -C "$AV/s/dist" show "$(cat "$AV/s/T"):core/scripts/sa-next.sh" | bash; printf '%s' "$?")" \
  "01" "every stub exits 0 at base and 1 at theirs"
SH_SIG_FIX="assign=UNDECIDED next=DEFER fnlast=DEFER fnlast2=DEFER w229=OK+ng true=OK+ng exit=DEFER step=DEFER steptrue=DEFER"
SH_S="$(av_run "$GATE" "$AV/s")"
ss_assert "sh-signature" "$(sh_sig "$SH_S")" "$SH_SIG_FIX" "world S, every shape arm below in one row"
ss_assert "sh-assign" "$(av_st "$SH_S" sa-assign.sh) $(av_has "$SH_S" sa-assign.sh 'through a variable')" "SELF-UPDATE-UNDECIDED yes" \
  "a path assigned to a variable and run through it is UNDECIDED, never a mention read as not gating"
ss_assert "sh-next-line" "$(av_st "$SH_S" sa-next.sh)" SELF-UPDATE-DEFER \
  "a capture whose status the NEXT line reads (rc=\$?) is run, and its incoming failure defers"
ss_assert "sh-fn-last" "$(av_st "$SH_S" sa-fnlast.sh) $(av_st "$SH_S" sa-fnlast2.sh)" "SELF-UPDATE-DEFER SELF-UPDATE-DEFER" \
  "a capture that is a function body's last statement is returned by the function, in both brace layouts"
ss_assert "sh-229-stays-D" "$(av_st "$SH_S" sa-w229.sh) $(av_has "$SH_S" sa-w229.sh 'line [0-9]* run with its status discarded')" "SELF-UPDATE-OK yes" \
  "the real write-mode line stays discarded: the line after it opens with [ and reads the test's status, not the capture's"
ss_assert "sh-true-tail" "$(av_st "$SH_S" sa-true.sh) $(av_has "$SH_S" sa-true.sh '^not gating') $(av_st "$SH_S" sa-exit.sh)" "SELF-UPDATE-OK yes SELF-UPDATE-DEFER" \
  "a trailing || true discards the status; || exit 1, one word apart, reads it"
ss_assert "sh-step" "$(av_st "$SH_S" sa-step.sh) $(av_st "$SH_S" sa-steptrue.sh)" "SELF-UPDATE-DEFER SELF-UPDATE-DEFER" \
  "a single-line step \"x\" bash … is a run step reads, with or without a trailing || true"
# THE REAL HOOK, TWO MACHINERY-ONLY PULLS (shard b): one changing only core-paths.sh, which the hook runs
# through a path the gate cannot follow, and one changing only validate-compact-window.sh, a plain
# run-and-read row. The first must name core-paths.sh UNDECIDED and end in the DEFER row; the second must be OK
# with no DEFER row at all.
sh_cp_world() { # sh_cp_world <dir> <changed script> -> <dir>/{dist,cons,B,T}
  local w="$1" f
  mkdir -p "$w/dist/core/scripts" "$w/cons/.githooks" "$w/cons/scripts/ai-dlc"
  git -C "$w/dist" init -q
  printf '1.0.0\n' > "$w/dist/VERSION"
  for f in core-paths.sh validate-compact-window.sh; do
    printf '#!/bin/sh\nexit 0\n' > "$w/dist/core/scripts/$f"
    cp "$w/dist/core/scripts/$f" "$w/cons/scripts/ai-dlc/$f"
  done
  cp "$SH_HOOK" "$w/cons/.githooks/pre-push"; chmod +x "$w/cons/.githooks/pre-push"
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm base >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/B"
  printf '1.1.0\n' > "$w/dist/VERSION"
  printf '#!/bin/sh\n# reworded\nexit 0\n' > "$w/dist/core/scripts/$2"
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm theirs >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/T"
  git -C "$w/cons" init -q
  av_git "$w/cons" add -A >/dev/null 2>&1; av_git "$w/cons" commit -qm consumer >/dev/null 2>&1
}
sh_cp_world "$AV/cp1" core-paths.sh
sh_cp_world "$AV/cp2" validate-compact-window.sh
SH_CP1="$(av_run "$GATE" "$AV/cp1")"
SH_CP2="$(av_run "$GATE" "$AV/cp2")"
ss_assert "sh-core-paths-hold" "$(av_st "$SH_CP1" core-paths.sh) $(av_st "$SH_CP1" -)" "SELF-UPDATE-UNDECIDED SELF-UPDATE-DEFER" \
  "a pull changing only core-paths.sh, run by the real hook through a path the gate cannot follow, reads UNDECIDED for it and ends in the DEFER row"
ss_assert "sh-core-paths-twin" "$(av_st "$SH_CP2" validate-compact-window.sh) $(av_ref "$SH_CP2") $(av_st "$SH_CP2" -)" "SELF-UPDATE-OK 0 " \
  "a pull changing only a run-and-read gating script the real hook names reads OK and carries no DEFER or UNDECIDED row, so the core-paths.sh hold is not a blanket one"
fi
if sg gl; then
# --- THE GLOB ROUTE: A CHANGED SCRIPT THE HOOK SYNTAX-CHECKS THROUGH A for-LIST GLOB (BL-1195 (v)) ---
# The real hook's shell-syntax step runs `bash -n` over every file its for-list globs expand to, and
# names no script, so a changed script whose incoming copy fails `bash -n` refuses the push while the
# literal-name route reads "none of which the pre-push invokes". The hook below carries that step's
# span verbatim (precondition gl-pre-span). One gate run per world:
#   gl-main    gl-del deleted, gl-good reworded, gl-new added broken, gl-xbad broken -> del OK, good OK,
#              new DEFER, xbad DEFER, and the `-` row DEFERs instead of the "none of which" OK
#   gl-hk      only .claude/hooks/ai-dlc-glhk.sh breaks, no core/scripts/ path moves -> DEFER through
#              the "changes no core/scripts/ path" terminal
#   gl-body    the same span with `bash "$f" --check` for `bash -n "$f"` -> UNDECIDED
#   gl-noglob  a for-list naming the path literally, no glob -> the literal row only, as before
#   gl-own     theirs' hook brings the route; the consumer's own unchanged gl-own.sh fails bash -n,
#              which today's hook never asks -> DEFER
#   gl-drop    theirs' hook drops the route -> no syntax row, the `-` row stays OK
GL="$AV/gl"; mkdir -p "$GL"
cat > "$GL/span" <<'GLEOF'
# SYNTAX_GLOB_BEGIN
syntax_all() {
  local rc=0 f
  for f in scripts/*.sh scripts/ai-dlc/*.sh .claude/hooks/*.sh \
           .claude/skills/ai-dlc-update/reconcile/*.sh .githooks/*; do
    [ -f "$f" ] || continue
    bash -n "$f" 2>/dev/null || { printf '   syntax error: %s\n' "$f"; rc=1; }
  done
  return $rc
}
# SYNTAX_GLOB_END
GLEOF
GL_HOOK="$(sg_hook)"
[ -n "$GL_HOOK" ] && echo "HERMETIC-CONSUMED $GL_HOOK"
ss_assert "gl-pre-span" "$(sed -n '/^# SYNTAX_GLOB_BEGIN$/,/^# SYNTAX_GLOB_END$/p' "${GL_HOOK:-/dev/null}" | cmp -s - "$GL/span" && echo same)" "same" \
  "the world's syntax step is the real hook's SYNTAX_GLOB span byte for byte"
# PATHNAME SEMANTICS: the real span lists scripts/*.sh beside scripts/ai-dlc/*.sh, so a matcher whose
# `*` crosses `/` reads the same on every world above; only the matcher itself separates them.
ss_assert "gl-glob" "$( (eval "$(awk '/^gate_sg_glob\(\) \{/,/^\}/' "$GATE")"
  for gp in 'scripts/*.sh|scripts/ai-dlc/x.sh' 'scripts/ai-dlc/*.sh|scripts/ai-dlc/x.sh' '.githooks/*|.githooks/pre-push' '.claude/hooks/*.sh|.claude/hooks/a/b.sh'; do
    gate_sg_glob "${gp%%|*}" "${gp#*|}" && printf 1 || printf 0; done) 2>/dev/null)" "0110" \
  "a route glob matches with pathname semantics: no * crosses a /"
# THE ROUTE SCAN, in process: a `done` inside a quoted string does not close the body, and `bash -n` of
# an expansion `${g%.sh}.bak` checks another path; one property apart, `bash -n "$h"` stays SYNTAX, and
# so does the real hook.
cat > "$GL/scan" <<'GLEOF'
for f in scripts/ai-dlc/*.sh; do
  echo "checked, done with $f"
  bash "$f" --check || rc=1
done
for g in .claude/hooks/*.sh; do bash -n "${g%.sh}.bak"; done
for h in .claude/hooks/*.sh; do bash -n "$h" || printf '%s\n' "$h"; done
GLEOF
ss_assert "gl-routes" "$( (eval "$(awk '/^gate_sg_routes\(\) \{/,/^\}/' "$GATE")"
  gate_sg_routes "$GL/scan" | cut -f1,2 | tr '\t\n' ': '; gate_sg_routes "${GL_HOOK:-/dev/null}" | cut -f1 | tr '\n' ' ') 2>/dev/null)" \
  "X:1 X:5 SYNTAX:6 SYNTAX " \
  "a quoted done and bash -n of a reshaped expansion read X; a bash -n body and the real hook read SYNTAX"
# A printf/echo use of the loop variable is a print only while its own simple command is neither captured
# nor piped: `echo "$f" | bash`, `printf .. "$f" | xargs bash`, `eval "$(printf .. "$f")"` and a backtick
# capture run the path (X); an unpiped printf, a `||` continuation and the live syntax_all body stay SYNTAX.
cat > "$GL/scan-pipe" <<'GLEOF'
for f in scripts/ai-dlc/*.sh; do echo "$f" | bash; done
for f in scripts/ai-dlc/*.sh; do printf "%s\n" "$f" | xargs bash; done
for f in scripts/ai-dlc/*.sh; do eval "$(printf "bash %s" "$f")"; done
for f in scripts/ai-dlc/*.sh; do x=`printf "%s" "$f"`; done
for f in scripts/ai-dlc/*.sh; do printf "%s\n" "$f" || true; done
for f in scripts/ai-dlc/*.sh; do echo "$f" || true; done
for f in scripts/ai-dlc/*.sh; do bash -n "$f" 2>/dev/null || { printf '   syntax error: %s\n' "$f"; rc=1; }; done
GLEOF
ss_assert "gl-pipe" "$( (eval "$(awk '/^gate_sg_routes\(\) \{/,/^\}/' "$GATE")"
  gate_sg_routes "$GL/scan-pipe" | cut -f1,2 | tr '\t\n' ': ') 2>/dev/null)" \
  "X:1 X:2 X:3 X:4 SYNTAX:5 SYNTAX:6 SYNTAX:7 " \
  "a printf/echo of the loop variable that is piped or captured reads X; the unpiped, the || and the live syntax_all body read SYNTAX"
gl_hook() { # gl_hook <out> <span-file>
  { printf '#!/usr/bin/env bash\nset -uo pipefail\nstep() { shift; "$@"; }\n'; cat "$2"
    printf 'step "shell syntax (every shipped script and hook)" syntax_all\n'; } > "$1"
}
gl_hook "$GL/hook-real" "$GL/span"
sed 's|bash -n "\$f" 2>/dev/null|bash "$f" --check 2>/dev/null|' "$GL/span" > "$GL/span-body"
gl_hook "$GL/hook-body" "$GL/span-body"
printf '#!/usr/bin/env bash\nfor f in scripts/ai-dlc/gl-xbad.sh; do bash -n "$f" || exit 1; done\n' > "$GL/hook-noglob"
printf '#!/usr/bin/env bash\nexit 0\n' > "$GL/hook-none"
gl_ok() { printf '#!/usr/bin/env bash\n# %s\nexit 0\n' "$2" > "$1"; }
gl_broken() { printf '#!/usr/bin/env bash\nif then\n' > "$1"; }
gl_world() { # gl_world <name> <base-hook> <theirs-hook> -> $GL/<name>/{dist,cons,B,T}
  local w="$GL/$1" n
  mkdir -p "$w/dist/core/rules" "$w/dist/core/scripts" "$w/dist/core/hooks" "$w/dist/core/git-hooks" \
           "$w/cons/.githooks" "$w/cons/scripts/ai-dlc" "$w/cons/.claude/hooks" "$w/cons/.claude/agents"
  git -C "$w/dist" init -q
  printf '1.0.0\n' > "$w/dist/VERSION"; printf 'gl machinery\n' > "$w/dist/core/rules/gl.md"
  for n in gl-del gl-good gl-xbad; do gl_ok "$w/dist/core/scripts/$n.sh" base; done
  gl_ok "$w/dist/core/hooks/ai-dlc-glhk.sh" base
  cp "$2" "$w/dist/core/git-hooks/pre-push"
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm base >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/B"
  cp "$w/dist/core/scripts/"*.sh "$w/cons/scripts/ai-dlc/"
  cp "$w/dist/core/hooks/ai-dlc-glhk.sh" "$w/cons/.claude/hooks/"
  cp "$2" "$w/cons/.githooks/pre-push"; chmod +x "$w/cons/.githooks/pre-push"
  printf 'definitions\n' > "$w/cons/.claude/agents/dev.md"
  printf '1.1.0\n' > "$w/dist/VERSION"
  case "$1" in
    main) gl_ok "$w/dist/core/scripts/gl-good.sh" reworded; gl_broken "$w/dist/core/scripts/gl-xbad.sh"
          gl_broken "$w/dist/core/scripts/gl-new.sh"; rm -f "$w/dist/core/scripts/gl-del.sh" ;;
    hk)   gl_broken "$w/dist/core/hooks/ai-dlc-glhk.sh" ;;
    body) gl_ok "$w/dist/core/scripts/gl-good.sh" reworded ;;
    noglob) gl_broken "$w/dist/core/scripts/gl-xbad.sh" ;;
    own)  gl_broken "$w/cons/scripts/ai-dlc/gl-own.sh"
          mkdir -p "$w/cons/.githooks/zz.d"; printf 'x\n' > "$w/cons/.githooks/zz.d/keep" ;;
    drop) gl_ok "$w/dist/core/scripts/gl-good.sh" reworded ;;
  esac
  cp "$3" "$w/dist/core/git-hooks/pre-push"
  av_git "$w/dist" add -A >/dev/null 2>&1; av_git "$w/dist" commit -qm theirs >/dev/null 2>&1
  git -C "$w/dist" rev-parse HEAD > "$w/T"
  git -C "$w/cons" init -q
  av_git "$w/cons" add -A >/dev/null 2>&1; av_git "$w/cons" commit -qm consumer >/dev/null 2>&1
}
gl_world main "$GL/hook-real" "$GL/hook-real"
gl_world hk "$GL/hook-real" "$GL/hook-real"
gl_world body "$GL/hook-body" "$GL/hook-body"
gl_world noglob "$GL/hook-noglob" "$GL/hook-noglob"
gl_world own "$GL/hook-none" "$GL/hook-real"
gl_world drop "$GL/hook-real" "$GL/hook-none"
gl_st() { printf '%s\n' "$1" | awk -F'\t' -v s="$2" '$2 == s {r = $1; sub(/^SELF-UPDATE-/, "", r); print r; f = 1; exit} END {if (!f) print "none"}'; }
GL_M="$(av_run "$GATE" "$GL/main")"
ss_assert "gl-main" "del=$(gl_st "$GL_M" scripts/ai-dlc/gl-del.sh) good=$(gl_st "$GL_M" scripts/ai-dlc/gl-good.sh) new=$(gl_st "$GL_M" scripts/ai-dlc/gl-new.sh) xbad=$(gl_st "$GL_M" scripts/ai-dlc/gl-xbad.sh) all=$(gl_st "$GL_M" -) $(av_has "$GL_M" scripts/ai-dlc/gl-xbad.sh 'bash -n current 0 incoming [1-9]')" \
  "del=OK good=OK new=DEFER xbad=DEFER all=DEFER yes" \
  "a changed script the syntax step globs DEFERs when its incoming copy fails bash -n; a deletion and a passing rewrite stay OK, and the run DEFERs instead of reading none-of-which OK"
GL_H="$(av_run "$GATE" "$GL/hk")"
ss_assert "gl-hk" "hk=$(gl_st "$GL_H" .claude/hooks/ai-dlc-glhk.sh) all=$(gl_st "$GL_H" -) $(av_has "$GL_H" - 'shell-syntax step')" "hk=DEFER all=DEFER yes" \
  "a broken hook script with no core/scripts/ change DEFERs through the changes-no-core/scripts terminal"
GL_B="$(av_run "$GATE" "$GL/body")"
ss_assert "gl-body" "good=$(gl_st "$GL_B" scripts/ai-dlc/gl-good.sh) all=$(gl_st "$GL_B" syntax-route)" "good=UNDECIDED all=none" \
  "a loop body that RUNS the path (bash \"\$f\" --check) is not a syntax route: UNDECIDED"
GL_N="$(av_run "$GATE" "$GL/noglob")"
ss_assert "gl-noglob" "lit=$(gl_st "$GL_N" gl-xbad.sh) glob=$(gl_st "$GL_N" scripts/ai-dlc/gl-xbad.sh)" "lit=UNDECIDED glob=none" \
  "a for-list with no glob item is no syntax route: the literal row alone, as before"
GL_O="$(av_run "$GATE" "$GL/own")"
ss_assert "gl-own" "own=$(gl_st "$GL_O" scripts/ai-dlc/gl-own.sh) hook=$(gl_st "$GL_O" .githooks/pre-push) all=$(gl_st "$GL_O" -)" "own=DEFER hook=OK all=DEFER" \
  "theirs' hook brings the route, so the consumer's own unchanged script it now checks DEFERs when it fails bash -n"
GL_D="$(av_run "$GATE" "$GL/drop")"
ss_assert "gl-drop" "good=$(gl_st "$GL_D" scripts/ai-dlc/gl-good.sh) route=$(gl_st "$GL_D" syntax-route) all=$(gl_st "$GL_D" -)" "good=none route=none all=OK" \
  "theirs' hook drops the route: the push asks no syntax question, so nothing defers on it"
fi
if sg lb; then
# --- A LIBRARY CHANGE BEHIND A BYTE-UNCHANGED HOOK SCRIPT (BL-1384) --------------------------------
# No script below changes in the range; only what each one runs does. One distribution, three runs:
#   lb-b    names lb_lib.py, which starts failing            lb-w    names py-exec.sh; pkg/entry.py starts failing
#   lb-ok   names lb_good.py, a harmless change              lb-near names old-lb_lib.py, which nothing changes
#   lb-x    names lb_lib.py, but its hook line holds a `$`   lb-car  names lb_car.py alone, a CARRIED file
#   lb-mix  names lb_good.py and lb_car.py: theirs' lb_car.py fails, and the consumer keeps its own
# lb-near, lb-x and lb-car keep the verdict they had, which is no row at all.
# Run 3: theirs' hook also runs lb-ask, lb-ed and lb-ok with --strict. lb-ask fails under it, and a prior self-update
# landed the one library it names; lb-ed passes under it as shipped, and the consumer's own edit of it fails.
# Run 2 is the tree a prior self-update to `mid` left: lb_lib.py and pkg/ committed at theirs' bytes under a
# stamp naming mid (landed), and lb_good.py at theirs' bytes over a HEAD that does not hold them (pre-written).
if ! grep -qx 'LIB_SEL=""' "$GATE" && ! fx_dist_layout "$DIR"; then
  echo "  SKIP  lb: $GATE predates the library route; it lands with the pull that carries this fixture"
else
LB="$(dirname "$DIST")/lb"; LBS="$LB/main/dist/core/scripts"
mkdir -p "$LBS/pkg" "$LB/main/dist/core/rules" "$LB/main/dist/core/git-hooks" "$LB/main/cons/.githooks" "$LB/main/cons/scripts" "$LB/main/cons/.claude/agents"
git -C "$LB/main/dist" init -q
lb_commit() { av_git "$1" add -A >/dev/null 2>&1; av_git "$1" commit -qm "$2" >/dev/null 2>&1; git -C "$1" rev-parse HEAD; }
lb_src() { printf '#!/usr/bin/env bash\n'; printf '. "${0%%/*}/%s"\n' "$@"; printf 'exit 0\n'; }
lb_src lb_lib.py > "$LBS/lb-b.sh"; lb_src lb_lib.py > "$LBS/lb-x.sh"; lb_src lb_good.py > "$LBS/lb-ok.sh"
lb_src old-lb_lib.py > "$LBS/lb-near.sh"; lb_src lb_car.py > "$LBS/lb-car.sh"; lb_src lb_good.py lb_car.py > "$LBS/lb-mix.sh"
printf '#!/usr/bin/env bash\n# through py-exec.sh\nfor f in "${0%%/*}"/pkg/*; do . "$f"; done\nexit 0\n' > "$LBS/lb-w.sh"
for _f in lb_lib.py lb_good.py lb_car.py old-lb_lib.py pkg/entry.py; do printf ': base\n' > "$LBS/$_f"; done
{ lb_src lb_land.py | sed '$d'; printf '[ "${1:-}" != --strict ]\n'; } > "$LBS/lb-ask.sh"; lb_src lb_good.py > "$LBS/lb-ed.sh"; printf ': base\n' > "$LBS/lb_land.py"
printf '#!/usr/bin/env bash\n' > "$LB/hook"
for _f in b w ok near car mix; do printf 'bash scripts/ai-dlc/lb-%s.sh || exit 1\n' "$_f" >> "$LB/hook"; done
printf 'bash scripts/ai-dlc/lb-x.sh "$1" || exit 1\n' >> "$LB/hook"
cp "$LB/hook" "$LB/main/dist/core/git-hooks/pre-push"; cp "$LB/hook" "$LB/main/cons/.githooks/pre-push"
printf 'lb machinery\n' > "$LB/main/dist/core/rules/lb.md"; printf '1.0.0\n' > "$LB/main/dist/VERSION"
LB_B="$(lb_commit "$LB/main/dist" base)"; printf '%s\n' "$LB_B" > "$LB/main/B"
cp -R "$LBS" "$LB/main/cons/scripts/ai-dlc"; printf 'definitions\n' > "$LB/main/cons/.claude/agents/dev.md"
printf ': the consumer edited this\n' > "$LB/main/cons/scripts/ai-dlc/lb_car.py"
for _f in lb_lib.py lb_car.py pkg/entry.py; do printf 'exit 1\n' > "$LBS/$_f"; done; printf ': reworded\n' > "$LBS/lb_good.py"; cp "$LBS/lb_good.py" "$LBS/lb_land.py"
LB_M="$(lb_commit "$LB/main/dist" mid)"
printf '1.1.0\n' > "$LB/main/dist/VERSION"; lb_commit "$LB/main/dist" theirs > "$LB/main/T"
git -C "$LB/main/cons" init -q; lb_commit "$LB/main/cons" consumer >/dev/null
mkdir -p "$LB/landed"; cp -R "$LB/main/." "$LB/landed/"
cp "$LBS/lb_lib.py" "$LB/landed/cons/scripts/ai-dlc/lb_lib.py"; cp "$LBS/pkg/entry.py" "$LB/landed/cons/scripts/ai-dlc/pkg/entry.py"
printf 'version: 1.0.0\ncommit: %s\nskill_version: 1.0.1\nskill_commit: %s\n' "$LB_B" "$LB_M" > "$LB/landed/cons/.claude/.ai-dlc-version"
lb_commit "$LB/landed/cons" prior-self-update >/dev/null
cp "$LBS/lb_good.py" "$LB/landed/cons/scripts/ai-dlc/lb_good.py"
lb_st() { printf '%s\n' "$1" | awk -F'\t' -v s="$2" '$2 == s {r = $1; sub(/^SELF-UPDATE-/, "", r); print r; f = 1; exit} END {if (!f) print "none"}'; }
LB_O="$(av_run "$GATE" "$LB/main")"
ss_assert "lb-names" "b=$(lb_st "$LB_O" lb-b.sh) ok=$(lb_st "$LB_O" lb-ok.sh) near=$(lb_st "$LB_O" lb-near.sh) all=$(lb_st "$LB_O" -) $(av_has "$LB_O" lb-b.sh 'changes core/scripts/lb_lib.py behind it[)] 1$|changes core/scripts/lb_lib.py behind it[)] 1[)]')" \
  "b=DEFER ok=OK near=none all=DEFER yes" \
  "an unchanged hook script whose named library starts failing DEFERs and the row names the library; a harmless library change reads OK; a script naming only a longer name keeps no row"
ss_assert "lb-pkg" "w=$(lb_st "$LB_O" lb-w.sh) $(av_has "$LB_O" lb-w.sh 'core/scripts/pkg/entry.py')" "w=DEFER yes" \
  "a change to a file in a directory of core/scripts/ alone reaches the unchanged wrapper that names py-exec.sh"
ss_assert "lb-reach" "b=$(lb_st "$LB_O" lb-b.sh) x=$(lb_st "$LB_O" lb-x.sh)" "b=DEFER x=none" "of two scripts naming one library, the script whose hook line cannot be resolved keeps the verdict its own blob gives it"
ss_assert "lb-carried" "carry=$(lb_st "$LB_O" core/scripts/lb_car.py) car=$(lb_st "$LB_O" lb-car.sh) mix=$(lb_st "$LB_O" lb-mix.sh)" "carry=CARRY car=none mix=OK" \
  "a carried library selects nothing, and a script selected by another library runs beside the consumer's copy of it"
LB_O2="$(av_run "$GATE" "$LB/landed")"
ss_assert "lb-landed" "b=$(lb_st "$LB_O2" lb-b.sh) w=$(lb_st "$LB_O2" lb-w.sh) $(av_has "$LB_O2" lb-b.sh '^landed by the prior self-update')$(av_has "$LB_O2" lb-w.sh '^landed by the prior self-update')" "b=OK w=OK yesyes" \
  "a library a prior self-update landed and committed leaves this cycle nothing to write behind the script"
ss_assert "lb-prewritten" "ok=$(lb_st "$LB_O2" lb-ok.sh) mix=$(lb_st "$LB_O2" lb-mix.sh) $(av_has "$LB_O2" lb-ok.sh 'ALREADY at theirs')" "ok=UNDECIDED mix=UNDECIDED yes" \
  "a library already at theirs and not committed is this cycle's own write: the differential would compare a program with itself"
mkdir -p "$LB/asks"; cp -R "$LB/main/." "$LB/asks/"
for _f in ask ed ok; do printf 'bash scripts/ai-dlc/lb-%s.sh --strict || exit 1\n' "$_f"; done >> "$LB/asks/dist/core/git-hooks/pre-push"
printf '1.2.0\n' > "$LB/asks/dist/VERSION"; lb_commit "$LB/asks/dist" asks > "$LB/asks/T"
cp "$LBS/lb_land.py" "$LB/asks/cons/scripts/ai-dlc/lb_land.py"; cp "$LBS/lb-ask.sh" "$LB/asks/cons/scripts/ai-dlc/lb-ed.sh"
cp "$LB/landed/cons/.claude/.ai-dlc-version" "$LB/asks/cons/.claude/.ai-dlc-version"; lb_commit "$LB/asks/cons" prior-self-update >/dev/null
LB_O3="$(av_run "$GATE" "$LB/asks")"
ss_assert "lb-asks-landed" "ask=$(lb_st "$LB_O3" lb-ask.sh) ok=$(lb_st "$LB_O3" lb-ok.sh)" "ask=DEFER ok=OK" \
  "a script whose library a prior self-update landed is still asked the question theirs' hook adds, and DEFERs when it fails it"
ss_assert "lb-asks-edited" "ed=$(lb_st "$LB_O3" lb-ed.sh) $(av_has "$LB_O3" lb-ed.sh 'changes core/scripts/lb_good.py behind it')" "ed=DEFER yes" \
  "the incoming side of an unchanged script is the consumer's own copy, so its local edit that fails the added question DEFERs"
fi
fi

echo "$NAME: shard $GROUP ran $((oks + fails)) assertions"
echo
report_end "$NAME"
