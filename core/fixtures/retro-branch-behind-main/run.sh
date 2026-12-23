#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# retro-branch-behind-main — a retro branch cut from a leftover feature ref is BEHIND the
# merged trunk, and validate-mandatory-rules.sh Check 7 is what says so before the PR does.
#
# THE DEFECT THIS EXISTS TO CATCH. `retro.md` Step 1 cuts the retro branch from `main` after a
# fast-forward to `origin/main`. A squash merge never fast-forwards the sprint's feature branch,
# so that ref survives the merge pointing at a commit the squash is NOT descended from. A retro
# branch cut from it lacks the squash commit as an ancestor, its PR re-includes the entire sprint
# diff against a main that already carries it, GitHub reports CONFLICTING at Step 7a, and the
# recovery is a hand merge of every file both sides touched. Check 7's predicate is
# `git rev-list --count HEAD..origin/main` == 0 — the same test `sprint-review.md` §0 runs.
#
# AND THE PREDICATE IS ONLY AS FRESH AS THE REF IT READS. The squash's branch point is an
# ancestor of the stranded feature ref by construction, so a STALE local `origin/main` scores the
# exact defect world as behind 0 — the check reports PASS on the tree it exists to catch. Check 7
# therefore refreshes the ref itself when a remote named `origin` exists, and every CHECK 7 line
# states which of the three refresh states it ran under. Worlds G and H below are that half:
# G is a clone whose remote main gained the squash AFTER the clone, and H is the same clone with
# its origin URL pointed nowhere. Worlds A through F have no remote at all and must attempt no
# fetch, which assertion 4 pins by exact text.
#
# WHY EVERY ARM IS PRESENCE-SHAPED. Each token demands a VERDICT WORD parsed out of a
# `  CHECK 7: ` line, so a subject that emits nothing scores `NONE` and fails every arm by
# construction; silence cannot pass anywhere in this file. The ship battery
# asserts the eight baseline rows are THERE, not merely that nothing went wrong.
#
# WHY THE TOKEN PARSES RATHER THAN STRING-MATCHES. Pinning full prose in every arm makes a wording
# change read as many regressions. The token carries the six facts that ARE the check — verdict, behind
# count, refresh state, whether the remedy was printed, the summary sentence's class, and the
# exit code — and assertion 4 pins the exact wording ONCE, in the three refresh states, against
# the shipping validator.
#
# WHY THE EIGHT WORLDS ARE EIGHT REPOSITORIES. Check 7 reads refs, so the input IS the commit
# graph. Every world is its own git tree on disk with its own refs; no helper carries a ref out
# of the world that produced it, because refs set globally by one build are what drives world A
# with world B's refs and reads as a withheld verdict rather than as an error.
#
# WHY ARM C IS NOT DECORATION. The failure message NAMES `git merge origin/main` as the remedy.
# An arm that only proves the check fires has not established that the remedy it prints clears
# it, and arm C is also the only arm that separates "is origin/main contained in HEAD NOW" from
# "was it contained when the branch was CUT" — a merge moves the first and never the second.
#
# WHY ARM F EXISTS BESIDE ARM E. Arm E is a retro branch AHEAD of origin/main and behind by
# none: it proves the predicate is behind-count and not divergence. Arm F is the only world
# where the LOCAL `main` ref and `origin/main` disagree, and it is the only arm that can tell
# Check 7 from a Check 7 that reads local `main`.
# Without F that substitution is invisible, because in every other world the two refs are equal.
#
# ARM G IS THE ONLY ARM WHOSE PRE-STATE IS A LIE, and it is reset before every battery. Its
# clone starts behind 0 against a stale ref and behind 3 against the real remote; a battery that
# inherited the previous battery's refreshed ref would score the refresh as exercised when it did not run,
# so the token refuses the arm outright if the pre-state is not stale when it runs.
#
# CHECKS 1, 2 AND 4 ARE DRIVEN THROUGH STUBBED SIBLINGS. This fixture's subject is Check 7, and
# the sibling contract those three checks publish is an exit code; stubbing them keeps the run's
# verdict a statement about branch freshness rather than about a delegated validator. The stubs
# are proven live by the ship battery, which reproduces all eight arms from its own toolchain dir.
#
# THE VALIDATOR IS ASKED IN PROCESS, once per world (BL-878). Worlds A (exit 0) and B (exit 1) are also asked of the
# program, and assertion 5 compares stdout, stderr and exit byte for byte.
set -uo pipefail

DIR="$(cd "$(dirname "$0")" && pwd)"

# ROOT BY WALKING UP FOR THE SUBJECT, never by counting `..` hops, and BOTH LAYOUTS NAMED
# (I33/I33c). Upstream this fixture sits at core/fixtures/<name>/ with the toolchain at
# core/scripts/ and the schemas at core/schemas/; a consumer has tests/fixtures/<name>/,
# scripts/ai-dlc/ and .claude/schemas/ — install.sh splits what shares a parent here, so no
# single relative shape reaches both. `VERSION` is deliberately NOT the marker: install.sh
# stamps a consumer with `.claude/.ai-dlc-version` and ships no `VERSION` file, so keying on it
# would make this shipping fixture exit 2 on every consumer it reaches.
ROOT=""; TOOLS=""; SCHEMAS=""; LAYOUT=""
_d="$DIR"
while : ; do
  _p="$(cd "$_d/.." 2>/dev/null && pwd)" || break
  [ -n "$_p" ] && [ "$_p" != "$_d" ] || break
  _d="$_p"
  if   [ -f "$_d/core/scripts/validate-mandatory-rules.sh" ]; then
    ROOT="$_d"; TOOLS="$_d/core/scripts"; SCHEMAS="$_d/core/schemas"; LAYOUT=distribution; break
  elif [ -f "$_d/scripts/ai-dlc/validate-mandatory-rules.sh" ]; then
    ROOT="$_d"; TOOLS="$_d/scripts/ai-dlc"; SCHEMAS="$_d/.claude/schemas"; LAYOUT=consumer; break
  fi
  [ "$_d" = "/" ] && break
done
if [ -z "$ROOT" ]; then
  echo "FIXTURE ERROR: validate-mandatory-rules.sh not found in either layout above $DIR" >&2
  exit 2
fi
# retro.md Step 1 is the second subject (Part 2 below), its 7a-post step 1 the third (Part 3) and
# its 7a the fourth (Part 4). Same two layouts, same root.
#
# A CONSUMER WHOSE INSTALLED retro.md PREDATES THE gh FALLBACK, THE LAND BLOCK AND THE 7a BLOCK.
# This fixture ships (no .dist-only) and retro.md is rulebook, which reaches a consumer only when
# its reconcile PR merges, so the fixture can arrive a pull AHEAD of its subject, and any non-zero
# exit is a red consumer push. So an ABSENT subject is PENDING, never a failure and never a pass:
# each part whose subject is absent prints one `  PENDING  ` row naming it, skips (and counts) the
# arms that need it, and every other arm still asserts — before the fallback arrives, the six
# carry worlds whose verdict it did not change keep asserting.
# ABSENT is keyed only on the subject's own markers counting 0 (see PENDING above part 2); a
# PRESENT subject that is broken is RED. The final line names the PENDING count.
# PENDING is a CONSUMER-layout verdict only: in the distribution an absent subject is RED.
RETRO=""
for _r in "$ROOT/core/skills/ai-dlc/steps/retro.md" "$ROOT/.claude/skills/ai-dlc/steps/retro.md"; do
  [ -f "$_r" ] && { RETRO="$_r"; break; }
done
if [ -z "$RETRO" ]; then
  echo "FIXTURE ERROR: steps/retro.md not found under $ROOT in either layout — an absent subject is not a passing one" >&2
  exit 2
fi
# The subjects of parts 2-4 and both receipts are the programs retro.md calls: retro-open.sh (Step 1)
# and retro-close.sh (7a merge, 7a-post land). Same two layouts as the toolchain; an absent program is
# /dev/null, so every marker counts 0 and the subject is PENDING on a consumer, RED in the distribution.
RETRO_OPEN="$TOOLS/retro-open.sh"; RETRO_CLOSE="$TOOLS/retro-close.sh"
[ -f "$RETRO_OPEN" ] || RETRO_OPEN=/dev/null
[ -f "$RETRO_CLOSE" ] || RETRO_CLOSE=/dev/null
export RETRO_OPEN RETRO_CLOSE
DVSTEP="$(dirname "$RETRO")/deploy-validate.md"
[ -f "$DVSTEP" ] || { echo "FIXTURE ERROR: steps/deploy-validate.md not found beside $RETRO" >&2; exit 2; }

VMR="$TOOLS/validate-mandatory-rules.sh"
VAA="$TOOLS/validate-audit-anchors.sh"
SS="$TOOLS/sprint-status.sh"
ANCHOR_SCHEMA="$SCHEMAS/audit-anchors.json"
STATUS_SCHEMA="$SCHEMAS/sprint-status.json"
for f in "$VMR" "$VAA" "$SS" "$ANCHOR_SCHEMA" "$STATUS_SCHEMA"; do
  [ -f "$f" ] || { echo "FIXTURE ERROR: required file not found: $f" >&2; exit 2; }
done
echo "HERMETIC-CONSUMED core/scripts/validate-mandatory-rules.sh"
echo "HERMETIC-CONSUMED core/skills/ai-dlc/steps/retro.md"
[ "$RETRO_OPEN" = /dev/null ] || echo "HERMETIC-CONSUMED core/scripts/retro-open.sh"
[ "$RETRO_CLOSE" = /dev/null ] || echo "HERMETIC-CONSUMED core/scripts/retro-close.sh"
command -v git >/dev/null 2>&1 || { echo "FIXTURE ERROR: git not on PATH" >&2; exit 2; }
# Hermeticity (I10/I87): a fixture that inherits the operator's AI_DLC_* tunables tests the
# CONFIG, not the code.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

WORK="$(mktemp -d)" || { echo "FIXTURE ERROR: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd)"
trap 'rm -rf "$WORK"' EXIT

# shellcheck source=/dev/null
. "$DIR/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$DIR/../lib/layout.sh" || { echo "FIXTURE ERROR: lib/layout.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$DIR/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }

# THE ENGINE COPY. Parts 2-5 start or load the retro programs from copies at $T5 = $WORK/eng/core/scripts, a
# directory with no root marker above it that ends in the subjects' own repo path, so the path rows see a start, and
# retro-close.sh's siblings (part 5's finish) resolve beside the copy, never in this tree. Both programs are LOADABLE:
# parts 3, 4 and 5 ask retro-close.sh (rc_main) in process through one inproc_load of the copy here, and part 2 asks
# retro-open.sh (rop_main) by path with INPROC_LOADED empty, so each run sources that copy alone. Each program keeps one
# CLI start per distinct exit as a cli cell compared byte for byte (stdout, stderr, exit) with its in-process twin.
T5="$WORK/eng/core/scripts"; mkdir -p "$T5" || { echo "FIXTURE ERROR: mkdir $T5 failed" >&2; exit 2; }
for _s in retro-open.sh retro-close.sh snapshot-update.sh rotate-gate-adjudication.sh validate-artifact-budget.sh validate-snapshot-conservation.sh validate-held-stories.sh; do
  [ ! -f "$TOOLS/$_s" ] || cp "$TOOLS/$_s" "$T5/$_s" || { echo "FIXTURE ERROR: could not copy $_s to the engine copy" >&2; exit 2; }
done
# THE PRE-WRAP GATE. A consumer whose installed retro-close.sh, retro-open.sh or validate-mandatory-rules.sh predates the
# in-process wrap carries neither half of it (`rc_main() {`, `rop_main() {` or `vmr_main() {`, the column-0 source guard)
# and SKIPs; exactly one half, in any of the three, is a respelled subject this fixture cannot drive, and FAILs, also
# beside a program that predates the wrap. An absent retro program (/dev/null) is the PENDING path below, never this gate.
rc_halves() { # rc_halves <file> <entry> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_rh=11; _oh=11; _vh=""
[ "$RETRO_CLOSE" = /dev/null ] || _rh="$(rc_halves "$RETRO_CLOSE" rc_main)" || exit 2
[ "$RETRO_OPEN" = /dev/null ] || _oh="$(rc_halves "$RETRO_OPEN" rop_main)" || exit 2
_vh="$(rc_halves "$VMR" vmr_main)" || exit 2
case "$_rh/$_oh/$_vh" in
  11/11/11) : ;;
  *01*|*10*)
    bad "$RETRO_CLOSE (rc_main: $_rh), $RETRO_OPEN (rop_main: $_oh) or $VMR (vmr_main: $_vh) carries one half of the in-process wrap (entry line, column-0 source guard) -- a respelled subject this fixture cannot drive"
    report_end retro-branch-behind-main ;;
  *) echo "SKIP: retro-branch-behind-main: $RETRO_CLOSE (rc_main: $_rh), $RETRO_OPEN (rop_main: $_oh) or $VMR (vmr_main: $_vh) predates the in-process wrap"; fx_skip_exit "$DIR" ;;
esac
if [ "$RETRO_CLOSE" != /dev/null ]; then
  inproc_load "$T5/retro-close.sh" || { echo "FIXTURE ERROR: inproc_load of the engine copy $T5/retro-close.sh failed" >&2; exit 2; }
fi
# twin_cmp <cli prefix> <in-process prefix> -> `same` when <p>.o, <p>.e and <p>.rc are byte-identical on both sides and
# the in-process side printed something; else what differs.
twin_cmp() {
  local k r=""
  for k in o e rc; do cmp -s "$1.$k" "$2.$k" || r="$r ${k}differs"; done
  [ -s "$2.o" ] || [ -s "$2.e" ] || r="$r empty"
  [ -n "$r" ] || r=same
  printf '%s' "${r# }"
}

echo "retro-branch-behind-main:"
echo "MODE: PUSH"

# ============================================================================
# THE BASE REPOSITORY. One commit graph, shaped so the squash-merge defect is expressible:
#
#   C1 ── C2 ── S ── T1 ── T2      main, and refs/remotes/origin/main
#          \
#           F1                     ai-dlc/sprint-900, the leftover feature ref
#
# S is `git merge --squash ai-dlc/sprint-900` committed onto main: it carries F1's tree change
# and NOT F1 as a parent, which is the whole reason the feature ref is stranded. T1 and T2 are
# ordinary trunk commits landed after the squash, so the behind-count from F1 is three rather
# than one — a count of one cannot tell "names the number" from "prints a constant".
#
# C2 is also the STALE point worlds G and H clone at: it is an ancestor of F1, so a clone whose
# origin/main sits there scores the defect world as behind 0 until the ref is refreshed.
#
# `schemas/` sits beside every toolchain dir because validate-audit-anchors.sh and Check 6 both
# resolve their schema at $SCRIPT_DIR/../schemas, the relative shape both shipped layouts have.
# ============================================================================
mkdir -p "$WORK/core/schemas"
cp "$ANCHOR_SCHEMA" "$WORK/core/schemas/audit-anchors.json"
cp "$STATUS_SCHEMA" "$WORK/core/schemas/sprint-status.json"

B="$WORK/base"
mkdir -p "$B/_bmad-output/implementation-artifacts"
export AI_DLC_SPRINT_STATUS_SCHEMA="$STATUS_SCHEMA"
bash "$SS" roll  --sprint 900 --intensity full --root "$B" >/dev/null 2>&1
bash "$SS" close --evidence "fixture: PR merged, deploy green, smoke pass" --root "$B" >/dev/null 2>&1
[ -f "$B/_bmad-output/implementation-artifacts/sprint-status.yaml" ] \
  || { echo "FIXTURE ERROR: sprint-status.sh did not write the envelope Check 3 reads" >&2; exit 2; }
unset AI_DLC_SPRINT_STATUS_SCHEMA

git -c init.defaultBranch=main init -q "$B" 2>/dev/null \
  || { echo "FIXTURE ERROR: git init failed" >&2; exit 2; }
g() { git -C "$B" "$@"; }
g config user.email f@example.com
g config user.name Fixture
g config commit.gpgsign false

# C1 — the prior sprint boundary. The story corpus Check 6 reads lands here, so every world
# below carries it whichever ref its HEAD was cut from.
mkdir -p "$B/_bmad-output/planning-artifacts/s900/stories"
printf '# Story 900-1\n\n## Dev Agent Record\n\ndev (delegated) implemented this.\n' \
  > "$B/_bmad-output/planning-artifacts/s900/stories/story-1-fixture.md"
g add -A && g commit -q -m "prior sprint boundary"
PRIOR_SHA="$(g rev-parse HEAD)"

# C2 — trunk work the feature branch is cut from, and the stale clone point.
mkdir -p "$B/trunk"; echo "c2" > "$B/trunk/a.txt"
g add -A && g commit -q -m "trunk work"
C2="$(g rev-parse HEAD)"

# F1 — the sprint's web/** change on its own branch. Check 5 needs it in PRIOR_SHA..HEAD.
g checkout -q -b ai-dlc/sprint-900
mkdir -p "$B/web/src"; echo "console.log('ui')" > "$B/web/src/app.js"
g add -A && g commit -q -m "Sprint 900 web change"
F1="$(g rev-parse HEAD)"

# S — the SQUASH merge onto main. Same tree change, no F1 parent.
g checkout -q main
g merge --squash ai-dlc/sprint-900 >/dev/null 2>&1
g commit -q -m "Sprint 900 (squashed)"
S="$(g rev-parse HEAD)"
# T1, T2 — trunk after the squash.
echo "t1" > "$B/trunk/b.txt"; g add -A && g commit -q -m "trunk after squash 1"
T1="$(g rev-parse HEAD)"
echo "t2" > "$B/trunk/c.txt"; g add -A && g commit -q -m "trunk after squash 2"
T2="$(g rev-parse HEAD)"
g update-ref refs/remotes/origin/main "$T2"

# THE BEHIND COUNT IS DERIVED FROM THE GRAPH, NOT WRITTEN DOWN. It is the number of commits
# origin/main has that the stranded feature ref lacks — S, T1 and T2 — and the arms below build
# their expected token from it. The control refuses a seed that stopped expressing the defect:
# if S ever became an ancestor of F1 (a real merge instead of a squash), or a trunk commit
# stopped landing, the count moves and every arm's expected token would silently follow a graph
# that no longer carries the defect.
BEHIND="$(g rev-list --count "${F1}..${T2}")"
_bset="$(g rev-list "${F1}..${T2}" | sort)"
_want="$(printf '%s\n%s\n%s\n' "$S" "$T1" "$T2" | sort)"
if [ "$BEHIND" != "3" ] || [ "$_bset" != "$_want" ]; then
  echo "FIXTURE ERROR: the seeded graph does not express the defect — ${F1}..${T2} is ${BEHIND} commit(s), expected exactly 3 (S, T1, T2)." >&2
  exit 2
fi
g merge-base --is-ancestor "$F1" "$T2" \
  && { echo "FIXTURE ERROR: the feature ref IS an ancestor of the trunk tip, so the squash was a fast-forward and this seed cannot express the defect." >&2; exit 2; }
g merge-base --is-ancestor "$C2" "$F1" \
  || { echo "FIXTURE ERROR: the stale clone point is not an ancestor of the feature ref, so worlds G and H would not start behind 0 and the fetch would change nothing." >&2; exit 2; }

# ============================================================================
# THE EIGHT WORLDS. A through F are full copies of the base repository and have NO remote, so
# Check 7 must attempt no fetch in any of them. G and H are real clones over `file://`.
# ============================================================================
world() { # world <name> <source-tree> -> path
  local w="$WORK/w-$1"
  cp -R "$2" "$w" || { echo "FIXTURE ERROR: could not build world $1" >&2; exit 2; }
  printf '%s' "$w"
}
artifacts() { # artifacts <world> — the untracked retro evidence checks 2, 4, 5 and 8 read.
  printf '## Gate Log: Sprint 900\n\n| Gate | Result | Notes |\n|------|--------|-------|\n| Deploy Status Report | PASS | USER-CONFIRMED visual verification captured |\n' \
    > "$1/_bmad-output/implementation-artifacts/gate-log.md"
  printf -- '- sprint: 899\n  sha: %s\n- sprint: 900\n  sha: <PENDING-S900-RETRO>\n' "$PRIOR_SHA" \
    > "$1/_bmad-output/audit-anchors.md"
  printf '# Validation Cycle Log\n\n- sprint 900: three cycles\n' \
    > "$1/_bmad-output/validation-cycle-log.md"
  # Check 8 reads the snapshot's pipeline position. Seeded at `retro.md` — the value
  # deploy-validate.md's routing write leaves — so Check 8 runs its live PASS path in every
  # world and this fixture's verdicts stay statements about Check 7. Without it every world
  # would carry a Check 8 SKIP and the summary class would report a floor, which is a different
  # fixture's subject arriving in all eight of this one's tokens.
  printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step_file: retro.md\n- last_completed_step_file: deploy-validate.md\n\n## Recent Activity\n- retro in flight\n' \
    > "$1/_bmad-output/pipeline-snapshot.md"
}

# A — the SANITY world: retro branch cut from the merged trunk, exactly as retro.md Step 1 says.
WA="$(world a "$B")";  git -C "$WA" checkout -q -b ai-dlc/retro/sprint-900 main
# B — THE DEFECT: retro branch cut from the leftover feature ref the squash stranded.
WB="$(world b "$B")";  git -C "$WB" checkout -q -b ai-dlc/retro/sprint-900 ai-dlc/sprint-900
# C — THE REMEDY: world B after running the command the failure message names.
WC="$(world c "$WB")"
if ! git -C "$WC" merge --no-edit -m "merge origin/main" origin/main >/dev/null 2>&1; then
  echo "FIXTURE ERROR: the remedy 'git merge origin/main' did not apply cleanly on world B, so arm C would be testing the merge and not the check." >&2
  exit 2
fi
# D — the SKIP world: no origin/main ref resolves, so freshness is unmeasurable.
WD="$(world d "$WA")"; git -C "$WD" update-ref -d refs/remotes/origin/main
# E — the NEAR-MISS: trunk-cut and then AHEAD of origin/main by two. Behind by none.
WE="$(world e "$WA")"
mkdir -p "$WE/retro"
echo "e1" > "$WE/retro/e1.txt"; git -C "$WE" add -A && git -C "$WE" commit -q -m "retro note 1"
echo "e2" > "$WE/retro/e2.txt"; git -C "$WE" add -A && git -C "$WE" commit -q -m "retro note 2"
# F — the SECOND NEAR-MISS, and the only NO-REMOTE world where local `main` and origin/main
#     disagree: origin/main is held at the squash while local main has run on two commits, and
#     the retro branch is cut from origin/main. Behind origin/main by none; behind `main` by two.
WF="$(world f "$B")"
git -C "$WF" update-ref refs/remotes/origin/main "$S"
git -C "$WF" checkout -q -b ai-dlc/retro/sprint-900 "$S"

# G — THE STALE CLONE. A `file://` remote whose main is at C2 when the clone is taken, advanced
#     to the post-squash trunk tip afterwards. The clone's local origin/main is therefore stale,
#     the retro branch is cut from the stranded feature ref, and the pre-fetch behind-count is
#     ZERO: without the refresh Check 7 certifies the exact tree it exists to catch.
REMOTE="$WORK/remote.git"
git clone -q --bare "$B" "$REMOTE" 2>/dev/null \
  || { echo "FIXTURE ERROR: could not build the file:// remote" >&2; exit 2; }
git -C "$REMOTE" update-ref refs/heads/main "$C2"
WG="$WORK/w-g"
git clone -q "file://$REMOTE" "$WG" 2>/dev/null \
  || { echo "FIXTURE ERROR: could not clone the file:// remote" >&2; exit 2; }
git -C "$WG" config user.email f@example.com
git -C "$WG" config user.name Fixture
git -C "$WG" config commit.gpgsign false
git -C "$WG" checkout -q -b ai-dlc/retro/sprint-900 origin/ai-dlc/sprint-900
# H — the SAME clone with its origin URL pointed at a path that does not exist. The fetch fails,
#     the check still has to evaluate, and its line has to say the ref may be stale.
WH="$WORK/w-h"
cp -R "$WG" "$WH" || { echo "FIXTURE ERROR: could not build world h" >&2; exit 2; }
git -C "$WH" remote set-url origin "file://$WORK/no-such-remote.git"
# The squash reaches the REMOTE only now — after both clones were taken.
git -C "$REMOTE" update-ref refs/heads/main "$T2"

for w in "$WA" "$WB" "$WC" "$WD" "$WE" "$WF" "$WG" "$WH"; do artifacts "$w"; done

# G's stale ref is CONSUMED by the run that refreshes it, so it is rewound before every battery.
# A battery inheriting the previous battery's refreshed ref would score `nofetch` green.
reset_g() { git -C "$WG" update-ref refs/remotes/origin/main "$C2"; }

# The worlds must actually hold the relations the arms are written against, or seven of them are
# arm A again and every verdict below is about one input.
_ck() { git -C "$1" rev-list --count HEAD..origin/main 2>/dev/null; }
if [ "$(_ck "$WA")" != "0" ] || [ "$(_ck "$WB")" != "$BEHIND" ] || [ "$(_ck "$WC")" != "0" ] \
   || [ "$(_ck "$WE")" != "0" ] || [ "$(_ck "$WF")" != "0" ] \
   || [ -n "$(_ck "$WD")" ] \
   || [ "$(_ck "$WG")" != "0" ] || [ "$(_ck "$WH")" != "0" ] \
   || [ "$(git -C "$WF" rev-list --count HEAD..main)" != "2" ] \
   || [ "$(git -C "$WE" rev-list --count origin/main..HEAD)" != "2" ] \
   || [ "$(git -C "$REMOTE" rev-list --count "${F1}..refs/heads/main")" != "$BEHIND" ]; then
  echo "FIXTURE ERROR: the worlds do not hold the relations the arms are written against." >&2
  exit 2
fi
# A..F must have NO remote, or their expected refresh state is not the one they are asserted on.
for w in "$WA" "$WB" "$WC" "$WD" "$WE" "$WF"; do
  git -C "$w" remote get-url origin >/dev/null 2>&1 \
    && { echo "FIXTURE ERROR: world $w has a remote named origin, so Check 7 would fetch in a world asserted to attempt none." >&2; exit 2; }
done
git -C "$WG" remote get-url origin >/dev/null 2>&1 \
  || { echo "FIXTURE ERROR: world G has no remote named origin, so its fetch arm could never fire." >&2; exit 2; }

# ============================================================================
# A toolchain dir per script under test: the real resolver under test, plus the three siblings
# whose published contract is an exit code, plus the real audit-anchor resolver Check 5 needs.
# ============================================================================
toolchain() { # <dir> <script-to-install-as-validate-mandatory-rules.sh>
  mkdir -p "$1"
  cp "$2" "$1/validate-mandatory-rules.sh"
  cp "$VAA" "$1/validate-audit-anchors.sh"
  printf '#!/bin/bash\nexit 0\n' > "$1/validate-cycle-commits.sh"
  printf '#!/bin/bash\nexit 0\n' > "$1/validate-retro-evidence.sh"
  printf '#!/bin/bash\nexit 0\n' > "$1/validate-retro-prereq.sh"
  chmod +x "$1"/*.sh
}

D_SUMMARY="Sprint 900: $((8 - 1)) of 8 checks verified; 1 SKIPPED (check 7)."

# battery <toolchain-dir> <tag> [worlds] -> space-separated tokens, one per world driven.
#
# TOKEN: <verdict>/<behind-count>/<refresh>/<remedy>/<summary-class>/<rc>
#   verdict  PASS | FAIL | SKIP | NONE (no CHECK 7 line at all) | OTHER[<line>]
#   refresh  R refreshed | N NOT refreshed (fetch failed) | X no remote named origin | ? neither
#   remedy   m if the run printed `git merge origin/main` anywhere, else -
#   summary  all7 | skip7 (the check-7 skip sentence) | nosumm | other[<sentence>]
# Every field is a fact the check emits, so a subject printing nothing scores NONE/-/-/-/…
# and fails every arm rather than passing any.
#
# Each run is in process and kept at $WORK/out-<tag>-<world>: .o, .e and .rc, and the bare name holding stdout then
# stderr, so assertions 2-4 read the SAME runs as the battery. INPROC_LOADED is emptied for the call: retro-close.sh is
# the loaded program, and inproc_run would count the pass on its row. FXCELL is set on the command-line starts of worlds
# a and b alone (out-<tag>-<world>-cli.*): the validator runs its siblings by path, and an in-process call would hand
# them the tag.

A_ORDER="a b c d e f g h"
battery() {
  local D="$1" tag="$2" worlds="${3:-$A_ORDER}" out rc t="" cur="" w wp
  run()  { local f="$WORK/out-$tag-$cur"
           ( cd "$1" && INPROC_LOADED="" && inproc_run "$D/validate-mandatory-rules.sh" vmr_main 900 ) > "$f.o" 2> "$f.e"; rc=$?
           printf '%s' "$rc" > "$f.rc"; out="$(cat "$f.o" "$f.e")"; printf '%s\n' "$out" > "$f"
           case "$cur" in a|b) ;; *) return 0 ;; esac
           ( cd "$1" && FXCELL="cli-bat-$cur" bash "$D/validate-mandatory-rules.sh" 900 ) > "$f-cli.o" 2> "$f-cli.e"
           printf '%s' "$?" > "$f-cli.rc"; }
  c7()   { awk '/^  CHECK 7: /{ sub(/^[ ]+/,""); print; exit }' <<<"$out"; }
  summ() { awk '/checks (passed|verified)/{ sub(/^[ ]+/,""); print; exit }' <<<"$out"; }
  tok() {
    local line vd n rf rmd sm
    line="$(c7)"
    case "$line" in
      "CHECK 7: PASS"*) vd=PASS ;;
      "CHECK 7: FAIL"*) vd=FAIL ;;
      "CHECK 7: SKIP"*) vd=SKIP ;;
      "")               vd=NONE ;;
      *)                vd="OTHER[$line]" ;;
    esac
    n="$(sed -n 's/.*HEAD is \([0-9][0-9]*\) commit(s) behind.*/\1/p' <<<"$line")"
    [ -n "$n" ] || n="-"
    case "$line" in
      *'(origin/main refreshed)'*)  rf=R ;;
      *'NOT refreshed'*)            rf=N ;;
      *'no remote named origin'*)   rf=X ;;
      "")                           rf="-" ;;
      *)                            rf="?" ;;
    esac
    if grep -qF 'git merge origin/main' <<<"$out"; then rmd=m; else rmd="-"; fi
    sm="$(summ)"
    case "$sm" in
      "Sprint 900: all 8 checks passed") sm=all7 ;;
      "$D_SUMMARY")                      sm=skip7 ;;
      "")                                sm=nosumm ;;
      *)                                 sm="other[$sm]" ;;
    esac
    printf '%s/%s/%s/%s/%s/%s' "$vd" "$n" "$rf" "$rmd" "$sm" "$rc"
  }

  for w in $A_ORDER; do
    case " $worlds " in *" $w "*) ;; *) continue ;; esac
    case "$w" in a) wp="$WA" ;; b) wp="$WB" ;; c) wp="$WC" ;; d) wp="$WD" ;; e) wp="$WE" ;; f) wp="$WF" ;; g) wp="$WG" ;; h) wp="$WH" ;; esac
    cur="$w"
    # G — THE STALE CLONE. The pre-state is asserted in the same breath as the run: without a
    #     stale ref going in, this arm is arm B with a remote and proves nothing about the fetch.
    if [ "$w" = g ]; then
      reset_g
      if [ "$(git -C "$WG" rev-list --count HEAD..origin/main)" != "0" ]; then t="$t g:PRESTATE-NOT-STALE"; continue; fi
    fi
    run "$wp"; t="$t $w:$(tok)"
  done
  printf '%s' "${t# }"
}


EXPECTED="a:PASS/-/X/-/all7/0 b:FAIL/${BEHIND}/X/m/nosumm/1 c:PASS/-/X/-/all7/0 d:SKIP/-/X/-/skip7/0 e:PASS/-/X/-/all7/0 f:PASS/-/X/-/all7/0 g:FAIL/${BEHIND}/R/m/nosumm/1 h:PASS/-/N/-/all7/0"

# --- 1. the shipping validator answers every arm ------------------------------
# The copy sits at a path ending in core/scripts, so each start and each in-process pass counts on the subject's rows.
toolchain "$WORK/core/scripts" "$VMR"
GOT="$(battery "$WORK/core/scripts" ship)"
if [ "$GOT" = "$EXPECTED" ]; then
  ok "all eight arms: a trunk-cut branch PASSes, the feature-cut branch FAILs naming ${BEHIND} commit(s) behind and the remedy, the remedy CLEARS it, a missing origin/main SKIPs and is counted as check 7, neither being ahead of origin/main nor trailing a local main that ran on moves the verdict, a clone whose stale ref hides the defect is REFRESHED and then fails at ${BEHIND}, and a clone that cannot reach its remote still decides and says the ref may be stale"
else
  bad "battery: expected [$EXPECTED], got [$GOT]"
fi

# --- 2. the failure message is actionable, not just non-zero ------------------
# retro.md reads this validator's OUTPUT as well as its exit code. A FAIL that does not name the
# count and the command is a stop with no next step.
OUT="$(cat "$WORK/out-ship-b")"; RC="$(cat "$WORK/out-ship-b.rc")"
if [ "$RC" -eq 1 ] \
   && grep -qF 'Check7_BRANCH_BEHIND_MAIN' <<<"$OUT" \
   && grep -qF "HEAD is ${BEHIND} commit(s) behind origin/main" <<<"$OUT" \
   && grep -qF "'git merge origin/main' on this branch" <<<"$OUT" \
   && grep -qF 'VALIDATE-MANDATORY-RULES: FAIL' <<<"$OUT"; then
  ok "the defect world's failure carries its check name, the derived behind count ${BEHIND}, the remedy command, and the FAIL headline"
else
  bad "the defect world's failure was not actionable — rc=$RC, got: $OUT"
fi

# --- 3. the skip is a HEADLINE and a counted check, not a quiet line ----------
OUT="$(cat "$WORK/out-ship-d")"; RC="$(cat "$WORK/out-ship-d.rc")"
if [ "$RC" -eq 0 ] \
   && grep -qx 'VALIDATE-MANDATORY-RULES: PASS WITH SKIPS' <<<"$OUT" \
   && grep -qF '1 SKIPPED (check 7).' <<<"$OUT" \
   && grep -qF 'the verified floor here is 7, not 8' <<<"$OUT"; then
  ok "an unmeasurable checkout gets PASS WITH SKIPS naming check 7 and a floor of 7 — an unmeasurable branch is not certified fresh"
else
  bad "the skip world did not carry the skip headline and floor — rc=$RC, got: $OUT"
fi

# --- 4. the three refresh states, pinned by EXACT text, once ------------------
# The token above parses; this is the one place the wording itself is asserted, and it is also
# where "a sandbox with no remote attempts no fetch" is stated as an observable rather than as a
# claim about the code.
line_of() { awk '/^  CHECK 7: /{ print; exit }' <<<"$1"; }
OUT_A="$(cat "$WORK/out-ship-a")"; OUT_G="$(cat "$WORK/out-ship-g")"; OUT_H="$(cat "$WORK/out-ship-h")"
L_A='  CHECK 7: PASS — HEAD contains origin/main (origin/main not refreshed: no remote named origin)'
L_G="  CHECK 7: FAIL — HEAD is ${BEHIND} commit(s) behind origin/main (origin/main refreshed)"
L_H='  CHECK 7: PASS — HEAD contains origin/main (origin/main NOT refreshed: fetch failed, so the local ref may be stale)'
if [ "$(line_of "$OUT_A")" = "$L_A" ] \
   && [ "$(line_of "$OUT_G")" = "$L_G" ] \
   && [ "$(line_of "$OUT_H")" = "$L_H" ]; then
  ok "all three refresh states are named on the CHECK 7 line itself, byte for byte: no remote means no fetch attempted, a reachable remote means refreshed, and an unreachable one means the reader is told the ref may be stale beside a PASS"
else
  bad "a refresh state was not named as expected — A=[$(line_of "$OUT_A")] G=[$(line_of "$OUT_G")] H=[$(line_of "$OUT_H")]"
fi

# --- 5. the program and the in-process call answer alike, one start per exit status --------
for _w in a:0 b:1; do
  _f="$WORK/out-ship-${_w%:*}"; _tw="$(twin_cmp "$_f-cli" "$_f")"
  if [ "$_tw" = same ] && [ "$(cat "$_f.rc")" = "${_w#*:}" ]; then
    ok "cli-bat-${_w%:*}: the validator started as a program and asked in process agree byte for byte on world ${_w%:*} (stdout, stderr, exit ${_w#*:})"
  else
    bad "cli-bat-${_w%:*}: the validator started as a program and asked in process differ on world ${_w%:*}, or the exit is not ${_w#*:}: $_tw (rc ip=$(cat "$_f.rc") cli=$(cat "$_f-cli.rc"))"
  fi
done

# ============================================================================
# PART 2 — retro.md Step 1's CARRY. Deploy-validate keeps committing to the sprint branch after
# the sprint PR squash-merges, and a retro branch cut from origin/main alone holds none of it:
# the retro reads incomplete files and 7a-post rotates a gate log missing its deploy-validate
# block. Step 1 therefore derives the squash's PR head by TREE equality on the sprint branch's
# first-parent chain and cherry-picks what follows it onto the trunk-cut branch.
#
# THE SUBJECT IS THE SHIPPING BLOCK, EXTRACTED AND RUN. The fenced bash block that opens with
# `# retro Step 1:` is lifted out of retro.md, its two placeholders substituted, and executed in
# a clone of a `file://` remote — the block fetches, so every world has a real origin. Nothing
# here restates the block; a wording change that keeps its behaviour passes and a behaviour
# change moves a token.
#
# SEVEN WORLDS, one per outcome the block can reach, plus the one shape a naive range breaks:
#   carry       squash, one trunk commit after it, two sprint commits after the PR head
#   empty       the same with no sprint commit after the PR head — nothing to carry, no error
#   synced      the sprint branch committed, MERGED the trunk (squash included), and committed
#               again: the only world where `<pr-head>..<tip>` re-picks trunk commits and where
#               a walk that is not first-parent finds no fork point below the trunk
#   conflict    the post-squash sprint commit collides with a trunk commit
#   underivable the trunk moved between the PR's last sync and the squash, so no sprint tree
#               equals a trunk tree and the PR head cannot be derived
#   direct      the sprint tip is already on origin/main (fast-forward landing)
#   unresolved  the sprint branch is gone
#
# TEN RE-POINTED WORLDS, the gh fallback's own (the block asks gh only when the tree match misses
# and a fork point exists). One graph shape, built once per world (build_rp): an older PR #6
# (head H0, squash M0) lands first; the sprint PR #7 (head P) squash-merges as M; the sprint branch
# is then RESET onto M and takes K=3 post-squash commits (the re-pointed shape deploy-validate leaves);
# the trunk moves by one commit T. FORK is therefore M, no sprint tree after M equals a trunk tree,
# and only gh's mergeCommit can name P. K is 3 here and 2 in `carry`, so a printed count that is a
# constant cannot pass both.
#   repointed         truthful row `7 P M`, P local             -> carries 3, source "from gh" #7
#   repointed-nogh    PATH is a farm of symlinks to declared tools only, no gh -> gh unavailable
#   repointed-ghfail  the stub exits 1, prints nothing           -> exited non-zero
#   repointed-empty   the stub exits 0, prints nothing (`[]`)    -> lists no merged PR
#   repointed-badrow  `7 P null` (mergeCommit null)             -> a row that is not the shape
#   wrong-pr          only `6 H0 M0`: M0 is an ancestor of the tip, tree(H0)=tree(M0), M0 != FORK
#                                                                -> not exactly one
#   reused-branch     `8 T T` (newer, listed FIRST) then `7 P M`: T descends from M -> descend from
#   tree-mismatch     `7 TIP M`: TIP is local and its tree is not M's        -> differs
#   head-absent       `7 P M`, P is not in the clone, and origin's URL points nowhere (the block's
#                     first fetch fails non-fatally and the pull-ref fetch fails) -> not local
#   head-fetched      `7 P M`, P is not in the clone and exists ONLY as origin's refs/pull/7/head
#                     (GitHub's PR ref), so the block's pull-ref fetch is what makes it local -> carries 3
# THE gh STUB (write_gh_stub) is a bash script on PATH ahead of everything (`PATH=<stubdir>:$PATH`),
# copied per run with that world's rows/rc beside it. It answers ONLY the blocks' own argv, exactly
# `pr list --head ai-dlc/sprint-900 --state merged --json number,headRefOid,mergeCommit --jq
# <template>` (Step 1) and part 4's `pr merge 42 --squash --delete-branch` and `pr view 42 --json
# state --jq .state` (7a), and each only where the world seeded that shape's .rc file; any other
# argv logs `refused` and exits 97, which the token shows as R<n> so a refusal can never pass for
# the ghfail world. Its row bytes are the real producer's shape,
# captured read-only from `gh pr list ... --jq` on a real repository: one line
# `<number> <40 hex> <40 hex>` and a newline, 87 bytes for a 4-digit number; an empty list is 0
# bytes at exit 0. gh is NOT in tools.decl (the real one would resolve through the invoker's PATH);
# the stub needs only bash, dirname and cat. The seven original worlds get a stub too: `underivable`
# a truthful one (`5 P <squash>`, M != FORK, so "not exactly one" and it no longer depends on gh
# being absent), the other six a WRONG one (`41 <tip> <merge-base>`, which names the sprint tip as
# the PR head), and their token asserts the sentinel ABSENT: gh is never asked on a tree-match hit.
#
# TOKEN: <carry>/<behind>/<landed>/<evidence>/<picking>/<branch>/<gh>
#   carry     n<k> carried k | none-tip | none-empty | HB-unresolved | HB-underivable |
#             HB-conflict | HB-dirty | HB-landing | NONE (no CARRY: line) | OTHER[<line>]
#             a count or none-empty line sourced from gh carries `@gh#<n>` (the PR number it
#             printed), and a gh-sourced count then `=head` (its PR head sha is that PR's row in the
#             world's gh rows) or `!head`; an underivable line carries `@<reason>` from its `; gh fallback:` clause:
#             unavail | rc | empty | row | one | newer | local | tree | ? (unrecognised).
#             More than one CARRY: line appends `+L<count>`.
#   gh        - the stub was never called | <n> accepted calls | R<n> any call was refused
#   behind    `git rev-list --count HEAD..origin/main` after the block
#   landed    y if the commit that landed the sprint on the trunk is an ancestor of HEAD
#   evidence  how many of the two post-squash markers HEAD carries: `REVISION 3` in the gate
#             log and `DV-1` in the escalation log — the two greps the filing measured at 0
#   picking   y if a cherry-pick is still in progress (CHERRY_PICK_HEAD present)
#   branch    y if HEAD is the retro branch
# ============================================================================
echo
echo "retro-branch-behind-main: part 2 — retro.md Step 1 carry (subject $RETRO)"

extract_block() { # <ignored> -> retro-open.sh's text behind its two placeholders, read by the shape checks only and never
  # started (the argument is retro.md, kept for the callers); part 2 asks the engine copy $T5/retro-open.sh (run_block)
  [ "$RETRO_OPEN" = /dev/null ] && return 0
  printf "set -- '<sprint-branch>' '<N>'\n"; cat "$RETRO_OPEN"
}
# ============================================================================
# PENDING: A SUBJECT THAT HAS NOT ARRIVED YET IS NOT A FAILURE, AND A BROKEN ONE IS. This fixture
# ships ahead of its subject (retro.md is rulebook and lands only when a consumer's reconcile PR
# merges), and any non-zero exit is a red consumer push. So each part whose subject is ABSENT
# prints ONE `  PENDING  ` row naming it, skips the arms that need it, and the run exits 0 when
# every other arm is ok. ABSENT is decided ONLY from the subject's own text, never from a world's
# output, and only when EVERY marker of the subject counts 0 (subject_state below):
#   carry block  the `# retro Step 1:` comment AND every `CARRY: ` token in retro.md
#   gh fallback  every line of the extracted Step 1 block naming GH_WHY, GH_ROWS, PR_SRC,
#                `command -v gh` or `gh pr list`
#   LAND block   the `# retro 7a-post step 1:` comment AND every `LAND: ` token in retro.md
#   MERGE block  the `# retro 7a:` comment AND every `MERGE: ` token in retro.md
# Any marker present means PRESENT, and a present subject is held to every arm: a kept comment
# over a gutted body, or one surviving fallback line, is RED. The skipped arms are counted, and the
# liveness check requires asserted + skipped == the full count, so a skip cannot hide a lost arm.
#
# PENDING IS A CONSUMER-LAYOUT VERDICT ONLY. In the DISTRIBUTION (the root walk matched
# core/scripts/) retro.md ships in the same tree as this fixture and is always the new one, so an
# absent subject there is a reverted or broken subject: gate_verdict answers RED, pending() counts a
# FAILURE naming the part, and the run exits 1.
# ============================================================================
SKIPPED=0; PENDN=0; PENDBAD=0
case "$LAYOUT" in distribution|consumer) : ;; *) echo "FIXTURE ERROR: the root walk set no layout" >&2; exit 2 ;; esac
gate_verdict() { # <layout> <absent|present> -> assert | PENDING | RED
  if [ "$2" = present ]; then printf assert; return; fi
  if [ "$1" = distribution ]; then printf RED; return; fi
  printf PENDING
}
pending() { # <part> <subject> <what is not asserted> <skipped-arm-count>
  SKIPPED=$((SKIPPED + $4))
  if [ "$(gate_verdict "$LAYOUT" absent)" = RED ]; then
    PENDBAD=$((PENDBAD + 1))
    bad "$1: subject absent in the DISTRIBUTION — $2 is absent from $RETRO, which ships in this same tree and must carry it, so $3 (a reverted subject, never PENDING here)"
    return
  fi
  printf '  PENDING  %s: %s is absent from this retro.md, so %s (not a failure; the arms run when it arrives)\n' "$1" "$2" "$3"
  PENDN=$((PENDN + 1))
}
subject_state() { # <subject> <retro.md> -> absent | present
  local n=0 a b
  case "$1" in
    carry) a="$(grep -c '^# retro Step 1:' "$RETRO_OPEN")" || a=0; b="$(grep -c 'CARRY: ' "$RETRO_OPEN")" || b=0; n=$((a + b)) ;;
    fallback) n="$(extract_block "$2" | grep -cE 'GH_WHY|GH_ROWS|PR_SRC|command -v gh|gh pr list')" || n=0 ;;
    land) a="$(grep -c '^# retro 7a-post step 1:' "$RETRO_CLOSE")" || a=0; b="$(grep -c 'LAND: ' "$RETRO_CLOSE")" || b=0; n=$((a + b)) ;;
    merge) a="$(grep -c '^# retro 7a:' "$RETRO_CLOSE")" || a=0; b="$(grep -c 'MERGE: ' "$RETRO_CLOSE")" || b=0; n=$((a + b)) ;;
    hookdirt) n="$(grep -c 'LAND-HOOK-DIRT' "$RETRO_CLOSE")" || n=0 ;;
  esac
  if [ "$n" -eq 0 ]; then printf absent; else printf present; fi
}
ST_CARRY="$(subject_state carry "$RETRO")"
ST_FB="$(subject_state fallback "$RETRO")"
ST_LAND="$(subject_state land "$RETRO")"
ST_MERGE="$(subject_state merge "$RETRO")"
ST_HOOKDIRT="$(subject_state hookdirt "$RETRO")"
[ "$ST_CARRY" = absent ] && ST_FB=absent
# P2MODE: full (fallback present) | prefb (carry block present, fallback absent) | absent
if [ "$ST_CARRY" = absent ]; then P2MODE=absent; elif [ "$ST_FB" = absent ]; then P2MODE=prefb; else P2MODE=full; fi

BLOCK="$(extract_block "$RETRO")"
if [ "$P2MODE" != absent ]; then
  case "$BLOCK" in
    *'<sprint-branch>'*'<N>'*) : ;;
    *)
      echo "  FAIL  retro.md carries a Step 1 carry marker but no carry block naming <sprint-branch> and <N> — a present subject that is broken is a finding, not PENDING" >&2
      echo "retro-branch-behind-main: FAIL (part 2 subject broken)" >&2
      exit 1 ;;
  esac
fi

P2="$WORK/p2"; mkdir -p "$P2"
SB=ai-dlc/sprint-900
GL=_bmad-output/implementation-artifacts/gate-log.md
ESC=docs/escalations/pending.md

# build <world> -> $P2/<world>/{remote.git,clone} and $P2/<world>.landed
build() {
  local w="$1" s="$P2/$1/src" m="" landed=""
  mkdir -p "$s"
  git -c init.defaultBranch=main init -q "$s" || { echo "FIXTURE ERROR: part 2 init failed ($w)" >&2; exit 2; }
  git -C "$s" config user.email f@example.com; git -C "$s" config user.name Fixture
  git -C "$s" config commit.gpgsign false
  c() { git -C "$s" add -A && git -C "$s" commit -q -m "$1"; }
  mkdir -p "$s/$(dirname "$GL")" "$s/$(dirname "$ESC")" "$s/trunk"
  printf 'REVISION 1\n' > "$s/$GL"; printf '# pending\n' > "$s/$ESC"
  [ "$w" = dirt ] && { printf 'same\n' > "$s/same.md"; printf '1\n' > "$s/docs/two.md"; }
  c C1
  git -C "$s" checkout -q -b "$SB"
  printf 'REVISION 1\nREVISION 2\n' > "$s/$GL"; c "sprint work (the PR head)"
  git -C "$s" checkout -q main
  case "$w" in
    underivable) echo x > "$s/trunk/x.txt"; c "trunk moved before the squash" ;;
  esac
  if [ "$w" = direct ] || [ "$w" = ffdirt ]; then
    git -C "$s" merge -q --ff-only "$SB"
  else
    git -C "$s" merge -q --squash "$SB" >/dev/null 2>&1; c "sprint (squashed)"
  fi
  landed="$(git -C "$s" rev-parse HEAD)"
  echo t1 > "$s/trunk/b.txt"
  [ "$w" = ffdirt ] && printf 'TRUNK\nREVISION 1\nREVISION 2\n' > "$s/$GL"
  c "trunk after the squash"
  git -C "$s" checkout -q "$SB"
  case "$w" in
    carry|synced|underivable|unresolved|dirt)
      printf '# pending\nDV-1\n' > "$s/$ESC"
      [ "$w" = dirt ] && printf '2\n' > "$s/docs/two.md"
      c "escalation after the squash"
      # synced: the sprint branch takes the trunk (squash and all) BETWEEN its two post-squash
      # commits. A merge taken before the first one would itself carry a trunk tree, become the
      # derived PR head, and make the plain range agree with the shipped one. The first commit
      # touches only the escalation log, which the trunk never changed, so the merge is clean.
      if [ "$w" = synced ]; then
        git -C "$s" merge -q --no-edit main >/dev/null 2>&1 || { echo "FIXTURE ERROR: synced world merge failed" >&2; exit 2; }
      fi
      printf 'REVISION 1\nREVISION 2\nREVISION 3\n' > "$s/$GL"; c "deploy-validate revision after the squash" ;;
    conflict)
      printf 'REVISION 1\nREVISION 2\nREVISION 3\n' > "$s/$GL"; mkdir -p "$s/trunk"; echo sprint > "$s/trunk/b.txt"
      c "post-squash commit colliding with the trunk" ;;
  esac
  git -C "$s" checkout -q main
  git clone -q --bare "$s" "$P2/$w/remote.git" 2>/dev/null || { echo "FIXTURE ERROR: part 2 bare clone failed ($w)" >&2; exit 2; }
  [ "$w" = unresolved ] && git -C "$P2/$w/remote.git" update-ref -d "refs/heads/$SB"
  git clone -q "file://$P2/$w/remote.git" "$P2/$w/clone" 2>/dev/null || { echo "FIXTURE ERROR: part 2 clone failed ($w)" >&2; exit 2; }
  git -C "$P2/$w/clone" config user.email f@example.com; git -C "$P2/$w/clone" config user.name Fixture
  git -C "$P2/$w/clone" config commit.gpgsign false
  if [ "$w" != unresolved ]; then
    git -C "$P2/$w/clone" checkout -q -b "$SB" "origin/$SB" || { echo "FIXTURE ERROR: part 2 sprint branch checkout failed ($w)" >&2; exit 2; }
  fi
  printf '%s' "$landed" > "$P2/$w.landed"
  # The gh rows this world's stub prints. `underivable` gets the TRUTH (its PR head and its squash,
  # which is not the fork point); every other original world a WRONG row naming the sprint tip as
  # the PR head under the fork point, which no tree-match hit may ever ask for.
  if [ "$w" = underivable ]; then
    printf '5 %s %s\n' "$(git -C "$s" rev-parse "$SB~2")" "$landed" > "$P2/$w.rows"
  elif [ "$w" = ffdirt ]; then
    : > "$P2/$w.rows"
  else
    printf '41 %s %s\n' "$(git -C "$s" rev-parse "$SB")" "$(git -C "$s" merge-base "$SB" main)" > "$P2/$w.rows"
  fi
  printf '0' > "$P2/$w.ghrc"
}

# build_rp <world> -> the re-pointed graph (see TEN RE-POINTED WORLDS above), its rows and rc.
build_rp() {
  local w="$1" s="$P2/$1/src" cl="$P2/$1/clone" H0 M0 P M T TIP f
  mkdir -p "$s"
  git -c init.defaultBranch=main init -q "$s" || { echo "FIXTURE ERROR: part 2 init failed ($w)" >&2; exit 2; }
  git -C "$s" config user.email f@example.com; git -C "$s" config user.name Fixture
  git -C "$s" config commit.gpgsign false
  c() { git -C "$s" add -A && git -C "$s" commit -q -m "$1"; }
  mkdir -p "$s/$(dirname "$GL")" "$s/$(dirname "$ESC")" "$s/trunk" "$s/docs/dev"
  printf 'REVISION 1\n' > "$s/$GL"; printf '# pending\n' > "$s/$ESC"; c C1
  git -C "$s" checkout -q -b older-pr
  echo older > "$s/trunk/older.txt"; c "older PR head"; H0="$(git -C "$s" rev-parse HEAD)"
  git -C "$s" checkout -q main
  git -C "$s" merge -q --squash older-pr >/dev/null 2>&1; c "older PR (squashed)"; M0="$(git -C "$s" rev-parse HEAD)"
  git -C "$s" checkout -q -b "$SB"
  printf 'REVISION 1\nREVISION 2\n' > "$s/$GL"; c "sprint work (the PR head)"; P="$(git -C "$s" rev-parse HEAD)"
  git -C "$s" checkout -q main
  git -C "$s" merge -q --squash "$SB" >/dev/null 2>&1; c "sprint (squashed)"; M="$(git -C "$s" rev-parse HEAD)"
  # deploy-validate's re-point: the sprint branch reset onto the squash, then committed on.
  git -C "$s" checkout -q "$SB"; git -C "$s" reset -q --hard "$M"
  printf '# pending\nDV-1\n' > "$s/$ESC"; c "escalation after the squash"
  printf 'REVISION 1\nREVISION 2\nREVISION 3\n' > "$s/$GL"; c "deploy-validate revision after the squash"
  echo report > "$s/docs/dev/report.md"; c "dev report after the squash"
  TIP="$(git -C "$s" rev-parse HEAD)"
  git -C "$s" checkout -q main
  echo t1 > "$s/trunk/b.txt"; c "trunk after the squash"; T="$(git -C "$s" rev-parse HEAD)"
  # P and H0 survive only under refs a bare clone does not copy: the remote never holds them.
  git -C "$s" update-ref refs/keep/p "$P"; git -C "$s" update-ref refs/keep/h0 "$H0"
  git -C "$s" branch -q -D older-pr
  # --no-local: a local clone copies the whole object store, unreachable P included.
  git clone -q --bare --no-local "$s" "$P2/$w/remote.git" 2>/dev/null || { echo "FIXTURE ERROR: part 2 bare clone failed ($w)" >&2; exit 2; }
  git clone -q "file://$P2/$w/remote.git" "$cl" 2>/dev/null || { echo "FIXTURE ERROR: part 2 clone failed ($w)" >&2; exit 2; }
  git -C "$cl" config user.email f@example.com; git -C "$cl" config user.name Fixture
  git -C "$cl" config commit.gpgsign false
  git -C "$cl" checkout -q -b "$SB" "origin/$SB" || { echo "FIXTURE ERROR: part 2 sprint branch checkout failed ($w)" >&2; exit 2; }
  # The PR heads are LOCAL objects (no ref) except in head-absent, which also loses its remote, and
  # head-fetched, whose P exists ONLY as origin's refs/pull/7/head (GitHub's PR ref), fetched by the block.
  case "$w" in
    head-absent)
      git -C "$cl" fetch -q "file://$s" refs/keep/h0 2>/dev/null || { echo "FIXTURE ERROR: part 2 object fetch failed ($w)" >&2; exit 2; }
      git -C "$cl" remote set-url origin "file://$P2/$w/no-such-remote.git" ;;
    head-fetched)
      git -C "$cl" fetch -q "file://$s" refs/keep/h0 2>/dev/null || { echo "FIXTURE ERROR: part 2 object fetch failed ($w)" >&2; exit 2; } ;;
    *)
      git -C "$cl" fetch -q "file://$s" refs/keep/p refs/keep/h0 2>/dev/null || { echo "FIXTURE ERROR: part 2 object fetch failed ($w)" >&2; exit 2; } ;;
  esac
  printf '%s' "$M" > "$P2/$w.landed"
  # The relations every re-pointed arm is written against, refused here rather than read as a verdict.
  f="$(git -C "$cl" rev-list --first-parent "$SB" | while read -r x; do git -C "$cl" merge-base --is-ancestor "$x" origin/main && { echo "$x"; break; }; done)"
  if [ "$f" != "$M" ] \
     || [ -n "$(git -C "$cl" log --first-parent --format=%T "$SB" --not "$M" | grep -xF -f <(git -C "$cl" log --format=%T origin/main --not "$M"))" ] \
     || [ "$(git -C "$s" rev-parse "$P^{tree}")" != "$(git -C "$s" rev-parse "$M^{tree}")" ] \
     || [ "$(git -C "$s" rev-parse "$H0^{tree}")" != "$(git -C "$s" rev-parse "$M0^{tree}")" ] \
     || [ "$M0" = "$M" ] || ! git -C "$s" merge-base --is-ancestor "$M0" "$TIP" \
     || ! git -C "$s" merge-base --is-ancestor "$M" "$T" \
     || [ "$(git -C "$s" rev-list --count "$M..$TIP")" != 3 ] \
     || [ "$(git -C "$s" rev-parse "$TIP^{tree}")" = "$(git -C "$s" rev-parse "$M^{tree}")" ] \
     || git -C "$P2/$w/remote.git" cat-file -e "$P^{commit}" 2>/dev/null; then
    echo "FIXTURE ERROR: re-pointed world $w does not hold the relations its arm is written against." >&2
    exit 2
  fi
  if [ "$w" = head-fetched ]; then
    # P reaches origin only now, and only as the PR ref: the remote's heads never held it.
    git -C "$P2/$w/remote.git" fetch -q "$s" refs/keep/p:refs/pull/7/head 2>/dev/null \
      && [ "$(git -C "$P2/$w/remote.git" rev-parse refs/pull/7/head)" = "$P" ] \
      || { echo "FIXTURE ERROR: head-fetched's origin does not carry refs/pull/7/head at the PR head." >&2; exit 2; }
  fi
  if [ "$w" = head-absent ] || [ "$w" = head-fetched ]; then
    git -C "$cl" cat-file -e "$P^{commit}" 2>/dev/null && { echo "FIXTURE ERROR: $w's PR head is an object in its clone before the run." >&2; exit 2; }
  else
    git -C "$cl" cat-file -e "$P^{commit}" 2>/dev/null || { echo "FIXTURE ERROR: $w's PR head is not an object in its clone." >&2; exit 2; }
  fi
  : > "$P2/$w.rows"; printf '0' > "$P2/$w.ghrc"
  case "$w" in
    repointed|head-absent|head-fetched) printf '7 %s %s\n' "$P" "$M" > "$P2/$w.rows" ;;
    repointed-nogh)        : > "$P2/$w.nogh" ;;
    repointed-ghfail)      printf '1' > "$P2/$w.ghrc" ;;
    repointed-empty)       : ;;
    repointed-badrow)      printf '7 %s null\n' "$P" > "$P2/$w.rows" ;;
    wrong-pr)              printf '6 %s %s\n' "$H0" "$M0" > "$P2/$w.rows" ;;
    reused-branch)         printf '8 %s %s\n7 %s %s\n' "$T" "$T" "$P" "$M" > "$P2/$w.rows" ;;
    tree-mismatch)         printf '7 %s %s\n' "$TIP" "$M" > "$P2/$w.rows" ;;
    *) echo "FIXTURE ERROR: build_rp has no rows for world $w" >&2; exit 2 ;;
  esac
}

# The gh stub. It refuses every argv but the block's own, logs each call, and prints its rows.
write_gh_stub() { # <dir>
  cat > "$1/gh" <<'STUB'
#!/bin/bash
h="$(dirname "$0")"
T='.[] | "\(.number) \(.headRefOid) \(.mergeCommit.oid)"'
k=""
if [ "$#" = 10 ] && [ "$1" = pr ] && [ "$2" = list ] && [ "$3" = --head ] && [ "$4" = ai-dlc/sprint-900 ] \
   && [ "$5" = --state ] && [ "$6" = merged ] && [ "$7" = --json ] && [ "$8" = number,headRefOid,mergeCommit ] \
   && [ "$9" = --jq ] && [ "${10}" = "$T" ]; then k=list
elif [ "$#" = 5 ] && [ "$1" = pr ] && [ "$2" = merge ] && [ "$3" = 42 ] && [ "$4" = --squash ] && [ "$5" = --delete-branch ]; then k=merge
elif [ "$#" = 7 ] && [ "$1" = pr ] && [ "$2" = view ] && [ "$3" = 42 ] && [ "$4" = --json ] && [ "$5" = state ] \
   && [ "$6" = --jq ] && [ "$7" = .state ]; then k=view
fi
# A shape this world did not seed is refused as well: each world answers only what it declares.
if [ -n "$k" ] && [ -f "$h/$k.rc" ]; then
  echo "accepted $k" >> "$h/calls.log"
  cat "$h/$k.out"
  [ -f "$h/$k.err" ] && cat "$h/$k.err" >&2
  exit "$(cat "$h/$k.rc")"
fi
echo "refused $*" >> "$h/calls.log"
exit 97
STUB
  chmod +x "$1/gh"
}
[ "$SB" = ai-dlc/sprint-900 ] || { echo "FIXTURE ERROR: the gh stub hard-codes ai-dlc/sprint-900 and SB is $SB" >&2; exit 2; }

# The no-gh PATH: symlinks to the declared tools the block and git need, and nothing else.
FARM="$P2/farm"; mkdir -p "$FARM"
for t in bash git awk grep sed cat dirname basename head tail tr cut sort; do
  _tp="$(command -v "$t")" || { echo "FIXTURE ERROR: declared tool $t is not on PATH" >&2; exit 2; }
  ln -s "$_tp" "$FARM/$t"
done
if PATH="$FARM" command -v gh >/dev/null 2>&1 || ! PATH="$FARM" command -v git >/dev/null 2>&1; then
  echo "FIXTURE ERROR: the no-gh PATH farm resolves gh, or does not resolve git." >&2
  exit 2
fi

# STUB SELF-PROBE, both directions, for each of the three argv shapes the stub answers (Step 1's
# `pr list`, 7a's `pr merge` and `pr view`): the exact argv gets the seeded bytes and the seeded
# exit code; a near miss (one value changed) is refused with 97; a shape the probe dir did not
# seed (no merge.rc) is refused too. The log records accepted/refused in call order.
_sp="$P2/stub-probe"; mkdir -p "$_sp"; write_gh_stub "$_sp"
printf '7 %040d %040d\n' 1 2 > "$_sp/list.out"; printf '3' > "$_sp/list.rc"
printf 'MERGED\n' > "$_sp/view.out"; printf '0' > "$_sp/view.rc"
_spo="$("$_sp/gh" pr list --head ai-dlc/sprint-900 --state merged --json number,headRefOid,mergeCommit \
  --jq '.[] | "\(.number) \(.headRefOid) \(.mergeCommit.oid)"')"; _sprc=$?
"$_sp/gh" pr list --head ai-dlc/sprint-900 --state open --json number,headRefOid,mergeCommit \
  --jq '.[] | "\(.number) \(.headRefOid) \(.mergeCommit.oid)"' >/dev/null; _spnr=$?
_spv="$("$_sp/gh" pr view 42 --json state --jq .state)"; _spvrc=$?
"$_sp/gh" pr view 43 --json state --jq .state >/dev/null; _spvnr=$?
"$_sp/gh" pr merge 42 --squash --delete-branch >/dev/null; _spmnr=$?
if [ "$_sprc" = 3 ] && [ "$_spo" = "$(cat "$_sp/list.out")" ] && [ "$_spnr" = 97 ] \
   && [ "$_spvrc" = 0 ] && [ "$_spv" = MERGED ] && [ "$_spvnr" = 97 ] && [ "$_spmnr" = 97 ] \
   && [ "$(cut -d' ' -f1-2 "$_sp/calls.log")" = "$(printf 'accepted list\nrefused pr\naccepted view\nrefused pr\nrefused pr')" ]; then
  ok "gh stub self-probe: each of the three exact argv shapes gets its seeded bytes and exit code, a one-value near miss of each is refused with 97, an unseeded shape is refused, and every call is logged in order"
else
  bad "gh stub self-probe: list rc=$_sprc out=[$_spo] near-miss rc=$_spnr; view rc=$_spvrc out=[$_spv] near-miss rc=$_spvnr; unseeded merge rc=$_spmnr; log=[$(cat "$_sp/calls.log" 2>/dev/null)]"
fi

WORLDS2="carry empty synced conflict underivable direct unresolved repointed repointed-nogh repointed-ghfail repointed-empty repointed-badrow wrong-pr reused-branch tree-mismatch head-absent head-fetched"
# The worlds a part 2 run ASSERTS. Before the fallback arrives only the six worlds whose verdict the
# fallback did not change are asserted; `underivable` (now `@one`, gh asked) and the ten re-pointed
# worlds are the fallback's own, and are PENDING. With no carry block at all, none is.
W2OLD="carry empty synced conflict direct unresolved"
case "$P2MODE" in
  full)   W2ACT="$WORLDS2" ;;
  prefb)  W2ACT="$W2OLD"
          pending "part 2" "the Step 1 gh fallback (no GH_WHY, GH_ROWS, PR_SRC, command -v gh or gh pr list line in the Step 1 block)" \
            "the worlds underivable repointed repointed-nogh repointed-ghfail repointed-empty repointed-badrow wrong-pr reused-branch tree-mismatch head-absent head-fetched and the head-absent arm are not asserted" 1 ;;
  absent) W2ACT=""
          pending "part 2" "the Step 1 carry block (no '# retro Step 1:' comment and no CARRY: token)" \
            "part 2's battery, its head-absent arm and its nine working-tree arms are not asserted" 11
esac
NW2="$(wc -w <<<"$W2ACT")"
if [ "$P2MODE" != absent ]; then
for w in $WORLDS2; do
  case "$w" in
    repointed*|wrong-pr|reused-branch|tree-mismatch|head-absent|head-fetched) build_rp "$w" ;;
    *) build "$w" ;;
  esac
done

# The worlds must hold the relations the arms are written against.
_t() { git -C "$P2/$1/src" rev-parse "$2^{tree}"; }
_sq() { git -C "$P2/$1/src" rev-parse "$(cat "$P2/$1.landed")^{tree}"; }
if [ "$(_t carry "$SB~2")" != "$(_sq carry)" ] \
   || [ "$(_t underivable "$SB~2")" = "$(_sq underivable)" ] \
   || ! git -C "$P2/direct/src" merge-base --is-ancestor "$SB" main \
   || git -C "$P2/carry/src" merge-base --is-ancestor "$SB" main \
   || [ "$(git -C "$P2/synced/src" rev-list --count --merges "main..$SB")" != "1" ] \
   || git -C "$P2/unresolved/clone" rev-parse --verify -q "$SB" >/dev/null; then
  echo "FIXTURE ERROR: the part 2 worlds do not hold the relations the arms are written against." >&2
  exit 2
fi
fi

# place2 <dir> <world> -> <dir>, a copy of <world>'s clone, and PTH2, the PATH a run there gets: every run has a gh on
# PATH that is the stub, or a PATH with no gh at all, never the real one.
place2() {
  cp -R "$P2/$2/clone" "$1" || { echo "FIXTURE ERROR: could not copy world $2" >&2; exit 2; }
  if [ -f "$P2/$2.nogh" ]; then
    PTH2="$FARM"
  else
    mkdir "$1.gh" && write_gh_stub "$1.gh" && cp "$P2/$2.rows" "$1.gh/list.out" && cp "$P2/$2.ghrc" "$1.gh/list.rc" \
      || { echo "FIXTURE ERROR: could not place the gh stub for world $2" >&2; exit 2; }
    PTH2="$1.gh:$PATH"
  fi
}
# cli2 <world> -> twin_cmp's answer: cli cell p2-<world>-cli, the engine copy $T5/retro-open.sh STARTED on its own copy
# of <world>, against the in-process run-ship-<world> (its output names no run directory, only the shared remote).
cli2() {
  local d="$P2/run-cli-$1"
  place2 "$d" "$1"
  ( cd "$d" && PATH="$PTH2" FXCELL="p2-$1-cli" "$BASH" "$T5/retro-open.sh" "$SB" 900 ) > "$d.o" 2> "$d.e"
  printf '%s' "$?" > "$d.rc"
  twin_cmp "$d" "$P2/run-ship-$1"
}
# run_block <tag> <world> [<sprint argument>] -> token: the engine copy $T5/retro-open.sh asked in process (rop_main) on
# a copy of <world> with <sprint argument> (default $SB) and 900
run_block() {
  local tag="$1" w="$2" sa="${3:-$SB}" d out line cr n ld ev pk br gs gh nl hs
  d="$P2/run-$tag-$w"
  place2 "$d" "$w"
  ( cd "$d" && INPROC_LOADED="" && PATH="$PTH2" inproc_run "$T5/retro-open.sh" rop_main "$sa" 900 ) > "$d.o" 2> "$d.e"
  printf '%s' "$?" > "$d.rc"
  out="$(cat "$d.o" "$d.e")"
  printf '%s\n' "$out" > "$d.out"
  line="$(grep -m1 '^CARRY: ' <<<"$out")"
  gs="$(sed -n 's/.*(merged PR #\([0-9][0-9]*\), from gh).*/\1/p' <<<"$line")"
  case "$line" in
    "CARRY: none — the sprint tip is already on origin/main") cr=none-tip ;;
    "CARRY: none — no sprint commit follows PR head "*)      cr="none-empty${gs:+@gh#$gs}" ;;
    "CARRY: HARD_BLOCK unresolved"*)   cr=HB-unresolved ;;
    "CARRY: HARD_BLOCK underivable"*)
      case "$line" in
        *"; gh fallback: gh unavailable"*)                          cr=HB-underivable@unavail ;;
        *"; gh fallback: gh pr list exited non-zero"*)              cr=HB-underivable@rc ;;
        *"; gh fallback: gh lists no merged PR"*)                   cr=HB-underivable@empty ;;
        *"; gh fallback: gh printed a row that is not"*)            cr=HB-underivable@row ;;
        *"; gh fallback: not exactly one merged PR"*)               cr=HB-underivable@one ;;
        *"; gh fallback: merged PR(s)"*"descend from"*)             cr=HB-underivable@newer ;;
        *"; gh fallback: PR head "*"not local and not fetchable"*)  cr=HB-underivable@local ;;
        *"; gh fallback: the tree of PR head "*" differs from "*)   cr=HB-underivable@tree ;;
        *"; gh fallback: "*)                                        cr="HB-underivable@?" ;;
        *)                                                          cr=HB-underivable ;;
      esac ;;
    "CARRY: HARD_BLOCK conflict"*)     cr=HB-conflict ;;
    "CARRY: HARD_BLOCK dirty"*)        cr=HB-dirty ;;
    "CARRY: HARD_BLOCK landing"*)      cr=HB-landing ;;
    "CARRY: "[0-9]*" commit(s) past PR head "*) cr="n$(sed -n 's/^CARRY: \([0-9][0-9]*\) .*/\1/p' <<<"$line")${gs:+@gh#$gs}"
      # A gh-sourced carry names the PR head gh listed for that PR: =head when the line's sha is that
      # world's row for PR #<gs>, !head otherwise (the sha is part of the verdict, not only the PR number).
      if [ -n "$gs" ]; then
        hs="$(sed -n 's/^CARRY: [0-9][0-9]* commit(s) past PR head \([0-9a-f]\{40\}\) .*/\1/p' <<<"$line")"
        if [ -n "$hs" ] && [ "$hs" = "$(awk -v n="$gs" '$1 == n { print $2; exit }' "$P2/$w.rows")" ]; then cr="$cr=head"; else cr="$cr!head"; fi
      fi ;;
    "") cr=NONE ;;
    *)  cr="OTHER[$line]" ;;
  esac
  nl="$(grep -c '^CARRY: ' <<<"$out")" || nl=0
  [ "$nl" -gt 1 ] && cr="$cr+L$nl"
  if [ ! -e "$d.gh/calls.log" ]; then gh="-"
  elif grep -q '^refused' "$d.gh/calls.log"; then gh="R$(grep -c . "$d.gh/calls.log")"
  else gh="$(grep -c '^accepted list$' "$d.gh/calls.log")"; fi
  n="$(git -C "$d" rev-list --count HEAD..origin/main 2>/dev/null)" || n="?"
  if git -C "$d" merge-base --is-ancestor "$(cat "$P2/$w.landed")" HEAD 2>/dev/null; then ld=y; else ld=n; fi
  ev=0
  grep -q 'REVISION 3' <<<"$(git -C "$d" show "HEAD:$GL" 2>/dev/null)" && ev=$((ev+1))
  grep -q 'DV-1' <<<"$(git -C "$d" show "HEAD:$ESC" 2>/dev/null)" && ev=$((ev+1))
  if [ -e "$d/.git/CHERRY_PICK_HEAD" ]; then pk=y; else pk=n; fi
  if [ "$(git -C "$d" symbolic-ref -q --short HEAD)" = ai-dlc/retro/sprint-900 ]; then br=y; else br=n; fi
  printf '%s/%s/%s/%s/%s/%s/%s' "$cr" "$n" "$ld" "$ev" "$pk" "$br" "$gh"
}
# battery2 <retro.md copy> <tag> [worlds] -> one token per world driven
battery2() {
  local tag="$2" worlds="${3:-$W2ACT}" t="" w
  for w in $WORLDS2; do
    case " $worlds " in *" $w "*) ;; *) continue ;; esac
    t="$t $w:$(run_block "$tag" "$w")"
  done
  printf '%s' "${t# }"
}

EXPECTED2="carry:n2/0/y/2/n/y/- empty:none-empty/0/y/0/n/y/- synced:n2/0/y/2/n/y/- conflict:HB-conflict/0/y/0/n/y/- underivable:HB-underivable@one/0/y/0/n/y/1 direct:none-tip/0/y/0/n/y/- unresolved:HB-unresolved/0/y/0/n/y/- repointed:n3@gh#7=head/0/y/2/n/y/1 repointed-nogh:HB-underivable@unavail/0/y/0/n/y/- repointed-ghfail:HB-underivable@rc/0/y/0/n/y/1 repointed-empty:HB-underivable@empty/0/y/0/n/y/1 repointed-badrow:HB-underivable@row/0/y/0/n/y/1 wrong-pr:HB-underivable@one/0/y/0/n/y/1 reused-branch:HB-underivable@newer/0/y/0/n/y/1 tree-mismatch:HB-underivable@tree/0/y/0/n/y/1 head-absent:HB-underivable@local/0/y/0/n/y/1 head-fetched:n3@gh#7=head/0/y/2/n/y/1"
# fbmap <tokens> -> those of the ASSERTED worlds only; before the fallback arrives a token also loses
# what only the fallback can print (an @<source|reason> on its carry field, a gh call count).
fbmap() {
  local x k v o=""
  for x in $1; do
    k="${x%%:*}"; case " $W2ACT " in *" $k "*) ;; *) continue ;; esac
    v="${x#*:}"
    [ "$P2MODE" = prefb ] && v="$(sed -E 's#^([^/@]*)@[^/]*/#\1/#; s#/[^/]*$#/-#' <<<"$v")"
    o="$o $k:$v"
  done
  printf '%s' "${o# }"
}
EXPECTED2="$(fbmap "$EXPECTED2")"

if [ "$P2MODE" != absent ]; then
GOT2="$(battery2 "$RETRO" ship)"
# cli cells p2-empty-cli (exit 0) and p2-conflict-cli (exit 3); p2-dw-out-cli (exit 2) sits in the dw-out arm. Each
# world's output is a function of the world: none prints the sha of a commit the run itself makes.
_t2="empty:$(cli2 empty) conflict:$(cli2 conflict)"
if [ "$GOT2" = "$EXPECTED2" ] && [ "$_t2" = "empty:same conflict:same" ]; then
  ok "part 2, ${NW2} worlds: the retro branch is trunk-cut and 0 behind in every world, carries both post-squash commits (also when the sprint branch merged the trunk after the squash), reports an empty carry as none without error, and stops on a conflict, an underivable PR head and a missing sprint branch with a named HARD_BLOCK and no pick left in progress; gh is never asked on a tree-match hit; a sprint branch re-pointed onto its squash carries its 3 post-squash commits from the PR head gh names by mergeCommit == fork point, and every gh failure (absent, non-zero, empty, malformed row, no exact row, a newer PR, a non-local head, a tree mismatch) is a named underivable HARD_BLOCK"
else
  bad "part 2 battery: expected [$EXPECTED2], got [$GOT2]; cli twins: $_t2"
fi
# head-absent: the not-local stop must be the ONLY stop. A head that is not an object must never
# reach the pick (a HARD_BLOCK conflict would be the carry running on a PR head it never resolved).
if [ "$P2MODE" = full ]; then
_ha="$P2/run-ship-head-absent.out"
_hac="$(grep -c 'HARD_BLOCK conflict' "$_ha")" || _hac=0
_hau="$(grep -c '^CARRY: HARD_BLOCK underivable .*; gh fallback: PR head .* of #7 not local and not fetchable$' "$_ha")" || _hau=0
if [ "$_hac" = 0 ] && [ "$_hau" = 1 ]; then
  ok "head-absent: one underivable line naming PR #7's head as not local and not fetchable, and no HARD_BLOCK conflict line"
else
  bad "head-absent: ${_hac} HARD_BLOCK conflict line(s) (want 0) and ${_hau} not-local underivable line(s) (want 1) in $_ha"
fi
fi

# WORKING-TREE WORLDS, each a copy of one `dirt` world (the carry shape plus a `same.md` that
# origin/main never changes). $GL lies under the state dir and origin/main changes it; $ESC lies
# outside the state dir and origin/main changes it. Each world records its refs before the run in
# <world>.T (sprint tip), <world>.M (local main) and <world>.R (a pre-seeded retro ref).
#   dw-log      unstaged change to $GL (hook dirt)       -> bookkeeping commit, carried; exit 0
#   dw-staged   the same change staged, worktree at HEAD -> the same, with the staged bytes
#   dw-out      unstaged $ESC and $GL changes, docs/two.md staged only (worktree at HEAD)
#                                                        -> HARD_BLOCK dirty naming $ESC and docs/two.md; nothing moved
#   dw-near     unstaged same.md, local main one behind  -> exit 0, dirt kept, local main unmoved
#   dw-div      local main diverged from origin/main     -> exit 0, local main unmoved
#   dw-rerun    ai-dlc/retro/sprint-900 already exists   -> HARD_BLOCK landing; no pick ran
#   dw-wip      HEAD is a branch `wip` at the sprint tip, unstaged $GL change -> no bookkeeping
#               commit off the sprint branch: HARD_BLOCK dirty naming $GL; no branch moved
#   dw-det      HEAD detached at the sprint tip, the sprint argument that sha, unstaged $GL change
#               -> no bookkeeping commit on a detached HEAD: HARD_BLOCK dirty naming $GL
#   dw-ff      its own world (ffdirt, built below): the sprint landed by fast-forward
build dirt
_dclone() { # <world>: copy the dirt world and record its refs
  mkdir -p "$P2/$1" && cp -R "$P2/dirt/clone" "$P2/$1/clone" \
    || { echo "FIXTURE ERROR: could not copy the dirt world to $1" >&2; exit 2; }
  cp "$P2/dirt.landed" "$P2/$1.landed"; cp "$P2/dirt.rows" "$P2/$1.rows"; cp "$P2/dirt.ghrc" "$P2/$1.ghrc"
}
_drefs() { # <world>: record the refs the arms compare after the run
  local c="$P2/$1/clone"
  git -C "$c" rev-parse "$SB" > "$P2/$1.T"; git -C "$c" rev-parse main > "$P2/$1.M"
  git -C "$c" rev-parse -q --verify refs/heads/ai-dlc/retro/sprint-900 > "$P2/$1.R" || : > "$P2/$1.R"
  git -C "$c" for-each-ref --format='%(refname) %(objectname)' refs/heads > "$P2/$1.H"
}
for _w in dw-log dw-staged dw-out dw-near dw-div dw-rerun dw-wip; do _dclone "$_w"; done
printf 'DIRT-LOG\n' >> "$P2/dw-log/clone/$GL"
( cd "$P2/dw-staged/clone" && printf 'DIRT-STAGED\n' >> "$GL" && git add "$GL" && git show "HEAD:$GL" > "$GL" ) \
  || { echo "FIXTURE ERROR: dw-staged seed failed" >&2; exit 2; }
printf 'DIRT-ESC\n' >> "$P2/dw-out/clone/$ESC"; printf 'DIRT-OUTLOG\n' >> "$P2/dw-out/clone/$GL"
( cd "$P2/dw-out/clone" && printf 'DIRT-TWO\n' >> docs/two.md && git add docs/two.md && git show HEAD:docs/two.md > docs/two.md ) \
  || { echo "FIXTURE ERROR: dw-out seed failed" >&2; exit 2; }
printf 'DIRT-NEAR\n' >> "$P2/dw-near/clone/same.md"
git -C "$P2/dw-near/clone" branch -q -f main origin/main~1
( cd "$P2/dw-div/clone" && git checkout -q main && git reset -q --hard origin/main~1 && echo L > l.txt && git add l.txt \
  && git commit -q -m "local main only" && git checkout -q "$SB" ) || { echo "FIXTURE ERROR: dw-div seed failed" >&2; exit 2; }
git -C "$P2/dw-rerun/clone" branch -q ai-dlc/retro/sprint-900 origin/main
git -C "$P2/dw-wip/clone" checkout -q -b wip; printf 'DIRT-WIP\n' >> "$P2/dw-wip/clone/$GL"
for _w in dw-log dw-staged dw-out dw-near dw-div dw-rerun dw-wip; do _drefs "$_w"; done
if [ -n "$(git -C "$P2/dw-staged/clone" diff --name-only HEAD)" ] || [ "$(git -C "$P2/dw-staged/clone" diff --cached --name-only HEAD)" != "$GL" ] \
   || [ -z "$(git -C "$P2/dw-log/clone" diff --name-only HEAD origin/main -- "$GL")" ] \
   || [ "$(git -C "$P2/dw-out/clone" diff --name-only HEAD origin/main -- "$ESC" docs/two.md | grep -c .)" != 2 ] \
   || [ "$(git -C "$P2/dw-out/clone" diff --name-only HEAD -- docs)" != "$ESC" ] \
   || [ "$(git -C "$P2/dw-out/clone" diff --cached --name-only HEAD -- docs)" != docs/two.md ] \
   || [ -n "$(git -C "$P2/dw-near/clone" diff --name-only HEAD origin/main -- same.md)" ] \
   || [ "$(git -C "$P2/dw-near/clone" rev-parse main)" = "$(git -C "$P2/dw-near/clone" rev-parse origin/main)" ] \
   || git -C "$P2/dw-div/clone" merge-base --is-ancestor main origin/main \
   || git -C "$P2/dw-div/clone" merge-base --is-ancestor origin/main main \
   || [ "$(cat "$P2/dw-rerun.R")" != "$(git -C "$P2/dw-rerun/clone" rev-parse origin/main)" ] \
   || [ "$(git -C "$P2/dw-wip/clone" symbolic-ref -q --short HEAD)" != wip ]; then
  echo "FIXTURE ERROR: the working-tree worlds do not hold the relations their arms are written against." >&2
  exit 2
fi
_dw() { # <world> -> "<rc> <token>"; the run's output is $P2/run-ship-<world>.out
  local t; t="$(run_block ship "$1")"; printf '%s %s' "$(cat "$P2/run-ship-$1.rc")" "$t"
}
_hd() { git -C "$P2/run-ship-$1" symbolic-ref -q --short HEAD || echo detached; }
_rref() { git -C "$P2/run-ship-$1" rev-parse -q --verify refs/heads/ai-dlc/retro/sprint-900 || echo none; }
_bk() { grep -cE '^BOOKKEEPING [0-9a-f]{40} 1 path\(s\)$' "$P2/run-ship-$1.out" || :; }
for _w in dw-log dw-staged; do
  _v="$(_dw "$_w")"; _m="DIRT-LOG"; [ "$_w" = dw-staged ] && _m="DIRT-STAGED"
  _g="$(git -C "$P2/run-ship-$_w" show "HEAD:$GL" 2>/dev/null | grep -c "^$_m\$")" || _g=0
  if [ "$_v" = "0 n3/0/y/2/n/y/-" ] && [ "$(_bk "$_w")" = 1 ] && [ "$_g" = 1 ] && [ "$(_hd "$_w")" = ai-dlc/retro/sprint-900 ]; then
    ok "$_w: tracked dirt in the state dir at a path origin/main changes is committed as one BOOKKEEPING commit and carried: exit 0, 3 commits carried, the dirty bytes on the retro branch"
  else
    bad "$_w: want [0 n3/0/y/2/n/y/-], 1 BOOKKEEPING line, $_m on the retro branch's $GL, HEAD the retro branch; got [$_v], $(_bk "$_w") BOOKKEEPING, $_g marker, HEAD $(_hd "$_w"): $(tr '\n' ' ' < "$P2/run-ship-$_w.out" | head -c 600)"
  fi
done
_v="$(_dw dw-out)"; _o="$P2/run-ship-dw-out.out"; _tw="$(cli2 dw-out)"
if [ "${_v%%/*}" = "2 HB-dirty" ] && [ "$_tw" = same ] && grep -qxF "DIRTY $ESC" "$_o" && grep -qxF "DIRTY docs/two.md" "$_o" && [ "$(grep -c '^DIRTY ' "$_o")" = 2 ] \
   && [ "$(grep -c '^CARRY: ' "$_o")" = 1 ] && [ "$(_bk dw-out)" = 0 ] && [ "$(_rref dw-out)" = none ] && [ "$(_hd dw-out)" = "$SB" ] \
   && [ "$(git -C "$P2/run-ship-dw-out" rev-parse "$SB")" = "$(cat "$P2/dw-out.T")" ] && grep -q '^DIRT-OUTLOG$' "$P2/run-ship-dw-out/$GL"; then
  ok "dw-out: tracked dirt outside the state dir at a path origin/main changes is refused, unstaged or staged only: exit 2, one HARD_BLOCK dirty line, DIRTY $ESC and docs/two.md and no state-dir path, no bookkeeping commit, no retro branch, HEAD and the sprint tip unmoved"
else
  bad "dw-out: want exit 2 HB-dirty, DIRTY $ESC and docs/two.md only, no BOOKKEEPING, no retro ref, HEAD $SB at its tip; got [$_v], retro ref $(_rref dw-out), HEAD $(_hd dw-out), cli twin p2-dw-out-cli: $_tw: $(tr '\n' ' ' < "$_o" | head -c 600)"
fi
for _w in dw-near dw-div; do
  _v="$(_dw "$_w")"; _k=y
  [ "$_w" = dw-near ] && { grep -q '^DIRT-NEAR$' "$P2/run-ship-$_w/same.md" || _k=n; }
  if [ "$_v" = "0 n2/0/y/2/n/y/-" ] && [ "$_k" = y ] && [ "$(git -C "$P2/run-ship-$_w" rev-parse main)" = "$(cat "$P2/$_w.M")" ]; then
    ok "$_w: exit 0, the retro branch cut from origin/main carries 2 commits, local main is not moved, and any dirt at a path origin/main does not change is kept"
  else
    bad "$_w: want [0 n2/0/y/2/n/y/-], local main at $(cat "$P2/$_w.M"), dirt kept=$_k; got [$_v], main $(git -C "$P2/run-ship-$_w" rev-parse main): $(tr '\n' ' ' < "$P2/run-ship-$_w.out" | head -c 600)"
  fi
done
_v="$(_dw dw-rerun)"
if [ "${_v%%/*}" = "2 HB-landing" ] && [ "$(_hd dw-rerun)" = "$SB" ] && [ "$(_rref dw-rerun)" = "$(cat "$P2/dw-rerun.R")" ] \
   && [ "$(git -C "$P2/run-ship-dw-rerun" rev-parse "$SB")" = "$(cat "$P2/dw-rerun.T")" ]; then
  ok "dw-rerun: a retro branch that already exists stops the cut: exit 2, HARD_BLOCK landing, HEAD still the sprint branch, no pick ran"
else
  bad "dw-rerun: want exit 2 HB-landing with HEAD $SB and the retro ref unmoved; got [$_v], HEAD $(_hd dw-rerun), retro ref $(_rref dw-rerun): $(tr '\n' ' ' < "$P2/run-ship-dw-rerun.out" | head -c 600)"
fi
_v="$(_dw dw-wip)"; _o="$P2/run-ship-dw-wip.out"
_hn="$(git -C "$P2/run-ship-dw-wip" for-each-ref --format='%(refname) %(objectname)' refs/heads)"
if [ "${_v%%/*}" = "2 HB-dirty" ] && grep -qxF "DIRTY $GL" "$_o" && [ "$(grep -c '^DIRTY ' "$_o")" = 1 ] \
   && [ "$(grep -c '^CARRY: ' "$_o")" = 1 ] && [ "$(_bk dw-wip)" = 0 ] && [ "$_hn" = "$(cat "$P2/dw-wip.H")" ] \
   && [ "$(_hd dw-wip)" = wip ] && grep -q '^DIRT-WIP$' "$P2/run-ship-dw-wip/$GL"; then
  ok "dw-wip: on a HEAD that is not the sprint branch, state-dir dirt at a path origin/main changes is refused: exit 2, one HARD_BLOCK dirty line, DIRTY $GL, no bookkeeping commit, no branch moved or created"
else
  bad "dw-wip: want exit 2 HB-dirty, DIRTY $GL only, no BOOKKEEPING, every branch unmoved, HEAD wip; got [$_v], $(_bk dw-wip) BOOKKEEPING, HEAD $(_hd dw-wip), branches [$_hn] vs [$(cat "$P2/dw-wip.H")]: $(tr '\n' ' ' < "$_o" | head -c 600)"
fi
# dw-det: HEAD detached at the sprint tip and the sprint argument given as that sha.
_dclone dw-det; git -C "$P2/dw-det/clone" checkout -q --detach; printf 'DIRT-DET\n' >> "$P2/dw-det/clone/$GL"
_dt="$(git -C "$P2/dw-det/clone" rev-parse HEAD)"; _drefs dw-det
if [ -z "$_dt" ] || [ "$_dt" != "$(cat "$P2/dw-det.T")" ] \
   || git -C "$P2/dw-det/clone" symbolic-ref -q HEAD >/dev/null || [ "$(git -C "$P2/dw-det/clone" diff --name-only HEAD)" != "$GL" ] \
   || [ -z "$(git -C "$P2/dw-det/clone" diff --name-only HEAD origin/main -- "$GL")" ]; then
  echo "FIXTURE ERROR: the dw-det world does not hold the relations its arm is written against." >&2
  exit 2
fi
_dk="$(run_block det dw-det "$_dt")"; _d="$P2/run-det-dw-det"; _o="$_d.out"; _v="$(cat "$_d.rc") $_dk"
_hn="$(git -C "$_d" for-each-ref --format='%(refname) %(objectname)' refs/heads)"
_nb="$(git -C "$_d" log --all --reflog --grep=bookkeeping --format=%H | grep -c .)" || _nb=0
if [ "${_v%%/*}" = "2 HB-dirty" ] && grep -qxF "DIRTY $GL" "$_o" && [ "$(grep -c '^DIRTY ' "$_o")" = 1 ] \
   && [ "$(grep -c '^CARRY: ' "$_o")" = 1 ] && [ "$(grep -c '^BOOKKEEPING ' "$_o")" = 0 ] && [ "$_nb" = 0 ] \
   && [ "$_hn" = "$(cat "$P2/dw-det.H")" ] && [ "$(git -C "$_d" rev-parse HEAD)" = "$_dt" ] \
   && ! git -C "$_d" symbolic-ref -q HEAD >/dev/null && grep -q '^DIRT-DET$' "$_d/$GL"; then
  ok "dw-det: on a detached HEAD named by its sha as the sprint argument, state-dir dirt at a path origin/main changes is refused: exit 2, one HARD_BLOCK dirty line, DIRTY $GL, no bookkeeping commit in any ref or reflog, no branch moved or created, HEAD still detached at the tip"
else
  bad "dw-det: want exit 2 HB-dirty, DIRTY $GL only, no BOOKKEEPING, 0 bookkeeping commits in refs and reflog, every branch unmoved, HEAD detached at $_dt; got [$_v], $_nb bookkeeping commit(s), HEAD $(git -C "$_d" rev-parse HEAD), branches [$_hn] vs [$(cat "$P2/dw-det.H")]: $(tr '\n' ' ' < "$_o" | head -c 600)"
fi
# dw-ff: the sprint landed by fast-forward (its tip is on origin/main, no sprint-merge record, gh
# lists no merged PR) and origin/main then changed $GL; an unstaged $GL change on the sprint branch
# -> the bookkeeping commit is the one commit carried, past the pre-commit tip as PR head; exit 0
build ffdirt
printf 'DIRT-FF\n' >> "$P2/ffdirt/clone/$GL"
_ft="$(git -C "$P2/ffdirt/clone" rev-parse "$SB")"
if ! git -C "$P2/ffdirt/clone" merge-base --is-ancestor "$SB" origin/main \
   || [ -z "$(git -C "$P2/ffdirt/clone" diff --name-only HEAD origin/main -- "$GL")" ] \
   || [ "$(git -C "$P2/ffdirt/clone" diff --name-only HEAD)" != "$GL" ]; then
  echo "FIXTURE ERROR: the dw-ff world does not hold the relations its arm is written against." >&2
  exit 2
fi
_v="$(_dw ffdirt)"; _o="$P2/run-ship-ffdirt.out"
_g="$(git -C "$P2/run-ship-ffdirt" show "HEAD:$GL" 2>/dev/null | grep -cxE 'TRUNK|DIRT-FF')" || _g=0
if [ "$_v" = "0 n1/0/y/0/n/y/-" ] && [ "$(_bk ffdirt)" = 1 ] && [ "$_g" = 2 ] \
   && grep -qxF "CARRY: 1 commit(s) past PR head $_ft (the sprint tip before the bookkeeping commit, already on origin/main) carried onto the retro branch" "$_o"; then
  ok "dw-ff: a sprint landed by fast-forward with state-dir dirt at a path origin/main changes carries exactly its bookkeeping commit past the pre-commit tip: exit 0, 1 commit carried, the dirty bytes on the retro branch"
else
  bad "dw-ff: want [0 n1/0/y/0/n/y/-], 1 BOOKKEEPING line, TRUNK and DIRT-FF in the retro branch's $GL, the CARRY line naming PR head $_ft as the pre-commit tip; got [$_v], $(_bk ffdirt) BOOKKEEPING, $_g markers: $(tr '\n' ' ' < "$_o" | head -c 600)"
fi

fi

# ============================================================================
# PART 3 — retro.md 7a-post step 1's LAND. After the retro PR merges, 7a-post rotates the
# merge-sensitive records ON THE TRUNK, and 7a never relies on `gh pr merge` having switched the
# checkout. The fenced block that opens with `# retro 7a-post step 1: land on the merged trunk`
# fetches, checks out main and fast-forwards it, and then asserts HEAD is the BRANCH main; it
# prints `LAND: main at origin/main` or a `LAND: HARD_BLOCK` naming the worktree holding main.
# retro-close.sh's `land` is asked in process of the loaded engine copy (rc_main), cwd and root a clone of a
# `file://` remote whose main gained the merged retro commit AFTER the clone was taken.
#
# FOUR WORLDS:
#   land-ok        HEAD on the retro branch, local main behind origin/main -> lands, HEAD = main
#   land-wt        main is checked out in a LINKED worktree inside the world -> the checkout
#                  refuses; HARD_BLOCK naming that worktree, HEAD still the retro branch
#   land-diverged  local main carries a commit origin/main lacks -> the fast-forward refuses;
#                  HARD_BLOCK naming no worktree (main is held by the clone itself, filtered out)
#   land-tag       no branch main, a TAG main -> checkout detaches and the fast-forward SUCCEEDS;
#                  only the branch check refuses it, and no worktree holds a branch main
#
# TOKEN: <land>/<head>/<at>/<wt>/<rc>
#   land  ok | HB | NONE (no LAND: line) | OTHER[<line>]; more than one LAND: line appends +L<n>
#   head  main | retro | detached | other      (git symbolic-ref -q --short HEAD after the block)
#   at    y if HEAD is origin/main's commit
#   rc    the block's own exit: 0 | nz (every HARD_BLOCK line must end the block non-zero)
#   wt    the HARD_BLOCK's worktree: holder (the linked worktree) | self (the clone, which the
#         block must NOT name: it filters its own worktree out) | none |
#         other; - when no HARD_BLOCK line names one
# ============================================================================
echo
echo "retro-branch-behind-main: part 3 — retro.md 7a-post step 1 land (subject $RETRO)"

extract_land() { # <ignored> -> retro-close.sh's text behind `set -- land`, read by the shape checks only and never started
  [ "$RETRO_CLOSE" = /dev/null ] && return 0
  printf 'set -- land\n'; cat "$RETRO_CLOSE"
}
land_shape_ok() { # <retro.md>: exactly one comment-anchored LAND block printing both outcomes
  local n; n="$(grep -c '^# retro 7a-post step 1: land on the merged trunk$' "$RETRO_CLOSE")" || n=0
  case "$n:$(extract_land "$1")" in 1:*'LAND: main at origin/main'*'LAND: HARD_BLOCK'*) return 0 ;; esac
  return 1
}
# An ABSENT LAND block (subject_state: no comment and no LAND: token) is PENDING. A PRESENT one that
# is not exactly one comment-anchored block printing both outcomes is BROKEN, and FAILs, exit 1.
LBLOCK="$(extract_land "$RETRO")"
if [ "$ST_LAND" = absent ]; then
  pending "part 3" "the 7a-post step 1 LAND block (no '# retro 7a-post step 1:' comment and no LAND: token)" \
    "the worlds land-ok land-wt land-diverged land-tag are not asserted" 1
else
_ln="$(grep -c '^# retro 7a-post step 1: land on the merged trunk$' "$RETRO_CLOSE")" || _ln=0
if ! land_shape_ok "$RETRO"; then
    echo "  FAIL  retro.md carries a LAND marker but ${_ln} '# retro 7a-post step 1: land on the merged trunk' block(s), not exactly one printing both LAND outcomes — a present subject that is broken is a finding, not PENDING" >&2
    echo "retro-branch-behind-main: FAIL (part 3 subject broken)" >&2
    exit 1
fi

P3="$WORK/p3"; mkdir -p "$P3"
RB=ai-dlc/retro/sprint-900
build_land() { # <world> -> $P3/<world>/{src,remote.git,clone[,holder]}
  local w="$1" s="$P3/$1/src" cl="$P3/$1/clone"
  mkdir -p "$s"
  git -c init.defaultBranch=main init -q "$s" || { echo "FIXTURE ERROR: part 3 init failed ($w)" >&2; exit 2; }
  git -C "$s" config user.email f@example.com; git -C "$s" config user.name Fixture
  git -C "$s" config commit.gpgsign false
  echo c1 > "$s/a.txt"; git -C "$s" add -A && git -C "$s" commit -q -m C1
  git clone -q --bare "$s" "$P3/$w/remote.git" 2>/dev/null || { echo "FIXTURE ERROR: part 3 bare clone failed ($w)" >&2; exit 2; }
  git clone -q "file://$P3/$w/remote.git" "$cl" 2>/dev/null || { echo "FIXTURE ERROR: part 3 clone failed ($w)" >&2; exit 2; }
  git -C "$cl" config user.email f@example.com; git -C "$cl" config user.name Fixture
  git -C "$cl" config commit.gpgsign false
  if [ "$w" = land-diverged ]; then
    echo local > "$cl/local.txt"; git -C "$cl" add -A && git -C "$cl" commit -q -m "local main only"
  fi
  git -C "$cl" checkout -q -b "$RB"
  echo retro > "$cl/retro.txt"; git -C "$cl" add -A && git -C "$cl" commit -q -m "retro work"
  case "$w" in
    land-wt)  git -C "$cl" worktree add -q "$P3/$w/holder" main 2>/dev/null || { echo "FIXTURE ERROR: part 3 worktree add failed" >&2; exit 2; } ;;
    land-tag) git -C "$cl" branch -q -D main && git -C "$cl" tag main "$(git -C "$cl" rev-parse origin/main)" \
                || { echo "FIXTURE ERROR: part 3 could not replace branch main by a tag" >&2; exit 2; } ;;
  esac
  # The retro PR merges on the REMOTE after the clone: the clone's main is behind origin's.
  echo merged > "$s/retro.txt"; git -C "$s" add -A && git -C "$s" commit -q -m "retro (squashed)"
  git -C "$P3/$w/remote.git" fetch -q "$s" +main:main 2>/dev/null || { echo "FIXTURE ERROR: part 3 remote advance failed ($w)" >&2; exit 2; }
}
WORLDS3="land-ok land-wt land-diverged land-tag"
NW3="$(wc -w <<<"$WORLDS3")"
for w in $WORLDS3; do build_land "$w"; done
# _ff <world> -> the exit codes of `merge-base --is-ancestor main origin/main` and of the reverse,
# read in a PROBE COPY that has fetched the advanced remote (the world itself never fetches before
# the block does). Exit 0/1 only: a 128 (an unresolvable sha) is a refusal, never "diverged".
_ff() {
  local p="$P3/ffprobe-$1" a b
  cp -R "$P3/$1/clone" "$p" && git -C "$p" fetch -q origin 2>/dev/null || { printf 'nofetch'; return; }
  git -C "$p" merge-base --is-ancestor main origin/main 2>/dev/null; a=$?
  git -C "$p" merge-base --is-ancestor origin/main main 2>/dev/null; b=$?
  printf '%s/%s' "$a" "$b"
}
# land-ok's main fast-forwards (0/1) and land-diverged's main neither contains nor is contained (1/1).
_ffok="$(_ff land-ok)"; _ffdv="$(_ff land-diverged)"
if [ "$(git -C "$P3/land-ok/clone" symbolic-ref -q --short HEAD)" != "$RB" ] \
   || [ "$(git -C "$P3/land-wt/holder" symbolic-ref -q --short HEAD)" != main ] \
   || git -C "$P3/land-tag/clone" show-ref -q --verify refs/heads/main \
   || ! git -C "$P3/land-tag/clone" show-ref -q --verify refs/tags/main \
   || [ "$_ffok" != 0/1 ] || [ "$_ffdv" != 1/1 ]; then
  echo "FIXTURE ERROR: the part 3 worlds do not hold the relations the arms are written against (fast-forward probe: land-ok $_ffok want 0/1, land-diverged $_ffdv want 1/1)." >&2
  exit 2
fi

# run_land <tag> <world> -> token: `land` asked in process of the loaded engine copy, cwd and root the world's clone
run_land() {
  local tag="$1" w="$2" d out line ld hd at wt nl p rc
  d="$P3/run-$tag-$w"
  cp -R "$P3/$w" "$d" || { echo "FIXTURE ERROR: could not copy world $w" >&2; exit 2; }
  # cp -R leaves the linked worktree's admin files naming the ORIGINAL paths; re-link the copy.
  if [ -d "$d/holder" ]; then
    git -C "$d/clone" worktree repair "$d/holder" >/dev/null 2>&1 \
      && [ "$(git -C "$d/holder" rev-parse --git-common-dir 2>/dev/null)" = "$(cd "$d/clone/.git" && pwd -P)" ] \
      || { echo "FIXTURE ERROR: could not re-link the copied worktree of world $w" >&2; exit 2; }
  fi
  ( cd "$d/clone" && AI_DLC_PROJECT_ROOT="$d/clone" PATH="$FARM" inproc_run "$T5/retro-close.sh" rc_main land ) > "$d.o" 2> "$d.e"; rc=$?
  out="$(cat "$d.o" "$d.e")"
  [ "$rc" = 0 ] || rc=nz
  printf '%s\n' "$out" > "$d.out"
  line="$(grep -m1 '^LAND: ' <<<"$out")"
  case "$line" in
    "LAND: main at origin/main") ld=ok ;;
    "LAND: HARD_BLOCK — not on main at origin/main; main is checked out in worktree: "*) ld=HB ;;
    "") ld=NONE ;;
    *)  ld="OTHER[$line]" ;;
  esac
  nl="$(grep -c '^LAND: ' <<<"$out")" || nl=0
  [ "$nl" -gt 1 ] && ld="$ld+L$nl"
  case "$(git -C "$d/clone" symbolic-ref -q --short HEAD)" in
    main) hd=main ;; "$RB") hd=retro ;; "") hd=detached ;; *) hd=other ;;
  esac
  if [ "$(git -C "$d/clone" rev-parse HEAD)" = "$(git -C "$d/clone" rev-parse origin/main)" ]; then at=y; else at=n; fi
  wt="-"
  if [ "$ld" = HB ]; then
    p="${line#*main is checked out in worktree: }"
    if [ "$p" = none ]; then wt=none
    elif [ -d "$d/holder" ] && [ "$p" = "$(cd "$d/holder" && pwd -P)" ]; then wt=holder
    elif [ "$p" = "$(cd "$d/clone" && pwd -P)" ]; then wt=self
    else wt=other; fi
  fi
  printf '%s/%s/%s/%s/%s' "$ld" "$hd" "$at" "$wt" "$rc"
}
# battery3 <retro.md copy> <tag> [worlds] -> one token per world driven
battery3() {
  local tag="$2" worlds="${3:-$WORLDS3}" t="" w
  for w in $WORLDS3; do
    case " $worlds " in *" $w "*) ;; *) continue ;; esac
    t="$t $w:$(run_land "$tag" "$w")"
  done
  printf '%s' "${t# }"
}

EXPECTED3="land-ok:ok/main/y/-/0 land-wt:HB/retro/n/holder/nz land-diverged:HB/main/n/none/nz land-tag:HB/detached/y/none/nz"
GOT3="$(battery3 "$RETRO" ship)"
if [ "$GOT3" = "$EXPECTED3" ]; then
  ok "part 3, ${NW3} worlds: the LAND block lands a retro-branch checkout on main at origin/main, and refuses with a HARD_BLOCK naming the holder when main is checked out in another worktree, naming the clone when main cannot fast-forward, and naming none when main is a tag (where the fast-forward itself succeeded on a detached HEAD)"
else
  bad "part 3 battery: expected [$EXPECTED3], got [$GOT3]"
fi
fi

# ============================================================================
# PART 3b — LAND over hook dirt. The session's hooks append to `_bmad-output/compaction-log.md` and rewrite
# `_bmad-output/pipeline-snapshot.md` while land runs, and `git checkout main` refused on them. land sets a
# dirty hook-written file aside (the partition `pipeline-state-paths.json`, seeded into each world's
# .claude/schemas/), lands, and restores it; any other dirty path that the checkout must replace keeps the
# refusal. Each world: one retro-branch clone whose local main is behind a file:// origin that gained the squash.
#
# SIX WORLDS, one in-process run each, under one farm (part 3's tools plus jq date mkdir cp cmp rm, which the set-aside
# needs; without jq the partition is unreadable and every world would read as today's refusal):
#   hd-log      the log differs HEAD vs main (main appended M), dirty with H -> lands; main's log + H; beside
#               it notes.txt is dirty but equal on HEAD, main and origin/main, so not in D: carried, still n-wip
#   hd-snap     the snapshot differs HEAD vs local main, origin/main's blob == HEAD's, dirty -> verbatim
#   hd-nonhook  notes.txt (not hook-written) differs and is dirty, beside a dirty log -> today's refusal,
#               both files untouched, nothing set aside
#   hd-grow     as hd-log with main == HEAD, and origin's upload-pack stub appends G to the log during the
#               second fetch, i.e. after the set-aside and before the checkout -> HARD_BLOCK hook-dirt, still on
#               the retro branch, the log = the working copy + G
#   hd-rewrite  main appended M to the log and the working log is rewritten (HEAD's blob is no prefix of it)
#               -> today's refusal, the log untouched, nothing set aside
#   hd-lock     as hd-log with main == HEAD and .git/index.lock held, so the per-file reset fails -> HARD_BLOCK
#               naming the set-aside, the log untouched (not written twice), the restore list empty (nothing)
#
# TOKEN: <land>/<head>/<bytes>/<how>/<rc>
#   land   ok | HB (the worktree HARD_BLOCK) | HBD (the hook-dirt HARD_BLOCK) | HBA (the set-aside failed) |
#          NONE | OTHER[<line>]
#   head   main | retro | other;  bytes y when every file the world names has its expected bytes
#   how    the LAND-HOOK-DIRT: set aside line's list, `_bmad-output/` dropped, a space as `=`; - when absent
# ============================================================================
echo
echo "retro-branch-behind-main: part 3b — LAND over hook dirt (subject $RETRO_CLOSE)"
if [ "$ST_LAND" = absent ] || [ "$ST_HOOKDIRT" = absent ]; then
  pending "part 3b" "the LAND-HOOK-DIRT set-aside in retro-close.sh land" "the worlds hd-log hd-snap hd-nonhook hd-grow hd-rewrite hd-lock are not asserted" 1
else
P3B="$WORK/p3b"; mkdir -p "$P3B"
FARM3B="$P3B/farm"; mkdir -p "$FARM3B"
for t in bash git awk grep sed cat dirname basename head tail tr cut sort jq date mkdir cp cmp rm; do
  _tp="$(command -v "$t")" || { echo "FIXTURE ERROR: declared tool $t is not on PATH" >&2; exit 2; }
  ln -s "$_tp" "$FARM3B/$t"
done
HD_SCHEMA="$SCHEMAS/pipeline-state-paths.json"
[ -f "$HD_SCHEMA" ] || { echo "FIXTURE ERROR: $HD_SCHEMA not found" >&2; exit 2; }
cat > "$P3B/upstub.sh" <<STUB
#!$BASH
# origin's upload-pack: once the set-aside exists, a hook appends G to the log, once.
d="\$(pwd)"
if [ -d "\$d/.git/ai-dlc-land-hook-dirt" ] && [ ! -e "\$d/.git/hd-grew" ]; then
  printf 'G\n' >> "\$d/_bmad-output/compaction-log.md"; : > "\$d/.git/hd-grew"
fi
exec git upload-pack "\$@"
STUB
chmod +x "$P3B/upstub.sh"
build_hd() { # <world> -> $P3B/<world>/{src,remote.git,clone}
  local w="$1" s="$P3B/$1/src" cl="$P3B/$1/clone" mainlog
  mkdir -p "$s/_bmad-output"
  git -c init.defaultBranch=main init -q "$s" || { echo "FIXTURE ERROR: part 3b init failed ($w)" >&2; exit 2; }
  git -C "$s" config user.email f@example.com; git -C "$s" config user.name Fixture
  git -C "$s" config commit.gpgsign false
  printf 'L1\n' > "$s/_bmad-output/compaction-log.md"; printf 'snap1\n' > "$s/_bmad-output/pipeline-snapshot.md"
  printf 'n1\n' > "$s/notes.txt"
  git -C "$s" add -A && git -C "$s" commit -q -m C1
  git clone -q --bare "$s" "$P3B/$w/remote.git" 2>/dev/null || { echo "FIXTURE ERROR: part 3b bare clone failed ($w)" >&2; exit 2; }
  git clone -q "file://$P3B/$w/remote.git" "$cl" 2>/dev/null || { echo "FIXTURE ERROR: part 3b clone failed ($w)" >&2; exit 2; }
  git -C "$cl" config user.email f@example.com; git -C "$cl" config user.name Fixture
  git -C "$cl" config commit.gpgsign false
  git -C "$cl" checkout -q -b "$RB"
  case "$w" in
    hd-snap)    printf 'snap2\n' > "$cl/_bmad-output/pipeline-snapshot.md" ;;
    hd-nonhook) printf 'n2\n' > "$cl/notes.txt"; printf 'L1\nL2\n' > "$cl/_bmad-output/compaction-log.md" ;;
    *)          printf 'L1\nL2\n' > "$cl/_bmad-output/compaction-log.md" ;;
  esac
  git -C "$cl" add -A && git -C "$cl" commit -q -m "retro work"
  # The squash lands on the remote after the clone; in hd-log main's log carries one more line than HEAD's.
  cp "$cl/_bmad-output/compaction-log.md" "$cl/_bmad-output/pipeline-snapshot.md" "$s/_bmad-output/"
  cp "$cl/notes.txt" "$s/notes.txt"
  case "$w" in hd-log|hd-rewrite) printf 'M\n' >> "$s/_bmad-output/compaction-log.md" ;; esac
  echo merged > "$s/retro.txt"; git -C "$s" add -A && git -C "$s" commit -q -m "retro (squashed)"
  git -C "$P3B/$w/remote.git" fetch -q "$s" +main:main 2>/dev/null || { echo "FIXTURE ERROR: part 3b remote advance failed ($w)" >&2; exit 2; }
  # the dirt
  case "$w" in
    hd-snap)    printf 'snap3 rewritten\n' > "$cl/_bmad-output/pipeline-snapshot.md" ;;
    hd-nonhook) printf 'n-dirty\n' > "$cl/notes.txt"; printf 'H\n' >> "$cl/_bmad-output/compaction-log.md" ;;
    hd-rewrite) printf 'X-rewritten\n' > "$cl/_bmad-output/compaction-log.md" ;;
    *)          printf 'H\n' >> "$cl/_bmad-output/compaction-log.md" ;;
  esac
  [ "$w" = hd-log ] && printf 'n-wip\n' > "$cl/notes.txt"
  [ "$w" = hd-grow ] && git -C "$cl" config remote.origin.uploadpack "$P3B/upstub.sh"
  mkdir -p "$cl/.claude/schemas" && cp "$HD_SCHEMA" "$cl/.claude/schemas/"
  case "$w" in
    hd-log)     printf 'L1\nL2\nM\nH\n' ;;
    hd-snap)    printf 'snap3 rewritten\n' ;;
    hd-rewrite) printf 'X-rewritten\n' ;;
    *)          printf 'L1\nL2\nH\n' ;;
  esac > "$P3B/$w.want"
  [ "$w" = hd-grow ] && printf 'G\n' >> "$P3B/$w.want"
  # A world that cannot express the defect: HEAD on the retro branch, the hook file tracked and dirty.
  [ "$(git -C "$cl" symbolic-ref -q --short HEAD)" = "$RB" ] && [ -n "$(git -C "$cl" status --porcelain --untracked-files=no)" ] \
    && PATH="$FARM3B" command -v jq >/dev/null 2>&1 \
    || { echo "FIXTURE ERROR: part 3b world $w does not hold the relations the arms are written against" >&2; exit 2; }
  [ "$w" = hd-lock ] && : > "$cl/.git/index.lock"
  return 0
}
WORLDS3B="hd-log hd-snap hd-nonhook hd-grow hd-rewrite hd-lock"
for w in $WORLDS3B; do build_hd "$w"; done
run_hd() { # <world> -> token: `land` asked in process of the loaded engine copy, cwd and root the world's clone
  local w="$1" d out line ld hd by how rc
  d="$P3B/run-$w"
  cp -R "$P3B/$w" "$d" || { echo "FIXTURE ERROR: could not copy world $w" >&2; exit 2; }
  ( cd "$d/clone" && AI_DLC_PROJECT_ROOT="$d/clone" PATH="$FARM3B" inproc_run "$T5/retro-close.sh" rc_main land ) > "$d.o" 2> "$d.e"; rc=$?
  out="$(cat "$d.o" "$d.e")"
  [ "$rc" = 0 ] || rc=nz
  printf '%s\n' "$out" > "$d.out"
  line="$(grep -m1 '^LAND: ' <<<"$out")"
  case "$line" in
    "LAND: main at origin/main") ld=ok ;;
    "LAND: HARD_BLOCK — not on main at origin/main; main is checked out in worktree: "*) ld=HB ;;
    "LAND: HARD_BLOCK hook-dirt — a hook wrote "*) ld=HBD ;;
    "LAND: HARD_BLOCK hook-dirt — could not set "*) ld=HBA ;;
    "") ld=NONE ;;
    *)  ld="OTHER[$line]" ;;
  esac
  case "$(git -C "$d/clone" symbolic-ref -q --short HEAD)" in main) hd=main ;; "$RB") hd=retro ;; *) hd=other ;; esac
  by=n
  case "$w" in
    hd-snap) cmp -s "$P3B/$w.want" "$d/clone/_bmad-output/pipeline-snapshot.md" && by=y ;;
    hd-rewrite)
      cmp -s "$P3B/$w.want" "$d/clone/_bmad-output/compaction-log.md" && [ ! -e "$d/clone/.git/ai-dlc-land-hook-dirt" ] && by=y ;;
    hd-nonhook)
      cmp -s "$P3B/$w.want" "$d/clone/_bmad-output/compaction-log.md" && [ "$(cat "$d/clone/notes.txt")" = n-dirty ] \
        && [ ! -e "$d/clone/.git/ai-dlc-land-hook-dirt" ] && by=y ;;
    hd-log)
      cmp -s "$P3B/$w.want" "$d/clone/_bmad-output/compaction-log.md" && [ "$(cat "$d/clone/notes.txt")" = n-wip ] && by=y ;;
    *) cmp -s "$P3B/$w.want" "$d/clone/_bmad-output/compaction-log.md" && by=y ;;
  esac
  how="$(grep -m1 '^LAND-HOOK-DIRT: set aside in ' <<<"$out")"
  if [ -n "$how" ]; then how="${how##*: }"; how="${how//_bmad-output\//}"; how="${how// /=}"; else how=-; fi
  printf '%s/%s/%s/%s/%s' "$ld" "$hd" "$by" "$how" "$rc"
}
GOT3B=""; for w in $WORLDS3B; do GOT3B="$GOT3B $w:$(run_hd "$w")"; done; GOT3B="${GOT3B# }"
EXPECTED3B="hd-log:ok/main/y/compaction-log.md=appended/0 hd-snap:ok/main/y/pipeline-snapshot.md=verbatim/0 hd-nonhook:HB/retro/y/-/nz hd-grow:HBD/retro/y/compaction-log.md=verbatim+hook-writes/nz hd-rewrite:HB/retro/y/-/nz hd-lock:HBA/retro/y/nothing/nz"
if [ "$GOT3B" = "$EXPECTED3B" ]; then
  ok "part 3b, 6 worlds: land sets a dirty hook-written file aside and lands, re-appending a log's own lines to main's copy and restoring a snapshot verbatim; a dirty non-hook path, and a rewritten log main also changed, keep the refusal with nothing set aside; a hook write between the set-aside and the checkout refuses with the write kept; a failed reset refuses with the file written once"
else
  bad "part 3b battery: expected [$EXPECTED3B], got [$GOT3B]"
fi
fi

# ============================================================================
# PART 4 — retro.md 7a's MERGE. `gh pr merge` exits non-zero after a remote-successful squash
# whenever its LOCAL cleanup fails, so the block decides from the PR's state on GitHub: on a
# non-zero merge exit it asks `gh pr view <n> --json state --jq .state` and only an exact MERGED
# counts. retro-close.sh's `merge 42` is asked in process of the loaded engine copy (rc_main), with the
# same gh stub (the `pr merge` and `pr view` shapes) in an empty directory: it runs no git; one CLI start
# of the copy on merge-open is the exit-1 cli twin. The view bytes are the real producer's: `MERGED` and a newline (7 bytes, captured
# read-only); a failing view prints 0 bytes to stdout and its error to stderr, at exit 1.
#
# SIX WORLDS (the state is ALWAYS read, whatever gh pr merge exits):
#   merge-ok              merge exits 0, view prints MERGED     -> merged
#   merge-exit0-open      merge exits 0, view prints OPEN       -> HARD_BLOCK OPEN (a queue took it)
#   merge-cleanup-failed  merge exits 1, view prints MERGED     -> merged (local cleanup failed)
#   merge-open            merge exits 1, view prints OPEN       -> HARD_BLOCK OPEN
#   merge-view-fails      merge exits 1, view exits 1, no bytes -> HARD_BLOCK state unreadable
#   merge-view-lowercase  merge exits 1, view prints merged     -> HARD_BLOCK merged (exact match)
#
# TOKEN: <merge>/<calls>/<rc>
#   merge  merged | merged-cleanup | HB[<reason, spaces as ->] | NONE | OTHER[<line>]; +L<n> if
#          more than one MERGE: line
#   calls  the stub's accepted calls in order (m = pr merge, v = pr view), R<n> if any refused
#   rc     the block's own exit: 0 | nz (a HARD_BLOCK must end the block non-zero)
# ============================================================================
echo
echo "retro-branch-behind-main: part 4 — retro.md 7a merge (subject $RETRO)"
extract_merge() { # <ignored> -> retro-close.sh's text behind `set -- merge '<pr-number>'`, read by the shape checks only, never started
  [ "$RETRO_CLOSE" = /dev/null ] && return 0
  printf "set -- merge '<pr-number>'\n"; cat "$RETRO_CLOSE"
}
merge_shape_ok() { # <retro.md>: exactly one comment-anchored 7a block naming <pr-number>, printing both outcomes
  local n; n="$(grep -c '^# retro 7a: merge the retro PR, then read its state from GitHub$' "$RETRO_CLOSE")" || n=0
  case "$n:$(extract_merge "$1")" in 1:*'<pr-number>'*'MERGE: merged'*'MERGE: HARD_BLOCK'*) return 0 ;; esac
  return 1
}
# ABSENT (no comment and no MERGE: token) is PENDING; PRESENT but not exactly one comment-anchored
# block naming <pr-number> and printing both outcomes is BROKEN, and FAILs, exit 1.
MBLOCK="$(extract_merge "$RETRO")"
if [ "$ST_MERGE" = absent ]; then
  pending "part 4" "the 7a MERGE block (no '# retro 7a:' comment and no MERGE: token)" \
    "the worlds merge-ok merge-exit0-open merge-cleanup-failed merge-open merge-view-fails merge-view-lowercase are not asserted" 1
else
_mn="$(grep -c '^# retro 7a: merge the retro PR, then read its state from GitHub$' "$RETRO_CLOSE")" || _mn=0
if ! merge_shape_ok "$RETRO"; then
    echo "  FAIL  retro.md carries a MERGE marker but ${_mn} '# retro 7a: merge the retro PR, then read its state from GitHub' block(s), not exactly one naming <pr-number> and printing both MERGE outcomes — a present subject that is broken is a finding, not PENDING" >&2
    echo "retro-branch-behind-main: FAIL (part 4 subject broken)" >&2
    exit 1
fi
P4="$WORK/p4"; mkdir -p "$P4"
WORLDS4="merge-ok merge-exit0-open merge-cleanup-failed merge-open merge-view-fails merge-view-lowercase"
NW4="$(wc -w <<<"$WORLDS4")"
for w in $WORLDS4; do
  mkdir -p "$P4/$w"
  : > "$P4/$w/merge.out"
  case "$w" in
    merge-ok|merge-exit0-open) printf '0' > "$P4/$w/merge.rc" ;;
    *)        printf '1' > "$P4/$w/merge.rc"; printf 'failed to run git: fatal: main is already checked out\n' > "$P4/$w/merge.err" ;;
  esac
  case "$w" in
    merge-ok|merge-cleanup-failed) printf 'MERGED\n' > "$P4/$w/view.out"; printf '0' > "$P4/$w/view.rc" ;;
    merge-exit0-open)     printf 'OPEN\n'   > "$P4/$w/view.out"; printf '0' > "$P4/$w/view.rc" ;;
    merge-open)           printf 'OPEN\n'   > "$P4/$w/view.out"; printf '0' > "$P4/$w/view.rc" ;;
    merge-view-lowercase) printf 'merged\n' > "$P4/$w/view.out"; printf '0' > "$P4/$w/view.rc" ;;
    merge-view-fails)     : > "$P4/$w/view.out"; printf '1' > "$P4/$w/view.rc"
                          printf 'GraphQL: Could not resolve to a PullRequest with the number of 42. (repository.pullRequest)\n' > "$P4/$w/view.err" ;;
  esac
done

run_merge() { # <tag> <world> -> token: `merge 42` asked in process of the loaded engine copy in an empty directory
  local tag="$1" w="$2" d out line mg nl cl rc
  d="$P4/run-$tag-$w"
  cp -R "$P4/$w" "$d" && write_gh_stub "$d" || { echo "FIXTURE ERROR: could not copy world $w" >&2; exit 2; }
  mkdir "$d/cwd"
  ( cd "$d/cwd" && AI_DLC_PROJECT_ROOT="$d/cwd" PATH="$d:$PATH" inproc_run "$T5/retro-close.sh" rc_main merge 42 ) > "$d.o" 2> "$d.e"; rc=$?
  printf '%s' "$rc" > "$d.rc"
  out="$(cat "$d.o" "$d.e")"
  [ "$rc" = 0 ] || rc=nz
  printf '%s\n' "$out" > "$d.out"
  line="$(grep -m1 '^MERGE: ' <<<"$out")"
  case "$line" in
    "MERGE: merged") mg=merged ;;
    "MERGE: merged — gh's local cleanup failed; 7a-post lands explicitly") mg=merged-cleanup ;;
    "MERGE: HARD_BLOCK failed — "*) mg="HB[$(tr ' ' '-' <<<"${line#MERGE: HARD_BLOCK failed — }")]" ;;
    "") mg=NONE ;;
    *)  mg="OTHER[$(tr ' ' '-' <<<"$line")]" ;;
  esac
  nl="$(grep -c '^MERGE: ' <<<"$out")" || nl=0
  [ "$nl" -gt 1 ] && mg="$mg+L$nl"
  if [ ! -e "$d/calls.log" ]; then cl="-"
  elif grep -q '^refused' "$d/calls.log"; then cl="R$(grep -c . "$d/calls.log")"
  else cl="$(sed -n 's/^accepted merge$/m/p; s/^accepted view$/v/p' "$d/calls.log" | tr -d '\n')"; fi
  printf '%s/%s/%s' "$mg" "$cl" "$rc"
}
battery4() {
  local tag="$2" worlds="${3:-$WORLDS4}" t="" w
  for w in $WORLDS4; do
    case " $worlds " in *" $w "*) ;; *) continue ;; esac
    t="$t $w:$(run_merge "$tag" "$w")"
  done
  printf '%s' "${t# }"
}

EXPECTED4="merge-ok:merged/mv/0 merge-exit0-open:HB[OPEN]/mv/nz merge-cleanup-failed:merged-cleanup/mv/0 merge-open:HB[OPEN]/mv/nz merge-view-fails:HB[state-unreadable]/mv/nz merge-view-lowercase:HB[merged]/mv/nz"
GOT4="$(battery4 "$RETRO" ship)"
# cli cell p4-merge-open-cli: exit 1 (a refusal) started from the engine copy on its own copy of merge-open, byte
# for byte against the in-process run-ship-merge-open (the output names no path).
_c4="$P4/run-cli-merge-open"
cp -R "$P4/merge-open" "$_c4" && write_gh_stub "$_c4" && mkdir "$_c4/cwd" || { echo "FIXTURE ERROR: could not copy world merge-open" >&2; exit 2; }
( cd "$_c4/cwd" && AI_DLC_PROJECT_ROOT="$_c4/cwd" PATH="$_c4:$PATH" FXCELL=p4-merge-open-cli "$BASH" "$T5/retro-close.sh" merge 42 ) > "$_c4.o" 2> "$_c4.e"
printf '%s' "$?" > "$_c4.rc"
_t4="$(twin_cmp "$_c4" "$P4/run-ship-merge-open")"
if [ "$GOT4" = "$EXPECTED4" ] && [ "$_t4" = same ]; then
  ok "part 4, ${NW4} worlds: a merge that exits 0 is merged without asking for the state; a merge that exits 1 is merged only when gh pr view prints exactly MERGED, and an OPEN, an unreadable and a lower-case state are each a HARD_BLOCK naming what was read"
else
  bad "part 4 battery: expected [$EXPECTED4], got [$GOT4]; cli twin p4-merge-open-cli: $_t4"
fi

# The checkpoint's own decision to route here, read before the merge through the real deploy-validate-run.sh beside the
# engine copy and a stub of timed-decision.sh: open, nothing is merged; released, the merge runs.
. "$DIR/../lib/timed-stub.sh" || { echo "FIXTURE BROKEN: cannot source lib/timed-stub.sh" >&2; exit 2; }
timed_answer "$T5"; cp "$TOOLS/deploy-validate-run.sh" "$T5/deploy-validate-run.sh"
for w in route-open route-released route-other; do
  cp -R "$P4/merge-ok" "$P4/$w"; write_gh_stub "$P4/$w"; mkdir -p "$P4/$w/cwd/docs/escalations"
  printf '%s\n' '## [route DP-900-1] [lead] - x' '**Decision/Question:** source: recommendation, ROUTE retro S900' '**Veto window:** open - DP-900-1' > "$P4/$w/cwd/docs/escalations/pending.md"
  # route-other: the open decision is an earlier sprint's, and the snapshot names the one being closed.
  mkdir -p "$P4/$w/cwd/_bmad-output"; printf -- '- **sprint_id**: %s\n' "$([ "$w" = route-other ] && echo 901 || echo 900)" > "$P4/$w/cwd/_bmad-output/pipeline-snapshot.md"
  rel="DP-900-1 --closed --release ROUTE retro S900"; [ "$w" = route-released ] || rel="DP-900-1 --closed --release ROUTE next S900"
  ( cd "$P4/$w/cwd" && export STUB_RELEASES="$rel" && AI_DLC_PROJECT_ROOT="$P4/$w/cwd" PATH="$P4/$w:$PATH" inproc_run "$T5/retro-close.sh" rc_main merge 42 ) > "$P4/$w.o" 2>&1; r=$?
  case "$w" in
    route-open) if [ "$r" = 1 ] && grep -q '^MERGE: HARD_BLOCK checkpoint ' "$P4/$w.o" && [ ! -e "$P4/$w/calls.log" ]; then ok "part 4 $w: the checkpoint decision is open, so nothing is merged"; else bad "part 4 $w: rc $r $(cat "$P4/$w.o")"; fi ;;
    *) if [ "$r" = 0 ] && grep -qx 'MERGE: merged' "$P4/$w.o" && grep -q '^accepted merge$' "$P4/$w/calls.log"; then ok "part 4 $w: the decision is released, or another sprint's, and the merge runs"; else bad "part 4 $w: rc $r $(cat "$P4/$w.o")"; fi ;;
  esac
done

fi

# ============================================================================
# BL-997's RECEIPT. Both landing blocks refuse before the checkout when a file sits on disk at a
# path the trunk would write, so an operator's IGNORED file at a path origin/main force-adds keeps
# its bytes. It builds its own five worlds and asks retro-open.sh and retro-close.sh in process from its own engine copy: the ignored e.log, é.log and
# sub/x.log at Step 1 and at the LAND block, each with a clean twin, and an untracked, non-ignored
# control. Its subject is the on-disk check: ABSENT when retro.md carries no `ON-DISK ` token, and
# then PENDING (RED in the distribution), like every subject above.
# ============================================================================
RCPT997="$DIR/receipt-bl997.sh"
[ -f "$RCPT997" ] || { echo "FIXTURE ERROR: missing $RCPT997" >&2; exit 2; }
_hold="$(cat "$RETRO_OPEN" "$RETRO_CLOSE" | grep -c 'ON-DISK ')" || _hold=0
if [ "$_hold" -eq 0 ] || [ "$ST_CARRY" = absent ] || [ "$ST_LAND" = absent ]; then
  pending "BL-997 receipt" "the on-disk check before Step 1's and the LAND block's checkout" "receipt-bl997.sh is not run" 1
else
bash "$RCPT997" "$RETRO" > "$WORK/r997.out" 2>"$WORK/r997.err"; r997_rc=$?
r997_pass="$(grep -cE '^CELL (step1-ignored|step1-clean|land-ignored|land-clean|land-untracked) PASS ' "$WORK/r997.out")" || r997_pass=0
if [ "$r997_rc" = 9 ]; then
  bad "FIXTURE BROKEN: receipt-bl997.sh refused to build its worlds: $(head -1 "$WORK/r997.err")"
elif [ "$r997_rc" = 0 ] && [ "$r997_pass" = 5 ]; then
  ok "BL-997 receipt: exit 0, all five cells PASS: $(grep '^CELL ' "$WORK/r997.out" | cut -d' ' -f2-3 | tr '\n' ' ')"
else
  bad "BL-997 receipt: exit $r997_rc with $r997_pass of 5 CELL PASS lines: $(cat "$WORK/r997.out" "$WORK/r997.err" | head -c 600 | tr '\n' ' ')"
fi
fi

# ============================================================================
# BL-993's RECEIPT. Deploy-validate Step 2's record block commits the sprint PR number, its head and
# its squash sha to the sprint branch, and retro Step 1 reads that record before any derivation. It
# builds four re-pointed worlds from the resolved retro.md and deploy-validate.md: the block's
# record, the carry from it with gh never asked, the no-record control that is underivable, and a
# refused record that gh never overrides, and a record with a hand-appended correction refused
# with the writer re-run named. Its subject is ABSENT when deploy-validate.md carries neither the
# block's comment nor a `RECORD: ` token, or retro.md never names `sprint-pr-merge.txt`, and then PENDING (RED in the distribution), like every subject above.
# ============================================================================
RCPT993="$DIR/receipt-bl993.sh"
[ -f "$RCPT993" ] || { echo "FIXTURE ERROR: missing $RCPT993" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/skills/ai-dlc/steps/deploy-validate.md"
_recw="$(grep -c -e '^# deploy-validate Step 2: record the sprint-PR merge' -e 'RECORD: ' "$DVSTEP")" || _recw=0
_recr="$(grep -c 'sprint-pr-merge\.txt' "$RETRO")" || _recr=0
if [ "$_recw" -eq 0 ] || [ "$_recr" -eq 0 ] || [ "$ST_CARRY" = absent ]; then
  pending "BL-993 receipt" "the sprint-merge record (deploy-validate.md's record block, retro.md's read of it)" "receipt-bl993.sh is not run" 1
else
bash "$RCPT993" "$RETRO" "$DVSTEP" > "$WORK/r993.out" 2>"$WORK/r993.err"; r993_rc=$?
r993_pass="$(grep -cE '^CELL (record|stale|carry|badrecord|multiline|statedir) PASS ' "$WORK/r993.out")" || r993_pass=0
if [ "$r993_rc" = 9 ]; then
  bad "FIXTURE BROKEN: receipt-bl993.sh refused to build its worlds: $(head -1 "$WORK/r993.err")"
elif [ "$r993_rc" = 0 ] && [ "$r993_pass" = 6 ]; then
  ok "BL-993 receipt: exit 0, all six cells PASS: $(grep '^CELL ' "$WORK/r993.out" | cut -d' ' -f2-3 | tr '\n' ' ')"
else
  bad "BL-993 receipt: exit $r993_rc with $r993_pass of 6 CELL PASS lines: $(cat "$WORK/r993.out" "$WORK/r993.err" | head -c 600 | tr '\n' ' ')"
fi
fi

# ============================================================================
# PART 5 — the retro pushes decide from the pre-push hook's REFUSAL RECORD, never from the push's
# output text (git prints its own lines after the hook's, so no refused push's output ENDS with a
# verdict). Each world is a clone of a bare origin whose pre-push hook is a STUB at a relative
# core.hooksPath: it appends the producer's line `<epoch> <KIND> <HEAD sha>` to
# `<git common dir>/ai-dlc-prepush-refusals` (or writes nothing), prints its own marker and NO
# verdict line, and exits with the producer's code for that kind. retro-close.sh is asked IN PROCESS of the
# loaded engine copy $T5/retro-close.sh (rc_main), one CLI start of that copy per distinct exit as a cli cell
# (cells.decl) compared byte for byte with its in-process twin on the same world at the same path
# (`blocked` after `git push -u origin HEAD`; `finish` driving its own push) with the parser copied
# into the world's .claude/hooks/ and AI_DLC_PROJECT_ROOT naming the world, so the pause flag the
# Stop guard reads is <world>/_bmad-output/pipeline-paused.flag.
#   blk       BLOCKED once                     -> blocked 0, flag
#   ref       REFUSED, blocked, REFUSED again  -> first 4 REPUSH (no flag, no HARD_BLOCK), then 0 + flag
#   memo      ref after its REPUSH, origin unreachable -> 6, flag, "no new verdict" (the hook never ran)
#   green     GREEN, the remote rejects        -> 6, flag, "is GREEN"
#   noline    record holds only an older sha   -> 6, flag, "holds no line for it"
#   nofile    hook wrote nothing               -> 6, flag, "is absent"
#   noparser  BLOCKED, parser not installed    -> 6, flag, the parser named
#   fin       finish twice, REFUSED each time, no snapshot-history file -> 4 no flag (snapshot committed);
#             HEAD unchanged; 5 + flag. The base snapshot carries two routing keys (one with a continuation
#             line), so the terminal write is ONE call of 4 ops (2 --set, 2 --key-delete) and the committed
#             snapshot holds neither key nor the continuation; per-key calls print 2, then 1, then 1 op(s).
# ============================================================================
echo
echo "retro-branch-behind-main: part 5 — retro pushes decide from the refusal record (subject $RETRO_CLOSE)"
_pd="$(grep -c 'rc_push_decide' "$RETRO_CLOSE")" || _pd=0
_rp="$(grep -c 'REPUSH ' "$RETRO_CLOSE")" || _rp=0
PARSER=""
for _c in "$ROOT/core/hooks/ai-dlc-prepush-refusal.sh" "$ROOT/.claude/hooks/ai-dlc-prepush-refusal.sh"; do
  [ -f "$_c" ] && { PARSER="$_c"; break; }
done
_sib_ok=1
for _s in snapshot-update.sh rotate-gate-adjudication.sh validate-artifact-budget.sh validate-snapshot-conservation.sh validate-held-stories.sh; do
  [ -f "$TOOLS/$_s" ] || _sib_ok=0
done
if [ $((_pd + _rp)) -eq 0 ] || [ -z "$PARSER" ] || [ "$_sib_ok" = 0 ]; then
  pending "part 5" "the push decision (retro-close.sh rc_push_decide/REPUSH, the parser ai-dlc-prepush-refusal.sh, finish's siblings)" \
    "the worlds blk ref memo green noline nofile noparser fin arc arcbad fal falnone are not asserted" 11
else
echo "  resolved parser: $PARSER"
P5="$WORK/p5"; mkdir -p "$P5"
FARM5="$P5/farm"; mkdir -p "$FARM5"
for t in bash git awk grep sed cat dirname basename head tail tr cut sort wc mkdir rmdir touch rm mv cp jq date mktemp cksum; do
  _tp="$(command -v "$t")" || { echo "FIXTURE ERROR: declared tool $t is not on PATH" >&2; exit 2; }
  ln -s "$_tp" "$FARM5/$t"
done
# The base world: src -> bare origin -> clone on main, one local commit ahead (something to push),
# carrying the snapshot pair finish's terminal write commits.
_b="$P5/base"; mkdir -p "$_b/src"
git -c init.defaultBranch=main init -q "$_b/src" || { echo "FIXTURE ERROR: part 5 init failed" >&2; exit 2; }
git -C "$_b/src" config user.email f@example.com; git -C "$_b/src" config user.name Fixture; git -C "$_b/src" config commit.gpgsign false
echo c1 > "$_b/src/a.txt"; git -C "$_b/src" add -A && git -C "$_b/src" commit -q -m C1
git clone -q --bare "$_b/src" "$_b/remote.git" 2>/dev/null && git clone -q "file://$_b/remote.git" "$_b/clone" 2>/dev/null \
  || { echo "FIXTURE ERROR: part 5 clone failed" >&2; exit 2; }
_cl="$_b/clone"
git -C "$_cl" config user.email f@example.com; git -C "$_cl" config user.name Fixture; git -C "$_cl" config commit.gpgsign false
mkdir -p "$_cl/_bmad-output" "$_cl/.claude/hooks" "$_cl/stubhooks"
printf '# Pipeline Snapshot\n\n## Pipeline Position\n\n- current_step_file: retro.md\n- last_completed_step_file: retro.md (step 7a)\n- user_request_verbatim: "x"\n  continued request text\n- bug_signal_present: no\n' > "$_cl/_bmad-output/pipeline-snapshot.md"
git -C "$_cl" add -A && git -C "$_cl" commit -q -m "retro work" || { echo "FIXTURE ERROR: part 5 commit failed" >&2; exit 2; }
cp "$PARSER" "$_cl/.claude/hooks/ai-dlc-prepush-refusal.sh"
cat > "$_cl/stubhooks/pre-push" <<'STUB'
#!/usr/bin/env bash
d="$(git rev-parse --git-common-dir)"; m="$(cat "$d/stub-mode")"; r="$d/ai-dlc-prepush-refusals"
n=0; [ -f "$r" ] && n="$(wc -l < "$r")"
case "$m" in none*) ;; *) printf '%s %s %s\n' "$((1700000000 + n))" "${m% *}" "$(git rev-parse HEAD)" >> "$r" ;; esac
echo "stub-prepush: ran; suite output, no verdict line" >&2
exit "${m##* }"
STUB
chmod +x "$_cl/stubhooks/pre-push"
git -C "$_cl" config core.hooksPath stubhooks
# mk5 <world> <stub mode>: a copy of the base world, its origin re-pointed at its own bare copy.
mk5() {
  cp -R "$_b" "$P5/$1" && git -C "$P5/$1/clone" remote set-url origin "file://$P5/$1/remote.git" \
    && printf '%s\n' "$2" > "$P5/$1/clone/.git/stub-mode" || { echo "FIXTURE ERROR: part 5 world $1 failed" >&2; exit 2; }
}
mk5 blk "BLOCKED 1"; mk5 ref "REFUSED 2"; mk5 green "GREEN 0"; mk5 noline "none 1"; mk5 nofile "none 1"
mk5 noparser "BLOCKED 1"; mk5 fin "REFUSED 2"
printf '#!/usr/bin/env bash\necho "remote: rejected by the remote" >&2\nexit 1\n' > "$P5/green/remote.git/hooks/pre-receive"
chmod +x "$P5/green/remote.git/hooks/pre-receive"
rm -f "$P5/noparser/clone/.claude/hooks/ai-dlc-prepush-refusal.sh"
printf '1600000000 BLOCKED %s\n' "$(git -C "$P5/noline/clone" rev-parse HEAD~1)" > "$P5/noline/clone/.git/ai-dlc-prepush-refusals"
if [ -e "$P5/nofile/clone/.git/ai-dlc-prepush-refusals" ] || [ ! -f "$P5/noline/clone/.git/ai-dlc-prepush-refusals" ] \
   || [ -e "$P5/noparser/clone/.claude/hooks/ai-dlc-prepush-refusal.sh" ] || [ ! -f "$P5/blk/clone/.claude/hooks/ai-dlc-prepush-refusal.sh" ]; then
  echo "FIXTURE ERROR: the part 5 worlds do not hold the record/parser states the arms are written against" >&2; exit 2
fi
# push5 <world>: `git push -u origin HEAD` -> a token: the stub ran, git said it failed, and the output
# carries no verdict line (y/n each), and the push's exit (nz expected).
push5() {
  local o r m f v
  o="$( cd "$P5/$1/clone" && PATH="$FARM5" git push -u origin HEAD 2>&1 )"; r=$?
  m="$(grep -c 'stub-prepush: ran' <<<"$o")" || m=0
  f="$(grep -c 'failed to push' <<<"$o")" || f=0
  v="$(grep -cE 'pre-push: (GREEN|BLOCKED|REFUSED|PASS)' <<<"$o")" || v=0
  [ "$r" = 0 ] && r=0 || r=nz
  printf 'push[%s%s%s%s]' "$m" "$f" "$v" "$r"
}
# run5 <world> <args...>: rc_main asked in process of the loaded engine copy ($T5, a dir holding no root marker,
# beside its sibling copies), root = the world; stdout to <world>.o, stderr to <world>.e, the exit to <world>.rc,
# both streams to <world>.out -> rc
run5() {
  local w="$1" r; shift
  ( cd "$P5" && AI_DLC_PROJECT_ROOT="$P5/$w/clone" PATH="$FARM5" inproc_run "$T5/retro-close.sh" rc_main "$@" ) > "$P5/$w.o" 2> "$P5/$w.e"; r=$?
  printf '%s' "$r" > "$P5/$w.rc"; cat "$P5/$w.o" "$P5/$w.e" > "$P5/$w.out"
  return "$r"
}
# cli5 <cell id> <world> <args...>: the cli twin, run BEFORE run5 on the same state: the engine copy STARTED, tagged
# FXCELL=<cell id> (a cells.decl cli row), on a snapshot of <world> at <world>'s own path (its output names that
# path), streams to <world>.cli.{o,e,rc}; the started world is then set aside and the snapshot put back for run5.
cli5() {
  local id="$1" w="$2"; shift 2
  cp -R "$P5/$w" "$P5/$w.pre" || { echo "FIXTURE ERROR: part 5 could not snapshot world $w" >&2; exit 2; }
  ( cd "$P5" && AI_DLC_PROJECT_ROOT="$P5/$w/clone" PATH="$FARM5" FXCELL="$id" "$BASH" "$T5/retro-close.sh" "$@" ) > "$P5/$w.cli.o" 2> "$P5/$w.cli.e"
  printf '%s' "$?" > "$P5/$w.cli.rc"
  mv "$P5/$w" "$P5/$w.started" && mv "$P5/$w.pre" "$P5/$w" || { echo "FIXTURE ERROR: part 5 could not restore world $w" >&2; exit 2; }
}
flag5() { [ -f "$P5/$1/clone/_bmad-output/pipeline-paused.flag" ] && printf y || printf n; }
PUSHOK='push[110nz]'

# (a) BLOCKED
_pa="$(push5 blk)"; cli5 p5-blk-cli blk blocked; run5 blk blocked; _ra=$?; _ta="$(twin_cmp "$P5/blk.cli" "$P5/blk")"
if [ "$_pa" = "$PUSHOK" ] && [ "$_ra" = 0 ] && [ "$(flag5 blk)" = y ] && [ "$_ta" = same ] \
   && grep -q "^PUSH: HARD_BLOCK push refused by the pre-push hook (its record's newest line for HEAD reads BLOCKED); pause flag set at $P5/blk/clone/_bmad-output/pipeline-paused.flag" "$P5/blk.out" \
   && grep -q '^REPORT to the operator in ONE line' "$P5/blk.out"; then
  ok "part 5 (a): a BLOCKED line for HEAD, behind a push whose output carries no verdict line, pauses: blocked exits 0, the pause flag is set at the root the Stop guard reads, and the decided line names BLOCKED"
else
  bad "part 5 (a) BLOCKED: push $_pa (want $PUSHOK), rc $_ra, flag $(flag5 blk), cli twin $_ta: $(head -c 600 "$P5/blk.out" | tr '\n' ' ')"
fi

# (c) then (b): one REFUSED -> REPUSH and nothing paused; the re-push REFUSED again -> pause.
_pc="$(push5 ref)"; cli5 p5-ref-once-cli ref blocked; run5 ref blocked; _rc=$?; cp "$P5/ref.out" "$P5/ref.1.out"; _fc="$(flag5 ref)"
_tc="$(twin_cmp "$P5/ref.cli" "$P5/ref")"
_seen="$(cat "$P5/ref/clone/.git/ai-dlc-retro-repush" 2>/dev/null)"; _last="$(tail -1 "$P5/ref/clone/.git/ai-dlc-prepush-refusals" 2>/dev/null)"
if [ "$_pc" = "$PUSHOK" ] && [ "$_rc" = 4 ] && [ "$_fc" = n ] && [ "$_tc" = same ] && grep -q '^PUSH: REPUSH the pre-push hook refused HEAD once' "$P5/ref.1.out" \
   && ! grep -q 'HARD_BLOCK' "$P5/ref.1.out" && [ -n "$_last" ] && [ "$_seen" = "$_last" ]; then
  ok "part 5 (c): one REFUSED line for HEAD answers REPUSH, exit 4, with no HARD_BLOCK and no pause flag, and the answered line is recorded for the next decision"
else
  bad "part 5 (c) REFUSED once: push $_pc, rc $_rc, flag $_fc, cli twin $_tc, repush record [$_seen] vs newest [$_last]: $(head -c 600 "$P5/ref.1.out" | tr '\n' ' ')"
fi
# (c2) the REPUSH answered, then the re-push cannot reach its remote: git never runs the hook, so the
# record's newest line is still the one REPUSH answered. A copy of `ref` at that state, origin unreachable.
cp -R "$P5/ref" "$P5/memo" && git -C "$P5/memo/clone" remote set-url origin "file://$P5/none.git" \
  || { echo "FIXTURE ERROR: part 5 world memo failed" >&2; exit 2; }
_pm="$(push5 memo)"; run5 memo blocked; _rm=$?
_nm="$(grep -c . "$P5/memo/clone/.git/ai-dlc-prepush-refusals")" || _nm=0
case "$_pm" in push\[0?0nz\]) _pmk=y ;; *) _pmk=n ;; esac
if [ "$_pmk" = y ] && [ "$_nm" = 1 ] && [ "$_rm" = 6 ] && [ "$(flag5 memo)" = y ] \
   && grep -q '^PUSH: HARD_BLOCK push failed and the pre-push hook recorded no refusal (no new verdict recorded for HEAD' "$P5/memo.out"; then
  ok "part 5 (c2): after REPUSH, a re-push that never reached the hook leaves the answered REFUSED line newest, and blocked pauses with exit 6 as no new verdict instead of answering REPUSH again"
else
  bad "part 5 (c2) repush memo: push $_pm (want the stub not run), $_nm record line(s), rc $_rm, flag $(flag5 memo): $(head -c 600 "$P5/memo.out" | tr '\n' ' ')"
fi
_pb="$(push5 ref)"; run5 ref blocked; _rb=$?
_nref="$(grep -c " REFUSED $(git -C "$P5/ref/clone" rev-parse HEAD)\$" "$P5/ref/clone/.git/ai-dlc-prepush-refusals")" || _nref=0
if [ "$_pb" = "$PUSHOK" ] && [ "$_rb" = 0 ] && [ "$(flag5 ref)" = y ] && [ "$_nref" = 2 ] \
   && grep -q "^PUSH: HARD_BLOCK push refused by the pre-push hook (its record's newest two lines for HEAD read REFUSED)" "$P5/ref.out"; then
  ok "part 5 (b): the re-push REFUSED again (two REFUSED lines on one sha) pauses: blocked exits 0, the flag is set, the decided line names the two REFUSED lines"
else
  bad "part 5 (b) REFUSED twice: push $_pb, rc $_rb, flag $(flag5 ref), $_nref REFUSED line(s) for HEAD: $(head -c 600 "$P5/ref.out" | tr '\n' ' ')"
fi

# (d) no verdict: GREEN with the remote rejecting, a record with no line for HEAD, no record file.
_d=""
for w in green noline nofile; do
  _p="$(push5 "$w")"; _tw=same
  if [ "$w" = nofile ]; then cli5 p5-nofile-cli nofile blocked; run5 nofile blocked; _r=$?; _tw="$(twin_cmp "$P5/nofile.cli" "$P5/nofile")"
  else run5 "$w" blocked; _r=$?; fi
  _rec="$(cd "$P5/$w/clone/.git" && pwd -P)/ai-dlc-prepush-refusals"
  case "$w" in
    green)  _want="the newest line for HEAD in $_rec is GREEN" ;;
    noline) _want="no verdict recorded for HEAD: $_rec holds no line for it" ;;
    nofile) _want="no verdict recorded for HEAD: the record $_rec is absent" ;;
  esac
  _l="$(grep '^PUSH: ' "$P5/$w.out")"
  case "$_l" in "PUSH: HARD_BLOCK push failed and the pre-push hook recorded no refusal ($_want"*) _t=y ;; *) _t=n ;; esac
  _d="$_d $w:$_p/$_r/$(flag5 "$w")/$_t/$_tw"
done
_D="green:$PUSHOK/6/y/y/same noline:$PUSHOK/6/y/y/same nofile:$PUSHOK/6/y/y/same"
if [ "${_d# }" = "$_D" ]; then
  ok "part 5 (d): GREEN behind a remote rejection, a record holding no line for HEAD, and no record file each pause with exit 6, each decided line naming its own cause"
else
  bad "part 5 (d) no verdict: expected [$_D], got [${_d# }]: $(cat "$P5/green.out" "$P5/noline.out" "$P5/nofile.out" | grep '^PUSH: ' | head -c 900 | tr '\n' ' ')"
fi

# (e) the parser absent: the BLOCKED line is not read, and the run still pauses as no-verdict.
_pe="$(push5 noparser)"; run5 noparser blocked; _re=$?
if [ "$_pe" = "$PUSHOK" ] && [ "$_re" = 6 ] && [ "$(flag5 noparser)" = y ] \
   && grep -q '^PUSH: HARD_BLOCK push failed and the pre-push hook recorded no refusal (no verdict recorded for HEAD: the refusal-record parser ai-dlc-prepush-refusal.sh is missing' "$P5/noparser.out"; then
  ok "part 5 (e): with the parser not installed the record is unread, and blocked pauses with exit 6 naming the missing parser"
else
  bad "part 5 (e) parser absent: push $_pe, rc $_re, flag $(flag5 noparser): $(head -c 600 "$P5/noparser.out" | tr '\n' ' ')"
fi

# (f) finish end to end: its own push REFUSED -> REPUSH, nothing paused; the re-run commits nothing,
# pushes the same HEAD, and the second REFUSED on that sha pauses with exit 5.
run5 fin finish 7 42; _rf1=$?; cp "$P5/fin.out" "$P5/fin.1.out"; _ff1="$(flag5 fin)"; _hf1="$(git -C "$P5/fin/clone" rev-parse HEAD)"
cli5 p5-fin-rerun-cli fin finish 7 42; run5 fin finish 7 42; _rf2=$?; _tf2="$(twin_cmp "$P5/fin.cli" "$P5/fin")"; _hf2="$(git -C "$P5/fin/clone" rev-parse HEAD)"
_nf="$(grep -c " REFUSED $_hf2\$" "$P5/fin/clone/.git/ai-dlc-prepush-refusals")" || _nf=0
_vf="$(cat "$P5/fin.1.out" "$P5/fin.out" | grep -cE 'pre-push: (GREEN|BLOCKED|REFUSED|PASS)')" || _vf=0
_mf="$(cat "$P5/fin.1.out" "$P5/fin.out" | grep -c 'stub-prepush: ran')" || _mf=0
_kf="$(git -C "$P5/fin/clone" show HEAD:_bmad-output/pipeline-snapshot.md 2>/dev/null | grep -c -e '^- user_request_verbatim:' -e '^- bug_signal_present:' -e 'continued request text')" || _kf=0
_tf="$(git -C "$P5/fin/clone" show HEAD:_bmad-output/pipeline-snapshot.md 2>/dev/null | grep -c '^- last_completed_step_file: retro.md (sprint 7 closed')" || _tf=0
if [ "$_rf1" = 4 ] && [ "$_ff1" = n ] && grep -q '^FINISH: terminal snapshot committed$' "$P5/fin.1.out" \
   && grep -q '^FINISH: REPUSH the pre-push hook refused HEAD once' "$P5/fin.1.out" && ! grep -q 'HARD_BLOCK' "$P5/fin.1.out" \
   && [ "$_rf2" = 5 ] && [ "$_tf2" = same ] && [ "$_hf2" = "$_hf1" ] && ! grep -q '^FINISH: .* committed$' "$P5/fin.out" && [ "$_nf" = 2 ] && [ "$(flag5 fin)" = y ] \
   && [ "$_vf" = 0 ] && [ "$_mf" = 2 ] && [ "$_kf" = 0 ] && [ "$_tf" = 1 ] && grep -q '^snapshot-update: 4 op(s) written' "$P5/fin.1.out" \
   && grep -q "^FINISH: HARD_BLOCK push refused by the pre-push hook (its record's newest two lines for HEAD read REFUSED)" "$P5/fin.out"; then
  ok "part 5 (f): finish drops both routing keys and the continuation in ONE 4-op snapshot-update.sh call; its own push REFUSED answers FINISH: REPUSH, exit 4, no flag; the re-run commits nothing, keeps HEAD, stacks the second REFUSED on that sha and pauses with exit 5"
else
  bad "part 5 (f) finish: rc $_rf1/$_rf2, cli twin $_tf2, flag $_ff1/$(flag5 fin), HEAD $_hf1 -> $_hf2, $_nf REFUSED line(s), $_vf verdict line(s), $_mf stub run(s), $_kf routing line(s) committed (want 0), $_tf terminal line(s): $(cat "$P5/fin.1.out" "$P5/fin.out" | grep -E '^(FINISH|snapshot-update)' | head -c 900 | tr '\n' ' ')"
fi

# (g) archive-backlog moves a `##` entry whole: its non-id `###` subheading travels with it, the `### CO-`
# entry directly after it stays, and a listed id already a heading in the archive reads as already archived.
# (h) a listed id that is neither live nor archived refuses with exit 2, names it, and writes nothing, even
# beside a live id that would move.
if ! grep -q 'already archived' "$RETRO_CLOSE"; then
  pending "part 5 archive" "archive-backlog's level-2 entries and its accounting of every listed id (retro-close.sh 'already archived')" \
    "the worlds arc and arcbad are not asserted" 2
else
_as="$P5/arcseed/clone/_bmad-output/planning-artifacts"; mkdir -p "$_as"
printf '# Carry-Over Backlog\n\n## Open\n\n## CO-T1-TARGET — a level-2 entry\n**Status:** CLOSED.\n### Members (a non-id subheading)\n- m1\n### CO-T2-NEIGHBOUR — a level-3 entry directly after\n**Status:** OPEN.\n## CO-T3-OTHER\n- body\n' > "$_as/carry-over-backlog.md"
printf '# Carry-Over Backlog Archive\n\n### CO-T0-DONE\n- archived earlier\n' > "$_as/carry-over-backlog-archive.md"
cp -R "$P5/arcseed" "$P5/arc" && cp -R "$P5/arcseed" "$P5/arcbad" || { echo "FIXTURE ERROR: part 5 archive worlds failed" >&2; exit 2; }
printf 'CO-T1-TARGET\nCO-T0-DONE\n' > "$P5/arc.ids"; printf 'CO-T3-OTHER\nCO-T9-ABSENT\n' > "$P5/arcbad.ids"
run5 arc archive-backlog "$P5/arc.ids"; _rg=$?
_gl="$P5/arc/clone/_bmad-output/planning-artifacts/carry-over-backlog.md"; _ga="$P5/arc/clone/_bmad-output/planning-artifacts/carry-over-backlog-archive.md"
_gk="$(grep -c -e '^## CO-T1-TARGET' -e '^### Members' "$_gl")" || _gk=0
_gm="$(grep -c -e '^## CO-T1-TARGET' -e '^### Members' -e '^- m1$' "$_ga")" || _gm=0
_gn="$(grep -c -e '^### CO-T2-NEIGHBOUR' -e '^## CO-T3-OTHER' "$_gl")" || _gn=0
if [ "$_rg" = 0 ] && [ "$_gk" = 0 ] && [ "$_gm" = 3 ] && [ "$_gn" = 2 ] \
   && grep -q '^ARCHIVE: backlog — moved 4 line(s) to ' "$P5/arc.out" && grep -q '^ARCHIVE: backlog — already archived in .*: CO-T0-DONE$' "$P5/arc.out"; then
  ok "part 5 (g): archive-backlog moves a level-2 entry whole with its non-id subheading, leaves the level-3 CO- entry after it, and reads an archived id as already archived (exit 0)"
else
  bad "part 5 (g) archive: rc $_rg, $_gk target line(s) left live, $_gm moved line(s) in the archive (want 3), $_gn neighbour heading(s) live (want 2): $(head -c 600 "$P5/arc.out" | tr '\n' ' ')"
fi
cli5 p5-arc-unmatched-cli arcbad archive-backlog "$P5/arcbad.ids"; run5 arcbad archive-backlog "$P5/arcbad.ids"; _rh=$?
_th="$(twin_cmp "$P5/arcbad.cli" "$P5/arcbad")"
if [ "$_rh" = 2 ] && [ "$_th" = same ] && grep -q '^ARCHIVE: HARD_BLOCK backlog — listed id(s) match no heading in .*: CO-T9-ABSENT; nothing written$' "$P5/arcbad.out" \
   && cmp -s "$_as/carry-over-backlog.md" "$P5/arcbad/clone/_bmad-output/planning-artifacts/carry-over-backlog.md" \
   && cmp -s "$_as/carry-over-backlog-archive.md" "$P5/arcbad/clone/_bmad-output/planning-artifacts/carry-over-backlog-archive.md"; then
  ok "part 5 (h): a listed id neither live nor archived refuses archive-backlog with exit 2 naming it, and the live id beside it is not moved"
else
  bad "part 5 (h) unmatched id: rc $_rh (want 2), cli twin $_th: $(head -c 600 "$P5/arcbad.out" | tr '\n' ' ')"
fi
fi

# (i) falsifiers: each OPEN deferral's Falsifier line runs through validate-artifact-derivations.sh --run-cmd, a
# closed or refused one never runs, and a malformed line exits 1; a Falsifier under the first inline occurrence of
# an id RESOLVED later is that occurrence's, closed. (j) a backlog with no Falsifier line, only prose naming the
# label without its colon, runs nothing and still counts what it examined. Both ask rc_main in process; their exits
# (1, 0) are distinct exits the cli cells already compare, so neither carries a cli twin.
_fesc="$(dirname "$RETRO")/../escalations.md"
_fsib=1
for _s in validate-artifact-derivations.sh:--run-cmd validate-escalation-status-vocabulary.sh:--open-entries label-source-check.sh:--entries; do
  [ -f "$TOOLS/${_s%%:*}" ] && grep -q -e "${_s#*:}" "$TOOLS/${_s%%:*}" || _fsib=0
done
if ! grep -q 'cmd_falsifiers' "$RETRO_CLOSE" || [ "$_fsib" = 0 ] || [ ! -f "$_fesc" ]; then
  pending "part 5 falsifiers" "retro-close.sh falsifiers and its siblings (cmd_falsifiers, validate-artifact-derivations.sh --run-cmd, validate-escalation-status-vocabulary.sh --open-entries, label-source-check.sh --entries)" \
    "the worlds fal and falnone are not asserted" 2
else
cp "$TOOLS/validate-artifact-derivations.sh" "$TOOLS/validate-escalation-status-vocabulary.sh" "$TOOLS/label-source-check.sh" "$T5/" \
  && mkdir -p "$T5/../skills/ai-dlc" && cp "$_fesc" "$T5/../skills/ai-dlc/escalations.md" \
  || { echo "FIXTURE ERROR: part 5 could not copy the falsifier siblings" >&2; exit 2; }
mk5 fal "none 1"; mk5 falnone "none 1"
_fw="$P5/fal/clone"; mkdir -p "$_fw/_bmad-output/planning-artifacts" "$_fw/docs/escalations"
printf 'aa\nbb\n' > "$_fw/seed.txt"
printf '#!/usr/bin/env bash\ntouch "%s/STUB-RAN"\n' "$P5" > "$FARM5/fxstub"; chmod +x "$FARM5/fxstub"
( PATH="$FARM5" fxstub ); _fctl=n; [ -e "$P5/STUB-RAN" ] && _fctl=y; rm -f "$P5/STUB-RAN"
printf '%s\n' '# Carry-Over Backlog' '' '## CO-F1 open, punctuated' '**Status:** OPEN.' 'Falsifier: `grep -c zz seed.txt`' '' \
  '## CO-F2 closed' '**Status:** CLOSED - delivered' 'Falsifier: `grep -c bb seed.txt`' '' \
  '## CO-F3 two fields' '**Status:** OPEN' 'Falsifier: `grep -c aa seed.txt`' '- **Falsifier:** `grep -c bb seed.txt`' '' \
  '## CO-F4 inline status' '**Filed:** s1 **Status:** IN SPRINT' '### notes, a non-id subheading' '**Falsifier**: `grep -c aa seed.txt`' '' \
  '## CO-F5 out of set' '**Status:** WEIRD' 'Falsifier: `grep -c aa seed.txt`' '' \
  '## CO-F6 refused' '**Status:** DEFERRED' 'Falsifier: `fxstub now`' '' \
  '## CO-F7 field first' 'Falsifier: `grep -c aa seed.txt`' '**Status:** OPEN' > "$_fw/_bmad-output/planning-artifacts/carry-over-backlog.md"
printf '%s\n' '# Pending' '' '## 2026-12-01 decided autonomously' '**Status:** DECIDED_AUTONOMOUSLY' '### Detail' 'Falsifier: `grep -c aa seed.txt`' '' \
  '## 2026-12-02 resolved later' '**Status:** HARD_BLOCK' 'Falsifier: `grep -c bb seed.txt`' '**Status:** RESOLVED - fixed' '' \
  '## 2026-12-03 inline ids' '**Status:** HARD_BLOCK' '' '**[X1]** Status: HARD_BLOCK - open' 'Falsifier: `grep -c aa seed.txt`' '' \
  '**[X1]** Status: RESOLVED - fixed' > "$_fw/docs/escalations/pending.md"
run5 fal falsifiers 9; _ri=$?
_ff="$_fw/_bmad-output/retro-artifacts/s9/falsifiers.md"
_fl="$(grep -E '^(FALSIFIER|NOT-RUN|MALFORMED|UNCLASSIFIED|SKIPPED-CLOSED|RESULT) ' "$P5/fal.out" | sed -e 's/ _bmad-output\/planning-artifacts\/carry-over-backlog.md:/ B:/' -e 's/ docs\/escalations\/pending.md:/ P:/' | cut -d' ' -f1-4 | tr '\n' '|')"
_FL="FALSIFIER CO-F1 B:5 exit|SKIPPED-CLOSED CO-F2 B:9 (status|MALFORMED B:14 CO-F3: a|FALSIFIER CO-F4 B:19 exit|UNCLASSIFIED B:23 CO-F5: status|NOT-RUN CO-F6 B:27 (allowlist:|MALFORMED B:30 CO-F7: the|FALSIFIER 2026-12-01 decided autonomously|SKIPPED-CLOSED 2026-12-02 resolved later|SKIPPED-CLOSED **[X1]** P:17 (status|RESULT ran=3 not_run=1 malformed=2|"
_fo="$(awk '/^## FALSIFIER CO-F1 /{f=1} f && /^````text$/{g=1; next} g{print; exit}' "$_ff" 2>/dev/null)"
if [ "$_ri" = 1 ] && [ "$_fl" = "$_FL" ] && grep -q '^FALSIFIER CO-F1 .* exit 1$' "$P5/fal.out" && [ "$_fo" = 0 ] \
   && grep -q '^RESULT ran=3 not_run=1 malformed=2 unclassified=1 closed=3 examined=12$' "$P5/fal.out" \
   && [ ! -e "$P5/STUB-RAN" ] && [ "$_fctl" = y ]; then
  ok "part 5 (i): falsifiers runs the OPEN. (punctuated), IN SPRINT and pending DECIDED_AUTONOMOUSLY entries' Falsifier lines through --run-cmd, records grep's exit 1 and its literal 0 as data, skips the CLOSED entry, the pending entry RESOLVED later and the Falsifier under an inline id's first occurrence RESOLVED later (not the open dated entry holding it), never executes a command the allowlist refuses (its stub, which writes when run directly, wrote nothing), names the out-of-set status UNCLASSIFIED, and exits 1 on a second field and a field above the Status line"
else
  bad "part 5 (i) falsifiers: rc $_ri (want 1), lines [$_fl] want [$_FL], CO-F1 output [$_fo] (want 0), stub control $_fctl, stub ran $([ -e "$P5/STUB-RAN" ] && echo y || echo n): $(head -c 900 "$P5/fal.out" | tr '\n' ' ')"
fi
_fn="$P5/falnone/clone"; mkdir -p "$_fn/_bmad-output/planning-artifacts"
printf '%s\n' '# Carry-Over Backlog' '' '## CO-N1 open' '**Status:** OPEN' 'Falsifiers for this item were discussed.' '' '## CO-N2 closed' '**Status:** CLOSED' > "$_fn/_bmad-output/planning-artifacts/carry-over-backlog.md"
run5 falnone falsifiers 9; _rj=$?
if [ "$_rj" = 0 ] && grep -q '^RESULT ran=0 not_run=0 malformed=0 unclassified=0 closed=0 examined=2$' "$P5/falnone.out" \
   && grep -q '^FALSIFIERS: docs/escalations/pending.md is absent; reading ' "$P5/falnone.out" \
   && [ -f "$_fn/_bmad-output/retro-artifacts/s9/falsifiers.md" ]; then
  ok "part 5 (j): with no Falsifier line falsifiers runs nothing, exits 0 (prose naming the label without its colon is no MALFORMED line), counts the 2 entries it examined, names the absent pending.md and writes its record"
else
  bad "part 5 (j) falsifiers with no field: rc $_rj (want 0): $(head -c 600 "$P5/falnone.out" | tr '\n' ' ')"
fi
fi
fi

echo
# Liveness: a harness that silently stopped running assertions reads exactly like a clean pass.
# A PENDING skip is counted, so asserted + skipped must still be the full count.
# A distribution-layout absence is one FAILED assertion beside its skipped arms, so it is netted out.
if [ "$PENDN" -gt 0 ]; then
  echo "retro-branch-behind-main: $PENDN PENDING row(s) skipping $SKIPPED -- their subjects have not arrived in this retro.md"
fi
report_end retro-branch-behind-main "$((37 - SKIPPED + PENDBAD))"
