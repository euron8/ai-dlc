#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# dispatch-story-probe -- dispatch-story.sh runs the declared admission probe on a sprint's FIRST dispatch, before anything
# is created, and runs nothing when no probe is declared.
#
# THE SUBJECT. With AI_DLC_SUITE_ADMISSION_PROBE non-empty, dispatch-story.sh asks `merge-review-shards.sh
# --sprint-dispatched <N>` whether any `s<N>-*` lead record carries a `dispatch:` key; on "none" it runs
# `suite-admission.sh --probe-only`, and the probe's exit 3 refuses the dispatch (exit 3) with no worktree, no record.
#
# ARMS (each world is a fresh repository one level below the fixture's mktemp root, so the story worktree lands inside it;
# the probe is a command that appends one line to a counter file and exits with a fixed rc):
#   d1  probe rc 3, first story of sprint 7 -> exit 3, a REFUSED: line on stderr, no worktree, no record, counter 1
#   d2  probe rc 0, first story -> record and worktree exist, exit not 3, counter 1
#   d3  the second story of that world's sprint, its record present -> counter still 1, the second record written
#   d4  probe unset -> no counter file, no probe text on stderr, stdout and stderr equal to a probe-declared-EMPTY run
#   d5  a sprint-7 record holding only partition-, qa-era and run keys, no dispatch: -> the probe still runs (rc 3, counter 1)
#   d6  a worktree already standing for the first story, probe rc 3 -> exit 3, never the existing-worktree remedy
# story-transition.sh runs in a world with no snapshot, so a dispatch that gets past the probe ends exit 2 there; that
# result is never judged, only the record, the worktree and the counter.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
[ "$#" -eq 0 ] || { echo "dispatch-story-probe: usage: run.sh" >&2; exit 2; }

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }

DS=""
for d in "$ROOT/core/scripts" "$ROOT/scripts/ai-dlc"; do
  if [ -f "$d/dispatch-story.sh" ] && [ -f "$d/merge-review-shards.sh" ] && [ -f "$d/story-transition.sh" ] && [ -f "$d/suite-admission.sh" ]; then
    DS="$d/dispatch-story.sh"; break
  fi
done
if [ -z "$DS" ] || ! grep -qF 'AI_DLC_SUITE_ADMISSION_PROBE' "$DS" || ! grep -qF -- '--sprint-dispatched' "${DS%/*}/merge-review-shards.sh"; then
  echo "SKIP: dispatch-story.sh with the admission probe step and merge-review-shards.sh --sprint-dispatched are not both present"
  fx_skip_exit "$HERE"
fi
echo "HERMETIC-CONSUMED $DS"
# IN PROCESS (BL-878). A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT: a dispatch-story.sh with neither its `dss_main() {` line nor
# the column-0 source guard predates the wrap and reads SKIP through fx_skip_exit; exactly one half FAILs; an unreadable one
# is FIXTURE ERROR.
grep -q '^dss_main() {$' "$DS"; _wd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$DS"; _wg=$?
if [ "$_wd" -gt 1 ] || [ "$_wg" -gt 1 ]; then
  echo "FIXTURE ERROR: cannot read $DS (grep exit $_wd/$_wg), so the in-process wrap cannot be judged; nothing was asserted" >&2; exit 2
fi
case "$_wd$_wg" in
  00) ;;
  11) echo "SKIP: subject predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  01) echo "  FAIL $DS defines \`dss_main() {\` but carries no column-0 source guard -- a respelled subject"; echo "dispatch-story-probe: FAIL (1 assertion(s))"; exit 1 ;;
  *) echo "  FAIL $DS carries the column-0 source guard but no \`dss_main() {\` line -- a respelled subject this fixture cannot drive"; echo "dispatch-story-probe: FAIL (1 assertion(s))"; exit 1 ;;
esac
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
inproc_load "$DS" || { echo "FIXTURE BROKEN: sourcing $DS defined nothing" >&2; exit 2; }

WORK="$(mktemp -d "${TMPDIR:-/tmp}/dispatch-story-probe.XXXXXX")" || exit 2
trap 'rm -rf "$WORK"' EXIT
# gh is a PATH stub started by bash (a /bin/sh stub reads no BASH_ENV, so the start counter cannot see it; validate-fixture-hygiene H3)
mkdir -p "$WORK/bin" && printf '#!/bin/bash\nexit 0\n' > "$WORK/bin/gh" && chmod +x "$WORK/bin/gh" || exit 2

# mkworld <id> -> $WLD (the world dir), $REPO (the repository inside it), $CTR (the probe's counter file)
mkworld() {
  WLD="$WORK/$1"; REPO="$WLD/repo"; CTR="$WLD/probe-count"
  mkdir -p "$WLD" && world_repo "$REPO" || { echo "FIXTURE ERROR: cannot build world $1" >&2; exit 2; }
}
# drive <cell id> <story name> <probe command or UNSET> [cli] -> RC, OUT, ERR; runs in $REPO. dispatch-story.sh runs IN PROCESS
# (dss_main through inproc_run; its exit ends only that pass's subshell); with `cli` it is started as FXCELL=<cell id> bash.
# Its siblings (merge-review-shards.sh, suite-admission.sh, story-transition.sh) stay programs it starts itself.
drive() {
  local cell="$1" name="$2" probe="$3" mode="${4:-ip}" base
  base="$(world_git -C "$REPO" rev-parse HEAD)"
  OUT="$WLD/$cell.out"; ERR="$WLD/$cell.err"
  (
    cd "$REPO" && export FX_CTR="$CTR" AI_DLC_PROJECT_ROOT="$REPO" AI_DLC_STATE_DIR="$WLD/state" AI_DLC_SUITE_ADMISSION_DIR="$WLD/adm" PATH="$WORK/bin:$PATH"
    [ "$probe" = UNSET ] || export AI_DLC_SUITE_ADMISSION_PROBE="$probe"
    if [ "$mode" = cli ]; then FXCELL="$cell" bash "$DS" "$name" "$base"; else inproc_run "$DS" dss_main "$name" "$base"; fi
  ) > "$OUT" 2> "$ERR" < /dev/null
  RC=$?
  echo "$RC" > "$WLD/$cell.rc"
}
norm() { sed -E 's#[^ ]*/dispatch-story-probe\.[A-Za-z0-9]+/[A-Za-z0-9]+/#W/#g; s#[0-9a-f]{40}#SHA#g' "$1"; }
# cli_cmp <label> <cell> <ip world dir> <cli world dir>: the program and dss_main agree on stdout, stderr and exit
cli_cmp() {
  local l="$1" c="$2" a="$3" b="$4"
  norm "$a/$c.out" > "$a/$c.nout"; norm "$b/$c.out" > "$b/$c.nout"; norm "$a/$c.err" > "$a/$c.nerr"; norm "$b/$c.err" > "$b/$c.nerr"
  [ -s "$a/$c.nout" ] || [ -s "$a/$c.nerr" ] || { bad "$l: the in-process run printed nothing to compare"; return 0; }
  if cmp -s "$a/$c.nout" "$b/$c.nout" && cmp -s "$a/$c.nerr" "$b/$c.nerr" && [ "$(cat "$a/$c.rc")" = "$(cat "$b/$c.rc")" ]; then
    ok "$l: the program and dss_main agree byte for byte (stdout, stderr, exit $(cat "$b/$c.rc"))"
  else
    bad "$l: the program and dss_main differ (rc ip=$(cat "$a/$c.rc") cli=$(cat "$b/$c.rc"); stderr cli '$(head -c 200 "$b/$c.nerr")')"
  fi
}
count() { if [ -f "$CTR" ]; then wc -l < "$CTR" | tr -d ' '; else echo absent; fi; }
rec_dir() { printf '%s/ai-dlc/stories' "$(cd "$REPO" && cd "$(world_git rev-parse --git-common-dir)" && pwd -P)"; }
rec_has() { [ -f "$(rec_dir)/$1" ] && grep -q '^dispatch: ' "$(rec_dir)/$1"; }

P3='echo x >> "$FX_CTR"; exit 3'
P0='echo x >> "$FX_CTR"; exit 0'

# d1
mkworld d1
drive ds-rc3 s7-1 "$P3"
[ "$RC" = 3 ] && ok "d1: probe rc 3 refuses the first dispatch with exit 3" || bad "d1: exit $RC, wanted 3"
grep -q '^REFUSED: ' "$ERR" && ok "d1: stderr carries a REFUSED: line" || bad "d1: no REFUSED: line on stderr"
[ ! -s "$OUT" ] && ok "d1: stdout is empty (no brief)" || bad "d1: stdout is not empty"
[ ! -e "${REPO}-s7-story-1" ] && ok "d1: no worktree was created" || bad "d1: the worktree exists"
[ ! -e "$(rec_dir)/s7-1" ] && ok "d1: no lead record was written" || bad "d1: a lead record exists"
[ "$(count)" = 1 ] && ok "d1: the probe ran once" || bad "d1: probe count $(count), wanted 1"
mkworld d1c
drive ds-rc3 s7-1 "$P3" cli
cli_cmp "d1 cli-ds-rc3 (probe refusal, exit 3)" ds-rc3 "$WORK/d1" "$WORK/d1c"
[ "$RC" = 3 ] && [ ! -e "${REPO}-s7-story-1" ] && [ ! -e "$(rec_dir)/s7-1" ] && [ "$(count)" = 1 ] && ok "d1 cli-ds-rc3: the program created nothing and probed once" || bad "d1 cli-ds-rc3: exit $RC, count $(count)"

# d2, d3
mkworld d2
drive ds-rc0 s7-1 "$P0"
[ "$RC" != 3 ] && ok "d2: probe rc 0 does not refuse (exit $RC)" || bad "d2: exit 3 on an admitting probe"
rec_has s7-1 && ok "d2: the dispatch record exists" || bad "d2: no dispatch: record for s7-1"
[ -d "${REPO}-s7-story-1" ] && ok "d2: the worktree exists" || bad "d2: no worktree"
[ "$(count)" = 1 ] && ok "d2: the probe ran once" || bad "d2: probe count $(count), wanted 1"
d2w="$WLD"; d2r="$REPO"
mkworld d2c
drive ds-rc0 s7-1 "$P0" cli
cli_cmp "d2 cli-ds-rc0 (admitted, dispatch to the transition, exit 2)" ds-rc0 "$d2w" "$WLD"
rec_has s7-1 && [ -d "${REPO}-s7-story-1" ] && [ "$(count)" = 1 ] && ok "d2 cli-ds-rc0: the program recorded the dispatch and made the worktree" || bad "d2 cli-ds-rc0: no record or worktree"
WLD="$d2w"; REPO="$d2r"; CTR="$WLD/probe-count"
drive ds-second s7-2 "$P0"
rec_has s7-2 && ok "d3: the second story is recorded" || bad "d3: no dispatch: record for s7-2"
[ "$(count)" = 1 ] && ok "d3: the second dispatch of the sprint did not probe" || bad "d3: probe count $(count), wanted 1"

# d4
mkworld d4
drive ds-unset s7-1 UNSET
u_rc="$RC"; u_out="$WLD/u.out"; u_err="$WLD/u.err"; cp "$OUT" "$u_out"; cp "$ERR" "$u_err"
[ "$(count)" = absent ] && ok "d4: unset probe, no counter file" || bad "d4: a counter file exists"
mkworld d4e
drive ds-empty s7-1 ""
# the world's own path and the root commit's sha are the only text that differs between the two worlds; name both
norm "$OUT" > "$WLD/e.norm"; norm "$u_out" > "$WLD/u.norm"
[ -s "$WLD/u.norm" ] && ok "d4: the unset run printed its RECORDED line (the compare has content)" || bad "d4: the unset run printed nothing to compare"
cmp -s "$WLD/u.norm" "$WLD/e.norm" && ok "d4: stdout equals the probe-declared-empty run" || bad "d4: stdout differs from the empty-probe run: $(head -c 300 "$WLD/u.norm") VS $(head -c 300 "$WLD/e.norm")"
[ "$u_rc" = "$RC" ] && ok "d4: exit equals the empty-probe run ($RC)" || bad "d4: exit $u_rc vs $RC"
if grep -qE 'REFUSED:|SUITE-ADMISSION|PROBE-ERROR' "$u_err"; then bad "d4: stderr names the probe"; else ok "d4: stderr names no probe"; fi
[ "$(count)" = absent ] && ok "d4: the empty probe left no counter file" || bad "d4: a counter file exists for the empty probe"

# d5
mkworld d5
mkdir -p "$(rec_dir)" && printf 'partition-base.1: abc\npartition-sha.1: def\nqa-era.1: x\nrun-era.1: y\nrun.k.result: z\n' > "$(rec_dir)/s7-9" || exit 2
drive ds-partition s7-1 "$P3"
[ "$RC" = 3 ] && [ "$(count)" = 1 ] && ok "d5: a record with no dispatch: key still probes (exit 3, counter 1)" || bad "d5: exit $RC, counter $(count)"

# d6
mkworld d6
mkdir -p "${REPO}-s7-story-1"
drive ds-stale-wt s7-1 "$P3"
[ "$RC" = 3 ] && ok "d6: a standing worktree on the first story gives exit 3" || bad "d6: exit $RC, wanted 3"
if grep -q 'exists; a rework' "$ERR"; then bad "d6: the existing-worktree remedy was printed"; else ok "d6: no existing-worktree remedy"; fi
[ "$(count)" = 1 ] && ok "d6: the probe ran once" || bad "d6: probe count $(count), wanted 1"

report_end dispatch-story-probe
