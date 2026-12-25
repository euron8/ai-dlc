#!/usr/bin/env bash
# ledger-reverify.sh — re-verify OPEN push-candidate ledger entries against `theirs`,
# and flag the ones upstream has since absorbed as CLOSE-CANDIDATE for the operator.
#
# WHY THIS EXISTS. The push-candidate ledger (`_bmad-output/ai-dlc-update/push-candidate-ledger.md`)
# is the queue of consumer innovations upstream lacks and consumer-filed upstream defects.
# The pull APPENDS to it (SKILL.md step 8, "drain push_candidate extensions"), but nothing
# CLOSED it: when upstream adopts an entry, it stays open forever, re-surfaces every push
# arc, and may be re-pushed. Closing was hand-work — the reference consumer's three
# `ADOPTED UPSTREAM` closures landed in a separate commit 19 minutes after the pull, by a
# human remembering to check each entry against `origin/main`. An un-closed entry is
# invisible to every check; there was no CLOSE path at all (no `reconcile/*` even named the
# ledger).
#
# This is the ledger twin of `unregistered-drift.sh`'s `HARD-CORE-DRIFT-ABSORBED` and
# `layer-drift.sh`'s `EXTENSION-RETIRE-CANDIDATE`: both re-run a mechanical check against
# `theirs` and let the OPERATOR confirm. This one never blocks `apply` (a close touches no
# core and cannot lose data) and never edits the ledger — it reports, the operator annotates.
#
# THE CONVENTION (opt-in, one line per entry; the ledger stays prose). An entry may carry:
#
#   verify: theirs_lacks <core-rel-path> "<substr>"
#       The entry is an innovation upstream LACKS. Still live iff `theirs:<path>` still
#       lacks <substr>. If it now CONTAINS it → upstream absorbed it → CLOSE-CANDIDATE.
#   verify: theirs_has  <core-rel-path> "<substr>"
#       The entry is a defect present UPSTREAM. Still live iff `theirs:<path>` still has
#       <substr>. If it no longer does → upstream fixed it → CLOSE-CANDIDATE.
#   verify: sh <one-liner>
#       Escape hatch. Runs with $DIST/$BASE/$THEIRS/$CONSUMER/$THEIRS_TREE exported. Exit 0 =
#       the entry STILL reproduces at theirs (stays open); nonzero = it no longer does →
#       CLOSE-CANDIDATE. WHICH OF THE FIVE MAY BE READ AS A PATH is not a convention: see
#       FIVE EXPORTED VALUES below, and the refusal that enforces it.
#   verify: manual
#       No mechanical predicate exists for this entry — hand-review is the intent, not a
#       defect → HAND-REVIEW. This verb used to fall through to `unknown verify verb`, which
#       filed a deliberate declaration under the same banner as a typo.
#
# MARKDOWN FORMATTING IS TOLERATED, NOT REQUIRED. The ledger is prose an operator writes, so a
# receipt arrives code-formatted as often as not — `verify: theirs_lacks …` wrapped whole, or
# just the verb wrapped. Backticks and a trailing period are stripped from BOTH ends of the
# verb and from the end of the directive. A formatting slip must not change a verdict, and
# rejecting the habit outright would only move the failure from silent to loud without helping
# anyone. Do not write receipts to satisfy the parser; write them and let it cope.
#
# THE SUBSTRING IS LITERAL AND HAS NO ESCAPE MECHANISM. Backticks and quotes go bare inside the
# double quotes. An anchor carrying a backslash is refused as NEEDS-REVIEW rather than searched
# for literally, because the same spelling has meant a markdown escape in one entry and the
# defect text itself in another, and a literal search on the first shape reports a fixed entry
# as vacuous forever. Text that genuinely contains a backslash is anchored on a backslash-free
# neighbour or written as `verify: sh`. The refusal sits at the `theirs_*` parse site below.
#
# An entry with NO `verify:` line is left to hand-review, exactly as today — it is not
# emitted. An entry already annotated `ADOPTED UPSTREAM` is closed and skipped.
#
# PATH FALLBACK. `<core-rel-path>` is distribution-relative (`core/skills/…`,
# `core/scripts/…`, `core/fixtures/…`). Consumers routinely file it in their own INSTALL
# layout instead (`core/.claude/skills/…`, `core/scripts/ai-dlc/…`, `core/tests/fixtures/…`),
# which resolves at neither ref, so the substring is never compared and the entry reports
# NEEDS-REVIEW — indistinguishable from an entry whose claim is genuinely ambiguous. A
# never-run predicate reads exactly like a hand-review-by-design one.
#
# VACUOUS PREDICATES. A close is only trustworthy if the predicate's STILL-LIVE side was ever
# reachable. `theirs_has "<substr>"` closes when the substring is gone at theirs — but if the
# substring was never at BASE either, the predicate could never have reported STILL-LIVE. It
# was born closed, and no upstream change produced the verdict. Same in reverse for
# `theirs_lacks` on a substring present at both refs.
#
# The usual cause is an inverted verb: the author picks a substring naming the FIX they want
# ("fail-closed by default", "Check 3 and Check 4 real enforcers") and pairs it with
# `theirs_has`, which means the opposite. Measured on the reference consumer: SIX entries did
# exactly this, every one a live defect the run reported as absorbed. A confident wrong close
# is worse than a NEEDS-REVIEW, because a drain acts on it. Both refs are checked before any
# close is emitted; a predicate that could not have fired is reported, not obeyed.
#
# UNFALSIFIABLE PREDICATES — the third case, and the one two refs cannot decide. Both guards
# above fire on the CLOSE side: they run where a close would be emitted. An entry that never
# closes never reaches them. `theirs_lacks` on a substring absent from base AND theirs is
# exactly that entry — it reports STILL-LIVE on every pull, forever, including after upstream
# adopts the innovation, because the substring was never text upstream would write.
#
# It cannot be decided from base and theirs alone: absent-at-both is also the NORMAL state of
# a genuinely live entry. What separates them is whether the substring is a literal an
# ADOPTION would carry. SKILL.md step 3f already requires this — "anchor on a status name, a
# flag, a filename, a manifest row — something the fix cannot be written without" — and had
# no mechanism behind it. Measured on the reference consumer at v0.146.0: THIRTEEN entries
# violated the rule, two of them quoting the very strings this header names above as the
# canonical authoring error.
#
# So the CONSUMER's tree is read as a third ref. A token the fix cannot be written without
# exists in the consumer's own implementation of it; prose invented to describe the fix
# exists nowhere. Unreachable in all three → NEEDS-REVIEW, never STILL-LIVE.
#
# A proposal-only entry (upstream should add X; nobody has built it) legitimately has the
# substring nowhere — and for that entry `theirs_lacks` on invented wording IS the
# unfalsifiable case. It wants `manual`, or an anchor on a flag/filename the fix cannot
# avoid. Firing there is the check working, not a false positive.
#
# So: when a path does not resolve, retry ONCE by basename across the tree at `theirs`.
# Exactly one match → verify against it and say so in DETAIL. Zero or more than one → the
# old NEEDS-REVIEW. The set is DERIVED from the tree, never a hand-maintained consumer→dist
# prefix table: such a table is one more list to keep in sync, and the stale list becomes the
# bug. Ambiguity degrades to today's behaviour rather than guessing.
#
# BOTH ENTRY SHAPES CARRY A `verify:` LINE. A ledger entry is either a top-level
# `- **Title**` bullet or a `## SECTION-ID — title` heading; ledgers grow into the heading
# shape as entries acquire receipts too long to read as a bullet. The parser originally
# treated EVERY heading as a pure terminator — it flushed and cleared the label — so a
# `verify:` line inside a heading-shaped entry set the directive against an empty label and
# `flush()` dropped it. The detector emitted nothing and exited 0, which is byte-identical
# to "no entry has anything to close."
#
# Measured on the reference consumer: every entry filed after 2026-07-20 uses the heading
# shape, including the ONE entry that had adopted this convention at all. Upstream had
# already fixed that entry's defect; the closer stayed silent about it. A heading now OPENS
# an entry (after flushing the previous one, so the terminator semantics are unchanged).
#
# Usage:  ledger-reverify.sh <dist-repo> <base-sha> <consumer-root> <theirs-ref> [ledger-path]
#         (arg order matches unregistered-drift.sh)
# Output: TSV — STATUS<TAB>ENTRY<TAB>DETAIL
#   CLOSE-CANDIDATE  upstream absorbed the entry; the operator confirms and annotates.
#   NAMED-UPSTREAM   upstream's own history NAMES this entry's id. Emitted IN ADDITION to the
#                    receipt's verdict, never instead of it — see THE NAME IS THE THIRD SIGNAL.
#   NAMED-UPSTREAM-DOCS-ONLY  the same, but NO naming commit changes a path under core/ or
#                    templates/ that a consumer installs (a path inside a `core/fixtures/<name>/`
#                    carrying a `.dist-only` marker at theirs is not installed) or cuts a release
#                    (changes VERSION) (`named_reach`).
#   NAMED-UPSTREAM-OFF-SUBJECT  the naming set reaches code, but no naming commit (a release judged
#                    over its release span) changes any of the entry's own `theirs_has|theirs_lacks`
#                    receipt paths (`named_subject`). Never a close.
#   NAMED-UPSTREAM-SIBLING-ATTRIBUTED  a naming commit changes the entry's receipt file, but on
#                    every changed block of that file NONE of the entry's own receipt substrings
#                    is on a changed line while a SIBLING entry the same commit names in full has
#                    its receipt substring there (`named_sibling`). Never a close.
#   STILL-LIVE      the entry still reproduces at theirs; stays open (filtered from the report).
#   HAND-REVIEW      the entry declares `verify: manual` — no mechanical predicate by design.
#   NEEDS-REVIEW     the receipt itself is at fault, and the DETAIL names the cause by its
#                    prefix: `unresolved:` (malformed line, unresolvable path, empty sh, an sh
#                    one-liner that does not PARSE, unknown verb), `vacuous predicate:`,
#                    `unfalsifiable predicate:`, `mis-anchored predicate:`, `unreadable:` (git
#                    could not read the path or blob and could not confirm it absent), and
#                    `mid-line receipt:` (a real receipt the anchored grammar cannot see; the pass at
#                    the foot of this file). Hand-review, as an entry without a verify line
#                    would be.
#
#   INPUT-UNRESOLVED an ARGUMENT does not resolve — the consumer root is not a directory, or an
#                    explicitly-supplied arg-5 ledger path is not a readable file. Run-scoped,
#                    not entry-scoped: the ENTRY column carries the offending path. Nothing was
#                    re-verified, and this row exists because that state used to be spelled as
#                    zero rows and rc=0, which is how a clean corpus is spelled.
#
#                    Two of the three were literal prefixes the code emitted; `unresolved` was
#                    named in SKILL.md and nowhere in this file, spread across four sites that
#                    emitted four different unlabelled strings. So the mode could not be grepped
#                    or counted, and — once emit-report.sh started carrying DETAIL into the
#                    report — it would have reached the operator as the one cause with no name.
#                    Adding a mode means adding its prefix here; the count above is part of the
#                    contract SKILL.md states.
# Exit:   0 on every classified run. A classifier, not a gate — the caller decides, and a close
#         never blocks. 2 is a REFUSAL, never a verdict: the close grammar could not be lifted
#         (`CLOSE_AWK`), or a receipt's path tokens could not be split (`lr_refuse`), and rows
#         printed before it are partial. `emit-report.sh` renders any non-zero as DETECTOR-REFUSED.
#
# LOADABLE. Every top-level section is a `lr_main_*` function, run in file order by `lr_main` at the
# foot of this file; sourcing the file defines everything and runs nothing, which is how
# core/fixtures/ledger-reverify*/ ask a verdict in process. Run as a program it is unchanged.
lr_main_opts() {
set -uo pipefail
# GLOBBING OFF: every consumer path is read through consumer-read.sh, and an unquoted expansion
# (a receipt's token list, say) must never resolve names against the caller's cwd.
set -f
}

# ledger_entry_shape() — THE entry-boundary rule, from lib.sh. See that file for why it is not
# copied here: rotate's copy of this block drifted within one release.
# `${0%/*}`, not `dirname`: no fork. A slashless `$0` (`bash x.sh` from this directory) is `.` and
# `/x.sh` is `/`, which is what `dirname` answered.
lr_main_self() {
# `${BASH_SOURCE[0]}`, not `$0`: inside a function it names THIS file, which is `$0` whenever the
# file is executed and the subject's own path when a fixture sources it, where `$0` is the fixture.
case "${BASH_SOURCE[0]}" in */*) SELF="${BASH_SOURCE[0]%/*}"; SELF="${SELF:-/}" ;; *) SELF=. ;; esac
SELF="$(cd "$SELF" && pwd)"
}
lr_main_boot() {
. "$SELF/consumer-read.sh" || { echo "ledger-reverify: cannot source $SELF/consumer-read.sh" >&2; exit 2; }
# shellcheck source=lib.sh
. "$SELF/lib.sh" || { echo "ledger-reverify: cannot source $SELF/lib.sh" >&2; exit 1; }

# COMPUTED ONCE AND GUARDED, BECAUSE A REFUSAL MUST NOT BE SURVIVABLE. `ledger_close_awk` refuses
# when the close grammar is missing from ledger-reverify.sh, or no longer single-homed there.
# Interpolated straight into an awk program that refusal became an EMPTY string, awk then died on
# an undefined function, and this script exited 0 having emitted no rows -- a silent clean run,
# byte-indistinguishable from a corpus with nothing in it. MEASURED before this guard existed:
# rc=0 with 0 rows on the refusal path, against rc=0 with 1 row when the lift resolves.
CLOSE_AWK="$(ledger_close_awk)" || exit 2

# THE ENTRY-LINE CLOSE RULE, LIFTED FOR THE SAME REASON AND GUARDED THE SAME WAY. The mid-line
# receipt pass at the foot of this file asks "would this entry be skipped as closed", and that
# question has TWO predicates: the BODY rule above, anchored at the line start, and the ENTRY-LINE
# rule, deliberately unanchored because a boundary line carries its marker mid-line after the
# title. lib.sh records that a caller testing a boundary line with the body rule gets a predicate
# that is not merely wrong but INERT -- it answers "not closed" for every entry line ever passed
# to it, silently. Lifted rather than restated: this file OWNS the grammar, and a second spelling
# of it here would be the least defensible copy in the tree.
#
# SEPARATE FROM CLOSE_AWK, not appended to it, because `ledger-rotate.sh` and
# `warn-shadowed-local-validators.sh` interpolate CLOSE_AWK and rotate defines
# `ledger_entry_line_closes` itself -- concatenating both into one variable would define that
# function twice there, which is an awk error.
ELC_AWK="$(ledger_entry_line_close_awk)" || exit 2
}

# `--receipt-tokens`: print `SUBJECT<TAB><path>` for every consumer-relative path every OPEN entry's
# `verify: sh` receipt names, PRESENT OR NOT, by the same split `receipt_absent_subjects` applies,
# then exit 0. Decides nothing and runs no receipt. Its one shipped reader, emit-report.sh's retired
# verify cache, is gone; the reconcile-emit-report fixture still drives it.
lr_main_args() {
LR_TOKENS_MODE=""
if [ "${1:-}" = "--receipt-tokens" ]; then LR_TOKENS_MODE=1; shift; fi

DIST="${1:?usage: ledger-reverify.sh <dist-repo> <base-sha> <consumer-root> <theirs-ref> [ledger-path]}"
BASE="${2:?}"
CONSUMER="${3:?}"
THEIRS="${4:?}"

# NORMALIZED TO A PHYSICAL ABSOLUTE PATH, BECAUSE THE FORM OF THIS ARGUMENT IS PART OF EVERY
# `sh` RECEIPT'S PREDICATE — and the failure it produced is a FALSE CLOSE, the one verdict this
# file's header names as the direction that loses information permanently.
#
# FIVE EXPORTED VALUES, AND ONLY TWO OF THEM ARE PATHS.
#
#   $CONSUMER     a PATH. The consumer root, normalised absolute here.
#   $THEIRS_TREE  a PATH. A materialized tree of the distribution AT `$THEIRS` — see
#                 `theirs_tree()` below. It has NO `.git`, so `git -C "$THEIRS_TREE"` is wrong;
#                 to run git against the distribution use `git -C "$DIST" … "${THEIRS}:…"`.
#                 A RECEIPT USING IT OPENS WITH `[ -n "${THEIRS_TREE:-}" ] || exit 127;` —
#                 re-verification runs on the engine the consumer LAST INSTALLED, which does not
#                 export the value until the consumer pulls this release (and on that pull only
#                 under SELF-UPDATE-DEFER, an un-synced step 2 or a failed step-2 push, since a
#                 landed self-update runs this engine at step 3f), and an unguarded receipt
#                 there reads `/…`, exits non-zero and is scored as a CLOSE. The guard turns that
#                 into the 126/127 NEEDS-REVIEW every shipped engine already emits.
#   $DIST         NOT a path to read. It is the distribution repository handed to `git -C`, and
#                 the WORKING TREE under it sits at whatever the operator last checked out.
#   $BASE         a sha.
#   $THEIRS       a sha.
#
# THE `$DIST`-AS-A-PATH LINE WAS A CONVENTION WITH NOTHING BEHIND IT, AND IT PRODUCED A FALSE
# CLOSE. A receipt is an arbitrary `bash -c` string, so `$DIST/core/scripts/foo.sh` and
# `AI_DLC_PROJECT_ROOT="$DIST" bash …` are perfectly ordinary reads of the distribution's
# CHECKOUT — a tree under no obligation to be at `$THEIRS`. The row then says "no longer
# reproduces at theirs (<version>)" about a ref it never read. MEASURED on the reference consumer
# pulling 0.557.0 -> 0.564.0 with the distribution checkout three commits past theirs: of 28 `sh`
# receipts naming `$DIST`, 26 handed it only to `git -C` and 2 read it as a filesystem path —
# and BOTH of those flipped STILL-LIVE -> CLOSE-CANDIDATE in the same run, on fixes that had
# landed one release PAST the pull. The scarcity is the hazard: a rare form nobody audits, whose
# failure direction is the one this file's header names as permanent.
#
# So the claim is now ENFORCED rather than stated. A receipt that names `$DIST` anywhere other
# than as a `git -C` argument is refused as NEEDS-REVIEW `unresolved:` and never scored — the
# downgrade-never-create direction the `sh` guards above already use. A conforming receipt is
# byte-unchanged in verdict and in detail.
#
# `$CONSUMER` is normalised because its FORM is part of every `sh` receipt's predicate. Callers
# routinely pass `.`, which is a valid consumer root. A receipt whose CLAIM is about absolute-path handling
# then has its own subject handed to it in the wrong form — the two-arm predicate for
# `PC-S312-STRAYS-DOES-NOT-NORMALIZE-AN-ABSOLUTE-PATH` requires the relative path to pass and the
# absolute one to fail, and with `CONSUMER=.` the second arm receives `./docs/…`, which is still
# relative, so it passes too, the `&&` chain inverts and the entry reads CLOSE-CANDIDATE.
#
# MEASURED on the reference consumer at 0.300.0, `.` versus the absolute root, same refs, same
# ledger: 74 rows either way — the control that this is a targeted inversion and not a broken
# invocation — and exactly ONE row differs, that entry, CLOSE-CANDIDATE against STILL-LIVE.
#
# ABSOLUTE, NOT PHYSICAL — `pwd`, deliberately not `pwd -P`. The defect is relativeness; symlink
# resolution is a second change with its own blast radius, and it is not free: `$CONSUMER` is
# rendered verbatim into the reachability DETAIL an operator reads, and on macOS `-P` rewrites
# every root under `/var` as `/private/var`. Measured — with `-P` the fixture's own
# absolute-root run moved ten rows that have nothing to do with this fix, which is how a
# one-line correction acquires a regression surface. `ledger_top_dir()` below needs nothing from
# here either: it resolves BOTH sides with `pwd -P` itself, so its containment test is already
# self-consistent whatever spelling arrives.
#
# A `cd` that fails leaves `$CONSUMER` VERBATIM rather than empty: an empty consumer root would
# silently re-point every path at the process cwd, and the arm below reports the bad root by
# name instead.
_abs_consumer="$(cr_run "$CONSUMER" pwd 2>/dev/null)"
[ -n "$_abs_consumer" ] && CONSUMER="$_abs_consumer"

# ONE HOME for the conventional in-tree ledger path: it is both the default subject and the
# fallback the reachability exclusion derives from when arg 5 points somewhere else.
LEDGER_DEFAULT="$CONSUMER/_bmad-output/ai-dlc-update/push-candidate-ledger.md"
LEDGER="${5:-$LEDGER_DEFAULT}"
# THE LEDGER IS READ THROUGH consumer-read.sh AS A (root, relative path) PAIR. Under the consumer
# root it is relative to it; an arg-5 path elsewhere is read from `/` (absolute) or the cwd
# (relative), and consumer-read.sh still refuses a `..` or absolute relative part either way.
case "$LEDGER" in
  "$CONSUMER"/*) LEDGER_R="$CONSUMER"; LEDGER_P="${LEDGER#"$CONSUMER"/}" ;;
  /*)            LEDGER_R=/; LEDGER_P="${LEDGER#/}" ;;
  *)             LEDGER_R="$(pwd)"; LEDGER_P="$LEDGER" ;;
esac

# RSFX names WHICH receipt produced this row, and is empty for the single-receipt case so output
# is byte-identical to before for every entry carrying one. Appended here rather than at each call
# site: there are eight emit() calls across four verbs, and a suffix added to seven of them is a row
# an operator cannot attribute.
#
# DEFINED ABOVE THE BAIL BELOW, DELIBERATELY. The bail is the one place this tool reports without
# having parsed an entry, and a diagnostic printed through a second, hand-rolled printf is a
# second output grammar for the same reader.
RSFX=""
}
emit() { printf '%s\t%s\t%s\n' "$1" "$2" "$3$RSFX"; }

# A CALLER ERROR MUST NOT READ AS A CLEAN CORPUS.
#
# This was one unconditional line — `[ -f "$LEDGER" ] || exit 0` — and its INTENT is right: a
# consumer that never filed a candidate has no ledger and nothing to re-verify. But the exit was
# doing double duty. "Nothing to re-verify" and "I could not find what you named" produced the
# same silence and the same rc=0, and only the second is a caller error. SKILL.md step 3f calls
# this tool once and reads its rows; zero rows there reads as *every entry re-verified, nothing
# to close*.
#
# MEASURED at 0.300.0 against the reference consumer, three invocations, same tree, same moment:
#
#   bogus arg 5                    0 rows   rc=0   0 bytes of stderr
#   args swapped (consumer/theirs) 0 rows   rc=0   0 bytes of stderr
#   correct                       74 rows   rc=0
#
# TWO ARMS, BECAUSE ONE DOES NOT COVER THE MISTAKE THAT WAS ACTUALLY MADE. The obvious fix —
# warn when an EXPLICITLY-supplied arg 5 is unreadable — is silent on the swapped-args case,
# which is the case the filing calls the natural mistake: this tool takes consumer THIRD and
# theirs FOURTH while every sibling in `reconcile/` takes `<dist> <base> <theirs> <consumer>`,
# and `layer-drift.sh`'s own usage line is the opposite order. Swapping them puts a SHA in the
# consumer slot, `$LEDGER` is then the DEFAULT path under a root that does not exist, and an
# arg-5-only check never fires. So the consumer ROOT is checked on its own, unconditionally:
# a root that is not a directory is a caller error whichever ledger path was used, and it is
# also the case where every `sh` receipt silently resolves against the wrong tree.
#
# FALSE-POSITIVE SET, EMPTY BY CONSTRUCTION: every legitimate consumer root is a directory,
# including `.`, and `-d` follows symlinks.
#
# WHAT NEITHER ARM CAN SEE, stated rather than left to read as covered: a consumer root that IS
# a directory but is the wrong one — the distribution passed twice, say — has no ledger at its
# default path, and that is genuinely indistinguishable from a consumer that never filed a
# candidate. Deciding it would need a probe for the machinery home, which is a different claim
# from "the path you named does not exist".
#
# STILL EXIT 0. This is a classifier, not a gate, and its callers depend on that. The row IS the
# signal, and it goes to STDOUT — the same channel the zero was misread from. A warning on
# stderr would be correct and unread: `emit-report.sh` discards this tool's stderr, and its row
# filter is a denylist (`$1!="STILL-LIVE"`), so a status added here reaches the operator's report
# with no change there.
lr_main_input() {
if ! cr_test "$CONSUMER" -d .; then
  emit INPUT-UNRESOLVED "$CONSUMER" "unresolved: the consumer root is not a directory, so no ledger can be found under it and every 'verify: sh' receipt would resolve its paths against the wrong tree. This tool takes <dist> <base> CONSUMER <theirs> — consumer THIRD, theirs FOURTH — which is the opposite of every sibling in reconcile/. Check the argument order, then re-run. Nothing was re-verified; a zero row count here is not a clean corpus."
fi
# A ledger path consumer-read.sh REFUSES (rc 2: a `..` component in arg 5) is INPUT-UNRESOLVED,
# whichever path it is -- never the silent no-ledger exit.
_lr_lt=0; cr_test "$LEDGER_R" -f "$LEDGER_P" || _lr_lt=$?
if [ "$_lr_lt" -eq 2 ]; then
  emit INPUT-UNRESOLVED "$LEDGER" "unresolved: the ledger path is not a plain path (it carries a '..' component), so it was not read. Nothing was re-verified. Name the ledger by a path without '..', then re-run."
  exit 0
fi
if [ "$_lr_lt" -ne 0 ]; then
  if [ "$LEDGER" != "$LEDGER_DEFAULT" ]; then
    emit INPUT-UNRESOLVED "$LEDGER" "unresolved: the ledger path given as argument 5 is not a readable file. Nothing was re-verified. Correct the path, or omit argument 5 to use the conventional in-tree ledger, then re-run."
  fi
  # The genuine no-ledger case: the DEFAULT path, absent, under a real consumer root. Silent,
  # exactly as before — a consumer that never filed a candidate has nothing to re-verify.
  exit 0
fi
}

# --- BLOB MEMO: the same blob is read once per ENTRY, and there are few distinct blobs ------
#
# `theirs_show`, `base_show` and `theirs_has_path` are called from the per-entry loop, so their
# cost scales with the LEDGER's length while their distinct inputs scale with the number of
# SUBJECT PATHS the ledger names -- a much smaller set. MEASURED on the fixture's own seeded
# ledger, by xtrace over one invocation: 366 git calls, of which 170 `show` resolve to 9
# distinct blobs and 49 `cat-file -e` to 6 distinct paths. Two blobs were read 79 times each.
#
# A FILESYSTEM CACHE, NOT `declare -A`. The floor is bash 3.2, where an associative array is a
# parse error in some builds and a silent scalar in others; `S3` of
# `validate-shell-portability.sh` fails the push on one.
#
# LAZY, AND THAT IS NOT A MICRO-OPTIMISATION -- IT IS WHAT MAKES THE CLEANUP CORRECT. The single
# EXIT handler is `core_map_cleanup`, registered well below this point, and this file's header
# records that no second `trap` is registered anywhere. A `mktemp -d` HERE would leak its
# directory on every exit taken before that registration -- and the input-validation arms above
# take exactly those exits. Created on first use instead, which is necessarily after the trap.
#
# THE KEY IS BUILT WITH PARAMETER EXPANSION AND NOTHING ELSE, and the value is read with
# `$(<file)`. An `md5`, a `tr` or a `cat` per lookup is a fork per lookup, which is the cost
# being removed -- a memo that forks to answer is slower than the call it replaces. `%` is
# escaped BEFORE `/`, or the `/` escape would collide with a literal `%` already in a path.
#
# A MISS AND AN EMPTY BLOB ARE DIFFERENT STATES, and the status file is what separates them.
# `git show` of an ABSENT path writes nothing and exits non-zero; `git show` of an EMPTY blob
# writes nothing and exits 0. Keying "already cached" on the content file being non-empty would
# re-run the empty-blob case on every call -- the memo would silently do nothing for exactly
# the inputs it is there for. The status file is written LAST, so an interrupted fill reads as
# a miss rather than as a cached lie.
#
# batch 121: this memo used to be a PRIVATE copy of exactly this shape, defined in this file.
# lib.sh's `memo_show`/`memo_has_path`/`ai_dlc_memo_dir()` are now THE one home (I21 fails the
# push on a second definition) -- generalized to take `<dist>` explicitly so it serves every
# reconcile/*.sh, not just this one, and to prefer an orchestrator's shared cache directory
# (`AI_DLC_RECONCILE_MEMO`, exported by `emit-report.sh` for one whole render) over building a
# private one, which is what lets the same blob read by a SIBLING sub-detector process in the
# same render answer here instead of forking `git` again. `theirs_show`/`theirs_has_path`/
# `base_show` below are this file's own call-site spellings, adapted to lib.sh's `<dist,ref,path>`
# signature; nothing downstream of them changed.
theirs_show() { memo_show "$DIST" "${THEIRS}" "$1"; }
theirs_has_path() { memo_has_path "$DIST" "${THEIRS}" "$1"; }
base_show() { memo_show "$DIST" "${BASE}" "$1"; }

# absorbed_at <path> <substring> -> the VERSION where <substring> FIRST appeared in <path>
#
# The close rows used to say "upstream absorbed this at $TV", where $TV is VERSION at THEIRS —
# the tip being pulled, which has no relationship to when the substring arrived. Any absorption
# predating theirs was annotated with the wrong release, and that annotation is permanent: the
# ledger entry is the provenance of an upstreamed change, and retro and the §8.1 fan-in read it.
#
# Measured on the reference consumer: PC-S298's substring first appears at v0.144.0. The tool
# reported 0.147.0. A hand correction filed against it said 0.146.0, derived by sampling the
# three refs already loaded rather than walking the history — also wrong. Three releases apart,
# in a record nothing re-derives.
#
# Bounded to base..theirs deliberately. Searching all history would attribute a substring that
# was removed and later re-introduced to its ORIGINAL commit, which is a different claim than
# "the pull you are looking at absorbed it". Falls back to $TV when the search finds nothing —
# a relocated path, a rewritten line — because a close row with no version is worse than one
# with the tip's.
# release_containing <commit> -> the VERSION of the release that CONTAINS <commit>, or "" when
# no release does. Never reads the VERSION blob AT <commit>, and that distinction is the whole
# function.
#
# READING THE BLOB AT THE COMMIT IS WRONG FOR ONE OF THE TWO SHAPES THIS HISTORY CONTAINS, AND
# BOTH SHAPES EXIST -- do not generalise from either.
#
#   FIX-THEN-RELEASE. The fix lands while VERSION still holds the PREVIOUS number and the bump
#   arrives later in a separate release commit. Measured: `941021d` reads 0.372.0 at itself and
#   the bump to 0.373.0 lands in `e939a92`, after it. The blob read reports ONE RELEASE EARLY.
#
#   FIX-IS-RELEASE. The commit bumps VERSION itself. Measured: `93e05d3`, parent 0.101.0, at
#   0.102.0. The blob read is CORRECT here, and a forward walk that EXCLUDES the starting commit
#   overshoots to the next release -- the mirror-image defect, which upstream shipped once while
#   fixing the first one.
#
# So the walk is INCLUSIVE of the starting commit, expressed as "did this commit change VERSION
# against its first parent". That test is also merge-safe: a merge that brings a release in
# differs from its first parent and is correctly reported as belonging to that release, where a
# `--name-only` test would see a combined diff and report nothing.
#
# Reported by the graph consumer as PC-S334-ABSORBED-AT-READS-THE-VERSION-BLOB-AT-THE-FIX-COMMIT.
# Verified against all four shapes at 91ab1829: 941021d -> 0.373.0 (was 0.372.0), 93e05d3 ->
# 0.102.0 (not 0.103.0), the release commits e2d6989d/7ccd98e2 -> their own versions, and the
# merges ca4a0caf/b9309730 -> the release they merge.
#
# NO `| head -1`. Under `pipefail` a reader that leaves early makes the pipeline answer with the
# writer's EPIPE (I54/I54b); the first line comes off a variable instead.
release_containing() {
  local _c="$1" _rc
  [ -n "$_c" ] || return 0
  # `git diff --quiet <c>^ <c> -- VERSION` rather than comparing two blob reads: it asks the
  # question directly, it names the FIRST PARENT explicitly so a merge is judged against the
  # branch it advanced, and it leaves no `<commit>:VERSION` read in this file at all -- which is
  # the token the filing anchors on, because reading VERSION AT a commit is the defect itself.
  if ! ( git -C "$DIST" rev-parse -q --verify "${_c}^" ) >/dev/null 2>&1 \
     || ! ( git -C "$DIST" diff --quiet --no-textconv "${_c}^" "$_c" -- VERSION ) 2>/dev/null; then
    _rc="$_c"
  else
    _rc="$(git -C "$DIST" log --reverse --format=%H "${_c}..${THEIRS}" -- VERSION 2>/dev/null)"
    _rc="${_rc%%
*}"
  fi
  [ -n "$_rc" ] || return 0
  git -C "$DIST" show "${_rc}:VERSION" 2>/dev/null | tr -d '[:space:]'
}

absorbed_at() {
  local _c _v
  # `--text --no-textconv`: the pickaxe searches the TEXTCONV output when a driver is set (measured: a
  # string present in the raw blobs found no commit), and binary-attributed files only with --text.
  _c="$(git -C "$DIST" log --text --no-textconv -S"$2" --reverse --format=%H "${BASE}..${THEIRS}" -- "$1" 2>/dev/null | head -1)"
  [ -n "$_c" ] || { printf '%s' "$TV"; return; }
  _v="$(release_containing "$_c")"
  [ -n "$_v" ] && printf '%s' "$_v" || printf '%s' "$TV"
}

# THE NAME IS THE THIRD SIGNAL, AND IT IS THE ONLY ONE THE WORDING CANNOT DEFEAT.
#
# Every predicate above tests the RECEIPT. That is exactly the wrong instrument when the
# receipt is the thing at fault, because a receipt can be structurally incapable of ever
# closing, and then the entry reports a confident verdict forever. Two shapes do it:
#   - anchored on a token present BEFORE and AFTER the fix, so `theirs_has` never flips;
#   - an INVERTED VERB — `theirs_has` naming the FIX text, so absorption reads as still-live.
# And `verify: manual` has no mechanical predicate by design, so it reports HAND-REVIEW on
# every pull until a human happens to look.
#
# But an upstream commit that lands a consumer's entry NAMES the entry's id in its message.
# That token is not paraphrasable: it is the join key the ledger, the report and the §8.1
# fan-in already use. So ask the history directly.
#
# MEASURED on the reference consumer, 51 heading labels / 37 id-shaped / 4 named:
#   PC-S296-…-LAST-MATCH-WINS      NAMED at v0.153.0 and only PARTLY absorbed — that commit
#                                  anchored the match to a line start, closing the prose-mention
#                                  arm, while the entry's own subject (the scalar `directive=`)
#                                  stayed live until the accumulation fix below. Its receipt
#                                  anchors `directive=substr(`, present at both refs.
#   PC-S297-…-PM-AC-PRECISION      NAMED, NOT absorbed — the commit names it in passing; the
#                                  requirement is still absent from pm.md at theirs
#   PC-S300-…-SECOND-SKILL         absorbed by the v0.172.0 drain; `verify: manual`
#   PC-S303-…-FIVE-OF-TEN-SUBTREES NAMED to REFUTE it — the five-root scan set is a reviewed I12
#                                  exemption, not an oversight; `verify: manual`
# All four are TRUE POSITIVES **as namings**, which is all this status claims; the other 33
# id-shaped labels emit nothing, the control that this discriminates rather than rubber-stamps. Four
# of four were invisible to every other predicate here.
#
# ADJUDICATED AFTERWARDS, AND THE SPREAD IS THE WARNING: of the four, ONE was an absorption
# (PC-S300), one a split, one a passing mention, one an explicit refutation. The author of this
# status recorded all four as absorbed in the same release that shipped it — misled by the verb
# the status was originally named for, three lines below the sentence insisting it says NAMES.
# That is why the status is named for what it observes, not for a verdict it cannot reach: the
# original name asserted an outcome only the operator can determine, and it fooled its own author
# before it reached a single operator. Read a row here as "upstream's history mentions this id",
# nothing more, and go read the commit.
#
# EMITTED IN ADDITION TO THE RECEIPT'S VERDICT, NEVER INSTEAD OF IT. Replacing the row would
# hide the fact that the receipt needs re-anchoring, and `STILL-LIVE` + `NAMED-UPSTREAM` on one
# entry is the highest-value pair this tool can print: it says the entry is absorbed AND its
# receipt is wrong. Suppressing either half loses one of those two facts.
#
# IT SAYS "NAMES", NOT "ABSORBED", AND NEVER AUTO-CLOSES. A commit can name an id to record
# that it was REJECTED, split, or superseded. The operator adjudicates; SKILL.md already
# restricts closing to `CLOSE-CANDIDATE` rows, so this status is non-closable by construction.
#
# UNBOUNDED TO THEIRS — deliberately NOT `BASE..THEIRS` like absorbed_at() above. The two
# searches answer different questions. A SUBSTRING can be removed and re-introduced, so
# attributing it across all history would claim the wrong release; that is why absorbed_at is
# bounded. An ID is written once, in the commit that lands the entry, and never re-added. Worse,
# the measured absorptions above predate the pull's own base: bounding this to base..theirs
# would fire the signal on exactly one pull and then go silent forever if the operator missed
# that pull — turning the one un-defeatable signal into the easiest one to lose. The entry still
# being OPEN is the delta; the name is the state.
#
# ID-SHAPE GUARD, NOT A BARE `--grep`. A label is whatever precedes the first " — " outside a parenthetical, and for a
# malformed bullet that is its whole prose first line (see the extractor below, which keeps such
# a label deliberately). Feeding prose to `--grep` matches unrelated commits by common words.
# Measured: 37 of 51 labels are id-shaped; the 14 excluded are section headings
# (`Open`, `Re-verification pass`, `push_candidate: true extensions (by source)`) and one
# retained-copy heading — none of them an entry a commit could land.
#
# `tail -1`, NOT `--reverse | head -1`. git log is newest-first, so the last line is the FIRST
# commit to name the id. The `head` form makes git the writer into a pipe a reader abandons
# early — the SIGPIPE-under-pipefail defect this file's all_present() carried, and there is no
# reason to re-import it for the sake of a flag.
# THE FULL SLUG IS NOT THE FORM UPSTREAM WRITES, AND THIS JOIN ONLY EVER ASKED FOR THE SLUG.
#
# MEASURED on the reference consumer's ledger against upstream at 0.328.0: 128 entries, and the
# full-slug search finds **20**. Upstream's commit subjects and CHANGELOG cite the SHORT form
# `PC-S<n>` -- 20 of the 29 distinct prefixes appear in its history -- so the slug search misses
# every absorption that was cited the normal way. Among the misses were the three entries this
# consumer filed and upstream had just fixed: PC-S320, PC-S326, PC-S327.
#
# WHY THIS MATTERS MORE THAN A MISSED ROW. NAMED-UPSTREAM is the THIRD SIGNAL -- the one that is
# supposed to fire when a receipt is wrong. On the one entry whose receipt WAS wrong, the backstop
# was silent too, for an unrelated reason. Two independent instruments, both blind, and the
# agreement between them read as confirmation. Filed by that consumer as PC-S328.
#
# THE NAIVE FIX IS WRONG AND THE MEASUREMENT SAYS SO. Matching the bare prefix would attribute one
# commit to every entry the sprint filed: of the 20 cited prefixes, **11 are shared by two or more
# ledger entries** and only **9 identify exactly one**.
#
# AND THE BARE PREFIX IS NEVER ATTRIBUTED TO AN ENTRY, NOT EVEN WHEN IT LOOKS UNIQUE. A fallback
# used to attribute the short id when it "named exactly one entry", which made the row a function
# of HOW MANY ENTRIES the consumer still holds -- and the count that made it honest had to reach
# into the rotation archive, because counting the live ledger alone let a routine rotation UNLOCK
# an attribution that was correctly withheld. A row that changes when sprint history is deleted is
# the defect the operator ruled out: "if someone deleted all of graph consumer's sprint history,
# it should not matter whatsoever." Without the archive the fallback is falsely confident, and
# removing it gives the same answer either way. So `named_absorbed` asks the full slug only, and a
# bare-prefix citation is reported by `named_ambiguous` as one prefix-keyed row attributed to NO
# entry, whatever the count. The count it prints is of OPEN entries in the live ledger, the same
# set the verdict loop reads: annotating an entry closes it and rotating it moves a closed entry,
# so neither step, and no archive, can move that number or the row it sits in.

# named_cited_filter <shas> <fixed-needle> <short-prefix> -> the RESIDUE: the shas, in input order,
# whose message still names the id once every canonical NOT-DISCHARGED line is stripped.
#
# THE PRODUCER-SIDE FORM, AND WHY A JOIN OVER MESSAGES NEEDS ONE. A distribution release that
# cites an entry it did NOT discharge -- a rejection, a cross-reference, an entry discharged by
# another route -- carries the id on its own body line, column 0, exactly
#
#     Not-discharged: PC-S<n>            or            Not-discharged: PC-S<n>-<SLUG>
#
# no backticks, no bullet, never the subject. Before this form existed the message search could
# not tell such a citation from a fix: `b3debba3` cited PC-S308 with the true sentence
# "discharged by an archived entry and cited by no release commit until now", touched six core/
# paths, read NAMED-UPSTREAM, and the consumer closed the entry on it. The form is the one channel
# the writer controls; nothing in a historical message is rewritten, so this is forward-only.
#
# ALL canonical lines are stripped, every id's, not only this one's: a longer-slug sibling's form
# line would otherwise keep a shorter id present as a substring. What survives is tested with the
# SAME predicate as the query that produced the set -- a fixed substring for the slug walk, the
# anchored short-id ERE for the prefix walk -- because a fixed-substring test at a prefix site
# re-imports the `PC-S3021` defect the prefix walk's own comment in `named_ambiguous` documents.
#
# THE GRAMMAR IS PAIRED, BYTE FOR BYTE, WITH ARM F OF scripts/validate-release-version.sh, which
# refuses a near-miss spelling in a release range. The engine ships to consumers and that validator
# does not, so the two copies cannot be one file; change both or neither.
#
# ONE git CALL FOR THE WHOLE SET, `--no-walk=unsorted` so the residue keeps the caller's
# newest-first order. Records are opened by a \001 byte rather than NUL: BSD awk truncates a line at
# a NUL (measured: `\0aaa` read as an empty header). \001 appears in 0 of 2001 messages on the
# distribution's main, and arm F of validate-release-version.sh refuses a release message carrying
# one, because a message that did could forge a record boundary here.
#
# FAILS TOWARDS THE OLD KIND. This runs inside the caller's `$( )`, where `lr_refuse` cannot end
# the run, so a git or awk failure returns the UNFILTERED set -- the rows this file produced before
# the form existed -- never an empty one, which would manufacture a CITED-ONLY row from a tool error.
named_cited_filter() {
  local _out
  [ -n "$1" ] || return 0
  _out="$(printf '%s\n' "$1" | git -C "$DIST" log --no-walk=unsorted --stdin --format='%x01%h%n%B' 2>/dev/null \
    | LR_N="$2" LR_P="$3" LC_ALL=C awk '
    function flush() { if (h != "" && keep) print h }
    BEGIN { n = ENVIRON["LR_N"]; p = ENVIRON["LR_P"]; re = p "([^0-9A-Za-z_.-]|[.]([^0-9A-Za-z_-]|$)|$)" }
    substr($0, 1, 1) == "\001" { flush(); h = substr($0, 2); keep = 0; next }
    $0 ~ /^Not-discharged: PC-S[0-9]+(-[A-Za-z0-9_.-]+)*$/ { next }
    (p == "" && index($0, n)) || (p != "" && $0 ~ re) { keep = 1 }
    END { flush() }')" || { printf '%s\n' "$1"; return 0; }
  printf '%s\n' "$_out" | grep . || true
}

# A LABEL IS ASKED ABOUT ONLY WHEN IT *IS* AN ENTRY ID: it must be form (a), (b) or (c) of `label_entry_id`
# below (the bare id itself, the id followed by one trailing parenthetical, or the id closed by one
# punctuation mark), built on `ledger_entry_id()`,
# the shared rule from lib.sh, asked through awk exactly as the `manual` dispatch below asks it. No
# local restatement of the character class. Both naming guards used to carry one -- `[A-Z0-9-]`,
# the narrow spelling lib.sh widened for `_` and `.` -- and it went blind on the widened forms.
# Measured on a scratch clone of the reference consumer at its 0.777.0 reconcile branch: an open
# `PC-S317-3.2-...` entry, named by one distribution release commit, got NO NAMED-UPSTREAM-family
# row; its two dash-only siblings named by the same commit closed. WIDENING THE CLASS INSTEAD IS
# WRONG IN THE OTHER DIRECTION: it admits a RECEIPTED prose label such as `validate-ci-gates.sh`
# (lowercase, a dash, a dot), which `git log -F --grep` then matches by its words, and a receipted
# all-caps heading. Equality with the shared rule admits every id lib.sh admits and nothing else.
#
# EMPTY IS REFUSED HERE, NOT LEFT TO THE CALLER: `ledger_entry_id("")` is "" and "" equals "", so
# an unguarded equality accepts the empty label. One line only, so a stray second line cannot vote.
# Each caller runs a FORK-FREE `PC-*|BL-*` prefix refusal before this, so a prose label never pays
# the awk fork; that is a prefix test, not a second copy of the class.
#
# EQUALITY ALONE WAS BLIND TO THE WHOLE LIVE LEDGER OF THE REFERENCE CONSUMER. Its entries are
# filed as `## <ID> (filed <date>, <context>)`, and the label keeps that parenthetical, so the label
# never equalled its id and neither naming function asked `git log` anything. Measured on that
# consumer's live ledger with the shipped extraction: 9 of 9 id-keyed labels carry the suffix and 0
# equal their id, so a release naming such an entry by its full slug produced no row at all. So
# the rule takes ONE more form, and the id it PRINTS is what every later query uses:
#   (a) the label IS `ledger_entry_id(label)` -- the equality, unchanged;
#   (b) the id, then blanks, then ONE balanced parenthetical with no parenthesis inside it, and
#       nothing after it;
#   (c) the id, then ONE closing mark -- a run of `.`, a single `:`, or an em dash after optional
#       blanks -- optionally followed by the form-(b) parenthetical, and nothing after it
#       (`<ID>.`, `<ID>:`, `<ID> —`, `<ID>. (filed <date>)`). The mark is MANDATORY: an optional one
#       would make (c) a second copy of (b), and a mutant removing (b) would then change nothing.
# A label filed with its bold closed by punctuation (`- **<ID>.** …`, `- **<ID> —** …`) used to get no
# NAMED-UPSTREAM-family row while the same id unpunctuated got one. The trailing `.` is dropped by
# `ledger_entry_id()` itself (lib.sh), which keeps the dot out of the id the queries use; (c) is what
# lets the label through here, so `.` needs BOTH, and `:` and the em dash need (c) alone. The em dash
# is a literal alternative, never a bracket class: it is multibyte and a C-locale class splits it.
# A column-0 bare bold `**<ID>:**` never reaches (c): lib.sh's bare-bold shape rule requires the bold
# span to hold the id and nothing else, so that line is not an entry boundary at all.
# Everything else is refused as before: prose after the id (`<ID> and BL-12 prose`, `<ID>: note`,
# `<ID>. prose`), two closing marks (`<ID>.:`), any other punctuation (`<ID>;`, `<ID>,`), two
# parentheticals, an unclosed one, text after it. (b) and (c) are ALSO refused when the id is a bare
# sprint prefix (`PC-S<n>`): `PC-S<n> (retro)` names no entry, and asking `git log` for the prefix
# would hand it the attribution `named_ambiguous` exists to withhold. A bare `## PC-S<n>` heading is
# form (a) and is asked exactly as before. The id is anchored at the label's start by
# `ledger_entry_id`, so a label cannot borrow an id that appears later in it.
#
# THE LABEL ITSELF IS NOT CHANGED: the row's ENTRY column still prints the full label, which is the
# join key of every reader of these rows. Only the id handed to the queries is bare.
#
# ONE AWK FUNCTION, TWO READERS: `label_entry_id` below, and the `xrcpt` staging pass, which keys
# `named_sibling`'s entries on the same bare id so a sibling named by its slug is found.
label_entry_id_awk() {
  printf '%s\n' 'function label_entry_id(label,   id, r) {
  if (label == "") return ""
  id = ledger_entry_id(label)
  if (id == "") return ""
  if (label == id) return id
  if (id ~ /^PC-S[0-9]+$/) return ""
  r = substr(label, length(id) + 1)
  if (r ~ /^[ \t]+\([^()]*\)$/) return id
  if (r ~ /^(\.+|:|[ \t]*—)([ \t]+\([^()]*\))?$/)
    return id
  return ""
}'
}
label_entry_id() { # <label> -> the bare id on stdout, rc 0 iff the label is form (a), (b) or (c) above
  printf '%s\n' "$1" | LC_ALL=C awk "$(ledger_entry_awk)$(ledger_entry_id_awk)$(label_entry_id_awk)"'
    NR == 1 { out = label_entry_id($0) }
    END { if (NR == 1 && out != "") { print out; exit 0 } exit 1 }'
}

named_absorbed() { # <label> -> "<n> <sha>,<sha>,... <code|docs|cited>" if upstream's history names its full slug, else ""
  local _id="$1" _hits _all _list _n
  case "$_id" in
    PC-*|BL-*) : ;;
    *) return 0 ;;                            # not id-shaped: prose label, nothing to ask
  esac
  case "$_id" in
    *-*) : ;;
    *)   return 0 ;;                          # a single word is not an id
  esac
  _id="$(label_entry_id "$_id")" || return 0    # not the shared id rule: prose label, nothing to ask
  # THE WHOLE MATCH SET, NOT ONE COMMIT OF IT. This was `| tail -1` -- the OLDEST commit whose
  # MESSAGE names the id -- and the row then reported that commit's version as the absorbing
  # release. Naming is not absorbing: a commit naming an id to record a rejection, a split, a
  # plan or a LEDGER DRAIN matches identically to one that landed the fix. Reported as
  # PC-S334-NAMED-ABSORBED-JOINS-ON-THE-OLDEST-MESSAGE-MENTION.
  #
  # RE-DERIVED HERE, not transcribed from the filing, because the filing's own copy of this
  # figure was wrong twice before it was right: `e939a92` names 29 ids in its message; joining
  # each against the row of `docs/reviews/graph-ledger-adjudication-data/final-disposition.tsv`
  # whose id column contains it, and comparing the adjudicated version to the one this join
  # would have reported, gives comparable 25, AGREE 2, DISAGREE 23, no comparable verdict 4, no
  # disposition row 0. Control in the same run: an impossible id appears 0 times in that
  # message. The `ALREADY-FIXED-<sha>` verdict form has to be forward-walked to a release or it
  # misbuckets as incomparable -- which is how the filing's second count came out at 22 of 24.
  #
  # So this reports WHAT IT KNOWS -- how many commits name the id, and WHICH ONES -- and stops
  # electing any of them. The `tail -1` defence a few lines up argued SIGPIPE, which is real and is
  # orthogonal: the list comes off a variable here, so no pipe is abandoned either way.
  #
  # EVERY SHA, NOT THE TWO ENDS. Reporting "newest X and oldest Y" replaced one election with two,
  # and the two ends are the WORST pair to elect: the oldest mention of an id is the commit that
  # FILED it, or a plan, or the withdrawal that disowns it, and the newest is the rotate or docs
  # commit written after the fix landed. The absorbing commit sits in the MIDDLE and was never
  # shown. Reported by the reference consumer as
  # PC-S339-WITHDRAWAL-COMMIT-BECOMES-THE-NEW-ATTRIBUTION, which named the withdrawal case; the
  # measured population is wider than that filing.
  #
  # MEASURED over that consumer's 65 live ledger ids against this distribution's history: 21 have
  # at least one naming commit, 12 have more than one, and in 5 of those 12 NEITHER advertised end
  # is a `fix`/`feat` commit -- both are docs, chore or merge commits. Control in the same run: an
  # impossible id returns 0 commits. So on 5 of 12 the operator was handed two commits and neither
  # was the answer, with no signal that more existed.
  #
  # THE LIST IS BOUNDED AND THAT WAS MEASURED, NOT ASSUMED. Max n over that live ledger is 4; the
  # largest seen anywhere, in the archive, is 5. An id is written once in the commit that lands the
  # entry and re-cited only by the release that fixes it and the docs commit that rotates it, so n
  # tracks an entry's lifecycle and does not grow with the corpus.
  #
  # SHAS, NOT SUBJECTS. `emit()` is a THREE-FIELD TSV row on one line, and a commit subject may
  # contain a tab. A sha cannot, so the list cannot corrupt the row that carries it.
  _hits="$(git -C "$DIST" log -F --grep="$_id" --format=%h "$THEIRS" 2>/dev/null)"
  # THE CITED-ONLY SPLIT, before anything is counted or reached. `_all` is every commit naming the
  # id; `_hits` becomes the residue -- the ones still naming it once canonical `Not-discharged:`
  # lines are stripped (see `named_cited_filter`). A slug named only in the form is a CITED-ONLY
  # row, not a miss. A slug named NOWHERE returns empty here, and the bare-prefix question goes to
  # `named_ambiguous`, which never attributes it (see THE BARE PREFIX IS NEVER ATTRIBUTED above).
  _all="$_hits"
  _hits="$(named_cited_filter "$_all" "$_id" "")"
  [ -n "$_all" ] || return 0
  # EVERY NAMING COMMIT CITES THE ID IN THE NOT-DISCHARGED FORM. Reported, with the full list, as
  # its own kind (`cited`), never as nothing: the citation is still a fact the operator may need --
  # it can record a rejection, a withdrawal or a split -- and dropping the row would delete it.
  if [ -z "$_hits" ]; then
    _n="$(printf '%s\n' "$_all" | grep -c . 2>/dev/null || true)"
    printf '%s %s cited' "${_n:-1}" "$(printf '%s\n' "$_all" | tr '\n' ',' | sed 's/,$//')"; return 0
  fi
  _n="$(printf '%s\n' "$_hits" | grep -c . 2>/dev/null || true)"
  # Newest-first, which is `git log`'s own order and therefore the order the operator reads them
  # in. No end is privileged: the list is emitted whole and the caller elects nothing.
  #
  # `tr`, NOT A SHELL LOOP OVER $_hits. The query above asks for `%h`, so the shas are already
  # abbreviated and joining them costs one fork instead of one PER NAMING COMMIT. The loop this
  # replaces also carried a latent trap: `for _h in $_hits` word-splits under bash and does NOT
  # under zsh, where it would iterate once over the whole newline-joined string, hand that to
  # `rev-parse`, and return an EMPTY list with no error.
  _list="$(printf '%s\n' "$_hits" | tr '\n' ',' | sed 's/,$//')"
  printf '%s %s %s' "${_n:-1}" "$_list" "$(named_reach "$_hits")"
}

# named_reach <newline-separated shas> -> `code` when at least one of them changes a path under
# `core/` or `templates/` or changes `VERSION`, `docs` when none does. A path inside a
# distribution-only fixture (`core/fixtures/<name>/` marked `.dist-only` at THEIRS) does not count.
#
# A COMMIT THAT CHANGES NOTHING A CONSUMER INSTALLS CANNOT HAVE ABSORBED A CONSUMER DEFECT ON ITS
# OWN. `core/` and `templates/` are the two trees `install.sh` copies into a consumer, and `VERSION`
# marks the release that carries them; a commit touching none of the three is a plan, a review or
# a ledger drain that MENTIONS the id. Measured against
# this distribution's history for the reference consumer's live ledger: PC-S295's only naming
# commit is a `docs(plan):` commit with one file changed and zero `core/` paths, and it read as
# NAMED-UPSTREAM -- the signal a pull session reads as "upstream took it". Control in the same
# derivation: PC-S340-VALIDATE-SPAWN-LEDGER resolves three commits, two of them touching `core/`.
#
# THE KIND CHANGES, THE ROW STAYS. The caller emits `NAMED-UPSTREAM-DOCS-ONLY` with the same full
# sha list, never nothing: a docs-only naming is still a fact the operator may need (it can record
# a withdrawal), and a fix that dropped the row would delete the signal rather than qualify it.
#
# WHAT THIS DOES NOT DECIDE, stated so the kind is not over-read. A commit that touches `core/`
# can still merely MENTION an id -- a release citing an entry it discharged by some other route --
# and that commit passes this predicate. Whether a commit changed the entry's OWN subject is asked
# separately, by `named_subject`, over the entry's receipt paths -- and even a `touched` answer there
# means "changed the receipt's file", never "absorbed it". So `code` means "could have absorbed it",
# never "did".
#
# FAILS TOWARDS THE OLD KIND. `-m` lists a merge commit's files against each parent (without it a
# merge lists none and would score as docs-only). If the listing itself fails, the answer is
# `code` -- the row it produced before this predicate existed -- never `docs`, which would demote a
# real absorption on a git error.
named_reach() {
  local _files
  # `--no-renames`, because a RENAME LISTS ONLY ITS DESTINATION. `git mv core/scripts/b.sh
  # core/fixtures/<dist-only>/b.sh` deletes an installed script, and with rename detection on (the
  # default) the listing carried only the dist-only path, which the filter below drops -- the
  # commit then read docs-only. Without detection a rename is a delete plus an add, both listed.
  # `core.quotePath=false`, because a C-quoted non-ASCII path opens with `"`, not `core/`, so the
  # prefix test below scored an installed `core/scripts/café.sh` docs-only.
  _files="$(printf '%s\n' "$1" | git -C "$DIST" -c core.quotePath=false log --no-walk --stdin -m --no-renames --name-only --format= 2>/dev/null)" \
    || { printf 'code'; return 0; }
  # A NAMING COMMIT THAT CHANGES `VERSION` IS A RELEASE, and the release is what a consumer pulls.
  # This distribution's own convention: the release commit names the id and touches only
  # CHANGELOG.md and VERSION, while its parent carries the core/ fix and names nothing. Without
  # this arm that release read docs-only. Measured on the reference consumer's archive with its
  # close annotations stripped: at least 6 of 32 docs-only rows were named by such a release, and
  # the version it cut is the one the consumer had annotated ADOPTED UPSTREAM. `$( )` strips the
  # trailing newline, so the list is wrapped on both sides before the whole-line match.
  case "
$_files
" in
    *"
VERSION
"*) printf 'code'; return 0 ;;
  esac
  # A DISTRIBUTION-ONLY FIXTURE IS UNDER `core/` AND IS NOT INSTALLED. `install.sh` copies every
  # `core/fixtures/<name>/` EXCEPT one carrying a `.dist-only` marker, so a commit touching only such
  # a fixture changes nothing a consumer receives -- and the `core/` prefix test below scored it
  # `code`. Those paths are dropped before that test, against `$LR_DIST_ONLY`, the marker set read
  # at THEIRS once in the main shell (see its derivation). A SHIPPING fixture keeps scoring `code`:
  # it is installed. If the filter itself fails the answer is `code`, the direction this function
  # already fails towards.
  #
  # THE SET IS NEWLINE-SEPARATED AND SPLIT ON NEWLINES, because a fixture name may carry a space: a
  # set joined and split on " " turned `sp ace` into the keys `sp` and `ace`, so the real dist-only
  # fixture kept scoring `code` and a SHIPPING fixture named `sp` was demoted. Passed through
  # ENVIRON, not `-v`, which processes escapes in the value.
  #
  # `LC_ALL=C`, because the listing is raw bytes: under a UTF-8 locale BSD awk aborts on a name that
  # is not valid UTF-8 (`towc: multibyte conversion failure`), and the abort reads as `code`.
  if [ -n "$LR_DIST_ONLY" ]; then
    _files="$(printf '%s\n' "$_files" | LR_D="$LR_DIST_ONLY" LC_ALL=C awk '
      BEGIN { n = split(ENVIRON["LR_D"], a, "\n"); for (i = 1; i <= n; i++) if (a[i] != "") drop[a[i]] = 1 }
      /^core\/fixtures\// { f = substr($0, 15); sub(/\/.*/, "", f); if (f in drop) next }
      { print }')" || { printf 'code'; return 0; }
  fi
  case "
$_files" in
    *"
core/"*|*"
templates/"*) printf 'code' ;;
    *) printf 'docs' ;;
  esac
}

# named_subject <label> <comma-separated residual shas> -> sets NS_STATE and NS_PATHS in the MAIN
# shell (it is never called inside `$( )`, so the globals survive). NS_STATE is one of
#   touched  at least one naming commit -- span-expanded when it is a release -- changes at least
#            one of the entry's receipt paths: the row stays NAMED-UPSTREAM;
#   off      the entry has a resolved, non-empty subject set and NO naming commit (span-expanded)
#            changes any path in it: the row becomes NAMED-UPSTREAM-OFF-SUBJECT;
#   old      no decision -- the entry has no path receipt, a receipt path is unresolvable, or a
#            listing or staging step failed. The caller keeps the kind it emitted before this
#            predicate existed.
# NS_PATHS is the subject set as the row SHOWS it, joined by "; ": a path present at theirs as
# written, a basename-resolved path as "<written> resolved by basename to <dist path>".
#
# THE THIRD CLASS `named_reach` CANNOT SEE. A release that changes core/ and names an id it did not
# discharge (it cross-references the entry, or records that an archived entry discharged it) reads
# `code` there, and the row then read NAMED-UPSTREAM -- the kind a pull session reads as "upstream
# took it". The datum that separates it is the entry's OWN SUBJECT: the paths its `theirs_has` /
# `theirs_lacks` receipts test. A naming set that reaches code and changes NONE of those paths is
# reported as its own kind, with every sha, and is never a close.
#
# THE SUBJECT SET is the union of every `theirs_has|theirs_lacks` receipt path in the entry, staged
# once before the entry loop in `$LR_STAGE/subjects` (label TAB raw-path) by the same verb/path split
# the dispatch below applies, and RESOLVED HERE, lazily, only for a row that reaches this predicate:
# a path present at theirs is kept; a path absent at theirs is resolved by unique basename, exactly
# as the dispatch resolves a consumer-layout path; a path carrying a backslash, a path git could not
# read (125), an empty path, or a basename matching 0 or more than 1 file at theirs is UNRESOLVABLE,
# and ANY unresolvable path keeps the whole entry at the old kind. Dropping it and testing the rest
# would demote an entry on the paths that happened to resolve. An entry with no path receipt (sh,
# manual, a receipt-less 0/0) has an empty set and keeps the old kind byte-for-byte.
#
# A PER-FILE TEST, NOT A SUBSTRING TEST, AND THE SUBSTRING TEST WAS MEASURED AND REFUTED. A naming
# commit can touch the receipt FILE and leave the receipt's substring unchanged (the PC-S308 shape),
# and this predicate scores that commit `touched`. Asking instead whether the commit changed the
# receipt SUBSTRING was modelled over the reference consumer archive and demoted 16 of 50 on-subject
# rows that were genuine absorptions whose anchors had gone stale. Do not build it.
#
# THE RELEASE CONVENTION. A naming commit that changes VERSION is a release, and its fix usually sits
# in a parent that names nothing (see `named_reach`). For such a commit `c` the test runs over its
# RELEASE SPAN: prev = the newest commit changing VERSION reachable from `c^`
# (`git log -1 --format=%H "${c}^" -- VERSION`), span = `prev..c`, or every ancestor of `c` when no
# earlier commit changed VERSION, or `c` alone when `c` has no parent. A NON-release naming commit
# is tested on its own listing only: expanding every naming commit would credit a commit that merely
# mentions the id with whatever an unrelated neighbour changed.
#
# SAME LISTING DISCIPLINE AS `named_reach`: `-m` (a merge lists against each parent),
# `--no-renames` (a rename lists both sides), `core.quotePath=false` (a C-quoted path matches no raw
# subject). Every listing is written to a staged file and its status read; ANY failure answers `old`
# -- towards NAMED-UPSTREAM, never towards the new kind.
named_subject() {
  local _label="$1" _shas _raw _p _hp _m _nm _resolved="" _shown="" _d _c _par _prev _st
  NS_STATE=old; NS_PATHS=""
  [ "${LR_SUBJ_OK:-0}" = 1 ] || return 0
  [ -n "$2" ] || return 0
  # The entry's raw receipt paths, one per line. An empty path is kept as an empty line, which the
  # loop below scores unresolvable; `\001` marks the record so an empty path is still a record.
  ( LR_L="$_label" LC_ALL=C awk -F'\t' '$1 == ENVIRON["LR_L"] { printf "\001%s\n", $2 }' \
    "$LR_STAGE/subjects" ) > "$LR_STAGE/ns-raw" 2>/dev/null || return 0
  [ -s "$LR_STAGE/ns-raw" ] || return 0
  while IFS= read -r _raw; do
    _p="${_raw#?}"
    case "$_p" in ''|*\\*) return 0 ;; esac
    _hp=0; theirs_has_path "$_p" || _hp=$?
    # `_d` is what the row SHOWS for this path. A basename-resolved path is shown as BOTH the path
    # the receipt wrote and the distribution path it resolved to: the operator reads the receipt's
    # spelling in the ledger and must open the resolved one at theirs, and naming only one of them
    # leaves the join between the two for the operator to redo.
    if [ "$_hp" -eq 0 ]; then
      _d="$_p"
    elif [ "$_hp" -eq 125 ]; then
      return 0
    else
      _m="$(theirs_basename_matches "${_p##*/}")" || return 0
      _nm="$(printf '%s' "$_m" | grep -c . )" || _nm=0
      [ "$_nm" -eq 1 ] || return 0
      _d="$_p resolved by basename to $_m"
      _p="$_m"
    fi
    case "
$_resolved
" in *"
$_p
"*) : ;; *) _resolved="${_resolved:+$_resolved
}$_p" ;; esac
    case "
$_shown
" in *"
$_d
"*) : ;; *) _shown="${_shown:+$_shown
}$_d" ;; esac
  done < "$LR_STAGE/ns-raw"
  [ -n "$_resolved" ] || return 0
  NS_PATHS="$(printf '%s\n' "$_shown" | awk 'NR > 1 { printf "; " } { printf "%s", $0 }')"
  _shas="$(printf '%s' "$2" | tr ',' '\n')"
  printf '%s\n' "$_shas" > "$LR_STAGE/ns-shas" 2>/dev/null || return 0
  NS_STATE=off
  while IFS= read -r _c; do
    [ -n "$_c" ] || continue
    ( git -C "$DIST" -c core.quotePath=false log --no-walk -m --no-renames --name-only --format= "$_c" ) \
      > "$LR_STAGE/ns-files" 2>/dev/null || { NS_STATE=old; return 0; }
    _st=0; ( grep -qxF 'VERSION' "$LR_STAGE/ns-files" ) 2>/dev/null || _st=$?
    [ "$_st" -le 1 ] || { NS_STATE=old; return 0; }
    if [ "$_st" -eq 0 ]; then
      # A RELEASE: replace its own listing with its span. A parentless release is its own span.
      _par="$( ( git -C "$DIST" rev-list --parents -n 1 "$_c" ) 2>/dev/null )" || { NS_STATE=old; return 0; }
      case "$_par" in
        *' '*)
          _prev="$( ( git -C "$DIST" log -1 --format=%H "${_c}^" -- VERSION ) 2>/dev/null )" || { NS_STATE=old; return 0; }
          # An EMPTY prev is never written as a range: `..c` is `HEAD..c`.
          if [ -n "$_prev" ]; then
            ( git -C "$DIST" -c core.quotePath=false log -m --no-renames --name-only --format= "${_prev}..${_c}" ) \
              > "$LR_STAGE/ns-files" 2>/dev/null || { NS_STATE=old; return 0; }
          else
            ( git -C "$DIST" -c core.quotePath=false log -m --no-renames --name-only --format= "$_c" ) \
              > "$LR_STAGE/ns-files" 2>/dev/null || { NS_STATE=old; return 0; }
          fi ;;
      esac
    fi
    # A WHOLE-LINE FIXED MATCH of any subject path against the listing, with the subject set in a
    # file so a path carrying a regex byte matches only itself. grep exits 1 on no match and 2 or
    # more on a read failure, and only the latter is a failure.
    printf '%s\n' "$_resolved" > "$LR_STAGE/ns-subj" 2>/dev/null || { NS_STATE=old; return 0; }
    _st=0; ( grep -qxF -f "$LR_STAGE/ns-subj" "$LR_STAGE/ns-files" ) 2>/dev/null || _st=$?
    case "$_st" in
      0) NS_STATE=touched; return 0 ;;
      1) : ;;
      *) NS_STATE=old; return 0 ;;
    esac
  done < "$LR_STAGE/ns-shas"
  return 0
}

# lr_sib_resolve <raw receipt path> -> the distribution path it names at theirs, on stdout; status
# 1 when it names none or more than one. The same rule `named_subject` applies, restated as a
# function because `named_subject`'s copy is inline in a loop that returns from its caller: a path
# present at theirs is itself; an absent one resolves by UNIQUE basename; a backslash, an empty
# path, an unreadable one (125) or a basename matching 0 or 2+ files does not resolve.
lr_sib_resolve() {
  local _q="$1" _qrc=0 _qm _qn
  case "$_q" in ''|*\\*) return 1 ;; esac
  theirs_has_path "$_q" || _qrc=$?
  if [ "$_qrc" -eq 0 ]; then printf '%s\n' "$_q"; return 0; fi
  [ "$_qrc" -ne 125 ] || return 1
  _qm="$(theirs_basename_matches "${_q##*/}")" || return 1
  _qn="$(printf '%s' "$_qm" | grep -c . )" || _qn=0
  [ "$_qn" = 1 ] || return 1
  printf '%s\n' "$_qm"
}

# THE RECEIPT SUBSTRING GRAMMAR, ONE COPY. `lr_unquote` strips surrounding whitespace and one
# optional pair of double quotes; `lr_split_subs` (a filter) splits a multi-substring run on the
# `" "` boundary, one substring per line. The verb dispatch below and `lr_sib_split` both call these
# two, so the sibling predicate cannot read a receipt differently from the verdict it qualifies --
# the two sed programs used to be written out twice with nothing binding them.
lr_unquote() { printf '%s' "$1" | sed -E 's/^[[:space:]]*"?//; s/"?[[:space:]]*$//'; }
lr_split_subs() { sed 's/" *"/\
/g'; }

# lr_sib_split <receipt remainder> -> one substring per line, through the dispatch's own grammar
# above, so a multi-substring receipt yields each of its quoted parts and a single one yields
# itself. The remainder is everything after the verb: path, then the quoted substring(s).
lr_sib_split() {
  local _sp="${1%% *}" _ss
  _ss="${1#"$_sp"}"
  _ss="$(lr_unquote "$_ss")" || return 1
  printf '%s' "$_ss" | lr_split_subs
}

# named_sibling <label> <comma-separated residual shas> -> sets NSB_STATE (and NSB_SIBS, the
# attributed siblings as the row shows them) in the MAIN shell. Asked ONLY for a row `named_subject`
# answered `touched`; NSB_STATE is `attributed` or `touched`, and every failure is `touched`.
#
# THE PC-S308 SHAPE, WHICH THE PER-FILE TEST CANNOT SEE AND THE SUBSTRING TEST WAS REFUTED FOR. A
# release names two or more entries; it changes entry Y's receipt anchor in file P and touches P
# nowhere near entry X's anchor, while also naming X -- because it cross-references X, not because
# it fixed it. `named_subject` scores X `touched` (P is in the listing). Asking "did X's own anchor
# change" alone demotes genuine absorptions whose anchors are stale (measured: 4 genuine rows on the
# reference consumer archive). What separates the shape is the SIBLING: some other entry the same
# commit names IN FULL has its anchor on a changed line of the very block that touched P, and X's
# own anchor is on none.
#
# THE PREDICATE, over EVERY residual naming commit c -- never only the one that made the row
# `touched`. For each c take its span (a release is judged from the previous VERSION change,
# exclusive, as `named_subject` does; any other commit alone). For each span commit, each of X's
# resolved receipt paths P it changes, and each PARENT block of that commit carrying a diff for P (a
# parent with no diff for P contributes no block), EVERY such block must satisfy BOTH:
#   - no substring of any of X's receipts on P is on a `+`/`-` content line of the block (headers and
#     context are not content: the diff is taken at `-U0` and only lines after a hunk header count);
#   - some Y != X that c names by its FULL SLUG (followed by a byte outside `[0-9A-Za-z_.-]`, a full
#     stop that is itself followed by a non-id byte, or the end of a line) has a `theirs_has|theirs_lacks` receipt resolving to P whose substring is on
#     such a line of that SAME block.
# At least one block must exist. Matching is literal (`index`), values travel through ENVIRON and a
# file read with a checked `getline`, never `awk -v` and never a regex. Receipts are split by the
# dispatch's own sed (`lr_sib_split`).
#
# Y IS DRAWN FROM THE OPEN LIVE ENTRIES ONLY -- the same `$LR_STAGE/xrcpt` X's own receipts come
# from, which is the set the verdict loop reads. It used to be the live ledger AND the rotation
# archive, closed entries kept, because the sibling has usually been closed and rotated by the time
# the pull asks (measured on the reference consumer: the in-commit sibling of PC-S308 had been
# rotated the day before PC-S308 was closed). That made this row a function of sprint history:
# deleting the archive turned SIBLING-ATTRIBUTED into NAMED-UPSTREAM, which the operator ruled out
# ("if someone deleted all of graph consumer's sprint history, it should not matter whatsoever").
# Closed live entries are excluded for the same reason one step earlier: rotation moves exactly
# them, so counting them would flip the row at the rotate. THE COST IS STATED, NOT HIDDEN: once Y
# is annotated, X reads NAMED-UPSTREAM rather than SIBLING-ATTRIBUTED -- the more conservative of
# the two, since neither is a close. A Y named only on a `Not-discharged:` line still counts: the
# message is read whole, and that is harmless here because this kind is never a close.
#
# FAILS TOWARDS `touched` -- the row stays NAMED-UPSTREAM -- on an X anchor carrying a backslash (the
# dispatch refuses such an anchor, so its literal is not known), an X path that does not resolve, a
# quoted path in the diff header, and any listing, diff, staging or awk failure. A Y anchor with a
# backslash, an empty Y anchor, or a Y path that does not resolve is simply not a sibling.
named_sibling() {
  local _label="$1" _c _msg _yl _yr _yp _yq _ys _xl _xr _xp _xq _xs _sb_rel _par _prev _n1 _n2 _out _pq
  local -a _ps
  local _sb_blk=0 _sb_bad=0 _sibs=""
  NSB_STATE=touched; NSB_SIBS=""
  [ -n "$2" ] || return 0
  # X's KEY IN `xrcpt` is its bare id (`label_entry_id`), or the label itself where the rule refuses
  # it -- the key the staging pass wrote. It is the key for X's own lookup AND for X's exclusion from
  # the sibling set, so both stay on one spelling.
  _label="$(label_entry_id "$_label")" || _label="$1"
  # X's own receipts, from the SAME staged entries the verdict loop reads.
  ( LR_L="$_label" LC_ALL=C awk -F'\t' '$1 == ENVIRON["LR_L"] { print }' "$LR_STAGE/xrcpt" ) \
    > "$LR_STAGE/nsb-x" 2>/dev/null || return 0
  : > "$LR_STAGE/nsb-xneedles" 2>/dev/null || return 0
  : > "$LR_STAGE/nsb-xpaths" 2>/dev/null || return 0
  while IFS="$(printf '\t')" read -r _xl _xr; do
    _xp="$(lr_sib_resolve "${_xr%% *}")" || return 0
    _xq="$(lr_sib_split "$_xr")" || return 0
    [ -n "$_xq" ] || return 0
    case "$_xq" in *\\*) return 0 ;; esac
    printf '%s\n' "$_xq" > "$LR_STAGE/nsb-q" 2>/dev/null || return 0
    while IFS= read -r _xs; do
      [ -n "$_xs" ] || return 0
      printf 'X\t%s\t%s\n' "$_xp" "$_xs" >> "$LR_STAGE/nsb-xneedles" || return 0
    done < "$LR_STAGE/nsb-q"
    printf '%s\n' "$_xp" >> "$LR_STAGE/nsb-xpaths" || return 0
  done < "$LR_STAGE/nsb-x"
  [ -s "$LR_STAGE/nsb-xneedles" ] || return 0
  # A TRAILING NEWLINE, because `read` drops an unterminated last line -- measured: written with
  # `printf '%s'` the LAST naming commit was never judged, and on the reference corpus that was the
  # very commit carrying the sibling.
  printf '%s\n' "$2" | tr ',' '\n' > "$LR_STAGE/nsb-shas" 2>/dev/null || return 0
  while IFS= read -r _c; do
    [ -n "$_c" ] || continue
    _msg="$( ( git -C "$DIST" log -1 --format=%B "$_c" ) 2>/dev/null )" || return 0
    # The siblings c names in full: every receipt row of every other entry whose slug occurs in the
    # message with a non-slug byte (or nothing) after it. EVERY occurrence is tried, so a slug that
    # is a prefix of a longer named slug is named only where it stands alone.
    ( LR_M="$_msg" LR_X="$_label" LC_ALL=C awk -F'\t' '
      # THE NEXT BYTE IS TESTED AGAINST THE SHARED ID CLASS, with the same full-stop carve-out as
      # the prefix ERE in named_absorbed: a dot followed by a non-id byte or the end is punctuation.
      function named(m, n,   i, r, c, d) {
        r = m
        while ((i = index(r, n)) > 0) {
          c = substr(r, i + length(n), 1)
          d = substr(r, i + length(n) + 1, 1)
          if (c == "." && (d == "" || d !~ /[0-9A-Za-z_-]/)) return 1
          if (c == "" || c !~ /[0-9A-Za-z_.-]/) return 1
          r = substr(r, i + 1)
        }
        return 0
      }
      ($1 != ENVIRON["LR_X"]) && named(ENVIRON["LR_M"], $1) { print }' "$LR_STAGE/xrcpt" ) \
      > "$LR_STAGE/nsb-y" 2>/dev/null || return 0
    ( cp "$LR_STAGE/nsb-xneedles" "$LR_STAGE/nsb-needles" ) 2>/dev/null || return 0
    ( cp "$LR_STAGE/nsb-xpaths" "$LR_STAGE/nsb-paths" ) 2>/dev/null || return 0
    while IFS="$(printf '\t')" read -r _yl _yr; do
      _yp="$(lr_sib_resolve "${_yr%% *}")" || continue
      _yq="$(lr_sib_split "$_yr")" || return 0
      case "$_yq" in ''|*\\*) continue ;; esac
      printf '%s\n' "$_yq" > "$LR_STAGE/nsb-q" 2>/dev/null || return 0
      while IFS= read -r _ys; do
        [ -n "$_ys" ] || continue
        printf 'Y\t%s\t%s\t%s\n' "$_yp" "$_ys" "$_yl" >> "$LR_STAGE/nsb-needles" || return 0
      done < "$LR_STAGE/nsb-q"
      printf '%s\n' "$_yp" >> "$LR_STAGE/nsb-paths" || return 0
    done < "$LR_STAGE/nsb-y"
    # The span, exactly as `named_subject` takes it.
    ( git -C "$DIST" -c core.quotePath=false diff-tree -m -r --no-renames --root --name-only "$_c" ) \
      > "$LR_STAGE/nsb-files" 2>/dev/null || return 0
    _sb_rel=0; ( grep -qxF 'VERSION' "$LR_STAGE/nsb-files" ) 2>/dev/null || _sb_rel=$?
    case "$_sb_rel" in 0) _sb_rel=1 ;; 1) _sb_rel=0 ;; *) return 0 ;; esac
    # THE FULL ID, because `diff-tree --stdin` reads only full object names: handed the abbreviated
    # sha `named_absorbed` reports, it echoes the line and prints NO diff, so every block count is 0.
    # Measured: every non-release naming commit read `touched` that way, while a release (whose span
    # comes from `rev-list`, which prints full ids) worked.
    ( git -C "$DIST" rev-parse --verify -q "${_c}^{commit}" ) > "$LR_STAGE/nsb-span" 2>/dev/null || return 0
    if [ "$_sb_rel" = 1 ]; then
      _par="$( ( git -C "$DIST" rev-list --parents -n 1 "$_c" ) 2>/dev/null )" || return 0
      case "$_par" in
        *' '*)
          _prev="$( ( git -C "$DIST" log -1 --format=%H "${_c}^" -- VERSION ) 2>/dev/null )" || return 0
          if [ -n "$_prev" ]; then
            ( git -C "$DIST" rev-list "${_prev}..${_c}" ) > "$LR_STAGE/nsb-span" 2>/dev/null || return 0
          else
            ( git -C "$DIST" rev-list "$_c" ) > "$LR_STAGE/nsb-span" 2>/dev/null || return 0
          fi ;;
      esac
    fi
    # One diff for the whole span, restricted LITERALLY to X's paths and the named siblings' paths.
    # `-m` gives one block per parent; `-U0` leaves only changed lines inside the hunks.
    ( sort -u "$LR_STAGE/nsb-paths" ) > "$LR_STAGE/nsb-pathset" 2>/dev/null || return 0
    _ps=()
    while IFS= read -r _pq; do _ps[${#_ps[@]}]="$_pq"; done < "$LR_STAGE/nsb-pathset"
    [ "${#_ps[@]}" -gt 0 ] || return 0
    ( git -C "$DIST" -c core.quotePath=false --literal-pathspecs diff-tree --stdin -m -r -p -U0 --no-renames --root --no-color --no-ext-diff --no-textconv --text -- "${_ps[@]}" ) \
      < "$LR_STAGE/nsb-span" > "$LR_STAGE/nsb-diff" 2>/dev/null || return 0
    # Per parent block: bx = an X substring is on a changed line of it, by = a Y substring whose
    # receipt resolves to the SAME path is. A unit is one parent of one commit (diff-tree prints
    # the commit id before each parent it has a diff against). Output: "<blocks> <bad blocks>" on
    # the first line, then one line per sibling whose anchor sat on a changed line of a block that
    # touched one of X's paths -- the siblings the row NAMES, never every sibling the commit names.
    _out="$(LR_NF="$LR_STAGE/nsb-needles" LC_ALL=C awk '
      function shut(   p) {
        for (p in seen) if (p in isx) {
          blk++
          if (bx[p]) bad++
          else if (!by[p]) bad++
        }
        split("", seen); split("", bx); split("", by); bp = ""; hunk = 0
      }
      function issha(s) { return length(s) == 40 && s !~ /[^0-9a-f]/ }
      BEGIN {
        while ((r = (getline l < ENVIRON["LR_NF"])) > 0) {
          split(l, f, "\t"); hdr["diff --git a/" f[2] " b/" f[2]] = f[2]
          if (f[1] == "X") { nx++; xp[nx] = f[2]; xs[nx] = f[3]; isx[f[2]] = 1 }
          else { ny++; yp[ny] = f[2]; ys[ny] = f[3]; yl[ny] = f[4] }
        }
        if (r < 0) { fail = 1; exit 2 }
      }
      issha($0) { shut(); cur = $0; next }
      substr($0, 1, 11) == "diff --git " {
        hunk = 0; bp = ""
        if (substr($0, 12, 1) == "\"") { fail = 1; exit 2 }
        if ($0 in hdr) { bp = hdr[$0]; seen[bp] = 1 }
        next
      }
      substr($0, 1, 2) == "@@" { hunk = 1; next }
      hunk && bp != "" && (substr($0, 1, 1) == "+" || substr($0, 1, 1) == "-") {
        t = substr($0, 2)
        for (k = 1; k <= nx; k++) if (xp[k] == bp && index(t, xs[k])) bx[bp] = 1
        for (k = 1; k <= ny; k++) if (yp[k] == bp && index(t, ys[k])) { by[bp] = 1; if (bp in isx) hit[yl[k]] = 1 }
      }
      END { if (fail) exit 2; shut(); printf "%d %d\n", blk, bad; for (h in hit) print h }' "$LR_STAGE/nsb-diff")" || return 0
    printf '%s\n' "$_out" > "$LR_STAGE/nsb-out" 2>/dev/null || return 0
    _yq="$(head -n 1 "$LR_STAGE/nsb-out")" || return 0
    ( sed 1d "$LR_STAGE/nsb-out" ) > "$LR_STAGE/nsb-out-tail" 2>/dev/null || return 0
    _n1="${_yq%% *}"; _n2="${_yq#* }"
    while IFS= read -r _yl; do
      [ -n "$_yl" ] || continue
      case ", $_sibs," in *", $_yl,"*) : ;; *) _sibs="${_sibs:+$_sibs, }$_yl" ;; esac
    done < "$LR_STAGE/nsb-out-tail"
    case "$_n1$_n2" in ''|*[!0-9]*) return 0 ;; esac
    _sb_blk=$((_sb_blk + _n1)); _sb_bad=$((_sb_bad + _n2))
  done < "$LR_STAGE/nsb-shas"
  # A block with no bad verdict carried a sibling hit on X's path, so `attributed` always has at
  # least one sibling to name; no separate emptiness guard is needed (it could change no outcome).
  NSB_SIBS="$_sibs"
  [ "$_sb_bad" -eq 0 ] && [ "$_sb_blk" -gt 0 ] && NSB_STATE=attributed
  return 0
}

# The bare-prefix half, reported rather than guessed. Upstream cites the sprint prefix, and nothing
# in the commit says which entry it means -- so the operator reads the commit. Never attributed,
# however many entries carry the prefix (see THE BARE PREFIX IS NEVER ATTRIBUTED above).
named_ambiguous() { # <label> -> "<n-commits> <sha>,<sha>,... <n-entries> <code|docs>" when upstream cites the bare prefix
  local _id="$1" _pfx _n _c _hits
  case "$_id" in PC-*|BL-*) : ;; *) return 0 ;; esac
  # THE FORK-FREE GUARDS RUN FIRST, and that ordering is the whole cost of this function. All
  # four are pure predicates that return empty, so the order they are asked in cannot change the
  # answer -- only how many history walks are paid for an id that was never going to produce a
  # row. The slug walk used to sit at the top, so an id carrying no `PC-S<n>-` prefix paid a full
  # `git log` over THEIRS before a `sed` refused it.
  #
  # AND THAT WALK IS THE ONE `named_absorbed` HAS ALREADY MADE. The only caller
  # (`[ -n "$na" ] || nam="$(named_ambiguous "$label")"`) reaches here exactly when
  # `named_absorbed` returned empty, which for an id-shaped label means its own
  # `log -F --grep="$_id"` came back empty -- the same query, differing only in `%h` against
  # `%H`. Measured on the fixture's seeded corpus, one invocation: 34 of 41 distinct slug
  # queries were this function repeating it, and 141 git calls fell to 109.
  _pfx=""
  case "$_id" in
    PC-S[0-9]*-*)
      _pfx="${_id#PC-}"; _pfx="${_pfx%%-*}"
      case "${_pfx#S}" in ""|*[!0-9]*) _pfx="" ;; *) _pfx="PC-$_pfx" ;; esac ;;
  esac
  [ -n "$_pfx" ] || return 0
  # THE SHARED ID RULE, after the fork-free refusals and before the entry count, which forks.
  # Its own guard, not inherited from `named_absorbed`: this function receives the same label that
  # one just refused, and a prefix-shaped prose label would otherwise reach the prefix walk here.
  # The BARE id from here on: the slug walk below must ask for the id, never the suffixed label.
  _id="$(label_entry_id "$_id")" || return 0
  # THE ENTRY COUNT IS OVER THE OPEN LIVE ENTRIES THE VERDICT LOOP READS (`$LR_STAGE/entries`), one
  # per distinct label, and it gates NOTHING. It used to be a corpus count over the live ledger AND
  # the rotation archive, and a count of 1 handed the row to `named_absorbed` as an attribution;
  # deleting the archive then turned this row into that one. Nothing attributes a bare prefix now,
  # so this row is emitted for one carrier as for many, and the number is only the detail's "N
  # entries in this ledger carry it" (ledger-rotate's fixture parses that phrase). Open live
  # entries are invariant under the annotate-then-rotate step and blind to the archive by
  # construction, so neither moves the row or its bytes.
  _n="$( ( LR_P="$_pfx-" LC_ALL=C awk -F'\t' 'index($1, ENVIRON["LR_P"]) == 1 && !s[$1]++ { n++ } END { print n + 0 }' "$LR_STAGE/entries" ) 2>/dev/null )" || return 0
  case "$_n" in ''|*[!0-9]*) return 0 ;; esac
  # READ INTO A VARIABLE, THEN TEST. `| grep -q .` leaves at its first match while git log is
  # still writing, so under `pipefail` the pipeline answers with the WRITER's EPIPE and this
  # reports "upstream does not name the slug" on a slug it DOES name (I54/I54b). The whole
  # function then falls through to the prefix walk and mis-reports a slug hit as a bare-prefix
  # citation -- a wrong row rather than a missing one.
  local _slug_hit
  _slug_hit="$(git -C "$DIST" log -F --grep="$_id" --format=%H "$THEIRS" 2>/dev/null)"
  # THE SAME CITED-ONLY FILTER as `named_absorbed`, so the two cannot disagree about which commits
  # name the slug. Reached only when that function returned empty, which now means the slug names
  # nothing at all -- a form-only slug returned a CITED-ONLY answer there and never arrives here.
  _slug_hit="$(named_cited_filter "$_slug_hit" "$_id" "")"
  [ -z "$_slug_hit" ] || return 0
  # ANCHORED, because `-F` is an unanchored FIXED-SUBSTRING search and that is not what this walk
  # means. Its premise is that upstream cites the SHORT id; `-F --grep=PC-S302` instead matches any
  # commit mentioning `PC-S302` as a substring, including one that names a DIFFERENT entry's full
  # slug sharing the prefix, and including `PC-S3021` -- here as the sha an operator is told to go
  # and read. Measured against this distribution's own history: the unanchored search matched 6
  # commits for PC-S302 and 6 for PC-S298, and the commit it named for each carries ZERO
  # bare-prefix tokens -- it matched only through a longer slug. The anchored form matches 1 each.
  #
  # `-E` and `-F` are mutually exclusive in git, so this is ERE. The trailing class is a word
  # boundary rather than `\b`, which BSD and GNU disagree about: the next character must not extend
  # the id. The SLUG searches stay `-F` -- a full slug is already specific.
  #
  # THE BOUNDARY IS THE SHARED ID CLASS `[A-Za-z0-9_.-]` OF lib.sh `ledger_entry_id()`, not the
  # narrower `[0-9A-Za-z-]` it was written with, which read `_` and `.` as boundaries: a commit
  # mentioning only `<prefix>_X` or `<prefix>.3-X` -- a DIFFERENT, longer id -- was read as citing
  # the bare prefix. ONE CARVE-OUT, MEASURED: a `.` that is followed by a non-id byte or the end
  # of the line is SENTENCE PUNCTUATION, not part of an id. 8 commits on the distribution main
  # (47d5fcae) cite a bare sprint prefix with a full stop after it and 0 with an id byte after the
  # dot; making every `.` non-boundary would have silenced all 8. `[.]` rather than an escaped dot,
  # so the same bytes mean the same thing in git ERE and in the awk string paired with it in
  # `named_cited_filter` (an awk dynamic-regex string eats one backslash). Paired, byte for byte,
  # with that awk copy; change both or neither.
  # NO VERSION HERE EITHER, for the same reason as the sibling: the commit this names MENTIONS a
  # sprint prefix, and a version read off a mention is a claim about the wrong event. The row
  # already tells the operator to go and read the commit; that is what it can honestly say.
  #
  # EVERY CITING COMMIT, NOT THE NEWEST. This printed `${_hits%%<newline>*}` -- ONE sha -- beside
  # the ENTRY count, so a prefix three commits cite read as one commit, and on a synthetic upstream
  # the one it named was the ledger-drain docs commit. `named_absorbed` stopped electing an end at
  # v0.387.0 and that release's notes said both joins had; this one had not. Same shape as its
  # sibling now: the commit count, then the whole newest-first list, `%h` so no per-sha
  # `rev-parse --short` is paid, then the entry count the row's "and N entries in this ledger carry
  # it" is built from (ledger-rotate's fixture parses that phrase), then the reach.
  _hits="$(git -C "$DIST" log -E --grep="${_pfx}([^0-9A-Za-z_.-]|[.]([^0-9A-Za-z_-]|\$)|\$)" --format=%h "$THEIRS" 2>/dev/null)"
  # A prefix cited ONLY in the not-discharged form is SILENT here, not a row: this row attributes
  # nothing to any entry already, and a citation that disowns the discharge adds nothing to read.
  _hits="$(named_cited_filter "$_hits" "" "$_pfx")"
  [ -n "$_hits" ] || return 0
  _c="$(printf '%s\n' "$_hits" | grep -c . 2>/dev/null || true)"
  printf '%s %s %s %s' "${_c:-1}" "$(printf '%s\n' "$_hits" | tr '\n' ',' | sed 's/,$//')" "$_n" "$(named_reach "$_hits")"
}

# $1 = file content, $2 = newline-separated substrings. True iff EVERY one is present.
# The convention's single-substring form is just the one-element case.
#
# NEVER PIPE INTO `grep -q` HERE. This file runs under `set -o pipefail`, and `grep -q` exits
# the instant it matches. On content larger than the pipe buffer (~64 KB) the writer has not
# finished, takes SIGPIPE, and the PIPELINE's status becomes that failure -- so a successful
# MATCH is reported as "not found". Smaller files complete the write before grep exits and
# behave correctly, which is what makes the bug look like flakiness rather than a size
# threshold.
#
# The verdict was therefore NONDETERMINISTIC on this repo's largest rule files. Measured on
# the reference consumer: four consecutive runs of one unchanged entry against
# `steps/gate-validation.md` returned STILL-LIVE, NEEDS-REVIEW, STILL-LIVE, CLOSE-CANDIDATE.
# Because this feeds the report's rendered region, `emit-report.sh --verify` failed 8/8 and
# six renders produced four distinct outputs. Everything outside this helper was stable.
#
# A herestring is not a pipe: grep reads a file, there is no writer to signal, and an early
# exit cannot become a false negative. That is why the herestring form was safe; it is not why
# it was needed, and it is no longer the form used.
#
# WHY `case` REPLACED `grep -F` HERE, AND THE ONE INPUT THAT WOULD MAKE IT WRONG. `grep -F`
# treats a needle containing a newline as an OR over its lines; `case "$_c" in *"$_one"*)` is a
# literal span. They diverge on exactly that input class, and on nothing else -- verified with a
# single-line control agreeing in the same invocation. A MULTI-LINE `_one` IS UNCONSTRUCTIBLE
# HERE: `_one` is produced by `while IFS= read -r _one`, and `read -r` cannot yield a value
# containing a newline. One level up, `$subs` gets its newlines only from the `" "` split
# below, whose fields are single-line by construction. The two callers are this function's
# direct site and `base_holds`; neither can pass one.
#
# So the per-LINE semantics are not being traded away -- there is no input on which they differ.
# If a future edit lets a needle carry a newline, this becomes a false NEGATIVE (a substring
# reported absent when grep would have found one of its lines), which is the false-close
# direction this file exists to refuse. Restore a `grep -qF` against a STAGED copy of `$_c` if that day comes.
#
# THE NEEDLES ARE READ FROM A STAGED FILE WHOSE WRITE STATUS IS READ, NEVER A HEREDOC. bash 3.2
# stages a heredoc to a temp file too, and when that write fails it runs the loop on EMPTY stdin:
# zero needles, `_ok` stays 1, and every predicate reads PRESENT -- a CLOSE-CANDIDATE for
# `theirs_lacks` on bytes nobody compared. A failed write here refuses the run. MAIN SHELL ONLY:
# both callers run in the entry loop's body, where `lr_refuse` can end the run.
all_present() {
  _c="$1"; _ok=1
  printf '%s\n' "$2" > "$LR_STAGE/all-present" \
    || lr_refuse "the substrings of a receipt could not be staged, so whether they are present could not be decided"
  while IFS= read -r _one; do
    [ -n "$_one" ] || continue
    case "$_c" in *"$_one"*) ;; *) _ok=0 ;; esac
  done < "$LR_STAGE/all-present"
  [ "$_ok" -eq 1 ]
}

# Did the substrings already hold at BASE? A close is only meaningful if the predicate's
# still-live side was ever reachable — see VACUOUS PREDICATES in the header.
#
# IT READS `$LR_BB`, THE BASE BLOB THE CALLER ALREADY READ AND CHECKED, NOT A FRESH `base_show`.
# The fresh read discarded its status, so a base blob git could not read was the same empty
# string as one absent at base. The caller sets `$LR_BB` for `$1` before every call, after
# refusing an unreadable read; `$1` is kept so every call site reads as the question it asks.
base_holds() { all_present "$LR_BB" "$2"; }

# receipt_absent_subjects <sh-receipt> -> " <path>" for each consumer-relative path the receipt
# names that is NOT on disk under $CONSUMER. Empty when every path it can see is present.
#
# DELIBERATELY CONSERVATIVE IN THE ONLY DIRECTION THAT MATTERS. Its caller uses it to WITHHOLD a
# CLOSE-CANDIDATE, never to produce one, so a path it fails to recognise costs nothing beyond the
# status quo. The prefix set is the consumer's own top-level homes, which is what a `cd
# "$CONSUMER"` receipt addresses; a `$CONSUMER/`-prefixed spelling is normalised to the same thing
# so the two forms cannot disagree about one file. Anything else -- a path built from a variable,
# a glob, a distribution path -- is simply not seen, and the verdict is what it was before.
#
# THE SPLIT IS ON SHELL WORDS, AND IT IS THE WHOLE OF THE CONTRACT ABOVE. This was an unanchored
# `grep -oE` alternation with no left boundary, which made the last clause of that paragraph
# FALSE: a regex looking for `scripts/...` anywhere in the line finds it INSIDE a distribution
# path, so `git -C "$DIST" show "$THEIRS:core/scripts/validate-steering-budget.sh"` yielded
# `scripts/validate-steering-budget.sh`, which is not on a consumer at all -- the installed
# spelling is `scripts/ai-dlc/<x>`. The caller then withheld the close and told the operator to
# re-anchor a receipt that was working. Reported by the graph consumer at s304.
#
# Splitting on every character a path cannot contain leaves each candidate standing as its own
# word, so the four `case` prefixes below decide a token that BEGINS with them rather than one
# that merely contains them. `$` stays in the keep-set so `$CONSUMER/...` survives as one token
# and is normalised on the next line; `:` does not, so a rev-spec splits at the colon.
#
# SPLITTING AT THE COLON IS NOT A DEFENCE AGAINST A REV-SPEC, AND THIS PARAGRAPH USED TO SAY IT
# WAS. It held only while every rev-path's right-hand side began `core/`, which no prefix below
# admits. `"$THEIRS:docs/notes.md"` splits into `$THEIRS` and `docs/notes.md`, and the second
# half is a perfectly good consumer prefix: a DISTRIBUTION path at a ref, reported as a missing
# consumer subject, withholding a close the receipt earned. So `receipt_absent_subjects` deletes
# every `<ref>:<path>` token BEFORE the split -- `$VAR:`, `${VAR}:`, a 7-40 digit hex sha and
# `HEAD` (each with an optional `~N`/`^N` suffix, and a closing quote allowed before the colon, as in
# `"$THEIRS":docs/x.md`), and only where the ref begins a word, so a
# `docs/a.md:12` mid-token is not eaten. The strip is that function's alone: the split is shared,
# and `receipt_named_subjects` READS the right-hand side of `$THEIRS:core/scripts/x.sh` as the
# upstream file a receipt names, which a strip inside the shared split would delete.
#
# MEASURED over the reference consumer's ledger, 45 `sh` receipts: 7 entries stop being flagged,
# every one of them a `core/scripts/<x>` seen mid-token, and 0 paths are newly flagged. Control
# in the same run: 17 of the 45 still name at least one consumer path under the new split, so
# the extractor did not simply go quiet.
#
# THE SPLIT ITSELF IS ONE FUNCTION WITH TWO READERS. The character class IS the contract quoted
# above -- "splitting on every character a path cannot contain" -- and the falsifiability partition
# below needs the same tokens for a different question. A second copy of that class is a second
# chance for the two to drift, and a drift here is silent in both directions at once.
#
# NO `|| true`. Both readers STAGE this output and read its status, and a swallowed `tr` failure
# is exactly the empty token list they refuse on. Under this file's `pipefail` a failing `printf`
# or `tr` is this function's status.
receipt_path_tokens() { printf '%s\n' "$1" | tr -c 'A-Za-z0-9_./$-' '\n'; }

# A `$THEIRS_TREE/…` TOKEN IS A DISTRIBUTION PATH AND IS ALREADY EXCLUDED, BY THE `$` THE SPLIT
# DELIBERATELY KEEPS — `$THEIRS_TREE/core/scripts/x.sh` arrives as ONE token and fails the
# whitelist below on its first character, exactly as `$CONSUMER/…` survives as one token for the
# opposite reason. NO SECOND GUARD IS ADDED HERE: one keyed on the `$THEIRS_TREE` token changes no
# outcome today, and a guard whose removal changes nothing is not load-bearing. The property is
# pinned by the `SH-THEIRS-TREE-*` seed instead, which is the same pairing `SH-DIST-PATH` already
# provides for the `git -C` rev-spec form.
#
# `.git/` IS IN THE WHITELIST AND A BARE ROOT DOTFILE IS NOT, AND THAT ASYMMETRY IS THE WHOLE
# NARROWING. `.git/hooks/<x>` is the subject a fresh checkout most often lacks -- `git clone` does
# not carry `.git/hooks/` -- so without this prefix the guard SKIPS the token, the receipt's
# non-zero exit for the ABSENCE reads as a fix, and the row is a CLOSE-CANDIDATE recording an
# absorption that never happened. MEASURED on the reference consumer: a rehearsal on a clone
# reported 2 CLOSE-CANDIDATE where the live run correctly reported 1.
#
# THE FALSE-POSITIVE SET IS WHY THE BARE-DOTFILE ARM IS NOT HERE, and it was measured over the
# same corpus before either form shipped -- the elected ref's ledger, 17 `sh` receipts, 15 of them
# naming a path at all (the control), 10 distinct tokens admitted by the four prefixes above:
#
#   + `.git/` + bare root dotfile   14 tokens   newly admitted: `.` `.EXPECTED_VALIDATORS`
#                                               `.git/hooks/pre-push` `.pre-commit-config.yaml`
#   + `.git/` ONLY                  11 tokens   newly admitted: `.git/hooks/pre-push`
#
# This guard flags only an ABSENT path, so an admitted token that resolves is inert. Resolved
# against that consumer (controls in the same invocation: `docs` and `_bmad-output` present,
# `.zzqq-impossible-never` absent), three of the bare-dotfile four EXIST and one does not:
# `.EXPECTED_VALIDATORS` IS NOT A PATH AT ALL. It is a fragment of a real receipt's `grep -qE`
# pattern -- `grep -qE "for v in $EXPECTED_VALIDATORS;" .claude/hooks/guarded-merge.sh` -- whose
# `$` the split above strips, leaving a leading dot. The bare-dotfile arm reads it as a missing
# consumer file and WITHHOLDS A LEGITIMATE CLOSE, which is the suppression failure this function's
# header names, reached on the first real corpus it was pointed at. The `.git/`-only form admits 1
# new token of which 0 are absent: a false-positive set of ZERO.
#
# AND THE LARGER REASON THE BARE-DOTFILE ARM MUST NOT COME BACK: the split STRIPS THE GLOB
# CHARACTER BEFORE THE GUARD BELOW CAN SEE IT. `tr -c 'A-Za-z0-9_./$-'` turns `*` into a newline,
# so a receipt writing `core/hooks/*.sh` yields the bare token `.sh`, which carries no `*`, `?` or
# `$` for that guard to refuse. A bare-dotfile arm admits it, `$CONSUMER/.sh` is absent, and EVERY
# `*.ext` in any receipt becomes a spurious NEEDS-REVIEW. `SH-GLOB-BARE-EXT` in the fixture is that
# token's seed and `mutation-dotfile` is the mutant that reintroduces the arm; the near-miss
# control is `.pre-commit-config.yaml`, which EXISTS on that consumer and is therefore inert.
#
# A PATH SEGMENT IS REQUIRED AFTER `.git/`, so the bare token `.git` never becomes a subject -- it
# is a DIRECTORY that `-e` passes anyway, and admitting it would put a token nobody wrote into the
# accusing population.
#
# THIS HALF CANNOT SHARE A DERIVATION WITH THE OTHERS, which is the obvious simplification and it
# deletes the subject. `.git/` is untracked BY CONSTRUCTION: measured at the reference consumer, 0
# tracked paths under `.git/`, against controls of 1989 under `docs/` and 7 tracked root dotfiles.
# A unified `git ls-files` narrowing therefore drops `.git/hooks/pre-push` -- the one path this
# prefix exists for -- and the guard silently goes back to not firing. It is a LITERAL prefix rule.
#
# WIDENING THIS GUARD SHRINKS `sh_base_control`'s POPULATION, and the tally moves for a reason
# unrelated to any fix. That control runs only on the ELSE branch below, so an entry that starts
# being flagged as absent leaves the base-controlled set and the RECEIPTS-UNDECIDED denominators
# move with it. That is arithmetic, not a regression.
#
# THE TOKENS ARE STAGED, AND A FAILED SPLIT IS RETURNED AS 3, NEVER EXITED. This used to read
# `done < <(receipt_path_tokens …)`, whose status nothing could see: a split that failed fed the
# loop nothing, the list came back EMPTY, and empty is the "every named path exists" answer --
# the caller then emitted CLOSE-CANDIDATE, the verdict this file's header names as the one that
# loses information permanently. Measured with a PATH stub failing `tr -c`: base CLOSE-CANDIDATE,
# exit 0. The function runs inside the caller's `$( )`, where an `exit` would end only the
# subshell, so it RETURNS 3 and the caller refuses the whole run. Its own staging file; the
# directory is made by `lr_stage_ready` in the main shell before the call.
receipt_absent_subjects() {
  local rest="$1" p out="" _norev
  [ -n "$LR_STAGE" ] || return 3
  # THE REV-SPEC STRIP, read for its status like the split below: a failed `sed` would hand the
  # split an empty receipt, and an empty token list is the every-path-exists answer.
  _norev="$(printf '%s\n' "$rest" | sed -E 's/(^|[^A-Za-z0-9_./$-])(\$[A-Za-z_][A-Za-z0-9_]*|\$\{[A-Za-z_][A-Za-z0-9_]*\}|[0-9a-fA-F]{7,40}|HEAD)([~^][0-9]*)*"?:[A-Za-z0-9_./$-]*/\1/g')" || return 3
  receipt_path_tokens "$_norev" > "$LR_STAGE/absent-tokens" || return 3
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    p="${p#\$CONSUMER/}"
    case "$p" in
      docs/*|_bmad-output/*|scripts/*|.claude/*|.git/?*) ;;
      *) continue ;;
    esac
    case "$p" in *'*'*|*'?'*|*'$'*) continue ;; esac
    # A second argument (`--receipt-tokens` mode, and the logging pass before a receipt runs) keeps
    # every candidate, present or not. EVERY token is tested through consumer-read.sh either way, so
    # each subject passes the path refusal. A token consumer-read.sh REFUSES (rc 2: a `..`
    # component) is KEPT as a candidate, the conservative reading: in the gone-check it turns a close
    # into NEEDS-REVIEW (its existence could not be read through the consumer root, which is never
    # "it exists"), and it can never create a close, since a kept subject only withholds one.
    _lr_e=0; cr_test "$CONSUMER" -e "$p" 2>/dev/null || _lr_e=$?
    { [ -n "${2:-}" ] || [ "$_lr_e" -ne 0 ]; } && case " $out " in *" $p "*) ;; *) out="$out $p" ;; esac
  done < "$LR_STAGE/absent-tokens"
  printf '%s' "$out"
  return 0
}

# receipt_reads_dist_as_path <sh-receipt> -> 0 when the receipt names `$DIST` somewhere other than
# as a `git -C` argument; 1 when every occurrence is a `git -C` argument, or there is none.
#
# THE GRAMMAR IS SUBTRACTIVE, and that is what makes it safe in the only direction that matters.
# It does not try to recognise a PATH read -- there is no finite list of them, and the two shapes
# the reference consumer actually wrote (`cat "$DIST/VERSION"` and
# `AI_DLC_PROJECT_ROOT="$DIST" bash …`, the second with no slash after `$DIST` at all) do not share
# a spelling to key on. It removes the ONE use that is known-good, then asks whether any mention
# survives. A use nobody anticipated is therefore refused rather than acquitted, which is the
# downgrade-never-create direction: a wrong refusal costs the author one read, a wrong acquittal
# costs an entry.
#
# EVERY SPELLING OF THE GOOD USE, because `$DIST` is not a substring of `${DIST}` and the braced
# form is the one this distribution's own rev-path rule REQUIRES. A partial strip refuses
# conforming receipts, which is how a check becomes one the operator turns off.
#
# TWO GOOD FORMS, NOT ONE. `cd "$DIST" && git show "${THEIRS}:…"` reads the same blob as
# `git -C "$DIST" show` and is equally correct, and the reference consumer's ARCHIVE carries six
# receipts written that way. Refusing them would accuse correct receipts the moment a rotation
# brought one back. But a BARE `cd "$DIST"` NOT followed by `git` is the checkout read this
# function exists to catch -- `cd "$DIST" || exit 127; S="$DIST/core/scripts"` is a live shape in
# this repo's own staged review corpus -- so the `cd` strip requires the `git` after it.
#
# THE PATTERNS ARE SINGLE-QUOTED LITERALS IN VARIABLES, AND THAT IS LOAD-BEARING. In
# `${t//PATTERN/}` the pattern is EXPANDED: written inline and unquoted, `$DIST` becomes the
# operator's actual checkout path, the strip matches nothing, and every conforming receipt is
# refused -- the exact mutant `m3` builds deliberately, arrived at by accident. A single-quoted
# variable is substituted literally and cannot expand.
#
# SHELL PATTERN SUBSTITUTION, NOT `sed`. Every character in these literals -- `$`, `{`, `}`, `"`
# -- is literal to a glob and metasyntax to a BRE, where a mid-pattern `$` is still an anchor on
# BSD `sed` and matches nothing. That false zero is how this population was first miscounted.
#
# WHAT THE EXEMPTION ACQUITS, stated because an exemption nobody states is a mechanism defending
# its own defect. `git -C "$DIST"` is stripped whatever SUBCOMMAND follows, so three shapes read
# the CHECKOUT and are acquitted: `git -C "$DIST" grep <pat>` with no ref argument,
# `git -C "$DIST" show HEAD:<path>`, and `git -C "$DIST" show :<path>` (the index). MEASURED
# across the reference consumer's live ledger and archive and this repo's backlog and archive:
# ZERO instances of any of the three. The grammar is deliberately NOT widened to catch them --
# distinguishing "a ref argument is present" from "it is absent" means parsing git's own
# command line, which is the parser this file's header already refuses to build for grep
# patterns, and the residue is a latent acquittal rather than a live one.
#
# FALSE-POSITIVE SET, MEASURED before this shipped, over THE POPULATION THIS RUNS ON -- the
# reference consumer's LIVE ledger: 37 anchored `sh` receipts, 28 of which name `$DIST`. 26 pass
# (every occurrence a `git -C` argument) and 2 are refused -- the two this fix exists for, both of
# which had produced a false CLOSE-CANDIDATE in the same run. Zero false positives. The 26 are the
# control: a grammar that simply flagged `$DIST` would have refused all 28. This repo's own
# backlog: 72 `sh` receipts, 2 name `$DIST`, 0 refused.
#
# AND THE SET IS NOT EMPTY ONE CORPUS OVER, SO IT IS ENUMERATED RATHER THAN CLAIMED CLEAN. The
# consumer's ARCHIVE -- closed entries this tool never reads, but which a rotation could bring
# back -- holds 51 `sh` receipts, 45 naming `$DIST`, 10 refused. FIVE are TRUE (`cd "$DIST" ||
# exit 127; S="$DIST/core/scripts"` and `V="$DIST/core/..."`, genuine checkout reads). FIVE are
# FALSE, in three shapes:
#
#   - `cd "$DIST" && [ "$(git show "$THEIRS":…)" …]` (2). Correct, and the `cd` strip cannot see
#     it because the `git` is not adjacent to the `&&`.
#   - `$DIST` passed as a positional ARGUMENT to another program (2) -- `bash "$x" "$DIST"
#     "$BASE" …`, which hands the repo on to a `git -C` one level down.
#   - `$DIST` inside a single-quoted grep PATTERN (1), searched for as literal text.
#
# NONE OF THE THREE IS EXEMPTED, DELIBERATELY, and the reason is what an exemption would ACQUIT.
# An "argument to a program" exemption acquits `bash "$v.sh" "$DIST"` where that program treats
# the value as a ROOT -- the defect itself, one call frame down. A "cd then git anywhere later"
# exemption acquits `cd "$DIST" … && cat "$DIST/VERSION"`. A pattern-context exemption needs a
# shell-quoting parser, which this file's header already refuses to build for grep patterns. So
# the residue is five archived receipts that would each cost one read if rotated back, against a
# live false-close rate this removes; the trade is recorded here rather than argued each time.
# `receipt_reads_dist_as_path` is DOWNGRADE-ONLY, so every one of those five costs a review and
# none of them costs an entry.
lr_init_rd() {
_RD_GITC1='git -C "${DIST}"'
_RD_GITC2='git -C ${DIST}'
_RD_GITC3='git -C "$DIST"'
_RD_GITC4='git -C $DIST'
_RD_CD1='cd "${DIST}" && git '
_RD_CD2='cd "${DIST}"; git '
_RD_CD3='cd "$DIST" && git '
_RD_CD4='cd "$DIST"; git '
}
receipt_reads_dist_as_path() {
  local t="$1"
  # `cd` FORMS FIRST: each carries the `git ` that the `git -C` strips below would otherwise
  # consume, leaving a `cd "$DIST"` this function would then correctly-but-uselessly refuse.
  t="${t//$_RD_CD1/}"
  t="${t//$_RD_CD2/}"
  t="${t//$_RD_CD3/}"
  t="${t//$_RD_CD4/}"
  t="${t//$_RD_GITC1/}"
  t="${t//$_RD_GITC2/}"
  t="${t//$_RD_GITC3/}"
  t="${t//$_RD_GITC4/}"
  case "$t" in
    *'$DIST'*|*'${DIST}'*) return 0 ;;
    *) return 1 ;;
  esac
}

# --- THE BASE CONTROL FOR AN `sh` RECEIPT ------------------------------------------------------
#
# THE STATE THIS MAKES VISIBLE, and it is the `theirs_has` question one verb along. The
# RECEIPTS-UNDECIDED block at the foot of this file exists to say: this pull moved NEITHER side of
# the predicate, so the verdict is a restatement of the last run rather than a new measurement.
# That block was reachable from `theirs_has` alone. `sh` — the verb most receipts use, and the one
# that runs arbitrary consumer-side commands — exported `$BASE` to every receipt's environment and
# evaluated NOTHING at it, so a receipt that reads the same at both refs was indistinguishable from
# one the pull genuinely moved.
#
# THE CONTROL IS THE RECEIPT ITSELF, RE-RUN WITH `$THEIRS` REBOUND TO `$BASE`, through the
# byte-identical `$sh_prog` and the byte-identical env export list. Nothing else can answer the
# question: the predicate is an arbitrary one-liner, so there is no text to parse and no second
# implementation that would be anything but an opinion about it.
#
# THREE-WAY, NEVER TWO, AND TWO OF THE THREE ARMS FAIL OPEN. A base control that exits 126 or 127
# NEVER RAN — that is the "command not found / subject renamed" status the `126|127)` arm below
# already refuses to read as a fix — so "it reproduced at base as well" is FALSE for it, and a
# two-arm rule would score the row *decided* on a control that produced no measurement. Refusals
# are counted separately and enter no numerator.
#
# ELIGIBILITY, AND EACH EXCLUSION IS STATED IN THE EMITTED ROW rather than left to be inferred
# from a number:
#
#   BUCKET 1 ONLY. A receipt naming neither `$THEIRS` nor `$DIST` reads only the consumer's
#   installed tree, which re-verification has not touched; rebinding a ref it never mentions
#   cannot move it, so the control would answer SAME on every one of them and the count would be
#   a measure of the partition rather than of the pull.
#
#   MINUS RECEIPTS NAMING `$BASE`. The rebinding makes such a receipt compare base against base.
#   MEASURED, seeded: a `git diff "$BASE" "$THEIRS"` receipt reads rc=0 at theirs and rc=1 under
#   the rebinding — it does not merely mis-measure, it FLIPS to the CLOSE direction, which is the
#   verdict this file's header names as the one that loses information permanently.
#
#   MINUS RECEIPTS READING `$THEIRS_TREE`. `theirs_tree()` materializes a tree AT THEIRS; there is
#   no base twin, so the rebinding leaves such a receipt reading theirs on both sides and the
#   control answers SAME by construction. Materializing a second tree is a second archive, a second
#   extraction and a second cleanup owner for a partition the live corpus does not currently
#   populate, so it is EXCLUDED and the exclusion is reported.
#
# AND THE DIFFERENTIAL IS GUARDED BEFORE IT IS READ. `refs_differ()` refuses a run where `$BASE`
# and `$THEIRS` are the same ref, or where `base..theirs` is empty: both sides would then read the
# same tree, every receipt would answer SAME, and a 100% undecided count would be a fact about the
# invocation rather than about the ledger. A pull that moved nothing at all is a different claim,
# and this block makes it by saying nothing.
lr_init_shdiff() {
SH_DIFF_STATE=""       # "" not attempted | yes | no
}
refs_differ() { # 0 = base..theirs is a real, non-empty differential; 1 = there is nothing to read
  case "$SH_DIFF_STATE" in
    yes) return 0 ;;
    no)  return 1 ;;
  esac
  SH_DIFF_STATE=no
  [ -n "$BASE" ] && [ -n "$THEIRS" ] || return 1
  [ "$BASE" != "$THEIRS" ] || return 1
  # NOT PIPED INTO `grep -c`: this file runs under `pipefail`, and the emptiness of the output is
  # the whole answer, so it is read as a STRING rather than as a status.
  local _d
  _d="$(git -C "$DIST" -c core.quotePath=false diff --name-only "$BASE" "$THEIRS" 2>/dev/null)"
  [ -n "$_d" ] || return 1
  SH_DIFF_STATE=yes
  return 0
}
sh_base_eligible() { # <receipt-text> -> 0 eligible; 1 not, TALLYING which exclusion refused it
  # EACH EXCLUSION IS COUNTED, NOT MERELY APPLIED, so the row below can name the classes that
  # ACTUALLY HAVE MEMBERS in this run rather than reciting all three on every ledger. A stated
  # exclusion with nothing in it is a sentence the operator cannot check against anything, and
  # three of them on a ledger where one applies is how a detail becomes one nobody reads.
  #
  # `$THEIRS_TREE` FIRST, because the unbraced spelling is a PREFIX of `$THEIRS` and would
  # otherwise be admitted by the bucket-1 arm below by accident.
  case "$1" in
    *'$THEIRS_TREE'*|*'${THEIRS_TREE}'*)
      sh_ex_tree=$(( ${sh_ex_tree:-0} + 1 )); return 1 ;;
  esac
  case "$1" in
    *'$BASE'*|*'${BASE}'*)
      sh_ex_base=$(( ${sh_ex_base:-0} + 1 )); return 1 ;;
  esac
  case "$1" in
    *'$THEIRS'*|*'${THEIRS}'*|*'$DIST'*|*'${DIST}'*) return 0 ;;
  esac
  sh_ex_neither=$(( ${sh_ex_neither:-0} + 1 ))
  return 1
}
sh_base_rc() { # <sh_prog> -> the receipt's status with $THEIRS REBOUND to $BASE
  # THE EXPORT LIST IS THE ONE AT THE EVALUATION SITE, ONE BINDING APART. A control that also
  # differed in its environment would be a second program, and its disagreement would say nothing
  # about the refs.
  #
  # `</dev/null` IS PART OF THAT EXPORT LIST'S TWIN, NOT AN ADDITION TO IT: the evaluation site
  # carries the same redirect, for the reason recorded there -- this is called from inside the
  # entry loop, and without it a receipt that reads stdin eats every entry after its own.
  # PREFIX ASSIGNMENTS, NEVER `env`: bash exports a temporary assignment before a FUNCTION call to
  # every command that function runs, and `env` is a binary the hermetic tool farm does not carry
  # (measured: every receipt exited 127 under it).
  ( : )
  DIST="$DIST" BASE="$BASE" THEIRS="$BASE" CONSUMER="$CONSUMER" THEIRS_TREE="$THEIRS_TREE" \
    cr_run "$CONSUMER" bash -c "$1" </dev/null >/dev/null 2>&1
}
sh_base_control() { # <receipt-text> <sh_prog> <theirs-side rc> -- accumulates, emits nothing
  # SBC_CLOSE_AT_BASE IS THIS CALL'S OWN ANSWER, for the CLOSE-CANDIDATE detail the caller emits
  # next: 1 only when the close side ALSO exited non-zero at base, the same per-receipt fact the
  # RECEIPTS-UNDECIDED numerator counts. Reset FIRST, so an early return never leaves the previous
  # receipt's answer standing.
  SBC_CLOSE_AT_BASE=0
  refs_differ || return 0
  sh_base_eligible "$1" || return 0
  local _brc
  sh_base_rc "$2"; _brc=$?
  case "$3" in
    0) sh_live_total=$(( ${sh_live_total:-0} + 1 )) ;;
    *) sh_close_total=$(( ${sh_close_total:-0} + 1 )) ;;
  esac
  case "$_brc" in
    126|127)
      # THE CONTROL REFUSED. It never ran, so it decides nothing in either direction.
      sh_refused=$(( ${sh_refused:-0} + 1 ))
      return 0 ;;
  esac
  # SAME DIRECTION AT BOTH REFS = the pull moved neither side of this predicate. On the STILL-LIVE
  # side that is an exit 0 at base as well; on the CLOSE side it is a non-zero at base as well,
  # which means the receipt was ALREADY "no longer reproducing" before the pull.
  if [ "$3" -eq 0 ]; then
    [ "$_brc" -eq 0 ] && sh_live_undecided=$(( ${sh_live_undecided:-0} + 1 ))
  else
    [ "$_brc" -ne 0 ] && { sh_close_undecided=$(( ${sh_close_undecided:-0} + 1 )); SBC_CLOSE_AT_BASE=1; }
  fi
  return 0
}

# --- IS AN `sh` RECEIPT FALSIFIABLE BY A PULL AT ALL? -------------------------------------------
#
# A `verify: sh` receipt runs `cd "$CONSUMER" && { … }`, so a receipt that names neither `$THEIRS`
# nor `$DIST` reads the consumer's INSTALLED copy and nothing else. Reverify runs BEFORE the apply,
# so that copy is still the BASE blob: nothing in `base..theirs` can move the predicate, exit 0
# means STILL-LIVE, and it will mean STILL-LIVE on the pull that lands the fix and on every pull
# after it. The receipt is not wrong about what it measures; it is measuring a tree the pull has
# not touched yet.
#
# MEASURED on the reference consumer, 41 live `sh` receipts: 28 name `$THEIRS` or `$DIST`, 13 name
# neither. No receipt names `$BASE` without also naming `$DIST` (checked with `grep -F` -- a BRE
# `$DIST` never matches on BSD grep, where a mid-pattern `$` is still an anchor, and that false
# zero is how this set was first miscounted).
#
# THIS IS NOT A TOKEN PROBLEM AND MUST NOT BE ATTACKED AS ONE. The motivating entry,
# `PC-S337-APPLY-DRIFT-REFILE-NO-MAPPER-ARM-IS-NOT-PARALLEL-SAFE`, greps
# `tests/fixtures/apply-drift-refile/run.sh`, which is byte-identical to its blob at base -- so a
# receipt quoting exactly the RIGHT token there is just as permanently green as one quoting the
# wrong one. What decides the verdict is WHICH TREE is read, and that is carried by the receipt's
# text: the refs it does or does not mention. An earlier design tried to decide it by parsing the
# grep patterns out of the one-liner -- alternation splitting, BRE/ERE/-F grammar -- and scored
# roughly one useful finding in six. The pattern grammar is not the signal, and no amount of
# parsing makes it one. There is no grep-pattern parsing below and there must not be.
#
# THREE OUTCOMES ON THE rc=0 SIDE, AND ONLY ONE OF THEM IS A DEFECT:
#
#   1. The receipt references `$THEIRS`/`$DIST`. It consults upstream, so a pull can flip it. The
#      STILL-LIVE row stays BYTE-UNCHANGED -- 28 of the 41, including the two entries an earlier
#      design libelled (`PC-S299-UPSTREAM-SHIPS-TWO-REVIEW-VERDICT-VOCABULARIES` and
#      `PC-S296-REJECTION-CARRIES-UNRELATED-GAPS`).
#   2. Consumer-side only, and NO path it names is a file upstream ships. The entry is a standing
#      CONSUMER-SIDE invariant -- the three `PC-S312-*-STAYS-RETIRED` falsifiability watchdogs, a
#      `.pre-commit-config.yaml` wiring, the consumer's own `scripts/ai-dlc-local/` tests. There is
#      nothing upstream for a pull to observe, so the entry is unfalsifiable BY CONSTRUCTION and
#      that is NOT a receipt defect. STILL-LIVE, with a DETAIL saying no pull can settle it.
#      Reporting these as faults would file nine healthy entries as broken, which is how a status
#      becomes one an operator skims.
#   3. Consumer-side only, and at least one named path IS a file upstream ships. This is the
#      defect: the receipt reads the installed copy of a file the apply is about to replace, so it
#      cannot observe the fix even in principle. NEEDS-REVIEW under the existing
#      `unfalsifiable predicate:` prefix -- the same vocabulary the two-ref guards above emit.
#
# NO NEW STATUS TOKEN, DELIBERATELY. Bucket 2 is a STILL-LIVE with a longer DETAIL and bucket 3 is
# a NEEDS-REVIEW; both words are already in this tool's vocabulary and in the contract SKILL.md
# states. A fourth verdict word would need a row in the distribution's derived vocabulary index and
# an invariant binding it, for a distinction the DETAIL already carries. That index is a dev-repo
# doc install.sh does not ship, so it is described rather than cited: a path named here would be
# dead in every consumer tree, which is what the dead-doc-ref gate caught on this very line.
#
# THE consumer->core DIRECTION IS DERIVED, NEVER INVERTED BY HAND. `map_consumer()` in
# preclassify.sh is the single home of core->consumer, and a private inverse table here would be a
# second mapping: right for one layout, silently wrong in the other, and stale the first time a
# subtree moves. That is the exact fallback `apply.sh` refuses to make ("refusing to guess consumer
# paths"). So the inverse is BUILT -- every `core/` path at theirs pushed through the REAL
# `map_consumer()`, recorded as `consumer<TAB>core`. 496 paths at the measured ref; one table per
# invocation, built on FIRST USE, so a ledger with no consumer-side `sh` receipt pays nothing.
#
# UNDECIDABLE NEVER MANUFACTURES A VERDICT. If `map_consumer()` cannot be lifted, or the receipt
# names no path-shaped subject at all, the entry keeps today's STILL-LIVE and the DETAIL says the
# check did not run -- the shape the consumer-reachability arm above already uses, for the same
# reason. A missed receipt leaves the verdict where it was; a wrong NEEDS-REVIEW accuses a healthy
# entry, and only one of those two errors is recoverable by reading.
#
# bash 3.2: no associative arrays, so the table is a temp file and the lookup is an exact field
# compare. Removed on EXIT.
#
# TWO WAYS TO BE UNDECIDABLE, AND THE DETAIL MUST NOT NAME THE WRONG ONE. `CORE_MAP_WHY` carries
# the cause into the row: a message asserting the lift failed, printed on a run where the lift
# worked and the REF was wrong, sends the reader to the wrong file. This file's own header already
# records the cost of a status whose name asserts more than it observed.
lr_init_coremap() {
CORE_MAP=""          # <consumer-path><TAB><core-path> for every core file at THEIRS
CORE_MAP_STATE=""    # "" not attempted yet | ok | unavailable
CORE_MAP_WHY=""      # why it is unavailable, rendered verbatim into the undecidable row
}
# THE ONE EXIT HANDLER, AND IT CLEANS BOTH TEMPORARIES. The materialized theirs tree is removed
# here rather than by a second `trap … EXIT`: bash traps REPLACE each other, so a second
# registration would silently delete this one and leak the consumer->core table on every run.
#
# IT REMOVES `$THEIRS_TREE_OWNED`, NEVER `$THEIRS_TREE`, AND THAT DISTINCTION IS NOT PEDANTRY.
# `rm -rf` on whatever a variable happens to hold is one bad assignment away from deleting a real
# tree, and the assignment does not have to be malicious: MEASURED while building this change's
# own mutation battery, a mutant that bound `THEIRS_TREE="$DIST"` -- the obvious way to express
# "the tree is the checkout" -- made this handler delete the fixture's distribution REPOSITORY,
# and six arms downstream failed with symptoms that pointed at the guard rather than at the
# `rm`. `THEIRS_TREE_OWNED` is written ONLY beside the `mktemp -d` that created the directory, so
# the handler can only ever remove a directory this process made.
lr_init_ttowned() {
THEIRS_TREE_OWNED=""
}
# THE STAGING DIRECTORY for every producer this file used to read through `< <( )`, and for every
# here-string and heredoc it used to read. ONE per run, made ONLY in the main shell, and no longer
# lazy: the entry loop stages its own input here, so every run makes it once, just before that
# loop. The call sites below still call this first; a second call is a no-op. The two receipt readers run inside a
# caller's `$( )`, where a directory made on first use would be forgotten when the subshell ends,
# so the caller calls `lr_stage_ready` first. Removed by `core_map_cleanup`, through
# `LR_STAGE_OWNED`, for the reason `THEIRS_TREE_OWNED` records.
lr_init_stage() {
LR_STAGE=""
LR_STAGE_OWNED=""
}
lr_stage_ready() { # 0 = $LR_STAGE is a directory this run made; 1 = it could not be made
  [ -n "$LR_STAGE" ] && return 0
  local _d
  _d="$( ( mktemp -d "${TMPDIR:-/tmp}/ledger-reverify-stage.XXXXXX" ) 2>/dev/null )" || return 1
  [ -n "$_d" ] && [ -d "$_d" ] || return 1
  LR_STAGE="$_d"; LR_STAGE_OWNED="$_d"
  return 0
}
# A receipt reader that could not split its receipt is not a verdict in either direction, and the
# row it would have decided cannot be emitted. Refused for the WHOLE run, exit 2 -- the status this
# file already uses for a refusal it cannot survive (`CLOSE_AWK` above) and the one
# `emit-report.sh` renders as `DETECTOR-REFUSED`, never as `none`.
lr_refuse() { # <what did not run>
  echo "ledger-reverify: refusing to re-verify: $* — no row for this entry or any after it was decided, so this run is not a clean corpus" >&2
  exit 2
}
core_map_cleanup() {
  [ -n "${CORE_MAP:-}" ] && rm -f "$CORE_MAP"
  [ -n "${THEIRS_TREE_OWNED:-}" ] && rm -rf "$THEIRS_TREE_OWNED"
  [ -n "${LR_STAGE_OWNED:-}" ] && rm -rf "$LR_STAGE_OWNED"
  # lib.sh's `ai_dlc_memo_cleanup` removes ONLY `$AI_DLC_MEMO_OWNED` -- a directory THIS
  # process's own `ai_dlc_memo_dir()` created with `mktemp -d` -- and is a no-op when this
  # process instead borrowed `AI_DLC_RECONCILE_MEMO` from an orchestrator (`emit-report.sh`)
  # that owns cleaning it up itself. Calling it unconditionally here is therefore safe on
  # both paths; it replaces this file's own former private `BLOB_MEMO_OWNED` cleanup, which
  # no longer exists now that `memo_show`/`memo_has_path` are lib.sh's alone (I21).
  command -v ai_dlc_memo_cleanup >/dev/null 2>&1 && ai_dlc_memo_cleanup
  return 0
}
lr_main_trap() {
trap core_map_cleanup EXIT
}

# --- $THEIRS_TREE: THE DISTRIBUTION AT `theirs`, AS A DIRECTORY A RECEIPT MAY READ -------------
#
# The header records why this exists: `$DIST` is a CHECKOUT and a receipt that reads it as a path
# measures whatever the operator last checked out. A receipt needs SOME path-readable view of the
# distribution at theirs -- the two real shapes on the reference consumer both ran a validator
# extracted from theirs with `AI_DLC_PROJECT_ROOT` pointed at a distribution root -- so refusing
# the `$DIST` form without providing one would only move the defect into a receipt nobody can
# write. This is that view.
#
# `git archive | tar -x`, NEVER `git worktree add`. A worktree WRITES to the distribution repo's
# `.git/worktrees`, and this tool runs inside a fixture pool twelve-wide against one dist repo, so
# a worktree per receipt is a mutation of the subject under test and a concurrency hazard besides.
# `git archive` reads and writes nothing in the repo.
#
# LAZY, ON THE FIRST RECEIPT WHOSE TEXT NAMES IT -- the `core_map()` pattern above, for the same
# reason: a ledger with no `$THEIRS_TREE` receipt pays nothing, and this fixture's own suite unit
# is already the third-longest. Built once per invocation, not once per receipt: the failure is
# set BEFORE the work so a failed build short-circuits instead of retrying an extraction per row.
#
# A FAILED MATERIALIZATION IS NEEDS-REVIEW, NEVER A VERDICT. An empty or missing tree would make
# every read inside it fail, every receipt exit non-zero, and every entry read CLOSE-CANDIDATE --
# the one verdict that loses data, manufactured from a tool failure. The caller below refuses.
#
# REMOVED BY `core_map_cleanup` ABOVE, WHICH IS THE SINGLE EXIT HANDLER. No second `trap` is
# registered anywhere in this file, for the reason recorded at that function.
#
# A CONSUMER'S INSTALLED ENGINE PREDATES THIS VALUE, AND THAT CANNOT BE FIXED FROM HERE.
# Re-verification runs on the engine the consumer LAST INSTALLED, so a receipt adopting
# `$THEIRS_TREE` before the consumer has pulled this release runs under an engine that never
# exports it: `$THEIRS_TREE/VERSION` expands to `/VERSION`, the read fails, the receipt exits
# non-zero, and the old engine reads that as CLOSE-CANDIDATE. `set -u` does not fire (the engine
# `bash -c`s the receipt without it), `bash -n` parses it happily, and
# `receipt_absent_subjects` skips the token because it carries a `$`.
#
# SO EVERY `$THEIRS_TREE` RECEIPT OPENS WITH `[ -n "${THEIRS_TREE:-}" ] || exit 127;`. 127 is
# already the "subject renamed or deleted" status the `126|127)` arm below turns into
# NEEDS-REVIEW, in EVERY engine version that has ever shipped this verb — so the guarded receipt
# degrades to a review on an old engine instead of a false close, using a path that is already
# there rather than one this release would have to deliver. The residual window is a receipt
# written WITHOUT the guard between this release and a consumer's pull of it; nothing in this
# file can close that, because the engine that would refuse it is the one not yet installed.
lr_init_theirstree() {
THEIRS_TREE=""       # the materialized tree, or "" when not built
THEIRS_TREE_STATE="" # "" not attempted | ok | unavailable
THEIRS_TREE_WHY=""   # why it is unavailable, rendered verbatim into the refusal row
}
theirs_tree() { # 0 = $THEIRS_TREE holds a tree at THEIRS; 1 = UNAVAILABLE, nothing was built
  case "$THEIRS_TREE_STATE" in
    ok)          return 0 ;;
    unavailable) return 1 ;;
  esac
  THEIRS_TREE_STATE=unavailable
  THEIRS_TREE_WHY="a temp directory for the materialized theirs tree could not be created"
  local _d _tar
  # NAMED WITH THIS ENGINE'S OWN PREFIX, and that is not cosmetic. A bare `mktemp -d` is
  # indistinguishable from every other process's temp directory, so anything asking "did THIS
  # run materialize a tree" has to count the host's whole `tmp.*` population -- which any other
  # process moves, at any moment, for reasons that have nothing to do with this engine.
  # MEASURED: the fixture's laziness arm, written that way, went red once in three runs on a
  # busy host, and under a twelve-wide pool that is a guaranteed intermittent. The prefix makes
  # the question answerable by name.
  _d="$( ( mktemp -d "${TMPDIR:-/tmp}/ledger-reverify-theirs.XXXXXX" ) 2>/dev/null )" || return 1
  [ -n "$_d" ] && [ -d "$_d" ] || return 1
  # BOTH SET HERE AND NOWHERE ELSE: `_OWNED` is what the EXIT handler removes, so it records the
  # directory this process CREATED rather than whatever `$THEIRS_TREE` is currently bound to.
  THEIRS_TREE="$_d"
  THEIRS_TREE_OWNED="$_d"
  # `${THEIRS}` BRACED throughout: unbraced, zsh's history modifiers eat the next character and
  # the ref resolves to garbage, which git reports as an EMPTY tree -- i.e. as a clean absence.
  # A FILE, not a pipe: under `pipefail` a `git archive | tar` pipeline reports the reader's
  # status, so an archive that failed mid-stream reads as a successful extraction of nothing.
  THEIRS_TREE_WHY="'git archive ${THEIRS}' failed in '$DIST' (a bad ref, or a repository that does not resolve it)"
  _tar="$_d/.theirs.tar"
  ( git -C "$DIST" archive --format=tar "${THEIRS}" ) > "$_tar" 2>/dev/null || return 1
  [ -s "$_tar" ] || return 1
  THEIRS_TREE_WHY="the archive of ${THEIRS} could not be extracted"
  ( tar -xf "$_tar" -C "$_d" ) 2>/dev/null || return 1
  rm -f "$_tar"
  # AN EMPTY TREE IS A FAILURE, NOT A MAPPING WITH NOTHING IN IT. A real distribution ref always
  # carries `core/`, so an extraction that produced nothing is a bad ref or a broken tar, and
  # answering a receipt from it would turn "the file is not there" into a close.
  THEIRS_TREE_WHY="the materialized tree of ${THEIRS} came back EMPTY, which is a bad ref or a broken extraction rather than a distribution with nothing in it"
  [ -d "$_d/core" ] || return 1
  THEIRS_TREE_WHY=""
  THEIRS_TREE_STATE=ok
  return 0
}
core_map() { # 0 = $CORE_MAP holds the table; 1 = UNDECIDABLE, nothing was built
  case "$CORE_MAP_STATE" in
    ok)          return 0 ;;
    unavailable) return 1 ;;
  esac
  # Set BEFORE the work, so every later caller short-circuits on a failure instead of retrying a
  # 496-path build once per receipt.
  CORE_MAP_STATE=unavailable
  CORE_MAP_WHY="map_consumer() could not be lifted from $SELF/preclassify.sh"
  # THE LIFT IS apply.sh's, VERBATIM -- one function out of preclassify.sh by its own header and
  # closing brace. `command -v` is the guard and it is not optional: an awk range that matches
  # nothing yields an EMPTY string, `eval ""` succeeds, and the caller then runs with no mapping at
  # all. That is the refusal apply.sh:170 exists for, one file along.
  eval "$(awk '/^map_consumer\(\) \{/,/^\}/' "$SELF/preclassify.sh" 2>/dev/null)" 2>/dev/null || return 1
  command -v map_consumer >/dev/null 2>&1 || return 1
  CORE_MAP_WHY="a temp file for the derived consumer→core table could not be created"
  CORE_MAP="$(mktemp)" || { CORE_MAP=""; return 1; }
  # `${THEIRS}` BRACED: unbraced, zsh's `:c`/`:t` history modifiers eat the next character and the
  # ref resolves to garbage -- which git reports as an empty tree, i.e. as a clean absence.
  # STAGED, WITH ls-tree's STATUS READ. As `done < <(git … ls-tree …)` a listing that failed
  # PART-WAY left a non-empty partial table, which the emptiness guard below passes -- and a
  # consumer path missing from a partial table reads as "upstream ships none of these", the
  # bucket-2 all-clear. A failed listing is UNAVAILABLE, this function's own refusal.
  CORE_MAP_WHY="a staging directory for the theirs listing could not be created"
  lr_stage_ready || return 1
  CORE_MAP_WHY="'git ls-tree -r ${THEIRS} -- core/' failed in '$DIST', so the derived consumer→core table would be partial or empty"
  ( git -C "$DIST" -c core.quotePath=false ls-tree -r --name-only "${THEIRS}" -- core/ ) > "$LR_STAGE/core-map-ls-tree" 2>/dev/null || return 1
  while IFS= read -r _cp; do
    [ -n "$_cp" ] || continue
    printf '%s\t%s\n' "$(map_consumer "$_cp")" "$_cp"
  done < "$LR_STAGE/core-map-ls-tree" > "$CORE_MAP"
  # An EMPTY table is not a mapping with nothing in it: `core/` is never empty at a real ref, so
  # this is a bad ref or a bad repo, and answering "upstream ships none of these" from it would
  # turn every bucket-3 receipt into a bucket-2 all-clear -- an undecidable input manufacturing the
  # ONE verdict here that says "nothing to fix".
  CORE_MAP_WHY="the derived consumer→core table came back EMPTY (no core/ path at the theirs ref in '$DIST'), which is a bad ref or a bad repo rather than a mapping with nothing in it"
  [ -s "$CORE_MAP" ] || return 1
  CORE_MAP_WHY=""
  CORE_MAP_STATE=ok
  return 0
}

# <consumer-relative path> -> the core path at theirs that installs to it, or "" when upstream
# ships no such file.
#
# `$1 == q` is an exact FIELD compare, so a path carrying `.` or `-` needs no regex escaping to get
# wrong. `awk -v` strips one level of escaping, which cannot bite here: receipt_path_tokens keeps no
# backslash in a token. A FILE argument, never a pipe -- `grep -q` fed from a pipe answers with the
# writer's EPIPE once the output outgrows the buffer, and reports NOT-FOUND on a match.
core_for_consumer_path() { awk -F'\t' -v q="$1" '$1 == q { print $2; exit }' "$CORE_MAP"; }

# receipt_named_subjects <sh-receipt> -> "<consumer-path><TAB><core-path-or-empty>" per distinct
# path-shaped subject the receipt names. Requires core_map() to have succeeded.
#
# WHY THIS DOES NOT REUSE receipt_absent_subjects' PREFIX WHITELIST, which is the obvious move.
# That function must decide EXISTENCE against `$CONSUMER`, where an unrecognised token yields a
# bogus "does not exist", so it whitelists the consumer's own top-level homes. Here the DERIVED
# TABLE is the filter: a token that is not a consumer path simply fails to match. The whitelist
# would also have to GROW a `tests/` row to see the motivating entry at all -- one more hand-listed
# home, which is the thing the table exists to replace.
#
# A `/` IS REQUIRED AND A LEADING `/` DISQUALIFIES. A receipt that has `cd`-ed to the consumer root
# addresses its subjects relatively (or as `$CONSUMER/…`, stripped here); an absolute token is
# `/dev/null` or a `mktemp` scratch path, and `map_consumer()` emits nothing absolute, so it could
# never match anyway. The `/` test only separates bucket 2 from "nothing parsed" -- BOTH of which
# emit STILL-LIVE -- so a junk token cannot manufacture a NEEDS-REVIEW. Only an exact hit in the
# derived table can, and that is the whole reason the accusing direction is keyed on the table.
#
# STAGED, AND A FAILED SPLIT RETURNS 3 for the reason `receipt_absent_subjects` states: this runs
# inside the caller's `$( )`. Here an empty list read as "names no path-shaped subject", which is
# STILL-LIVE with the falsifiability check reported as not run -- a NEEDS-REVIEW the split would
# have raised went silent. Its own staging file, never shared with the absent-subjects reader.
receipt_named_subjects() {
  local p seen=""
  [ -n "$LR_STAGE" ] || return 3
  receipt_path_tokens "$1" > "$LR_STAGE/named-tokens" || return 3
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    p="${p#\$CONSUMER/}"; p="${p#./}"
    case "$p" in *'*'*|*'?'*|*'$'*) continue ;; esac
    case "$p" in /*) continue ;; esac
    case "$p" in */*) : ;; *) continue ;; esac
    case " $seen " in *" $p "*) continue ;; esac
    seen="$seen $p"
    printf '%s\t%s\n' "$p" "$(core_for_consumer_path "$p")"
  done < "$LR_STAGE/named-tokens"
  return 0
}

# Every path at THEIRS whose basename equals $1. Compared as a fixed string after splitting
# on "/", so a basename carrying '.' or '-' needs no regex escaping to get wrong. Listed with
# `core.quotePath=false`: a C-quoted line ends `caf\303\251.sh"` and matches no raw basename.
theirs_basename_matches() {
  git -C "$DIST" -c core.quotePath=false ls-tree -r --name-only "$THEIRS" 2>/dev/null |
    awk -v b="$1" '{ n=split($0, p, "/"); if (p[n] == b) print }'
}

# --- consumer reachability: the third ref (see UNFALSIFIABLE PREDICATES in the header) -----
#
# SCAN SET IS DERIVED, NEVER LISTED — the same rule the basename fallback above follows.
# `git ls-files` at the consumer gives tracked files only, which drops `.claude/worktrees/`
# (untracked agent checkouts carrying their own copy of this ledger) for free, with no
# --exclude-dir to keep in sync.
#
# TWO EXCLUSIONS, BOTH DERIVED. They are not polish; without them the check reports every
# predicate reachable and catches nothing:
#   - the ledger's own top-level directory, taken from $LEDGER rather than named, so it
#     follows a ledger passed via arg 5. The ledger and the reconcile report quote each
#     predicate verbatim. Measured: 11 of 13 unfalsifiable predicates read as "reachable"
#     through worktree copies of _bmad-output alone.
#   - this script's own basename, taken from $0. Its header quotes "fail-closed by default"
#     and "Check 3 and Check 4 real enforcers" as the canonical errors, so documenting the
#     defect would mask the defect. Only this file is excluded, not the updater directory:
#     entries proposing fixes TO the updater are real and must stay decidable.
# THE STRIP IS PATH ARITHMETIC, NOT STRING SURGERY, AND AN EMPTY RESULT MEANS *NO EXCLUSION*.
#
# This was `${LEDGER#"$CONSUMER"/}` piped through `%%/*` — a literal prefix strip that silently
# yields "" whenever the two arguments are not spelled identically. Measured, four ordinary
# invocations produced "": a ledger outside the consumer tree (arg 5 pointing at /tmp), a
# consumer arg with a trailing slash, a doubled slash, and a `/./` in the path produced ".".
#
# An empty or "." value is not a harmless no-op. It becomes the pathspec `:(exclude)`, which
# excludes the WHOLE TREE, so `git grep` finds nothing and exits 1 — NOT 128. consumer_reachable
# therefore returns 1 (a real "absent"), not 2 (undecidable), and every entry whose substring is
# absent at both refs is reported `unfalsifiable predicate: … absent from the consumer's own
# tracked tree`. A wrong input manufactures a confident finding, and the undecidable branch that
# exists for exactly this case is unreachable. Observed on the reference consumer: one entry
# reported unfalsifiable via arg 5 and STILL-LIVE via the default path, same refs, same ledger.
#
# So: resolve both sides to physical absolute paths and ask whether one contains the other.
#
# AND WHEN THE SUBJECT IS OUT OF TREE, FALL BACK TO THE CONVENTIONAL PATH — do not drop the
# exclusion. Passing arg 5 a copy under /tmp does not remove the consumer's OWN ledger from the
# tree, and that copy quotes every predicate verbatim, so scanning it would make EVERY predicate
# read reachable and the unfalsifiable check would go silently vacuous. Trading the false
# accusation for a false all-clear is the worse half of the same bug. `$LEDGER_DEFAULT` is the
# same expression the subject defaults to, so the two never drift.
lr_main_selfbase() {
SELF_BASE="${BASH_SOURCE[0]##*/}"
}
ledger_top_dir() { # <path> -> its top-level dir relative to the consumer root, or "" if outside
  local _p="$1" _root _abs
  [ -n "$_p" ] || return 0
  _root="$(cr_git "$CONSUMER" rev-parse --show-toplevel 2>/dev/null)" || return 0
  [ -n "$_root" ] || return 0
  _root="$(cr_run "$_root" pwd -P 2>/dev/null)" || return 0
  case "$_p" in /*) _abs="$_p" ;; *) _abs="$CONSUMER/$_p" ;; esac
  _abs="$(cd "$(dirname "$_abs")" 2>/dev/null && pwd -P)/$( ( basename "$_abs" ) )" || return 0
  case "$_abs" in
    "$_root"/*) _abs="${_abs#"$_root"/}"; printf '%s' "${_abs%%/*}" ;;
    *)          : ;;
  esac
}
lr_main_ledgertop() {
LEDGER_TOP="$(ledger_top_dir "$LEDGER")"
[ -n "$LEDGER_TOP" ] || LEDGER_TOP="$(ledger_top_dir "$LEDGER_DEFAULT")"
}

# THE SCAN IS `git grep`, NOT A FILE LIST PIPED INTO xargs.
#
# git grep searches TRACKED files in the working tree, which is the same derived set the
# ls-files version used — `.claude/worktrees/` agent checkouts are untracked and drop out
# for free — but it needs no temp file, no NUL plumbing, and no xargs. That matters beyond
# tidiness: the xargs form died with `unterminated quote` on paths git had quoted, produced
# nothing, and with stderr discarded that abort was indistinguishable from "not found", so
# every predicate read unfalsifiable. Removing the machinery removes the failure mode.
#
# It is also ~40x faster (0.012s vs 0.5s per substring on the reference consumer), which is
# not a micro-optimisation: this runs once per substring per absent-at-both entry, and at 7
# such entries the old form was ~70% of the whole classifier's runtime.
#
# EXIT STATUS IS READ DIRECTLY, three ways: 0 found, 1 not found, anything else (bad
# pathspec, not a repo) UNDECIDABLE. No pipe, so no early-exit SIGPIPE can turn a match into
# a miss — the defect this file's all_present() carried for large files.
# MEMOIZED, for the reason the blob memo above is: the answer is a property of $CONSUMER,
# which no code in this file writes, so it cannot change within one run -- yet it is asked once
# per SUBSTRING of every absent-at-both entry. MEASURED by xtrace on the fixture's own ledger:
# 35 identical `rev-parse --is-inside-work-tree` probes per invocation, all of one directory.
# A scalar, not a file: the answer is one bit and needs no cache directory to survive.
lr_init_scannable() {
CONSUMER_SCANNABLE=""   # "" not asked | 0 scannable | 1 not
}
consumer_scannable() {
  if [ -z "$CONSUMER_SCANNABLE" ]; then
    CONSUMER_SCANNABLE=1
    if cr_git "$CONSUMER" rev-parse --is-inside-work-tree >/dev/null 2>&1 \
       && [ -n "$(cr_git "$CONSUMER" -c core.quotePath=false ls-files 2>/dev/null | head -1)" ]; then
      CONSUMER_SCANNABLE=0
    fi
  fi
  return "$CONSUMER_SCANNABLE"
}

# True iff EVERY substring is found in at least one tracked consumer file. A predicate is
# unfalsifiable when ANY of its substrings can never appear, because all_present() requires
# all of them to match at theirs.
#
# Returns 2 — NOT false — when the consumer cannot be scanned. Undecidable must not
# manufacture a verdict: reporting "unreachable" there would turn a missing input into a
# wall of NEEDS-REVIEW on entries that are fine. The caller says so in DETAIL.
# NEAR-MISS ANCHORS: the case `consumer_reachable` STRUCTURALLY CANNOT REACH.
#
# SKILL.md step 3f says "anchor on a token the fix cannot be written without", and until this
# arm nothing checked it. The unfalsifiability guard above is the only reader of that rule, and
# it fires only when the anchor is absent at base, at theirs AND from the consumer's whole
# tracked tree. An anchor misspelled by ONE CHARACTER against a token the consumer carries in
# unrelated prose satisfies none of that: `consumer_reachable` returns 0, the row is a DECIDED
# `STILL-LIVE`, and a receipt that can never close is byte-indistinguishable from a live defect
# — permanently, including after the fix lands.
#
# MEASURED ON THIS PROGRAM'S OWN WORK, which is why the arm exists rather than the rule alone.
# The reference consumer's `PC-S311` receipt read `theirs_lacks … "skill_commit:"` (underscore)
# while the fix shipping in the same pull writes `skill-commit:` (hyphen). At the fix commit and
# its parent, over the receipt's own path: `skill_commit:` base 0 / theirs 0; `skill-commit`
# base 0 / theirs 1; `PRE-WRITTEN` base 3 / theirs 3 (present-both control); `ZZZ-NO-SUCH` 0 / 0
# (absent-both control). `git grep -lF 'skill_commit:'` matched 80 consumer files against 0 for
# an impossible token — that reachability is exactly what kept the guard silent.
#
# THE DISCRIMINATOR IS THE TWO REFS THIS TOOL ALREADY HOLDS, NOT THE ENTRY'S PROSE. A variant
# that is ABSENT at base and PRESENT at theirs is a spelling that WOULD have closed; the anchor
# as written cannot. That is a claim about the receipt, decided from blobs, and it needs no
# reading of what the author meant. The filing proposed asking whether the entry BODY names a
# near-miss, which is a prose predicate over free text and closable by rewording.
#
# TWO TRANSFORMS ONLY, AND THE NARROWING IS THE ARM. Hyphen/underscore swap and trailing-colon
# strip are the two spellings this ledger's own receipts have actually confused. A wider
# generator — edit distance, case folding, punctuation classes — buys candidates nothing has
# ever produced and widens the false-accusation surface on a row that reads as an accusation.
# FALSE-POSITIVE SET, MEASURED before this shipped, at installed..HEAD over all three real
# corpora: the consumer's live ledger at `main` (5 absent-at-both anchors), at its sprint tip
# (4), and its archive (6 in-population of 43) — ZERO near-miss rows in every one. The seeded
# original spelling reports NEAR-MISS and a seeded absent-at-both anchor with no closing
# variant stays quiet, so the arm discriminates in both directions rather than flagging the
# whole population.
#
# IT REPORTS, IT DOES NOT CLOSE. The verdict is NEEDS-REVIEW: a near-miss means the receipt
# cannot be trusted either way, and turning it into a CLOSE-CANDIDATE on a GUESSED spelling is
# the false-close direction this whole file is built to refuse.
anchor_variants() { # <anchor> -> candidate spellings, the original excluded by the caller
  local _a="$1" _swapped _ch _rest _out=""
  _rest="$_a"
  while [ -n "$_rest" ]; do
    _ch="${_rest%"${_rest#?}"}"
    case "$_ch" in _) _out="$_out-" ;; -) _out="${_out}_" ;; *) _out="$_out$_ch" ;; esac
    _rest="${_rest#?}"
  done
  _swapped="$_out"
  printf '%s\n%s\n%s\n' "$_swapped" "${_a%:}" "${_swapped%:}" | sort -u
}

# Echoes the first variant that is absent at base and present at theirs; empty when none is.
# Multi-substring predicates are skipped: `all_present` requires every substring, so which one
# was misspelled is not derivable and a guess names the wrong token in the row.
# THE TWO BLOBS ARE THE CALLER'S `$LR_TB` / `$LR_BB`, read once with their status and refused
# when unreadable. This used to re-read both and discard both statuses, so an unreadable theirs
# blob was "contains no variant" and an unreadable base blob "lacks every variant" -- the second
# is half of the near-miss test passing on bytes nobody read. `<path>` stays in the signature
# for the call site's readability; the caller sets both blobs for it before calling.
#
# THE VARIANTS ARE STAGED, AND BOTH THE PRODUCER'S STATUS AND THE WRITE'S ARE READ. This read a
# heredoc whose body was `$(anchor_variants …)`: a failed generator and a heredoc bash 3.2 could not
# stage both gave ZERO variants, which is "no near-miss" and lets the row fall through to a decided
# verdict. This runs inside the caller's `$( )`, so it cannot refuse the run itself: it returns 3
# and the CALLER refuses. `$LR_STAGE` is made in the main shell before the entry loop.
near_miss_spelling() { # <path> <anchor> <subs>
  local _a="$2" _subs="$3" _v _tb _bb
  case "$_subs" in ""|*"
"*) return 0 ;; esac
  _tb="$LR_TB"; _bb="$LR_BB"
  anchor_variants "$_a" > "$LR_STAGE/near-miss-variants" || return 3
  while IFS= read -r _v; do
    [ -n "$_v" ] && [ "$_v" != "$_a" ] || continue
    case "$_tb" in *"$_v"*) ;; *) continue ;; esac
    case "$_bb" in *"$_v"*) continue ;; esac
    printf '%s' "$_v"; return 0
  done < "$LR_STAGE/near-miss-variants"
  return 0
}

# THE SUBSTRINGS ARE STAGED, AND A FAILED WRITE REFUSES THE RUN. A heredoc bash 3.2 could not
# stage ran this loop zero times and returned 0, "every substring reachable", which turns an
# UNFALSIFIABLE predicate into a decided STILL-LIVE. `return 2` is not used for it: its row says no
# tracked file list exists at the consumer, which would name the wrong cause. MAIN SHELL ONLY.
consumer_reachable() {
  consumer_scannable || return 2
  printf '%s\n' "$1" > "$LR_STAGE/reachable-subs" \
    || lr_refuse "the substrings of a receipt could not be staged, so their reachability in the consumer could not be checked"
  while IFS= read -r _one; do
    [ -n "$_one" ] || continue
    # NEVER emit a bare `:(exclude)`. Empty means the ledger is outside the tree, so there is
    # nothing of its to exclude — passing the empty pathspec would exclude everything and turn
    # this scan into a machine for false "absent" verdicts.
    ( : )
    if [ -n "$LEDGER_TOP" ]; then
      cr_git "$CONSUMER" grep -qF -e "$_one" -- \
        ":(exclude)$LEDGER_TOP" ":(exclude)*/$SELF_BASE" >/dev/null 2>&1
    else
      cr_git "$CONSUMER" grep -qF -e "$_one" -- \
        ":(exclude)*/$SELF_BASE" >/dev/null 2>&1
    fi
    case "$?" in
      0) : ;;
      1) return 1 ;;
      *) return 2 ;;
    esac
  done < "$LR_STAGE/reachable-subs"
  return 0
}

# `$TV` IS INTERPOLATED INTO `ADOPTED UPSTREAM (v$TV, …)`, A PERMANENT ANNOTATION, so an unread
# VERSION blob must not quietly become the theirs ref. A VERSION CONFIRMED ABSENT at theirs keeps
# the old fallback -- a distribution that ships none is a real state, and the ref is then the most
# honest label there is. A VERSION that is present and could not be read refuses the whole run:
# every row's version text depends on it. Staged rather than piped, so the show's status is read.
#
# AN UNRESOLVABLE THEIRS REF IS NOT THIS CASE AND KEEPS THE OLD FALLBACK. Every read at such a ref
# fails, each per-entry path then refuses as `unreadable`, and a `$THEIRS_TREE` receipt refuses at
# materialization -- the fixture's `theirs-tree-unavailable` arm drives exactly that. Refusing the
# whole run here would replace those per-row findings with one line naming the wrong cause.
lr_main_version() {
_tv_s=0; TV="$(theirs_show VERSION)" || _tv_s=$?
if [ "$_tv_s" -ne 0 ]; then
  _tv_h=0; theirs_has_path VERSION || _tv_h=$?
  if [ "$_tv_h" -ne 128 ] && ( git -C "$DIST" rev-parse -q --verify "${THEIRS}^{commit}" ) >/dev/null 2>&1; then
    lr_refuse "VERSION at theirs ($THEIRS) is unreadable (git show exited $_tv_s, and it is not confirmed absent), so the version every close row names could not be read"
  fi
  TV=""
fi
TV="$(printf '%s' "$TV" | tr -d '[:space:]')"
[ -n "$TV" ] || TV="$THEIRS"

# `$LR_DIST_ONLY`: the names of every `core/fixtures/<name>/` carrying a `.dist-only` marker AT
# THEIRS, ONE PER LINE (a name may carry a space), read by `named_reach`. Derived from the markers -- the declaration
# `install.sh` derives its own copy loop from -- never hand-listed. AT THEIRS, NOT FROM THE DIST
# WORKING TREE, for the reason `preclassify.sh`'s `dist_only()` records: the checkout is whatever
# the operator last checked out. Derived HERE, in the main shell, because `named_reach` runs
# inside `$( )` where a lazily-built set would be rebuilt on every call. `sed -n`, not `grep`: no
# marker at all is an answer, and grep's 1 for it would read as a failed listing.
#
# A FAILED LISTING EXCLUDES NOTHING. The set is then empty, every `core/` path scores `code` as it
# did before this existed, and no naming is demoted on a git error.
#
# `core.quotePath=false`: a C-quoted marker line opens with `"`, the `sed` anchor rejects it, and a
# dist-only fixture with a non-ASCII name dropped out of the set and kept scoring `code`. And
# `LC_ALL=C` on the `sed`, because those bytes are now raw: under a UTF-8 locale BSD `sed` exits 1
# with `illegal byte sequence` on ANY fixture name that is not valid UTF-8, and the `||` below then
# empties the WHOLE set, so every dist-only naming scored `code` again.
LR_DIST_ONLY="$(git -C "$DIST" -c core.quotePath=false ls-tree -r --name-only "${THEIRS}" -- core/fixtures/ 2>/dev/null \
  | LC_ALL=C sed -n 's#^core/fixtures/\([^/]*\)/\.dist-only$#\1#p')" || LR_DIST_ONLY=""
}

# THE ONE LABEL CUT. A label is the text before the first DASH whose prefix has balanced
# parentheses; a DASH inside an open `(` is prose, so `## PC-X (filed ...; renamed ... — see ...)`
# keeps its whole title and label_entry_id (never widened) then sees the id plus ONE balanced
# group. No such DASH leaves the line whole. Every site that cuts a label calls this.
ledger_label_cut_awk() {
  printf '%s\n' 'function label_cut(l,   off, rest, p, abs, pre, t, o, c) {
  off = 0; rest = l
  while ((p = index(rest, DASH)) > 0) {
    abs = off + p; pre = substr(l, 1, abs - 1); t = pre
    o = gsub(/\(/, "", t); c = gsub(/\)/, "", t)
    if (o <= c) return pre
    off = abs; rest = substr(l, off + 1)
  }
  return l
}'
}

# Extract (label<TAB>ordinal<TAB>directive) for each OPEN entry carrying a verify: line, plus
# ONE `0/0` row (directive `-`) for each OPEN id-keyed entry carrying none -- that row reaches
# the naming query and nothing else. An entry is a top-level `- **…**` bullet, a column-0
# bare-bold `**<id>** — …` record, OR a `##`-`######` heading; any one ends the entry before it,
# except an id-less heading deeper than its id-keyed heading entry, which is a subsection of it.
# `ADOPTED UPSTREAM` anywhere in the entry marks it closed → skip. Piped into a while-read
# loop rather than `mapfile` so it runs under bash 3.2 (macOS), like the sibling reconcile
# classifiers.
#
# DASH is passed in rather than written as an awk escape: it is a multibyte em dash, and
# `\xNN` escapes are not portable across the awks this ships to (BSD awk on macOS, gawk and
# mawk on Linux). A label is the text before the first " — " at parenthesis depth 0
# (label_cut), so `## PC-FOO — long prose title (filed …)` labels as `PC-FOO` and
# `## PC-FOO (filed …; renamed … — see …)` keeps its whole title.
#
# BOTH SHAPES SPLIT ON THE DASH, AND NEITHER TRUNCATES. The split was on the heading arm only,
# and both arms then clipped the result to 70 characters. The label is the ENTRY column of this
# tool's output and the name `emit-report.sh` renders into the operator's report; it is a join
# key back into the ledger, and a clipped key does not grep. Measured on the reference consumer:
# TEN of 41 rows came out at exactly 70 bytes, five of them a bullet's whole prose title because
# the bullet arm never split, one clipped mid-word inside `(original` — two of which the operator
# read as garbage rows in a real report. The cap was undocumented and had no padding counterpart
# anywhere, so it was never column formatting; it was a silent clip.
#
# A bullet whose bold title WRAPS gets its whole first line, because `sub(/\*\*.*/)` finds no
# closing `**` there. That is complete and greppable and visibly not an id, which is the honest
# output for a malformed entry. Narrowing the bullet predicate to "closing ** on this line" would
# instead DROP such an entry, and the reference consumer has a live one.
#
# OPEN ENTRIES OF THE LIVE LEDGER ONLY, and this is the one extraction every reader shares. The
# rotation archive is read by NO reader here, so no row depends on whether it exists (see
# `named_sibling` for the reader that used to). The close rule stays on its one line below, the
# line `lib.sh` lifts and requires to be unique.
lr_entries() { # <ledger-file> -> label TAB ord TAB directive, one row per receipt
  awk -v DASH=' — ' "$(ledger_entry_awk)$(ledger_label_cut_awk)"'
  # An ENTRY LINE closes its own entry two ways. A marker anywhere on it is one: the withdrawal
  # lives in the heading (`## PC-FOO — **WITHDRAWN …**`) and the fork-retirement records are
  # bullets whose title ends `→ ADOPTED UPSTREAM (v…)`. The retained-copy parenthetical is the
  # other: when a withdrawn entry is superseded, the honest convention keeps its original text
  # under a heading carrying `(original text, retained for the record)` — and that copy carries
  # no marker of its own, so it re-reported HAND-REVIEW forever, asking an operator to adjudicate
  # a defect that was retracted as false. The withdrawal marker closes the superseder; this
  # closes the copy it supersedes.
  function entry_line_closes(s) {
    return (s ~ /ADOPTED UPSTREAM|WITHDRAWN|CLOSED AS REJECTED/) || (s ~ /\(original text, retained for the record\)/)
  }
  # EVERY RECEIPT, NOT THE LAST ONE. `directive` was a scalar assigned inside a per-line rule, so
  # an entry carrying two line-leading `verify:` lines had its first silently overwritten — no row,
  # no warning, and the surviving verdict answering a question the operator did not ask. That is
  # the subject PC-S296 names. v0.153.0 anchored the match to a line start, which closed the
  # PROSE-MENTION arm of the same defect, and the entry was then wrongly recorded upstream as
  # absorbed on that basis — a citation read as a fix. Reproduced at v0.183.0: an entry with
  # `theirs_has` (STILL-LIVE) followed by `theirs_lacks` on an absent token emitted ONLY the second
  # row, while the same entry carrying the first receipt alone emitted STILL-LIVE.
  #
  # An entry now emits one row PER receipt, tagged with its ordinal. THE AGGREGATE RULE IS THAT AN
  # ENTRY CLOSES ONLY WHEN EVERY RECEIPT CLOSES, and printing them all is what enforces it: a
  # CLOSE-CANDIDATE row can no longer hide a STILL-LIVE one, and ledger-rotate.sh archives only on
  # an explicit `**ADOPTED UPSTREAM (v` annotation by the operator, so the close stays a human act taken
  # with every row in view.
  #
  # AN OPEN ID-KEYED ENTRY WITH NO RECEIPT EMITS ONE `0/0` ROW, AND THAT ROW REACHES ONLY THE NAMING
  # QUERY. Upstream history naming an entry is a property of the ENTRY, not of its receipt, and the
  # has_verify gate made every receipt-less entry invisible to it. Measured on the reference
  # consumer: 14 open id-keyed entries carried no receipt, 12 of them named by upstream history,
  # and all 14 emitted nothing. The filter is ledger_entry_id() -- the shared id rule -- so a
  # prose-titled or all-caps non-id heading stays silent: feeding prose to `git log --grep`
  # matches by common words. The loop below lets `0/0` emit NAMED-UPSTREAM(-AMBIGUOUS) and then
  # skips the verb dispatch, so no receipt verdict is ever invented for it.
  # DEFENCE IN DEPTH NOW, NOT THE GUARD: the naming path no longer depends on this filter.
  # `named_absorbed` and `named_ambiguous` each refuse a label that label_entry_id refuses,
  # so a RECEIPTED prose label -- which this filter never saw, since it gates
  # only the receipt-less 0/0 row -- is refused there too. Kept so a 0/0 row is never emitted for
  # a label no naming query would ask about.
  function flush(){
    if (has_verify && !closed && label != "")
      for (di = 1; di <= dn; di++)
        printf "%s\t%s\t%s\n", label, di "/" dn, dv[di]
    if (!has_verify && !closed && label != "" && ledger_entry_id(label) != "")
      printf "%s\t%s\t%s\n", label, "0/0", "-"
    has_verify=0; closed=0; label=""; dn=0
  }
  {
    shape = ledger_entry_shape($0)
    if (__lef_idl != "" && label != "" && ledger_entry_id(label) == "") { label = __lef_idl; next }
    if (shape == "bullet") {
      flush()
      l=$0; sub(/^(- )?\*\*/,"",l); sub(/\*\*.*/,"",l)
      l=label_cut(l)
      sub(/[[:space:]]+$/,"",l)
      gsub(/`/,"",l); label=l
      if (entry_line_closes($0)) closed=1
      next
    }
    if (shape == "heading") {
      flush()
      l=$0; sub(/^#+[ \t]*/,"",l)
      l=label_cut(l)
      sub(/[[:space:]]+$/,"",l)
      gsub(/`/,"",l); label=l
      if (entry_line_closes($0)) closed=1
      next
    }
  }
  # THREE WAYS AN ENTRY IS DONE, AND THIS LINE IS THE SINGLE HOME OF THAT SET. `ADOPTED UPSTREAM`
  # closes an entry upstream took. `WITHDRAWN` closes one whose PREMISE WAS FALSE — the author
  # found the defect they filed does not exist. `CLOSED AS REJECTED` closes a candidate upstream
  # ADJUDICATED as by-design: the premise held, upstream considered it, and the answer was no.
  # All three are finished; none wants a verdict on the next pull, and none can be settled by a
  # receipt — there is no defect left for a receipt to test in any of the three.
  #
  # Measured on the reference consumer: of nine HAND-REVIEW rows, TWO were one withdrawn entry
  # counted twice — the entry and the copy of its original text retained for the record.
  #
  # `CLOSED AS REJECTED` IS TWO WORDS LONGER THAN THE OBVIOUS SPELLING BECAUSE THE SHORT ONE HAS
  # A MEASURED FALSE POSITIVE. On the reference consumer corpus, boundary-shaped lines carrying a
  # bare `REJECTED` number 1 — `PC-S340-DERIVATION-CAPTURE-HOOK-ROLLS-BACK-THE-WHOLE-FILE-ON-A-
  # REJECTED-BLOCK`, an entry whose SUBJECT is a rejected fence — and the bare token would close
  # it on its own title. Under `CLOSED AS REJECTED` that line scores 0, against a control of 1
  # for the line the consumer already annotated in the long form and 0 for an impossible token.
  #
  # MIRRORED INTO ledger-rotate.sh, AND THE MIRROR IS DERIVED RATHER THAN RESTATED. This set used
  # to be honoured here and hand-listed there, one token shorter, so an entry closed by the token
  # rotate could not spell was skipped by every re-verification AND refused by every rotation:
  # invisible in the report and permanently resident in the live ledger. (No apostrophes in this
  # block: the awk program is a single-quoted shell string, and one ends it -- which is how the
  # first draft of THIS comment failed, two paragraphs below the note saying so.) `lib.sh` and its
  # `ledger_archive_awk()` now DERIVE the rotate archive grammar from this very line by making its
  # optional bold span mandatory, so a token added here reaches rotate in the same edit and a
  # fourth spelling cannot appear in one file alone. The STRICTNESS asymmetry the old note
  # described survives — rotate still demands the bolded annotation form and still refuses a bare
  # prose mention — but it is now a transform of this grammar rather than a second copy of it.
  #
  # ANCHORED, for the same reason `^verify:` below is — and this predicate needed it MORE, because
  # its failure is silent in the worse direction. Unanchored, a PROSE MENTION of the vocabulary
  # closed a live entry, and the operator saw no row at all rather than a wrong one. Measured on
  # the reference consumer: FOUR entries with live receipts were invisible — three closed by a
  # sentence that quotes the marker while explaining when to write it (`… and annotate
  # `ADOPTED UPSTREAM (v…)` once the grep is non-zero`), one by a blockquote of the output this
  # very file emits. An entry that documents the close vocabulary could not describe its own
  # subject without deleting itself.
  # (No apostrophes below this point: the awk program is a single-quoted shell string, and one
  # in a comment ends it — which is exactly how the first draft of this block failed to parse.)
  #
  # THE DISCRIMINATOR IS LINE-LEADING STRUCTURE, not the presence of the words. An annotation is
  # written at the start of its line — bare, or opening a bold span, optionally behind the `<br>`
  # the entry bodies use to force a newline. A mention sits inside a sentence. Derived from every
  # occurrence on the reference consumer: seven real closes (`**ADOPTED UPSTREAM (v…`,
  # `**BOTH ADOPTED UPSTREAM (verified …`, `<br>**ANGLE-BRACKET SKIP ADOPTED UPSTREAM (v…`, a bare
  # line-start form, and the withdrawal) all match; all four mentions fail. Entry lines are handled
  # in the branch above, where the marker legitimately sits mid-line after the title.
  #
  # `[^`]*` between the bold opener and the marker is defence in depth: an annotation never quotes
  # itself, so a code span before the words is a mention even when the bold happens to lead.
  /^[ \t]*(<br[ \t]*\/?[ \t]*>)?[ \t]*(\*\*[^`]*)?(ADOPTED UPSTREAM|WITHDRAWN|CLOSED AS REJECTED)/ { closed=1 }
  # ANCHORED to the start of the line. The ledger is prose that DISCUSSES receipts as well as
  # carrying them, and an unanchored match treated both alike: "explicitly NO verify: field"
  # in a sentence registered as a directive. The scalar is last-match-wins, so a prose mention
  # later in a span silently REPLACED the real receipt with whatever followed it — 450 words of
  # narrative, in the case the consumer filed as PC-S296-LEDGER-REVERIFY-LAST-MATCH-WINS.
  # Measured on the reference consumer: 88 unanchored matches, 47 real receipt lines.
  # A leading list marker, indentation, or backtick still counts; a mid-sentence mention does not.
  # The permitted prefix is LINE-LEADING STRUCTURE ONLY: indentation, a list marker, an HTML
  # break the entry body uses to force a newline, and an opening backtick when the whole
  # receipt is one code span. Derived from the reference consumer, where every real receipt
  # carries one of exactly three prefixes (none, whitespace, <br>) and every other occurrence
  # is a sentence that happens to end in a backtick before the word. A receipt is a line; a
  # mention is part of one.
  /^[ \t]*(<br[ \t]*\/?[ \t]*>)?[ \t]*[-*]?[ \t]*`?verify:/ && match($0, /verify:[ \t]*/) {
    has_verify=1
    directive=substr($0, RSTART+RLENGTH)
    sub(/[[:space:]]+$/,"",directive)
    # A receipt written as one inline code span is the natural thing to type in a markdown
    # ledger, and it leaves a CLOSING backtick on the directive. Stripping backticks from the
    # verb alone is not enough, and is actively worse: the verb then dispatches, the trailing
    # backtick stays glued to the quoted substring, the comparison silently misses, and a loud
    # unknown-verb report becomes a quiet STILL-LIVE. Only a FINAL backtick goes; a substring
    # legitimately ending in one is followed by its closing quote, so this cannot eat it.
    # NOTE no apostrophes in this block: the awk program is a single-quoted shell string.
    sub(/`+$/,"",directive)
    sub(/[[:space:]]+$/,"",directive)
    # APPEND. The cleanups above still run on the scalar; only the handoff to flush() accumulates.
    dn++; dv[dn]=directive
  }
  END { flush() }
' "$1"
}
# THE LEDGER IS PARSED IN PLACE, READ THROUGH consumer-read.sh by the `-f` test at the top of the
# run. It is NOT copied into the staging directory
# first: a whole-ledger copy is the largest write this run makes, and under a file-size limit it
# failed BEFORE the entries staging below, replacing that write's named refusal with a generic one.
lr_main_entries() {
lr_stage_ready || lr_refuse "a staging directory could not be created under TMPDIR=${TMPDIR:-/tmp} (missing or not writable), so the ledger could not be read"
LR_LEDGER_COPY="$LEDGER"
ENTRIES="$(lr_entries "$LR_LEDGER_COPY")"

# A HERESTRING, NOT A PIPE, AND THE REASON IS THE TALLY BELOW. `awk … | while read` runs the
# loop body in a SUBSHELL, so a counter incremented inside it is discarded at the closing
# `done` — a variable that reads as zero for the same reason a check that cannot fire reads as
# one that passed. Capturing the extraction into a variable (rather than moving the awk program
# down into a `< <(…)`) keeps every line of that program where it is, so this change is a
# rewiring and not a hundred-line move. `mapfile` is still not an option: bash 3.2 on macOS.
#
# A STAGED FILE NOW, NOT A HERESTRING, AND ITS WRITE STATUS IS READ. bash 3.2 stages a herestring
# to a temp file too; when that write fails (`ulimit -f`, a full or read-only TMPDIR) it runs the
# loop on EMPTY stdin -- zero entries, zero rows, rc 0, a ledger reading as clean. The loop still
# runs in the main shell, so the tally keeps its reason above. `printf '%s\n'` writes the bytes the
# herestring fed, so an EMPTY extraction is still one empty line, which the guard on the first line
# of the body drops. The refusal message is a plain string: after a failed write bash 3.2 can leak
# that failure into a later `$( )` capture, so nothing is captured on the way out.
#
# THE STAGING DIRECTORY IS MADE HERE FOR EVERY RUN, which ends `lr_stage_ready`'s laziness: the
# per-entry readers (`all_present`, `consumer_reachable`, `near_miss_spelling`) stage into it too,
# and the last of them runs inside a `$( )` where a directory made on first use would be lost.
#
# AN UNUSABLE TMPDIR REFUSES THE WHOLE RUN, DELIBERATELY, AND THE MESSAGE NAMES IT. There is no
# fallback: every directory this run owns is itself made under TMPDIR, the consumer tree is never
# written, and the only other candidate is a SHARED path like /tmp -- which is exactly where bash
# 3.2 silently put the here-string this replaced, and why the old engine produced rows under a
# missing TMPDIR. A refusal (exit 2) is what `emit-report.sh` renders as `DETECTOR-REFUSED`, never
# as `none`; the path is named here so the operator running it directly sees the cause.
lr_stage_ready || lr_refuse "a staging directory could not be created under TMPDIR=${TMPDIR:-/tmp} (missing or not writable), so the ledger's entries could not be staged"
printf '%s\n' "$ENTRIES" > "$LR_STAGE/entries" \
  || lr_refuse "the ledger's entries could not be staged (a failed write would have read as an empty ledger)"
# THE SUBJECT SET, staged once for `named_subject`: label TAB raw-path for every
# `theirs_has|theirs_lacks` receipt, split the way the dispatch below splits it -- the verb is the
# text up to the first space with leading and trailing non-identifier bytes stripped, the path is
# the next space-delimited token. Raw tokens only; resolution is lazy, per row that needs it,
# because the basename fallback lists the whole tree at theirs. A failed write here does NOT refuse
# the run: it only means no row can reach the new kind, so every row keeps the kind it had before
# the subject datum existed, and the one stderr line says why.
#
# THE SAME PASS WRITES `xrcpt` (label TAB the whole receipt remainder) for `named_sibling`, which
# reads it for X's own receipts AND for every candidate sibling Y: one reader of the staged
# entries, so the split is applied once and cannot diverge between the subject set and the sibling
# set. `close()` makes a failed write of either file fail the awk. A failure here leaves every
# naming row at the kind it had before either datum existed: `named_sibling` is reached only from
# a `touched` answer, and `named_subject` cannot give one without this stage.
#
# `xrcpt` IS KEYED ON THE BARE ID (`label_entry_id`), not the label: `named_sibling` tests every
# other entry's key as a substring of the commit message, and a suffixed label such as
# `<ID> (filed <date>, <context>)` is never in a message that names `<ID>`. A label the rule refuses
# (prose) keeps its full text as the key, as before. `named_sibling` looks X up by the same key.
LR_SUBJ_OK=0
if ( LR_XR="$LR_STAGE/xrcpt" LC_ALL=C awk -F'\t' "$(ledger_entry_awk)$(ledger_entry_id_awk)$(label_entry_id_awk)"'
  BEGIN { x = ENVIRON["LR_XR"]; printf "" > x }
  $2 == "0/0" { next }
  { d = $0; sub(/^[^\t]*\t[^\t]*\t/, "", d); v = d; sub(/ .*/, "", v); r = substr(d, length(v) + 1); sub(/^ /, "", r)
    gsub(/^[^A-Za-z_]+/, "", v); gsub(/[^A-Za-z_]+$/, "", v)
    if (v != "theirs_has" && v != "theirs_lacks") next
    k = label_entry_id($1); if (k == "") k = $1
    printf "%s\t%s\n", k, r > x
    p = r; sub(/ .*/, "", p); printf "%s\t%s\n", $1, p }
  END { if (close(x) != 0) exit 2 }' "$LR_STAGE/entries" ) > "$LR_STAGE/subjects" 2>/dev/null; then
  LR_SUBJ_OK=1
else
  echo "ledger-reverify: the receipt subject set could not be staged, so no row is classified NAMED-UPSTREAM-OFF-SUBJECT or NAMED-UPSTREAM-SIBLING-ATTRIBUTED this run; every naming row keeps its prior kind" >&2
fi
while IFS="$(printf '\t')" read -r label ord directive; do
  # THE PER-ENTRY NAMING STATE RESETS HERE, ABOVE THE EMPTY-DIRECTIVE SKIP. It sat in the naming
  # `case` below, which the skip pre-empts: an entry whose FIRST receipt was an empty `verify:` line
  # kept the PREVIOUS entry's naming shas, and its second receipt's close detail printed them as
  # this entry's. Measured by an adversary probe on the release tip.
  # THE ORDINAL ALONE SUFFICES, AND IT IS THE ONLY KEY THAT DOES. flush() emits the first row of
  # EVERY entry with ordinal `1/<n>` (or `0/0` for a receipt-less one), the empty-directive row
  # included, so this fires on every entry boundary before the skip can pre-empt it. A label-change
  # key adds nothing -- deleting it measured byte-identical output -- and misses the one boundary
  # that matters most: two consecutive entries sharing a label, a duplicate id.
  case "$ord" in 1/*|0/0|"") NA_ENTRY_SHAS=""; NA_ENTRY_KIND="" ;; esac
  [ -n "$directive" ] || continue
  # Empty suffix for a single-receipt entry, so those rows are unchanged.
  case "$ord" in
    1/1|0/0|"") RSFX="" ;;
    *)      RSFX=" [receipt $ord]" ;;
  esac
  verb="${directive%% *}"
  rest="${directive#"$verb"}"; rest="${rest# }"
  # Punctuation around the verb (a stray backtick from prose formatting, a period) is a
  # formatting slip, not a different verb. Strip it for dispatch; the unknown-verb message
  # still reports what was actually written.
  #
  # BOTH ends. This stripped only the trailing side, so a receipt written `` `theirs_lacks` ``
  # — the natural thing to type in a markdown ledger — kept its LEADING backtick and fell
  # through to `unknown verify verb`, filing a formatting slip under the same banner as a
  # typo. That is the exact conflation the `manual` verb was added to eliminate. Four
  # directives on the reference consumer are written that way.
  verb_norm="$(printf '%s' "$verb" | sed -E 's/^[^A-Za-z_]+//; s/[^A-Za-z_]+$//')"
  note=""
  # THE `--receipt-tokens` MODE takes its receipts from THIS loop, after the split above, so it is no
  # second reader of the staged entries and no second spelling of the verb split. Every `sh`
  # remainder goes through receipt_absent_subjects with its keep-all argument; nothing is decided
  # and no receipt runs. A failed split refuses (exit 2), which the caller reads as a refusal.
  if [ -n "$LR_TOKENS_MODE" ]; then
    if [ "$verb_norm" = sh ] && [ -n "$rest" ]; then
      _tok="$(receipt_absent_subjects "$rest" all)" \
        || lr_refuse "the path tokens of $label's sh receipt could not be split"
      # WORD-SPLIT ONLY: globbing is off (`set -f` above), so a token carrying `*` stays literal.
      for _t in $_tok; do printf 'SUBJECT\t%s\n' "$_t"; done
    fi
    continue
  fi

  # ASKED FOR EVERY OPEN ENTRY, INDEPENDENT OF THE VERB — including `manual`, which has no
  # other mechanical signal at all. Additional to the receipt's verdict below, never a
  # substitute for it: see THE NAME IS THE THIRD SIGNAL above for why losing either half
  # loses a distinct fact.
  # ONE ROW PER ENTRY, not per receipt: the name is a property of the entry, and repeating it once
  # per receipt would make a two-receipt entry read as two absorptions.
  # AND FOR AN ENTRY WITH NO RECEIPT AT ALL (`0/0`, emitted by flush() for an open id-keyed
  # entry): the name is the ONLY mechanical signal such an entry has, and this block is the only
  # one its row reaches -- the `0/0` skip below the naming block keeps it out of the verb dispatch.
  na=""; nam=""
  case "$ord" in 1/*|0/0|"") na="$(named_absorbed "$label")"; [ -n "$na" ] || nam="$(named_ambiguous "$label")" ;; esac
  if [ -n "$na" ]; then
    na_n="$(printf '%s' "$na" | awk '{print $1}')"
    na_c="$(printf '%s' "$na" | awk '{print $2}')"
    na_r="$(printf '%s' "$na" | awk '{print $3}')"
    if [ "${na_n:-1}" -gt 1 ] 2>/dev/null; then
      # ALL OF THEM, newest first, none elected. Naming two ends told the operator to read two
      # commits and hid the rest; on the measured corpus the absorbing commit is usually neither.
      na_where="in $na_n commits, ALL of them: $na_c (newest first, and NONE of them is elected -- read them)"
    else
      na_where="in one commit, $na_c"
    fi
    if [ "$na_r" = cited ]; then
      # EVERY NAMING COMMIT CITES THE ID ONLY ON A CANONICAL `Not-discharged:` LINE. Decided before
      # the reach split because it is a property of the naming set, not of the receipt or of what the
      # commits touched: a release that changes core/ and disowns the discharge is exactly the
      # third class `named_reach` cannot see. The row is kept, with every sha.
      NA_ENTRY_KIND=NAMED-UPSTREAM-CITED-ONLY
      emit NAMED-UPSTREAM-CITED-ONLY "$label" "upstream's own history NAMES this entry's id ${na_where}, and EVERY one of those commits names it ONLY on a \`Not-discharged:\` line -- the form a distribution release uses to cite an entry it did NOT discharge. This row is NOT an absorption claim. Read the commit(s): the citation may record a rejection, a withdrawal or a split, which IS something to act on. Then read the entry's own subject at theirs, because a fix that never names the id is invisible to this search. Annotate only what that reading establishes, and otherwise leave the entry open."
    elif [ "$na_r" = docs ]; then
      # A NAMING SET THAT CHANGES NOTHING A CONSUMER INSTALLS AND CUTS NO RELEASE. See `named_reach`
      # for the predicate and what it does not decide. The row is kept, with every sha, and its kind
      # says the naming is not evidence of an absorption: an operator reading NAMED-UPSTREAM as
      # "upstream took it" closed an entry on a `docs(plan):` commit that only cross-referenced it.
      # It does NOT say the entry is unabsorbed -- a fix that never names the id is invisible to the
      # message search -- so the text sends the operator to the subject, never forbids a close.
      NA_ENTRY_KIND=NAMED-UPSTREAM-DOCS-ONLY
      emit NAMED-UPSTREAM-DOCS-ONLY "$label" "upstream's own history NAMES this entry's id ${na_where}, and NONE of those commits changes a path a consumer installs under core/ or templates/ (a path inside a distribution-only fixture, one carrying a .dist-only marker at theirs, is not installed and does not count) -- and none of them cuts a release (changes VERSION). A plan, a review or a ledger drain mentioning the id matches the same way a fix does, so this row is not evidence of an absorption. It is NOT a close on its own. The fix can still have landed in a commit that does not name the id: read the commit(s) -- one may record a withdrawal or a split, which IS something to act on -- then read the entry's own subject at theirs. Annotate only what that reading establishes, and otherwise leave the entry open."
    elif named_subject "$label" "$na_c" && [ "$NS_STATE" = off ]; then
      # THE NAMING SET REACHES CODE AND CHANGES NONE OF THIS ENTRY'S RECEIPT PATHS, a release
      # evaluated over its whole span. Decided after `cited` and `docs`, which keep precedence, and
      # only for a resolved, non-empty subject set -- see `named_subject`. The row keeps every sha.
      # It is not "not absorbed": a fix can land on a path the receipt does not name, and the id
      # may have been dispositioned by an EARLIER release, the naming here being a later mention.
      NA_ENTRY_KIND=NAMED-UPSTREAM-OFF-SUBJECT
      emit NAMED-UPSTREAM-OFF-SUBJECT "$label" "upstream's own history NAMES this entry's id ${na_where}, and those commits change a path a consumer installs under core/ or templates/, or cut a release (change VERSION) -- but NONE of them changes this entry's own receipt path(s): ${NS_PATHS} (a naming commit that cuts a release is judged over its whole release span, back to the previous VERSION change). A release that cross-references an entry, or records that some other route discharged it, matches the message search the same way a fix does, so this row is NOT evidence of an absorption -- and it is not evidence against one either: the id may already have been dispositioned by an earlier release and this naming be a later mention, or the fix may have landed on a path the receipt does not name. It is NOT a close on its own. Read the commit(s), then read the entry's subject (${NS_PATHS}) at theirs. Annotate only what that reading establishes, with the release that contains the change, and otherwise leave the entry open."
    elif [ "$NS_STATE" = touched ] && named_sibling "$label" "$na_c" && [ "$NSB_STATE" = attributed ]; then
      # A NAMING COMMIT CHANGED THIS ENTRY'S RECEIPT FILE ONLY WHERE A SIBLING'S ANCHOR SITS. Reached
      # only from `touched` (the branch above called `named_subject` for this row, so NS_STATE is
      # this row's). See `named_sibling`. The row keeps every sha and is never a close.
      NA_ENTRY_KIND=NAMED-UPSTREAM-SIBLING-ATTRIBUTED
      emit NAMED-UPSTREAM-SIBLING-ATTRIBUTED "$label" "upstream's own history NAMES this entry's id ${na_where}, and a naming commit changes this entry's receipt file (${NS_PATHS}) -- but on every changed block of that file NONE of this entry's own receipt substrings is on a changed line, while a sibling entry the same commit names in full has its receipt substring there: ${NSB_SIBS} (a naming commit that cuts a release is judged over its whole release span, back to the previous VERSION change; every naming commit is judged, not only the first). A release that fixes one entry and cross-references another on the same file matches the message search for both, so this row is NOT evidence that THIS entry was absorbed -- and it is not evidence against it either: a fix can leave a stale anchor untouched. It is NOT a close on its own. Read the commit(s) and the sibling's entry, then read this entry's subject (${NS_PATHS}) at theirs. Annotate only what that reading establishes, with the release that contains the change, and otherwise leave the entry open."
    elif [ "$ord" = "0/0" ]; then
      # RECEIPT-LESS: there is no receipt to be blind to it and none to re-anchor, so the receipt
      # clauses of the sibling detail would be false here. The close is the annotation alone.
      emit NAMED-UPSTREAM "$label" "upstream's own history NAMES this entry's id ${na_where}. This entry carries NO verify: receipt, so this row is the only mechanical signal it will ever get. THIS ROW CARRIES NO VERSION, DELIBERATELY: naming is not absorbing. A commit naming an id to record a rejection, a split, a plan or a ledger drain is indistinguishable here from one that landed the fix, and a version read off the wrong commit goes into a permanent annotation. Read the commit(s) and decide whether the entry was ABSORBED; if it was, establish WHICH RELEASE contains the absorbing commit and close the entry BY ANNOTATION with THAT version -- **bolded, version immediately after the parenthesis** -- \`**ADOPTED UPSTREAM (v<version>, verified <date>)**\`. Do NOT delete the entry. Until it is annotated this row re-appears on every pull. THE FORM MATTERS: any occurrence of the phrase makes ledger-reverify SKIP this entry from here on, but only that exact form lets ledger-rotate.sh archive it, and an entry that is skipped without being archivable is invisible in every future report and never filed."
    else
    # THE ONLY KIND WHOSE SHAS A LATER CLOSE DETAIL MAY HAND OVER AS CANDIDATE ABSORBING COMMITS.
    # CITED-ONLY, DOCS-ONLY, OFF-SUBJECT and SIBLING-ATTRIBUTED each state in their own detail that
    # they are NOT evidence of an absorption, so offering their shas as "the absorbing one" would
    # contradict the row beside it -- measured by an adversary probe: a CITED-ONLY row and a close
    # detail calling its `Not-discharged:` commit the absorbing one, in one run. Those kinds record
    # only their name; AMBIGUOUS names a bare prefix, never this entry, and
    # records nothing.
    NA_ENTRY_SHAS="$na_c"
    emit NAMED-UPSTREAM "$label" "upstream's own history NAMES this entry's id ${na_where}, which no receipt in this entry can see. THIS ROW CARRIES NO VERSION, DELIBERATELY: naming is not absorbing. A commit naming an id to record a rejection, a split, a plan or a ledger drain is indistinguishable here from one that landed the fix, and a version read off the wrong commit goes into a permanent annotation. Read the commit(s) and decide whether the entry was ABSORBED; if it was, establish WHICH RELEASE contains the absorbing commit and annotate with THAT version -- **bolded, version immediately after the parenthesis** -- \`**ADOPTED UPSTREAM (v<version>, verified <date>)**\`, then re-anchor or drop the stale receipt. Do NOT delete the entry. THE FORM MATTERS: any occurrence of the phrase makes ledger-reverify SKIP this entry from here on, but only that exact form lets ledger-rotate.sh archive it, and an entry that is skipped without being archivable is invisible in every future report and never filed."
    fi
  elif [ -n "$nam" ]; then
    nam_k="$(printf '%s' "$nam" | awk '{print $1}')"
    nam_c="$(printf '%s' "$nam" | awk '{print $2}')"
    nam_n="$(printf '%s' "$nam" | awk '{print $3}')"
    nam_r="$(printf '%s' "$nam" | awk '{print $4}')"
    # THE SAME REACH PREDICATE AS THE SIBLING, folded into the detail rather than the kind. This
    # row is already never attributed and never a close, so a docs-only citing set changes what
    # the operator reads first, not what they may do.
    #
    # THE SUBJECT PREDICATE (`named_subject`) IS NOT FOLDED IN, EVEN INTO THE DETAIL. This row is
    # emitted ONCE PER PREFIX and stands for every entry carrying it, whose receipts name different
    # paths, so there is no single subject set to test the citing commits against; any union or
    # pick would be a claim about entries the row deliberately does not attribute.
    if [ "${nam_k:-1}" -gt 1 ] 2>/dev/null; then
      nam_where="$nam_k commits, ALL of them: $nam_c (newest first, none elected)"
    else
      nam_where="one commit, $nam_c"
    fi
    if [ "$nam_r" = docs ]; then
      nam_where="$nam_where -- and NONE of them changes a path under core/ or templates/ (a path inside a distribution-only fixture does not count) or cuts a release (changes VERSION)"
    fi
    nam_p="$(printf '%s' "$label" | sed -n 's/^\(PC-S[0-9][0-9]*\)-.*/\1/p')"
    # ONE ROW PER PREFIX, NOT PER ENTRY, and the label IS the prefix because that is the
    # subject. Measured on the reference consumer: per-entry emission produced 45 rows from 11
    # prefixes, all saying the same unresolvable thing about the same commits. A report that
    # repeats one fact 45 times is a report an operator scrolls past, and the row would then be
    # noise added by the fix for a signal that was missing -- the same trade the naive
    # prefix-match makes, one level along. The same reasoning as ONE ROW PER ENTRY above.
    case "${NAM_SEEN:-}" in
      *"|$nam_p|"*) : ;;
      *)
        NAM_SEEN="${NAM_SEEN:-|}$nam_p|"
        # THE ROW IS ONE PER PREFIX, EMITTED FROM THE FIRST ENTRY WHOSE SLUG SEARCH CAME BACK EMPTY, so it
        # states the search for that entry only. The search ran only for labels label_entry_id accepts: the
        # row also names each refused label, since no search ran for it.
        nam_unsrch="$( ( LR_P="$nam_p-" LC_ALL=C awk -F'\t' "$(ledger_entry_awk)$(ledger_entry_id_awk)$(label_entry_id_awk)"'
          index($1, ENVIRON["LR_P"]) == 1 && !s[$1]++ && label_entry_id($1) == "" { printf "%s%s", sep, $1; sep = "; " }' "$LR_STAGE/entries" ) 2>/dev/null )" || nam_unsrch=""
        if [ -n "$nam_unsrch" ]; then
          nam_slugnote="The full-slug search was run for $label and found nothing, which is normal -- upstream cites the short id, not the slug. It was NOT run for an open entry carrying this prefix whose label is not a bare id (label_entry_id refused it): $nam_unsrch. That entry may be named upstream by its full slug; search for it by hand."
        else
          nam_slugnote="The full-slug search was run for $label and found nothing, which is normal -- upstream cites the short id, not the slug."
        fi
        emit NAMED-UPSTREAM-AMBIGUOUS "$nam_p" "upstream's history cites this SPRINT prefix in $nam_where, and $nam_n entries in this ledger carry it (open entries in the live ledger only). No version, for the sibling row's reason: a commit MENTIONS the prefix, and a version read off a mention is a claim about the wrong event. NOT attributed to any entry, deliberately and whatever that count is: a bare prefix does not say which entry it means -- the sprint may have filed others since closed or rotated -- and naming an entry would tell you to close one upstream may never have touched, which is worse than the silence it replaces. Read $nam_c and decide per entry. $nam_slugnote"
        ;;
    esac
  fi

  # A RECEIPT-LESS ENTRY HAS NO VERB TO DISPATCH. Its `0/0` row exists only to reach the naming
  # block above; falling through would file its `-` placeholder as an unknown verb.
  [ "$ord" = "0/0" ] && continue

  case "$verb_norm" in
    theirs_lacks|theirs_has)
      path="${rest%% *}"
      sub="${rest#"$path"}"
      # Strip surrounding whitespace and one optional pair of double quotes (`lr_unquote`, the one
      # copy of the substring grammar, shared with `named_sibling`).
      sub="$(lr_unquote "$sub")"
      # A directive may carry MORE THAN ONE quoted substring; all must match. Splitting on
      # the `" "` boundary is what makes that work. Without the split the whole run is one
      # literal INCLUDING the quotes between them, which matches nothing — so a multi-
      # substring entry reported "still lacks" forever no matter what theirs held. Measured
      # on the reference consumer: two entries used this form, and one of them named two
      # markers upstream ALREADY carries. It would have stayed open permanently.
      subs="$(printf '%s' "$sub" | lr_split_subs)"
      if [ -z "$path" ] || [ -z "$sub" ]; then
        emit NEEDS-REVIEW "$label" "unresolved: malformed verify: $directive"
        continue
      fi
      # A BACKSLASH IN THE ANCHOR IS REFUSED, NOT INTERPRETED. The substring is matched with
      # `grep -F`, so every byte of it is literal and this grammar has no escape mechanism. A
      # markdown author reflexively writes a backslash before a backtick inside prose, and a
      # receipt written that way is searched for WITH the backslash: found at neither ref, so
      # `theirs_has` reported "vacuous predicate" -- the wrong reason -- on an entry upstream had
      # just fixed, and `theirs_lacks` on the same spelling reports still-live forever. Measured
      # on the reference consumer: its entry for the resume-snapshot budget carried exactly that
      # receipt and read NEEDS-REVIEW "absent at BOTH" while the bare substring was present at
      # base and gone at theirs.
      #
      # REFUSED RATHER THAN UNESCAPED, because the SAME spelling has meant the opposite in the
      # same ledger: an earlier entry there anchored `theirs_has` on a shell printf whose
      # backslashes WERE the defect text, and that receipt closed correctly under the literal
      # reading. The token cannot say which the author meant, so the reader does not guess; the
      # distribution's own `scripts/backlog-reverify.sh` made the same choice for its `has` and
      # `lacks` verbs. The cost is stated in the row: an anchor that genuinely contains a
      # backslash is re-anchored on a backslash-free neighbour or written as `verify: sh`.
      #
      # THE PATH FIELD IS HELD TO THE SAME RULE, AND FOR A WORSE REASON. A markdown-escaped path
      # (`route\_notes.md`) resolves at neither ref, so it falls to the basename fallback below,
      # whose `awk -v` strips one level of escaping -- and the escaped path then silently resolves
      # to the real file and produces a verdict byte-identical to a correctly spelled one. The
      # anchor guard refuses to guess; a path guard that guessed beside it would close live
      # entries. Refused first, so the fallback never sees a backslash.
      case "$path" in
        *\\*)
          emit NEEDS-REVIEW "$label" "unresolved: the path '$path' contains a backslash, which this grammar does not interpret. Paths are matched literally against the tree at theirs; a markdown-escaped underscore or dot resolves nowhere directly and would otherwise be guessed at by basename. Write the path bare."
          continue
          ;;
      esac
      case "$sub" in
        *\\*)
          emit NEEDS-REVIEW "$label" "unresolved: the anchor \"$sub\" contains a backslash, which this grammar does not interpret. Substrings are matched literally, so a markdown-escaped backtick or quote is searched for WITH its backslash, is found at neither ref, and the entry reads vacuous or still-live forever whatever upstream did. Write backticks and quotes bare inside the double quotes. If the text you mean really contains a backslash, anchor on a backslash-free neighbour or write the predicate as 'verify: sh'."
          continue
          ;;
      esac
      # A PATH GIT COULD NOT READ IS NOT A PATH THAT IS ABSENT, AND ONLY ONE OF THEM MAY BE GUESSED
      # AT. `memo_has_path` returns 125 when `cat-file` said no and lib.sh's discriminator could not
      # confirm the absence -- a missing blob, a missing subtree or root tree. This read every
      # non-zero as absent, so an unreadable path fell to the basename retry and was decided by a
      # guess, or read as "does not resolve"; and `:theirs_show` below discarded its status, so a
      # blob that went missing after its `has` lookup was cached read as EMPTY content -- for
      # `theirs_has`, a CLOSE-CANDIDATE. Refused per entry, with the word `unreadable` in the
      # detail: that word is the only thing separating this row from a vacuous-predicate one.
      _hp=0; theirs_has_path "$path" || _hp=$?
      if [ "$_hp" -eq 125 ]; then
        emit NEEDS-REVIEW "$label" "unreadable: path '$path' could not be READ at theirs ($TV) -- git said no and the path could not be confirmed absent (a missing blob or tree object, or an unresolvable ref), so it was neither resolved by basename nor judged. This is a fault in the distribution checkout, not a verdict on the entry. Run 'git -C <dist> fsck' or re-fetch the distribution, then re-run."
        continue
      fi
      if [ "$_hp" -ne 0 ]; then
        # Filed in the consumer's install layout rather than dist-relative. Retry by basename.
        matches="$(theirs_basename_matches "${path##*/}")"
        nmatch="$(printf '%s' "$matches" | grep -c . )"
        if [ "$nmatch" -eq 1 ]; then
          note=" [resolved by basename from '$path' — the ledger's path is not dist-relative]"
          path="$matches"
        else
          emit NEEDS-REVIEW "$label" "unresolved: path '$path' does not resolve at theirs ($TV) and its basename matches $nmatch files there; re-verify by hand"
          continue
        fi
      fi
      # BOTH BLOBS ARE READ ONCE HERE, WITH THEIR STATUS, AND EVERY JUDGEMENT BELOW READS THESE
      # BYTES. The path resolves at theirs, so a failed show of it is a read failure, never an
      # absence. At BASE a failed show is ambiguous -- a path new at theirs is legitimately absent
      # there -- so `memo_has_path` decides: only a CONFIRMED absence (128) reads as empty content.
      # `base_holds` and `near_miss_spelling` used to re-read both blobs and discard the status, so
      # an unreadable base read as "absent at base", which for `theirs_lacks` is a CLOSE-CANDIDATE.
      LR_TB="$(theirs_show "$path")"; _ts=$?
      if [ "$_ts" -ne 0 ]; then
        emit NEEDS-REVIEW "$label" "unreadable: '$path' resolves at theirs ($TV) but its content could not be read (git show exited $_ts), so the predicate was not evaluated -- an unread blob is not an empty one. This is a fault in the distribution checkout, not a verdict on the entry. Run 'git -C <dist> fsck' or re-fetch the distribution, then re-run.$note"
        continue
      fi
      LR_BB="$(base_show "$path")"; _bs=$?
      if [ "$_bs" -ne 0 ]; then
        _bh=0; memo_has_path "$DIST" "$BASE" "$path" || _bh=$?
        if [ "$_bh" -ne 128 ]; then
          emit NEEDS-REVIEW "$label" "unreadable: '$path' could not be read at BASE (git show exited $_bs, and the path is not confirmed absent there), so whether the predicate held before this pull is unknown and no verdict that depends on it was emitted. This is a fault in the distribution checkout, not a verdict on the entry. Run 'git -C <dist> fsck' or re-fetch the distribution, then re-run.$note"
          continue
        fi
        LR_BB=""
      fi
      present=1; all_present "$LR_TB" "$subs" || present=0
      if [ "$verb_norm" = theirs_lacks ]; then
        if [ "$present" -eq 1 ]; then
          if base_holds "$path" "$subs"; then
            emit NEEDS-REVIEW "$label" "vacuous predicate: \"$sub\" is present at BOTH base and theirs ($TV), so 'theirs_lacks' could never have reported STILL-LIVE — no upstream change produced this close. Re-read the entry body before draining.$note"
          else
            av="$(absorbed_at "$path" "$sub")"
            emit CLOSE-CANDIDATE "$label" "theirs:$path now CONTAINS \"$sub\" — upstream absorbed this at $av. Confirm the upstream version covers your entry, then annotate 'ADOPTED UPSTREAM (v$av, verified <date>)'. Do NOT delete the entry.$note"
          fi
        else
          # Absent at theirs. Present at BASE means the predicate demonstrably COULD match,
          # so the still-live side is reachable and there is nothing to decide. Absent at
          # both is the case two refs cannot separate — ask the consumer.
          if base_holds "$path" "$subs"; then
            emit STILL-LIVE "$label" "theirs:$path still lacks \"$sub\"$note"
          else
            # BEFORE the reachability arm, because reachability is what MASKS this case: a
            # near-miss anchor is reachable through unrelated consumer prose, so asking the
            # question second means never asking it at all.
            _nm="$(near_miss_spelling "$path" "$sub" "$subs")"
            [ "$?" -eq 0 ] || lr_refuse "the near-miss spellings of $label's anchor could not be generated or staged"
            if [ -n "$_nm" ]; then
              emit NEEDS-REVIEW "$label" "mis-anchored predicate: \"$sub\" is absent at base AND at theirs ($TV), but the near-miss spelling \"$_nm\" is absent at base and PRESENT at theirs — so upstream DID move, and this receipt anchors on a token the fix was not written with. It reports STILL-LIVE forever as written. Re-anchor on \"$_nm\" and re-run; this is a finding about the RECEIPT, not a verdict on the entry, and the spelling is NOT adopted automatically.$note"
              continue
            fi
            consumer_reachable "$subs"; _reach=$?
            case "$_reach" in
              0) emit STILL-LIVE "$label" "theirs:$path still lacks \"$sub\"$note" ;;
              1) emit NEEDS-REVIEW "$label" "unfalsifiable predicate: \"$sub\" is absent at base, at theirs ($TV), AND from the consumer's own tracked tree, so no upstream adoption can produce it — this entry reports STILL-LIVE forever, including after the innovation lands. Re-anchor on a token the fix cannot be written without (a flag, a filename, a status name, a manifest row), or declare 'verify: manual' if the entry is a proposal nobody has built yet.$note" ;;
              *) emit STILL-LIVE "$label" "theirs:$path still lacks \"$sub\" — consumer reachability NOT checked (no tracked file list at '$CONSUMER'), so an unfalsifiable predicate would not have been caught here$note" ;;
            esac
          fi
        fi
      else # theirs_has
        th_total=$((${th_total:-0} + 1))
        if [ "$present" -eq 1 ]; then
          # THE STILL-LIVE ROW IS BYTE-UNCHANGED. The tally is taken here and reported once at
          # the end; suffixing this DETAIL would rewrite every still-live row in every consumer
          # report to say something the summary says better, and these rows are filtered out of
          # that report anyway. See RECEIPTS-UNDECIDED at the foot of this file.
          base_holds "$path" "$subs" && th_undecided=$((${th_undecided:-0} + 1))
          emit STILL-LIVE "$label" "theirs:$path still has \"$sub\"$note"
        else
          if base_holds "$path" "$subs"; then
            av="$(absorbed_at "$path" "$sub")"
            emit CLOSE-CANDIDATE "$label" "theirs:$path no longer has \"$sub\" — upstream fixed this at $av. Confirm, then annotate 'ADOPTED UPSTREAM (v$av, verified <date>)'. Do NOT delete the entry.$note"
          else
            emit NEEDS-REVIEW "$label" "vacuous predicate: \"$sub\" is absent at BOTH base and theirs ($TV), so 'theirs_has' could never have reported STILL-LIVE — no upstream change produced this close. Usually an inverted verb: a substring naming the FIX wants theirs_lacks. Re-read the entry body before draining.$note"
          fi
        fi
      fi
      ;;
    sh)
      if [ -z "$rest" ]; then
        emit NEEDS-REVIEW "$label" "unresolved: empty 'verify: sh' directive"
        continue
      fi
      # A MISSING SUBJECT IS NOT A FIX, AND THIS IS THE ONE VERDICT THAT LOSES DATA.
      #
      # `sh` reads a non-zero exit as "no longer reproduces" -> CLOSE-CANDIDATE. But a
      # receipt whose subject file was RENAMED also exits non-zero -- 127 for a missing
      # command, 126 for a non-executable one, 2 for a `grep` on a missing path -- so a
      # relocation reads as an absorption that never happened. Measured on a reference
      # consumer: ONE relocation commit moved five receipt subjects and all five flipped to
      # CLOSE-CANDIDATE in a single run, every one of them still reproducing at its new
      # path. This file's own header calls that the direction that loses information
      # permanently.
      #
      # The `theirs_*` verbs have been guarded against exactly this since they were
      # written -- an unresolvable path is NEEDS-REVIEW, never a close. `sh` is the escape
      # hatch that runs arbitrary consumer-side commands, where paths are MOST volatile,
      # and it was the one verb without the guard.
      #
      # ...AND THE `&&` CHAIN CASE IS NOW A PROGRAM RATHER THAN A NOTE. The paragraph above
      # rejected path-parsing on the ground that a parser gives false confidence, and left the
      # residue as a sentence in the CLOSE-CANDIDATE detail telling the operator to check the
      # subject paths themselves. That sentence was correct and it was not a mechanism, which is
      # this repo's own recurring shape.
      #
      # MEASURED, on the reference consumer's 56-entry ledger the day this shipped: exactly ONE
      # CLOSE-CANDIDATE in the whole run, and it was FALSE. `PC-S312-STRAYS-DOES-NOT-NORMALIZE-AN-
      # ABSOLUTE-PATH` names `docs/retro/sprint-249.md`, which the artifact-path migration moved
      # to `docs/retro/s249/retro.md`. The receipt's first arm exits non-zero on the missing file,
      # the `&&` short-circuits, and the entry reads "no longer reproduces". Re-run by hand
      # against the path that exists now: relative rc=0, absolute rc=1 — the defect reproduces
      # exactly as filed. A migration in the consumer had silently proposed closing a live entry.
      #
      # THE PARSE CAN ONLY DOWNGRADE A CLOSE, NEVER CREATE ONE, which is what answers the
      # false-confidence objection rather than dismissing it. A path it fails to spot leaves the
      # verdict exactly where it is today; a path it does spot, and that is absent, turns a close
      # into a review. It adds no confidence in either direction — it only withholds the one
      # verdict that loses data. A receipt deliberately asserting a file is GONE is downgraded
      # too, and that is the safe direction: NEEDS-REVIEW costs a read, a false close costs an
      # entry.
      #
      # Status-based first, then path-based: a subject inside a longer `&&` chain does not
      # surface as a distinguishable status, so the status arms below claim only what a status
      # can carry.
      # THE RECEIPT RUNS AT THE CONSUMER ROOT, AND IT USED TO RUN WHEREVER THE CALLER STOOD.
      #
      # Every `verify: sh` receipt this ledger holds names CONSUMER-RELATIVE paths --
      # `.claude/skills/ai-dlc-update/reconcile/ledger-rotate.sh`, `docs/retro/s249/retro.md`.
      # `bash -c` inherits the cwd, so the same receipt, the same ledger and the same arguments
      # produced DIFFERENT verdicts depending on where the operator happened to be standing.
      #
      # MEASURED, on the reference consumer's 56-entry ledger, one row apart:
      #
      #   run from the CONSUMER root       PC-S331  STILL-LIVE      <- the receipt found its file
      #   run from the DISTRIBUTION root   PC-S331  CLOSE-CANDIDATE <- grep exited 2, no such file
      #
      # The wrong-cwd direction is the one that LOSES DATA: it proposes closing a live entry, and
      # the whole point of the guards above is that a close is the verdict you cannot take back.
      # A distribution-side session wrote that CLOSE-CANDIDATE into a runbook as the consumer's
      # expected reading; the consumer's own run disagreed, and the consumer was right.
      #
      # THE GUARD DIRECTLY ABOVE COULD NOT SEE IT, WHICH IS THE PART WORTH KEEPING.
      # `receipt_absent_subjects` resolves the receipt's paths against `$CONSUMER` and correctly
      # reported that every one of them still exists -- so it certified the close while the
      # predicate itself had been reading a different tree entirely. The guard and the predicate
      # disagreed about which root they were standing in, and only the guard was right.
      #
      # `cd` FAILING MUST NOT LOOK LIKE A FIX. The `&&` makes an unreachable consumer root a
      # non-zero exit routed through the same guards, never a silent evaluation at the caller's
      # cwd; arg parsing already refuses a `$CONSUMER` that is not a directory (INPUT-UNRESOLVED).
      #
      # A RECEIPT THAT DOES NOT PARSE HAS NOT RUN, AND ITS EXIT SAYS NOTHING ABOUT THE ENTRY.
      # The extraction above reads ONE line per receipt. A receipt an author wrapped across two
      # -- a literal newline inside a quoted payload is the natural way to hand multi-line text
      # to a subject -- arrives here as its first line only, cut inside the quote or the `$( )`
      # that made it multi-line. `bash -c` then dies with a syntax error at exit 2, which the
      # `*)` arm below reads as "no longer reproduces": a CLOSE-CANDIDATE, the one verdict this
      # file says loses data, on a receipt that never ran. `receipt_absent_subjects` cannot
      # downgrade it, because every path the fragment names still exists. Measured on the
      # distribution's own engine first (BL-113: the same receipt scored 0 from the file it was
      # written in and 1 through the one-line extraction), then reproduced here on a scratch
      # world: a two-line `sh` receipt read CLOSE-CANDIDATE beside a one-line control.
      #
      # So the text is PARSED before it is EVALUATED. THE STRING PARSED IS THE STRING RUN: the
      # same `{ …; }` wrapper (run at the consumer root by cr_run), byte for byte, so a receipt the wrapper itself would
      # break is caught here rather than scored. A parse failure is a finding about the
      # RECEIPT -- NEEDS-REVIEW under `unresolved:`, the cause SKILL.md step 8 already lists for
      # a malformed `verify:` line -- never a verdict on the entry.
      #
      # THE WRAPPER CLOSES ON ITS OWN LINE, NOT AFTER `; }`. A receipt ending in a `#` comment
      # swallowed the old `; }` and the wrapper itself failed to parse; the newline ends the
      # comment and `}` on the next line closes the group either way. Measured over every `sh`
      # receipt in the reference consumer's live ledger and this repo's two backlogs: the old
      # form parses 234 of 234 and so does this one, so the change is inert on the corpus and
      # exists for the receipt an author has not written yet.
      #
      # AND THE SECOND LINE IS WHAT CATCHES THE OTHER TWO TRUNCATION SHAPES. A trailing `\` and
      # an open heredoc both parse clean as a bare fragment on bash 3.2 -- an adversarial hand
      # measured the distribution engine's first cut acquitting both, the backslash one as a
      # CLOSE. Under this wrapper the `}` line becomes the continuation or the heredoc body, the
      # group never closes, and both exit 2.
      #
      # FALSE-POSITIVE SET, MEASURED BEFORE THIS SHIPPED: 0 of 234 -- every `sh` receipt in the
      # reference consumer's live ledger (38) and this repo's backlog (72) and archive (124)
      # parses under this wrapper; controls: a receipt cut inside a double quote, a trailing
      # backslash and an open heredoc each exit 2.
      # THE `cd` IS NO LONGER IN THE STRING: the receipt runs through `cr_run "$CONSUMER"`, which
      # sets the cwd itself, and a failed `cd` there is a non-zero exit routed through the same
      # guards below -- never an evaluation at the caller's cwd.
      sh_prog="{ $rest
}"
      if ! ( bash -n -c "$sh_prog" ) >/dev/null 2>&1; then
        emit NEEDS-REVIEW "$label" "unresolved: MALFORMED sh receipt — the one-liner does not parse ($(bash -n -c "$sh_prog" 2>&1 | head -1 | sed 's/^bash: -c: //')). This engine reads a receipt as ONE line, so a receipt written across two arrives here truncated at its first newline, usually inside a quote, a \$( ), after a trailing backslash or inside a heredoc. It was NOT evaluated, so this is not a verdict on the entry — and without this guard the syntax error's exit 2 would have read as CLOSE-CANDIDATE, the direction that retires a live entry. Rewrite the receipt on one line (printf '\\n' in place of a literal newline), then re-run."
        continue
      fi
      # `$DIST` IS THE CHECKOUT, NOT THE REF BEING PULLED — REFUSED, NOT SCORED.
      #
      # Sited AFTER the empty-check and the parse-check and BEFORE the run, so a receipt whose
      # text is malformed is still reported as malformed (the author's first repair) and a
      # refused receipt never executes. See FIVE EXPORTED VALUES in this file's header for the
      # measurement: 2 of 28 `$DIST`-naming receipts (of 37 `sh` receipts) on the reference
      # consumer, both of them false CLOSE-CANDIDATEs produced in a single run because the
      # distribution checkout sat three commits past theirs.
      #
      # `continue` HERE PRESERVES THE `NAMED-UPSTREAM` ROW, which is emitted above the verb
      # dispatch and is a signal about the ENTRY rather than about the receipt. A refused receipt
      # must not silence the one signal a rewording cannot defeat.
      #
      # DOWNGRADE-NEVER-CREATE: this can only replace a verdict with a review, never manufacture
      # a close. A conforming receipt is byte-unchanged in status AND in detail.
      if receipt_reads_dist_as_path "$rest"; then
        emit NEEDS-REVIEW "$label" "unresolved: this receipt reads \$DIST as a filesystem path. \$DIST is the distribution's CHECKOUT — a working tree sitting at whatever the operator last checked out, under no obligation to be at theirs ($TV) — so the predicate measures a tree this pull is not pulling while the row would claim it measured theirs. Measured on the reference consumer: both receipts written this way flipped to CLOSE-CANDIDATE in one run, on fixes that landed a release PAST the pull, and a close is the verdict that loses information permanently. Read the distribution at theirs through \$THEIRS_TREE (a materialized tree of theirs, exported to every sh receipt; it has no .git, so use it as a directory) or through a rev-spec, 'git -C \"\$DIST\" show \"\${THEIRS}:<path>\"'. \$DIST itself is for 'git -C' and nothing else. This is a finding about the RECEIPT, not a verdict on the entry."
        continue
      fi
      # MATERIALIZED ONLY WHEN THE RECEIPT ASKS FOR IT, and a failure to materialize is a review
      # rather than a verdict: with the tree absent every read inside it fails, the receipt exits
      # non-zero, and the `*)` arm below would read that as "no longer reproduces".
      case "$rest" in
        *THEIRS_TREE*)
          if ! theirs_tree; then
            emit NEEDS-REVIEW "$label" "unresolved: this receipt reads \$THEIRS_TREE and the tree could not be materialized ($THEIRS_TREE_WHY). The receipt was NOT run, so this is not a verdict on the entry — with the tree absent every read inside it would fail, the receipt would exit non-zero, and that is indistinguishable from the defect no longer reproducing. Check the theirs ref and the distribution repo, then re-run."
            continue
          fi ;;
      esac
      # STDIN IS `/dev/null`, BECAUSE OTHERWISE IT IS THE ENTRY LOOP'S STAGED FILE. This runs inside
      # `while … read …; done < "$LR_STAGE/entries"`, so a receipt inherits fd 0 positioned at the NEXT
      # entry, and any receipt that reads stdin -- a bare `cat`, a `grep` with no file operand, a
      # `read` -- consumes every entry after its own. Those entries then emit NO ROW, and rc is 0
      # with stderr empty. Measured on a three-entry ledger whose first receipt was
      # `cat >/dev/null; <passing check>`: 4 rows became 2, the second STILL-LIVE and the
      # CLOSE-CANDIDATE vanished, and RECEIPTS-UNDECIDED fell from "2 of 2" to "1 of 1" -- a
      # smaller ledger reading as a clean one. The base control in `sh_base_rc` is the same
      # shape and carries the same redirect.
      # Prefix assignments, never `env` -- see sh_base_rc.
      DIST="$DIST" BASE="$BASE" THEIRS="$THEIRS" CONSUMER="$CONSUMER" THEIRS_TREE="$THEIRS_TREE" \
        cr_run "$CONSUMER" bash -c "$sh_prog" </dev/null >/dev/null 2>&1
      sh_rc=$?
      case "$sh_rc" in
        0)
          # THREE-WAY, AND THE FIRST TEST IS ON THE RECEIPT'S TEXT: see IS AN `sh` RECEIPT
          # FALSIFIABLE BY A PULL AT ALL? above for why the refs it mentions -- not the patterns it
          # greps for -- are what decides this.
          #
          # BOTH SPELLINGS OF EACH REF. `$THEIRS` is not a substring of `${THEIRS}`, so one pattern
          # cannot cover the other; the braced form is the one this repo's own rev-path rule
          # REQUIRES, and it is 17 of the 33 occurrences on the reference consumer.
          case "$rest" in
            # `$THEIRS_TREE` IS AN UPSTREAM REF TOO, AND BOTH ITS SPELLINGS ARE NAMED HERE. The
            # unbraced `$THEIRS_TREE` matches the `*'$THEIRS'*` alternation by accident, being a
            # prefix of it; the BRACED `${THEIRS_TREE}` does NOT -- `${THEIRS}` requires a `}`
            # immediately after `THEIRS`. Without this alternation a braced receipt reading the
            # materialized tree falls into the consumer-only partition below and is accused of
            # being unfalsifiable while reading upstream at theirs, which is the opposite of true.
            *'$THEIRS'*|*'${THEIRS}'*|*'$DIST'*|*'${DIST}'*|*'$THEIRS_TREE'*|*'${THEIRS_TREE}'*)
              # Bucket 1 -- consults upstream, so a pull can flip it. BYTE-UNCHANGED.
              #
              # ...AND THE BASE CONTROL IS TAKEN HERE, where the row is already decided. It
              # accumulates a run-scoped COUNT and emits nothing: see THE BASE CONTROL FOR AN `sh`
              # RECEIPT above for the three-way resolve and the exclusions, and the RECEIPTS-
              # UNDECIDED block at the foot of this file for why this is a count and not a verdict.
              sh_base_control "$rest" "$sh_prog" "$sh_rc"
              emit STILL-LIVE "$label" "verify sh: still reproduces at theirs ($TV)" ;;
            *)
              if ! core_map; then
                emit STILL-LIVE "$label" "verify sh: still reproduces at theirs ($TV) — falsifiability NOT checked ($CORE_MAP_WHY, so there is no derived consumer→core table to ask), so a receipt that can only ever read the consumer's installed copy would not have been caught here"
              else
                _ns=0; _up=""
                # STAGED WITH ITS STATUS READ, IN THIS SHELL: `core_map` above made `$LR_STAGE`
                # here, before this call. A failed split is a refusal of the run, not "no subject".
                receipt_named_subjects "$rest" > "$LR_STAGE/named-subjects" \
                  || lr_refuse "the path tokens of $label's sh receipt could not be split (receipt_named_subjects returned $?), so whether it names an upstream file is unknown"
                while IFS="$(printf '\t')" read -r _sp _sc; do
                  [ -n "$_sp" ] || continue
                  _ns=$((_ns + 1))
                  [ -n "$_sc" ] && _up="$_up $_sp (upstream ships it as $_sc)"
                done < "$LR_STAGE/named-subjects"
                if [ "$_ns" -eq 0 ]; then
                  emit STILL-LIVE "$label" "verify sh: still reproduces at theirs ($TV) — falsifiability NOT checked (this receipt names no path-shaped subject this can see, so there was nothing to look up in the derived consumer→core table), so a receipt that can only ever read the consumer's installed copy would not have been caught here"
                elif [ -n "$_up" ]; then
                  emit NEEDS-REVIEW "$label" "unfalsifiable predicate: this receipt reads ONLY the consumer's installed copy — it names neither \$THEIRS nor \$DIST — and at least one file it reads is one upstream SHIPS:${_up}. Re-verification runs BEFORE the apply, so that installed copy is still frozen at base; nothing in base..theirs can move this predicate, and the exit 0 above means STILL-LIVE on this pull and on every pull after the fix lands. Re-anchor on the UPSTREAM file at \$THEIRS — 'verify: theirs_has' / 'theirs_lacks' exist for exactly this and are checked against BOTH refs — or declare 'verify: manual' if the claim is really about the consumer's own state. This is a finding about the RECEIPT, not a verdict on the entry: the entry may well be live, and nothing here says it is not."
                else
                  emit STILL-LIVE "$label" "verify sh: still reproduces at theirs ($TV) — and no pull can settle that: the receipt names neither \$THEIRS nor \$DIST, so it reads only the consumer's own tree, and none of the $_ns path-shaped subject(s) it names is a file upstream ships at theirs (checked against the consumer→core table derived from map_consumer()). The subject is CONSUMER-OWNED with no upstream counterpart, so this is a standing consumer-side invariant, not a defective receipt — there is nothing upstream for a pull to observe. Adjudicate the entry by hand; a re-verification cannot."
                fi
              fi ;;
          esac ;;
        126|127)
          emit NEEDS-REVIEW "$label" "unresolved: the receipt exited $sh_rc (command not found / not executable), which is what a RENAMED or DELETED subject looks like — not a fix. A close here would record an absorption that never happened. Re-anchor the receipt at the subject's current path, then re-run. If the subject really is gone, say so in the entry rather than letting the exit status say it." ;;
        *)
          # THE STAGING DIRECTORY IS MADE HERE, IN THIS SHELL, because the reader runs inside `$( )`.
          # A failed split is status 3 from the reader and a refusal of the run: an empty list is
          # the every-path-exists answer, and the next line would turn it into a CLOSE-CANDIDATE.
          lr_stage_ready || lr_refuse "a staging directory could not be created under TMPDIR=${TMPDIR:-/tmp} (missing or not writable), so the paths $label's sh receipt names could not be checked"
          # The assignment stays one line on its own (the fixture's mutation-subject mutant anchors
          # on it); its status is the substitution's, read on the next line.
          _gone="$(receipt_absent_subjects "$rest")"
          _gone_rc=$?
          [ "$_gone_rc" -eq 0 ] \
            || lr_refuse "the path tokens of $label's sh receipt could not be split (receipt_absent_subjects returned $_gone_rc), so a missing subject would read as a fix"
          if [ -n "$_gone" ]; then
            emit NEEDS-REVIEW "$label" "unresolved: the receipt exited $sh_rc, but consumer-relative path(s) it names DO NOT EXIST:${_gone}. A receipt whose subject is missing exits non-zero for the ABSENCE, and that is indistinguishable from exiting non-zero because the defect is gone — so this status cannot be read as 'fixed'. Re-anchor it at the subject's current path and re-run. Measured on this ledger: an artifact-path migration moved one subject and the entry proposed closing a defect that still reproduced at the new path. (This detail states no mechanism the receipt was checked for: an earlier version asserted an \`&&\` chain short-circuiting, and the receipts it was shown against used \`;\` and explicit exit guards.)"
          else
            # THE BASE CONTROL RUNS ON THE CLOSE PATH TOO, AND THIS IS THE DIRECTION IT MATTERS
            # MOST IN. Everything above this line tests the RECEIPT; nothing tested whether the
            # PULL is what changed its answer. A receipt that already exited non-zero at base was
            # "no longer reproducing" BEFORE the pull, so `base..theirs` is not the event this row
            # attributes the absorption to -- and the row goes on to name a version to annotate
            # with. Counted, never silenced: the close still stands for the operator to confirm.
            sh_base_control "$rest" "$sh_prog" "$sh_rc"
            # AND WHEN IT DID EXIT NON-ZERO AT BASE, THIS ROW MUST NOT OFFER `v$TV`. Measured on a
            # scratch clone of the reference consumer: the detail said annotate v<theirs> while the
            # same run's RECEIPTS-UNDECIDED row said base..theirs was not the event, and the fix had
            # landed two releases earlier at a commit the same run's NAMED-UPSTREAM row listed. The
            # status stays CLOSE-CANDIDATE; only the version it hands the operator changes.
            if [ "${SBC_CLOSE_AT_BASE:-0}" = 1 ]; then
              if [ -n "${NA_ENTRY_SHAS:-}" ]; then
                _cc_ver="upstream's history names this entry's id in commit(s) ${NA_ENTRY_SHAS} (this run's NAMED-UPSTREAM row): read them and annotate with the release that CARRIES the absorbing one"
              else
                _cc_ver="find the release at which this receipt first stops reproducing (bisect THEIRS between earlier distribution releases) and annotate with THAT version"
                [ -z "${NA_ENTRY_KIND:-}" ] || _cc_ver="$_cc_ver (this run's ${NA_ENTRY_KIND} row names this entry's id, but that row is NOT evidence of an absorption, so its commits are not the answer)"
              fi
              emit CLOSE-CANDIDATE "$label" "verify sh: no longer reproduces at theirs ($TV) — but it ALREADY did not reproduce at base ($BASE): the base control exited non-zero too, so base..theirs did NOT absorb this and v$TV is NOT the version to annotate. To close, ${_cc_ver}: 'ADOPTED UPSTREAM (v<that release>, verified <date>)'. Never invent a version. Do NOT delete the entry. Every consumer-relative path this receipt names still exists, so the exit is not a moved subject; a subject named in a form this cannot see is still possible, so confirm before draining."
            else
            emit CLOSE-CANDIDATE "$label" "verify sh: no longer reproduces at theirs ($TV) — likely absorbed. Confirm, then annotate 'ADOPTED UPSTREAM (v$TV, verified <date>)'. Do NOT delete the entry. Every consumer-relative path this receipt names still exists, so the exit is not a moved subject; a subject named in a form this cannot see is still possible, so confirm before draining."
            fi
          fi ;;
      esac
      ;;
    manual)
      # A `manual` RECEIPT UNDER A LABEL THAT IS NOT AN ID IS AN ENTRY-SHAPE DEFECT, AND
      # HAND-REVIEW IS THE ONE STATUS THAT CANNOT SAY SO.
      #
      # THE HARM IS THE JOIN, AND IT IS THE ONLY ONE OF THREE CANDIDATE HARMS THAT SURVIVED
      # BEING DRIVEN. Step 8 routes HAND-REVIEW to "adjudicate the entry body against theirs,
      # then annotate": the ENTRY column is the key the operator greps back into the ledger
      # with, and this file's own label rule truncates at the first ` — ` outside a parenthetical and strips backticks.
      # An id survives that transform; a prose sentence does not. Measured over the reference
      # consumer ledger at the state the defect was filed against, 102 emitted rows: 3 labels
      # do not grep back into the file they came from, ALL THREE prose-titled, against 99 that
      # do. The row names a subject the operator cannot find, and HAND-REVIEW's detail is the
      # one `emit-report.sh` DROPS (`$1=="HAND-REVIEW" ? "" : "  "$3`), so the report carries
      # the unusable key and nothing else.
      #
      # TWO LOUDER HARM THEORIES WERE MEASURED AND ARE FALSE. They are recorded because both
      # read as obviously right and both are the reason a wider fix would have shipped:
      #
      #   (1) "the receipt is INHERITED from a neighbouring entry" -- the filing's own account.
      #       REFUTED. Every `manual` receipt under a prose bullet on all five corpora sits
      #       INSIDE that bullet's own body span, between it and the next entry-shaped line:
      #       entry line 235 / receipt 237 / span end 238, and 601 / 614 / 617, with the same
      #       shape in the archive and in this distribution's backlog. Nothing is inherited;
      #       the receipts were authored for the bullets that carry them.
      #   (2) "the entry can never be archived, so it is resident forever". REFUTED by driving
      #       `ledger-rotate.sh --apply` on a two-entry probe, a prose-titled bullet and an
      #       id-keyed one annotated identically: BOTH moved, both left the live file. Rotation
      #       reads `ledger_archive_awk()`, which keys on the annotation and not on the label.
      #
      # SO THE FIX IS THE STATUS, NOT THE PARSER, and that is the third time this file has
      # reached that answer -- see ENTRY-SWALLOWED's header and the mid-line receipt pass. The
      # bullet grammar stays byte-untouched: narrowing it drops real entries, and a
      # trailing-space requirement already hid 43 of 63 bullet-form entries here once.
      #
      # WHAT THIS DOES NOT REACH, STATED BECAUSE IT READS AS THE SAME SUBJECT AND IS NOT. A bold
      # span at COLUMN ZERO with no list marker -- `**<id>**` -- is not entry-shaped under
      # `ledger_entry_shape()` at all (`^- \*\*` or `^#{2,6}[ \t]`), so it emits no row of any
      # kind and never reaches this dispatch. That is `PC-S305-BARE-BOLD-ENTRY-IS-INVISIBLE-TO-
      # EVERY-REVERIFY`, a separate live defect this fix neither causes nor repairs. Measured
      # across the reference consumer live ledger, its archive and both distribution backlog
      # files: 3 column-zero occurrences, all invisible, against a control of 5 dash-bullet ids
      # in the live ledger alone that are seen.
      #
      # `ledger_entry_id()` IS THE SHARED RULE FROM lib.sh, asked through awk rather than
      # restated as a shell `case`. A local restatement is exactly the drift that file's header
      # records happening inside one release, and a narrower one goes blind on the two forms it
      # was widened for: `_` and `.` in an id (`PC-S330-...-GIT_DIR-...`,
      # `PC-S300-...-AT-0.242.0`), both real entries, both scored as annotations by the old
      # `^[A-Z0-9-]+$` spelling.
      #
      # FALSE-POSITIVE SET, MEASURED OVER THE TOOL'S OWN POPULATION -- OPEN entries carrying a
      # receipt, closure rule applied as the extraction above applies it -- across the reference
      # consumer's live ledger at filing state and today, its archive, and both distribution
      # backlog files. Non-id labels declaring `manual`: 2 at filing state, 1 today, 1 in the
      # archive, 2 in the backlog. Every one is a narrative record or an inventory line, none is
      # an entry: the S295 closure container, the `validate-retro-prereq.sh → RETIRED` fork
      # record, the Rule-18 carve-out bullet, the backlog `## Receipts` documentation heading
      # and a three-feature inventory line. ZERO real entries. Control in the same census: 341
      # id-keyed `manual` entries across the same corpora, none of which this reaches.
      #
      # SCOPED TO `manual`, DELIBERATELY, AND THE WIDER PREDICATE WAS RUN BEFORE IT WAS
      # REJECTED. "any non-id label carrying any receipt" reports 43 across those corpora,
      # including nine `extensions/*-push.md` bullets with real `sh` receipts that run and
      # produce real verdicts -- prose-titled by convention and not defective. A mechanical verb
      # RUNS and its verdict stands on the receipt's own evidence whatever the label says;
      # `manual` is the one verb whose entire output IS the instruction to go and read the
      # entry, so it is the one that needs a findable entry.
      if printf '%s\n' "$label" | LC_ALL=C awk "$(ledger_entry_awk)$(ledger_entry_id_awk)"'
           { if (ledger_entry_id($0) != "") ok=1 } END { exit !ok }'; then
        emit HAND-REVIEW "$label" "verify: manual — no mechanical predicate by design; adjudicate the entry body against theirs ($TV)"
      else
        emit NEEDS-REVIEW "$label" "unresolved: 'verify: manual' declared under a label that is not an entry id, so this row names no entry an operator can find. The ENTRY column is the join key back into the ledger and it is truncated at the first em-dash and stripped of backticks — an id survives that, a prose sentence does not. HAND-REVIEW would route this to 'adjudicate the entry body', which is an instruction to go and read something the row cannot name, and the report drops HAND-REVIEW's detail so nothing else would reach you. This is an ENTRY-SHAPE defect, not a hand-review declaration: the line-leading '- **…**' or '##' this receipt sits under is a narrative record, a section container or an inventory line rather than a titled entry. Either give it a 'PC-'/'BL-' id, or move the receipt to the entry that owns it, then re-run and confirm the row reports under that id. THE BULLET GRAMMAR IS NOT THE THING TO CHANGE: narrowing '- **' to exclude prose drops real entries, which is the remedy PC-S305 is filed against and the one a trailing-space requirement already used to hide 43 of 63 bullet-form entries."
      fi
      ;;
    *)
      emit NEEDS-REVIEW "$label" "unresolved: unknown verify verb '$verb' (expected theirs_lacks | theirs_has | sh | manual)"
      ;;
  esac
done < "$LR_STAGE/entries"
# `--receipt-tokens` ends with the loop: nothing after it is a receipt token.
[ -z "$LR_TOKENS_MODE" ] || exit 0

# RESET, BECAUSE THE LOOP LEAVES ITS LAST ENTRY'S SUFFIX BEHIND. `RSFX` is set per receipt
# INSIDE the loop above and read by `emit()` everywhere, so whatever the final iteration left in
# it is appended to every row emitted BELOW this line. Those rows belong to no receipt at all:
# RECEIPTS-UNDECIDED is run-scoped, and an ENTRY-SWALLOWED row belongs to an annotation. A suffix
# there names a receipt that did not produce the row, which is an attribution an operator cannot
# check against anything. The single-receipt case hid this — it leaves the variable empty — so
# the leak appears only when the last entry the loop processes carries more than one.
RSFX=""

# --- RECEIPTS-UNDECIDED: how much of the STILL-LIVE column this pull actually measured ------
#
# THE STATE THIS MAKES VISIBLE. `theirs_has` reports STILL-LIVE when the substring is present at
# theirs. If it was present at BASE too, then nothing in `base..theirs` moved the predicate, and
# this run's STILL-LIVE is a RESTATEMENT of the last run's, not a new measurement. The entry may
# be live or long fixed; this pull did not distinguish them.
#
# That is not a hypothetical. Every guard in this file tests the receipt, and SKILL.md step 3f
# already carries the rule that would prevent the failure — *anchor a `theirs_has` receipt on a
# token the FIX MUST REMOVE* — while stating in the same breath that it *"has no guard at all,
# and it is the verb most receipts use"*. MEASURED on the reference consumer at 0.301.0, five
# `STILL-LIVE` verdicts re-checked against the code by hand: THREE were false, and all three had
# anchored on text their own fix keeps —
#   PC-S299-…-SIGPIPE-FALSE-ABSENT           anchored `grep -qF -- `, which IS the repaired line
#   PC-S299-…-MISATTRIBUTES-ABSORBING-VERSION anchored prose the corrected emit still prints
#   PC-S316-ABSORPTION-DETECTOR-…-ANCHORS     anchored a guard the fix deliberately KEPT, adding
#                                             a second pass beside it — which that entry's own
#                                             receipt note predicted it would miss
# Only ONE of the three was visible to `named_absorbed`; the other two are invisible to every
# other signal here. And this file's own tally, run against that ledger, is **24 of 24** — every
# `theirs_has` receipt it carries. (A standalone probe of the same question said 23 of 23: it
# skipped a receipt whose path resolves only through the basename fallback this file implements.
# The number above is the SHIPPING code's, which is the only one that can be quoted.)
#
# WHY A COUNT AND NOT A VERDICT. "Present at both refs" is ALSO the normal state of a genuinely
# live entry, so it cannot decide any single row — the same undecidability the `theirs_lacks`
# unfalsifiable case has, and there the answer was a third ref. There is no third ref for this
# verb: the question is *would the fix have had to remove this token*, which is not answerable
# from two trees. A predicate WAS built and measured — the bucket, narrowed to entries whose
# cited FILE changed in `base..theirs` — and it is NOT SHIPPED: measured by that same standalone
# probe it fires on 15 of the 23 it could see, including
# entries confirmed live (`PC-S302-…-DISARMS-LC-A1`, whose subject sentence is still in
# SKILL.md). An unmeasured lint is one the operator turns off. Do not rebuild it.
#
# So this claims only what it can carry: a COUNT of a defined set, with no per-entry accusation
# and therefore no false-positive set. It reaches the operator because it is not `STILL-LIVE` —
# `emit-report.sh` filters that one status out, which is precisely why the false confidence has
# been invisible: the report shows closes, and zero closes reads as nothing to close.
#
# SILENT AT ZERO, AND THE ZERO IS EARNED. The row is emitted only when the bucket is non-empty,
# so a ledger whose receipts are all well-anchored says nothing — and $th_total is the control
# that makes that silence readable, because a run with no `theirs_has` receipts at all has an
# empty bucket for a completely different reason.
#
# THE `sh` HALF IS THE SAME CLAIM ONE VERB ALONG, AND IT RIDES IN THIS ROW RATHER THAN IN A SECOND
# ONE. `sh` is the verb most receipts use; until the base control above existed it was the verb
# with no base-side measurement at all, so a `verify: sh` STILL-LIVE said "exit 0 at theirs" and
# nothing whatever about whether this pull is what produced that. A SECOND run-scoped row was
# considered and rejected: the two rows would carry one sentence in two spellings, and an operator
# reading a report scrolls past the second. The DETAIL separates them; the ROW does not.
#
# COUNTS, NOT PER-ROW ACCUSATIONS, AND THE MEASUREMENT IS WHY. On the reference consumer's live
# ledger every eligible `sh` receipt reads the same at both refs — widened to its archive, 49 of 50
# — so a per-row status here would accuse the whole ledger and a NEEDS-REVIEW would make the
# operator's worklist the ledger itself. Roughly one receipt in fifty discriminates; the count says
# which run measured something, and only the operator can say which entry.
#
# THE REFUSED COUNT IS REPORTED BESIDE THE NUMERATOR AND IS NOT IN IT. A base control that exited
# 126/127 never ran. Folding it into either side would make a broken control read as a measurement
# — in one direction as "the pull moved this", in the other as "it did not" — and both are claims
# about an evaluation that did not happen.
#
# THE FOUR COUNTS ARE SUMMED INTO `th_undecided` AND THE GATE LINE IS BYTE-UNCHANGED, deliberately.
# Four `||`-joined tests spread across a continuation would read identically and would silently
# retire three fixture mutations that anchor on this line by its exact text — a mutation that
# matches nothing is a lost subject, and the arm it feeds then reads exactly like one that passed.
# The `theirs_has` numerator moves to `$th_only`, which is that verb's own count and the only value
# its sentence may print; the increment site inside the loop is untouched, so the mutation that
# drops the base test there still moves the number it is written to move.
th_only=$(( ${th_undecided:-0} ))
th_undecided=$(( th_only + ${sh_live_undecided:-0} + ${sh_close_undecided:-0} + ${sh_refused:-0} ))
if [ "${th_undecided:-0}" -gt 0 ]; then
  # THE ENTRY COLUMN IS A CONSTANT, NOT `$LEDGER`, AND THAT IS NOT COSMETIC. This row is
  # run-scoped, so it has no entry to name — and the obvious filler is the ledger path, which is
  # spelled differently depending on how the caller addressed the same file. The
  # `ledger-reverify-unfalsifiable` fixture asserts precisely that a verdict cannot depend on the
  # addressing, and it caught this: `<consumer>/./_bmad-…/push-candidate-ledger.md` and an arg-5
  # copy elsewhere are the same run and must produce the same rows.
  #
  # THE `theirs_has` SENTENCE OPENS THE DETAIL AND IS BYTE-UNCHANGED when its count is non-zero.
  # The `sh` sentences are APPENDED. A row whose leading clause moved with the corpus would make
  # every reader of this detail — the fixture's tally arm included — key on whichever verb
  # happened to fire first.
  _und_det=""
  if [ "${th_only:-0}" -gt 0 ]; then
    _und_det="$th_only of $th_total 'theirs_has' receipt(s) reported STILL-LIVE on a substring present at BASE as well as at theirs ($TV), so THIS PULL MOVED NEITHER SIDE OF THEM: those verdicts are restatements of the previous run, not new measurements. A STILL-LIVE here is not evidence the defect survives — an anchor on text the fix KEEPS survives the fix, and the entry can then never close. Re-anchor each on a token the fix must REMOVE (step 3f), or read the code. Do not treat a zero CLOSE-CANDIDATE count from this run as evidence that nothing was absorbed."
  fi
  if [ "${sh_live_undecided:-0}" -gt 0 ]; then
    _und_det="$_und_det${_und_det:+ }AND THE SAME OF THE 'sh' VERB: $sh_live_undecided of ${sh_live_total:-0} 'verify: sh' receipt(s) reported STILL-LIVE and exited 0 with \$THEIRS REBOUND TO \$BASE as well, so base..theirs moved neither side of them either. The receipt re-ran byte-identically, one binding apart. Same remedy: anchor on something the fix must change, or read the code."
  fi
  if [ "${sh_close_undecided:-0}" -gt 0 ]; then
    _und_det="$_und_det${_und_det:+ }AND $sh_close_undecided of ${sh_close_total:-0} 'verify: sh' CLOSE-CANDIDATE(s) ALSO exited non-zero at BASE, so the receipt was already 'no longer reproducing' BEFORE this pull and base..theirs is not the event that absorbed it. Establish what did before annotating a version — an absorption attributed to the wrong release is a permanent record, and a close is the verdict that cannot be taken back."
  fi
  if [ "${sh_refused:-0}" -gt 0 ]; then
    _und_det="$_und_det${_und_det:+ }${sh_refused} 'verify: sh' base control(s) REFUSED (exit 126/127: command not found or not executable), which is what a renamed or deleted subject looks like at base. Those never ran, so they are in NO numerator above and nothing here says whether this pull moved them."
  fi
  # THE EXCLUSIONS ARE STATED WITH THEIR COUNTS, AND ONLY THE CLASSES THAT HAVE MEMBERS. Three
  # classes of `sh` receipt get no base control at all, each for a reason that is a property of the
  # RECEIPT rather than of the entry, and a denominator whose population is unstated is a count an
  # operator cannot check. Derived from the tallies rather than recited: a class with nothing in it
  # is a sentence with no subject, and on a ledger where one class applies the other two are
  # exactly the "for the record" material that turns a finding into a paragraph to skim.
  _und_ex=""
  [ "${sh_ex_neither:-0}" -gt 0 ] && _und_ex="$_und_ex ${sh_ex_neither} naming neither \$THEIRS nor \$DIST (they read only the consumer's installed tree, which no rebinding moves);"
  [ "${sh_ex_base:-0}" -gt 0 ] && _und_ex="$_und_ex ${sh_ex_base} naming \$BASE themselves (the rebinding would have them compare base against base, and a seeded 'git diff \$BASE \$THEIRS' receipt FLIPS to the close direction under it);"
  [ "${sh_ex_tree:-0}" -gt 0 ] && _und_ex="$_und_ex ${sh_ex_tree} reading \$THEIRS_TREE (materialized at theirs, with no base twin, so the control would answer SAME by construction);"
  if [ -n "$_und_det" ] && [ -n "$_und_ex" ]; then
    _und_det="$_und_det THE 'sh' DENOMINATORS EXCLUDE, BY CONSTRUCTION:${_und_ex%;}."
  fi
  emit RECEIPTS-UNDECIDED "(receipt base controls)" "$_und_det"
fi

# ---------------------------------------------------------------------------
# ENTRY-SWALLOWED — a bold-bullet annotation that became its own entry
# ---------------------------------------------------------------------------
# THE DEFECT. `ledger_entry_shape()` opens a new entry on ANY line-leading `- **`. That is
# correct for a ledger whose entries are bullets, and it is what makes an ANNOTATION written in
# the same shape indistinguishable from one. An operator who annotates an entry with
# `- **Case 3 (…)** …` splits that entry in two: everything after the annotation, INCLUDING the
# receipt, is attributed to a new entry labelled with the annotation prose, and the real entry
# stops emitting any row under its own id. Nothing said so. The reference consumer hit this while
# annotating an entry and two intermediate runs read clean.
#
# NOT A RE-KEYING OF THE ENTRY-SHAPE RULE. That remedy was considered and rejected: the bullet
# arm is load-bearing for every ledger whose entries are bullets, which is most of them, and
# narrowing it drops real entries. v0.171.1 recorded the same class one heuristic over -- a
# swallowed entry produces no row at all -- and the answer there was the same: leave the parser,
# ship the diagnostic.
#
# WHAT IS DETECTABLE, MEASURED, AND WHAT WAS REJECTED ON THE WAY. Two predicates were measured
# against the reference consumer before this one shipped, and both are recorded because both read
# as obviously right:
#
#   (1) "an entry that ends without emitting a row". UNSHIPPABLE: an entry with no `verify:` line
#       legitimately emits nothing unless upstream history names its id (a prose-titled one never
#       emits), and that was 58 entries there (15 id-shaped, 43 prose). It reports most of the
#       ledger.
#   (2) "a receipt attributed to a label that is not an entry id". Also unshippable, and this one
#       had to be run against the real tool to find out: SEVEN rows, of which SIX are real entries
#       that simply carry prose titles rather than id keys. A standalone probe scored it 1 of 1
#       because the probe anchored `verify:` at column zero while the real receipt pattern
#       tolerates the indentation every bullet-nested receipt actually has. The probe was stricter
#       than the thing it was modelling, so it under-counted, and its clean result was an artefact.
#
# THE SIGNAL IS THE COLON. An annotation is written as a lead-in -- `- **The share:** the analyst
# also reads ...` -- and an entry is written as a title. The bold span of a lead-in ends in a
# colon; the bold span of a title does not. Measured across all 52 top-level bullets on the
# reference consumer: THREE end in a colon, and those three are exactly the annotation sub-bullets
# of one entry, each of which truncates it. The other 49 are real entries. FALSE POSITIVES: ZERO.
#
# The id-shape guard is kept as a second condition so that an entry legitimately keyed
# `- **PC-FOO-BAR:**` cannot be reported for its punctuation alone.
#
# BULLETS ONLY. A heading ending in a colon is a section heading and is not this defect.
#
# A SEPARATE PASS, DELIBERATELY. It reuses the single-homed boundary rule but runs its own scan,
# so a diagnostic added here cannot perturb the receipt parse above -- which is the parse this
# entire tool exists to get right.
# (No apostrophes anywhere below: the awk program is a single-quoted shell string.)
# THE COLON IS NOT THE ONLY SIGNAL, AND ON ITS OWN IT FIRES ON NOTHING. The paragraphs above
# are the record of why the colon was chosen and they stay; what follows is what the colon
# missed. An annotation whose bold span does NOT end in a colon -- `- **False CLOSE-CANDIDATE**
# this span has no colon` -- truncates the entry above it exactly as a colon one does, captures
# that entry's receipt, and produces NO row under the swallowed id AND no row here either.
#
# MEASURED, AND THE COLON GATE IS INERT ON EVERY CORPUS AVAILABLE: it fires ZERO times across
# the reference consumer live ledger, that consumer archive, and both of the distribution
# backlog files, while those same corpora contain annotation bullets that really are swallowing
# entries. A gate that has never fired reads exactly like a corpus with nothing to report.
#
# THE SECOND SIGNAL IS THE CONJUNCTION OF THE TWO PREDICATES REJECTED ABOVE, AND NEITHER HALF
# IS SHIPPABLE ALONE -- that is why this is not a re-run of a settled argument. Predicate (1),
# an entry that emits no row, reports 58 entries there. Predicate (2), a receipt attributed to
# a non-id label, reports 11 in the live ledger and 6 of the 7 originally measured were real
# prose-titled entries. Their CONJUNCTION is the actual harm signature: a non-id bullet
# CAPTURED a receipt AND the id-keyed entry above it emitted none of its own, so that entry
# lost its only row to the line below it.
#
# FALSE POSITIVES: ZERO, ENUMERATED RATHER THAN ASSERTED. The conjunction fires 1 time in the
# live ledger, 0 in the consumer archive and 3 in the distribution backlog, and all four are
# genuine annotation sub-bullets -- `Fix-is-release.` inside
# PC-S334-ABSORBED-AT-READS-THE-VERSION-BLOB-AT-THE-FIX-COMMIT, and `(c) CONTROL`,
# `N>=10 live timing-ordering harness` and a `3 of the 9 older resolutions` lead-in inside
# three BL- entries. Predicate (2) alone fires 11 times on the same live ledger.
#
# THE FALSE NEGATIVE IS DELIBERATE AND IT IS THE BENIGN DIRECTION. An entry whose own receipt
# sits ABOVE the annotation still emits its row, so nothing is silently lost and this stays
# quiet. The harm this reports is the LOSS of a row, not the presence of an annotation.
#
# `ledger_entry_id()` REPLACES A LOCAL `idshape()` THAT HAD ITS OWN FALSE NEGATIVES. That
# helper required `^[A-Z0-9-]+$`, which excludes `_` and `.`; two real entries on the reference
# consumer failed it. It is now single-homed in `lib.sh` beside the shape rule, which is what
# `ledger-entry-boundary-measurement.md` asks for, and `ledger-rotate.sh`s
# refusal guard reads the same one. This greedy strip is the ENTRY-SWALLOWED pass's own; the rule
# that decides which labels the NAMING queries ask about is `label_entry_id`.
awk -v DASH=' — ' "$(ledger_entry_awk)$(ledger_entry_id_awk)$(ledger_label_cut_awk)${CLOSE_AWK}"'
  function idshape(s) {
    sub(/[[:space:]]*\(.*\)[[:space:]]*$/, "", s)
    return (ledger_entry_id(s) != "")
  }
  function flush() {
    if (label == "" || !is_bullet || idshape(label)) return
    if (label ~ /:$/)
      printf "%s\t%s\t%s\t%s\n", label, (hasv ? "CAPTURED" : "none"), (prev_id == "" ? "(no id-shaped entry above)" : prev_id), "colon"
    else if (hasv && prev_id != "" && !prev_id_hadv && !prev_id_closed)
      printf "%s\t%s\t%s\t%s\n", label, "CAPTURED", prev_id, "capture"
  }
  {
    shape = ledger_entry_shape($0)
    if (__lef_idl != "" && label != "" && ledger_entry_id(label) == "") { label = __lef_idl; next }
    if (shape != "") {
      flush()
      if (label != "" && idshape(label)) { prev_id = label; prev_id_hadv = hasv; prev_id_closed = hasclose }
      fenced_in = label
      l = $0
      if (shape == "bullet") { sub(/^(- )?\*\*/, "", l); sub(/\*\*.*/, "", l) }
      else                   { sub(/^#+[ \t]*/, "", l) }
      l = label_cut(l)
      sub(/[[:space:]]+$/, "", l)
      gsub(/`/, "", l)
      label = l; hasv = 0; hasclose = 0; is_bullet = (shape == "bullet")
      # THE FENCE RESET, REPORTED. lib.sh opens an entry on an id-keyed line even inside a
      # fence -- hiding an id is the worse failure -- and records the NR it did that at. A
      # non-id fenced line (the PC-S308 shape) is simply not a boundary any more and needs no
      # row; this one truncates the entry above it exactly as an annotation does, so it is
      # reported under the same status with its own signal.
      if (__lef_reset == NR)
        printf "%s\t%s\t%s\t%s\n", label, "none", (fenced_in == "" ? "(no entry above)" : fenced_in), "fence"
      next
    }
    if ($0 ~ /^[ \t]*(<br[ \t]*\/?[ \t]*>)?[ \t]*[-*]?[ \t]*`?verify:/) hasv = 1
    # THE SAME LIFT THE OTHER THREE DRIFTED PREDICATES NOW USE, AND THIS FILE IS THE ONE THE
    # GRAMMAR LIVES IN -- so an unanchored copy HERE was the least defensible of the four. It
    # suppressed a SWALLOWED-RECEIPT finding whenever a body line merely MENTIONED the phrase.
    if (ledger_body_closes($0)) hasclose = 1
  }
  # A FENCE STILL OPEN AT END OF FILE. lib.sh reports a reset only on an id-keyed line, so an
  # unterminated fence in the LAST entry -- the shape a rotation split leaves behind -- would
  # otherwise read as clean. The label is the entry that opened it.
  END { flush(); if (__lef_in && label != "") printf "%s\t%s\t%s\t%s\n", label, "none", "(end of file)", "unterminated" }
' "$LR_LEDGER_COPY" 2>/dev/null \
| while IFS="$(printf '\t')" read -r sw_label sw_cap sw_prev sw_sig; do
    [ -n "${sw_label:-}" ] || continue
    if [ "$sw_cap" = CAPTURED ]; then
      sw_harm="and it CAPTURED that entry's verify: receipt, so the entry now emits NO row under its own id — which reads exactly like an entry with nothing to report"
    else
      sw_harm="so everything below it is attributed to this annotation rather than to that entry"
    fi
    if [ "${sw_sig:-colon}" = unterminated ]; then
      emit ENTRY-SWALLOWED "$sw_label" "this entry opens a fenced code block that is still open at the end of the ledger. Every entry-shaped line after that opener was read as fenced: an id-keyed one still opened an entry (and is reported above), a prose-titled one opened nothing and emits no row. Close the fence, then re-run."
      continue
    fi
    if [ "${sw_sig:-colon}" = fence ]; then
      # THE FENCED ID-KEYED LINE. Not an annotation: an entry-shaped line carrying an id sits
      # INSIDE a fenced code block opened in the entry above it. lib.sh ignores a fenced line
      # whose label is not an id, and opens an entry on one that is -- because the fence is
      # either unterminated or quoting an entry heading, and in both cases silently hiding an
      # id-keyed entry is the worse failure. So the entry above is truncated here, and this row
      # says so rather than leaving a parse the operator cannot see.
      emit ENTRY-SWALLOWED "$sw_label" "this id-keyed entry line sits INSIDE a fenced code block that the entry above it (${sw_prev}) opened and did not close before it. Either that fence is unterminated, or this line is a quotation of an entry heading. The boundary rule opened a new entry here anyway, because hiding an id-keyed entry is the worse failure, so the entry above is truncated at this line and everything after it — including any verify: receipt — is attributed to ${sw_label}. Close the fence, or indent the quoted line so it does not start at column 0, then re-run and confirm both entries report under their own ids."
      continue
    fi
    if [ "${sw_sig:-colon}" = colon ]; then
      sw_why="its bold span ends in a colon and it is not an id"
    else
      sw_why="its bold span is not an id, it CAPTURED a receipt, and the id-keyed entry above it emitted NO row of its own — the signature of an entry losing its only row to the line below. The bold span does NOT end in a colon, which is why the colon signal alone cannot see this one"
    fi
    emit ENTRY-SWALLOWED "$sw_label" "this bullet is an annotation lead-in, not an entry title — ${sw_why}. A line-leading '- **…**' opens a NEW entry, so this line truncates the entry above it (nearest id-shaped entry above: ${sw_prev}) ${sw_harm}. Re-indent the annotation so it does not start a line, or drop the bold, then re-run and confirm the entry reports under its own id."
  done

# ---------------------------------------------------------------------------
# NEEDS-REVIEW / mid-line receipt — a real receipt the anchored grammar cannot spell
# ---------------------------------------------------------------------------
# THE DEFECT. The receipt rule above is anchored at the start of the line, and its own header
# records why: unanchored, a PROSE MENTION becomes a receipt, and on the reference consumer 20 of
# 85 lines carrying the token are prose. But an operator writing a body paragraph reaches the end
# of a sentence and appends the receipt to it -- the consumer filed exactly that shape -- and the
# anchored rule then sees no receipt at all. The entry emits NO row of any kind, which is
# byte-identical to an entry that declares no receipt, so the operator is told nothing and the
# receipt is never run.
#
# WHY THIS IS A REPORT AND NOT A GRAMMAR CHANGE. Widening the anchor re-admits every prose
# mention, which is the defect the anchor exists to prevent, measured. So the parse above is left
# byte-alone and the harm is REPORTED instead -- the same trade the ENTRY-SWALLOWED block above
# records making twice, for the same reason: a diagnostic must not perturb the receipt parse this
# whole file exists to get right.
#
# WHY NOT PREDICATE (1), "an entry that emits no row". The ENTRY-SWALLOWED header enumerates that
# one as unshippable: an entry with no receipt legitimately emits nothing, and that is 58 entries
# on the reference consumer. This predicate is the strict subset of it that carries EVIDENCE the
# author meant to write a receipt -- the verb is there, in the body, in the wrong position.
#
# NEEDS-REVIEW, NOT A NEW STATUS. The finding is a defect in the RECEIPT, which is exactly what
# that status already means here and what SKILL.md step 8 already tells the operator to do with
# one (repair the receipt, close nothing on it). Routing this through the row that exists costs
# no vocabulary and no new disposition; the DETAIL names the cause, as the other three do.
#
# THE FOUR CONJUNCTS, AND EACH SUBTRACTS A CLASS THAT REALLY EXISTS IN THE CORPUS:
#
#   no line-anchored receipt   an entry WITH a receipt whose body also mentions the token
#                              mid-line is a normal entry, and its receipt ran.
#   not closed                 a closed entry is skipped by the classifier by design, so a
#                              never-run receipt inside one costs nothing.
#   outside a fence            a receipt inside a fenced block is recorded OUTPUT or a worked
#                              example, not a directive. The consumer archive carries such lines.
#   outside inline backticks   a body that QUOTES the token (`verify: manual`) while explaining
#                              the convention is prose, and this ledger is full of that.
#
# TWO MORE QUOTING SHAPES ARE SILENT, AND THAT IS A RULING RATHER THAN AN OVERSIGHT. A BLOCKQUOTED
# line (`> verify: …`) is a quotation of somebody elses receipt or of this tools own output -- the
# ledger quotes both -- and an HTML COMMENT (`<!-- verify: … -->`) is text the rendered document
# does not even show. Neither is a receipt anyone expects to run, so reporting one would tell the
# operator to MOVE a receipt that never was one. Comment spans are stripped exactly as backtick
# spans are; a line whose first non-blank character is `>` is skipped whole.
#
# AN ENTRY CARRYING BOTH AN ANCHORED RECEIPT AND A MID-LINE ONE STAYS SILENT, BY DESIGN. Conjunct
# one refuses it, and the reason is the harm this reports: such an entry already emits a row per
# anchored receipt, so it is not SILENT in this defects sense and the operator is not being told
# nothing. Measured across the four corpora, the only entry of that shape is this defects own
# entry in the distribution backlog.
#
# TWO MID-LINE RECEIPTS IN ONE ENTRY EMIT ONE ROW, naming the FIRST. The finding is that the entry
# is silent, which is one fact about the entry; a row per offending line would repeat it.
#
# FALSE-POSITIVE SET, MEASURED WITH THIS PASS over four corpora and reported beside the arm as
# `verification-discipline.md` requires: the reference consumer live ledger 1 -- the motivating
# entry, and it is a true positive -- its archive 0, and both distribution backlog files 0.
#
# A SEPARATE PASS, for the ENTRY-SWALLOWED block`s reason. It reuses the single-homed boundary
# rule, the single-homed body close rule and the single-homed ENTRY-LINE close rule, and runs its
# own scan.
# (No apostrophes anywhere below: the awk program is a single-quoted shell string.)
#
# THE FENCE STATE IS lib.sh`s, NOT A LOCAL TOGGLE. `ledger_entry_shape()` maintains `__lef_in` per
# line and its header records that the obvious global-parity toggle is the WRONG form -- measured,
# it hid 6 live ids and 59 archived ones on the reference consumer, because that corpus carries an
# odd number of delimiters. Calling the shape rule on every line and reading its flag is what
# keeps this pass and the parse above agreeing about what is fenced.
awk -v DASH=' — ' "$(ledger_entry_awk)$(ledger_label_cut_awk)${CLOSE_AWK}${ELC_AWK}"'
  function flush() {
    if (label != "" && !anchored && !closed && midnr > 0)
      printf "%s\t%s\t%s\n", label, midnr, midverb
    label=""; anchored=0; closed=0; midnr=0; midverb=""
  }
  {
    shape = ledger_entry_shape($0)
    if (__lef_idl != "" && label != "" && ledger_entry_id(label) == "") { label = __lef_idl; next }
    if (shape != "") {
      flush()
      l = $0
      if (shape == "bullet") { sub(/^(- )?\*\*/, "", l); sub(/\*\*.*/, "", l) }
      else                   { sub(/^#+[ \t]*/, "", l) }
      l = label_cut(l)
      sub(/[[:space:]]+$/, "", l)
      gsub(/`/, "", l)
      label = l
      if (ledger_entry_line_closes($0)) closed = 1
      next
    }
    if (label == "") next
    if (ledger_body_closes($0)) closed = 1
    # INSIDE A FENCE: not a directive. Read AFTER the shape call above, which is what maintains it.
    if (__lef_in) next
    if ($0 ~ /^[ \t]*(<br[ \t]*\/?[ \t]*>)?[ \t]*[-*]?[ \t]*`?verify:/) { anchored = 1; next }
    # A BLOCKQUOTED LINE IS A QUOTATION, WHOLE. Tested BEFORE the span strips, because a quoted
    # receipt carries no backticks of its own and would otherwise reach the match.
    if ($0 ~ /^[ \t]*>/) next
    # INLINE CODE SPANS AND HTML COMMENT SPANS STRIPPED BEFORE THE TEST, never after: a body that
    # quotes the token while explaining the convention is prose, and a commented-out receipt is
    # text the rendered document does not show. FIRST match kept, so the row names the earliest
    # offence.
    t = $0
    gsub(/`[^`]*`/, "", t)
    gsub(/<!--([^-]|-[^-])*-->/, "", t)
    if (midnr == 0 && match(t, /verify:[ \t]*(sh|manual|theirs_has|theirs_lacks)([^A-Za-z0-9_]|$)/)) {
      midnr = FNR
      midverb = substr(t, RSTART, RLENGTH)
      sub(/^verify:[ \t]*/, "", midverb)
      sub(/[^A-Za-z0-9_]$/, "", midverb)
    }
  }
  END { flush() }
' "$LR_LEDGER_COPY" 2>/dev/null \
| while IFS="$(printf '\t')" read -r ml_label ml_nr ml_verb; do
    [ -n "${ml_label:-}" ] || continue
    RSFX=""
    emit NEEDS-REVIEW "$ml_label" "mid-line receipt: this entry declares no line-anchored verify: line, but line ${ml_nr} of its body carries \`verify: ${ml_verb}\` mid-sentence. The anchored grammar (deliberately — a prose mention must not be a receipt) cannot see it, so the receipt was NEVER RUN and the entry emits no verdict at all, which reads exactly like an entry with nothing to report. Move the receipt to its own line (\`verify: ${ml_verb} …\` at line start) and re-run."
  done

exit 0   # classifier — the while-pipe's status is irrelevant; a close never blocks
}

lr_main() {
  lr_main_opts; lr_main_self; lr_main_boot; lr_main_args "$@"; lr_main_input
  lr_init_rd; lr_init_shdiff; lr_init_coremap; lr_init_ttowned; lr_init_stage; lr_main_trap
  lr_init_theirstree; lr_main_selfbase; lr_main_ledgertop; lr_init_scannable; lr_main_version; lr_main_entries
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
lr_main "$@"
