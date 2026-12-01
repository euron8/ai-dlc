#!/usr/bin/env bash
# validate-plan-shape.sh -- a plan in docs/plans/ must be RESUMABLE by a session that
# has never seen the one that wrote it.
#
# WHY THIS EXISTS. A long piece of work outlives its session. The handoff is the plan
# file, and until now nothing said what a plan had to contain, so the shape was held by
# whoever happened to write it. Measured on this repo's first plan, at the moment it was
# handed off:
#
#   - TWO status records, and the older one predated a release. A fresh reader hitting
#     it first gets a version of the world that is one release stale, with nothing
#     saying which to believe.
#   - Two release sections describing work that had ALREADY SHIPPED, still written in
#     the imperative. A session told to FOLLOW the file would have redone them.
#   - No statement of which repo it operates on, which repo it must not write, or what
#     to do first.
#
# None of that is a writing-quality complaint. Each one makes the file produce WRONG
# WORK when followed literally, which is the only thing a handoff is for.
#
# THE CHECKS ARE STRUCTURAL, NEVER STYLISTIC. This is a linter over prose, which is the
# genre most likely to fire on something a human did deliberately -- and the repo's own
# rule is that a linter erroring on first contact gets turned off and then catches
# nothing. So every check below is one with NO false-positive path: an absent required
# section, a citation that does not resolve, a plan with no next action, an identifier
# the file itself describes two contradictory ways. Nothing here has an opinion about
# wording.
#
# ON THE FALSE-POSITIVE MEASUREMENT, STATED PLAINLY. The repo's rule is to measure a new
# check's false-positive set before shipping. The corpus here is `docs/plans/*.md`, and
# at the release that shipped this it was ONE FILE. A one-file corpus cannot measure
# anything, and pretending otherwise would be the vacuous-measurement shape this repo
# names elsewhere. So the checks were chosen to have no FP path by construction rather
# than tuned against a corpus, and that is the whole of the argument for them.
#
# Usage: validate-plan-shape.sh [<plan-file>...]     (default: docs/plans/*.md)
# Exit:  0 = every plan conforms (warnings may print), 1 = at least one ERROR,
#        2 = bad usage / no corpus to check.
vps_main() {
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 2

if [ "$#" -gt 0 ]; then
  FILES=("$@")
else
  # A GLOB THAT MATCHES NOTHING MUST NOT REPORT SUCCESS. `for f in docs/plans/*.md` with
  # no matches iterates once over the literal pattern in some shells and zero times in
  # others; either way "no plans" would exit 0 and read exactly like "every plan passed".
  # This is the repo's a-zero-is-not-a-finding rule applied to the corpus itself.
  FILES=()
  while IFS= read -r f; do [ -n "$f" ] && FILES+=("$f"); done < <(find docs/plans -maxdepth 1 -name '*.md' 2>/dev/null | sort)
  if [ "${#FILES[@]}" -eq 0 ]; then
    echo "validate-plan-shape: EXAMINED NOTHING — no plan files under docs/plans/ — nothing to check." >&2
    echo "  This is a PASS only if the repo genuinely holds no plans. If you expected one," >&2
    echo "  the plan was never promoted out of ~/.claude/plans/ and will not survive the session." >&2
    exit 2
  fi
fi

errs=0; warns=0
err()  { printf 'ERROR %s: %s\n'   "$1" "$2"; errs=$((errs+1)); }
warn() { printf 'WARN  %s: %s\n'   "$1" "$2"; warns=$((warns+1)); }

# ===================================================================================
# plan_action_windows -- ONE WINDOW PER NUMBERED ACTION, shared by P13 and P14.
#
# Prints one record per col-0 numbered action of the `Next actions` section:
#     <the action line> US <the whole window, whitespace squeezed to single spaces>
# where US is the unit separator \037, so a caller can test the action LINE alone (the marker
# must sit on it) and the WINDOW (the content the marker action must carry) from one record.
#
# EACH CHOICE BELOW PREVENTS A MEASURED OR PREDICTED DEFECT:
#   - THE SECTION, NOT THE FILE. Plans cite their own history as wrapped numbered lines
#     (`236. ...`). A scan of the whole file reads a history line as an action and is
#     satisfied by it; the population is only the section under a `##`/`###` heading naming
#     `Next actions` in ANY case (the live plans spell it `### NEXT ACTIONS`, and a
#     case-sensitive match found no section, so every window was empty), up to the next
#     heading of equal or higher level.
#   - COL-0 ONLY. A line that begins `9. ` after indentation, or an owner-rules list quoted
#     inside the action, is not a sibling action. The action grammar is
#     `^(\*\*)?[0-9]+[a-z]?\.` so `0.`, `**0.` and `0a.` all open a window.
#   - BLEED (the P6 lesson). A window that runs to the next ACTION reads col-0 prose that
#     follows a blank line and belongs to no action, so a pointer-only action is scored by
#     text it does not own. A blank line followed by a col-0 line that is neither a list item
#     nor a fence ends the window, as does the next heading outside a fence.
#   - FENCE-AWARE. A fenced block (an owner-rules block holding `1.`..`9.` lines and `#`
#     lines) would otherwise end the window early; a toggle on the fence marker keeps the
#     whole block inside it, and a heading-shaped line inside a fence opens no section.
#   - THE WRAP (the P13 lesson). grep matches per line and prose wraps, so the window is
#     collapsed to one line before any conjunct is tested; `never` at a line end and `builds`
#     at the start of the next must still join.
# awk reads the file itself, and callers take the output through a command substitution and a
# here-string: no pipe feeds a `grep -q` from it (I54b).
# ===================================================================================
plan_action_windows() {
  awk '
    BEGIN { US = "\037" }
    function flush() {
      if (inwin) { gsub(/[ \t]+/, " ", win); print head US win }
      inwin = 0; win = ""; head = ""; pend = 0
    }
    /^[ \t]*```/ { fence = !fence; pend = 0; if (inwin) win = win " " $0; next }
    fence { if (inwin) win = win " " $0; next }
    /^#+[ \t]/ {
      t = $0; sub(/[ \t].*$/, "", t); lvl = length(t)
      flush()
      if (insec && lvl <= seclvl) insec = 0
      if (!insec && lvl >= 2 && lvl <= 3 && tolower($0) ~ /next actions/) { insec = 1; seclvl = lvl }
      next
    }
    !insec { next }
    /^(\*\*)?[0-9]+[a-z]?\.[ \t]/ { flush(); inwin = 1; head = $0; win = $0; next }
    !inwin { next }
    /^[ \t]*$/ { pend = 1; next }
    pend && /^[^ \t]/ && !/^([-*+]|[0-9]+[.)])[ \t]/ { flush(); next }
    { pend = 0; win = win " " $0 }
    END { flush() }
  ' "$1"
}

# ===================================================================================
# P8 -- A PLAN FILE HAS A BYTE CEILING, AND EVERY PLAN IS IN SCOPE.
#
# WHAT THIS BOUNDS AND WHY NOTHING ELSE DOES. A plan is a HANDOFF that also accumulates a
# retrospective record. The instruction does not grow; the record grows every batch, and
# nothing in this repo has ever bounded that. Measured on the subject that produced this arm:
# `docs/plans/graph-ledger-full-drain.md` at 1158744 bytes / 14764 lines across 276 commits of
# MONOTONE growth -- it has never once shrunk -- carrying 113 batch numbers, with its genuine
# instruction under 4% of the file. `scripts/backlog-rotate.sh:8` already records the gap in as
# many words: the A6 byte ceiling in `validate-claude-rules.sh` covers CLAUDE.md and
# `.claude/rules/` only, and `docs/plans/retire-graph-consumer-layer.md` reached 384817 bytes
# with no push ever failing over it.
#
# A PLAN THAT NOBODY READS END TO END IS NOT A HANDOFF. Every other arm in this file checks
# that the resumable parts are PRESENT. None of them can see that those parts are buried under
# a record twenty-five times their size, and a fresh session reading top-down meets the record
# first. That is the same failure P1 exists for, at the scale of the whole file instead of the
# first section.
#
# ===================================================================================
# WHY THERE IS NO `DISCHARGE_BANNER` GUARD, AND DO NOT ADD ONE. P9, P10, P11, P12, P13 and P14 all
# open with the same `head -12` liveness test, so a spent plan is out of their scope by
# construction. P8 deliberately does NOT join that family, and the reason is a measurement
# taken by driving this validator on the real subject file:
#
#     resume line repointed at an ancestor plan        -> P10 fires, 1 hit
#     the same file plus `**SPENT.**` at line 2        -> P10 fires, 0 hits
#     byte delta between the two inputs                -> 11
#     control: an impossible arm name returns 0 on both inputs
#
# ELEVEN BYTES, ONE WORD, AND IT SILENCES P9, P10, P11, P12, P13 AND P14 TOGETHER. For those arms
# that is correct: their remedy is to write a sentence, and a plan whose author has declared it
# spent genuinely does not need a resume line. P8's remedy is HOURS of rotation work, and its
# opt-out would be one word typed into the head window the author is already editing. An arm
# whose escape hatch is cheaper than its remedy is an instruction that ships its own opt-out,
# which CLAUDE.md names as not an instruction at all.
#
# SO THE SCOPE IS EVERY DEPTH-1 PLAN, LIVE AND SPENT. Under that scoping a spent plan satisfies
# P8 by being ROTATED, not by carrying a word -- and rotating a spent plan is the case where
# moving the record out is least contentious, because nothing in it is still being followed.
# `scripts/plan-rotate.sh` MOVES and never deletes, so the record survives at
# `docs/plans/archive/<slug>.md` with a pointer line left in the live file.
#
# ===================================================================================
# THE FALSE-POSITIVE SET IS EXACTLY TWO FILES AND IT IS NOT EMPTY. Measured over all 39
# depth-1 plans at the shipped ceiling, in one invocation, with both halves reported:
#
#     OVER   1158744  docs/plans/graph-ledger-full-drain.md
#     OVER    384817  docs/plans/retire-graph-consumer-layer.md
#     control: 37 files at or under the ceiling; 2 + 37 = 39, the corpus size
#
# The control is the part that makes the two a reading rather than a search that happened to
# stop twice. Claiming an EMPTY set over this corpus would be claiming more than was measured,
# and the honest statement is that the arm ships RED on two known files.
#
# HOW THE SET REACHED ITS ENUMERATED STATE, which the repo requires beside the arm rather than
# in a commit message. It was not narrowed by a grammar at all -- there is no grammar here to
# tune, only a comparison -- so the narrowing is entirely in the CEILING and the REMEDY:
#
#   - `graph-ledger-full-drain.md` is rotated by the release that ships this arm. Its live
#     remainder measures 138157 bytes, which is under the ceiling with headroom, and that
#     figure is what the ceiling was set to admit.
#   - `retire-graph-consumer-layer.md` is FULLY SPENT and carries 102 fence delimiters.
#     Rotating it is separate work and is deliberately not folded into this release, because a
#     fence-dense file is exactly where `plan-rotate.sh` REFUSES rather than guesses. It is a
#     known red, named here, and not an exemption.
#
# NO EXEMPTION LIST EXISTS AND NONE SHOULD BE ADDED. An exemption keyed on either filename
# would acquit the arm's own subject -- the second file is over the ceiling for precisely the
# reason the arm exists -- and an arm that defends its own defect is the shape this repo has
# shipped before.
#
# WHAT THIS ARM ACQUITS, stated because catching is only half of it. It acquits every plan at
# or under the ceiling, and it says NOTHING about whether such a plan's content is resumable;
# that is P1, P2, P9 through P14. It also acquits a plan that reached the ceiling by deletion
# rather than rotation -- this arm cannot tell a moved section from a destroyed one, which is
# why `plan-rotate.sh` carries the conservation arms and this file does not try to.
#
# THE CEILING IS A POLICY NUMBER, NOT A MEASUREMENT, and it is the operator's to set.
# `AI_DLC_PLAN_BYTES` overrides it exactly as `AI_DLC_DURABLE_BYTES` overrides A6's ceiling in
# `scripts/validate-claude-rules.sh`. The override is also how a fixture fires this arm
# without committing an oversized file -- `core/fixtures/claude-rules-joins/run.sh`'s m11 cell drives
# A6 the same way, at `AI_DLC_DURABLE_BYTES=10`, so the arm is tested at its real comparison
# and not at its file arithmetic.
#
# WHY THIS FILE AND NOT ANOTHER, established before the arm was written. The corpus is already
# enumerated here, with the zero-corpus refusal above it; this script already runs as its own
# pre-push step at `.githooks/pre-push:117` and is NOT a suite arm, so the cost does not reach
# the fixture pole. A6 cannot take it: A6 sums BYTES ACROSS a fixed set of rule files against
# one total, where this is a PER-FILE cap over a glob, and the two comparisons cannot be added.
# `validate-backlog-size.sh` bounds a different file in a different unit and its own header
# records why a byte clause was withdrawn there.
# ===================================================================================
PLAN_MAX="${AI_DLC_PLAN_BYTES:-150000}"
case "$PLAN_MAX" in
  ''|*[!0-9]*)
    echo "validate-plan-shape: AI_DLC_PLAN_BYTES is '$PLAN_MAX', which is not a byte count. Refusing rather than defaulting -- a ceiling nobody can read is a check that cannot fire." >&2
    exit 2 ;;
esac

for f in "${FILES[@]}"; do
  [ -f "$f" ] || { err "$f" "not a readable file"; continue; }
  rel="${f#./}"

  # --- P8: the byte ceiling (see the block above the loop for the whole argument) ----
  # NOT SCOPED TO LIVE PLANS -- deliberately, and the reason is measured directly above.
  # ERROR tier, with P1/P2/P3b: there is no false-positive PATH here, only two enumerated
  # false-positive FILES, both named above and both fixable by rotation rather than by
  # exemption. The remedy names the program that does it.
  p8_bytes="$(wc -c < "$f" | tr -d ' ')"
  if [ "${p8_bytes:-0}" -gt "$PLAN_MAX" ]; then
    err "$rel" "is $p8_bytes bytes against a ceiling of $PLAN_MAX. A plan is a HANDOFF that also accumulates a retrospective record: the instruction does not grow and the record does, so past this depth a fresh session reading top-down meets the record before the instruction. Run 'bash scripts/plan-rotate.sh $rel' to see what would move, then '--apply' to move the spent sections to docs/plans/archive/ -- it MOVES and never deletes, and it leaves a pointer line in the live file. Raising AI_DLC_PLAN_BYTES is the operator's call and the last resort."
  fi

  # --- P1: the entry point ---------------------------------------------------------
  # A resuming session reads top-down and acts on the first thing that looks like an
  # instruction. Without a declared entry point that is whatever section happens to be
  # first, which on the measured plan was a status table one release out of date.
  if ! grep -qE '^#{1,3}[[:space:]]+Start here[[:space:]]*$' "$f"; then
    err "$rel" "no '## Start here' section. A resuming session has no declared entry point, so it acts on whichever section it reads first."
  fi

  # --- P2: an ordered next action --------------------------------------------------
  # "FOLLOW this plan" needs something to follow. A plan that records state and never
  # says what to do next is a report.
  if ! grep -qE '^[[:space:]]*1\.[[:space:]]+' "$f"; then
    err "$rel" "no numbered action list (no line starting '1. '). A plan with no ordered next action cannot be followed, only read."
  fi

  # --- P3: the read/write boundary -------------------------------------------------
  # Every plan in this repo so far operates on two trees, one of which must never be
  # written. That boundary is the single most expensive thing to get wrong and the
  # cheapest to state.
  if ! grep -qiE 'never (write|edit) it|read it, never write|do not (write|edit)' "$f"; then
    warn "$rel" "states no read/write boundary. If this plan touches a tree it must not write, say so here — the operator's repo is the usual one."
  fi

  # --- P3b: the operator ping ------------------------------------------------------
  # A PLAN IS EXECUTED BY A SESSION THE OPERATOR CANNOT SEE. Without an explicit
  # instruction to speak, the two states "still working" and "stopped, needs a decision"
  # look identical from outside, and the only way to tell them apart is to poll. Measured
  # across this repo's own plan runs: every stall in a consumer session ended with the
  # operator asking, not the session reporting -- including one that sat on a genuine
  # blocking question, and one that had FINISHED.
  #
  # This is the same class the repo names everywhere else: a state that cannot be
  # distinguished from a healthy one reads as healthy. Here the undistinguishable pair is
  # progress versus a silent block, and the reader paying for it is a human.
  #
  # REQUIRED, not advisory, and it must survive into plans nobody here writes -- a
  # convention with no enforcer is a suggestion, which is why this is a check and not a
  # sentence in a template. The grammar is deliberately loose: any phrasing that names
  # pinging/notifying/reporting to the operator satisfies it, because pinning an exact
  # sentence would make this a copy-paste ritual instead of an instruction the author
  # meant.
  if ! grep -qiE '(ping|notify|report (back )?to|surface (it |them )?to|check in with)[^.]{0,40}(the )?operator|operator[^.]{0,40}(ping|notified|informed)' "$f"; then
    err "$rel" "no operator-ping instruction. A session executing this plan must be told to ping the operator on any question or decision, and when execution completes — otherwise 'still working' and 'stopped, needs you' are indistinguishable from outside and the operator has to poll."
  fi

  # --- P4: citations resolve -------------------------------------------------------
  # `path:line` is this repo's evidence form, and a plan is mostly evidence. A citation
  # that cannot be located at resume time is the promissory-note defect the pm role file
  # names: by then it is too late to backfill, and the reader must either re-derive the
  # relationship or accept an unfalsifiable claim.
  #
  # Scoped to paths under a top-level directory that EXISTS, so a plan naming a file it
  # intends to CREATE is out of scope by construction rather than by exemption.
  n_resolving=0
  while IFS= read -r cite; do
    [ -n "$cite" ] || continue
    p="${cite%:*}"; ln="${cite##*:}"
    top="${p%%/*}"
    [ -d "$top" ] || continue                 # not a path into this repo
    if [ ! -f "$p" ]; then
      err "$rel" "cites '$cite' and '$p' does not exist. A resuming session cannot verify the claim this line was evidence for."
    else
      have="$(wc -l < "$p" | tr -d ' ')"
      if [ "$ln" -le "$have" ] 2>/dev/null; then
        n_resolving=$((n_resolving+1))
      else
        err "$rel" "cites '$cite' but '$p' has only $have lines. The citation resolves to nothing."
      fi
    fi
  done < <(grep -oE '\b[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)+:[0-9]+\b' "$f" | sort -u)

  # --- P9: a LIVE plan carries at least one resolving citation ----------------------
  # P4 CANNOT SEE THE CASE THAT MATTERS. It checks that citations resolve, so a plan citing
  # NOTHING passes it perfectly -- the repo's own "a zero is not a finding" defect, sitting
  # inside its own plan validator. Measured over this corpus: 9 of 19 spent plans carry zero
  # resolving citations and 7 carry no citation token at all, and every one of them is a
  # clean P4 pass, indistinguishable from a plan whose evidence was checked.
  #
  # SCOPED TO LIVE PLANS BY CONSTRUCTION, NOT BY EXEMPTION. A discharged plan is a record,
  # and editing a spent file to bolt evidence onto it would be fabrication. "Live" is the
  # absence of a discharge banner from the head window -- the same place a resuming session
  # looks before it starts executing. Measured: 19 of 20 plans carry that banner in their
  # first twelve lines, so the arm's live corpus is exactly the plan being worked on, its
  # backlog is empty, and its false-positive set is empty.
  #
  # THE COMPANION ARM WAS DROPPED ON ITS MEASUREMENT. "A discharge marker must not be BURIED
  # below the head" sounds like the same rule and is not shippable: its only hit on this
  # corpus is a live plan whose inventory table DESCRIBES other plans as spent, which is the
  # shape that recurs. And the genuinely dangerous case -- a spent plan with no marker
  # anywhere -- is undetectable by construction, so the arm would buy a false positive in
  # exchange for the easy half of the problem.
  # HERE-STRING, NOT A PIPE (I54b). `head | grep -q` is the EPIPE-under-pipefail trap: the
  # reader leaves at its first match while `head` is still writing, and the pipeline answers
  # with the writer's status. Twelve lines never fills the pipe buffer, so this particular
  # site would have been correct by accident and wrong the day the window widened -- which is
  # exactly the shape the arm exists to catch before it becomes a size threshold nobody sees.
  DISCHARGE_BANNER='DISCHARGED|SPENT|DO NOT EXECUTE|SUPERSEDED'
  if ! grep -qiE "$DISCHARGE_BANNER" <<<"$(head -12 "$f")"; then
    if [ "$n_resolving" -eq 0 ]; then
      err "$rel" "is a LIVE plan carrying no resolving 'path:line' citation. P4 passes it because there is nothing to resolve, which is exactly what a plan whose evidence was never checked looks like. Cite the evidence, or mark the plan discharged in its first twelve lines."
    fi
  fi

  # --- P5: no identifier described two contradictory ways --------------------------
  # THE DEFECT THIS EXISTS FOR, measured on the first plan: R2 and R5 were merged and
  # their sections still read as work to do, while a table elsewhere correctly said
  # merged. A session told to FOLLOW the file would have redone shipped releases.
  #
  # Derived from the file's own identifiers, never a hand-list: any `R<n>` the file
  # marks SHIPPED/merged must not also be marked not-started anywhere in it.
  shipped="$(grep -oiE '\bR[0-9]+\b.{0,80}(SHIPPED|merged)' "$f" | grep -oE '^R[0-9]+' | sort -u)"
  notstarted="$(grep -oiE '\bR[0-9]+\b.{0,80}(not started|not yet started|TODO)' "$f" | grep -oE '^R[0-9]+' | sort -u)"
  if [ -n "$shipped" ] && [ -n "$notstarted" ]; then
    both="$(comm -12 <(printf '%s\n' "$shipped") <(printf '%s\n' "$notstarted") | tr '\n' ' ' | sed 's/ *$//')"
    [ -n "$both" ] && err "$rel" "describes [$both] as BOTH shipped and not-started. A session told to follow this plan redoes merged work."
  fi

  # --- P6: one current status record ------------------------------------------------
  # Two status sections is not a formatting nit: the reader believes whichever they hit
  # first, and on the measured plan that was the stale one. A superseded section is fine
  # — it just has to say so, in the section, where the reader is.
  statuses="$(grep -nE '^#{1,3}[[:space:]]+(Status|Where things stand|Current state)[[:space:]]*$' "$f" | cut -d: -f1)"
  n_status="$(printf '%s\n' "$statuses" | grep -c . || true)"
  if [ "${n_status:-0}" -gt 1 ]; then
    # THE WINDOW STOPS AT THE NEXT HEADING, and a fixed line count is why it has to.
    # A flat `ln,ln+4` window bleeds into whatever follows, so a section is scored
    # MARKED by text that belongs to the next one. It happened immediately: the seeded
    # negative case read "does not say it is superseded", the window reached it, `supersed`
    # matched, and the arm went silent on the exact defect it was written for. A window
    # that can read another section's text is not reading this section.
    unmarked=0
    while IFS= read -r ln; do
      [ -n "$ln" ] || continue
      # HERE-STRING, NOT A PIPE (I54b). `awk | grep -q` under pipefail answers with the
      # WRITER's EPIPE once the section clears the pipe buffer, so a long section reports
      # 'no marker found' on text that contains one — and P6 would then error on a plan
      # that had correctly marked its superseded record.
      sect="$(awk -v start="$ln" '
        NR < start { next }
        NR > start && /^#/ { exit }
        { print }
      ' "$f")"
      grep -qiE 'supersed|out of date|no longer current|see .*(RESUME|Start here)' <<<"$sect" || unmarked=$((unmarked+1))
    done < <(printf '%s\n' "$statuses")
    [ "$unmarked" -gt 1 ] && err "$rel" "carries $n_status status sections and $unmarked of them claim to be current. The reader believes whichever they reach first."
  fi

  # --- P10: a LIVE plan carries the RESUME ONE-LINER, naming its OWN path -----------
  # THE OPERATOR RESUMES A PLAN WITH EXACTLY ONE SENTENCE -- `READ and FOLLOW
  # docs/plans/<slug>.md` -- and nothing else. Every other arm here checks that a plan is
  # well formed once you are reading the right part of it. This one checks the thing that
  # happens BEFORE that: a fresh session gets one line, opens the file at the top, and acts
  # on whatever it meets first.
  #
  # WHAT THIS PROVES AND WHAT IT DOES NOT, stated plainly because the gap is the whole
  # false-positive argument. It proves the resume sentence EXISTS and that it names THIS
  # file. It cannot prove the plan is genuinely resumable -- that is a judgement about
  # content, and this repo's own rule is that a declaration of intent is never evidence
  # about content. What it buys is that an author who has to write the sentence has to
  # choose a path, and a path that is not this file's own is the failure that actually
  # happens: a plan copied from another plan carries the ancestor's resume line and sends
  # the session to the wrong file. That case is DETECTABLE and it is what the self-naming
  # clause is for.
  #
  # SCOPED TO LIVE PLANS, THE SAME WAY P9 IS, AND FOR THE SAME REASON. A discharged plan is
  # a record; nobody resumes it, and editing a spent file to bolt a resume line onto it
  # would be fabrication. Liveness is the absence of a discharge banner from the head
  # window -- the same place a resuming session looks before it starts executing.
  #
  # THE RESUME BLOCK'S NATURAL VOCABULARY COLLIDES WITH THE DISCHARGE BANNER'S, AND THE
  # COLLISION SILENCES THIS ARM AND P9 TOGETHER. A resume block exists to say "the status
  # records below this one are SUPERSEDED" -- and `SUPERSEDED` is a discharge token, so
  # writing that sentence inside the head window makes a LIVE plan read as a spent one.
  # Measured while this arm was being written: both live plans acquired the word in their
  # first twelve lines, both silently left the live corpus, and the arm passed a mutant whose
  # resume line pointed at a DIFFERENT plan. The control is what caught it -- the arm on its
  # own looked like it was working. Say "this block replaces it" in the head window and keep
  # the discharge vocabulary out of it.
  #
  # FALSE-POSITIVE SET, MEASURED BEFORE SHIPPING, as CLAUDE.md requires: over
  # `docs/plans/*.md` at the release that added this -- 25 plans, 23 spent and 2 live --
  # the set is EXACTLY THE TWO LIVE PLANS, both named, both fixed in the same commit.
  # Control in the same invocation: `READ and FOLLOW` appeared in 0 of 25 files, so the
  # zero was a real absence rather than a search that missed.
  # HEAD-WINDOW NARROWING, FALSE-POSITIVE SET at 3942456d5 over docs/plans/*.md: 53 plans, 4 live, 0 with the resume line below the window.
  #
  # THE MATCH IS ON THE BASENAME, NOT THE FULL PATH, and that is deliberate. A plan may
  # legitimately cite itself as `docs/plans/x.md` or as `x.md` depending on the sentence,
  # and requiring one spelling would fail a correct plan for punctuation. The basename is
  # the part that decides WHICH FILE the session opens, which is the thing being checked.
  if ! grep -qiE "$DISCHARGE_BANNER" <<<"$(head -12 "$f")"; then
    plan_base="$(basename "$f")"
    # HERE-STRING, NOT A PIPE (I54b), for the reason P6 and P9 both record: `grep -q` leaves
    # at its first match while the writer is still pushing, and under pipefail the pipeline
    # answers with the writer's EPIPE -- reporting NOT-FOUND on a file that contains it.
    # THE SENTENCE IS SOUGHT IN THE SAME HEAD WINDOW THE LIVENESS TEST READS, never the whole
    # file. A later action that QUOTES the one-liner satisfied a whole-file grep after the
    # resume line at the top was deleted, which is the line a fresh session actually meets.
    if ! grep -qiE "READ and FOLLOW.*${plan_base}" <<<"$(head -12 "$f")"; then
      err "$rel" "is a LIVE plan whose resume one-liner is missing from the head window (its first twelve lines). The operator resumes with exactly 'READ and FOLLOW $rel' and nothing else, so that sentence has to appear IN those lines, naming THIS file -- an inherited one from an ancestor plan sends the session somewhere else. Put it at the top, above the history, with the current state and the numbered next actions beside it."
    fi
  fi

  # --- P11: a LIVE plan tells its executor to re-derive the resume block after a merge ---
  # THE MERGE IS WHEN A HANDOFF GOES STALE, AND NOTHING ELSE MARKS THAT MOMENT. The block a
  # session followed becomes, at merge time, a description of work already done. A session
  # that stops there hands the next one an instruction to REDO IT -- which is the single
  # most expensive failure this file exists to prevent, because the cost is a whole session.
  #
  # MEASURED ON THIS REPO'S OWN PLAN, AT v0.417.0, TWICE IN ONE SESSION. The plan's action 1
  # still read "RUN THE TRIAGE SWEEP" after that sweep had merged. And when the figures were
  # corrected, the fix landed in the PROSE and not in the COMMAND beneath it: the file
  # asserted a manual-receipt control of 7 above a `grep` printing 5, and a resuming session
  # runs the command. Both were caught by a human asking "is this resumable?", which is
  # exactly the check that does not happen on its own.
  #
  # THIS ARM CANNOT VERIFY THE RE-DERIVATION HAPPENED, AND DOES NOT PRETEND TO. Whether a
  # figure was re-measured is a property of an action taken at a point in time, not of the
  # file's text, and an arm claiming otherwise would be a check that cannot fire. What it
  # binds is that every live plan TELLS its executor to do it -- the same standing this
  # repo's other required elements have, and the same one P3b has for the operator ping,
  # which is a required instruction for the identical reason: the reader who pays is not in
  # the session and cannot see that it was skipped.
  #
  # THE FALSE-POSITIVE SET WAS MEASURED BEFORE SHIPPING AND IS EMPTY. The corpus is 29
  # plans, of which 2 are live by the P9/P10 discharge test; both carry the instruction as
  # of this release, `pre-push-wall-clock.md` having been given one in the same commit. A
  # discharged plan is a record and is out of scope by construction, not by exemption.
  #
  # THE GRAMMAR IS LOOSE ON PURPOSE, for the reason P3b states: pinning an exact sentence
  # turns a required instruction into a copy-paste ritual. Any phrasing that ties re-deriving
  # or re-checking the plan's OWN state to the merge (or to stopping) satisfies it.
  if ! grep -qiE "$DISCHARGE_BANNER" <<<"$(head -12 "$f")"; then
    # HERE-STRING, NOT A PIPE (I54b), for the reason P6, P9 and P10 all record.
    if ! grep -qiE '(re-?deriv|re-?check|re-?deriv|refresh|re-?run|update)[^.]{0,120}(resume|status record|derive block|this (file|plan)|own state|numbered action)|(after|following)[^.]{0,40}merge[^.]{0,120}(re-?deriv|re-?check|resume|stale|resumab)' <<<"$(cat "$f")"; then
      err "$rel" "is a LIVE plan that never tells its executor to re-derive this file's own resume block after the merge. That is the moment a handoff goes stale -- the block just followed becomes a description of finished work -- and a session that stops there hands the next one an instruction to redo it. Measured at v0.417.0 on this repo's own plan: action 1 still said RUN THE TRIAGE SWEEP after the sweep had merged, and a corrected figure was fixed in the prose while the command beneath it kept printing the old number. Add it as a numbered action, not as advice."
    fi
  fi

  # --- P12: a LIVE plan carries a FRESH-RESUME CHECK, run from origin/main after the docs merge ---
  # P11 BINDS THE RE-DERIVATION AND CANNOT SEE WHERE IT LANDED. Measured at batch 52 of the
  # ledger drain: the re-derived resume block was written, every figure re-measured, this
  # validator green -- and the block sat on an UNMERGED branch. A fresh session resumes from
  # `main` with one sentence and reads whatever is there, so it would have met the previous
  # batch's block and re-scoped a shipped subject. Action 6 could not see that, because it
  # reads the working tree and a fresh session does not; the operator's question "is the plan
  # set for a fresh session resume?" is what caught it, which is the check that does not
  # happen on its own -- the same shape P11 records one step earlier.
  #
  # WHAT THE STEP IS, so the loose grammar below has a referent: a numbered action, placed
  # after the re-derivation action, whose SOLE job is to (1) merge the docs commit, (2) read
  # the plan from a FRESH CHECKOUT of origin/main as a stranger, (3) re-run the derive block
  # from there, (4) assert the next-action list names no id a commit on origin/main has
  # already shipped, and (5) run this validator there as the floor. Steps 1 and 4 are the two
  # the re-derivation action structurally cannot perform.
  #
  # THIS ARM CANNOT VERIFY THE CHECK RAN, for the reason P11 gives: an act at a point in time
  # is not a property of the text. It binds that every live plan TELLS its executor to do it,
  # tied to a fresh checkout or to origin/main -- the two words that separate this step from
  # P11's, which is satisfied by a re-derivation in the working tree.
  #
  # FALSE-POSITIVE SET, MEASURED BEFORE SHIPPING: over docs/plans/*.md at the release that
  # added this -- 38 plans, 2 live by the P9/P10/P11 discharge test -- the set is EXACTLY THE
  # TWO LIVE PLANS, neither of which carried the instruction; both were given one in the same
  # commit. Control in the same invocation: the grammar hit 0 of 38 before the edit, so that
  # zero was a real absence. PROVEN TO FIRE on a copy of the live plan with the step stripped,
  # driven by passing the copy's path as this script's argument.
  #
  # THE GRAMMAR IS LOOSE ON PURPOSE, as P3b and P11 are: any phrasing that ties resuming (or a
  # stranger's reading) to a fresh checkout, worktree, clone or origin/main satisfies it.
  if ! grep -qiE "$DISCHARGE_BANNER" <<<"$(head -12 "$f")"; then
    # HERE-STRING, NOT A PIPE (I54b), for the reason P6, P9, P10 and P11 all record.
    if ! grep -qiE '(fresh (checkout|worktree|clone|session)|origin/main)[^.]{0,200}(resum|stranger)|(resum|stranger)[^.]{0,200}(fresh (checkout|worktree|clone|session)|origin/main)' <<<"$(cat "$f")"; then
      err "$rel" "is a LIVE plan that never tells its executor to run a FRESH-RESUME CHECK from origin/main after the docs merge. P11's re-derivation happens in the working tree; a fresh session resumes from main and reads whatever landed there. Measured at batch 52 of the ledger drain: the re-derived block was complete and this validator green while it sat on an unmerged branch, so a fresh session would have read the previous batch's block and redone the batch. Add a numbered action after the re-derivation whose sole job is to merge the docs commit, read the plan from a fresh checkout of origin/main as a stranger, re-run the derive block there, and assert the next-action list names no shipped id."
    fi
  fi

  # --- P13: a LIVE plan ends by HANDING ITSELF to a local ai-dlc session, then stopping ---
  # OPERATOR INSTRUCTION, GIVEN AT BATCH 52 OF THE LEDGER DRAIN, in as many words: after the
  # plan is ready for a fresh session resume, look for a local ai-dlc session; if one is found
  # send it "READ and FOLLOW <relative path of this plan>"; once sent, the sending session has
  # no further work and does not communicate further with the receiver; if none is found there
  # is nothing further to do. It is the step that turns P12's "ready to resume" into a resume
  # that actually happens without the operator retyping the one-liner, and it has to be the
  # LAST action because its postcondition is that the sender is finished.
  #
  # WHAT THE STEP MUST SAY, so the loose grammar has a referent: the target is found through
  # ListAgents and is a LOCAL ai-dlc session (never the consumer's `graph-*` session, which
  # operator-rulings.md forbids handing a pull to); the message is the plan's own resume
  # one-liner; and the sender stops. The self-naming half is P10's job and is not repeated.
  #
  # THIS ARM CANNOT VERIFY THE SEND HAPPENED, for the reason P11 and P12 give. It binds that
  # every live plan tells its executor to do it, keyed on the one-liner appearing within a
  # sentence that names the session-discovery tool or a local/peer session.
  #
  # FALSE-POSITIVE SET, MEASURED BEFORE SHIPPING: over docs/plans/*.md at the release that
  # added this -- 38 plans, 2 live -- the grammar hit 0 of 38 before the edit (control in the
  # same invocation: `READ and FOLLOW` alone appears in 9), so the set is exactly the two live
  # plans, both given the step in the same commit. Proven to fire on a copy with the step
  # stripped, driven by passing the copy's path as this script's argument.
  #
  # GREP MATCHES PER LINE, AND PROSE WRAPS. The first grammar keyed the discovery tool and the
  # one-liner within one sentence, and fired on BOTH live plans that carried the step, because
  # the two tokens sat on different wrapped lines -- an arm that cannot pass its own subject.
  # The text is collapsed to one line first, and the join is the SEND verb beside the
  # one-liner (those two are always in one sentence), with the discovery tool required in the
  # handoff action's OWN window (not anywhere in the file).
  if ! grep -qiE "$DISCHARGE_BANNER" <<<"$(head -12 "$f")"; then
    # HERE-STRING, NOT A PIPE (I54b), for the reason P6, P9, P10, P11 and P12 all record.
    # THE HANDOFF ACTION MUST CARRY ListAgents ITSELF. A file-wide ListAgents is satisfied by
    # any other action, so a handoff that never names the discovery tool passed on a mention
    # elsewhere. The key is the action whose window holds the send beside the one-liner
    # (plan_action_windows collapses the wrap).
    p13_ok=0
    p13_wins="$(plan_action_windows "$f")"
    while IFS= read -r p13_rec; do
      [ -n "$p13_rec" ] || continue
      p13_win="${p13_rec#*$'\037'}"
      if grep -qiE 'SendMessage.{0,120}READ and FOLLOW|READ and FOLLOW.{0,120}SendMessage' <<<"$p13_win" \
         && grep -qF 'ListAgents' <<<"$p13_win"; then p13_ok=1; fi
    done <<<"$p13_wins"
    if [ "$p13_ok" -eq 0 ]; then
      err "$rel" "is a LIVE plan that never tells its executor to hand the plan to a local ai-dlc session once it is ready for a fresh resume. Operator instruction at batch 52: after the fresh-resume check passes, ListAgents; if a local ai-dlc session (never a graph-* one) is found, SendMessage it exactly 'READ and FOLLOW $rel' and stop -- no further work, no further communication with the receiver; if none is found there is nothing further to do. Add it as the LAST numbered action, and ListAgents must sit in the same numbered action as the send."
    fi
  fi

  # --- P14: a LIVE plan DESIGNATES THE LEAD in a numbered action, before any dispatch ----
  # THE OPERATOR WANTS THE MULTI-SESSION RELEASE TRAIN AS A STANDARD PLAN SHAPE. A lead that also
  # builds starves orchestration (scoping, allocation, slots and landing verification all wait on
  # it), and owners that build alone serialize the work that hands exist to parallelize. A plan
  # that never says who leads, that the lead surveys the other sessions, that the lead never
  # builds and that owners build through hands leaves each fresh session to improvise the shape.
  #
  # WHAT IT BINDS: a col-0 numbered action in the Next actions section carries the marker
  # `DESIGNATE THE LEAD` on the action LINE (case-sensitive: a structural token, not prose), and
  # that action's window, collapsed to one line, carries all of `ListAgents`, `never builds` and
  # `through hands` (the last two case-insensitive, any whitespace between the words). A marker
  # action that only points at another plan carries none of them and fails. `0.` and `0a.` are
  # accepted prefixes because the designation precedes the dispatch action and must not force
  # the renumbering that RESUME blocks and P-arm history cite.
  #
  # THIS ARM CANNOT VERIFY THE OPENING SURVEY HAPPENED, for the reason P11, P12 and P13 give: an act
  # at a point in time is not a property of the text. It binds that every live plan TELLS its
  # executor to designate, survey, orchestrate and build through hands.
  #
  # FALSE-POSITIVE SET, MEASURED BEFORE SHIPPING: over docs/plans/*.md -- 50 plans, 4 live and 46
  # spent by the P9 discharge test -- the set is EXACTLY THE FOUR LIVE PLANS, none of which
  # carried the marker when the arm was written; the marker actions are added in the same
  # release. Control in the same invocation: the P9 discharge loop printed 46 spent beside 4 live.
  # RE-MEASURED after the order and fourth-conjunct additions below: one run of this validator over
  # docs/plans left all 4 live plans QUIET with rc 0 (each carries its marker as the FIRST
  # numbered action and `no edits` inside the marker window).
  #
  # HOW THE GRAMMAR GOT HERE. The first draft keyed any numbered line carrying the phrase, and
  # three cases defeated it: (1) BLEED -- a pointer-only `0.` action scored by col-0 prose after
  # a blank line; (2) THE WRAP -- `never` and `builds` on different lines failed a per-line grep;
  # (3) HISTORY -- a wrapped `236.` line cited in the retrospective, outside the Next actions
  # section, satisfied the marker. plan_action_windows (above) is the narrowing for all three.
  # TWO MORE NARROWINGS, BOTH ADDED AFTER THE TIP ADVERSARY: (4) ORDER -- the header says the lead
  # is designated before any dispatch, yet a marker on action `9.` passed; the marker action must
  # now be the FIRST record plan_action_windows emits for the section. (5) A FOURTH CONJUNCT,
  # `no edits` (case-insensitive): this action plus P14 is the only carrier of "owners make NO
  # edits; every edit goes to a hand", and P14 checked only `through hands`. (6) A FIFTH CONJUNCT,
  # the hand subagent_types: both fixed strings `ai-dlc-hand-writer` AND `ai-dlc-hand-reader`. The
  # mandatory brief sentences live in those definitions under `.claude/agents/` (arm A8 of
  # scripts/validate-claude-rules.sh), so the designation action names the definitions rather than
  # restating the sentences. `.claude/agents/` alone is not accepted: unrelated text satisfies it.
  # Fixed strings, so no false-positive path. (7) SIX TRAIN-RULE LABELS: the operator's train rules, after "what's
  # taking so long for releases?", the sixth (BUNDLE ONLY TO CUT WALL CLOCK) the BL-1042 process review: ready
  # releases are collected onto one integration branch and gated once only when that cuts wall clock. They are bound by their labels. Labels are fixed strings, so
  # there is no false-positive path. A label carrying no rule text still passes, which is the same
  # limit as every other conjunct: P14 binds presence, never wording.
  if ! grep -qiE "$DISCHARGE_BANNER" <<<"$(head -12 "$f")"; then
    # HERE-STRINGS, NOT PIPES (I54b), for the reason P6 and P9 through P13 record.
    p14_seen=0; p14_ok=0; p14_missing=""; p14_idx=0; p14_pos=0
    p14_wins="$(plan_action_windows "$f")"
    while IFS= read -r p14_rec; do
      [ -n "$p14_rec" ] || continue
      p14_idx=$((p14_idx+1))
      p14_head="${p14_rec%%$'\037'*}"
      grep -qF 'DESIGNATE THE LEAD' <<<"$p14_head" || continue
      [ "$p14_seen" -eq 0 ] && p14_pos=$((p14_idx-1))
      p14_seen=1
      p14_win="${p14_rec#*$'\037'}"
      p14_m=""
      grep -qF 'ListAgents' <<<"$p14_win" || p14_m="$p14_m ListAgents"
      grep -qiE 'never[[:space:]]+builds' <<<"$p14_win" || p14_m="$p14_m 'never builds'"
      grep -qiE 'through[[:space:]]+hands' <<<"$p14_win" || p14_m="$p14_m 'through hands'"
      grep -qiE 'no[[:space:]]+edits' <<<"$p14_win" || p14_m="$p14_m 'no edits'"
      grep -qF 'ai-dlc-hand-writer' <<<"$p14_win" || p14_m="$p14_m 'ai-dlc-hand-writer'"
      grep -qF 'ai-dlc-hand-reader' <<<"$p14_win" || p14_m="$p14_m 'ai-dlc-hand-reader'"
      # --- BEGIN six train-rule labels (one block, so one edit removes it) ---
      for p14_lbl in 'RELEASES BEFORE MEASUREMENTS' 'SHORTEST GATE FIRST' 'NO IDLE SESSIONS' 'NO TIMING RUNS' 'RELEASE TEXT IS PREPARED IN ADVANCE' 'BUNDLE ONLY TO CUT WALL CLOCK'; do
        grep -qF "$p14_lbl" <<<"$p14_win" || p14_m="$p14_m '$p14_lbl'"
      done
      # --- END six train-rule labels ---
      if [ -z "$p14_m" ]; then p14_ok=1; elif [ -z "$p14_missing" ]; then p14_missing="$p14_m"; fi
    done <<<"$p14_wins"
    if [ "$p14_seen" -eq 0 ]; then
      err "$rel" "is a LIVE plan whose numbered actions never DESIGNATE THE LEAD: no column-0 numbered action in the Next actions section carries the phrase 'DESIGNATE THE LEAD' on its own line. The operator wants the multi-session release train as a standard plan shape -- a lead that also builds starves orchestration, and owners that build alone serialize the work. Add a numbered action (0. is accepted, before the dispatch action) headed 'DESIGNATE THE LEAD' whose body runs the opening survey via ListAgents, states the lead never builds and that owners build through hands."
    elif [ "$p14_pos" -gt 0 ]; then
      err "$rel" "is a LIVE plan whose numbered actions never DESIGNATE THE LEAD before the first dispatch: the marker sits on action number ${p14_pos} (counting from 0), after ${p14_pos} earlier action(s). The lead is designated BEFORE any dispatch, so the marker action must be the FIRST numbered action of the Next actions section (0. or 0a. is accepted). Move it to the front."
    elif [ "$p14_ok" -eq 0 ]; then
      err "$rel" "is a LIVE plan whose numbered actions never DESIGNATE THE LEAD completely: the marker action lacks${p14_missing} within its own window (the action line through the blank line before the next column-0 prose, the next action or the next heading, wrapped lines joined). A pointer to another plan is not a designation. The operator wants the multi-session release train as a standard plan shape -- a lead that also builds starves orchestration, and owners that build alone serialize the work. State in the action itself: ListAgents opening survey, the lead never builds, owners build through hands, owners make no edits (every edit goes to a hand), the hand subagent_types ai-dlc-hand-writer and ai-dlc-hand-reader, and the six train rules by label: RELEASES BEFORE MEASUREMENTS, SHORTEST GATE FIRST, NO IDLE SESSIONS, NO TIMING RUNS, RELEASE TEXT IS PREPARED IN ADVANCE, BUNDLE ONLY TO CUT WALL CLOCK."
    fi
  fi

  # --- P16: a plan carrying a `**Release owner rules` block tells each owner to READ it before its first edit ----
  # BL-1194. A fresh owner starts from the lead's per-owner brief; when that brief never names the block, the
  # owner works without the rules it carries (hands, the ACCEPTED reply, adversary timing).
  # WHAT IT BINDS: for every plan with a line opening `**Release owner rules`, the action-0 window (the
  # `DESIGNATE THE LEAD` action, from plan_action_windows) carries the bullet `**The owner-rules block.**`, and the
  # text of that bullet alone -- from its marker to the first fence, so the fenced block itself, which also sits in
  # the window, cannot satisfy it -- carries all of: this plan's own path, `**Release owner rules`, `Read tool` and
  # `before its first edit`. It binds presence, never wording, and cannot verify the lead sent it.
  # FALSE-POSITIVE SET, MEASURED BEFORE SHIPPING over docs/plans/*.md: the population (plans with a line opening
  # `**Release owner rules`) is exactly one plan, the plan carrying the block; it is quiet with the instruction
  # and fires without it. NARROWING THAT GOT IT THERE: the first draft tested the whole window, which includes the
  # fenced block that itself opens with `**Release owner rules`, so a plan with no instruction passed; the bullet
  # is cut out first.
  if grep -qE '^[[:space:]]*\*\*Release owner rules' "$f"; then
    p16_ok=0
    p16_wins="$(plan_action_windows "$f")"
    while IFS= read -r p16_rec; do
      [ -n "$p16_rec" ] || continue
      grep -qF 'DESIGNATE THE LEAD' <<<"${p16_rec%%$'\037'*}" || continue
      p16_win="${p16_rec#*$'\037'}"
      case "$p16_win" in *'**The owner-rules block.**'*) ;; *) continue ;; esac
      p16_seg="${p16_win#*'**The owner-rules block.**'}"
      p16_seg="${p16_seg%%'```'*}"
      if grep -qF "$rel" <<<"$p16_seg" && grep -qF '**Release owner rules' <<<"$p16_seg" \
         && grep -qF 'Read tool' <<<"$p16_seg" && grep -qF 'before its first edit' <<<"$p16_seg"; then p16_ok=1; fi
    done <<<"$p16_wins"
    if [ "$p16_ok" -eq 0 ]; then
      err "$rel" "carries a '**Release owner rules' block but its DESIGNATE THE LEAD action never tells each owner to read it first (BL-1194, P16). In that action's '**The owner-rules block.**' bullet, say the per-owner brief names the block by path ('$rel') and heading ('**Release owner rules') and tells the owner to read it with the Read tool before its first edit."
    fi
  fi

  # --- P7: an instruction that ships its own opt-out --------------------------------
  # THE DEFECT, measured on this repo's own runbook before it was handed over. A section
  # told a graph session to run a consolidation pass. Beside it sat a fenced decision
  # table -- `ok -> no target, stop` / `OVER -> run it` -- and a paragraph of sizes
  # "for the record". Every figure in it was true and freshly measured. Together they
  # were an OPT-OUT KIT: a session told to do a thing, reading in the same section that
  # its subject looks healthy, can talk itself out of the work and cite the plan while
  # doing so. The operator's words for it are the name of this arm.
  #
  # A plan is a set of instructions. If an action is genuinely conditional, the condition
  # belongs in the numbered action list where the executor decides it deliberately -- not
  # in a code comment beside the instruction, where it reads as permission.
  #
  # WHY THE GRAMMAR IS THIS NARROW, and it is the whole false-positive argument. The arm
  # matches ONE shape: a `#` comment carrying an arrow that resolves an outcome to NOT
  # acting. Measured over `docs/plans/*.md` at the release that shipped it -- 9 plans,
  # every one of them long and instruction-dense -- the false-positive set is EMPTY, and
  # the same expression fires on the historical revision that carried the defect
  # (`git show dd9caf3`, line 452). Prose conditionals are deliberately out of scope:
  # "a different answer means STOP and ping the operator" is a correct instruction and
  # this arm must never touch it.
  #
  # A WARNING, NOT AN ERROR, and that is not timidity. Conditional steps are legitimate
  # -- this repo's own runbooks stop on a stamp mismatch. What the arm can prove is the
  # SHAPE, never that this particular condition is illegitimate, so it names the line and
  # leaves the judgement with the author. The binding statement is in CLAUDE.md.
  while IFS= read -r hit; do
    [ -n "$hit" ] || continue
    warn "$rel" "line ${hit%%:*} is an opt-out inside an instruction: a comment that maps an outcome to NOT doing the work ('${hit#*:}'). If the action is conditional, put the condition in the numbered action list where the executor decides it; beside the instruction it reads as permission to skip."
  done < <(grep -nE '^[[:space:]]*#.*(->|→).*([Ss]top|[Ss]kip|do not|don.t|nothing to (do|rotate)|no [A-Za-z-]+ (target|subject))' "$f" | cut -c1-200)

  # --- P15: no cloud spawn (the block above the loop) -- every plan outside the archive, spent ones too.
  case "$rel" in docs/plans/archive/*) ;; *) p15_scan "$rel" ;; esac
done

# --- P15, the rulebook pass: no-argument runs only, and an empty corpus is refused.
if [ "$#" -eq 0 ]; then
  p15_n=0
  while IFS= read -r f; do
    [ -n "$f" ] || continue
    p15_n=$((p15_n+1)); p15_scan "$f"
  done < <(find .claude/rules .claude/agents -name '*.md' 2>/dev/null | sort)
  [ "$p15_n" -gt 0 ] || err ".claude/rules" "P15 examined no .claude/rules/*.md file, so its rulebook pass checked nothing. A glob that matches nothing must not report success."
  p14b_scan CLAUDE.md
fi

echo "validate-plan-shape: ${#FILES[@]} plan(s) checked, $errs error(s), $warns warning(s)."
[ "$errs" -eq 0 ] || exit 1
exit 0
}

# ===================================================================================
# P15 -- NO INSTRUCTION SPAWNS A HAND IN THE CLOUD.
#
# THE RULING. Hands run on this machine as background agents: a writing hand gets worktree
# isolation, a read-only hand none. The cloud isolation value is never an instruction.
#
# THE DEFECT. A misread operator sentence was written into a plan and a rulebook as "every
# spawn passes the cloud isolation value", then copied into five more plans, so every later
# lead read it as standing policy. docs/context-hardening-notes.md R40 carries the episode.
#
# THE GRAMMAR. `isolation` followed within four non-letters by `remote` catches the keyed form
# in any quoting; a quoted or backticked `remote` alone catches the bare value, which the
# drain plan spelled on wrapped lines with no `isolation:` beside it. Per-line matching
# suffices because the quoted token never wraps. A bare-word match is NOT used: unquoted
# `remote` is git vocabulary (`git remote`, `ls-remote`) across this corpus. There is NO
# negation exemption: the drain plan's offending lines sat beside negation words. Corrected
# text names "the cloud isolation value" and never spells the token.
#
# SCOPE. Every plan in the run's corpus outside docs/plans/archive/, live AND spent: three
# spent plans carried the instruction, and a spent plan is still read and copied, so the call
# in vps_main's loop is NOT behind the discharge-banner guard P9-P14 share. Plus, in the
# default no-argument run only, every `.claude/rules/` and `.claude/agents/` file as a separate pass that refuses
# an empty corpus; an argv run is a question about named plans and never scans rulebooks.
#
# DEFINED HERE, BELOW vps_main, so the arm moves no line that other files cite by number.
#
# THE FALSE-POSITIVE SET IS EMPTY, measured at the commit that shipped this arm by running it
# over its whole scope after the twelve offending lines it found there were rewritten.
# ERROR tier.
# ===================================================================================
p15_scan() { # p15_scan <file> -- one ERROR per offending line, through vps_main's err()
  local hit re="isolation[^a-z]{0,4}[\"'\`]?remote|[\"'\`]remote[\"'\`]"
  while IFS= read -r hit; do
    [ -n "$hit" ] || continue
    err "$1" "line ${hit%%:*} instructs a cloud spawn ('${hit#*:}'). Hands run on this machine as background agents: a writing hand passes isolation \"worktree\", a read-only hand passes none, and the cloud isolation value is never used."
  done < <(grep -niE "$re" "$1" | cut -c1-200)
  p14b_scan "$1"
}

# ===================================================================================
# P14b -- THE ROLL CALL HAS ONE DEFINITION, docs/roll-call.md, AND NOTHING ELSE RESTATES IT.
#
# WHAT IT BINDS. In every file P15 scans (each docs/plans/*.md outside docs/plans/archive/, live
# AND spent, and on the no-argument run each .claude/rules/*.md) plus, on the no-argument run,
# CLAUDE.md: no SENTENCE that mentions the roll call carries (a) an interval -- `every <digit>`
# or a digit followed by min/hour, hyphenated or not -- or (b) procedure text: re-read, in chunks,
# offset and limit, arms the next, cron, one-shot, exempt, PAUSED, CLOSABLE. A bare citation of
# `docs/roll-call.md` is legal; a citation does NOT excuse (a) or (b). Separately (N1), the
# CURRENT interval, derived at run time from the first "<N> min" figure in docs/roll-call.md,
# is refused in any scanned file with or without roll-call words; a missing or interval-less
# docs/roll-call.md is an ERROR, never a silent pass. docs/roll-call.md itself is never in the
# population and the function errs if handed it.
#
# THE WINDOW is one sentence: wrapped lines joined, closed by a period followed by whitespace or
# end of line (`.**` and `.)` included), a blank line, a heading, or the start of a list or
# numbered item. A period inside `docs/roll-call.md` or `operator-rulings.md` does not close it.
#
# FALSE-POSITIVE SET, MEASURED BEFORE SHIPPING over docs/plans/*.md (spent and live),
# .claude/rules/*.md and CLAUDE.md at the tip: EMPTY (re-run in the commit message). The first
# draft keyed a whole numbered action, and the graph watch's "every 10 minutes" six lines below
# a roll-call mention fired; the sentence window is the narrowing. A per-line citation exemption
# would have fired on operator-rulings.md's wrapped citation and is not used. Near-misses held
# quiet by the digit-only interval class and the sentence window: "every other", "NO IDLE
# SESSIONS. At roll call, ...", "Re-run it at every roll call." At the parent of the commit that
# centralised the roll call, every file that restated the interval fires. ERROR tier.
# ===================================================================================
p14b_scan() { # p14b_scan <file> -- one ERROR per offending sentence, through vps_main's err()
  local hit
  case "$1" in docs/roll-call.md) err "$1" "P14b was handed the roll-call definition itself; it is never in the population."; return 0 ;; esac
  [ -f "$1" ] || return 0
  if [ ! -f docs/roll-call.md ]; then
    err "docs/roll-call.md" "P14b cannot read the roll-call definition (missing), so it cannot derive the current interval."; return 0
  fi
  while IFS= read -r hit; do
    [ -n "$hit" ] || continue
    case "$hit" in
      0:NOINT:*) err "docs/roll-call.md" "carries no '<N> minutes' interval, so P14b cannot derive the current interval. The definition states it in its header." ;;
      *) err "$1" "line ${hit%%:*} restates the roll call outside docs/roll-call.md ('${hit#*:}'). The roll call has ONE definition, docs/roll-call.md, and its interval and procedure live only there; cite it with no interval and no procedure beside it." ;;
    esac
  done < <(awk '
    function check(w, ln,   l) {
      l = tolower(w)
      if (l !~ /roll[ -]?call/) return
      if (l ~ /every[[:space:]]+[0-9]/ || l ~ /[0-9][ -]?(min|hour)/) print ln ": interval: " substr(w, 1, 110)
      else if (l ~ /re-?read|in chunks|offset and limit|arms? the next|cron|one-shot|exempt|paused|closable/) print ln ": procedure: " substr(w, 1, 110)
    }
    function flush() { if (buf != "") check(buf, start); buf = "" }
    FILENAME == ARGV[1] { if (N == "" && match(tolower($0), /[0-9]+[ -]?min/)) { N = substr(tolower($0), RSTART, RLENGTH); gsub(/[^0-9]/, "", N) } ; next }
    FNR == 1 && N == "" { print "0:NOINT:" }
    {
      if ($0 ~ /^[[:space:]]*$/ || $0 ~ /^#/ || $0 ~ /^[[:space:]]*([-*]|[0-9]+[a-z]?[.)])[[:space:]]/) flush()
      if (N != "" && $0 ~ ("(^|[^0-9])" N "[ -]?min")) print FNR ": current interval: " substr($0, 1, 110)
      if (buf == "") start = FNR
      buf = (buf == "" ? "" : buf " ") $0
      while (match(buf, /[.][*)`]*([ \t]|$)/)) {
        check(substr(buf, 1, RSTART), start)
        buf = substr(buf, RSTART + RLENGTH)
        if (buf ~ /^[[:space:]]*$/) buf = ""
        start = FNR
      }
    }
    END { flush() }' docs/roll-call.md "$1" | cut -c1-260)
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vps_main "$@"
