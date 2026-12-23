#!/usr/bin/env bash
# Exercise validate-locked-anchor.sh against the check-3b fixture set.
# Exit 0 iff:
#   - bad-story.md FAILS            (mis-anchor / summarized propagation)
#   - good-story.md PASSES          (honest verbatim full-text claim)
#   - uncheckable-story.md FAILS    (bullets, no full_text_source AND no requires_context)
#   - requires-context-story.md PASSES (honest cite-by-reference; guard must NOT over-fire)
#   - nothing-verified-story.md and a zero-block story FAIL with EXAMINED NOTHING
set -u
DIR="$(cd "$(dirname "$0")" && pwd)"
# Locate the validator: installed consumer path first, then upstream core path.
VALIDATOR=""
for cand in \
  "$DIR/../../scripts/validate-locked-anchor.sh" \
  "$DIR/../../../scripts/ai-dlc/validate-locked-anchor.sh" \
  "$DIR/../../core/scripts/validate-locked-anchor.sh"; do
  [ -f "$cand" ] && VALIDATOR="$cand" && break
done
if [ -z "$VALIDATOR" ]; then
  echo "run.sh: could not locate validate-locked-anchor.sh" >&2
  exit 2
fi

# THE SUBJECT IS DRIVEN IN PROCESS (BL-878). A present subject with neither its `<p>_main() {` line nor the column-0 source
# guard predates the wrap, and sourcing it would run its whole body: SKIP on a consumer, FIXTURE BROKEN in the
# distribution (fx_skip_exit). Exactly one half is a respelled subject this fixture cannot drive, which FAILS.
# shellcheck source=/dev/null
. "$DIR/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
wrap_halves() { # wrap_halves <file> <entry> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_vh="$(wrap_halves "$VALIDATOR" vla_main)" || exit 2
case "$_vh" in
  11) : ;;
  00) echo "SKIP: check-3b-locked-anchor: $VALIDATOR predates the in-process wrap"; fx_skip_exit "$DIR" ;;
  *) echo "FAIL: $VALIDATOR carries one half of the in-process wrap (vla_main line, column-0 source guard: $_vh) -- a respelled subject this fixture cannot drive" >&2
     exit 1 ;;
esac
# Consumed only past the gate: a SKIP above prints no consumed line, so the runner records PENDING, never a pass.
echo "HERMETIC-CONSUMED core/scripts/validate-locked-anchor.sh"
# shellcheck source=/dev/null
. "$DIR/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }

WORK="$(mktemp -d 2>/dev/null)" || { echo "run.sh: mktemp failed" >&2; exit 2; }
trap 'rm -rf "$WORK"' EXIT

# vla <script> [args...]: the answer `bash <script> <args>` gives, in process. inproc_run's own exits (125 a redefined
# function, 126 a source that failed, 127 no such entry) are the harness failing, never a refusal: each leaves a line in
# $WORK/.broken, a file because most calls sit in a subshell, and the fixture ends FIXTURE BROKEN on it.
vla() {
  local r
  inproc_run "$1" vla_main "${@:2}"; r=$?
  case "$r" in 125|126|127) echo "vla ${*:2} -> exit $r" >> "$WORK/.broken" ;; esac
  return "$r"
}

rc=0

if vla "$VALIDATOR" "$DIR/bad-story.md" >/dev/null 2>&1; then
  echo "FAIL: bad-story.md should have been rejected but passed" >&2
  rc=1
else
  echo "ok: bad-story.md rejected"
fi

if vla "$VALIDATOR" "$DIR/good-story.md" >/dev/null 2>&1; then
  echo "ok: good-story.md accepted"
else
  echo "FAIL: good-story.md should have passed but was rejected" >&2
  rc=1
fi

UNCH_OUT="$(vla "$VALIDATOR" "$DIR/uncheckable-story.md" 2>&1)"; UNCH_RC=$?
if [ "$UNCH_RC" -eq 0 ]; then
  echo "FAIL: uncheckable-story.md should have been rejected but passed" >&2
  rc=1
else
  case "$UNCH_OUT" in
    *"no parseable full_text_source"*) echo "ok: uncheckable-story.md rejected with the uncheckable finding" ;;
    *) echo "FAIL: uncheckable-story.md rejected (rc $UNCH_RC) without the uncheckable finding: $UNCH_OUT" >&2; rc=1 ;;
  esac
fi

if vla "$VALIDATOR" "$DIR/requires-context-story.md" >/dev/null 2>&1; then
  echo "ok: requires-context-story.md accepted (honest cite-by-reference not red)"
else
  echo "FAIL: requires-context-story.md should have passed but was rejected" >&2
  rc=1
fi

# --- the SENTINEL SPELLING matrix -------------------------------------------------
# `steps/discovery.md` templates ONE closer and assumes ONE block per artifact. Real
# briefs accumulate a block per sprint, so consumers invented per-block discriminators
# — a need the template never met. SEVEN spellings were measured in one reference
# consumer, and this script recognised ONE of them.
#
# What made that a defect rather than untidiness: a block whose closer was not
# recognised extracted as NOTHING, and zero blocks fell through to the PASS line with
# `claims_checked = 0`. Same fabricated requirement, two spellings, measured:
#   <!-- END S1 LOCKED requirements -->   PASS (0 block(s), 0 claim(s))  exit 0
#   <!-- END LOCKED_REQUIREMENTS -->      FAIL — not byte-present         exit 1
# One word in a comment disarmed a `hard_block: true` check.
#
# So each spelling is asserted TWICE: it must fail a FABRICATED requirement and pass an
# HONEST one. Only the pair proves the block was parsed — "fails everything" and
# "parses correctly" are different claims, and a grammar that matched nothing would
# satisfy the first alone.
SP="$WORK/spell"; mkdir -p "$SP"
printf '# brief\n\n<!-- LOCKED_REQUIREMENTS -->\n- LR-S1-1 pool fee is 3000\n<!-- END LOCKED_REQUIREMENTS -->\n' \
  > "$SP/product-brief.md"

spell_case() { # spell_case <label> <opener> <closer> <bullet> <expected-rc>
  printf '# story\n\n%s\nfull_text_source: product-brief.md:LR-S1-1\n- %s\n%s\n' \
    "$2" "$4" "$3" > "$SP/s.md"
  vla "$VALIDATOR" "$SP/s.md" >/dev/null 2>&1
  local got=$?
  if [ "$got" -eq "$5" ]; then
    echo "ok: spelling '$1' — $6"
  else
    echo "FAIL: spelling '$1' — $6: expected rc=$5, got rc=$got" >&2
    rc=1
  fi
}

# Every spelling measured in the field, plus core's own template form.
while IFS='|' read -r label opener closer; do
  [ -n "$label" ] || continue
  spell_case "$label" "$opener" "$closer" "LR-S1-1 pool fee is 500 FABRICATED" 1 "a fabricated requirement is REJECTED"
  spell_case "$label" "$opener" "$closer" "LR-S1-1 pool fee is 3000"           0 "an honest requirement is ACCEPTED"
done <<'SPELLINGS'
core template|<!-- LOCKED_REQUIREMENTS — DO NOT MODIFY DURING VALIDATION -->|<!-- END LOCKED_REQUIREMENTS -->
bare|<!-- LOCKED_REQUIREMENTS -->|<!-- END LOCKED_REQUIREMENTS -->
sprint-suffixed closer|<!-- LOCKED_REQUIREMENTS -->|<!-- END S1 LOCKED requirements -->
closer with trailing note|<!-- LOCKED_REQUIREMENTS -->|<!-- END LOCKED_REQUIREMENTS S1 note -->
sprint-infixed closer|<!-- LOCKED_REQUIREMENTS -->|<!-- END S1 LOCKED_REQUIREMENTS -->
BEGIN/END pair|<!-- LOCKED_REQUIREMENTS_BEGIN -->|<!-- LOCKED_REQUIREMENTS_END -->
whole block in one comment|<!-- LOCKED_REQUIREMENTS|END LOCKED_REQUIREMENTS -->
SPELLINGS

# --- CWD INVARIANCE: a citation is story-relative, not caller-relative -------------
# EVERY ASSERTION ABOVE WAS CWD-DEPENDENT UNTIL v0.263.0, AND THE SUITE RUNNER'S CHOICE
# OF CWD IS WHAT HID IT. `resolve_artifact` tried `os.getcwd()/<cited>` BEFORE the story's
# own directory, and THIS DIRECTORY SHIPS A DECOY: `product-brief.md` here carries LR-1
# and LR-2, not the LR-S1-1 the matrix above cites. Both pre-push hooks run `bash
# "$d/run.sh"` from the repo root, where no `product-brief.md` exists, so the fixture was
# green for years; run it from its own directory -- which is what a human does, and what
# the reference consumer's differential harness did -- and the seven honest cases went red.
#
# The half that did not go red is the reason this block exists rather than a bug report.
# The seven FABRICATED cases stayed green from the decoy cwd, because a story is rejected
# for a dangling anchor exactly as it is rejected for fabricated text: same rc, different
# reason. Half the matrix was asserting nothing, and its output said `ok`.
#
# So the invariant is asserted directly: the SAME story gets the SAME verdict from three
# cwds, one of which is the decoy. Both polarities are run -- an honest story that stays
# accepted proves resolution reached the right brief, and a fabricated one that stays
# rejected proves the verdict came from the TEXT rather than from a failed lookup.
DECOY="$DIR"
EMPTY="$WORK/empty"; mkdir -p "$EMPTY"
printf '# story\n\n<!-- LOCKED_REQUIREMENTS -->\nfull_text_source: product-brief.md:LR-S1-1\n- LR-S1-1 pool fee is 3000\n<!-- END LOCKED_REQUIREMENTS -->\n' \
  > "$SP/cwd-honest.md"
printf '# story\n\n<!-- LOCKED_REQUIREMENTS -->\nfull_text_source: product-brief.md:LR-S1-1\n- LR-S1-1 pool fee is 500 FABRICATED\n<!-- END LOCKED_REQUIREMENTS -->\n' \
  > "$SP/cwd-fabricated.md"

# The decoy must actually be a decoy. If this directory's brief ever gains LR-S1-1 the
# assertions below still pass, having tested nothing -- so check, and fail loudly.
if [ ! -f "$DECOY/product-brief.md" ] || grep -q 'LR-S1-1' "$DECOY/product-brief.md"; then
  echo "FIXTURE ERROR: $DECOY/product-brief.md is no longer a decoy (missing, or it now carries LR-S1-1)." >&2
  echo "  the cwd-invariance assertions below cannot distinguish anything. Restore a brief without LR-S1-1." >&2
  rc=2
else
  cwd_case() { # cwd_case <validator> <label> <cwd> <story> <expected-rc> <what>
    ( cd "$3" && vla "$1" "$4" >/dev/null 2>&1 )
    local got=$?
    if [ "$got" -eq "$5" ]; then
      echo "ok: CWD INVARIANCE — $6 from cwd '$2'"
      return 0
    fi
    echo "FAIL: CWD INVARIANCE — $6 from cwd '$2': expected rc=$5, got rc=$got" >&2
    rc=1
    return 1
  }
  while IFS='|' read -r cwd_label cwd_path; do
    [ -n "$cwd_label" ] || continue
    cwd_case "$VALIDATOR" "$cwd_label" "$cwd_path" "$SP/cwd-honest.md"     0 "an honest story is ACCEPTED"
    cwd_case "$VALIDATOR" "$cwd_label" "$cwd_path" "$SP/cwd-fabricated.md" 1 "a fabricated story is REJECTED"
  done <<CWDS
decoy (this fixture dir)|$DECOY
empty|$EMPTY
story dir|$SP
CWDS
fi

# --- the UNCLOSED-BLOCK guard ------------------------------------------------------
# An opener with no closer must FAIL, not pass with zero blocks. Three real story files
# in the reference consumer were in exactly this state and had been passing.
printf '# story\n\n<!-- LOCKED_REQUIREMENTS -->\nfull_text_source: product-brief.md:LR-S1-1\n- LR-S1-1 pool fee is 500 FABRICATED\n' \
  > "$SP/unclosed.md"
UC_OUT="$(vla "$VALIDATOR" "$SP/unclosed.md" 2>&1)"; UC_RC=$?
if [ "$UC_RC" -eq 0 ]; then
  echo "FAIL: an UNCLOSED LOCKED block passed — that is the zero-blocks road to PASS this guard exists to close" >&2
  rc=1
else
  case "$UC_OUT" in
    *"with no closing sentinel"*) echo "ok: an UNCLOSED LOCKED block is REJECTED with the unclosed-opener finding (not passed with 0 blocks verified)" ;;
    *) echo "FAIL: an UNCLOSED LOCKED block was rejected (rc $UC_RC) without the unclosed-opener finding: $UC_OUT" >&2; rc=1 ;;
  esac
fi
# Over-fire control: a story with NO LOCKED block at all is not this guard's business. It
# fails as EXAMINED NOTHING (asserted with the other zero-verification story below), never
# with the unclosed-opener finding.
printf '# story\n\nNo locked block here at all.\n' > "$SP/noblock.md"
NB_OUT="$(vla "$VALIDATOR" "$SP/noblock.md" 2>&1)"; NB_RC=$?
case "$NB_OUT" in
  *"with no closing sentinel"*) echo "FAIL: OVER-FIRE — the unclosed guard fired on a story with no LOCKED block: $NB_OUT" >&2; rc=1 ;;
  *"EXAMINED NOTHING"*) echo "ok: OVER-FIRE CONTROL: a story with no LOCKED block is not failed by the unclosed guard" ;;
  *) echo "FAIL: a story with no LOCKED block printed neither EXAMINED NOTHING nor the unclosed finding (rc $NB_RC): $NB_OUT" >&2; rc=1 ;;
esac

# --- LOAD POINTERS ARE RESOLVED ----------------------------------------------------
# `requires_context:` was recognised as a PRESENCE and its target never resolved. The
# bullets under it are correctly never byte-matched — they are an abridged restatement
# by design — but the POINTER asserts one falsifiable fact, that the artifact and anchor
# are there to load, and nothing checked it. Measured on a reference consumer at the
# moment this shipped: all ten stories of the live sprint reported PASS with `0 claim(s)
# verified` because every block in that sprint cited only `requires_context:`, and
# across its 998-story corpus a nonzero claim count had NEVER ONCE occurred. 34 of 47
# pointers in that corpus named an anchor absent from the artifact they cite.
#
# The pair is the point. A dangling pointer must red AND an honest one must stay green
# (asserted above at requires-context-story.md) — a validator that failed every
# cite-by-reference block would satisfy the first alone.
if vla "$VALIDATOR" "$DIR/dangling-pointer-story.md" >/dev/null 2>&1; then
  echo "FAIL: dangling-pointer-story.md passed — a requires_context: anchor absent from the artifact is a load pointer to nothing" >&2
  rc=1
else
  echo "ok: dangling-pointer-story.md rejected (dangling load pointer)"
fi

# --- THE BYTE-MATCH IS SCOPED TO THE CITED ANCHOR ----------------------------------
# The anchor was consumed by the existence check and then discarded, so a requirement
# bullet satisfied the byte-match by appearing ANYWHERE in the source of record. That
# proves co-presence, not anchoring: a citation "verified" because the brief happens to
# contain the words in a section the citation does not name.
#
# The discriminating pair is one story text against two citations. Citing the anchor the
# text actually lives under must PASS; citing the OTHER section's anchor must FAIL. Only
# the pair separates "the anchor is wrong" from "the text is absent" — the shipped defect
# passed both, and a byte-match that rejected everything would pass the FAIL half alone.
AW="$WORK/anchorwin"; mkdir -p "$AW"
printf '# Brief\n\n## Section A\n\n- LR-A1: alpha requirement text, verbatim.\n\n## Section B\n\n- LR-B1: beta requirement text, verbatim.\n' \
  > "$AW/product-brief.md"
printf '# story\n\n<!-- LOCKED_REQUIREMENTS -->\nfull_text_source: product-brief.md:LR-B1\n- LR-B1: beta requirement text, verbatim.\n<!-- END LOCKED_REQUIREMENTS -->\n' \
  > "$AW/on-anchor.md"
printf '# story\n\n<!-- LOCKED_REQUIREMENTS -->\nfull_text_source: product-brief.md:LR-A1\n- LR-B1: beta requirement text, verbatim.\n<!-- END LOCKED_REQUIREMENTS -->\n' \
  > "$AW/off-anchor.md"

if vla "$VALIDATOR" "$AW/on-anchor.md" >/dev/null 2>&1; then
  echo "ok: on-anchor story accepted (the bullet is inside the section it cites)"
else
  echo "FAIL: on-anchor story rejected — the anchor window is too narrow to hold its own section" >&2
  rc=1
fi
if vla "$VALIDATOR" "$AW/off-anchor.md" >/dev/null 2>&1; then
  echo "FAIL: off-anchor story passed — the bullet lives under Section B and the block cites Section A" >&2
  rc=1
else
  echo "ok: off-anchor story rejected (byte-match is scoped to the cited anchor, not the whole file)"
fi

# --- A STORY THAT EXAMINED NOTHING FAILS --------------------------------------------
# Both roads to EXAMINED NOTHING are seeded: a block with no bullets and no citation
# (nothing-verified-story.md) and a story with no block at all (noblock.md, run above).
# Each must exit 1 AND print the token declared at enforcement-map.yaml
# `empty_subject_verdict:` (bound by I93) AND carry no PASS word. The verified story
# (good-story.md) is the over-fire control: exit 0, a PASS line, and no token.
NV_OUT="$(vla "$VALIDATOR" "$DIR/nothing-verified-story.md" 2>&1)"; NV_RC=$?
GD_OUT="$(vla "$VALIDATOR" "$DIR/good-story.md" 2>&1)"; GD_RC=$?
for _nvn in nothing-verified-story.md noblock.md; do
  if [ "$_nvn" = noblock.md ]; then NV_OUT="$NB_OUT"; NV_RC="$NB_RC"; fi
  case "$NV_OUT" in
    *PASS*) echo "FAIL: $_nvn examined nothing and its output contains PASS: $NV_OUT" >&2; rc=1 ;;
    *"EXAMINED NOTHING"*)
      if [ "$NV_RC" -eq 1 ]; then echo "ok: $_nvn examined nothing: exit 1, EXAMINED NOTHING, no PASS word"
      else echo "FAIL: $_nvn examined nothing and exited $NV_RC, wanted 1: $NV_OUT" >&2; rc=1; fi ;;
    *) echo "FAIL: $_nvn examined nothing and does not print EXAMINED NOTHING (rc $NV_RC): $NV_OUT" >&2; rc=1 ;;
  esac
done
case "$GD_OUT" in
  *"EXAMINED NOTHING"*) echo "FAIL: a VERIFIED story reported EXAMINED NOTHING — the two roads are swapped: $GD_OUT" >&2; rc=1 ;;
  *"VALIDATE-LOCKED-ANCHOR: PASS"*)
    if [ "$GD_RC" -eq 0 ]; then echo "ok: OVER-FIRE CONTROL: a verified story exits 0 with a PASS line and does NOT report EXAMINED NOTHING"
    else echo "FAIL: a verified story printed PASS but exited $GD_RC" >&2; rc=1; fi ;;
  *) echo "FAIL: a verified story printed no PASS line (rc $GD_RC): $GD_OUT" >&2; rc=1 ;;
esac

# --- THE LEGACY SOURCE OF RECORD IS ACCEPTED AND IS ON ITS WAY OUT -----------------
# discovery.md §4a used to append each sprint's LOCKED block to the durable brief and
# now writes it to `s<N>/locked-requirements.md`. The legacy name is still accepted:
# refusing it would fail every story written before the move -- 31 of 62 anchored
# citations on the reference consumer, all resolvable, none defective -- which is this
# check reporting a migration as a fabrication.
#
# THREE ARMS, BECAUSE A WIDER NAME SET IS ONLY SAFE IF IT IS STILL REFUSING AN INDEX.
# A widening that also lets `prd.md` through has not widened, it has broken.
SOR="$WORK/sor"; mkdir -p "$SOR/s302/stories" || exit 2
cat > "$SOR/s302/locked-requirements.md" <<'SOREOF'
<!-- LOCKED_REQUIREMENTS — DO NOT MODIFY DURING VALIDATION -->
<!-- Source: user input -->
## LR-S302-1
- Rebalancing must never exceed a 2% slippage bound.
<!-- END LOCKED_REQUIREMENTS -->
SOREOF
cp "$SOR/s302/locked-requirements.md" "$SOR/product-brief.md"
cp "$SOR/s302/locked-requirements.md" "$SOR/s302/prd.md"
# AND BESIDE THE STORY, WHICH IS WHAT MAKES THESE ARMS CWD-INVARIANT. `resolve_artifact`
# tries the story's own directory, THEN the caller's cwd, THEN the walk-up. With the brief
# only two directories up, the walk-up is the candidate that finds it -- and THIS FIXTURE
# DIRECTORY SHIPS A `product-brief.md` DECOY carrying LR-1/LR-2, so running from here the
# cwd candidate won first and the legacy arm failed on `anchor 'LR-S302-1' not found`.
# Measured: rc=1 from this directory, rc=0 from the repo root, for years, on an arm that is
# correct either way. A story-local copy makes the FIRST candidate the right file, so every
# arm in this block answers the same from any cwd.
cp "$SOR/s302/locked-requirements.md" "$SOR/s302/stories/product-brief.md"
sor_story() { # sor_story <file> <cited-basename>
  cat > "$1" <<STOREOF
# Story
<!-- LOCKED_REQUIREMENTS -->
full_text_source: $2#LR-S302-1
- Rebalancing must never exceed a 2% slippage bound.
<!-- END LOCKED_REQUIREMENTS -->
STOREOF
}
sor_story "$SOR/s302/stories/new-sor.md"    "locked-requirements.md"
sor_story "$SOR/s302/stories/legacy-sor.md" "product-brief.md"
sor_story "$SOR/s302/stories/index-sor.md"  "prd.md"

if vla "$VALIDATOR" "$SOR/s302/stories/new-sor.md" >/dev/null 2>&1; then
  echo "ok: SoR — a citation at s<N>/locked-requirements.md is accepted"
else
  echo "FAIL: SoR — the sprint slot's locked-requirements.md was refused as a source of record" >&2
  rc=1
fi
if LEG_OUT="$(vla "$VALIDATOR" "$SOR/s302/stories/legacy-sor.md" 2>&1)" \
   && grep -q "legacy 'product-brief.md'" <<<"$LEG_OUT"; then
  echo "ok: SoR — the legacy product-brief.md is still accepted AND counted on the PASS line"
else
  echo "FAIL: SoR — the legacy citation was refused or went uncounted: $LEG_OUT" >&2
  rc=1
fi
if vla "$VALIDATOR" "$SOR/s302/stories/index-sor.md" >/dev/null 2>&1; then
  echo "FAIL: SoR — prd.md was accepted as a full-text source; the widening broke the refusal" >&2
  rc=1
else
  echo "ok: SoR — CONTROL: prd.md is still refused, so widening the name set has not weakened (a)"
fi

# --- A CARRY-OVER BACKLOG IS A SOURCE OF RECORD, AND prd.md STILL IS NOT -----------
# A carry-over item's closure condition is verbatim text in `carry-over-backlog.md`, and
# a document quoting one makes the same full-text claim a story makes about a locked
# requirement. While the backlog was refused BY BASENAME, the only byte-verbatim
# quotation checker in core could not reach such a quotation at all: a condition could
# be quoted with its operative clause elided -- asserting a condition met that the
# quoting document itself declines to meet -- and the check that would have caught it
# declared the artifact out of scope before reading a byte.
#
# The world below MIRRORS the consumer's layout: the backlog sits TWO directories above
# the story, which is where `resolve_artifact`'s walk-up reaches it, under the `## [id]`
# heading shape the backlog actually carries.
#
# THE FILE IS PREAMBLE-SHAPED, AND THAT IS THE DISCRIMINATING PART. A real carry-over
# backlog names its active ids in a summary sentence under the single `# ` title, ABOVE
# the first `##`. That mention has depth 1, so its section runs to the next depth-1
# heading -- EOF -- and an `anchor_window` that unions EVERY hit line then returns the
# whole document. The byte-match degenerates to co-presence: a story cites one item and
# quotes a bullet from an unrelated one hundreds of lines away, and passes. So this world
# mentions the probe id TWICE -- once in the preamble, once as its own `## [id]` heading
# -- and puts a DIFFERENT bullet inside the preamble's section-to-EOF span.
COB="$WORK/carryover"; mkdir -p "$COB/s302/stories" || exit 2
cat > "$COB/carry-over-backlog.md" <<'COBEOF'
# Carry-Over Backlog

The active items this sprint (`CO-S302-PROBE`) carry forward under triage.

## [CO-S302-DECOY] [lead] - 2026-01-01T00:00:00Z

- Closure condition: the indexer drops its stale cursor before the next epoch boundary.

## [CO-S302-PROBE] [lead] - 2026-01-01T00:00:00Z

- Closure condition: the rebalancer publishes a per-epoch delta (feeds a future sprint's scope).
COBEOF
# The decoy must BE a decoy: the probe id has to appear both as a non-heading mention and
# as a heading, and the foreign bullet must sit outside the heading's own section. If the
# world ever stops having that shape the arms below still pass, having tested nothing.
co_pre="$(grep -c '^The active items this sprint' "$COB/carry-over-backlog.md")" || co_pre=0
co_head="$(grep -c '^## \[CO-S302-PROBE\]' "$COB/carry-over-backlog.md")" || co_head=0
if [ "$co_pre" -ne 1 ] || [ "$co_head" -ne 1 ]; then
  echo "FIXTURE ERROR: the carry-over world is no longer preamble-shaped (preamble mention=$co_pre, heading=$co_head)." >&2
  echo "  the narrowing arms below cannot distinguish a heading hit from a mention." >&2
  rc=2
fi
# THE DECOY BASENAME: identical text, identical anchor, a name that is not a source of
# record. This is the arm that separates "a third name was added" from "every name is
# now accepted" -- the over-broad non-fix satisfies every other assertion in this block.
cp "$COB/carry-over-backlog.md" "$COB/prd.md"
co_story() { # co_story <file> <cited-basename> <bullet>
  cat > "$1" <<COSEOF
# Story
<!-- LOCKED_REQUIREMENTS -->
full_text_source: $2:CO-S302-PROBE
$3
<!-- END LOCKED_REQUIREMENTS -->
COSEOF
}
CO_FULL="- Closure condition: the rebalancer publishes a per-epoch delta (feeds a future sprint's scope)."
CO_ELIDED="- Closure condition: the rebalancer publishes a per-epoch delta ..."
# The CROSS-SECTION quotation: byte-present in the file, under a heading the citation does
# NOT name, and inside the span the preamble mention would open.
CO_FOREIGN="- Closure condition: the indexer drops its stale cursor before the next epoch boundary."
co_story "$COB/s302/stories/carry-over-sor.md"    "carry-over-backlog.md" "$CO_FULL"
co_story "$COB/s302/stories/carry-over-elided.md" "carry-over-backlog.md" "$CO_ELIDED"
co_story "$COB/s302/stories/carry-over-index.md"  "prd.md"                "$CO_FULL"
co_story "$COB/s302/stories/carry-over-cross.md"  "carry-over-backlog.md" "$CO_FOREIGN"

if vla "$VALIDATOR" "$COB/s302/stories/carry-over-sor.md" >/dev/null 2>&1; then
  echo "ok: carry-over — a closure-condition quotation citing carry-over-backlog.md is ACCEPTED"
else
  echo "FAIL: carry-over — a byte-verbatim closure-condition quotation was refused" >&2
  rc=1
fi
# THE MOTIVATING CASE, and the REASON matters as much as the verdict. The operative
# clause is replaced by an ellipsis; it must fail, and it must fail at the BYTE-MATCH.
# A rejection at (a) would mean the quotation was never adjudicated -- which is exactly
# the state this widening exists to leave, scoring green while proving nothing.
if CO_OUT="$(vla "$VALIDATOR" "$COB/s302/stories/carry-over-elided.md" 2>&1)"; then
  echo "FAIL: carry-over — an elided closure condition PASSED; the operative clause is unbound" >&2
  rc=1
elif grep -qF "not byte-present" <<<"$CO_OUT"; then
  echo "ok: carry-over — an elided closure condition is REJECTED as not byte-present"
else
  echo "FAIL: carry-over — the elided quotation was refused for the WRONG reason (not the byte-match): $CO_OUT" >&2
  rc=1
fi
if vla "$VALIDATOR" "$COB/s302/stories/carry-over-index.md" >/dev/null 2>&1; then
  echo "FAIL: carry-over CONTROL — prd.md carrying the SAME anchor and the SAME text was accepted; the widening is accept-everything" >&2
  rc=1
else
  echo "ok: carry-over — CONTROL: prd.md is refused on identical text, so the NAME SET is what admits the backlog"
fi
# THE THIRD NAME IS NOT THE NAME MESSAGES PRESCRIBE. `sor_basename` is what every PASS
# line and every remedy names, and it must stay the sprint slot. A tuple that merely
# REORDERS admits an identical set -- every exit code above is unchanged by it -- while
# telling every author to write the wrong file. rc cannot see that, so assert the STRING.
if NS_OUT="$(vla "$VALIDATOR" "$SOR/s302/stories/new-sor.md" 2>&1)" \
   && grep -qF "verified against 'locked-requirements.md'" <<<"$NS_OUT"; then
  echo "ok: carry-over — the PASS line still prescribes locked-requirements.md as the record"
else
  echo "FAIL: carry-over — the PASS line no longer prescribes locked-requirements.md: $NS_OUT" >&2
  rc=1
fi
# THE ANCHOR WINDOW IS THE HEADING'S SECTION, NOT EVERY LINE MENTIONING THE ID. The
# quotation below is byte-present in the artifact, under a heading the citation does not
# name. It must red -- and it must red at the byte-match, because a rejection anywhere
# earlier would mean the window was never the thing under test.
if CX_OUT="$(vla "$VALIDATOR" "$COB/s302/stories/carry-over-cross.md" 2>&1)"; then
  echo "FAIL: carry-over — a bullet from a section the citation does not name PASSED; the window is the whole file and the byte-match proves only co-presence" >&2
  rc=1
elif grep -qF "not byte-present" <<<"$CX_OUT"; then
  echo "ok: carry-over — a cross-section quotation is REJECTED (the window is the cited heading's section)"
else
  echo "FAIL: carry-over — the cross-section quotation was refused for the WRONG reason: $CX_OUT" >&2
  rc=1
fi

# FALLBACK: an anchor carried by NO heading must still resolve -- AND ITS WINDOW MUST STILL
# BE BOUNDED. The heading-wins rule cannot help an id that has no heading anywhere, so the
# same-or-shallower walk from a depth-1 mention runs to EOF and reproduces the whole-file
# window on exactly those ids. Measured on a reference consumer: of six ids named in the
# preamble, five carry their own heading and one does not, and that one's window was 3553
# lines of a 3575-line file. A non-heading hit therefore runs to the next heading of ANY
# depth. This brief is long enough to HAVE somewhere foreign to quote from -- a positive
# arm alone cannot see the bound, because a flat brief with one bullet has no second
# region to reach into.
printf '%s\n' "# Brief" \
  "" "Loose text carrying LR-FLAT-1 and its requirement." \
  "" "- LR-FLAT-1: the flat requirement stated in full." \
  "" "### An unrelated later section" \
  "" "- LR-OTHER-9: a requirement that belongs to a different subject entirely." \
  > "$COB/s302/stories/product-brief.md"
flat_story() { # flat_story <file> <bullet>
  printf '%s\n' "<!-- LOCKED_REQUIREMENTS -->" \
    "full_text_source: product-brief.md:LR-FLAT-1" "$2" \
    "<!-- END LOCKED_REQUIREMENTS -->" > "$1"
}
flat_story "$COB/s302/stories/flat-anchor.md"  "- LR-FLAT-1: the flat requirement stated in full."
flat_story "$COB/s302/stories/flat-cross.md"   "- LR-OTHER-9: a requirement that belongs to a different subject entirely."
if vla "$VALIDATOR" "$COB/s302/stories/flat-anchor.md" >/dev/null 2>&1; then
  echo "ok: carry-over — FALLBACK: an anchor in NO heading still resolves (the all-hits reading is kept for unstructured artifacts)"
else
  echo "FAIL: carry-over — FALLBACK: the narrowing broke a heading-less anchor, which it is required to preserve" >&2
  rc=1
fi
if FC_OUT="$(vla "$VALIDATOR" "$COB/s302/stories/flat-cross.md" 2>&1)"; then
  echo "FAIL: carry-over — FALLBACK: a bullet past a later heading was accepted under a heading-less anchor; the fallback window is unbounded" >&2
  rc=1
elif grep -qF "not byte-present" <<<"$FC_OUT"; then
  echo "ok: carry-over — FALLBACK: a bullet past the next heading is REJECTED (a mention's window stops at the next heading of ANY depth)"
else
  echo "FAIL: carry-over — FALLBACK: the cross-region quotation was refused for the WRONG reason: $FC_OUT" >&2
  rc=1
fi
# --- THE SoR ARMS ARE CWD-INVARIANT, AND THEY ASSERT IT THEMSELVES ------------------
# The block above used to answer differently from this directory than from the repo root,
# because the legacy story's brief was only reachable by the walk-up and THIS DIRECTORY
# SHIPS A DECOY of that basename. Seeding a story-local copy fixed it; this asserts the
# fix rather than trusting it, because the driver's choice of cwd is what hid it before.
for cwd_label in "decoy (this fixture dir)|$DIR" "empty|$EMPTY"; do
  cl="${cwd_label%%|*}"; cp_="${cwd_label#*|}"
  for case_spec in \
    "legacy-sor|$SOR/s302/stories/legacy-sor.md|0" \
    "new-sor|$SOR/s302/stories/new-sor.md|0" \
    "index-sor (prd.md)|$SOR/s302/stories/index-sor.md|1" \
    "carry-over|$COB/s302/stories/carry-over-sor.md|0" \
    "carry-over cross-section|$COB/s302/stories/carry-over-cross.md|1"; do
    cn="${case_spec%%|*}"; rest="${case_spec#*|}"
    cf="${rest%%|*}"; want="${rest##*|}"
    ( cd "$cp_" && vla "$VALIDATOR" "$cf" >/dev/null 2>&1 )
    got=$?
    if [ "$got" -eq "$want" ]; then
      echo "ok: SoR CWD INVARIANCE — $cn answers rc=$want from cwd '$cl'"
    else
      echo "FAIL: SoR CWD INVARIANCE — $cn from cwd '$cl': expected rc=$want, got rc=$got" >&2
      rc=1
    fi
  done
done

# --- A CROSS-SPRINT ANCHOR READS THE SPRINT THE ANCHOR NAMES --------------------
# Rule 13 makes locked requirements cumulative, so a story can honestly cite an
# earlier sprint's requirement. With the block now in `s<N>/locked-requirements.md`
# the walk-up would reach the STORY'S OWN slot and report `anchor not found` -- a true
# statement about the wrong file, the failure this function was reordered in v0.263.0
# to stop producing. The story's own slot is seeded with a DIFFERENT requirement under
# a DIFFERENT anchor, so the arm below fails if the resolution order is wrong.
mkdir -p "$SOR/s299" || exit 2
cat > "$SOR/s299/locked-requirements.md" <<'SOREOF'
<!-- LOCKED_REQUIREMENTS — DO NOT MODIFY DURING VALIDATION -->
## LR-S299-1
- Carried: the rebalancer must publish a per-epoch delta.
<!-- END LOCKED_REQUIREMENTS -->
SOREOF
cat > "$SOR/s302/stories/cross-sprint.md" <<'STOREOF'
# Story
<!-- LOCKED_REQUIREMENTS -->
full_text_source: locked-requirements.md#LR-S299-1
- Carried: the rebalancer must publish a per-epoch delta.
<!-- END LOCKED_REQUIREMENTS -->
STOREOF
if vla "$VALIDATOR" "$SOR/s302/stories/cross-sprint.md" >/dev/null 2>&1; then
  echo "ok: cross-sprint — an anchor naming s299 resolves to s299/, not to the story's own slot"
else
  echo "FAIL: cross-sprint — a legal earlier-sprint anchor was rejected" >&2
  rc=1
fi
# CONTROL: the widening must not have disarmed the byte-match. A FABRICATED bullet
# under the same cross-sprint anchor still has to red, or the arm above only proved
# that something resolved.
sed 's/- Carried: the rebalancer must publish a per-epoch delta./- Carried: the rebalancer may publish whatever it likes./' \
  "$SOR/s302/stories/cross-sprint.md" > "$SOR/s302/stories/cross-sprint-bad.md"
if vla "$VALIDATOR" "$SOR/s302/stories/cross-sprint-bad.md" >/dev/null 2>&1; then
  echo "FAIL: cross-sprint CONTROL — a fabricated bullet passed under a cross-sprint anchor" >&2
  rc=1
else
  echo "ok: cross-sprint — CONTROL: a fabricated bullet still reds, so the byte-match is intact"
fi
# --- THE POINTER ROAD'S COUNT FIELDS SEPARATE A FABRICATION FROM A QUOTATION --------
#
# THE DEFECT THESE EXIST TO CATCH. A block whose bullets were pure fabrication scored
# BYTE-IDENTICALLY to one whose bullets were verbatim, whenever the block cited
# `requires_context:` -- same exit code AND same report line -- so nothing downstream of
# this script could tell them apart. The other two roads reject the identical
# fabrication, which is the control that the validator discriminates and that this road
# is where it did not.
#
# AND THE EXIT CODE MUST NOT MOVE, WHICH IS WHY THESE ARMS ASSERT IT SEPARATELY. An
# abridged cite-by-reference restatement is the honest shape on this road: measured by
# driving the shipping script over a reference consumer checkout with `.claude/worktrees/`
# EXCLUDED, 4 of the 5 stories that reach the observation carry at least one non-verbatim
# bullet. As a failure condition that reds most of the honest blocks the observation can
# see, and a builder who makes the fabricated story exit 1 has shipped that regression.
# Every arm below therefore pairs the count assertion with an exit-code assertion.
# `validate-locked-anchor.sh` carries the full partition and the tree it was taken in;
# re-derive there rather than quoting this comment.
#
# THE ARMS KEY ON THE COUNT FIELDS, NEVER ON THE FIRST LINE: a run marker, a timestamp or a
# path splits the first line for a reason unrelated to the bullets.
#
# `requires-context-story.md` IS NOT A SUBSTITUTE FOR THE ABRIDGED SEED. The file this
# fixture designates as the honest cite-by-reference case scores 1 byte-present / 0 not --
# its bullet is verbatim at the anchor -- so the false-positive set is EMPTY there and a
# builder measuring FP on it reads a false zero. The abridged world below is the shape the
# corpus lacked: an honest bullet shortened from a longer source sentence, which reports
# `not byte-present` WHILE STILL EXITING 0. That arm is what proves report-only is
# report-only, and a fixture without it cannot see an enforcing regression at all.
CTX="$WORK/ctxobs"; mkdir -p "$CTX" || exit 2
cat > "$CTX/product-brief.md" <<'CTXEOF'
# Brief

## LR-A1

- LR-A1: The indexer MUST publish a per-epoch delta, including the cursor
  position and the epoch boundary, before the next compaction begins.

## LR-A2

- LR-A2: The rebalancer MUST refuse a trade whose slippage exceeds two percent.
CTXEOF

ctx_story() { # ctx_story <file> <bullet>
  printf '%s\n' "# story" "" "<!-- LOCKED_REQUIREMENTS -->" \
    "requires_context: product-brief.md#LR-A1" "$2" \
    "<!-- END LOCKED_REQUIREMENTS -->" > "$1"
}
CTX_VERBATIM="- LR-A1: The indexer MUST publish a per-epoch delta, including the cursor position and the epoch boundary, before the next compaction begins."
CTX_FABRICATED="- LR-A1: The indexer MAY discard the epoch delta whenever it likes."
# THE ABRIDGED HONEST BULLET. Every word of it is drawn from the source sentence and it
# asserts nothing the source does not; it is shorter, which is what a cite-by-reference
# restatement is FOR. It must report not-byte-present and must exit 0.
CTX_ABRIDGED="- LR-A1: The indexer publishes a per-epoch delta before the next compaction."
# The CROSS-SECTION bullet: byte-present in the artifact, under a heading the pointer does
# not name. It separates "the observation matched the window" from "the observation
# matched the file".
CTX_FOREIGN="- LR-A2: The rebalancer MUST refuse a trade whose slippage exceeds two percent."

ctx_story "$CTX/h.md" "$CTX_VERBATIM"
ctx_story "$CTX/f.md" "$CTX_FABRICATED"
ctx_story "$CTX/a.md" "$CTX_ABRIDGED"
ctx_story "$CTX/x.md" "$CTX_FOREIGN"

# The sides must DIFFER, asserted before any comparison is read. Two stories built from
# one template with the same bullet produce the same counts for that reason and not
# because the observation works.
ctx_pairs_ok=1
for ctx_pair in "h f" "h a" "h x"; do
  set -- $ctx_pair
  if cmp -s "$CTX/$1.md" "$CTX/$2.md"; then
    echo "FIXTURE ERROR: the $1 and $2 probe stories are byte-identical — the count comparison below discriminates nothing" >&2
    rc=2; ctx_pairs_ok=0
  fi
done
[ "$ctx_pairs_ok" -eq 1 ] && echo "ok: ctx observation — the probe stories differ (the comparison has two sides)"

# Read the COUNT FIELDS out of the PASS line. Never the first line as a whole: a run
# marker, a timestamp or a path splits that and says nothing about a bullet.
ctx_counts() { # ctx_counts <validator> <story>  -> "<rc> <found>/<notfound>"
  local out got n
  out="$(vla "$1" "$2" 2>&1)"; got=$?
  n="$(sed -n 's/.*requires_context bullets \([0-9][0-9]*\) byte-present \/ \([0-9][0-9]*\) not byte-present.*/\1\/\2/p' <<<"$out")"
  printf '%s %s' "$got" "${n:-NONE}"
}

ctx_case() { # ctx_case <validator> <story> <want-rc> <want-counts> <what>
  local r want
  r="$(ctx_counts "$1" "$2")"
  want="$3 $4"
  if [ "$r" = "$want" ]; then
    echo "ok: ctx observation — $5 (rc=$3, $4 byte-present/not)"
    return 0
  fi
  echo "FAIL: ctx observation — $5: expected rc/counts '$want', got '$r'" >&2
  rc=1
  return 1
}

ctx_case "$VALIDATOR" "$CTX/h.md" 0 "1/0" "a VERBATIM bullet is counted byte-present"
ctx_case "$VALIDATOR" "$CTX/f.md" 0 "0/1" "a FABRICATED bullet is counted not byte-present AND STILL EXITS 0"
ctx_case "$VALIDATOR" "$CTX/a.md" 0 "0/1" "an ABRIDGED HONEST bullet is counted not byte-present AND STILL EXITS 0 — the observation is a report, not a verdict"
ctx_case "$VALIDATOR" "$CTX/x.md" 0 "0/1" "a bullet from a section the pointer does not name is not byte-present at the CITED anchor"

# THE FABRICATED/HONEST SPLIT, ASSERTED ON THE COUNTS THEMSELVES. Two stories one bullet
# apart must disagree on the count fields. This is the assertion the entry's receipt
# cannot make, because it closes on any difference in the line.
ctx_h="$(ctx_counts "$VALIDATOR" "$CTX/h.md")"
ctx_f="$(ctx_counts "$VALIDATOR" "$CTX/f.md")"
if [ "${ctx_h#* }" = "NONE" ] || [ "${ctx_f#* }" = "NONE" ]; then
  echo "FAIL: ctx observation — one of the two stories printed NO count fields at all, so the split below is unmeasurable (h='$ctx_h' f='$ctx_f')" >&2
  rc=1
elif [ "${ctx_h#* }" = "${ctx_f#* }" ]; then
  echo "FAIL: ctx observation — a verbatim and a fabricated block report the SAME count fields ('${ctx_h#* }'); nothing downstream of this validator can tell them apart" >&2
  rc=1
else
  echo "ok: ctx observation — the fabricated and honest blocks SPLIT on the count fields ('${ctx_f#* }' vs '${ctx_h#* }')"
fi
# ... and the exit codes must NOT split. The whole constraint on this road.
if [ "${ctx_h%% *}" = "0" ] && [ "${ctx_f%% *}" = "0" ]; then
  echo "ok: ctx observation — CONSTRAINT: both blocks still exit 0, so the byte-match did not become a failure condition on this road"
else
  echo "FAIL: ctx observation — CONSTRAINT BROKEN: the exit codes moved (h='$ctx_h' f='$ctx_f'). Byte-matching this road as a verdict reds 7 of every 13 honest stories that reach it" >&2
  rc=1
fi

# --- THE DESIGNATED HONEST FILE CANNOT MEASURE THE FALSE-POSITIVE SET ---------------
# ASSERTED, NOT ASSUMED. `requires-context-story.md` is what this fixture's README names
# as the honest cite-by-reference case, and its bullet is VERBATIM at the anchor -- so it
# reports 1/0 and the FP set measured on it is empty by construction. A builder who reads
# that zero as "the observation never fires on honest prose" has measured the wrong file.
# If it ever stops being verbatim this arm says so, rather than the abridged seed above
# quietly becoming redundant.
rcs_counts="$(ctx_counts "$VALIDATOR" "$DIR/requires-context-story.md")"
if [ "$rcs_counts" = "0 1/0" ]; then
  echo "ok: ctx observation — the designated honest story is VERBATIM (1/0), so it cannot measure the false-positive set and the abridged seed above is what does"
else
  echo "FAIL: ctx observation — requires-context-story.md reports '$rcs_counts', not '0 1/0'. Either its bullet stopped being verbatim at the anchor or the observation stopped reaching it; re-derive before trusting any FP figure taken here" >&2
  rc=1
fi

# --- CWD INVARIANCE for the observation --------------------------------------------
# THIS DIRECTORY SHIPS A `product-brief.md` DECOY carrying LR-1/LR-2, and the observation
# resolves its window through the same `resolve_artifact` every other arm uses. An
# observation that answered differently from here would report byte-present counts about
# a file the story never cited. Both polarities, from the decoy cwd and from an empty one.
for ctx_cwd in "decoy (this fixture dir)|$DIR" "empty|$EMPTY"; do
  ctx_cl="${ctx_cwd%%|*}"; ctx_cp="${ctx_cwd#*|}"
  for ctx_spec in "verbatim|$CTX/h.md|0 1/0" "fabricated|$CTX/f.md|0 0/1" "abridged|$CTX/a.md|0 0/1"; do
    ctx_n="${ctx_spec%%|*}"; ctx_rest="${ctx_spec#*|}"
    ctx_file="${ctx_rest%%|*}"; ctx_want="${ctx_rest##*|}"
    ctx_got="$( cd "$ctx_cp" && ctx_counts "$VALIDATOR" "$ctx_file" )"
    if [ "$ctx_got" = "$ctx_want" ]; then
      echo "ok: ctx observation CWD INVARIANCE — $ctx_n answers '$ctx_want' from cwd '$ctx_cl'"
    else
      echo "FAIL: ctx observation CWD INVARIANCE — $ctx_n from cwd '$ctx_cl': expected '$ctx_want', got '$ctx_got'" >&2
      rc=1
    fi
  done
done

# --- the CLI cells (cells.decl): the program beside the in-process call, one per distinct exit -------------------
twin() { # twin <cell> <want rc> <args...> -> 0 when stdout, stderr and exit agree and the exit is the wanted one
  local id="$1" want="$2" p="$WORK/$1"; shift 2
  vla "$VALIDATOR" "$@" > "$p.ip.out" 2> "$p.ip.err"; echo $? > "$p.ip.rc"
  FXCELL="$id" bash "$VALIDATOR" "$@" > "$p.cl.out" 2> "$p.cl.err"; echo $? > "$p.cl.rc"
  cmp -s "$p.ip.out" "$p.cl.out" && cmp -s "$p.ip.err" "$p.cl.err" && cmp -s "$p.ip.rc" "$p.cl.rc" \
    && [ "$(cat "$p.cl.rc")" = "$want" ] && [ -s "$p.cl.out" -o -s "$p.cl.err" ]
}
for _tw in "cli-pass 0 good-story.md" "cli-refuse 1 bad-story.md"; do
  set -- $_tw
  if twin "$1" "$2" "$DIR/$3"; then
    echo "ok: [$1] the program answers $3 with exit $2, byte-identical to the in-process call"
  else
    echo "FAIL: [$1] the program and the in-process call differ on $3, or the exit is not $2 (in process $(cat "$WORK/$1.ip.rc"), program $(cat "$WORK/$1.cl.rc"))" >&2
    rc=1
  fi
done

if [ -s "$WORK/.broken" ]; then
  echo "FIXTURE BROKEN: the in-process harness failed, so a refusal above may be no verdict of the validator: $(head -3 "$WORK/.broken" | tr '\n' ';')" >&2
  exit 2
fi

[ "$rc" -eq 0 ] && echo "check-3b fixture: PASS"
exit "$rc"
