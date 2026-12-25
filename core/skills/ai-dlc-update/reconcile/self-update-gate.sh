#!/usr/bin/env bash
# reconcile-region: exempt — step 2s gate. Its verdict is consumed before step 5 renders this region, and it decides whether a machinery slice is cut at all.
# self-update-gate.sh — may the autonomous self-update cycle PUSH, or must it defer?
#
# THE DEFECT THIS EXISTS FOR. SKILL.md step 2 runs the machinery self-update autonomously: it cuts
# a branch, writes the machinery slice, runs the derived fixtures, pushes, opens a PR and
# squash-auto-merges — with no operator gate. The machinery slice includes `core/scripts/*`, and the
# consumer's own `.githooks/pre-push` INVOKES several of those scripts. So the cycle can install a
# validator that then fails the very push the cycle is making, on layer state that predates it and
# whose remedy is rulebook-side work the cycle deliberately does not do.
#
# Observed at v0.183.0 on the reference consumer, filed as
# `PC-S308-SELF-UPDATE-INSTALLS-THE-VALIDATOR-THAT-BLOCKS-ITS-OWN-PUSH`. The ERROR tier shipped in
# that release fires on three pre-existing declaration defects; step 2 would have installed it and
# then been unable to push. When this was filed, SKILL.md had a failed push commit locally and
# continue, which left an orphaned local branch whose push was PERMANENTLY blocked and a
# `skill_version` advanced on a commit that would never merge. Step 2 now discards the cycle on a
# failed push and marks the branch UN-SYNCED for the invocation, so steps 3–5 still report and step
# 6 refuses `apply` — no orphan, but no self-update either, on every pull until the layer state is
# fixed by hand. The operator who hit this had to derive the collapsed ordering by hand.
#
# THE GATING SET IS DERIVED, NEVER LISTED. Which scripts can block a push is a property of the
# consumer's pre-push hook, so it is read out of that hook: every `scripts/ai-dlc/<name>.sh` it
# invokes. Hand-listing them here would rot the moment the hook gains a step — and the hook gaining
# a step is exactly when this check matters most. This file names none of them.
#
# GATING MEANS THE HOOK READS THE SCRIPT'S EXIT STATUS, and each run asks the hook's own question.
# For every hook-named script the pull changes, the argv is DERIVED from the hook line that runs it
# at command position and whose status the hook reads; both copies run with that argv, from the
# consumer root, fed the ref line the push will send. A script the hook only MENTIONS (a list
# entry, an existence test, printf text) or runs only where its status is discarded is not gating
# and reads OK with that reason. A status-read line whose argv span holds a `$`, or two such lines
# with different argv, reads UNDECIDED. A bare probe asks a question the hook never asks: the
# renderer exits 2 bare on both sides while the hook's `--check --root .` goes 0 to 1 (BL-456).
#
# A SCRIPT IS ALSO GATING FOR THE LIBRARY BEHIND IT (BL-1384). A hook-named script whose own blob the pull
# leaves alone still counts as changed when its text at theirs names the basename of a changed core/scripts/
# file that is not itself a hook-named `.sh`, or names `py-exec.sh` while the pull changes any file in a
# SUBDIRECTORY of core/scripts/. Its incoming side is the consumer's own copy of the script beside the files the pull writes.
# LIMITS. It applies only where the hook-line scan resolves the script (an R row, no X and no U row) and the
# consumer holds the script; every other script keeps the verdict its own blob gives it. The name is
# matched in the script's text, comments included, one level deep: a library reached only through another
# library is not followed.
#
# RESIDUE, NOT BUILT. Both runs see the consumer's CURRENT `.claude/schemas/` and every other
# non-script input the scripts resolve from `AI_DLC_PROJECT_ROOT`. A pull whose incoming script is
# fine but whose incoming SCHEMA makes it fail is outside this differential.
#
# THE VERDICT IS A DIFFERENTIAL, NOT AN EXIT CODE. Running the incoming copy from a temp path can
# fail for reasons that have nothing to do with its findings, so each gating script runs TWICE
# under identical conditions, incoming and current, each staged beside its own siblings (the
# incoming one beside `core/scripts/` at theirs, the current one beside the consumer's installed
# `scripts/ai-dlc/`):
#
#   equal codes                   -> OK         no differential signal. An equal NON-ZERO under the
#                                               hook's argv is a pre-existing failure; the push
#                                               wrapper `self-update-push.sh` meets it as
#                                               HOOK-REFUSED (exit 3), not this table.
#   incoming 0                    -> OK
#   current 0, incoming non-zero  -> DEFER      the incoming version finds something new. Real.
#   unequal non-zero              -> UNDECIDED  a real change nobody can attribute.
#
# MODES
#   self-update-gate.sh <dist-repo> <base-sha> <theirs-ref> <consumer-root>
#       classify. The only mode step 2 runs. (arg order matches layer-drift.sh)
#   self-update-gate.sh --no-safe-stop-advice <dist-repo> <base-sha> <theirs-ref> <consumer-root>
#       classify WITHOUT the SAFE-STOP walk. A fixture seam: it prints NOT-A-VERDICT on stderr, and no
#       shipped caller passes it.
#   self-update-gate.sh --safe-stop <dist-repo> <base-sha> <theirs-ref> <consumer-root>
#       print the FURTHEST release ref in base..theirs that still self-updates cleanly, or
#       nothing (rc 1) if even the first one defers. See below for why this exists.
#
# WHY --safe-stop EXISTS. A DEFER verdict is correct and it is also a dead end: it says the
# machinery slice cannot stand alone, so the slice folds into the gated apply at step 7 --
# which runs AFTER step 3's classify. Any improvement to the CLASSIFIER therefore arrives one
# phase too late to classify the pull that delivers it, and the operator sees a report written
# by the engine they were trying to replace.
#
# Measured on the reference consumer at 0.274.0 -> 0.277.0: this gate returned DEFER, classify
# ran the stale engine, and three overrides upstream had just ABSORBED were reported as
# ordinary HARD-OVERRIDE-DRIFT-SECTION -- "re-adopt the new wording" -- which is the exact
# misreading override_supersessions was built to end. The remedy was to stop at 0.275.0 first,
# where the slice is machinery-only, and nothing in the tree said so or could be asked.
#
# THE CANDIDATES ARE RELEASE COMMITS, not every commit: the stamp records a VERSION, so a
# mid-release stop is not a state a consumer can hold. And the verdict per candidate is
# obtained by RUNNING THIS SCRIPT, never by re-deriving its arms -- a second implementation of
# the predicate is the one whose bugs nobody finds, and the walk must agree with the gate by
# construction rather than by review.
#
# Output: TSV — STATUS<TAB>SCRIPT<TAB>DETAIL
#   SELF-UPDATE-OK        nothing in the slice can block the push; proceed autonomously.
#   SELF-UPDATE-DEFER     an incoming script the consumer's pre-push runs fails on the consumer's
#                         EXISTING tree. Do NOT cut the self-update branch and do NOT push. Fold
#                         the machinery slice into the gated apply, where the operator fixes the
#                         layer state and machinery + rulebook land on one branch.
#   SELF-UPDATE-UNDECIDED the differential could not attribute the failure. Report it; treat as
#                         DEFER, because acting autonomously on an unattributable failure is the
#                         one thing this gate exists to prevent.
#   SELF-UPDATE-CARRY     ADVISORY, and it accompanies any verdict including OK. One row per
#                         machinery path the consumer has DIVERGED on. It does not stop the
#                         cycle; it removes that path from it. Step 2 writes none of them and
#                         carries each to the step-7 gated apply, where apply.sh already emits
#                         a WORKLIST semantic-merge row. A CARRY row beside an OK verdict means
#                         "self-update the rest, hand this path to the operator" -- the case
#                         step 2 previously had no disposition for at all.
#   SELF-UPDATE-UNDECIDED, script `pre-push`
#                         either the consumer is a SUBDIRECTORY of an enclosing repository, so
#                         the push would run that repository's hook (an unsupported layout), or
#                         the hook the push will run could not be determined from the range.
#                         This gate NEVER runs the consumer's hook and emits no `pre-push` OK
#                         row: whether the consumer's own push is refused on the tree as it
#                         stands is answered by `self-update-push.sh`, which runs the hook git
#                         would run exactly once, on the tree and hook actually pushed, and
#                         reports HOOK-REFUSED (exit 3) without pushing.
#
# WHY THE PUSH IS WRAPPED RATHER THAN A PLAIN `git push` CLASSIFIED BY ITS OUTPUT: a pre-push hook
# refusal and a remote-side rejection both exit 1 with the same stderr shape, so nothing after the
# fact separates "the consumer's own gate refused this tree" (DEFER) from "the transport failed"
# (UN-SYNCED); the wrapper runs the hook itself and pushes with `--no-verify` only after it passed.
#   SELF-UPDATE-SAFE-STOP accompanies every DEFER: the furthest release in the range that DOES
#                         self-update cleanly, so the operator can split the pull and land the
#                         engine before it is used — or the explicit statement that no such
#                         release exists, which is a different answer from silence. When the
#                         consumer's own `skill_commit` is already at or past the named ref its
#                         machinery has already landed, and the row says the split buys nothing
#                         rather than recommending a hop that would advance only the rulebook.
# Exit:   0 ALWAYS. A classifier, not a gate — the CALLER decides. (layer-drift.sh shares the
#         classifier posture but NOT the exit: it exits 2 when a row could not be written.)
#
# THE VERDICT IS RECORDED, NOT ONLY PRINTED. Step 2 cuts a branch, writes the machinery slice,
# pushes and auto-merges without an operator, and until this record existed the only artifact of
# the DECISION was the model's own PR-body narration. Every classify run therefore writes
# `$CONSUMER/_bmad-output/ai-dlc-update/self-update-gate-<ts>.md`: a header carrying the FULL
# resolved shas of base and theirs, then every emitted row byte-identical to stdout, then the
# digest of every consumer file the verdict READ, then a `# verdict:` trailer derived from those
# rows. `self-update-fixtures.sh`, the gate-record checker `self-update-push.sh` runs before the
# hook, READS that record and refuses the push without a matching OK — the requirement lives there
# and is not restated here.
#
# ONE EMIT PATH WRITES BOTH SINKS. `emit()` renders the row once and sends that one string to
# stdout and to the record buffer; a second printf spelling the row again is a second grammar
# that drifts from the first with nothing comparing them.
#
# NOT UNDER `--safe-stop`, AND NOT INSIDE ONE. `advise_safe_stop` spawns a walk that spawns one
# nested classify per release candidate in the range, each of which would otherwise write its own
# record naming a ref the operator never asked about — and the newest-record read downstream would
# then answer with a candidate's verdict. `AI_DLC_GATE_IN_SAFE_STOP` is the same guard arm C and
# the advisory already use, and it is EXPORTED before the walk's loop because the child is a
# separate process.
#
# AN UNRECORDABLE VERDICT IS UNDECIDED. If the directory or the file cannot be created, the row
# says so: an autonomous write whose decision left no artifact is the defect this record exists
# for, and reporting OK anyway would ship exactly that.
sug_main() {
set -uo pipefail

SELF_SRC="${BASH_SOURCE[0]}"

# ONE LOADER FOR THE TWO FUNCTIONS THIS GATE BORROWS FROM `preclassify.sh`, because two callers now
# need them: arm C below, and the `--safe-stop` walk, which runs BEFORE arm C is reached and has to
# ask the same "which paths are machinery" question per candidate. A second extraction spelled in
# the walk would be a second grammar for one join, and the two drift with nothing comparing them.
# The reasoning for the `eval` of the function's own text lives at arm C, where it was first made.
gate_load_preclassify() { # gate_load_preclassify <preclassify.sh> -> defines machinery_paths, map_consumer
  GATE_PRE_SRC="$1"
  eval "$(awk '/^machinery_paths\(\) \{/,/^\}/' "$1" 2>/dev/null | awk '{ gsub(/"\$0"/, "\"$GATE_PRE_SRC\""); print }')"
  eval "$(awk '/^map_consumer\(\) \{/,/^\}/' "$1" 2>/dev/null)"
}

# `--no-safe-stop-advice` IS A TEST SEAM, AND IT IS AN ARGUMENT SO NOTHING INHERITED CAN SET IT. It skips
# `advise_safe_stop` and nothing else: the record, the layout arm and every verdict arm still run. The variable
# is assigned unconditionally first, so an exported GATE_NO_SS_ADVICE in a consumer's environment is overwritten,
# and it is never exported, so the nested classify runs never see it. No shipped caller passes it
# (self-update-join-gate asserts that); a run that does prints NOT-A-VERDICT on stderr, because a DEFER without
# its SAFE-STOP row is not the answer step 2 is contracted to read.
GATE_NO_SS_ADVICE=""
if [ "${1:-}" = "--no-safe-stop-advice" ]; then
  shift
  GATE_NO_SS_ADVICE=1
  if [ "${1:-}" = "--safe-stop" ]; then
    printf 'self-update-gate: --no-safe-stop-advice applies to a classify run only, never to --safe-stop\n' >&2
    exit 2
  fi
  printf 'self-update-gate: NOT-A-VERDICT -- --no-safe-stop-advice skipped advise_safe_stop; this output is a test reading, never an answer for step 2\n' >&2
fi

if [ "${1:-}" = "--safe-stop" ]; then
  shift
  SS_DIST="${1:?usage: self-update-gate.sh --safe-stop <dist-repo> <base-sha> <theirs-ref> <consumer-root>}"
  SS_BASE="${2:?}"; SS_THEIRS="${3:?}"; SS_CONSUMER="${4:?}"

  # Release commits in base..theirs, OLDEST FIRST. A release is a commit that moves VERSION --
  # derived, because any hand-list of release shas rots on the next release, and the file that
  # defines a release is the one the release-triple validator already keys on.
  ss_cands="$(git -C "$SS_DIST" rev-list --reverse "${SS_BASE}..${SS_THEIRS}" -- VERSION 2>/dev/null)"
  if [ -z "$ss_cands" ]; then
    # NOT A SILENT ZERO. No release boundary in the range is a real answer (a docs-only range),
    # and it is also what a bad BASE looks like. Say which, on stderr, and return nothing.
    if git -C "$SS_DIST" rev-parse -q --verify "${SS_BASE}^{commit}" >/dev/null 2>&1; then
      printf 'self-update-gate --safe-stop: no commit touches VERSION in %s..%s, so there is no intermediate release to stop at.\n' "$SS_BASE" "$SS_THEIRS" >&2
    else
      printf 'self-update-gate --safe-stop: base %s does not resolve in %s — the range is unreadable, which is NOT the same as empty.\n' "$SS_BASE" "$SS_DIST" >&2
    fi
    exit 1
  fi

  # EVERY CANDIDATE IS EVALUATED, AND THE LATEST CLEAN ONE WINS. The first cut stopped at the
  # first candidate that deferred, on the reasoning that a later clean ref sits "behind" the
  # coupling — and that reasoning is wrong, because each verdict is computed BASE→candidate,
  # never incrementally. A release that introduces a coupling and a later one that resolves it
  # both sit in the range, and base→later is then a single clean hop that lands strictly more
  # than the early stop would. Breaking early silently under-reports how far the operator can
  # go, which is the same shape as any other check that answers before it has looked.
  #
  # The nested classify runs must not advise. This is a COST guard, not a termination one, and
  # the distinction is worth stating because the first version of this comment claimed
  # termination and a mutant removing the guard came back GREEN — the recursion is naturally
  # bounded, since a nested walk covers a strictly shorter range. What it buys is that a
  # deferring candidate does not trigger a full sub-walk of its own, which would make the whole
  # thing quadratic in the number of releases in the range. Set before the loop so every child
  # inherits it.
  export AI_DLC_GATE_IN_SAFE_STOP=1
  ss_best=""
  # A CANDIDATE THAT DOES NOT DEFER IS NOT YET A SAFE STOP. The advisory this walk feeds tells the
  # operator "its slice self-updates cleanly, so the engine lands" -- and a release whose
  # base..candidate slice changes NO machinery path lands no engine at all. Measured on a consumer:
  # the walk named a release whose slice carried 0 machinery paths (a control on `core/` read 1),
  # and the operator spent a full pull loop splitting at a ref that changed nothing step 2 writes.
  # Not deferring is necessary and not sufficient; the slice must also MOVE machinery.
  #
  # THE NESTED VERDICT CANNOT ANSWER THIS, and keying on its text is the trap. Its OK row at the
  # core/scripts/ arm ("this pull changes no core/scripts/ path") says only that nothing the
  # pre-push invokes is replaced: a slice that changes a reconcile classifier and no script emits
  # it too, and that slice is exactly the engine-landing hop the split exists for. So the test is
  # the slice against the FULL machinery set, from the same `machinery_paths()` arm C reads --
  # never a core/scripts/ prefix, never a hand list.
  #
  # FAIL CLOSED, the same doctrine as the DEFER/UNDECIDED skip: a machinery set that could not be
  # resolved, or a diff that could not be read, is not evidence the slice lands anything, and
  # naming the candidate anyway would recommend a split nobody showed to be worth a pull.
  gate_load_preclassify "$(dirname "$SELF_SRC")/preclassify.sh"
  for ss_c in $ss_cands; do
    [ "$ss_c" = "$SS_THEIRS" ] && continue          # the full pull is what the caller already asked
    # THE KEEP TEST RUNS FIRST because it is a diff and a set, where the nested verdict is a whole
    # classify: a candidate that lands no machinery is dropped before it costs one. `--no-renames`,
    # because a machinery file renamed OUT of the set otherwise lists only its destination, and the
    # slice that removes it from the engine reads as touching no machinery at all.
    command -v machinery_paths >/dev/null 2>&1 || continue
    ss_mrc=0
    ss_mset="$(DIST="$SS_DIST"; BASE="$SS_BASE"; THEIRS="$ss_c"; machinery_paths)" || ss_mrc=$?
    [ "$ss_mrc" -eq 0 ] && [ -n "$ss_mset" ] || continue
    ss_diff="$(git -C "$SS_DIST" -c core.quotePath=false diff --no-renames --name-only "${SS_BASE}..${ss_c}" 2>/dev/null)" || continue
    [ -n "$ss_diff" ] || continue
    ( : ); grep -qxF -f <(printf '%s\n' "$ss_mset") <<<"$ss_diff" || continue   # the slice lands machinery
    ss_out="$(bash "$SELF_SRC" "$SS_DIST" "$SS_BASE" "$ss_c" "$SS_CONSUMER" 2>/dev/null)"
    case "$ss_out" in
      *SELF-UPDATE-DEFER*|*SELF-UPDATE-UNDECIDED*) continue ;;
    esac
    ss_best="$ss_c"
  done
  [ -n "$ss_best" ] || exit 1
  printf '%s\n' "$ss_best"
  exit 0
fi

DIST="${1:?usage: self-update-gate.sh <dist-repo> <base-sha> <theirs-ref> <consumer-root>}"
BASE="${2:?}"
THEIRS="${3:?}"
CONSUMER="${4:?}"

# ---- THE VERDICT RECORD ------------------------------------------------------------------
# `$CONSUMER/_bmad-output/ai-dlc-update/self-update-gate-<ts>.md`, same `TS` grammar and same
# directory as `self-update-push.sh`'s refusal record, and `.md` for the same measured reason: a
# reference consumer's `.gitignore` carries `*.log` and `*.txt`, so either of those would
# produce an artifact that exists on disk and vanishes from every `git status` afterwards.
#
# THE RECORD IS A FILE, NOT A VARIABLE, and that is a correctness choice. Rows are emitted from
# inside `while … done <<EOF` loops and from functions; an append to a file survives any
# subshell the control flow acquires later, where an accumulated variable would be lost with no
# symptom other than a short record.
#
# THE TRAILER IS WRITTEN BY THE EXIT TRAP. This gate has five `exit 0` terminals and a fall-off
# end; flushing at each of them is six chances to add a seventh terminal that records nothing.
# One trap also owns the `$TMP` cleanup, so there is exactly one EXIT handler in the file — a
# second `trap … EXIT` would silently replace the first.
#
# AND THE RECORD NAMES ITS INPUTS, BECAUSE base/theirs ALONE DO NOT IDENTIFY THE ANSWER.
# Measured: the same command flips DEFER to OK once step 2 has written the slice — 2 DEFER rows
# before the write, 4 OK after, 2 DEFER again on revert — because the differential runs the
# CONSUMER'S CURRENT copy of each gating script against the incoming one, and the write replaces
# the current copy. A record keyed on the range alone therefore accepts a post-write re-run as an
# approval of the pre-write question. `mechanism-design.md`: a record a program writes from its
# own input is a record of INTENT; what makes this one a record of the DECISION is the digest of
# every consumer file the decision read.
#
# THREE COLUMNS, SORTED, ONE PER FILE READ:
#   `# input: <consumer-relative path | ->\t<digest-at-record | ABSENT>\t<core-relative path | ->`
# Column 3 exists because the digests CANNOT survive step 2's own write — gate, write, run the
# fixtures is the real order, and 6 of 9 recorded inputs read MOVED on this gate's seed with the
# write simulated. It lets the reader accept "now equals the recorded digest, OR now equals the
# blob at theirs for this core path", the second being exactly what the slice writes. Column 1
# `-` marks the distribution's fallback hook, the only file here not read from the consumer.
#
# THE STAMP IS NOT AMONG THEM. Step 2 rewrites `.claude/.ai-dlc-version` between this gate and
# the runner by design, so its digest can never survive and it has no core origin to be accepted
# by the theirs rule either. The reasoning is beside the recording site.
# ONE TEMP DIRECTORY FOR THE WHOLE RUN, created before the record opens because the record is
# ASSEMBLED here (see `gate_record_open`) and the differential reuses it.
# `gate_exit_cleanup` removes it — no second `trap … EXIT` anywhere in this file.
TMP="$(mktemp -d "${TMPDIR:-/tmp}/self-update-gate-XXXXXX")"
GATE_REC=""
GATE_REC_FINAL=""
GATE_REC_DIR="$CONSUMER/_bmad-output/ai-dlc-update"

# THE INPUT BUFFER IS A FILE FOR THE REASON THE RECORD IS. `INVOKED` is walked in a `while … read`
# fed by a here-document and arm C's rows come out of another; an appended file survives the
# subshell those acquire, a variable does not.
GATE_IN=""

# gate_input <consumer-relative-path> <core-relative-path|-> — record one file the verdict READ,
# at the site that reads it. `git hash-object` is content-only, portable, and already the grammar
# `preclassify.sh` uses, so a digest here and a digest there mean the same thing. An absent file
# is recorded as ABSENT rather than omitted: a script the hook names and the consumer lacks is a
# file whose later APPEARANCE changes the gating set, and an omitted line cannot express that.
#
# THREE COLUMNS, AND THE THIRD IS WHAT MAKES THE RECORD SURVIVE THE WRITE. Step 2's real order is
# gate, then WRITE the slice, then run the fixture runner. A digest taken at gate time therefore
# cannot match the tree the runner hashes: reproduced on this gate's own seed with the write
# simulated, 6 of 9 recorded inputs read MOVED, so a reader comparing digests alone refuses every
# legitimate self-update whose range changes a gating script. Column 3 is the CORE path this
# consumer path maps from, which lets the reader accept "now == the recorded digest, OR now ==
# the blob at theirs for that core path" — the second being exactly what the slice writes. The
# gate has the core path in hand at every site it records; nothing here inverts `map_consumer()`.
#
# COLUMN 1 `-` MEANS READ FROM THE DISTRIBUTION, NOT THE CONSUMER, and it is used for exactly one
# thing: the fallback hook a consumer without its own `.githooks/pre-push` is judged against.
# Column 3 is then `core/git-hooks/pre-push` and the reader refuses any `-` row saying otherwise,
# which is what stops a forged row naming a distribution path of the forger's choosing.
#
# THE PATH IS CONSUMER-RELATIVE so the record is comparable across a rehearsal copy and the tree
# it was copied from.
gate_input() {
  [ -n "$GATE_IN" ] || return 0
  _gi_abs="$CONSUMER/$1"
  if [ -f "$_gi_abs" ]; then
    _gi_h="$(git hash-object "$_gi_abs" 2>/dev/null)" || _gi_h=""
    printf '%s\t%s\t%s\n' "$1" "${_gi_h:-UNREADABLE}" "$2" >> "$GATE_IN"
  else
    printf '%s\tABSENT\t%s\n' "$1" "$2" >> "$GATE_IN"
  fi
  return 0
}
# The fallback hook lives in the DISTRIBUTION, so it is hashed from an absolute path and its
# consumer column is `-`. That path is a copy of theirs' blob in `$TMP`, so the digest is the
# `theirs` blob id the runner compares it against.
gate_input_dist() {
  [ -n "$GATE_IN" ] || return 0
  if [ -f "$2" ]; then
    _gi_h="$(git hash-object "$2" 2>/dev/null)" || _gi_h=""
    printf -- '-\t%s\t%s\n' "${_gi_h:-UNREADABLE}" "$1" >> "$GATE_IN"
  else
    printf -- '-\tABSENT\t%s\n' "$1" >> "$GATE_IN"
  fi
  return 0
}

# The FULL sha, because the gate-record checker `self-update-fixtures.sh` (run inside the push)
# resolves its own BASE/THEIRS the same way and
# compares RESOLVED to RESOLVED — a record carrying the caller's argument strings would let a
# short sha and its long form read as two different ranges. `unresolved` is a fixed token rather
# than the ref echoed back: a field that sometimes holds a sha and sometimes holds the caller's
# argument cannot be compared without knowing which it got. The line is always PRESENT, because
# an omitted line and a placeholder are two shapes for the reader to spell instead of one.
gate_rec_sha() { git -C "$DIST" rev-parse -q --verify "${1}^{commit}" 2>/dev/null || printf 'unresolved\n'; }

# The consumer's `skill_commit` AS THIS GATE SEES IT, peeled to a commit, for the record header.
# `-` on every failure path — no stamp, no field, a value that does not peel — because the
# runner treats `-` as "no usable value" and falls back to the STRICT comparison. A guess here
# would be an acquittal.
#
# PEELED, for the same reason `base-sha` and `theirs-sha` are: the stamp has carried both an
# abbreviated sha and a full one in this consumer's own committed history, and an unpeeled
# comparison against a blob lookup would answer differently for the two spellings of one commit.
gate_rec_skill_commit() {
  _grsc_st="$CONSUMER/.claude/.ai-dlc-version"
  [ -f "$_grsc_st" ] || { printf '%s\n' '-'; return 0; }
  _grsc_v="$(sed -n 's/^skill_commit:[[:space:]]*\([^[:space:]]*\).*/\1/p' "$_grsc_st" | head -1)"
  [ -n "$_grsc_v" ] || { printf '%s\n' '-'; return 0; }
  git -C "$DIST" rev-parse -q --verify "${_grsc_v}^{commit}" 2>/dev/null || printf '%s\n' '-'
}

# DERIVED FROM THE ROWS, never from a variable a branch remembered to set. Same precedence the
# header states for the verdicts themselves: any DEFER wins, else any UNDECIDED, else OK.
gate_exit_cleanup() {
  if [ -n "$GATE_REC" ] && [ -f "$GATE_REC" ]; then
    # THE INPUT LINES ARE FLUSHED HERE, AFTER THE ROWS, AND THE READER KEYS ON THE PREFIX RATHER
    # THAN ON POSITION. They cannot be written with the header: which consumer files the verdict
    # reads is decided BY the arms, so the set does not exist until the arms have run. Sorted and
    # de-duplicated so the record is deterministic — a path read twice is one input, and an
    # unsorted list would make two identical states produce two different records.
    if [ -n "$GATE_IN" ] && [ -f "$GATE_IN" ]; then
      sort -u "$GATE_IN" | sed 's/^/# input: /' >> "$GATE_REC" 2>/dev/null
      rm -f "$GATE_IN"
    fi
    _rec_n="$(awk -F'\t' '$1 ~ /^SELF-UPDATE-/ {n++} END{print n+0}' "$GATE_REC" 2>/dev/null)" || _rec_n=0
    _rec_v=OK
    if awk -F'\t' '$1 == "SELF-UPDATE-DEFER" {f=1} END{exit !f}' "$GATE_REC" 2>/dev/null; then
      _rec_v=DEFER
    elif awk -F'\t' '$1 == "SELF-UPDATE-UNDECIDED" {f=1} END{exit !f}' "$GATE_REC" 2>/dev/null; then
      _rec_v=UNDECIDED
    fi
    printf '# verdict: %s\n# rows: %s\n' "$_rec_v" "${_rec_n:-0}" >> "$GATE_REC" 2>/dev/null
    # THE RECORD REACHES THE CONSUMER ONLY HERE. It is assembled under `$TMP` for the whole run
    # and moved in at exit. The reason it was built that way is gone: this gate used to run the
    # consumer's pre-push hook mid-run, and a record sitting untracked under `_bmad-output/`
    # while that hook ran was a changed path in no fixture's read-set, which defeats a hook's
    # read-set skip (measured: 30s settled, 257s with one record-shaped file added). This gate
    # no longer runs any hook, and the one run happens in `self-update-push.sh` after step 2
    # has committed this record. The assembly stays because the never-over-an-existing-record
    # move below is built on it and scored by the fixture's nested-write mutant.
    #
    # NEVER OVER AN EXISTING RECORD. The name carries a whole-second timestamp, so a second
    # invocation landing inside the same second — a nested classify with its guard removed, or
    # two gate runs on one consumer — would otherwise REPLACE the first record silently, and a
    # lost record reads exactly like a run that never happened. (Assembled in place, the same
    # collision used to APPEND, leaving one file with two trailers — visible, and the fixture's
    # nested-write mutant is scored on it.) The move waits for a free second instead; the
    # timestamp grammar stays intact, so the runner's newest-by-name read is unaffected.
    if [ -n "${GATE_REC_FINAL:-}" ]; then
      _rec_dst="$GATE_REC_FINAL"; _rec_tries=0
      while [ -e "$_rec_dst" ] && [ "$_rec_tries" -lt 5 ]; do
        sleep 1; _rec_tries=$((_rec_tries + 1))
        _rec_dst="$GATE_REC_DIR/self-update-gate-$(date -u +%Y%m%dT%H%M%SZ).md"
      done
      if mv "$GATE_REC" "$_rec_dst" 2>/dev/null; then
        [ "$_rec_dst" = "$GATE_REC_FINAL" ] || printf 'record: %s (renamed: the announced name was taken by another run)\n' "$_rec_dst" >&2
        GATE_REC="$_rec_dst"
      else
        printf 'record: could not move %s to %s\n' "$GATE_REC" "$_rec_dst" >&2
      fi
    fi
  fi
  [ -n "${TMP:-}" ] && rm -rf "$TMP"
  return 0
}
trap gate_exit_cleanup EXIT

# ONE RENDER, TWO SINKS. The row is spelled once into `$_row`; stdout and the record both
# receive that same string. A second `printf` writing the record's copy is a second grammar
# with nothing comparing the two, and the fixture's `cmp -s` of the two halves is exactly the
# arm such a copy passes by accident on the day it is written and fails silently later.
emit() {
  printf -v _row '%s\t%s\t%s' "$1" "$2" "$3"
  printf '%s\n' "$_row"
  [ -n "$GATE_REC" ] && printf '%s\n' "$_row" >> "$GATE_REC"
  return 0
}

# NO HERE-STRING AND NO HEREDOC IN THIS FILE, AND THIS IS WHY. bash 3.2 stages every `<<<` and
# every `<<EOF` body to a temp file of its own, and when that write fails (`ulimit -f`, a full or
# read-only TMPDIR) it prints `cannot create temp file for here document` and runs the command on
# EMPTY stdin at the command's own exit status. Here that empty input was the ACQUITTING answer at
# every site: arm C's loop ran zero times and carried nothing, its membership test rejected every
# path, arm R2's coupling greps answered "no rulebook subject", the hook's script list recorded no
# input, and the differential loop compared nothing. `layer-drift.sh` carries the same partition
# (BL-359), and this file takes its three shapes:
#   * a whole-line MEMBERSHIP test is `gate_has_line` — a `case`, no file and no fork;
#   * a TEST over a captured value is `gate_has`, fed by a pipe from `printf` (immune to staging)
#     into a `grep -c`, which reads its whole input so no writer can take an EPIPE; its status
#     separates match, no match, and a reader that failed;
#   * a LOOP reads a file `gate_stage` wrote into this run's `$TMP`, and the write's status is read.
# A staging or reader failure is SELF-UPDATE-UNDECIDED and the run ends there, at the FIRST failed
# write: a verdict whose input could not be read must not read as OK, and nothing after a failed
# write is trusted. `gate_stage` writes exactly the bytes the heredoc fed (`printf '%s\n'`).
GATE_NL='
'
gate_has_line() { # gate_has_line <haystack> <needle> -> 0 when <needle> is a WHOLE line of <haystack>
  case "$GATE_NL$1$GATE_NL" in *"$GATE_NL$2$GATE_NL"*) return 0 ;; esac
  return 1
}
gate_has() { # gate_has <ERE> <value> -> 0 a line matches, 1 none does, 2 the reader failed
  local _n _rc=0
  _n="$(printf '%s\n' "$2" | grep -cE "$1")" || _rc=$?
  case "$_rc" in
    0) return 0 ;;
    1) [ "$_n" = 0 ] && return 1 ;;
  esac
  return 2
}
gate_stage() { # gate_stage <file-name> <value> <what> -- MAIN SHELL ONLY; UNDECIDED and exit 0 on a failed write
  local _rc=0
  if [ -z "${TMP:-}" ] || [ ! -d "$TMP" ]; then
    _rc="no staging directory"
  else
    printf '%s\n' "$2" > "$TMP/$1" || _rc=$?
  fi
  [ "$_rc" = 0 ] && return 0
  emit SELF-UPDATE-UNDECIDED "-" "$3 could not be staged (${_rc}), so the arm reading it would read an EMPTY input — and every arm here reads an empty input as the clean answer. A gate that could not read its own subject must not return OK; treat as DEFER and re-run."
  exit 0
}

# gate_landed <path under core/scripts/> <consumer blob> -> 0 when that copy is the one a PRIOR self-update wrote:
# conjuncts A1 to A6, stated at the pre-written arm of the differential loop. Sets pl_sk for the caller's row.
gate_landed() {
  local _th _skb="" _hd
  pl_sk="$(gate_rec_skill_commit)" || pl_sk="-"
  [ -n "$pl_sk" ] || pl_sk="-"
  _th="$(git -C "$DIST" rev-parse -q --verify "${THEIRS}^{commit}" 2>/dev/null)" || _th=""
  if [ "$pl_sk" != "-" ]; then
    _skb="$(git -C "$DIST" rev-parse -q --verify "${pl_sk}:core/scripts/$1" 2>/dev/null)" || _skb=""
  fi
  _hd="$(git -C "$CONSUMER" rev-parse -q --verify "HEAD:scripts/ai-dlc/$1" 2>/dev/null)" || _hd=""
  [ "$pl_sk" != "-" ] && [ -n "$_th" ] && [ "$pl_sk" != "$_th" ] \
    && [ -n "$_skb" ] && [ "$_skb" = "$2" ] \
    && ( git -C "$DIST" merge-base --is-ancestor "$BASE" "$pl_sk" ) 2>/dev/null \
    && ( git -C "$DIST" merge-base --is-ancestor "$pl_sk" "$_th" ) 2>/dev/null \
    && [ ! -e "$CONSUMER/.claude/.ai-dlc-applying" ] \
    && [ -n "$_hd" ] && [ "$_hd" = "$2" ]
}

# gate_refline <file> -- write the ref line step 2's push will send, which is what the consumer's
# pre-push reads on stdin: the current branch at HEAD, pushed to a new branch the remote lacks.
# The differential feeds it to every gating script it runs, so a script reading the hook's stdin
# gets the line the hook would. (`self-update-push.sh` builds its own line from the branch it
# actually pushes; it does not read this one.)
# Where no line can be formed (no commit, a detached HEAD, not a work tree) the file is EMPTY,
# which is what a script reading stdin sees from a hook that received nothing. Returns the
# write's status.
gate_refline() {
  local _h _l _tv
  _h="$(git -C "$CONSUMER" rev-parse -q --verify 'HEAD^{commit}' 2>/dev/null)" || _h=""
  _l="$(git -C "$CONSUMER" symbolic-ref -q HEAD 2>/dev/null)" || _l=""
  if [ -z "$_h" ] || [ -z "$_l" ]; then
    : > "$1"
    return
  fi
  _tv="$(git -C "$DIST" show "${THEIRS}:VERSION" 2>/dev/null | tr -d '[:space:]')"
  printf '%s %s %s %s\n' "$_l" "$_h" "refs/heads/ai-dlc-update/self-update-${_tv:-theirs}-probe" \
    "0000000000000000000000000000000000000000" > "$1"
}

# gate_argv_scan <hook> <name> -- how the hook runs scripts/ai-dlc/<name>, one row per occurrence
# on a non-comment line:
#   R<TAB><line><TAB><argv>  run at command position and its exit status is READ: a plain
#                            command, a pipeline stage, a function body, a `step "…"` argument,
#                            or a `$( )` capture whose status is read -- on the same line (`$?`,
#                            `&&`, `||`, `if`), by the NEXT non-blank, non-comment line (`$?`
#                            anywhere on it, or `&&`/`||` as its first token), or because the
#                            capture is the last statement of a function body (`; }` on its
#                            line, or `}` opening the next line), so the function returns it
#   D<TAB><line><TAB><argv>  run, but its status is DISCARDED: a capture nothing reads, `&`, or
#                            a trailing `|| true` / `; true` (`:` alike) with no other status
#                            reader before it -- except after `step`, whose own `if` has already
#                            read it. NEVER RUN BY THIS GATE: the renderer's D line is its write
#                            mode, and the `[ -d … ] \` / `&& printf` after it reads the TEST's
#                            status, not the capture's, because only a next line's FIRST token
#                            counts and that line opens with `[`.
#   M<TAB><line><TAB><kind>  MENTIONED, never run: a comment, an existence test, printf text (the
#                            printf/echo in the path's OWN simple command, no unquoted `;`, `|`,
#                            `&` between them, at top level, uncaptured and unpiped), a string
#                            comparison (`== "<path>"` or `!= "<path>"`) whose compared operand is
#                            no `$V`/`${V}` the hook uses elsewhere, or a path that runs on into
#                            another name (`x.sh=y.sh` executes a different file)
#   X<TAB><line><TAB><argv>  run with its status read, but the argv span holds an expansion or
#                            quoting this gate cannot resolve without executing the hook. AN
#                            ASSIGNMENT IS X, NEVER M: the script's path assigned to `V`, then
#                            `bash "$V" --k`, is a run this scan cannot follow, and reading the
#                            assignment as a mention made the script "not gating" and OK. Three
#                            more shapes are X, each a run reached through something the scan does
#                            not follow: the path after `set --` (`set -- [bash|sh] "<…>/<path>"`,
#                            which a later `"$@"` runs); the path under an expansion at command
#                            position (`[bash|sh] "$V/<path>"`); and the path as an item of a
#                            `for VAR in …` list, whatever VAR later reaches. A `"$V/<path>"` that
#                            is neither at command position nor after `set --` stays U. Also X:
#                            any occurrence on a heredoc BODY line (`<<WORD`, `<<-WORD`, a quoted
#                            WORD, to its terminator; `<<<` and arithmetic `((…<<…))` open none);
#                            an array element (`NAME=(`/`NAME+=(`, any `local`/`declare -a`
#                            prefix, one line or several to the closing `)`); printf/echo output
#                            inside a function body (a `NAME()`/`function NAME` line or the
#                            braces it opens), a `$( )` or backtick capture, or a simple command
#                            that continues into an unquoted `|`; and a string comparison whose
#                            `$V` the hook uses anywhere outside a `[`/`[[`/`test` expression or
#                            a printf/echo argument. The for-list item rule is read before the
#                            printf rule.
#   U<TAB><line><TAB>        an occurrence of no shape above (`exec`, `env`, `timeout`, a command
#                            word that is a variable). Unknown is never read as a mention.
# EVERY occurrence the name list was derived from yields a row, comments included, so a name with
# no row at all is a disagreement between this scan and that list, never an absence.
# COMMAND POSITION is the start of a line or a `;`, `|`, `&`, `(`, `{` or `$(` boundary, then any
# of `if elif while until then do else !`, then an optional `step "<label>"` (one quoted word),
# then an optional `bash`/`sh`, then an optional quote and `./`. A path quoted on both sides is
# unquoted before its span is read.
# NOT MODELLED, and each reads D rather than R: a capture whose status is read only through
# `set -e` (both real hooks run `set -uo pipefail`, no `-e`), and a capture closed by `fi`, `done`
# or `esac` as the last statement of a function body.
# THE ARGV SPAN runs from the end of the path to the first `)`, `;`, `|`, `&`, `<`, `>` or ` #`,
# with a trailing fd digit dropped (`2>` ends a span the way `>` does). Only what is INSIDE that
# span decides X: the hook's `printf '%s' "$PUSH_REFS" | bash …` carries a `$` before the path
# and is an ordinary R. The unresolvable set is `$`, a backtick, quotes, a backslash (including a
# continuation onto the next line), and the glob and tilde characters the hook's shell would expand.
# No apostrophe may appear in this awk program, which sits inside a single-quoted shell literal.
gate_argv_scan() {
  awk -v p="scripts/ai-dlc/$2" '
    function nextline(r,  t) { # the first line after r that is neither blank nor a comment, or ""
      for (t = r + 1; t <= NL; t++) if (L[t] !~ /^[[:space:]]*(#.*)?$/) return L[t]
      return ""
    }
    # THE GUARD IS TIED TO THE RUN, column 4 of an R row: `guarded` only when the run sits inside an
    # `if [ -f|-x|-e <this path> ]` block (a frame on IF[], pushed by the opener line, turned
    # non-guarding by `else`/`elif`, popped by `fi`) or follows `[ -f <path> ] &&` / `if [ -f <path> ];
    # then` on its own line. Anything this cannot tie -- an existence test elsewhere in the hook, a
    # guard spelled another way -- is `unguarded`, the fail-closed direction: an absent script then
    # reads as a step that fails, and the gate DEFERs.
    BEGIN { pe = p; gsub(/[.]/, "[.]", pe)
            GT = "\\[[[:space:]]+-[fxe][[:space:]]+[\"]?(\\./)?" pe "[\"]?[[:space:]]+\\]"
            NIF = 0 }
    { L[NR] = $0 }
    END { NL = NR; prescan(); for (r = 1; r <= NL; r++) { ifpre(r); scanline(r); ifpost(r) } }
    # ONE PASS BEFORE THE SCAN marks, per line: HD[r] a heredoc BODY line, AO[r]/AD0[r] an array
    # assignment still open at the line start (and its paren depth), FN[r] a line that defines a
    # function or lies inside a function body (braces counted from the definition to its close).
    function prescan(  r, t, hq, hc, fd, fp, n, i, c, o, w) {
      hq = 0; hc = 0; fd = 0; fp = 0; ARI = 0; ARD = 0
      for (r = 1; r <= NL; r++) {
        t = L[r]
        if (hc > 0 && hc <= hq) {
          HD[r] = 1; w = t; if (HT[hc]) sub(/^\t+/, "", w)
          if (w == HW[hc]) { hc++; if (hc > hq) { hq = 0; hc = 0 } }
          continue
        }
        AO[r] = ARI; AD0[r] = ARD
        if (t ~ /^[[:space:]]*#/) continue
        if (ARI || index(t, "=(") > 0) arrscan(t, length(t) + 1)
        if (index(t, "<<") > 0) { hq = hdopen(t, hq); if (hq > 0 && hc == 0) hc = 1 }
        if (fd == 0 && !fp && t !~ /(^|[;&|[:space:]{(])(function[[:space:]]+[A-Za-z_][A-Za-z0-9_:.-]*|[A-Za-z_][A-Za-z0-9_:.-]*[[:space:]]*\([[:space:]]*\))/) continue
        if (fd == 0 && !fp) { FN[r] = 1; fp = 1 }
        else if (fd == 0 && fp) { if (t !~ /^[[:space:]]*\{/) { fp = 0; continue } }
        FN[r] = 1; o = 0; n = (t ~ /[{}]/) ? length(t) : 0
        for (i = 1; i <= n; i++) { c = substr(t, i, 1); if (c == "{") { fd++; o = 1 } else if (c == "}" && fd > 0) fd-- }
        if (o || fd > 0) fp = 0
      }
    }
    # Heredoc openers on line t, queued after the hq already pending: `<<WORD`, `<<-WORD`, `<<"WORD"`,
    # a single-quoted WORD, outside quotes and outside `((`/`$((` arithmetic; `<<<` is no heredoc,
    # because the third `<` parses as no WORD.
    function hdopen(t, hq,  i, n, c, q, ar, rest, dash, w) {
      n = length(t); q = ""; ar = 0
      for (i = 1; i <= n; i++) {
        c = substr(t, i, 1)
        if (q == "\047") { if (c == "\047") q = ""; continue }
        if (c == "\\") { i++; continue }
        if (q == "\"") { if (c == "\"") q = ""; continue }
        if (c == "\047" || c == "\"") { q = c; continue }
        if (c == "#" && (i == 1 || substr(t, i - 1, 1) ~ /[[:space:]]/)) break
        if (substr(t, i, 2) == "((") { ar++; i++; continue }
        if (substr(t, i, 2) == "))" && ar > 0) { ar--; i++; continue }
        if (substr(t, i, 2) != "<<" || ar > 0) continue
        rest = substr(t, i + 2); dash = (substr(rest, 1, 1) == "-"); if (dash) rest = substr(rest, 2)
        sub(/^[[:space:]]+/, "", rest); w = ""
        if (match(rest, /^\047[^\047]+\047/) || match(rest, /^"[^"]+"/)) w = substr(rest, 2, RLENGTH - 2)
        else if (match(rest, /^\\?[A-Za-z0-9_]+/)) { w = substr(rest, 1, RLENGTH); sub(/^\\/, "", w) }
        if (w != "") { hq++; HW[hq] = w; HT[hq] = dash }
        i++
      }
      return hq
    }
    # Array-assignment state over t up to column u-1, from ARI/ARD: `NAME=(` and `NAME+=(` open
    # (any `local`/`declare -a`/... prefix leaves `NAME=(` in place), parens nest, the closing `)`
    # ends it, quotes are skipped and an unquoted ` #` ends the line.
    function arrscan(t, u,  i, c, q) {
      q = ""
      for (i = 1; i < u; i++) {
        c = substr(t, i, 1)
        if (q == "\047") { if (c == "\047") q = ""; continue }
        if (c == "\\") { i++; continue }
        if (q == "\"") { if (c == "\"") q = ""; continue }
        if (c == "\047" || c == "\"") { q = c; continue }
        if (c == "#" && (i == 1 || substr(t, i - 1, 1) ~ /[[:space:]]/)) break
        if (c == "(") {
          if (ARI) ARD++
          else if (substr(t, 1, i - 1) ~ /(^|[[:space:];&|({])[A-Za-z_][A-Za-z0-9_]*\+?=$/) { ARI = 1; ARD = 0 }
        } else if (c == ")" && ARI) { if (ARD > 0) ARD--; else ARI = 0 }
      }
    }
    # The simple command s ENDS in: the text after its last unquoted `;`, `|`, `&`, `(`, `)` or `{`.
    # Sets SEGCAP (the end of s lies inside an open `$( )` or backtick capture) and SEGQ (the quote
    # open at the end of s).
    function lastseg(s,  i, n, c, q, st, d) {
      q = ""; st = 1; d = 0; FP[0] = 0; n = length(s)
      for (i = 1; i <= n; i++) {
        c = substr(s, i, 1)
        if (q == "\047") { if (c == "\047") q = ""; continue }
        if (c == "\\") { i++; continue }
        if ((c == "$" && substr(s, i + 1, 2) ~ /^\(([^(]|$)/) || (c == "`" && !(d > 0 && FK[d] == "`"))) {
          d++; FQ[d] = q; FST[d] = st; FK[d] = c; FP[d] = 0
          if (c == "$") i++
          q = ""; st = i + 1; continue
        }
        if (c == "`") { q = FQ[d]; st = FST[d]; d--; continue }
        if (q == "\"") { if (c == "\"") q = ""; continue }
        if (c == "\047" || c == "\"") { q = c; continue }
        if (c == "(") { FP[d]++; st = i + 1; continue }
        if (c == ")") {
          if (FP[d] > 0) { FP[d]--; st = i + 1 }
          else if (d > 0 && FK[d] == "$") { q = FQ[d]; st = FST[d]; d-- }
          continue
        }
        if (c ~ /[;|{]/ || (c == "&" && substr(s, i - 1, 1) !~ /[<>]/ && substr(s, i + 1, 1) != ">")) st = i + 1
      }
      SEGCAP = (d > 0); SEGQ = q
      return substr(s, st)
    }
    # 1 when the simple command whose remaining text is s (quote q open at its start) continues into
    # an unquoted `|` that is not `||`.
    function pipes(s, q,  i, n, c, d) {
      n = length(s); d = 0
      for (i = 1; i <= n; i++) {
        c = substr(s, i, 1)
        if (q == "\047") { if (c == "\047") q = ""; continue }
        if (c == "\\") { i++; continue }
        if (q == "\"") { if (c == "\"") q = ""; else if (c == "$" && substr(s, i + 1, 1) == "(") { d++; i++ } ; continue }
        if (c == "\047" || c == "\"") { q = c; continue }
        if (c == "$" && substr(s, i + 1, 1) == "(") { d++; i++; continue }
        if (c == ")" && d > 0) { d--; continue }
        if (d > 0) continue
        if (c == "#" && i > 1 && substr(s, i - 1, 1) ~ /[[:space:]]/) return 0
        if (c == "|") return (substr(s, i + 1, 1) != "|")
        if (c ~ /[;)]/ || (c == "&" && substr(s, i - 1, 1) !~ /[<>]/ && substr(s, i + 1, 1) != ">")) return 0
      }
      return 0
    }
    # 1 when the hook uses $v or ${v} anywhere other than inside a `[`/`[[`/`test` expression or as a
    # printf/echo argument: a run, an argument, an assignment, a redirect, all count.
    function varrun(v,  t, line, re, o, pre, seg, cp, o1, c1, o2, c2) {
      if (v in VR) return VR[v]
      re = "[$][{]?" v "([^A-Za-z0-9_]|$)"
      for (t = 1; t <= NL; t++) {
        line = L[t]; if (line ~ /^[[:space:]]*#/ && !HD[t]) continue
        o = 0
        while (match(substr(line, o + 1), re)) {
          pre = substr(line, 1, o + RSTART - 1); o += RSTART
          cp = pre
          o2 = gsub(/(^|[[:space:];&|(!{])\[\[[[:space:]]/, "&", cp); c2 = gsub(/[[:space:]]\]\]/, "&", cp)
          o1 = gsub(/(^|[[:space:];&|(!{])\[[[:space:]]/, "&", cp); c1 = gsub(/[[:space:]]\]([[:space:];&|)]|$)/, "&", cp)
          if (o2 > c2 || o1 > c1) continue
          seg = lastseg(pre)
          if (seg ~ /^[[:space:]]*((if|elif|while|until|then|do|else|!)[[:space:]]+)*test[[:space:]]/) continue
          if (seg ~ /(^|[^A-Za-z0-9_])(printf|echo)[[:space:]]/) continue
          VR[v] = 1; return 1
        }
      }
      VR[v] = 0; return 0
    }
    function ifpre(r,  t) { # an else/elif line opens a branch the test does not guard
      t = L[r]; if (t ~ /^[[:space:]]*#/) return
      if (NIF > 0 && t ~ /^[[:space:]]*(else|elif)([;[:space:]]|$)/) IF[NIF] = 0
    }
    function ifpost(r,  t, o, f) {
      t = L[r]; if (t ~ /^[[:space:]]*#/) return
      # A SHELL `if` only: `if` then `[`, `[[`, `!`, `test` or a command word. An awk `if (` inside a
      # single-quoted awk program opens no shell block, and counting it left the shipped hooks
      # unbalanced at depth 4.
      o = (t ~ /^[[:space:]]*if[[:space:]]+(\[|!|[A-Za-z_.\/])/)
      f = (t ~ /(^|[;[:space:]])fi([;[:space:]]|$)/)
      if (o && !f) { NIF++; IF[NIF] = (t ~ ("^[[:space:]]*if[[:space:]]+" GT "[[:space:]]*;[[:space:]]*then([[:space:]]|$)")) }
      else if (!o && f && NIF > 0) NIF--
    }
    # `[ -f p ] && bash p` guards only when nothing after the run catches the TEST failing too:
    # `[ -f p ] && bash p || fail=1` runs `fail=1` when p is absent, so it is unguarded; the brace
    # form `[ -f p ] && { bash p || fail=1; }` keeps the `||` inside the guarded group.
    function guarded(pre, tail,  g, rest) {
      for (g = 1; g <= NIF; g++) if (IF[g]) return 1
      if (pre ~ (GT "[[:space:]]*&&[[:space:]]*\\{[[:space:]]*((bash|sh)[[:space:]]+)?[\"]?(\\./)?$")) return 1
      if (pre ~ (GT "[[:space:]]*&&[[:space:]]*((bash|sh)[[:space:]]+)?[\"]?(\\./)?$") && index(tail, "||") == 0) return 1
      if (match(pre, ("(^|[;[:space:]])if[[:space:]]+" GT "[[:space:]]*;[[:space:]]*then[[:space:]]"))) {
        rest = substr(pre, RSTART + RLENGTH)
        if (rest !~ /(^|[;[:space:]])(fi|else|elif)([;[:space:]]|$)/) return 1
      }
      return 0
    }
    function scanline(r,  line, off, i, s, e, nc, pre, after, q, span, k, j, c, tail, capture, bg, nx, stepped, readnext, ct, lastinfn, tt, truetail, seg, ev) {
      line = L[r]
      if (HD[r]) {
        off = 0
        while ((i = index(substr(line, off + 1), p)) > 0) { off += i; printf "X\t%d\tthe path is on a heredoc body line, fed to a command this gate does not follow\n", r }
        return
      }
      if (line ~ /^[[:space:]]*#/) { if (index(line, p) > 0) printf "M\t%d\tcomment\n", r; return }
      off = 0
      while ((i = index(substr(line, off + 1), p)) > 0) {
        s = off + i; e = s + length(p); off = e - 1
        nc = substr(line, e, 1)
        pre = substr(line, 1, s - 1); after = substr(line, e)
        if (nc != "" && nc !~ /[[:space:];|&)<>"\047]/) { printf "M\t%d\tjoined\n", r; continue }
        ARI = AO[r]; ARD = AD0[r]; if (ARI || index(pre, "=(") > 0) arrscan(line, s)
        if (ARI) { printf "X\t%d\tthe path is an array element, and what the hook runs through the array is not derived\n", r; continue }
        if (pre ~ /(^|[[:space:];])[A-Za-z_][A-Za-z0-9_]*=["\047]?(\.\/)?$/) { printf "X\t%d\tthe path is assigned to a variable, and what the hook later runs through it is not derived\n", r; continue }
        stepped = (pre ~ /(^|[;|&({]|\$\()[[:space:]]*((if|elif|while|until|then|do|else|!)[[:space:]]+)*step[[:space:]]+("[^"]*"|\047[^\047]*\047)[[:space:]]+((bash|sh)[[:space:]]+)?["\047]?(\.\/)?$/)
        if (stepped || pre ~ /(^|[;|&({]|\$\()[[:space:]]*((if|elif|while|until|then|do|else|!)[[:space:]]+)*((bash|sh)[[:space:]]+)?["\047]?(\.\/)?$/) {
          q = pre; sub(/(\.\/)?$/, "", q); q = substr(q, length(q), 1)
          if ((q == "\"" || q == "\047") && substr(after, 1, 1) == q) after = substr(after, 2)
          span = after; k = 0
          for (j = 1; j <= length(after); j++) {
            c = substr(after, j, 1)
            if (c ~ /[);|&<>]/ || (c == "#" && j > 1 && substr(after, j - 1, 1) ~ /[[:space:]]/)) { k = j; break }
          }
          if (k > 0) { span = substr(after, 1, k - 1); tail = substr(after, k) } else { tail = "" }
          if (substr(tail, 1, 1) == ">" && span ~ /[[:space:]][0-9]$/) sub(/[0-9]$/, "", span)
          gsub(/^[[:space:]]+|[[:space:]]+$/, "", span)
          capture = (pre ~ /\$\([[:space:]]*((bash|sh)[[:space:]]+)?["\047]?(\.\/)?$/)
          bg = (tail ~ /^&([^&]|$)/)
          # A capture whose status the NEXT non-blank line reads, or that closes a function body
          # (so the function returns its status), is not discarded.
          nx = nextline(r)
          readnext = (index(nx, "$?") > 0 || nx ~ /^[[:space:]]*(&&|\|\|)/)
          ct = tail; sub(/^[^)]*\)["\047]?[[:space:]]*;?[[:space:]]*/, "", ct)
          lastinfn = (capture && (ct ~ /^}/ || (ct == "" && nx ~ /^[[:space:]]*}/)))
          # A trailing `|| true` or `; true` discards the status, unless `step` already read it.
          tt = tail; truetail = 0
          if (!stepped && match(tt, /(\|\||;)[[:space:]]*(true|:)[[:space:]]*;?[[:space:]]*}?[[:space:]]*$/)) {
            tt = substr(tt, 1, RSTART - 1)
            truetail = (index(tt, "||") == 0 && index(tt, "&&") == 0 && index(tt, "$?") == 0)
          }
          if (bg || truetail || (capture && !readnext && !lastinfn && index(tail, "$?") == 0 && index(tail, "&&") == 0 && index(tail, "||") == 0 \
                     && pre !~ /(^|[;[:space:]])(if|elif|while|until)[[:space:]]/)) {
            printf "D\t%d\t%s\n", r, span
          } else if (span ~ /[$`"\\*?~[]/ || span ~ /\047/) {
            printf "X\t%d\t%s\n", r, span
          } else {
            printf "R\t%d\t%s\t%s\n", r, span, (guarded(pre, tail) ? "guarded" : "unguarded")
          }
        } else if (pre ~ /(^|[;|&({]|\$\()[[:space:]]*((if|elif|while|until|then|do|else|!)[[:space:]]+)*set[[:space:]]+--([[:space:]][^;|&)]*)?$/) {
          printf "X\t%d\tthe path follows set --, and a later run of the positional parameters is not derived\n", r
        } else if (pre ~ /(^|[;|&({]|\$\()[[:space:]]*((if|elif|while|until|then|do|else|!)[[:space:]]+)*((bash|sh)[[:space:]]+)?["\047]?[$][{]?[A-Za-z_][A-Za-z0-9_]*[}]?\/$/) {
          printf "X\t%d\tthe path sits under an expansion at command position, which this gate cannot resolve\n", r
        } else if ((seg = lastseg(pre)) ~ /^[[:space:]]*((if|elif|while|until|then|do|else|!)[[:space:]]+)*for[[:space:]]+[A-Za-z_][A-Za-z0-9_]*[[:space:]]+in[[:space:]]/) {
          printf "X\t%d\tthe path is a for-loop item, and what the hook runs through the loop variable is not derived\n", r
        } else if (seg ~ /(^|[^A-Za-z0-9_])(printf|echo)[[:space:]]/) {
          if (FN[r] || SEGCAP || pipes(after, SEGQ)) printf "X\t%d\tthe path is printf/echo output inside a function body, a capture or a pipe, which may run it\n", r
          else printf "M\t%d\ttext\n", r
        } else if (pre ~ /(^|[[:space:]])-[A-Za-z][[:space:]]+(\.\/)?$/) {
          printf "M\t%d\ttest\n", r
        } else if (pre ~ /(^|[;[:space:]])for[[:space:]]+[A-Za-z_][A-Za-z0-9_]*[[:space:]]+in[[:space:]]/) {
          printf "X\t%d\tthe path is a for-loop item, and what the hook runs through the loop variable is not derived\n", r
        } else if (pre ~ /[=!]=[[:space:]]*["\047]$/) {
          ev = ""
          if (match(pre, /[$][{]?[A-Za-z_][A-Za-z0-9_]*[}]?["\047]?[[:space:]]*[=!]=[[:space:]]*["\047]$/)) {
            ev = substr(pre, RSTART + 1); sub(/^[{]/, "", ev); match(ev, /^[A-Za-z_][A-Za-z0-9_]*/); ev = substr(ev, 1, RLENGTH)
          }
          if (ev != "" && varrun(ev)) printf "X\t%d\tthe path is compared to a variable the hook also runs or passes on, which this gate does not follow\n", r
          else printf "M\t%d\teq\n", r
        } else {
          printf "U\t%d\t\n", r
        }
      }
    }
  ' "$1"
}

# NO RECORD INSIDE A --safe-stop WALK, and this is the guard's own spelling rather than a
# second site of the `if [ -z … ]` arm C uses. That walk spawns one nested classify per release
# candidate in the range, and each would otherwise write a record of its own naming a ref the
# operator never asked about — after which the NEWEST record in the directory answers with a
# candidate's verdict rather than the pull's, which is the one read the gate-record checker
# `self-update-fixtures.sh` makes inside the push. A function, so the guard and the open have anchors nothing else in this file shares.
gate_record_open() {
  [ -n "${AI_DLC_GATE_IN_SAFE_STOP:-}" ] && return 0
  _rec_p="$GATE_REC_DIR/self-update-gate-$(date -u +%Y%m%dT%H%M%SZ).md"
  # OPENED IN PLACE TO PROVE IT CAN BE WRITTEN, THEN ASSEMBLED UNDER `$TMP` AND MOVED BACK AT
  # EXIT. The in-place open is the writability test — the refusal below has to fire NOW, not
  # at exit when the verdict is already printed. Why the assembly happens elsewhere, and why it
  # stays now that this gate runs no hook, is stated at the move in `gate_exit_cleanup`.
  if mkdir -p "$GATE_REC_DIR" 2>/dev/null && : > "$_rec_p" 2>/dev/null; then
    rm -f "$_rec_p"
    GATE_REC_FINAL="$_rec_p"
    GATE_REC="$TMP/record.md"
    GATE_IN="$TMP/record.inputs"
    : > "$GATE_REC"
    : > "$GATE_IN" 2>/dev/null || GATE_IN=""
    {
      echo "# ai-dlc-update step-2 self-update — gate verdict record"
      echo "# generated: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
      echo "# base $BASE -> theirs $THEIRS"
      echo "# consumer: $CONSUMER   dist: $DIST"
      # THE JOIN KEYS. The push's gate-record checker `self-update-fixtures.sh` reads these by
      # PREFIX, first match wins, so no
      # other line in this file may open with one of them. Deliberately not a tally: this comment
      # said "exactly these three prefixes" and the runner already read four — a count in prose
      # beside a generic reader is a figure with nothing binding it, and `# skill-commit:` was
      # added directly below it without the number moving.
      echo "# base-sha: $(gate_rec_sha "$BASE")"
      echo "# theirs-sha: $(gate_rec_sha "$THEIRS")"
      # THE STAMP'S `skill_commit` AS THIS GATE SAW IT, AND IT IS A HEADER VALUE RATHER THAN AN
      # `# input:` ROW FOR THE REASON THE COMMENT BELOW GIVES. Step 2 ADVANCES this field to
      # `theirs` before it invokes the runner, so the runner cannot read it from the stamp and
      # learn anything: the live stamp IS `theirs`, so asking whether the consumer's copy at
      # `skill_commit` matches the incoming blob becomes `blob(theirs:P) == blob(theirs:P)`, a
      # TAUTOLOGY that holds on every path the PRE-WRITTEN arm would fire on. Driven over the
      # reference consumer's real record at 0.542.0 -> 0.547.0: the arm fires on 2 of 129 recorded
      # inputs, and a live-stamp reader acquits 2 of those 2. That is a TOTAL DISARM, and it is
      # what the naive form of this fix does.
      #
      # AN EARLIER REVISION ARGUED THIS FROM "129 of 129 against 128 of 129" AND BOTH FIGURES WERE
      # WRONG WAY ROUND AND BESIDE THE POINT. They came from comparing each path's theirs blob with
      # itself, which is true by construction; the real 129/128 spread measures whether a recorded
      # digest matches at all, which is a different question. An adversarial hand caught it.
      #
      # RECORDING THE VALUE IS NOT RECORDING THE DIGEST, and the distinction is the whole design.
      # The comment at the `.ai-dlc-applying` row below refuses a DIGEST row for the stamp because
      # step 2 rewrites the file, so a digest taken here can never survive to the read. A VALUE
      # copied into this header survives exactly because it is a copy: the rewrite moves the
      # stamp, not this record. The runner compares against what the consumer held WHEN THE
      # VERDICT WAS TAKEN, which is the only state that makes the verdict's question answerable.
      #
      # UNRESOLVABLE OR ABSENT IS RECORDED AS `-`, NEVER OMITTED. An absent line and a line the
      # reader cannot parse are the same byte to a prefix reader, and the runner's acceptance is
      # keyed on a value it can compare; `-` is a value that matches no blob, so a stamp this gate
      # could not read yields the STRICT behaviour rather than the lenient one.
      echo "# skill-commit: $(gate_rec_skill_commit)"
      # SCOPE, BYTE-FIXED so a reader can ignore it by prefix. A committed file named for this
      # gate carrying `# verdict: OK` reads as "this push was cleared", and it is not that: the
      # differential asks only whether the incoming machinery slice fails where the consumer's
      # current copy passes. BL-086 — whether this consumer can push AT ALL is a question this
      # gate never asks.
      echo "# scope: this verdict says the incoming machinery slice does not fail where the current copy passes. It says NOTHING about whether this consumer's push succeeds."
      echo "# Rows below are byte-identical to this run's stdout, in emission order."
      echo ""
    } >> "$GATE_REC"
    # STDERR, because stdout is the TSV contract and every caller parses it by field. The
    # FINAL path is named, because that is where the reader will find it.
    printf 'record: %s\n' "$GATE_REC_FINAL" >&2
  else
    # AN UNRECORDED AUTONOMOUS WRITE IS THE DEFECT, so a record that cannot be written is a
    # verdict this gate must not return OK on. `self-update-fixtures.sh` refuses the push without
    # a matching OK record and its doctrine for a join that could not run is exit 2; this row is
    # the classifier-side half of the same answer.
    emit SELF-UPDATE-UNDECIDED "$GATE_REC_DIR" "the verdict could not be RECORDED: neither the directory nor $_rec_p could be created, so this run would decide an autonomous push whose decision leaves no artifact. That is the state the record exists to end, so the verdict is not OK. Fix the permissions on the consumer's _bmad-output tree and re-run."
  fi
  return 0
}
gate_record_open

# ---- THE INPUTS EVERY TERMINAL READS ----------------------------------------------------
# Recorded HERE, above the range guard, because they are read on every path including the
# refusal below and the two early OK terminals. A record with no `# input:` line at all is
# malformed and the runner refuses it, so the earliest terminal must still carry these.
#
# THE HOOK IS RESOLVED ONCE, HERE, and the differential arm below reads `$HOOK` rather than
# re-deciding it. Two resolutions of "which hook is the authority" is two chances to record one
# file and read another — the failure this whole input list exists to make impossible.
#
# THE FALLBACK IS THEIRS' BLOB, NEVER THE DISTRIBUTION'S WORKING TREE (BL-693). The dist is a
# repository the range is read from, and whatever it has CHECKED OUT is not `theirs`: a checkout
# on another branch handed this gate another branch's hook, and a BARE dist has no working tree
# at all, so the fallback read ABSENT and the gate went UNDECIDED on a hook `theirs` carries. The
# blob is copied into this run's `$TMP` so every reader below takes a FILE as before. A `show`
# that failed leaves no file: the record then carries ABSENT and the "no pre-push hook found"
# terminal refuses OK, so a failed read can never acquit. The runner reads the same blob.
HOOK="$CONSUMER/.githooks/pre-push"
if [ -f "$HOOK" ]; then
  gate_input ".githooks/pre-push" "core/git-hooks/pre-push"
else
  HOOK="$TMP/hook-fallback"
  git -C "$DIST" show "${THEIRS}:core/git-hooks/pre-push" > "$HOOK" 2>/dev/null || rm -f "$HOOK"
  gate_input_dist "core/git-hooks/pre-push" "$HOOK"
fi
# THE STAMP IS DELIBERATELY NOT RECORDED. `.claude/.ai-dlc-version` is the one input step 2
# REWRITES between this gate and the runner -- it advances `skill_version` and `skill_commit` to
# theirs as part of writing the slice -- so its digest can never survive to the read, and a row
# for it refuses every legitimate self-update. Nor can the reader accept it by the theirs-blob
# rule the other rows use: the stamp has no core origin, so there is no blob to compare against.
#
# THIS REFUSES A DIGEST ROW, NOT THE VALUE, AND THE DISTINCTION IS NOW LOAD-BEARING. The header
# above carries `# skill-commit:` — the stamp's VALUE as this gate read it — and that is not the
# thing this paragraph declines. A DIGEST cannot survive step 2's rewrite, because it attests the
# bytes of a file step 2 replaces; a VALUE copied into the record survives precisely because the
# rewrite moves the STAMP and not the RECORD. The runner's PRE-WRITTEN arm depends on it, and
# without it that arm refuses every split-stamp consumer permanently.
#
# AN EARLIER REVISION OF THIS COMMENT SAID "what is lost is small": that the only arm reading the
# stamp was `advise_safe_stop`'s advisory acquittal. That was true when written and is FALSE now,
# and it read as a standing rationale for deleting the header. What was lost was load-bearing, and
# the fix that needed it is the proof.
#
# The interrupted-apply marker IS recorded, and its ABSENCE is the value that matters: step 2
# never writes it, and its ARRIVAL between the gate and the runner means an apply touched the
# tree mid-cycle.
gate_input ".claude/.ai-dlc-applying" "-"

# ---- A GATE THAT CANNOT READ ITS OWN RANGE MUST NOT RETURN OK ---------------------------
# Sited at classify ENTRY, before any arm, because EVERY arm below fails OPEN on an unreadable
# range and the terminal they fall through to is `SELF-UPDATE-OK`. Measured against this gate's
# own fixture seed: a bogus `theirs` (and equally a bogus `base`) makes
# `git diff --name-only bad..X` fail, `CHANGED` reads EMPTY, and the empty-diff arm acquits with
# "this pull changes no core/scripts/ path" — while arms R1, R2 and the CARRY arm are silent for
# the same reason, so the output is byte-indistinguishable from a genuinely clean pull.
#
# THE ROW NAMES THE REF, in field 2, because the caller passes two and the answer is useless
# without knowing which one did not resolve. Both are checked in the same run rather than
# stopping at the first, so a caller with two bad refs is told both.
if ! git -C "$DIST" rev-parse --git-dir >/dev/null 2>&1; then
  emit SELF-UPDATE-UNDECIDED "$DIST" "the distribution path is not a git repository, so neither endpoint of the range can be resolved and no arm below has a subject. Every one of them fails OPEN on an unreadable range and falls through to SELF-UPDATE-OK, which would send step 2 to push on a comparison that never happened."
  exit 0
fi
gate_bad_ref=0
for gate_ref in "$BASE" "$THEIRS"; do
  git -C "$DIST" rev-parse -q --verify "${gate_ref}^{commit}" >/dev/null 2>&1 && continue
  emit SELF-UPDATE-UNDECIDED "$gate_ref" "this ref does not resolve to a commit in $DIST, so base..theirs is unreadable. \`git diff\` over an unreadable range fails and reports NOTHING, which the arms below cannot tell from a pull that changes nothing — a gate that cannot read its own subject must not return OK."
  gate_bad_ref=1
done
if [ "$gate_bad_ref" -ne 0 ]; then
  exit 0
fi

# A DEFER WITHOUT A NEXT STEP IS A DEAD END, and the operator's next step is not obvious:
# it is a REF, derivable only by running this gate against each release in the range. So
# every DEFER terminal ends with the answer or with the explicit statement that there is
# none. Suppressed under --safe-stop, which is what would otherwise re-enter this walk.
#
# AND THE RECOMMENDATION IS DERIVED FROM THE RANGE, WHICH IS ONLY HALF THE QUESTION. The row's
# whole rationale is "step 3 would classify this pull with the engine this pull was going to
# replace". On a consumer whose MACHINERY is already at or past the ref it names, that premise is
# false: the engine has already landed, and the split it urges would advance only the rulebook
# pair. Filed by the reference consumer as
# `PC-S331-SAFE-STOP-IGNORES-THE-CONSUMERS-OWN-SKILL-COMMIT` after a pull from a stamp whose skill
# pair was two releases ahead of its rulebook pair — the row named v0.340.0's commit while the
# consumer's `skill_commit` already sat one commit past it. Measured there: `grep -cF skill_commit`
# over this file returned **0**.
#
# THE ROW IS ANNOTATED, NEVER SUPPRESSED. A DEFER whose next step is silence is the dead end this
# whole function exists to remove, so the answer stays and gains the fact that changes what it
# means. `skill_commit` is read from the stamp rather than taken as an argument, and
# `unregistered-drift.sh` reads the same field the same way for the structurally identical reason
# (an intermediate machinery ref that is neither `commit` nor `theirs`).
advise_safe_stop() {
  [ -n "${AI_DLC_GATE_IN_SAFE_STOP:-}" ] && return 0
  [ -n "${GATE_NO_SS_ADVICE:-}" ] && return 0
  # SET HERE, not only inside the guard that fills it. This file runs under `set -u`, the message
  # below interpolates `$_sk`, and the only assignment used to live in `machinery_at_or_past` — so
  # any path that reached the message without running the guard died on an unbound variable and
  # emitted NO ROW AT ALL. Found by a mutant: bypassing the guard was supposed to make the row fire
  # unconditionally and instead made it disappear, which is the failure mode where a check that
  # crashed and a check that had nothing to say are the same empty output.
  _sk=""
  _ss="$(bash "$SELF_SRC" --safe-stop "$DIST" "$BASE" "$THEIRS" "$CONSUMER" 2>/dev/null)"
  if [ -n "$_ss" ]; then
    _sv="$(git -C "$DIST" show "${_ss}:VERSION" 2>/dev/null | tr -d '[:space:]')"
    if machinery_at_or_past "$_ss"; then
      # A STAMP FIELD THAT IS AHEAD IS NOT EVIDENCE THAT THE TREE MATCHING IT IS COMPLETE, and the
      # acquittal below reads it as though it were. `apply.sh` writes `.ai-dlc-applying` at the
      # start of every apply (`:209`) and removes it only on the success path (`:1436`); when a run
      # withholds the re-stamp it writes NO stamp at all and says the marker is "deliberately left
      # in place" (`:1278`). So the marker on disk means core files were written and the re-stamp
      # was never reached -- a tree `apply.sh:295` calls "tree partial" in as many words.
      #
      # THE TWO CAN COEXIST, WHICH IS THE WHOLE REASON THIS GUARD EXISTS, and the reasoning that
      # says they cannot is wrong in a way worth recording: the withheld run writes nothing, so a
      # `skill_commit` that step 2 advanced EARLIER survives untouched beside a `commit` still at
      # base. Split stamp plus marker. Constructed and driven through this gate: with
      # `skill_commit` advanced to the candidate and the marker on disk, the acquittal below FIRES,
      # against a control on the same tree and range with `skill_commit` unadvanced where it does
      # not. The consumer's own committed stamp history carries ten-plus `commit != skill_commit`
      # revisions out of 171, so the population is real; whether this exact pairing has occurred in
      # the wild is UNANSWERABLE, because `.gitignore` covers the marker and it has been committed
      # zero times. Reachable and demonstrated, not observed.
      #
      # REFUSING COSTS LESS THAN FIRING WRONGLY, and that asymmetry decides the default rather than
      # any false-positive count. Nothing branches on this row -- it has no machine consumer -- so a
      # wrong acquittal silently withdraws the operator's only prompt to split and propagates into
      # override decisions with nothing re-checking it, while a wrong refusal costs one extra pull
      # that writes little and is visible immediately.
      if [ -f "$CONSUMER/.claude/.ai-dlc-applying" ]; then
        emit SELF-UPDATE-SAFE-STOP "$_ss" "pull to ${_sv:-$_ss} FIRST — and note that this consumer's \`skill_commit\` (${_sk:-<absent>}) is already at or past it, which would normally mean the machinery had landed and the split bought nothing. THAT ACQUITTAL IS WITHHELD HERE: \`.ai-dlc-applying\` is on the consumer, so an apply wrote core files and never reached its re-stamp, and the applier itself calls that tree partial. A stamp field that is ahead is not evidence that the tree matching it is complete. Finish or roll back the interrupted apply — \`apply.sh --finish\` prints the exact command in its withheld row — then re-run this gate and take the answer it gives then. The DEFER above still stands and is unaffected by this."
      else
      emit SELF-UPDATE-SAFE-STOP "$_ss" "SPLIT BUYS NOTHING HERE — this consumer's own \`skill_commit\` (${_sk}) is already at or past ${_sv:-$_ss}, so its machinery has already landed and step 3 will classify on an engine that is NOT the one this pull replaces. Pulling to ${_ss} first would advance only the rulebook pair. Fold the slice into the gated apply. The DEFER above still stands and is unaffected by this."
      fi
    else
      emit SELF-UPDATE-SAFE-STOP "$_ss" "pull to ${_sv:-$_ss} FIRST — its slice self-updates cleanly, so the engine lands and step 2 re-invokes on it. Then pull again for the rest. Without the split, step 3 classifies this pull with the engine this pull was going to replace, and any classifier improvement in the range reports nothing. Run: ai-dlc-update ${_ss} apply, then ai-dlc-update apply."
    fi
  else
    emit SELF-UPDATE-SAFE-STOP "-" "no intermediate release in ${BASE}..${THEIRS} both self-updates cleanly and lands machinery (or its machinery set could not be resolved), so the split that would land the engine first does not exist here. Fold the slice into the gated apply and expect step 3 to classify on the CURRENT engine."
  fi
}

# Is the consumer's machinery already at or past $1? Sets `_sk` to the stamp's `skill_commit` for
# the caller's message.
#
# THE ANCESTRY TEST ALREADY ANSWERS NO FOR EVERY DEGENERATE STAMP, so this carries no special case
# for them and that is a measured decision, not an oversight. `unregistered-drift.sh` reads the same
# field and DOES guard `skill_commit == commit` and an unresolvable ref, because it compares BYTE
# IDENTITY, where a missing guard changes the answer. Here the question is ancestry:
#
#   skill_commit == commit   `$1` is a release in BASE..THEIRS, so it is a DESCENDANT of BASE and
#                            can never be its ancestor -> false, with no guard needed.
#   unresolvable ref         `merge-base --is-ancestor` exits non-zero on a bad object -> false.
#
# Both guards were written, and both were then DELETED because their mutants came back GREEN: a
# guard whose removal changes no answer is a check that cannot fire, which this repo treats as
# indistinguishable from one that passed. The two states are still asserted in the fixture — what
# holds them is the ancestry test, which is the honest place for them to be held.
#
# A STAMP ADVANCED PAST A CARRIED PATH ATTESTS MACHINERY THAT DID NOT LAND, AND THE CARRY ROW IS
# THE FACT THAT SAYS SO. Step 2 advances `skill_version`/`skill_commit` to `theirs` on every cycle
# it completes, INCLUDING one where arm C carried a machinery path out of the slice — that path is
# the one thing the cycle deliberately did not write, and no program corrects the stamp for it
# (`apply.sh`'s re-stamp and `install.sh` are the only writers, both at step 7 or install). So the
# ancestry test can be true on a tree where a machinery path is still the consumer's own, and the
# acquittal it gates would then tell the operator "its machinery has already landed" about exactly
# the path that did not. THE DECIDING FACT IS ALREADY IN HAND: arm C runs above, at this script's
# top level, before either `advise_safe_stop` call site, and records what it found in
# `GATE_CARRY_STATE`. Refusing on it costs one un-taken split and never a wrong acquittal, which
# is the same asymmetry the withheld-row guard below is decided on.
#
# THE STATE IS THREE-VALUED BECAUSE A BOOLEAN GETS THE UNDECIDED RUNS WRONG, AND THAT WAS
# MEASURED, NOT REASONED. The first cut set a flag at the CARRY emit alone, so a run where arm C
# emitted SELF-UPDATE-UNDECIDED instead of deciding — the machinery set resolving EMPTY, or
# preclassify returning no rows over a range that moves core/ — left the flag at its initial value
# and the acquittal PRINTED beside a genuinely carried path in the tree. Built and driven both
# ways: with a carried path and an advanced stamp, an intact engine withholds and both UNDECIDED
# engines acquit. **Arm C fails CLOSED on its own row and that closure is not inherited by
# anything reading a flag it never set.** So this reads a state, and only ONE of its values is an
# acquittal:
#
#   clean      the bucket loop RAN TO COMPLETION and carried nothing -> the only acquitting value.
#   carried    a SELF-UPDATE-CARRY row was emitted -> the stamp is ahead of a path that did not land.
#   undecided  arm C could not tell -> unknown is not clean, same doctrine as the rows it emits.
#   cold       arm C did not run at all -> it decided nothing, so nothing here may acquit on it.
#
# COLD IS REFUSED RATHER THAN ACQUITTED, AND THE `--safe-stop` CASE IS WHY IT COSTS NOTHING.
# Inside a walk arm C is skipped and the state stays cold — but `advise_safe_stop` returns at its
# own first line under the SAME variable, so no advisory exists there for this refusal to be
# missing from. **It is therefore FALSE that every run which can print the acquittal is a run in
# which arm C decided**: any future path reaching the advisory with arm C skipped for some other
# reason lands on cold, and cold withholds. That is the fail-closed direction and it is
# deliberate; the cost of being wrong is one un-taken split.
machinery_at_or_past() {
  [ "${GATE_CARRY_STATE:-cold}" = clean ] || return 1
  _sk=""
  _st="$CONSUMER/.claude/.ai-dlc-version"
  [ -f "$_st" ] || return 1
  _sk="$(sed -n 's/^skill_commit:[[:space:]]*\([^[:space:]]*\).*/\1/p' "$_st" | head -1)"
  [ -n "$_sk" ] || return 1
  # `--is-ancestor` is true for equality too, which is the "at" in "at or past".
  ( git -C "$DIST" merge-base --is-ancestor "$1" "$_sk" 2>/dev/null )
}

# INITIALIZED TO `cold` AND NOT TO `clean`, WHICH IS THE WHOLE DIFFERENCE. `set -u` is on and the
# reader runs on paths this arm never reaches, so it needs a value -- but the value a run that
# NEVER LOOKED leaves behind must not be the one that acquits. "Arm C carried nothing" and "arm C
# did not run" are different facts and the initializer is the only place they can be told apart.
GATE_CARRY_STATE=cold
# Whether arm C carried the HOOK itself out of the slice. A carried hook is not written, so the
# push runs the consumer's current one; an uncarried hook the range changes is written, and the
# push runs theirs' (see "THE HOOK THE PUSH WILL RUN" below).
GATE_HOOK_CARRIED=0
GATE_CARRIED=""

# ---- ARM C: A MACHINERY PATH THE CONSUMER HAS DIVERGED ON ------------------------------
# Step 2 justifies autonomy -- no operator gate, auto-merged PR -- on the declaration that the
# skill's own files are overwrite-safe, and then reads that declaration as covering the whole
# MACHINERY set. What it WRITES is narrower: the `base->theirs` diff restricted to that set
# (SKILL.md's "Against the CHANGED paths, not the whole machinery list"). THE TWO SCOPES ARE
# DIFFERENT AND CONFLATING THEM IS EASY -- an earlier draft of this header said step 2 "writes
# the whole MACHINERY set", which was never true and predates this arm by a month. This arm's
# population is that same intersection, which is why a consumer edit to a machinery path the
# pull does NOT touch is correctly out of scope here; that case was seeded and confirmed silent
# rather than assumed, and stating it stops the next reader repeating the build to rule it out.
#
# For a machinery path the consumer had edited and the pull changes, the declaration and the
# write instruction conflicted and the step supplied no rule, so the literal reading destroyed
# the consumer's delta. Filed on the
# reference consumer as PC-S330-STEP-2-HAS-NO-DISPOSITION-FOR-A-CONSUMER-MODIFIED-MACHINERY-PATH
# after that tree's own `.githooks/pre-push` -- the fourth `machinery:` entry -- came back
# BOTH-CHANGED->CLASSIFY on a live pull. The operator stopped and reasoned about it by hand;
# nothing in the tooling would have.
#
# ADVISORY, NOT A VERDICT. This does not stop the cycle and must not: the remaining paths
# self-update perfectly well. It removes paths FROM the cycle, one SELF-UPDATE-CARRY row each,
# and step 2 carries them to the step-7 gated apply where `apply.sh` already emits a
# `WORKLIST semantic-merge <path>` row. Deferring the whole slice instead would strand it for
# a reason the operator-gated half already handles, which is the false positive this file's
# header exists to warn about.
#
# THE BUCKET IS NOT RE-DERIVED HERE. `preclassify.sh` owns the base/theirs/ours comparison and
# step 2 already calls it for the ALREADY-AT-THEIRS subtraction; a second implementation of
# that rule is the one whose drift nobody finds. This arm runs it and filters.
#
# KEYED ON THE `->CLASSIFY` MARKER, NOT ON `BOTH-CHANGED`. That token is only the
# modified-both-sides member. `BOTH-ADDED->CLASSIFY`, `UPSTREAM-DELETED+consumer-modified->CLASSIFY`
# and `UPSTREAM-MOD+consumer-deleted->CLASSIFY` all carry consumer state on a machinery path,
# and a subtraction spelled with the one bucket name overwrites three of the four cases while
# reading as if it had fixed them. `RELOCATE-MOVE+consumer-edited` records a divergence without
# the marker, so it is matched by name -- the only bucket that has to be.
#
# `*consumer-edited*` IS A SUBSTRING CLASS, NOT THAT ONE BUCKET, AND THAT IS DELIBERATE BUT
# UNDER-CONSTRAINED. `RELOCATE-MOVE+consumer-edited` is the only one of preclassify's bucket
# assignments matching it today, so the false-positive set is empty and was measured empty --
# but a future `+consumer-edited` bucket joins this arm silently, without this header changing.
# That direction is fail-safe (it refuses to overwrite) and is the reason it is left wide.
#
# THAT KEY IS NOT INVENTED HERE. `apply.sh`'s own dispatch already reads the same marker the same
# way -- its `*CLASSIFY*)` arm is what turns such a path into the `WORKLIST semantic-merge` row
# this arm tells step 2 to carry it to. Keying on anything narrower would name a set the
# downstream half does not agree with, which is how the two would drift apart silently.
if [ -z "${AI_DLC_GATE_IN_SAFE_STOP:-}" ]; then
  # Suppressed under --safe-stop for COST, not correctness: that walk reads only DEFER and
  # UNDECIDED, so an advisory row cannot change any answer it computes, and running this once
  # per release candidate in the range buys nothing. Same reasoning as advise_safe_stop's guard.

  # THE MACHINERY SET IS RESOLVED BY `preclassify.sh`, NOT HERE, AND THE MOVE IS THE POINT.
  # This arm's population is the machinery SUBSET of preclassify's `skill_commit` suppression
  # scope, which also covers `core/fixtures/` paths. On the machinery paths the two must agree,
  # and two resolutions drifting apart is silent in both directions: a narrower copy leaves
  # a false CARRY row standing, a wider one suppresses beyond the reason it was given. So the
  # derivation has ONE owner, and it is the script this arm already runs. Loaded the way
  # the gate-record checker `self-update-fixtures.sh` loads `map_consumer()` out of the same file -- an `eval`
  # of the function's own text, rather than a second copy of it. All the reasoning that used to
  # sit here -- why the manifest and not a list, why `set -f`, why `ls-files --with-tree` and
  # not `ls-tree`, why BOTH refs -- travelled with the code and is in `machinery_paths()`.
  #
  # THREE THINGS THE EVAL'D BODY READS OUT OF THIS SCRIPT'S SCOPE, and all three are asserted
  # below rather than assumed: `DIST`, `BASE` and `THEIRS` carry the same names in both files,
  # and the function resolves its manifest as `$(dirname "$0")/setup-sites.md` — which is this
  # script's own directory, correct only because `install.sh` keeps the whole reconcile subtree
  # together in both layouts. A rename on any of them makes this arm resolve an EMPTY set.
  C_PRE_SRC="$(dirname "$SELF_SRC")/preclassify.sh"
  C_PATHS=""
  if [ -f "$C_PRE_SRC" ]; then
    gate_load_preclassify "$C_PRE_SRC"
    if command -v machinery_paths >/dev/null 2>&1; then
      # A PRODUCER THAT FAILED IS NOT A SMALLER SET. `machinery_paths` returns 4 when its manifest
      # or either `ls-files` listing failed, and a listing that failed at ONE ref used to come back
      # as the other ref's paths at rc 0 -- non-empty, so the EMPTY guard below never saw it, and a
      # carried path missing from the population drew no CARRY row: SELF-UPDATE-OK on a pull that
      # overwrites a consumer edit. UNDECIDED, a wording of its own, and the run ends here.
      c_mrc=0; C_PATHS="$(machinery_paths)" || c_mrc=$?
      if [ "$c_mrc" -ne 0 ]; then
        GATE_CARRY_STATE=undecided
        emit SELF-UPDATE-UNDECIDED "setup-sites.md" "the machinery path set could not be RESOLVED (machinery_paths returned ${c_mrc}: setup-sites.md unreadable, or an ls-files listing at ${BASE} or ${THEIRS} failed), so whether any machinery path is consumer-modified is UNKNOWN. A listing that failed at one ref yields a NARROWER set that reads as complete; a gate that could not read its own subject must not return OK. Treat as DEFER and re-run."
        exit 0
      fi
    fi
  fi

  # THE MACHINERY SET IS THE SET THE SLICE WRITES, SO IT IS THE SET WHOSE MOVEMENT INVALIDATES
  # THE RECORD. This arm compares each of these against the distribution through preclassify, so
  # the consumer's copy is an input to the verdict in the strictest sense — and it is also
  # exactly what step 2 overwrites, which is the movement the runner's join must not accept.
  #
  # MAPPED BY `map_consumer()`, eval'd out of the same file for the same reason `machinery_paths`
  # is: `install.sh` splits what shares a parent in `core/`, and a private path table here would
  # answer for one layout and be silently wrong in the other. The CORE path is what the loop
  # already holds, so column 3 costs nothing and no inverse mapping is needed anywhere.
  if [ -n "$C_PATHS" ] && command -v map_consumer >/dev/null 2>&1; then
    gate_stage c-paths "$C_PATHS" "the machinery path set"
    while IFS= read -r c_mp; do
      [ -n "$c_mp" ] || continue
      gate_input "$(map_consumer "$c_mp")" "$c_mp"
    done < "$TMP/c-paths"
  fi
  # A SILENT EMPTY SET IS THIS ARM'S OTHER FALSE ZERO. `C_PATHS` empty makes the membership
  # test below reject every path, so the arm reports no divergence having compared nothing --
  # byte-identical output to a clean pull. It is the same doctrine as the preclassify-empty
  # guard below: a gate that cannot read its own subject must not return OK.
  if [ -z "$C_PATHS" ]; then
    # UNKNOWN IS NOT CLEAN, and this is one of the two sites where forgetting that put the
    # acquittal back. The row below says whether a machinery path is consumer-modified is
    # UNKNOWN; a downstream reader that treats the absence of a CARRY row as "nothing was
    # carried" contradicts this row while quoting the same run.
    GATE_CARRY_STATE=undecided
    emit SELF-UPDATE-UNDECIDED "setup-sites.md" "the machinery path set resolved EMPTY, so whether any machinery path is consumer-modified is UNKNOWN. \`machinery_paths()\` is loaded out of preclassify.sh; if that function was renamed, moved off column 0, or its \`machinery:\` block emptied, this arm compares against nothing and its silence would read exactly like a clean pull."
  fi

  C_PRE="$(dirname "$SELF_SRC")/preclassify.sh"
  if [ -n "$C_PATHS" ] && [ -f "$C_PRE" ]; then
    c_out="$(bash "$C_PRE" "$DIST" "$BASE" "$THEIRS" "$CONSUMER" 2>/dev/null || true)"

    # A SILENT ZERO HERE IS THE FAILURE MODE THIS ARM WOULD OTHERWISE HAVE. preclassify
    # printing nothing reads exactly like "no path diverged", and both produce no CARRY row.
    # So the emptiness is only believed when the range is genuinely empty; a non-empty
    # base..theirs with no buckets at all means the derivation did not run, and this gate's
    # own doctrine for an unattributable failure is UNDECIDED -- reported, treated as defer,
    # never silently OK.
    if [ -z "$c_out" ] \
       && [ -n "$(git -C "$DIST" -c core.quotePath=false diff --name-only "${BASE}..${THEIRS}" -- core/ 2>/dev/null)" ]; then
      GATE_CARRY_STATE=undecided
      emit SELF-UPDATE-UNDECIDED "preclassify.sh" "the bucket derivation returned no rows while ${BASE}..${THEIRS} changes core/ paths, so whether any machinery path is consumer-modified is UNKNOWN. An empty bucket set reads exactly like a clean one; a gate that cannot read its own subject must not return OK."
    else
      # `clean` IS CLAIMED BEFORE THE LOOP AND DOWNGRADED INSIDE IT, NEVER THE REVERSE. Reaching
      # here means the derivation produced rows (or the range genuinely moves nothing), so this
      # run DID look -- which is the fact `cold` lacks. A `clean` written AFTER the loop instead
      # would overwrite the `carried` the loop just set, and the acquittal would return on exactly
      # the runs this exists to stop.
      GATE_CARRY_STATE=clean
      gate_stage c-out "$c_out" "the preclassify bucket rows"
      while IFS="$(printf '\t')" read -r c_st c_path c_cons c_bucket; do
        [ -n "${c_bucket:-}" ] && [ -n "${c_path:-}" ] || continue
        case "$c_bucket" in
          *'->CLASSIFY'*|*consumer-edited*) ;;
          *) continue ;;
        esac
        gate_has_line "$C_PATHS" "$c_path" || continue
        # THE ROW AND THE STATE ARE ONE STATEMENT, so they are written on adjacent lines and the
        # state is set from the same branch that emits. `machinery_at_or_past` reads it to withhold
        # the SAFE-STOP acquittal, whose sentence claims this consumer's machinery has landed --
        # false of exactly the path this row is carrying. The loop reads a STAGED FILE and not a
        # pipe, so this assignment survives into the caller; a `|` here would lose it to a
        # subshell and the acquittal would return with nothing saying so.
        GATE_CARRY_STATE=carried
        [ "$c_path" = core/git-hooks/pre-push ] && GATE_HOOK_CARRIED=1
        GATE_CARRIED="${GATE_CARRIED:-}${c_path}
"
        emit SELF-UPDATE-CARRY "$c_path" "the consumer's copy at ${c_cons:-?} has DIVERGED (status ${c_st:-?}, bucket $c_bucket). This is a machinery path, so the self-update would write \`theirs\` over it autonomously and auto-merge the result. Do NOT write it: drop it from the slice, report it, and carry it to the step-7 gated apply, which emits a WORKLIST semantic-merge row for it. The rest of the slice is unaffected by this row."
      done < "$TMP/c-out"
    fi
  fi
fi

# ---- THE MACHINERY SLICE CANNOT ALWAYS STAND ALONE -------------------------------------
# Step 2's stated premise is "a fixture's subject is always machinery". It is FALSE, and the
# arms below are the three ways it fails. R1 and R2 were measured on the reference consumer at
# 0.249.0 against 0.261.0: 7 of that tree's 109 fixtures are red in the state step 2 builds,
# and the operator had to cut a branch, write 17 paths and run 43 fixtures to discover it.
# R3 is the deletion coupling: step 2 never deletes, so a fixture file the pull removes stays.
#
# This runs BEFORE the push-blocking differential below because it is cheaper and it is a
# harder stop: the push arm asks whether the slice can be PUSHED, this asks whether the slice
# can be GREEN at all. Both answer SELF-UPDATE-DEFER so step 2 needs no new vocabulary --
# the existing "fold the machinery slice into the gated apply" handling is exactly right.

# --- ARM R1: the map declares a check whose anchor is rulebook-side ----------------------
# enforcement-map.yaml is MACHINERY; the `CHECK_LOADED` anchors it is joined against live in
# steps/gate-validation.md, which is RULEBOOK and which step 2 deliberately excludes. So a
# release that adds a check makes the map (new) reference an anchor (old) that does not exist
# yet, and validate-enforcement-map.sh fails on the consumer's tree through no fault of it.
# Measured: checks 33, 34 and 35 on the reference consumer.
#
# BOTH SIDES DERIVED, and scoped to ids that are anchored UPSTREAM -- 14 of the map's entries
# are named validators with no gate section at all, and demanding an anchor for those would
# defer every pull forever.
R1_GV_THEIRS="$(git -C "$DIST" show "${THEIRS}:core/skills/ai-dlc/steps/gate-validation.md" 2>/dev/null || true)"
R1_GV_OURS=""
for cand in "$CONSUMER/.claude/skills/ai-dlc/steps/gate-validation.md" \
            "$CONSUMER/core/skills/ai-dlc/steps/gate-validation.md"; do
  [ -f "$cand" ] && { R1_GV_OURS="$(cat "$cand")"; break; }
done
if [ -n "$R1_GV_THEIRS" ] && [ -n "$R1_GV_OURS" ]; then
  # Fed by a pipe from `printf`, not a here-string (see `gate_has_line`); an empty capture from
  # any cause is refused just below, so the pipeline's status needs no reader of its own.
  r1_theirs="$(printf '%s\n' "$R1_GV_THEIRS" | grep -oE '^<!-- CHECK_LOADED: [^ ]+ -->' | sed 's/.*: //; s/ -->//' | sort -u)"
  r1_ours="$(printf '%s\n' "$R1_GV_OURS" | grep -oE '^<!-- CHECK_LOADED: [^ ]+ -->' | sed 's/.*: //; s/ -->//' | sort -u)"
  # A zero here must not be a false zero: if either side parsed to nothing the anchor grammar
  # moved, and comparing an empty set to anything reports agreement it never computed.
  if [ -z "$r1_theirs" ] || [ -z "$r1_ours" ]; then
    emit SELF-UPDATE-UNDECIDED "gate-validation.md" "could not parse CHECK_LOADED anchors from one side (theirs=$(printf '%s\n' "$r1_theirs" | grep -c .), ours=$(printf '%s\n' "$r1_ours" | grep -c .)). An empty anchor set compares equal to nothing, so this must not read as agreement."
  else
    # STAGED, NOT `comm <( ) <( )`. A side that failed to materialise was an EMPTY side: an empty
    # `theirs` set leaves nothing missing, so the arm read as agreement and the gate went on to OK
    # a slice whose map needs an anchor the consumer lacks. Each side is written to its own file
    # under the run's `$TMP` with its status read; a failure is UNDECIDED, which step 2 treats as
    # DEFER. The `r1_missing=` line stays one assignment (self-update-join-gate's mutant A anchors
    # on it); `r1_rc` carries the pipeline's status under this file's `pipefail`.
    # A missing side file makes `comm` itself fail, so the staging and the difference share one
    # status check and there is exactly one `r1_missing=` assignment in the file.
    r1_why=""
    if [ -z "${TMP:-}" ] || [ ! -d "$TMP" ]; then
      r1_why="no staging directory exists for this run"
    elif ! printf '%s\n' "$r1_theirs" > "$TMP/r1-theirs" || ! printf '%s\n' "$r1_ours" > "$TMP/r1-ours"; then
      r1_why="the two anchor sets could not be staged"
    fi
    r1_missing="$(comm -23 "$TMP/r1-theirs" "$TMP/r1-ours" | tr '\n' ' ' | sed 's/ *$//')"
    r1_rc=$?
    [ -n "$r1_why" ] || [ "$r1_rc" -eq 0 ] || r1_why="the set difference exited $r1_rc"
    if [ -n "$r1_why" ]; then
      emit SELF-UPDATE-UNDECIDED "gate-validation.md" "the CHECK_LOADED anchor sets were parsed, but which of the incoming map's anchors the consumer lacks could not be computed (${r1_why}). An uncomputed difference reads as no difference, so this must not read as agreement."
      deferred_join=1
    elif [ -n "$r1_missing" ]; then
      emit SELF-UPDATE-DEFER "enforcement-map.yaml" "the incoming map declares check(s) [$r1_missing] whose CHECK_LOADED anchor lives in steps/gate-validation.md -- RULEBOOK, which step 2 excludes. Installing the map without it leaves validate-enforcement-map.sh failing on the consumer's own tree, and every fixture that drives it red. Machinery and rulebook must land together: fold the slice into the gated apply."
      deferred_join=1
    fi
  fi
fi

# --- ARM R2: a derived fixture asserts on rulebook that is about to differ ---------------
# The arm the reference consumer actually hit. postcompact-rulebook-recovery runs
# validate-reattach-budget.sh against the SHIPPED SKILL.md and mutates its mandate -- its
# subject is rulebook, not machinery. A fixture like that cannot be green while machinery is
# at theirs and rulebook at ours, whatever the slice contains.
#
# DIFFERENTIAL, NOT STATIC. Asking "does any fixture touch rulebook" would defer on a consumer
# whose rulebook is already current, stranding the machinery slice for no reason -- the exact
# false positive this file's header warns about. So the arm fires only when the rulebook is
# ALSO about to change. If ours already equals theirs, no fixture can break on it.
# COMPARE OURS AGAINST THEIRS, NEVER THE RANGE. The first version of this arm asked
# `git diff base..theirs`, which is a question about the DISTRIBUTION's history and not
# about this consumer. A consumer that already holds theirs' rulebook still shows a
# non-empty range diff, so the arm deferred a pull it had no business deferring — the
# machinery slice stranded for no reason, which is the precise false positive this file's
# header warns about and which the fixture's assertion 3 exists to catch. What matters is
# whether the consumer's OWN rulebook is about to change, so each candidate is compared by
# CONTENT against theirs and only genuine differences count.
#
# THE LISTING'S STATUS IS READ, AND THE LOOP READS A STAGED FILE LINE BY LINE. A failed `diff`
# printed nothing under `2>/dev/null`, which is exactly "this pull changes no rulebook file" --
# the arm's acquitting answer -- so it is UNDECIDED instead, the form the coupling scan below
# uses. And `for r2p in $R2_CAND` split each candidate on whitespace: a rulebook path carrying a
# space became two halves that each mapped to no consumer file, so a consumer ALREADY holding
# theirs' copy read as missing it -- a false DEFER that strands the machinery slice.
R2_RC=0
R2_CAND="$( ( git -C "$DIST" -c core.quotePath=false diff --name-only "${BASE}..${THEIRS}" -- \
           core/skills/ai-dlc/SKILL.md \
           core/skills/ai-dlc/steps/ \
           core/skills/ai-dlc/escalations.md \
           core/skills/ai-dlc/rule-authoring.md \
           core/team-roles/ 2>/dev/null ) )" || R2_RC=$?
if [ "$R2_RC" -ne 0 ]; then
  emit SELF-UPDATE-UNDECIDED "rulebook-coupled-fixtures" "the rulebook candidate listing of ${BASE}..${THEIRS} failed (git diff exited ${R2_RC}), so whether this pull changes a rulebook file is UNKNOWN. A listing that failed prints nothing, which reads exactly like a pull that changes no rulebook -- the OK this arm exists to withhold; treat as DEFER and re-run."
  exit 0
fi
R2_RB=""
gate_stage r2-cand "$R2_CAND" "the rulebook candidate list"
while IFS= read -r r2p; do
  [ -n "$r2p" ] || continue
  r2_consumer="$CONSUMER/.claude/${r2p#core/}"
  # Absent at the consumer: a change only when THEIRS holds the file (this pull ADDS it); absent at both is a match.
  # Present at the consumer: compared against THEIRS below, so a file THEIRS deleted reads as a change.
  if [ ! -f "$r2_consumer" ]; then
    if ( git -C "$DIST" cat-file -e "${THEIRS}:${r2p}" 2>/dev/null ); then
      R2_RB="$R2_RB $(basename "$r2p")"
    fi
    continue
  fi
  if ! git -C "$DIST" show "${THEIRS}:${r2p}" 2>/dev/null | cmp -s - "$r2_consumer"; then
    R2_RB="$R2_RB $(basename "$r2p")"
  fi
done < "$TMP/r2-cand"
R2_RB="$(printf '%s' "${R2_RB# }")"
if [ -n "$R2_RB" ]; then
  # Fixtures whose NON-COMMENT code resolves a rulebook file in the LIVE tree. A comment
  # naming SKILL.md is not a subject -- a whole-file grep is satisfied by prose.
  R2_HITS=""
  # THE FIXTURES ARE THEIRS', READ AS BLOBS, NEVER THE DISTRIBUTION'S WORKING TREE (BL-693).
  # A glob over `$DIST/core/fixtures/` scanned whatever branch the dist had CHECKED OUT: a fixture
  # theirs adds and that branch lacks was never scanned, the arm acquitted, and step 2 pushed a
  # slice that fixture turns red. A bare dist has no working tree, so the glob saw ZERO
  # directories and acquitted every pull. The listing's status is read: a failed `ls-tree`
  # prints nothing, which is "no fixture is coupled". `core/fixtures` ABSENT at theirs is a
  # different answer and is decided FIRST, by a listing of its parent whose status is read: rc 0
  # and no entry is a theirs that ships no fixtures, the one case that is genuinely none; a
  # non-zero rc is UNDECIDED. Once the tree is there, an EMPTY directory listing is UNDECIDED too.
  R2_FX=""
  R2_LS_RC=0
  R2_TOP="$(git -C "$DIST" ls-tree --name-only "$THEIRS" -- core/fixtures 2>/dev/null)" || R2_LS_RC=$?
  if [ "$R2_LS_RC" -ne 0 ]; then
    emit SELF-UPDATE-UNDECIDED "rulebook-coupled-fixtures" "whether ${THEIRS} carries core/fixtures could not be read (git ls-tree exited ${R2_LS_RC}), so whether a fixture asserts on rulebook this pull changes is UNKNOWN; treat as DEFER and re-run."
    exit 0
  fi
  if [ -n "$R2_TOP" ]; then
    R2_FX="$(git -C "$DIST" -c core.quotePath=false ls-tree -d --name-only "${THEIRS}:core/fixtures/" 2>/dev/null)" || R2_LS_RC=$?
    if [ "$R2_LS_RC" -ne 0 ] || [ -z "$R2_FX" ]; then
      emit SELF-UPDATE-UNDECIDED "rulebook-coupled-fixtures" "the fixture listing of ${THEIRS}:core/fixtures/ failed (git ls-tree exited ${R2_LS_RC}, $(printf '%s' "$R2_FX" | grep -c .) directories), so whether a fixture asserts on rulebook this pull changes is UNKNOWN. A listing that failed prints nothing, which reads as no coupled fixture -- the OK this arm exists to withhold; treat as DEFER and re-run."
      exit 0
    fi
  fi
  gate_stage r2-fx "$R2_FX" "the fixture directory list at theirs"
  while IFS= read -r fxn; do
    [ -n "$fxn" ] || continue
    fx="$fxn/"
    # Each `*.sh` directly in the fixture directory, as the old glob `"$fx"*.sh` took them, read
    # with `git show`. A failed listing or a failed `show` is UNDECIDED, never an empty body.
    r2_files_rc=0
    r2_files="$( ( git -C "$DIST" -c core.quotePath=false ls-tree --name-only "${THEIRS}:core/fixtures/${fxn}/" 2>/dev/null ) )" || r2_files_rc=$?
    r2_body=""
    if [ "$r2_files_rc" -eq 0 ]; then
      gate_stage r2-fx-files "$r2_files" "the file list of fixture ${fxn} at theirs"
      while IFS= read -r r2f; do
        case "$r2f" in *.sh) ;; *) continue ;; esac
        if ! r2_one="$( ( git -C "$DIST" show "${THEIRS}:core/fixtures/${fxn}/${r2f}" 2>/dev/null ) )"; then
          r2_files_rc=128; break
        fi
        r2_body="$r2_body
$(printf '%s\n' "$r2_one" | grep -v '^[[:space:]]*#' || true)"
      done < "$TMP/r2-fx-files"
    fi
    if [ "$r2_files_rc" -ne 0 ]; then
      emit SELF-UPDATE-UNDECIDED "rulebook-coupled-fixtures" "fixture ${fxn} could not be read at ${THEIRS} (git exited ${r2_files_rc}), so whether it asserts on rulebook this pull changes is UNKNOWN. An unread fixture reads as an uncoupled one, which is the OK this arm exists to withhold; treat as DEFER and re-run."
      exit 0
    fi
    # Read once into a variable and test it with `gate_has`: a `grep -c` fed by `printf`, which
    # reads its WHOLE input. Never `... | grep -q`: under `pipefail` that reports the WRITER's
    # EPIPE once the upstream's output past the match exceeds the pipe buffer, so the test
    # answers "not found" on input that contains the pattern -- a size threshold, wrong
    # permanently and with no symptom (I54b). Never a here-string either: a temp file that could
    # not be written answers "not found" too (see `gate_has_line`). A reader that FAILED is
    # neither answer, and is UNDECIDED. `r2_body` is the non-comment lines assembled above.
    for r2_re in '(SKILL\.md|escalations\.md|rule-authoring\.md|skills/ai-dlc/steps/)' \
                 '\$\{?(D_ROOT|ROOT|REPO_ROOT|AI_DLC_ROOT)\b'; do
      r2_rc=0; gate_has "$r2_re" "$r2_body" || r2_rc=$?
      [ "$r2_rc" -eq 0 ] || break
    done
    if [ "$r2_rc" -gt 1 ]; then
      emit SELF-UPDATE-UNDECIDED "rulebook-coupled-fixtures" "the rulebook-coupling scan of $(basename "${fx%/}") could not be read (grep exited ${r2_rc}), so whether a fixture asserts on rulebook this pull changes is UNKNOWN. An unread fixture reads as an uncoupled one, which is the OK this arm exists to withhold; treat as DEFER and re-run."
      exit 0
    fi
    [ "$r2_rc" -eq 0 ] || continue
    R2_HITS="$R2_HITS $(basename "${fx%/}")"
  done < "$TMP/r2-fx"
  if [ -n "$R2_HITS" ]; then
    emit SELF-UPDATE-DEFER "rulebook-coupled-fixtures" "this pull changes rulebook file(s) [$R2_RB], and fixture(s)${R2_HITS} assert against a rulebook file resolved in the live tree. Step 2 installs machinery without rulebook, so those fixtures judge new machinery against the OLD rulebook and go red on a pull that broke nothing. Fold the slice into the gated apply so both land on one branch."
    deferred_join=1
  fi
fi

# --- ARM R3: the pull DELETES a fixture file the consumer still holds --------------------
# Step 2 never deletes (self-update-fixtures.sh, SKILL.md step 2): a path theirs deletes stays in
# the consumer's tree as it was at base. When that path is a fixture file, the slice ships the new
# siblings beside the stale one, and a sibling that enumerates its own directory (a receipt
# globbing `receipt-bl*.sh`) runs or asserts on a file upstream removed -- red by construction on a
# pull that broke nothing. Only the gated apply performs the deletion (UPSTREAM-DELETED), so the
# slice must fold into it.
#
# THE LISTING: `--no-renames`, because a rename is a deletion of the old path as far as step 2 is
# concerned -- it writes the new path and leaves the old one -- and a byte-identical rename would
# otherwise be paired by git and never listed as D. `core.quotePath=false` and a staged,
# line-by-line read so a spaced or non-ASCII path is one entry that maps. A failed listing prints
# nothing, which reads as "nothing deleted": its status is read and a failure is UNDECIDED.
#
# THE PREDICATE is preclassify's own deleted / deleted-noop split, re-derived inline: preclassify
# files a deleted path whose consumer copy fails `-f` (file_hash -> pc_ctest -f) as
# UPSTREAM-DELETED-NOOP and every other as UPSTREAM-DELETED or its consumer-modified CLASSIFY
# form, both of which the gated apply acts on. So a held path is `[ -f ]` at `map_consumer`'s
# path (core/fixtures/x -> tests/fixtures/x), never a private table and never `-e`. Running
# preclassify itself per candidate would cost a bash start and a full hash pass in every nested
# --safe-stop child. `map_consumer` is loaded HERE, not borrowed from arm C: the --safe-stop child
# never enters arm C's block, and arm C skips the load when preclassify.sh is absent. The load is
# only needed when something was deleted; an unloadable map or an empty mapped path then is
# UNDECIDED, because an unmapped path tests as absent and reads as quiet.
#
# WHOLE DELETED DIRECTORIES ARE INCLUDED: the gated apply deletes them, the slice does not. A held
# file under a directory carrying `.dist-only` at theirs is deferred too, although the apply skips
# it (DIST-ONLY-SKIP); no such case is on record, and deferring it costs one gated apply where
# acquitting it would be a red push.
#
# FALSE-POSITIVE SET, measured over the reference consumer's pulls of the 0.1128.0 onward window:
# 0.1128.0->0.1142.0 defers (26 held of 75 deleted fixture paths), 0.1143.0->0.1157.0 defers (1 of
# 20), 0.1164.0->0.1167.0 defers (1 of 1, the motivating red). Earlier pulls pushed slices with held
# stale deletions. None is a false positive: a stale fixture file the consumer holds stays until the
# gated apply removes it, and the slice's verdict on it is the apply's to own. NARROWING: none; the
# only filter is the consumer-existence test, and a pull whose deleted paths the consumer already
# lacks stays quiet.
R3_RC=0
R3_DEL="$( ( git -C "$DIST" -c core.quotePath=false diff --no-renames --diff-filter=D --name-only "${BASE}..${THEIRS}" -- core/fixtures/ 2>/dev/null ) )" || R3_RC=$?
if [ "$R3_RC" -ne 0 ]; then
  emit SELF-UPDATE-UNDECIDED "deletion-coupled-fixtures" "the fixture deletion listing of ${BASE}..${THEIRS} failed (git diff exited ${R3_RC}), so whether this pull deletes a fixture file the consumer still holds is UNKNOWN. A listing that failed prints nothing, which reads exactly like a pull that deletes nothing -- the OK this arm exists to withhold; treat as DEFER and re-run."
  exit 0
fi
if [ -n "$R3_DEL" ]; then
  gate_load_preclassify "$(dirname "$SELF_SRC")/preclassify.sh"
  if ! command -v map_consumer >/dev/null 2>&1; then
    emit SELF-UPDATE-UNDECIDED "deletion-coupled-fixtures" "this pull deletes fixture path(s), but map_consumer() could not be loaded out of $(dirname "$SELF_SRC")/preclassify.sh, so where the consumer holds them is UNKNOWN. An unmapped path tests as absent, which reads as a consumer that already lacks it -- the OK this arm exists to withhold; treat as DEFER and re-run."
    exit 0
  fi
  R3_HELD=""
  gate_stage r3-del "$R3_DEL" "the fixture deletion list"
  while IFS= read -r r3p; do
    [ -n "$r3p" ] || continue
    r3_cons="$(map_consumer "$r3p")"
    if [ -z "$r3_cons" ]; then
      emit SELF-UPDATE-UNDECIDED "deletion-coupled-fixtures" "map_consumer() returned an empty path for the deleted ${r3p}, so whether the consumer holds it is UNKNOWN; treat as DEFER and re-run."
      exit 0
    fi
    [ -f "$CONSUMER/$r3_cons" ] && R3_HELD="$R3_HELD [$r3_cons]"
  done < "$TMP/r3-del"
  if [ -n "$R3_HELD" ]; then
    emit SELF-UPDATE-DEFER "deletion-coupled-fixtures" "this pull deletes fixture file(s) the consumer still holds:${R3_HELD}. Step 2 never deletes, so the slice would ship their new siblings beside the stale files, and a fixture that enumerates its own directory goes red on a pull that broke nothing. Only the gated apply deletes them; fold the slice into it."
    deferred_join=1
  fi
fi

if [ "${deferred_join:-0}" -eq 1 ]; then
  emit SELF-UPDATE-DEFER "-" "the machinery slice cannot be green on its own for this pull. Step 2's premise that a fixture's subject is always machinery does not hold here. Do NOT cut the self-update branch."
  advise_safe_stop
  exit 0
fi


# The consumer's hook is the authority on what can block ITS push. Fall back to the shipped copy
# only when the consumer has none — a consumer that has never armed the hook still deserves the
# right answer about what WOULD block once it does.
#
# `$HOOK` IS ALREADY RESOLVED, at the input-recording block near the top, and is deliberately NOT
# re-resolved here. Two resolutions of "which hook is the authority" is two chances to record one
# file and read another, which is the exact divergence the input list exists to make impossible.
# ---- THE HOOK THE PUSH WILL RUN IS THEIRS' WHENEVER THE SLICE WRITES IT (BL-456) ----------
# The hook is MACHINERY: step 2 writes `core/git-hooks/pre-push` to `.githooks/pre-push` whenever
# the range changes it and arm C did not carry it. git then runs THAT hook on the push, so judging
# the slice against the consumer's CURRENT hook asks a question the push never asks. Measured at
# the tip that scanned only the current hook, two cycles each, a renderer whose rendered body
# changes: theirs' hook ADDS the --check step, or turns a discarded `--check || true` into a read
# one -- the gate read OK, the push was refused by theirs' hook, the cycle was discarded, and the
# next run read OK again. From here on `$HOOK` is the hook the push runs and `$HOOK_CUR` the one the
# consumer runs today; the differential's CURRENT side asks the current hook's question or, where
# that hook does not ask it, reads as not run. Theirs' hook is a blob of the recorded `theirs-sha`,
# so the record still identifies every byte this verdict read.
HOOK_CUR="$HOOK"
hp_rc=0
( git -C "$DIST" diff --quiet --no-textconv "${BASE}..${THEIRS}" -- core/git-hooks/pre-push >/dev/null 2>&1 ) || hp_rc=$?
if [ "$hp_rc" -gt 1 ]; then
  emit SELF-UPDATE-UNDECIDED "pre-push" "whether ${BASE}..${THEIRS} changes core/git-hooks/pre-push could not be computed (git diff exited ${hp_rc}), so which hook the push will run is unknown; treat as defer."
  exit 0
fi
if [ "$hp_rc" -eq 1 ] && [ "$GATE_HOOK_CARRIED" -eq 0 ]; then
  if git -C "$DIST" show "${THEIRS}:core/git-hooks/pre-push" > "$TMP/hook-theirs" 2>/dev/null && [ -s "$TMP/hook-theirs" ]; then
    HOOK="$TMP/hook-theirs"
  else
    emit SELF-UPDATE-UNDECIDED "pre-push" "the range changes core/git-hooks/pre-push and the slice writes it, but theirs' copy could not be read, so the hook the push will run is unknown; treat as defer."
    exit 0
  fi
fi

if [ ! -f "$HOOK" ]; then
  emit SELF-UPDATE-UNDECIDED "-" "no pre-push hook found at $CONSUMER/.githooks/pre-push or in the distribution, so the set of scripts that can block a push is unknown. A gate that cannot read its own subject must not return OK."
  exit 0
fi

# Scripts the hook invokes, by basename. Derived from the hook text.
#
# THE NAME CLASS IS A NEGATION OVER WHAT ENDS A PATH IN A HOOK LINE, never an enumeration of what
# may appear in one. `[A-Za-z0-9._-]` captured no hook-named `café.sh` under any locale, so a
# changed non-ASCII gating script left GATING empty and the gate emitted SELF-UPDATE-OK for the
# pull that replaced it. The excluded set is whitespace, quotes, backtick, the shell operators,
# `$ * ? { } \ /` so a variable, a glob or a deeper path is still not read as a name, and
# `, : = # ! @ % + ~` so a name followed by a list separator or an assignment is not JOINED to
# what follows: a hook naming `real.sh,stale.sh` under the prefix read as one token and dropped
# `real.sh` from INVOKED, which is the same false OK. ASCII only: a multibyte character in a bracket class is
# its bytes under the C locale (S10). The gate-record checker self-update-fixtures.sh's `gr_invoked` carries this class
# byte for byte.
INVOKED="$(grep -oE 'scripts/ai-dlc/[^]['"'"'"`[:space:];|&()<>$*?{}\\/,:=#!@%+~]+\.sh' "$HOOK" | sed 's|.*/||' | sort -u)"

# EVERY SCRIPT THE HOOK NAMES IS AN INPUT, not only the ones that get rows. Which scripts get
# rows is itself derived from this list intersected with the pull's changed set, so recording
# only the intersection would leave the hook's own membership unrecorded — and an absent script
# that later APPEARS changes the gating set, which is why `gate_input` records ABSENT rather
# than omitting the line.
gate_stage invoked "$INVOKED" "the hook's invoked-script list"
while IFS= read -r gi_name; do
  [ -n "$gi_name" ] || continue
  gate_input "scripts/ai-dlc/$gi_name" "core/scripts/$gi_name"
done < "$TMP/invoked"

# ---- THE LAYOUT ARM: A CONSUMER INSIDE AN ENCLOSING REPOSITORY IS UNDECIDED ---------------
# THIS GATE DOES NOT RUN THE CONSUMER'S PRE-PUSH HOOK, AND THAT IS DELIBERATE. It used to run the
# hook git would run, once, on the tree as the operator left it, to catch a push refusal that
# predates the pull (BL-086), which every differential arm here is blind to by construction. Step
# 2's push then ran the hook again, on the WRITTEN tree, with the hook the slice may have just
# replaced: two whole-suite runs per self-update, and the first measured the wrong hook on the
# wrong tree. The one run now happens in `self-update-push.sh`, which step 2 calls in place of a
# bare `git push`: it runs the hook git resolves, on the tree and hook actually pushed, and a
# refusal there is HOOK-REFUSED (exit 3) with nothing pushed, which step 2 discards and DEFERs.
#
# A CONSUMER THAT IS A SUBDIRECTORY OF A LARGER REPOSITORY IS UNDECIDED, NEVER SILENT. It passes
# --is-inside-work-tree, but its toplevel is the ENCLOSING repository's, so the hook git would run
# on the push is that repository's, which neither this gate nor the push wrapper can reason about,
# and silence here would read exactly like an acquittal of a push nothing judged. The
# layout is unsupported: install.sh installs at a repository's top. The remote is NOT consulted:
# from inside the subdirectory `git remote` answers for the enclosing repository, which is the
# confusion itself. A true non-repository fails --is-inside-work-tree and keeps its silent answer.
# THE LAYOUT IS DECIDED BY GIT'S OWN PREFIX, NEVER BY COMPARING TWO PATH STRINGS. `--show-prefix` is
# empty exactly when the consumer is its work tree's top -- through a symlink, in a linked worktree, in
# a submodule, and under ANY spelling of the path. A string comparison of two `pwd -P` results is not:
# on case-insensitive APFS bash's `pwd -P` keeps the case the caller TYPED while git answers the case
# on disk, so a healthy consumer reached as /users/n8/GIT/x read as enclosed and stopped its pull.
pp_prefix=""; pp_enclosed=""
if [ -z "${AI_DLC_GATE_IN_SAFE_STOP:-}" ] && git -C "$CONSUMER" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  pp_prefix="$(git -C "$CONSUMER" rev-parse --show-prefix 2>/dev/null)"
  [ -n "$pp_prefix" ] && pp_enclosed=1
fi
if [ -n "$pp_enclosed" ]; then
  pp_top="$(git -C "$CONSUMER" rev-parse --show-toplevel 2>/dev/null)"
  emit SELF-UPDATE-UNDECIDED "pre-push" "UNSUPPORTED LAYOUT: this consumer ($CONSUMER) is a subdirectory of the enclosing repository at ${pp_top:-<unresolved>} (as ${pp_prefix}), not the top of its own repository. A push from here runs the ENCLOSING repository's pre-push hook, which this gate does not probe, so it cannot say whether the push this cycle makes is refused. Do NOT cut the branch and do NOT push. AI/DLC installs at a repository's top; make the consumer its own repository (or install at the enclosing top), then re-run this gate."
  exit 0
fi

# Core scripts this pull changes, by basename.
#
# THE DIFF IS STAGED AND ITS STATUS READ. This was `$(git diff … 2>/dev/null | sed | sort -u)`,
# which under `pipefail` still carried no reader for the status: a diff that failed printed
# nothing, CHANGED came back empty, and the arm below emitted SELF-UPDATE-OK -- "this pull changes
# no core/scripts/ path" -- for a pull whose script changes were never computed. A failed diff is
# UNDECIDED, which step 2 treats as DEFER, exactly as the staged intersection below does.
changed_why=""
if [ -z "${TMP:-}" ] || [ ! -d "$TMP" ]; then
  changed_why="no staging directory exists for this run"
else
  git -C "$DIST" -c core.quotePath=false diff --name-only "${BASE}..${THEIRS}" -- core/scripts/ > "$TMP/changed-raw" 2>/dev/null
  changed_rc=$?
  [ "$changed_rc" -eq 0 ] || changed_why="git diff --name-only ${BASE}..${THEIRS} -- core/scripts/ exited ${changed_rc}"
fi
if [ -n "$changed_why" ]; then
  emit SELF-UPDATE-UNDECIDED "-" "which core/scripts/ paths this pull changes could not be computed (${changed_why}). An uncomputed change set reads as an empty one, which is the OK this gate exists to withhold; treat as DEFER and re-run."
  exit 0
fi
CHANGED="$(sed 's|.*/||' "$TMP/changed-raw" | sort -u)"

# ---- THE GLOB ROUTE: A SCRIPT THE HOOK SYNTAX-CHECKS THROUGH A for-LIST GLOB (BL-1195 (v)) --------
# The literal-name path above sees only `scripts/ai-dlc/<name>.sh` spelled out in the hook. The hook
# ALSO runs `bash -n` over every file a `for VAR in <glob>...` list expands to (`syntax_all`), so a
# changed script whose incoming copy fails `bash -n` refuses the push without the hook naming it.
# This block is its own route, independent of the literal one: it never feeds GATING, and its rows
# are keyed on the CONSUMER path (the `scripts/ai-dlc/` directory plus the file name), never the basename the literal rows carry,
# so a script both routes reach gets two rows and the record's DEFER > UNDECIDED > OK aggregate is
# the worse of the two.
#   ROUTE   `gate_sg_routes`: a `for VAR in` list (followed across `\`) with a literal glob item.
#           The body, to its matching `done`, is SYNTAX when every use of `$VAR` is `bash -n "$VAR"`,
#           `[ -f|-e|-x "$VAR" ]`, or a printf/echo argument after the format; any other use is X.
#   MATCH   pathname semantics, one `/`-separated component at a time (`gate_sg_glob`).
#   SET     every core/ path base..theirs changes, through `map_consumer`, that a route glob matches;
#           when theirs' hook replaces the current one with a different route, also every consumer
#           file the new route matches (its incoming copy is the consumer's own).
#   VERDICT X -> UNDECIDED. SYNTAX -> `bash -n` on current and incoming: incoming fails where current
#           passes, is absent, or today's hook does not ask -> DEFER; both fail equally -> OK (predates
#           the pull); unequal failures -> UNDECIDED. A path the slice does not write (deleted, carried,
#           not machinery) keeps the consumer's copy, so both sides are one file -> OK unasked.
# A hook with no route costs one awk and adds no row. Every failure to compute is UNDECIDED.
# ROUTE-SCAN FALSE-POSITIVE SET, measured on both real hooks: the consumer hook yields exactly one
# route, `syntax_all`, SYNTAX; the distribution hook adds one X route over `core/fixtures/*/`, which
# matches no consumer path. NARROWING: items carrying `$`, a quote, a backtick, a brace or a backslash
# are not literal and are dropped; `do`/`done` inside double quotes and comments are not loop words.
# Control: a body running `bash "$f" --check`, or using `${f:?}`, reads X.
gate_sg_routes() { # gate_sg_routes <hook> -> <SYNTAX|X>\t<line>\t<glob items> per for-list route
  awk -v Q="'" '
    function sq(s,   o, i, c, inq, dq) {
      o = ""; inq = 0; dq = 0
      for (i = 1; i <= length(s); i++) {
        c = substr(s, i, 1)
        if (inq) { if (c == Q) { inq = 0; o = o c }; continue }
        if (c == "\\") { o = o substr(s, i, 2); i++; continue }
        if (c == "\"") { dq = !dq; o = o c; continue }
        if (c == Q && !dq) { inq = 1; o = o c; continue }
        if (c == "#" && !dq && (i == 1 || substr(s, i - 1, 1) ~ /[ \t;&|(]/)) break
        o = o c
      }
      return o
    }
    function dqmask(s,   o, i, c, t, dq) {
      o = ""; dq = 0
      for (i = 1; i <= length(s); i++) {
        c = substr(s, i, 1)
        if (c == "\\") { t = substr(s, i, 2); o = o (dq ? substr("xx", 1, length(t)) : t); i++; continue }
        if (c == "\"") { dq = !dq; o = o c; continue }
        o = o (dq ? "x" : c)
      }
      return o
    }
    function walk(s,   m, out, k, tok, w) {
      out = ""; m = dqmask(s)
      while (match(m, /(^|[;&|(){} \t])(do|done)([;&|(){} \t]|$)/)) {
        tok = substr(m, RSTART, RLENGTH); k = RSTART + RLENGTH
        if (tok ~ /[;&|(){} \t]$/) k--
        w = tok; gsub(/[;&|(){} \t]/, "", w)
        if (!STARTED) { if (w == "do") { STARTED = 1; D = 1 }; s = substr(s, k); m = substr(m, k); continue }
        if (w == "do") D++; else D--
        if (D == 0) { FIN = 1; return out substr(s, 1, RSTART - 1) }
        out = out substr(s, 1, k - 1); s = substr(s, k); m = substr(m, k)
      }
      return (STARTED ? out s : "")
    }
    function capt(s,   i, c, inq, dp, bt) {
      inq = 0; dp = 0; bt = 0
      for (i = 1; i <= length(s); i++) {
        c = substr(s, i, 1)
        if (inq) { if (c == Q) inq = 0; continue }
        if (c == "\\") { i++; continue }
        if (c == Q) { inq = 1; continue }
        if (c == "`") bt = !bt
        else if (c == "$" && substr(s, i + 1, 1) == "(") { dp++; i++ }
        else if (c == ")" && dp > 0) dp--
      }
      return (dp > 0 || bt)
    }
    function piped(s,   i, c, inq, dq) {
      inq = 0; dq = 0
      for (i = 1; i <= length(s); i++) {
        c = substr(s, i, 1)
        if (inq) { if (c == Q) inq = 0; continue }
        if (c == "\\") { i++; continue }
        if (c == "\"") { dq = !dq; continue }
        if (dq) continue
        if (c == Q) { inq = 1; continue }
        if (c == "|") return (substr(s, i + 1, 1) != "|")
        if (c == ";" || c == "&") return 0
      }
      return 0
    }
    function classify(b, v,   n, k, s, re, pre, occ, suf, seg, ok, BL) {
      re = "[$]([{][#!]?)?" v "([^A-Za-z0-9_]|$)"
      n = split(b, BL, "\n")
      for (k = 1; k <= n; k++) {
        s = BL[k]
        while (match(s, re)) {
          pre = substr(s, 1, RSTART - 1); occ = substr(s, RSTART, RLENGTH)
          suf = substr(s, RSTART + RLENGTH)
          if (substr(occ, 2, 1) == "{") { if (occ != "${" v "}") return "X" }
          else if (occ ~ /[^A-Za-z0-9_]$/) suf = substr(occ, length(occ)) suf
          sub(/"$/, "", pre); sub(/^"/, "", suf)
          ok = 0
          if (pre ~ /(^|[;&|({ \t])bash[ \t]+-n[ \t]+$/) ok = 1
          else if (pre ~ /(^|[;&|({ \t])\[[ \t]+-[fex][ \t]+$/ && suf ~ /^[ \t]+\]/) ok = 1
          else {
            seg = pre; sub(/.*[;&|{(]/, "", seg); sub(/^[ \t]*((then|do|else|!)[ \t]+)*/, "", seg)
            if (seg ~ ("^printf[ \t]+(" Q "[^" Q "]*" Q "|\"[^\"$`]*\")[ \t]+") || seg ~ /^echo[ \t]/) ok = !(capt(pre) || piped(suf))
          }
          if (!ok) return "X"
          s = suf
        }
      }
      return "SYNTAX"
    }
    { L[NR] = $0 }
    END {
      i = 1
      while (i <= NR) {
        s = L[i]; st = i
        while (s ~ /\\$/ && i < NR) { s = substr(s, 1, length(s) - 1) " " L[++i] }
        i++
        t = sq(s)
        if (!match(t, /(^|[;&|({ \t])for[ \t]+[A-Za-z_][A-Za-z0-9_]*[ \t]+in[ \t]/)) continue
        hd = substr(t, RSTART, RLENGTH); rest = substr(t, RSTART + RLENGTH)
        sub(/^[;&|({ \t]*for[ \t]+/, "", hd); v = hd; sub(/[ \t].*/, "", v)
        it = rest; body = ""
        if (match(it, /;/)) { body = substr(it, RSTART); it = substr(it, 1, RSTART - 1) }
        n = split(it, W, /[ \t]+/); g = ""
        for (k = 1; k <= n; k++) if (W[k] ~ /[*?[]/ && W[k] !~ /[$"`{}\\]/ && index(W[k], Q) == 0) g = g (g == "" ? "" : " ") W[k]
        if (g == "") continue
        STARTED = 0; D = 0; FIN = 0; B = walk(body); j = i
        while (!FIN && j <= NR) { B = B "\n" walk(sq(L[j])); j++ }
        printf "%s\t%d\t%s\n", (FIN ? classify(B, v) : "X"), st, g
      }
    }' "$1"
}
gate_sg_glob() { # gate_sg_glob <glob> <path> -> 0 when <path> matches <glob>; no `*`, `?` or `[..]` crosses a `/`
  local _g="$1" _p="$2" _gh _ph
  while :; do
    _gh="${_g%%/*}"; _ph="${_p%%/*}"
    # shellcheck disable=SC2254 -- the component IS the pattern
    case "$_ph" in $_gh) ;; *) return 1 ;; esac
    if [ "$_g" = "$_gh" ] || [ "$_p" = "$_ph" ]; then
      [ "$_g" = "$_gh" ] && [ "$_p" = "$_ph" ]; return
    fi
    _g="${_g#*/}"; _p="${_p#*/}"
  done
}
gate_sg_cover() { # gate_sg_cover <routes-file> <path> -> SG_COV = SYNTAX, X or none (any matching X route wins), SG_LINE, SG_GLOB
  local _c _l _it _g
  SG_COV=none; SG_LINE=""; SG_GLOB=""
  while IFS=$'\t' read -r _c _l _it; do
    [ -n "$_it" ] || continue
    set -f
    for _g in $_it; do
      if gate_sg_glob "$_g" "$2"; then
        if [ "$_c" = X ]; then SG_COV=X; elif [ "$SG_COV" = none ]; then SG_COV=SYNTAX; fi
        SG_LINE="$_l"; SG_GLOB="$_g"
      fi
    done
    set +f
  done < "$1"
}
gate_sg_bashn() { ( bash -n "$1" ) < /dev/null > /dev/null 2>&1; }
SG_DEFERRED=0
sg_why=""
SG_R_NEW="$(gate_sg_routes "$HOOK")" || sg_why="the route scan of the hook the push will run failed (awk)"
SG_R_CUR="$SG_R_NEW"
if [ -z "$sg_why" ] && [ "$HOOK" != "$HOOK_CUR" ]; then
  SG_R_CUR=""
  if [ -f "$HOOK_CUR" ]; then
    SG_R_CUR="$(gate_sg_routes "$HOOK_CUR")" || sg_why="the route scan of the consumer's current hook failed (awk)"
  fi
fi
if [ -z "$sg_why" ] && { [ -n "$SG_R_NEW" ] || [ -n "$SG_R_CUR" ]; }; then
  if ! command -v map_consumer >/dev/null 2>&1; then
    gate_load_preclassify "$(dirname "$SELF_SRC")/preclassify.sh"
  fi
  if ! command -v map_consumer >/dev/null 2>&1; then
    sg_why="map_consumer() could not be loaded out of $(dirname "$SELF_SRC")/preclassify.sh"
  elif ! mkdir -p "$TMP/sg" 2>/dev/null || ! printf '%s\n' "$SG_R_NEW" > "$TMP/sg/r-new" \
       || ! printf '%s\n' "$SG_R_CUR" > "$TMP/sg/r-cur"; then
    sg_why="the route sets could not be staged"
  elif ! git -C "$DIST" -c core.quotePath=false diff --no-renames --name-status "${BASE}..${THEIRS}" -- core/ > "$TMP/sg/diff" 2>/dev/null; then
    sg_why="git diff --name-status ${BASE}..${THEIRS} -- core/ failed"
  elif ! while IFS=$'\t' read -r sg_s sg_p; do
         [ -n "$sg_p" ] || continue
         printf '%s\t%s\t' "$sg_s" "$sg_p"; map_consumer "$sg_p"
       done < "$TMP/sg/diff" > "$TMP/sg/mapped"; then
    sg_why="the changed paths could not be mapped to consumer paths"
  fi
fi
if [ -n "$sg_why" ]; then
  emit SELF-UPDATE-UNDECIDED "syntax-route" "the hook's for-list glob route (the shell-syntax step) could not be judged (${sg_why}), so whether a changed script it syntax-checks fails the push is unknown; treat as DEFER and re-run."
  exit 0
fi
if [ -n "$SG_R_NEW" ] || [ -n "$SG_R_CUR" ]; then
  # sg_judge <core path|-> <consumer path> <written 0|1> -> one row for the path, from the hook the push runs
  sg_judge() {
    local _core="$1" _cons="$2" _w="$3" _cv _asked=1 _rc_cur=0 _rc_new=0 _src _in _why
    gate_sg_cover "$TMP/sg/r-new" "$_cons"; _cv="$SG_COV"
    [ "$_cv" != none ] || return 0
    _why="hook line ${SG_LINE}: for-list glob ${SG_GLOB}"
    if [ "$HOOK" != "$HOOK_CUR" ]; then
      gate_sg_cover "$TMP/sg/r-cur" "$_cons"; [ "$SG_COV" = SYNTAX ] || _asked=0
    fi
    # D3's own files: a file today's hook already checks the same way is asked nothing new.
    [ "${4:-}" = own ] && [ "$_asked" -eq 1 ] && [ "$_cv" = SYNTAX ] && return 0
    gate_input "$_cons" "$_core"
    if [ "$_cv" = X ]; then
      SG_DEFERRED=1
      emit SELF-UPDATE-UNDECIDED "$_cons" "syntax route (${_why}): the loop body uses the path in a way other than bash -n, an existence test or a printf/echo argument, so how the push runs ${_cons} is unknown; treat as defer."
      return 0
    fi
    if [ "$_w" -eq 1 ]; then
      _in="$TMP/sg/new-$SG_N"; SG_N=$((SG_N + 1))
      if ! git -C "$DIST" show "${THEIRS}:${_core}" > "$_in" 2>/dev/null; then
        SG_DEFERRED=1
        emit SELF-UPDATE-UNDECIDED "$_cons" "syntax route (${_why}): ${_core} at ${THEIRS} could not be read, so the incoming side has nothing to check; treat as defer."
        return 0
      fi
      _src=incoming
    else
      _in="$CONSUMER/$_cons"
      _src="after-write (the consumer's own copy; this pull does not write it)"
      if [ "$_asked" -eq 1 ] || [ ! -f "$_in" ]; then
        emit SELF-UPDATE-OK "$_cons" "syntax route (${_why}): this pull does not write ${_cons}, so the push syntax-checks the copy today's push already checks (or none); nothing changes."
        return 0
      fi
    fi
    gate_sg_bashn "$_in" || _rc_new=$?
    if [ "$_asked" -eq 1 ] && [ -f "$CONSUMER/$_cons" ]; then gate_sg_bashn "$CONSUMER/$_cons" || _rc_cur=$?; fi
    _why="${_why}; bash -n current ${_rc_cur} ${_src} ${_rc_new}"
    if [ "$_rc_new" -eq 0 ] || [ "$_rc_new" -eq "$_rc_cur" ]; then
      emit SELF-UPDATE-OK "$_cons" "syntax route (${_why}): the incoming copy fails no syntax check the current one passes. An equal non-zero predates this pull and is the push wrapper's to report."
    elif [ "$_rc_cur" -eq 0 ]; then
      SG_DEFERRED=1
      emit SELF-UPDATE-DEFER "$_cons" "syntax route (${_why}): the hook's shell-syntax step would check the INCOMING copy and it fails bash -n where the current one passes (or is absent, or is not checked today), so the self-update would install a script that fails its own push. Do NOT cut the self-update branch: fold the machinery slice into the gated apply."
    else
      SG_DEFERRED=1
      emit SELF-UPDATE-UNDECIDED "$_cons" "syntax route (${_why}): both copies fail bash -n with DIFFERENT codes, so the change is real and not attributable to this pull; treat as defer."
    fi
    return 0
  }
  SG_N=0; SG_SEEN=""
  while IFS=$'\t' read -r sg_s sg_p sg_c; do
    [ -n "$sg_c" ] || continue
    SG_SEEN="${SG_SEEN}${sg_c}
"
    sg_w=1
    [ "$sg_s" = D ] && sg_w=0
    gate_has_line "${GATE_CARRIED:-}" "$sg_p" && sg_w=0
    if [ -n "${C_PATHS:-}" ] && ! gate_has_line "$C_PATHS" "$sg_p"; then sg_w=0; fi
    sg_judge "$sg_p" "$sg_c" "$sg_w"
  done < "$TMP/sg/mapped"
  # THEIRS' HOOK BRINGS A DIFFERENT ROUTE: it asks the consumer's own unchanged files a question too.
  if [ "$HOOK" != "$HOOK_CUR" ] && [ "$(cut -f1,3 "$TMP/sg/r-new")" != "$(cut -f1,3 "$TMP/sg/r-cur")" ]; then
    if ! awk -F'\t' '{n = split($3, a, " "); for (i = 1; i <= n; i++) print a[i]}' "$TMP/sg/r-new" > "$TMP/sg/items" 2>/dev/null \
       || ! ( cd "$CONSUMER" || exit 1
              set +f
              while IFS= read -r sg_g; do
                for sg_f in $sg_g; do [ -f "$sg_f" ] || continue; printf '%s\n' "$sg_f"; done
              done < "$TMP/sg/items" ) > "$TMP/sg/own" 2>/dev/null; then
      emit SELF-UPDATE-UNDECIDED "syntax-route" "theirs' hook brings a different for-list glob route, but the consumer files it matches could not be listed; treat as DEFER and re-run."
      exit 0
    fi
    while IFS= read -r sg_c; do
      [ -n "$sg_c" ] || continue
      gate_has_line "$SG_SEEN" "$sg_c" && continue
      SG_SEEN="${SG_SEEN}${sg_c}
"
      case "$sg_c" in
        scripts/ai-dlc/*) sg_p="core/scripts/${sg_c#scripts/ai-dlc/}" ;;
        .githooks/*) sg_p="core/git-hooks/${sg_c#.githooks/}" ;;
        .claude/*) sg_p="core/${sg_c#.claude/}" ;;
        *) sg_p="-" ;;
      esac
      sg_judge "$sg_p" "$sg_c" 0 own
    done < "$TMP/sg/own"
  fi
fi
# A TERMINAL THAT WOULD READ OK DEFERS INSTEAD WHEN THE GLOB ROUTE DEFERRED.
gate_sg_exit() {
  if [ "$SG_DEFERRED" -ne 0 ]; then
    emit SELF-UPDATE-DEFER "-" "at least one script the hook's shell-syntax step checks defers; step 2 must not push. Fold the machinery slice into the gated apply."
    advise_safe_stop
  fi
  exit 0
}

if [ -z "$CHANGED" ] && [ "$HOOK" = "$HOOK_CUR" ]; then
  [ "$SG_DEFERRED" -ne 0 ] || emit SELF-UPDATE-OK "-" "this pull changes no core/scripts/ path, so nothing the pre-push invokes can be replaced by the self-update."
  gate_sg_exit
fi

# THE PATTERN FILE IS STAGED AND grep's STATUS IS READ, NOT SWALLOWED. This was
# `grep -Fxf <(printf … "$CHANGED") 2>/dev/null || true`: a pattern file that failed to
# materialise matched nothing, and `|| true` took grep's own 2 ("could not read") as the same
# empty answer as its 1 ("no match") -- so GATING came back empty and the arm below emitted
# SELF-UPDATE-OK, sending step 2 to push a slice that replaces a script its own hook runs.
# Measured with a PATH stub making `grep` exit 2. Accepted statuses, in code: 0 matches, 1 no
# match (a real empty set); anything else is UNDECIDED. Both inputs are staged FILES: not a pipe,
# so no writer can take an EPIPE if grep stops reading early, and not a here-string, which bash
# 3.2 writes to a temp file of its own whose failed write is silent.
# A SCRIPT THE PULL DOES NOT CHANGE IS STILL GATING WHEN THE NEW HOOK ASKS IT A NEW QUESTION.
# Where theirs' hook replaces the current one, every name it invokes whose run shape (kind and
# argv, line numbers aside) differs between the two hooks joins the changed set: the push asks it
# something today's push does not.
HOOK_ASKS_NEW=""
if [ "$HOOK" != "$HOOK_CUR" ]; then
  gate_stage hook-names "$INVOKED" "the new hook's invoked-script list"
  while IFS= read -r ha_n; do
    [ -n "$ha_n" ] || continue
    # THE GUARD COLUMN IS PART OF THE KEY: a hook that keeps the test but unties it from the run
    # asks the script a new question (run it even when absent), with kind and argv unchanged.
    ha_new="$(gate_argv_scan "$HOOK" "$ha_n" | awk -F'\t' '{print $1 "\t" $3 "\t" $4}' | sort -u)"
    ha_cur=""
    [ -f "$HOOK_CUR" ] && ha_cur="$(gate_argv_scan "$HOOK_CUR" "$ha_n" | awk -F'\t' '{print $1 "\t" $3 "\t" $4}' | sort -u)"
    [ "$ha_new" = "$ha_cur" ] || HOOK_ASKS_NEW="${HOOK_ASKS_NEW}${ha_n}
"
  done < "$TMP/hook-names"
fi
# ---- A SCRIPT WHOSE LIBRARY THE PULL CHANGES (BL-1384; the rule and its limits are in the header) ----------
# LIB_SEL is the scripts selected, one per line; `$TMP/lib-sel` holds `<script>TAB<core path that selected it>`.
# `--no-renames`: a library renamed away is a change of the OLD name, the one an unchanged script still spells.
# A CARRIED PATH SELECTS NOTHING: step 2 does not write it. Every failed read is UNDECIDED, never "none".
LIB_SEL=""
lib_why=""
lib_rc=0
git -C "$DIST" -c core.quotePath=false diff --no-renames --name-only "${BASE}..${THEIRS}" -- core/scripts/ > "$TMP/lib-raw" 2>/dev/null || lib_rc=$?
if [ "$lib_rc" -ne 0 ]; then
  lib_why="git diff --no-renames --name-only exited ${lib_rc}"
elif ! while IFS= read -r lib_p; do
       [ -n "$lib_p" ] || continue
       lib_b="${lib_p#core/scripts/}"
       gate_has_line "$INVOKED" "$lib_b" && continue
       gate_has_line "${GATE_CARRIED:-}" "$lib_p" && continue
       printf '%s\n' "$lib_p"
     done < "$TMP/lib-raw" > "$TMP/lib-paths"; then
  lib_why="the changed library paths could not be staged"
elif [ -s "$TMP/lib-paths" ]; then
  # ONE git grep narrows the hook-named scripts to those whose text at theirs could name a library.
  set --
  while IFS= read -r lib_n; do
    [ -n "$lib_n" ] || continue
    gate_has_line "$CHANGED" "$lib_n" && continue
    [ -f "$CONSUMER/scripts/ai-dlc/$lib_n" ] || continue
    set -- "$@" ":(literal)core/scripts/$lib_n"
  done < "$TMP/invoked"
  if [ "$#" -gt 0 ]; then
    if ! { sed 's|.*/||' "$TMP/lib-paths" && printf 'py-exec.sh\n'; } > "$TMP/lib-names"; then
      lib_why="the changed library names could not be staged"
    else
      git -C "$DIST" -c core.quotePath=false grep --no-color -lF -f "$TMP/lib-names" "$THEIRS" -- "$@" > "$TMP/lib-hits" 2>/dev/null || lib_rc=$?
      [ "$lib_rc" -le 1 ] || lib_why="git grep over the hook-named scripts at $THEIRS exited ${lib_rc}"
    fi
  else
    : > "$TMP/lib-hits" || lib_why="the script list could not be staged"
  fi
  set -- "$DIST" "$BASE" "$THEIRS" "$CONSUMER"
  if [ -z "$lib_why" ] && ! : > "$TMP/lib-sel"; then lib_why="the selection could not be staged"; fi
  if [ -z "$lib_why" ]; then
    while IFS= read -r lib_h; do
      lib_n="${lib_h##*/}"
      # RESOLVABLE ONLY: the hook line must say how the script runs, or this route has no question to ask.
      if ! gate_argv_scan "$HOOK" "$lib_n" > "$TMP/lib-scan" 2>/dev/null; then lib_why="the hook lines naming $lib_n could not be scanned (awk failed)"; break; fi
      awk -F'\t' '$1 == "R" {r = 1} $1 == "X" || $1 == "U" {x = 1} END {exit !(r && !x)}' "$TMP/lib-scan" || continue
      if ! git -C "$DIST" show "${THEIRS}:core/scripts/$lib_n" > "$TMP/lib-text" 2>/dev/null; then lib_why="core/scripts/$lib_n at $THEIRS could not be read"; break; fi
      # A name counts only whole: `a.py` is not named by `data.py`, nor `x.sh` by `x.sh-old`.
      if ! awk -v n="$lib_n" '
          function named(b,  t, i, o, c, d) {
            for (t = 1; t <= nt; t++) {
              o = 0
              while ((i = index(substr(T[t], o + 1), b)) > 0) {
                o += i; c = (o > 1) ? substr(T[t], o - 1, 1) : ""; d = substr(T[t], o + length(b), 1)
                if (c !~ /[A-Za-z0-9_.-]/ && d !~ /[A-Za-z0-9_-]/) return 1
              }
            }
            return 0
          }
          FILENAME == ARGV[1] { T[++nt] = $0; next }
          { P[++np] = $0 }
          END {
            px = named("py-exec.sh")
            for (k = 1; k <= np; k++) {
              r = substr(P[k], length("core/scripts/") + 1); b = r; sub(/.*\//, "", b)
              if ((px && index(r, "/") > 0) || named(b)) printf "%s\t%s\n", n, P[k]
            }
          }' "$TMP/lib-text" "$TMP/lib-paths" > "$TMP/lib-one" 2>/dev/null; then lib_why="the library names in $lib_n could not be matched (awk failed)"; break; fi
      [ -s "$TMP/lib-one" ] || continue
      cat "$TMP/lib-one" >> "$TMP/lib-sel" || { lib_why="the selection could not be staged"; break; }
      LIB_SEL="${LIB_SEL}${lib_n}
"
    done < "$TMP/lib-hits"
  fi
fi
if [ -n "$lib_why" ]; then
  emit SELF-UPDATE-UNDECIDED "-" "which hook-invoked scripts depend on a library file this pull changes could not be computed (${lib_why}). An uncomputed set reads as an empty one, which is the OK this gate exists to withhold; treat as DEFER and re-run."
  exit 0
fi
# SITED ABOVE `gating_why=""` ON PURPOSE: procsub-staged-refusal-boot's M-S2 cuts the span from
# that line through the second column-0 `fi`, and a block between them would shift its cut.
gating_why=""
GATING=""
if [ -z "${TMP:-}" ] || [ ! -d "$TMP" ]; then
  gating_why="no staging directory exists for this run"
elif ! printf '%s\n%s%s' "$CHANGED" "$HOOK_ASKS_NEW" "$LIB_SEL" > "$TMP/gating-changed" || ! printf '%s\n' "$INVOKED" > "$TMP/gating-invoked"; then
  gating_why="the changed-script and invoked-script sets could not be staged"
else
  GATING="$(grep -Fxf "$TMP/gating-changed" "$TMP/gating-invoked" 2>/dev/null)"
  gating_rc=$?
  case "$gating_rc" in
    0|1) ;;
    *) gating_why="grep exited $gating_rc"; GATING="" ;;
  esac
fi
if [ -n "$gating_why" ]; then
  emit SELF-UPDATE-UNDECIDED "-" "the slice changes $(printf '%s\n' "$CHANGED" | grep -c .) core script(s), but which of them the consumer's pre-push invokes could not be computed (${gating_why}). An uncomputed intersection reads as an empty one, which is the OK this gate exists to withhold; treat as DEFER and re-run."
  exit 0
fi

if [ -z "$GATING" ]; then
  [ "$SG_DEFERRED" -ne 0 ] || emit SELF-UPDATE-OK "-" "the slice changes $(printf '%s\n' "$CHANGED" | grep -c .) core script(s), none of which the consumer's pre-push invokes, so the self-update cannot install something that blocks its own push."
  gate_sg_exit
fi

# `$TMP` was created near the top, before the record opens. NO `trap … EXIT` HERE. A second EXIT trap REPLACES the first
# silently, and the first one is what flushes the verdict record's trailer — so installing one
# here would leave every record reached through this arm with no `# verdict:` line, which the
# runner reads as a refusal. `gate_exit_cleanup` removes `$TMP` for that reason.

deferred=0
gate_stage gating "$GATING" "the gating-script set"

# ---- BOTH SIDES ARE STAGED BESIDE THEIR OWN SIBLINGS, AND BOTH ARE FED THE PUSH'S STDIN --------
# A gating script resolves helpers BESIDE ITSELF (`validate-artifact-paths.sh` sources
# `artifact-path-config.sh`, `audit-rule-files.sh` shells to `core-paths.sh`), so a lone copy in
# a temp directory fails on a missing sibling, identically on both sides, and the equality arm
# below reads that as agreement. The incoming script runs beside the whole of `core/scripts/` at
# theirs, the current one beside the consumer's whole installed `scripts/ai-dlc/`; each side's
# helpers are its own version's, which is what the consumer will hold after the write and before
# it. BOTH ARE STAGED IN THE CONSUMER LAYOUT, `<side>/scripts/ai-dlc/`, because that is where the
# incoming copy will run after the write, and a script resolving `$SELF_DIR/..` then sees the same
# shape on both sides. Staged ONCE for the loop: both trees are a property of the range.
#
# THE REF LINE IS BUILT HERE because a script the hook feeds stdin (`validate-audit-anchors.sh
# --trunk-push`) reads it, on a consumer with no remote and inside a --safe-stop walk as well. An
# empty line where none can be formed is what the hook itself would have passed.
#
# A STAGING FAILURE IS UNDECIDED FOR THE WHOLE LOOP, at the first one, like every other stage here.
dl_why=""
if ! mkdir -p "$TMP/new" "$TMP/cur/scripts" 2>/dev/null; then
  dl_why="the staging directories could not be created"
elif ! gate_refline "$TMP/refline" 2>/dev/null; then
  dl_why="the ref line the push will send could not be written"
elif ! git -C "$DIST" archive --format=tar --prefix=scripts/ai-dlc/ -o "$TMP/new.tar" "${THEIRS}:core/scripts" 2>/dev/null \
     || ! tar -xf "$TMP/new.tar" -C "$TMP/new" 2>/dev/null; then
  dl_why="core/scripts/ at $THEIRS could not be extracted"
elif [ -d "$CONSUMER/scripts/ai-dlc" ] && ! cp -R "$CONSUMER/scripts/ai-dlc" "$TMP/cur/scripts/" 2>/dev/null; then
  dl_why="the consumer's scripts/ai-dlc/ could not be copied"
fi
# THE LIBRARY ROUTE'S INCOMING SIDE IS WHAT THE CONSUMER HOLDS AFTER THE WRITE: its own tree, with each file the range
# changes put at theirs unless arm C carried it. So the selected script is the consumer's copy, the one the push runs,
# and a file the range deletes stays, as step 2 leaves it. Its own tree, so a script changed by its own blob keeps the
# incoming side it always had.
LIB_NEW="$TMP/lib-new"
if [ -z "$dl_why" ] && [ -n "$LIB_SEL" ]; then
  if ! mkdir -p "$LIB_NEW" || ! cp -R "$TMP/cur/scripts" "$LIB_NEW/" 2>/dev/null; then
    dl_why="the incoming side of the library route could not be staged"
  else
    while IFS= read -r lib_p; do
      [ -n "$lib_p" ] || continue
      lib_b="${lib_p#core/scripts/}"
      gate_has_line "${GATE_CARRIED:-}" "$lib_p" && continue
      [ -f "$TMP/new/scripts/ai-dlc/$lib_b" ] || continue
      if ! mkdir -p "$(dirname "$LIB_NEW/scripts/ai-dlc/$lib_b")" || ! cp -p "$TMP/new/scripts/ai-dlc/$lib_b" "$LIB_NEW/scripts/ai-dlc/$lib_b" 2>/dev/null; then
        dl_why="the incoming $lib_p could not be put beside the scripts it is behind"; break
      fi
    done < "$TMP/lib-raw"
  fi
fi
if [ -n "$dl_why" ]; then
  emit SELF-UPDATE-UNDECIDED "-" "the differential could not stage its two sides (${dl_why}). A gating script run without its siblings or its stdin fails the same way on both sides, and the equality arm reads that as agreement; treat as DEFER and re-run."
  exit 0
fi

# gate_run_side <script> <argv-span> -> the exit status of one run, asked the hook's question:
# the hook's argv, from the consumer root, fed the ref line, with the root named explicitly so a
# script that walks up from its own (staged) location does not resolve a different project.
# Globbing is off for the split, so the span's words are passed as written.
gate_run_side() {
  local _s="$1" _a="$2"
  set -f
  # shellcheck disable=SC2086 -- the span is a list of words, split as the hook's shell splits it
  set -- $_a
  set +f
  ( cd "$CONSUMER" && ( AI_DLC_PROJECT_ROOT="$CONSUMER" bash "$_s" "$@" < "$TMP/refline" > /dev/null 2>&1 ) )
}

while IFS= read -r name; do
  [ -n "$name" ] || continue

  # WHICH COPY THE PUSH RUNS. Step 2 writes the RANGE DIFF and nothing else, so a script the range
  # does not change -- one in the gating set only because theirs' hook asks it something new
  # (`HOOK_ASKS_NEW`) -- is still the consumer's own copy after the write, or nothing. Its incoming
  # side is therefore that copy, never theirs'. Judging it by theirs' read OK where the consumer's
  # copy fails the new step, and DEFER where the consumer's passes or the step is guarded away.
  sc_written=1
  gate_has_line "$CHANGED" "$name" || sc_written=0
  # SELECTED BY ITS LIBRARY: the consumer's copy of the script stays, what it runs changes, so the incoming side is
  # that copy in the tree the write leaves behind.
  sc_new="$TMP/new/scripts/ai-dlc/$name"; sc_lib=""
  if gate_has_line "$LIB_SEL" "$name"; then
    sc_written=1; sc_new="$LIB_NEW/scripts/ai-dlc/$name"
    if ! awk -F'\t' -v n="$name" '$1 == n {print $2}' "$TMP/lib-sel" > "$TMP/lib-mine" 2>/dev/null || [ ! -s "$TMP/lib-mine" ]; then
      emit SELF-UPDATE-UNDECIDED "$name" "the changed library files behind scripts/ai-dlc/$name could not be listed, so its incoming side is unknown; treat as defer."
      deferred=1
      continue
    fi
    sc_lib="$(tr '\n' ' ' < "$TMP/lib-mine")"; sc_lib="${sc_lib% }"
  fi

  # Incoming copy, out of the distribution at theirs.
  if [ "$sc_written" -eq 1 ] && [ ! -f "$sc_new" ]; then
    emit SELF-UPDATE-UNDECIDED "$name" "cannot read core/scripts/$name at $THEIRS, so the differential has no incoming side to compare."
    deferred=1
    continue
  fi

  # The consumer's CURRENT copy is the control side.
  # AN ABSENT CURRENT COPY IS NOT AN ACQUITTAL. Today's push cannot be refused by a script the
  # consumer lacks, and after the write the push runs the incoming one -- so the current side of
  # every run below reads 0 and the incoming side is asked the hook's question. Reading "this pull
  # ADDS it" as OK sent a consumer with pinned roles and no renderer into a push refused by the
  # renderer it had just been given, on every cycle (BL-456).
  # A SCRIPT THE CONSUMER DELETED AND ARM C CARRIED IS NOT WRITTEN, so the push runs none, as
  # today's does. Scoped to the ABSENT copy on purpose: a carried script the consumer still holds
  # keeps the differential it always had (self-update-join-gate's rc-pair table is exactly that
  # world, and an acquittal for every carried path would make its OK arms true by construction).
  cur="$CONSUMER/scripts/ai-dlc/$name"
  if [ ! -f "$cur" ] && gate_has_line "${GATE_CARRIED:-}" "core/scripts/$name"; then
    emit SELF-UPDATE-OK "$name" "carried: the consumer has no copy of scripts/ai-dlc/$name and arm C removed it from the slice, so this cycle does not write it and the push runs none, as today's push does."
    continue
  fi

  # ---- HOW THE HOOK RUNS IT, derived from the hook line (`gate_argv_scan` states the grammar) ----
  # Only an R row is RUN, and only with its own argv: a D row (the renderer's write-mode line,
  # taken only when `.claude/agents/` is absent) never decides the step's verdict, and running it
  # here would write into the consumer's tree. Every distinct R argv is run, and the worst verdict
  # across them is the script's.
  if ! gate_argv_scan "$HOOK" "$name" > "$TMP/scan" 2>/dev/null; then
    emit SELF-UPDATE-UNDECIDED "$name" "the hook line that runs scripts/ai-dlc/$name could not be scanned (awk failed), so the argv the hook passes is unknown. A probe with the wrong argv asks a question the hook never asks; treat as defer."
    deferred=1
    continue
  fi
  sc_n_x="$(awk -F'\t' '$1 == "X"' "$TMP/scan" | grep -c .)" || sc_n_x=0
  sc_n_u="$(awk -F'\t' '$1 == "U"' "$TMP/scan" | grep -c .)" || sc_n_u=0
  sc_n_r="$(awk -F'\t' '$1 == "R"' "$TMP/scan" | grep -c .)" || sc_n_r=0
  sc_n_all="$(grep -c . "$TMP/scan")" || sc_n_all=0
  if [ "$sc_n_x" -gt 0 ]; then
    sc_x="$(awk -F'\t' '$1 == "X" {printf "%sline %s: %s", (n++ ? "; " : ""), $2, $3}' "$TMP/scan")"
    emit SELF-UPDATE-UNDECIDED "$name" "the hook runs scripts/ai-dlc/$name and reads its exit status, but its argument span holds an expansion or quoting, or the path is reached through a variable, which this gate cannot resolve without executing the hook (${sc_x}). The argv is unknown, so neither run can ask the hook's question; treat as defer."
    deferred=1
    continue
  fi
  if [ "$sc_n_u" -gt 0 ] || [ "$sc_n_all" -eq 0 ]; then
    emit SELF-UPDATE-UNDECIDED "$name" "the hook names scripts/ai-dlc/$name in a shape this gate cannot classify as a run or a mention ($(awk -F'\t' '$1 == "U" {printf "%sline %s", (n++ ? ", " : ""), $2} END {if (!NR) printf "no occurrence found by the line scan"}' "$TMP/scan")), so whether its exit status gates the push is unknown; treat as defer."
    deferred=1
    continue
  fi
  if [ "$sc_n_r" -eq 0 ]; then
    emit SELF-UPDATE-OK "$name" "not gating: the hook names scripts/ai-dlc/$name but never reads its exit status (occurrences: $(awk -F'\t' '{printf "%sline %s %s", (n++ ? ", " : ""), $2, ($1 == "D" ? "run with its status discarded" : $3 " mention")}' "$TMP/scan")), so no version of it can refuse the push."
    continue
  fi
  # THE PRE-WRITTEN ARM BELOW SITS AFTER THE "NOT GATING" TERMINAL ON PURPOSE. Its subject is a
  # differential that would compare a file with itself, and a script whose exit status the hook
  # never reads has no differential to run at all -- its verdict is OK whatever bytes it holds, so
  # refusing it for being at theirs refused a question nobody asked. Placed before the hook scan,
  # the arm turned a mention-only script that a prior cycle had written into a DEFER for the whole
  # run. The X and U terminals above refuse on their own grounds, so moving the arm past them
  # changes which UNDECIDED row a pre-written script gets there, never whether it gets one.
  cur_absent=0
  [ -f "$cur" ] || cur_absent=1
  # ---- A VERDICT TAKEN ON AN ALREADY-WRITTEN TREE ANSWERS A DIFFERENT QUESTION ----------
  # The differential asks whether the INCOMING version fails where the CURRENT one passes. When
  # the consumer's current copy is already byte-identical to `theirs` AND the range changes that
  # script, `cur` and `new` are the same file: the two runs compare a program with itself, agree
  # by construction, and the equality arm below reports OK. That is not a finding about the pull,
  # it is the absence of one.
  #
  # THE STATE IS REACHABLE AND IT IS THE ORDINARY ONE, WHICH IS WHY THIS ARM EXISTS. Step 2's
  # order is gate, WRITE the slice, run the fixtures, push — and the write puts every gating
  # script at theirs. A gate re-run after that write reads OK for every one of them, on a pull
  # that was DEFER before it. Measured on this file's own fixture seed: 2 DEFER rows pre-write,
  # 4 OK post-write, 2 DEFER again on revert. Without this arm the only thing separating an
  # honest verdict from one taken too late is the ORDER a human ran two commands in.
  #
  # BOTH CONJUNCTS ARE LOAD-BEARING. "Current equals theirs" alone is satisfied by a script the
  # range does not touch at all — base, theirs and the consumer's copy all identical — which is a
  # perfectly ordinary state and not a pre-written one, and it cannot reach here anyway because
  # `GATING` is the changed set intersected with the hook's. Asserting `base != theirs` beside it
  # says the equality is a CHANGE the consumer already holds rather than a file nobody moved.
  #
  # FALSE-POSITIVE SET, MEASURED BEFORE THIS SHIPPED, AND THE POPULATION IS REPORTED BESIDE EVERY
  # ZERO because one of them is vacuous. On the reference consumer, whose pre-push names 11
  # scripts and which holds all 11:
  #
  #   base = that consumer's own stamp `commit` (the range step 2 actually runs)
  #                                                  population 0, fires 0
  #   base = an older release, four sampled                population 4/6/6/6, fires 4/6/6/6
  #
  # THE FIRST ZERO IS OVER AN EMPTY POPULATION and is not evidence: no hook-named script changes
  # in that range at all, so the arm has nothing to reach. The second row is the finding, and it
  # is not a false positive — it is the arm's own subject arriving by a second route. A consumer
  # asked about a range it has ALREADY PARTLY TAKEN holds those scripts at theirs because an
  # earlier apply wrote them, and the differential is exactly as unable to answer as it is after
  # step 2's own write. Refusing is correct there; what the operator does about it is re-run the
  # gate with the range their stamp actually names.
  #
  # SO THE COST IS BORNE BY A CALLER PASSING A STALE BASE, and it is a refusal rather than a wrong
  # OK. That direction is the one this file's header chooses everywhere else.
  gi_cur_h="$(git hash-object "$cur" 2>/dev/null)" || gi_cur_h=""
  gi_th_h="$(git -C "$DIST" rev-parse -q --verify "${THEIRS}:core/scripts/$name" 2>/dev/null)" || gi_th_h=""
  gi_ba_h="$(git -C "$DIST" rev-parse -q --verify "${BASE}:core/scripts/$name" 2>/dev/null)" || gi_ba_h=""
  if [ -n "$gi_cur_h" ] && [ -n "$gi_th_h" ] && [ "$gi_cur_h" = "$gi_th_h" ] && [ "$gi_ba_h" != "$gi_th_h" ]; then
    # ---- LANDED BY A PRIOR SELF-UPDATE IS NOT PRE-WRITTEN BY THIS ONE ------------------------
    # The refusal below names one remedy: re-run with the range the stamp actually names. A
    # consumer whose PREVIOUS self-update wrote this script already did that -- step 2 passes the
    # stamp's `commit`, which advances only at the gated apply, so base..theirs still spans the
    # release that self-update took. Its copy is at theirs because that cycle wrote it and nothing
    # since has changed it, so this cycle's slice subtracts it as ALREADY-AT-THEIRS and writes
    # nothing to it. Refusing there turned every pull between a self-update and the gated apply
    # into a DEFER the remedy text could not clear.
    #
    # THE DIFFERENTIAL IS SKIPPED HERE, NOT DISCHARGED. cur and new are the same bytes, so a run
    # would be the self-vs-self comparison this arm refuses; what that leaves unasked -- a failure
    # under theirs' NEW argv (`HOOK_ASKS_NEW`) or under a sibling helper changed in base..theirs --
    # is caught by `self-update-push.sh`'s own hook run as HOOK-REFUSED, and the cycle is discarded.
    #
    # A MENTION-ONLY PRE-WRITTEN SCRIPT NEVER REACHES THIS ARM, and the runner disagrees with the
    # gate about it on purpose. With a stamp whose `skill_commit` does not carry its bytes (or no
    # stamp), the gate reports it OK "not gating" above and `self-update-fixtures.sh` ARM 3 refuses
    # the same record as PRE-WRITTEN inside the push. That population is hand-copied bytes or a
    # post-write re-run, and the cost is a DEFER after the commit rather than before the branch. The acquittal holds only
    # when ALL of:
    #
    #   A1  the stamp's `skill_commit` peels to a commit SK, read through `gate_rec_skill_commit`
    #       -- the same value the record's `# skill-commit:` header carries, never a second parse.
    #       An abbreviated value peels and counts; `-` (no stamp, no field, no peel) acquits nothing.
    #   A2  SK != theirs, both peeled: the self-update that wrote the copy was a PRIOR cycle.
    #   A3  blob(SK:core/scripts/<name>) == the consumer's copy: it IS what that self-update wrote.
    #   A4  base is an ancestor of SK and SK of theirs: that self-update lies inside this range. A
    #       `skill_commit` on a side branch carrying the same blob acquits nothing.
    #   A5  `.claude/.ai-dlc-applying` is absent -- the same withholding the SAFE-STOP arm applies:
    #       a stamp field that is ahead is not evidence the tree matching it is complete.
    #   A6  the copy is COMMITTED: HEAD:scripts/ai-dlc/<name> in the consumer is the same blob. A
    #       non-repository, an unborn HEAD or a dirty copy fails it.
    #
    # A2 AND A6 ARE BOTH NEEDED BECAUSE STEP 2'S WRITE HAS TWO POST-WRITE ORDERINGS a re-run can
    # land in, and each closes one. Stamp rewritten after the write: SK is now theirs and A2 fails.
    # Written but not yet committed, stamp still at the prior split: SK, A3 and A4 all still hold
    # for a script that held BASE content before this write, and only A6 sees that HEAD does not
    # carry the copy on disk. (A script that SK..theirs changes fails A3 in that ordering too, but
    # one whose base..SK change this very write delivered does not -- which is the A6 case.) A
    # stamp rewritten with the write LOST leaves the copy at base, so the arm's own `cur == theirs`
    # is false and the ordinary differential runs; nothing here is reached.
    #
    # THE MIRROR SITE IS the push's gate-record checker `self-update-fixtures.sh`'s pre-written
    # arm, which acquits on the RECORDED
    # `# skill-commit:` this gate wrote, with no shared helper on purpose -- the two sites answer
    # different questions and their conjunct sets differ. The runner refuses an ancestry key
    # because a refusal THERE is permanent for that record and a side-branch commit can hold
    # identical bytes; A4 is kept HERE because a gate refusal costs one deferred cycle, the
    # fail-closed direction this file takes everywhere. The runner carries no A6 because it reads
    # after step 2's commit; the gate reads the live tree and the live stamp, before or between.
    if gate_landed "$name" "$gi_cur_h"; then
      pl_s8="${pl_sk:0:8}"
      emit SELF-UPDATE-OK "$name" "landed by the prior self-update at ${pl_s8}: the consumer's committed copy of scripts/ai-dlc/$name is the blob that self-update wrote and ${pl_s8}..theirs does not change it, so this cycle's slice does not contain it. The differential is SKIPPED: a failure under theirs' new argv or under a sibling helper changed in base..theirs is caught by self-update-push.sh's own hook run as HOOK-REFUSED and the cycle is discarded"
      continue
    fi
    emit SELF-UPDATE-UNDECIDED "$name" "the consumer's copy of scripts/ai-dlc/$name is ALREADY at theirs while base..theirs changes it, so the differential would run this file against itself: cur and new are the same bytes, they agree by construction, and their agreement says nothing about whether the incoming version fails where the current one passes. This is what a gate re-run AFTER step 2 wrote the slice looks like. Take the verdict BEFORE the write, once, and do not re-run this gate to refresh a record. Treat as defer — a verdict that could not ask its own question must not read as OK."
    deferred=1
    continue
  fi

  # THE SAME REFUSAL, ASKED OF THE LIBRARY THAT SELECTED THE SCRIPT. The wrapper's own blob never differs, so the
  # test above cannot fire for it; a library already at theirs makes cur and new the same program just as well.
  # One such path a prior self-update did not land refuses. Where a prior self-update landed every one of them,
  # this cycle writes none and the script is OK; where it landed only some, the rest still differ and the
  # differential below has a question to ask.
  if [ -n "$sc_lib" ]; then
    lib_pre=""; lib_left=0
    while IFS= read -r lib_p; do
      lib_b="${lib_p#core/scripts/}"
      gate_input "scripts/ai-dlc/$lib_b" "$lib_p"
      gi_cur_h=""
      [ ! -f "$CONSUMER/scripts/ai-dlc/$lib_b" ] || gi_cur_h="$(git hash-object "$CONSUMER/scripts/ai-dlc/$lib_b" 2>/dev/null)" || gi_cur_h=""
      gi_th_h="$(git -C "$DIST" rev-parse -q --verify "${THEIRS}:$lib_p" 2>/dev/null)" || gi_th_h=""
      if [ -z "$gi_cur_h" ] || [ "$gi_cur_h" != "$gi_th_h" ]; then lib_left=1
      elif ! gate_landed "$lib_b" "$gi_cur_h"; then lib_pre="${lib_pre:+$lib_pre }$lib_p"; fi
    done < "$TMP/lib-mine"
    if [ -n "$lib_pre" ]; then
      emit SELF-UPDATE-UNDECIDED "$name" "the consumer's copy of ${lib_pre}, which scripts/ai-dlc/$name runs, is ALREADY at theirs while base..theirs changes it, so the differential would run the same program against itself. This is what a gate re-run AFTER step 2 wrote the slice looks like. Take the verdict BEFORE the write, once, and do not re-run this gate to refresh a record. Treat as defer — a verdict that could not ask its own question must not read as OK."
      deferred=1
      continue
    fi
    if [ "$lib_left" -eq 0 ] && gate_has_line "$HOOK_ASKS_NEW" "$name"; then
      # THE NEW HOOK STILL ASKS IT SOMETHING NEW: nothing behind it is written, so it is judged as any unwritten script is.
      sc_written=0; sc_lib=""
    elif [ "$lib_left" -eq 0 ]; then
      emit SELF-UPDATE-OK "$name" "landed by the prior self-update at ${pl_sk:0:8}: scripts/ai-dlc/$name is unchanged and the consumer's committed copy of ${sc_lib} is what that self-update wrote, so this cycle's slice contains none of it. The differential is SKIPPED: a failure it leaves unasked is caught by self-update-push.sh's own hook run as HOOK-REFUSED and the cycle is discarded"
      continue
    fi
  fi

  awk -F'\t' '$1 == "R" && !seen[$3]++ {print $3}' "$TMP/scan" > "$TMP/argvs" 2>/dev/null

  # AGREEMENT IS NOT A DIFFERENTIAL SIGNAL. This gate asks one question -- does the INCOMING
  # version fail where the CURRENT one passes, under the hook's own argv -- and two runs that return
  # the same code answer it with "no". An equal NON-ZERO is a failure that predates the pull: the
  # push wrapper `self-update-push.sh` runs the hook itself on the tree actually pushed and
  # reports it as HOOK-REFUSED (exit 3) without pushing, so this arm does not need to. Reading an equal pair as UNDECIDED instead refuses every pull touching a
  # script whose current run already fails, including one whose incoming version changes only a
  # comment.
  #
  # `rc_cur` 0 with a non-zero `rc_new` DEFERS: a version that newly starts failing under the
  # hook's argv is the case the gate exists for. Unequal non-zero codes are a real change nobody
  # can attribute, and are UNDECIDED.
  #
  # THE CURRENT SIDE IS TODAY'S PUSH. Where today's hook does not run this script with this argv
  # and read it (theirs' hook added or reshaped the step), or the consumer has no copy, today's
  # push is not refused by it: `rc_cur` is 0, and the incoming run alone answers. Running the
  # current copy under a question today's hook never asks read an equal non-zero as "predates the
  # pull" on a push that only theirs' hook refuses.
  sc_cur_argvs=""
  if [ "$HOOK" != "$HOOK_CUR" ] && [ -f "$HOOK_CUR" ]; then
    sc_cur_argvs="$(gate_argv_scan "$HOOK_CUR" "$name" | awk -F'\t' '$1 == "R" {print $3}')"
  fi
  # An UNWRITTEN script the consumer lacks: the hook's own existence test decides, and only a test
  # TIED TO THE RUN counts -- column 4 of each R row, which `gate_argv_scan` sets from the enclosing
  # `if [ -f <path> ]` block or a `[ -f <path> ] &&` on the run's own line. A test elsewhere in the
  # hook (`[ -f p ] || echo missing`) guards nothing. Guarded only when EVERY status-read run of the
  # script is; one unguarded run of a missing file fails the push, and the row says ABSENT.
  sc_guarded=0
  [ "$(awk -F'\t' '$1 == "R" && $4 != "guarded"' "$TMP/scan" | grep -c .)" -eq 0 ] && sc_guarded=1
  sc_v=OK; sc_d=""; sc_absent=0
  while IFS= read -r sc_a; do
    if [ "$cur_absent" -eq 1 ] || { [ "$HOOK" != "$HOOK_CUR" ] && ! gate_has_line "$sc_cur_argvs" "$sc_a"; }; then
      rc_cur=0
    else
      gate_run_side "$TMP/cur/scripts/ai-dlc/$name" "$sc_a"; rc_cur=$?
    fi
    if [ "$sc_written" -eq 1 ]; then
      gate_run_side "$sc_new" "$sc_a"; rc_new=$?
      sc_src="incoming${sc_lib:+ (scripts/ai-dlc/$name is unchanged; this pull changes $sc_lib behind it)}"
    elif [ "$cur_absent" -eq 0 ]; then
      gate_run_side "$TMP/cur/scripts/ai-dlc/$name" "$sc_a"; rc_new=$?
      sc_src="after-write (the consumer's own copy; this pull does not change it)"
    elif [ "$sc_guarded" -eq 1 ]; then
      rc_new=0
      sc_src="after-write (ABSENT on the consumer and unchanged by this pull; the hook's existence test skips the step)"
    else
      rc_new=127; sc_absent=1
      sc_src="after-write (ABSENT on the consumer and unchanged by this pull; the hook runs it unguarded, so the step fails)"
    fi
    sc_d="${sc_d:+$sc_d; }argv [${sc_a}] current ${rc_cur} ${sc_src} ${rc_new}"
    if [ "$rc_cur" -ne "$rc_new" ] && [ "$rc_new" -ne 0 ]; then
      if [ "$rc_cur" -eq 0 ]; then sc_v=DEFER
      elif [ "$sc_v" != DEFER ]; then sc_v=UNDECIDED; fi
    fi
  done < "$TMP/argvs"
  case "$sc_v" in
    OK)
      emit SELF-UPDATE-OK "$name" "run as the hook runs it (${sc_d}), the incoming version fails nowhere the current one passes. Equal codes are no differential signal: an equal NON-ZERO under the hook's own argv is a failure that predates this pull, refused by the push wrapper (self-update-push.sh, HOOK-REFUSED, exit 3) and not by this row." ;;
    DEFER)
      deferred=1
      if [ "$sc_absent" -eq 1 ]; then
        emit SELF-UPDATE-DEFER "$name" "ABSENT: the hook the push will run invokes scripts/ai-dlc/$name with its status read and no existence guard, the consumer has no copy, and this pull does not write one (${sc_d}). The push would fail on a missing script, not on theirs' copy of it. Fold the machinery slice into the gated apply, where the script can be restored or the step guarded."
      elif [ "$sc_written" -eq 0 ]; then
        emit SELF-UPDATE-DEFER "$name" "run as the hook the push will run asks it (${sc_d}), the consumer's OWN copy -- which this pull does not change, so it is what the push runs -- fails a step today's hook does not ask. Do NOT cut the self-update branch: fold the machinery slice into the gated apply."
      else
      emit SELF-UPDATE-DEFER "$name" "run as the hook runs it (${sc_d}), the INCOMING version fails where the current version exits 0 — the self-update would install a check that then fails its own push, on state that predates this pull. Do NOT cut the self-update branch: fold the machinery slice into the gated apply so the operator can fix the layer state and land machinery + rulebook on one branch."
      fi ;;
    *)
      deferred=1
      emit SELF-UPDATE-UNDECIDED "$name" "run as the hook runs it (${sc_d}), both versions exit non-zero with DIFFERENT codes, so the change is real and NOT attributable to this pull. Treat as defer — acting autonomously on an unattributable failure is what this gate exists to prevent." ;;
  esac
done < "$TMP/gating"

if [ "$deferred" -ne 0 ]; then
  emit SELF-UPDATE-DEFER "-" "at least one gating script defers; step 2 must not push. Fold the machinery slice into the gated apply."
  advise_safe_stop
  exit 0
fi
gate_sg_exit
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
sug_main "$@"
