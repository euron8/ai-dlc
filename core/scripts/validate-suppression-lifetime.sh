#!/usr/bin/env bash
# validate-suppression-lifetime.sh — an operator's permission to proceed past a failing
# check has a lifetime, and a terminal entry may not close a check that is still red.
#
# WHY THIS EXISTS, AND WHY IT IS NOT THE MECHANISM THAT WAS FIRST SPECIFIED
# `RESOLVED` and `OVERRIDDEN` close a QUESTION. Neither closes a CHECK, and neither names
# one. Measured on the reference consumer: a `hard_block: true` check failed at two
# consecutive planning gates and the pipeline proceeded past both of them on a SINGLE
# operator turn, each passage recorded in the gate log as "carried forward, none
# re-litigated".
#
# The obvious diagnosis — "the check went silent and nothing re-ran it" — was measured and
# is FALSE. Both affected checks were emitted at all three of that sprint's planning gates
# and read FAIL, FAIL, PASS. The check re-ran every time and re-reported its failure; the
# metrics carry all three verdicts. What was reused was the AUTHORIZATION.
#
# That is why this script bounds the licence and not the check. An expiry that "forces the
# check to re-run" would be a no-op against the only corpus available, because the check
# never stopped running. What expires here is the operator's permission to walk past a
# verdict that is still red.
#
# THE VERDICT IS RE-READ, NEVER ASSUMED
# A suppression past its expiry is only a failure if the named check is STILL failing. The
# check's own recorded verdict decides that, read from gate-metrics.jsonl at the most
# recent RECORDED gate -- the previous one, since Check 12 writes this gate's rows after
# Check 2 has run. The expiry message names that row's `ts`. A suppression whose cause was genuinely fixed costs nothing and reports
# nothing — in the measured sprint the third gate is exactly that case. This is what keeps
# the arm from becoming a bookkeeping lint on entries nobody needs to touch again.
#
# THE CHECK ID IS JOINED TO THE CATALOG, NOT MATCHED BY REGEX
# Measured on the reference consumer: `pending.md` carries the literal prose token
# "Check 924", which is not a check in any catalog. A bare /Check [0-9]+/ invents subjects
# and then reports findings about them. Every id this script acts on must appear in
# enforcement-map.yaml, and ids that do not are counted and named as UNKNOWN rather than
# silently dropped — a dropped id is a subject the operator never hears about.
#
# ZERO-CONTROL. Every verdict line carries the counts it was computed over
# (`entries_scanned`, `suppressed`, `terminal_naming_check`, `malformed_attempt`). A run
# that matched nothing prints zeros rather than the same clean line a fully-conforming
# file prints. Per CLAUDE.md: a regex matching nothing must not read like full coverage.
#
# A SUPPRESSION IS DECLARED BY ITS FIELDS, AND THE STATUS TOKEN IS NOT THE DECLARATION
# `**Status:**` is parsed by taking the first `[A-Z_]+` run after the label, so a line
# reading `DECIDED_AUTONOMOUSLY (root cause), with a SUPPRESSED marker on Check 22 below.`
# classifies as `DECIDED_AUTONOMOUSLY`. The `case` below has no else, so the entry is
# scanned, skipped, and counted only in `entries_scanned`: the `suppressed` figure is
# identical whether one suppression was attempted and dropped or none was attempted at all.
# Measured on the reference consumer, that is the failure mode that shipped — the author
# added `**Suppresses:**`, `**Expires after:**` and an operator citation directly below,
# and not one of them was read.
#
# BOTH FIXES THE CANDIDATE PROPOSED WERE MEASURED AND BOTH ARE UNSHIPPABLE. Requiring the
# `**Status:**` line to be EXACTLY one token rejects most of the corpus, because a
# suppression conventionally carries `SUPPRESSED (operator, <ts>)`. Flagging a second
# vocabulary token elsewhere on the line scores 5 of 108 status lines on the reference
# consumer and ALL FIVE ARE FALSE — four say "not a HARD_BLOCK" and one says "already
# RESOLVED BY FACT below", so the negation and the intent are the same shape, and the
# rule cannot separate the true positive from them.
#
# So the arm keys on the FIELDS, not on the line. `**Suppresses:**` and `**Expires
# after:**` exist for exactly one disposition; an entry carrying either while classifying
# as anything other than `SUPPRESSED` has had its authorization silently discarded.
# False-positive set on the reference consumer: 0 of 123 entries, against a control of 16
# entries that do classify `SUPPRESSED`.
#
# THE IN-FORCE QUERY IS THE SAME PREDICATE, ASKED BY THE GATE THAT ADOPTS A FAIL
# `--in-force` lists every suppression that is well-formed, names a catalog check, and is
# within its lifetime — one row per entry on stdout, tab-separated:
#   <catalog-or-empty> <check-id> <expires-after> <gates-elapsed> <operator-auth line> <entry header, 92 chars>
# The header is LAST because it is the only field that can itself contain a tab; every reader
# splits on a bounded field count so the header absorbs the remainder. The operator-auth line
# is carried verbatim and unparsed: WHETHER THAT CITATION IS GENUINE IS NOT DECIDED HERE, and
# a caller that can reach a transcript corpus is expected to verify it before treating the row
# as a licence. `ai-dlc-gate-remediation-guard.sh` does; see its arm 7b.
# `validate-gate-adjudication.sh` asks this before it blocks on a per-check FAIL, so the one
# place that defines "in force" is this file; the gate does not restate the grammar. In this
# mode the exit is 0 whenever the file was read (an empty list is a real answer and is printed
# as `in_force=0` on stderr), and 2 on a refusal exactly as below. Malformed and expired
# entries are simply not listed; the diagnostics for them stay on stderr, because a caller
# leaning on a suppression that is malformed should see why it did not count.
#
# THE WAIVED VERDICT, FAIL_WAIVED, AND WHAT EXPIRES IT
# A gate-metrics row may record `"verdict": "FAIL_WAIVED"` with a `waiver_id`: the check failed
# and the operator waived it through the escalation entry the id names. It is NOT a pass. The
# id's form is the schema's `rules.waiver_id` (core/schemas/gate-adjudication-verdict.json):
# the waiving entry's header line verbatim after its leading `## ` (or `### `, which this parser
# also reads as an entry), joined by exact string equality after trailing whitespace is stripped
# from both sides. Every arm below that reads the id uses that spelling and nothing looser.
#   - The row's waiver must RESOLVE: an id naming no entry in this file fails with its own
#     message, and so does one naming an entry that is neither OVERRIDDEN nor SUPPRESSED, and
#     a FAIL_WAIVED row carrying no id at all. The population is the LATEST row per (catalog,
#     check), the same row every other arm reads. An id found only in `pending-archive.md`
#     beside this file names its archive in a NOTE. An archived OVERRIDDEN waiver is acquitted
#     there: escalations.md moves terminal entries there at retro close, the latest row is always
#     the PREVIOUS gate's, and without the acquittal the first gate of every sprint after a
#     waived one would fail on an entry correctly archived. An archived SUPPRESSED waiver is
#     JUDGED, because no protocol step archives one and a hand move must buy nothing: its target
#     test as below, then supersession (a `WARN: superseded:` line, counted), then a FAIL when it
#     is not in force by sl_in_force.
#   - A SUPPRESSED waiver keeps the existing lifetime: the expiry arm treats a FAIL_WAIVED row as
#     still failing for THIS entry only when the row's waiver_id, stripped, equals this entry's
#     key, so a waiver outlives its `**Expires after:**` exactly as a suppression does. A row
#     waived by ANY other id -- whether it resolves here, in the archive, or nowhere -- is a
#     failure owned by that other waiver, and does not re-fire an expired suppression of the
#     same check; section 6c still judges that id. A plain FAIL always fires.
#     A SUPPRESSED waiver naming a check other than its own `**Suppresses:**` target fails.
#   - An OVERRIDDEN waiver does NOT expire by gate count, and no OVERRIDDEN entry may carry
#     `**Expires after:**` (that is the malformed-attempt arm below). Its bound is elsewhere:
#     gate-validation.md Check 22 names every violation per spawn, so a NEW unnamed violation is
#     a fresh FAIL that no existing OVERRIDDEN entry waives.
#   - The terminal arm stands down when Check N's latest row is FAIL_WAIVED and:
#       RESOLVED   -- the row's `waiver_id`, stripped, equals THIS entry's key. Nothing else.
#       OVERRIDDEN -- that, OR the id resolves to an OVERRIDDEN entry, OR to a SUPPRESSED entry
#                     whose target is (catalog, N) by section 6c's target test AND which is
#                     IN FORCE by sl_in_force, the one spelling --in-force lists by (an expiry in
#                     1..3, a readable authorization, within its lifetime) -- whether it sits in
#                     this file or in the archive. A suppression not in force acquits nothing,
#                     so an archived waiver is held to the same 1..3 cap as a live one. An OVERRIDDEN
#                     entry naming a check another operator waiver already owns is not closing
#                     a red check behind the operator's back (operator ruling, reversing the
#                     exact-match-only rule for OVERRIDDEN).
#     Resolution reads a table of every entry in this file AND in `pending-archive.md` beside
#     it, built BEFORE the entry loop, so an entry's waiver may sit above or below it, or be
#     archived. Every other FAIL_WAIVED row is FAIL to that arm.
# A REMOVED SUPPRESSION
# The expiry arm reads SUPPRESSED entries, so an entry deleted, or rewritten RESOLVED with its fields
# gone, leaves it nothing to read while the check stays red. The metrics row still tells: gate_run.py
# writes `"verdict":"FAIL"` with `"evidence":"verdict.json"` only after Check 26 adopted that FAIL, and
# Check 26 adopts a plain FAIL only under an in-force SUPPRESSED entry for the same (catalog, check). A
# failure nobody suppressed closes no gate and writes no row. So when the LATEST row of a (catalog, check)
# is such a FAIL, this file must hold a SUPPRESSED entry for that target; with one, the arms on that entry
# judge it (its shape, its lifetime, its supersession), and with none section 6c fails the row.
#   - Its lifetime left with the entry, so removal fails within the lifetime too, as an unresolvable
#     waiver_id does. Restoring the entry clears the FAIL only while the entry is within its lifetime: past
#     it the expiry arm fires instead, and a NEW entry on fresh authorization is owed, for a repaired check
#     too, until a gate records it not failing.
#   - An entry in the archive does not count, because --in-force never reads the archive. retro-close.sh
#     archive-escalations moves whatever entry it is given, whatever its status, so one can be there: the
#     FAIL then names the archive, and the lead moves the entry back.
#   - An entry edited IN PLACE is not seen: an expiry raised after it ran out, or an authorization moved later,
#     reads as an entry that always said so. No row records what the entry said when it covered the gate.
#   - A check the catalog no longer carries is named in a NOTE and not failed: no gate will write it a newer
#     row, and a SUPPRESSED entry naming it is itself refused, so a FAIL here could never be cleared.
#   - A FAIL row carrying any other evidence was not written by that path and proves no suppression. It
#     is not judged here. The match is the whole evidence value, never a suffix of a path.
#   - An absent or blank pending.md with no archive beside it does not exit through EXAMINED NOTHING while
#     a latest row is FAIL_WAIVED or such a FAIL: removing the LAST entry must buy nothing either.
# TWO KEYS, AND WHICH ONE JOINS. `short` (the header cut to 92 characters) remains the key of
# every MESSAGE and every `--baseline` line, unchanged, so no baseline on disk moves. The waiver
# join uses `wkey`, the FULL header stripped as above, because a 92-character prefix is not the
# spelling the producer copies and two entries sharing a prefix would be one waiver. The join is
# on BYTES after jstr() decodes the row's JSON escapes (section 2b): a producer writing `\u2014`
# for an em dash, or `\"` inside the id, yields the header's own bytes and resolves. An id holding
# a control-character escape or a lone surrogate stays undecoded, matches nothing and fails closed
# as unresolvable.
#
# SUPERSESSION: A FRESH AUTHORIZATION STANDS AN EXPIRED ONE DOWN
# The latest row is the PREVIOUS gate's, so for a check the current gate does not re-run it keeps
# naming the expired entry E forever, and a re-suppression -- the cure E's own FAIL message names --
# could never clear the re-fire. So when the expiry arm would fire on E it stands down if this
# file holds an entry S with ALL of:
#   a. S is in THIS file, not the archive: an archived entry is terminal and authorizes nothing new;
#   b. S classifies SUPPRESSED and its waiver key is not E's (an entry sharing E's key IS E);
#   c. S suppresses the same check id in the same catalog, an empty bracket reading as core on
#      both sides, as latest_verdict and section 6c read it;
#   d. S's lifetime is readable: **Expires after:** an integer in 1..3, a non-empty authorization
#      timestamp. A malformed S supersedes nothing, and its own FAIL fires in its own iteration;
#   e. S is in force by sl_in_force, the predicate --in-force lists by -- one spelling, not two;
#   f. S's authorization timestamp differs from E's. The operator TURN is the timestamp, so an
#      entry re-citing E's turn under a new header is a re-citation, not a fresh authorization.
# A stand-down is never silent: one `WARN: superseded:` line on stderr per stand-down, naming the
# check, the catalog, both entries' keys, E's elapsed and expiry and the row ts, and the summary
# line counts `superseded=<n>` after `catalog=<n>`. It is a WARN, not a NOTE, because verdict.sh
# surfaces only WARN-class lines at exit 0 and gate-transition.sh shows nothing at exit 0. The
# terminal arm's OVERRIDDEN entry stands down by the same test (a, b, c, e and f, catalog core,
# against the row's waiver W) only when W is a SUPPRESSED entry whose own target is (core, this
# check) and W is expired. Expired is not tested again there: the OVERRIDDEN acquittal above has
# already taken every such W in force by sl_in_force, so a W that reaches the twin is past its
# lifetime, outside 1..3, or has no readable lifetime, and each counts as expired. A W suppressing another check or another
# catalog stands nothing down, in force or not. It is counted in the same field; RESOLVED keeps
# exact-match only. A stood-down E does not match its `EXPIRED:<check>` baseline key, so a
# baseline holding that key reports it no longer reproduces. --in-force and --waivers are
# unchanged: E was already absent from both.
#
# It is UNCONDITIONAL, with no transition-only flag: the lead's own Check 2 run is the same
# command, so a flag scoped to gate-transition.sh would leave the manual path wrong. A refresh
# buys ONE window per operator turn, charged only by gates that record a row for the check, the
# rule the gates_since header owns. Once S is past its own lifetime, for a check some gate has
# recorded the check's latest row postdates S's authorization and decides: FAIL_WAIVED fires
# the expiry FAIL of whichever of S and E it names, a plain FAIL fires both, a non-failing row
# nothing. A gate that does not load the check writes no row, so that FAIL persists until another
# operator turn, or until a gate that loads the check records it not failing. No protocol step
# archives a SUPPRESSED entry: escalations.md's terminal-entry archival and retro's archive step
# move only RESOLVED and OVERRIDDEN.
#
# Moving E into pending-archive.md by hand -- off-protocol at any time -- does not clear Check 2:
# section 6c judges an archived SUPPRESSED waiver exactly as the expiry arm judges a live one (its
# target, then supersession, then in force). That holds when E was the LAST entry too: in the gate
# mode a pending.md left ABSENT or BLANK beside an existing pending-archive.md is read as holding no
# entry and section 6c still runs; only with no archive beside it does such a file exit 0 with
# EXAMINED NOTHING, and then only when no latest row needs an entry (A REMOVED SUPPRESSION above). An archive path that exists and is not a readable regular file is REFUSED (exit
# 2) in the gate mode, as validate-escalation-resolution.sh refuses it. No hook guards that write
# (remediators are denied edits to pending.md by ai-dlc-gate-remediation-guard.sh; the lead is not),
# and the off-protocol rule itself still has no enforcer of its own; what it no longer has is a
# payoff. S's citation is trusted here exactly as --in-force trusts it: this arm verifies none.
# validate-escalation-resolution.sh (gate-3 arm 2a) verifies the citation of a SUPPRESSED entry
# whose header names the current sprint AND of every SUPPRESSED entry this script's --waivers
# lists in force, whatever sprint its header names, in pending.md and in pending-archive.md; its
# header carries that scope. It asks --waivers for the in-force set, so a change to that mode's
# rows or its in-force predicate moves 2a's scope too. Check 26 verifies citations only for
# `adjudication: llm` checks, and the remediation guard's arm 7b verifies a SUPPRESSED citation
# only when a remediation lock is lifted.
#
# THE CLOCK: AN AUTHORIZATION MAY NOT BE DATED IN THE FUTURE
# A lifetime is counted as gates recorded AFTER the authorization timestamp that recorded a row for
# the entry's (catalog, check) -- gates whose manifest loaded the suppressed check (gates_since) -- so
# a gate type that does not load the check is not charged (a key NO gate records is charged every gate
# after the authorization, so it still expires), and an entry authorized
# at 2099-01-01 counts 0 gates at every gate until then: listed in force, a superseder of any expired
# entry, and -- as the waiver on its own check's FAIL_WAIVED row -- green at the expiry arm and at
# section 6c forever. One helper, sl_auth_future, compares the timestamp to the clock. sl_in_force
# asks it, so --in-force, --waivers, the supersession test and the terminal acquittal all refuse
# such an entry, and the gate-mode shape arm fails it by name.
#   - The clock is `--now <YYYY-MM-DDTHH:MM:SS[Z]>`, UTC, else the system clock. It is a FLAG and
#     never an environment variable, for validate-steering-budget.sh's reason (its ENV OVERRIDES
#     block): a reader inherits the environment it runs in, so an exported clock would move every
#     gate at once and silently. `--now` exists for fixtures, which must not depend on the date
#     (BL-868); no shipped caller passes it, and I107 in scripts/validate-enforcement-map.sh fails
#     the push on one that does. Every summary line names the clock and its source
#     (`now=<ts> clock=--now`, or `clock=system` with no value, so the clean line stays
#     byte-stable across runs; a FAIL the clock decided names the value).
#   - The tolerance is a HARD CONSTANT, SL_CLOCK_TOL_S at 7200 s, with no override, matching
#     CITE_AUTH_TOLERANCE_S in validate-steering-budget.sh, whose header records the corpus that
#     set it: hand-typed authorization stamps drift from the operator turn they cite, so a stamp
#     somewhat ahead of the clock is a typing error and not a future date. A bound a knob can widen
#     is no bound.
#
# USAGE
#   validate-suppression-lifetime.sh --escalations <pending.md>
#                                   [--gate-metrics <gate-metrics.jsonl>]
#                                   [--enforcement-map <enforcement-map.yaml>]
#                                   [--baseline <file>]
#                                   [--now <YYYY-MM-DDTHH:MM:SSZ>]
#   validate-suppression-lifetime.sh --in-force --escalations <pending.md>
#                                   [--gate-metrics <gate-metrics.jsonl>]
#                                   [--enforcement-map <enforcement-map.yaml>]
#                                   [--now <YYYY-MM-DDTHH:MM:SSZ>]
#   validate-suppression-lifetime.sh --waivers --escalations <pending.md>
#                                   [--gate-metrics <gate-metrics.jsonl>]
#                                   [--enforcement-map <enforcement-map.yaml>]
#                                   [--now <YYYY-MM-DDTHH:MM:SSZ>]
#
# `--waivers` answers exactly as `--in-force` does (same refusals, same exit, counts on stderr)
# and lists every entry that may stand behind a FAIL_WAIVED verdict: each OVERRIDDEN entry, and
# each SUPPRESSED entry `--in-force` would list. One row per entry, tab-separated, header LAST:
#   <status> <catalog-or-empty> <check-or-empty> <expires-or-empty> <operator-auth line> <waiver key>
# Six fields with the citation fifth, the shape of an `--in-force` row, so the gate verifies
# both through one loop. The citation is carried unverified, as there. An inline
# `**[ID]** Status:` entry is never listed by --waivers or --in-force (INLINE ENTRIES below),
# so gate-3 arm 2a's scope is unchanged by it.
#
# EXIT
#   0  no suppression is past its expiry on a still-failing check, and no terminal entry
#      closes a still-failing check, and no adopted FAIL has lost its suppression; or there is nothing in scope; or (--in-force) the
#      escalations file was read and the in-force rows, possibly none, were printed
#   1  a violation above, a malformed SUPPRESSED entry, suppression fields on an
#      entry that does not classify as SUPPRESSED, or an inline entry whose span carries
#      SUPPRESSED or a suppression field (never under --in-force). The line naming the entry behind a
#      FAIL opens with VIOLATION, a token gate_run.py reads as failing, so a REMEDY names it
#   2  bad arguments (a malformed --now among them), a system clock that cannot be read, or a
#      required input could not be read — a refusal, not a pass. An
#      escalations path that exists but is not a regular file, or could not be read, refuses
#      in both modes with `REFUSED:` on stderr and nothing on stdout
vlt_main() {
set -u

ESCALATIONS=""
GATE_METRICS=""
ENFORCEMENT_MAP=""
BASELINE=""
IN_FORCE=0
WAIVERS=0
SL_NOW_ARG=""

while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
# MODE_DISPATCH_BEGIN
    --escalations)     ESCALATIONS="${2:-}"; shift 2 ;;
    --gate-metrics)    GATE_METRICS="${2:-}"; shift 2 ;;
    --enforcement-map) ENFORCEMENT_MAP="${2:-}"; shift 2 ;;
    --baseline)        BASELINE="${2:-}"; shift 2 ;;
    --in-force)        IN_FORCE=1; shift ;;
    # The clock (header, "THE CLOCK"). A flag, never an environment variable; guarded so a missing
    # value refuses instead of looping on a `shift 2` that cannot shift.
    --now)             [ $# -ge 2 ] || { echo "FAIL: --now needs a value, YYYY-MM-DDTHH:MM:SS[Z] in UTC." >&2; exit 2; }
                       SL_NOW_ARG="$2"; shift 2 ;;
    # A query mode beside --in-force, and it takes every --in-force path: IN_FORCE is set too.
    --waivers)         IN_FORCE=1; WAIVERS=1; shift ;;
    -h|--help)
      sed -n '1,/^vlt_main() {$/p' "${BASH_SOURCE[0]}" | sed '$d' | sed 's/^# \{0,1\}//'
      exit 0 ;;
# MODE_DISPATCH_END
    *)
      echo "FAIL: unknown argument '$1'" >&2
      echo "      usage: validate-suppression-lifetime.sh --escalations <pending.md>" >&2
      exit 2 ;;
  esac; [ "$#" -lt "$_args_left" ] || { echo "FAIL: $1 needs a value" >&2; exit 2; }
done

if [ -z "$ESCALATIONS" ]; then
  echo "FAIL: --escalations <pending.md> is required." >&2
  exit 2
fi

# ---- 0. The clock (header, "THE CLOCK") ---------------------------------------
# One awk: the clock as an epoch -- from --now, or from awk's own srand(), which returns the time of
# day it seeded with -- printed back as UTC `now` and `now + SL_CLOCK_TOL_S`. No `date`: the fixture
# sandbox puts only declared tools on PATH, and awk is already one. The arithmetic is the proleptic
# Gregorian day count, and a --now that does not round-trip through it (a 13th month, a 31 April) is
# refused. Exit 3 is a malformed --now, 4 a system clock that reads before 2001: both refuse.
SL_CLOCK_TOL_S=7200
if [ -n "$SL_NOW_ARG" ]; then SL_CLOCK_SRC="--now"; else SL_CLOCK_SRC="system"; fi
SL_CLOCK="$(N="$SL_NOW_ARG" TOL="$SL_CLOCK_TOL_S" awk '
  function dfc(y, m, d,   era, yoe, doy, doe) {
    y -= (m <= 2); era = int(y / 400); yoe = y - era * 400
    doy = int((153 * (m > 2 ? m - 3 : m + 9) + 2) / 5) + d - 1
    doe = yoe * 365 + int(yoe / 4) - int(yoe / 100) + doy
    return era * 146097 + doe - 719468
  }
  function iso(e,   z, s, era, doe, yoe, y, doy, mp, d, m) {
    z = int(e / 86400); s = e - z * 86400; z += 719468
    era = int(z / 146097); doe = z - era * 146097
    yoe = int((doe - int(doe / 1460) + int(doe / 36524) - int(doe / 146096)) / 365)
    y = yoe + era * 400; doy = doe - (365 * yoe + int(yoe / 4) - int(yoe / 100))
    mp = int((5 * doy + 2) / 153); d = doy - int((153 * mp + 2) / 5) + 1
    m = (mp < 10) ? mp + 3 : mp - 9; y += (m <= 2)
    return sprintf("%04d-%02d-%02dT%02d:%02d:%02d", y, m, d, int(s / 3600), int((s % 3600) / 60), s % 60)
  }
  BEGIN {
    n = ENVIRON["N"]
    if (n != "") {
      if (n !~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z?$/) exit 3
      e = dfc(substr(n, 1, 4) + 0, substr(n, 6, 2) + 0, substr(n, 9, 2) + 0) * 86400 \
          + substr(n, 12, 2) * 3600 + substr(n, 15, 2) * 60 + substr(n, 18, 2)
      if (iso(e) != substr(n, 1, 19)) exit 3
    } else {
      srand(); e = srand()
      if (e < 1000000000) exit 4
    }
    print iso(e) " " iso(e + ENVIRON["TOL"])
  }')"
case $? in
  0) ;;
  3) echo "FAIL: --now '$SL_NOW_ARG' is not a UTC timestamp YYYY-MM-DDTHH:MM:SS[Z] naming a real instant." >&2; exit 2 ;;
  *) echo "REFUSED: the system clock could not be read; pass --now <YYYY-MM-DDTHH:MM:SSZ>. Nothing was examined." >&2; exit 2 ;;
esac
SL_NOW="${SL_CLOCK%% *}Z"
SL_CLOCK_LIMIT="${SL_CLOCK##* }"
SL_CLOCK_LIMIT_N="${SL_CLOCK_LIMIT//[!0-9]/}"
# The summary token. A --now clock is printed with its value; the system clock is named and its value
# is NOT printed, because the clean OK line is compared byte-for-byte across runs and layouts
# (validator-path-resolution, the identity arm) and a wall-clock reading would make it differ every
# second. A FAIL that the clock decided names the value it judged against.
SL_CLOCK_SHOW="clock=system"
[ "$SL_CLOCK_SRC" = "--now" ] && SL_CLOCK_SHOW="now=$SL_NOW clock=--now"

# --- AI_DLC_ROOT ------------------------------------------------------------
# Resolve the project root by walking UP for a marker, never by a fixed number of
# `..` hops. This script runs from three layouts:
#   <root>/core/scripts/X      distribution
#   <root>/scripts/ai-dlc/X    consumer, v0.126.0+
#   <root>/scripts/X           consumer, pre-v0.126.0
# and no fixed hop count fits all three. Inline on purpose, in every script that
# needs it: a shared lib cannot fix this, because locating the lib is the same
# unsolved problem. core/fixtures/validator-path-resolution asserts both layouts.
ai_dlc_resolve_root() {
  local d="$1"
  while [ -n "$d" ] && [ "$d" != "/" ] && [ "$d" != "." ]; do
    if [ -e "$d/.git" ] || [ -d "$d/.claude" ] || [ -d "$d/core/skills/ai-dlc" ]; then
      printf '%s\n' "$d"; return 0
    fi
    d="$(dirname "$d")"
  done
  return 1
}
AI_DLC_SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AI_DLC_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$AI_DLC_SELF_DIR" || true)"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
[ -n "$AI_DLC_ROOT" ] || {
  echo "ERROR: cannot resolve the project root from ${AI_DLC_SELF_DIR} (no .git or" >&2
  echo "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root." >&2
  exit 2
}
# --- end AI_DLC_ROOT --------------------------------------------------------

# A path that EXISTS but is not a regular file is not the absent state, in either mode: a
# directory, a fifo or a dangling symlink fails `-f` and would take the no-file branch
# below, which reads as a pass at the gate and as an empty in-force list to its callers.
# `-L` beside `-e` because a dangling symlink fails `-e`. Stderr only, so `--in-force`
# stdout stays empty.
if { [ -e "$ESCALATIONS" ] || [ -L "$ESCALATIONS" ]; } && [ ! -f "$ESCALATIONS" ]; then
  echo "REFUSED: escalations path $ESCALATIONS exists but is not a regular file; nothing was examined." >&2
  exit 2
fi
# THE SIBLING ARCHIVE IS RESOLVED HERE, ABOVE THE ABSENT- AND EMPTY-FILE EXITS, in the gate mode only.
# Section 6c judges an archived SUPPRESSED waiver (header, "THE WAIVED VERDICT"), so an expired entry
# moved out of pending.md as its LAST entry, leaving the file absent or blank, must not exit through
# `EXAMINED NOTHING` before the archive is read. validate-escalation-resolution.sh resolves its archive
# at the same point for the same reason, and refuses one that exists and is not a readable regular file
# exactly as here: a skipped read reads as clean. The query modes never judge the archive (they exit at
# 6b), so they keep both early exits and never refuse on it.
ARCHIVE="$(dirname "$ESCALATIONS")/pending-archive.md"
SL_ARCH_GATE=0
if [ "$IN_FORCE" -ne 1 ]; then
  if { [ -e "$ARCHIVE" ] || [ -L "$ARCHIVE" ]; } && { [ ! -f "$ARCHIVE" ] || [ ! -r "$ARCHIVE" ]; }; then
    echo "REFUSED: escalation archive $ARCHIVE exists but is not a readable regular file; nothing was examined." >&2
    exit 2
  fi
  [ -f "$ARCHIVE" ] && SL_ARCH_GATE=1
fi
# SITED ABOVE THE EARLY EXITS: a suppression removed as the LAST entry leaves the file absent or
# blank, and only the metrics still say it was there (header, "A REMOVED SUPPRESSION").

# ---- 2. Locate gate-metrics (optional; the shape arm runs without it) -------
# Every candidate is anchored on the RESOLVED ROOT and none on the process cwd. A
# cwd-relative candidate ahead of the root one counted a suppression's lifetime against
# whichever project the caller was STANDING IN: the reference consumer's pre-push runs the
# fixture suite from its own root, where a real 348-line timeline exists, so the seeded
# 2-gate file under AI_DLC_PROJECT_ROOT was ignored, the seeded entry read expired, and
# gate-remediation-deny failed 18 assertions there while passing from a root carrying no
# metrics file. Same shape as validate-snapshot-conservation.sh's loop.
if [ -z "$GATE_METRICS" ]; then
  for cand in \
      "$AI_DLC_ROOT/_bmad-output/implementation-artifacts/gate-metrics.jsonl" \
      "$AI_DLC_ROOT/docs/_bmad-output/implementation-artifacts/gate-metrics.jsonl" \
      "$AI_DLC_ROOT/_bmad-output/gate-metrics.jsonl"; do
    [ -f "$cand" ] && { GATE_METRICS="$cand"; break; }
  done
fi

# ---- 2b. Reading a metrics row ---------------------------------------------
# BOTH JSON SPACINGS, BECAUSE THE REAL FILE CARRIES BOTH. Measured on the reference
# consumer's gate-metrics.jsonl: 337 of 723 rows are written `"check":"1"` and 386 are
# written `"check": "1"`. The emitter is a lead writing a line per check per gate, and the
# two spellings track which session wrote them. A per-field regex anchored to one spacing
# reads 47% of the corpus and reports clean over the rest — the fail-open direction, and
# the same grammar-variance class that made an earlier check report "no routing record"
# against a live snapshot. Every field is read through jstr(), which tolerates whitespace
# on both sides of the colon; no offset arithmetic on RSTART, because the prefix length
# is exactly what varies.
#
# jstr() DECODES the value's JSON escapes, because the producer writes JSON: gate_run.py's json.dumps
# keeps ensure_ascii, so an em dash in a waiver id is on disk as `\u2014`. `\"` `\\` `\/` become their
# character and `\uXXXX` (a surrogate pair joined) becomes its UTF-8 bytes. A control character
# (below U+0020, `\n` `\t` and the rest) and a lone surrogate stay as their escape text: no `## `
# header can hold either, and the reader's own records are tab- and newline-delimited, so such an id
# names no entry and fails closed with the unresolvable-waiver FAIL, which prints it. Every awk that
# loads JSTR_AWK runs under LC_ALL=C, where `%c` of 0..255 is that one byte in every awk. The two
# awk joins on the waiver key (sl_lookup, sl_superseder) run under LC_ALL=C too: in a UTF-8 locale
# macOS awk compares strings by collation, which reads an em dash and U+2500 as EQUAL.
JSTR_AWK='
  function jhex(h,   i, n) {
    n = 0
    for (i = 1; i <= 4; i++) n = n * 16 + index("0123456789abcdef", tolower(substr(h, i, 1))) - 1
    return n
  }
  function jutf8(n) {
    if (n < 128) return sprintf("%c", n)
    if (n < 2048) return sprintf("%c%c", 192 + int(n / 64), 128 + n % 64)
    if (n < 65536) return sprintf("%c%c%c", 224 + int(n / 4096), 128 + int(n / 64) % 64, 128 + n % 64)
    return sprintf("%c%c%c%c", 240 + int(n / 262144), 128 + int(n / 4096) % 64, 128 + int(n / 64) % 64, 128 + n % 64)
  }
  function junesc(s,   o, i, n, c, e, h, lo) {
    o = ""; n = length(s); i = 1
    while (i <= n) {
      c = substr(s, i, 1)
      if (c != "\\" || i == n) { o = o c; i++; continue }
      e = substr(s, i + 1, 1)
      if (e == "\"" || e == "\\" || e == "/") { o = o e; i += 2; continue }
      h = substr(s, i + 2, 4)
      if (e != "u" || h !~ /^[0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f][0-9A-Fa-f]$/) { o = o c e; i += 2; continue }
      c = jhex(h)
      if (c >= 55296 && c < 56320 && substr(s, i + 6, 2) == "\\u" && substr(s, i + 8, 4) ~ /^[dD][c-fC-F][0-9A-Fa-f][0-9A-Fa-f]$/) {
        lo = jhex(substr(s, i + 8, 4))
        o = o jutf8(65536 + (c - 55296) * 1024 + (lo - 56320)); i += 12; continue
      }
      if (c < 32 || (c >= 55296 && c < 57344)) { o = o substr(s, i, 6); i += 6; continue }
      o = o jutf8(c); i += 6
    }
    return o
  }
  function jstr(line, key,   re, s) {
    re = "\"" key "\"[[:space:]]*:[[:space:]]*\"([^\"\\\\]|\\\\.)*\""
    if (!match(line, re)) return ""
    s = substr(line, RSTART, RLENGTH)
    sub(/^"[^"]*"[[:space:]]*:[[:space:]]*"/, "", s)
    sub(/"$/, "", s)
    return junesc(s)
  }
'

# waived_latest -> one line per (catalog, check) whose LATEST row is FAIL_WAIVED, or a FAIL Check 26
# adopted under a suppression (evidence exactly `verdict.json`; header, "A REMOVED SUPPRESSION"):
#   <catalog>\t<check>\t<ts>\t<verdict>\t<waiver_id>
# The waiver_id is LAST because it can be empty. The population of section 6c. Latest-per-key by the rule latest_verdict
# applies, so the two can never disagree about which row a check's verdict is.
waived_latest() {
  [ -n "$GATE_METRICS" ] && [ -f "$GATE_METRICS" ] || return 0
  LC_ALL=C awk "$JSTR_AWK"'
    {
      c = jstr($0, "check"); if (c == "") next
      g = jstr($0, "catalog"); if (g == "") g = "core"
      k = g "\t" c
      t = jstr($0, "ts")
      if (!(k in bt) || t >= bt[k]) { bt[k] = t; bv[k] = jstr($0, "verdict"); bw[k] = jstr($0, "waiver_id"); be[k] = jstr($0, "evidence") }
    }
    END { for (k in bt) if (bv[k] == "FAIL_WAIVED" || (bv[k] == "FAIL" && be[k] == "verdict.json")) print k "\t" bt[k] "\t" bv[k] "\t" bw[k] }
  ' "$GATE_METRICS" | sort
}

# The gate mode's section 6c rows, read here because the two early exits below ask whether there are any.
# The query modes never judge them.
WAIVED_ROWS=""
[ "$IN_FORCE" -eq 1 ] || WAIVED_ROWS="$(waived_latest)"
SL_JUDGE_EMPTY=0; SL_EMPTY_WHY=""
[ -n "$WAIVED_ROWS" ] && { SL_JUDGE_EMPTY=1; SL_EMPTY_WHY="$GATE_METRICS records a check let through under an entry; that is still judged"; }
[ "$SL_ARCH_GATE" -eq 1 ] && { SL_JUDGE_EMPTY=1; SL_EMPTY_WHY="the archive $ARCHIVE exists; its FAIL_WAIVED waivers are still judged"; }
# No escalations file is a legitimate clean state — nothing to adjudicate — unless the gate mode found
# an archive beside it or a latest row that needs an entry, in which case pending.md is read as /dev/null and section 6c still runs.
SL_MAIN="$ESCALATIONS"
if [ ! -f "$ESCALATIONS" ]; then
  if [ "$IN_FORCE" -eq 1 ]; then
    echo "IN-FORCE: entries_scanned=0 suppressed=0 in_force=0 -- no escalations file ($ESCALATIONS)." >&2
    exit 0
  fi
  if [ "$SL_JUDGE_EMPTY" -ne 1 ]; then
    echo "OK: EXAMINED NOTHING — entries_scanned=0 suppressed=0 terminal_naming_check=0 malformed_attempt=0 -- no escalations file ($ESCALATIONS)."
    exit 0
  fi
  echo "NOTE: no escalations file ($ESCALATIONS), but $SL_EMPTY_WHY." >&2
  SL_MAIN=/dev/null
fi
# A file holding no non-whitespace byte is the absent state and says so -- in the gate mode
# only. `--in-force` keeps answering exactly as it does for an empty list: rows on stdout
# (none), the `IN-FORCE:` counts on stderr, exit 0. Printing an OK line there would put a
# non-row on the stream its callers parse as rows. Keyed on the BYTES, not on
# `entries_scanned=0`: a populated file whose entries this parser cannot read is a grammar
# failure, not an empty corpus. `grep` exits 1 only when it read the file and matched nothing.
# Status 2 REFUSES in BOTH modes (stderr, exit 2, stdout empty): an unreadable file is not
# an empty corpus at the gate and not an empty in-force list to a caller, and every later
# read of it would fail and be swallowed. Unreadable is the mode bit AND the status
# together, so a caller that CAN read a mode-000 file is not refused on the bit alone.
#
# BESIDE AN ARCHIVE, or with a latest row that needs an entry, the gate mode does not exit here: a blank
# pending.md is read as holding no entry and section 6c runs, as it does for an absent one above.
( grep -q '[^[:space:]]' "$SL_MAIN" ) 2>/dev/null
SL_BLANK_RC=$?
if [ "$IN_FORCE" -ne 1 ] && [ "$SL_BLANK_RC" -eq 1 ]; then
  if [ "$SL_JUDGE_EMPTY" -ne 1 ]; then
    echo "OK: EXAMINED NOTHING — entries_scanned=0 suppressed=0 terminal_naming_check=0 malformed_attempt=0 -- escalations file present but empty ($ESCALATIONS)."
    exit 0
  fi
  [ "$SL_MAIN" = /dev/null ] || echo "NOTE: escalations file present but empty ($ESCALATIONS), but $SL_EMPTY_WHY." >&2
fi
if [ "$SL_BLANK_RC" -gt 1 ]; then
  if [ ! -r "$ESCALATIONS" ]; then
    echo "REFUSED: escalations file $ESCALATIONS could not be read; nothing was examined." >&2
  else
    echo "REFUSED: reading escalations file $ESCALATIONS failed (grep exited $SL_BLANK_RC); nothing was examined." >&2
  fi
  exit 2
fi

# ---- 1. Locate the catalog -------------------------------------------------
if [ -z "$ENFORCEMENT_MAP" ]; then
  for cand in \
      "$AI_DLC_ROOT/core/skills/ai-dlc/enforcement-map.yaml" \
      "$AI_DLC_ROOT/.claude/skills/ai-dlc/enforcement-map.yaml" \
      "$AI_DLC_SELF_DIR/../skills/ai-dlc/enforcement-map.yaml"; do
    [ -f "$cand" ] && { ENFORCEMENT_MAP="$cand"; break; }
  done
fi
if [ -z "$ENFORCEMENT_MAP" ] || [ ! -f "$ENFORCEMENT_MAP" ]; then
  echo "FAIL: enforcement-map.yaml not found. Check ids are JOINED to the catalog, not" >&2
  echo "      matched by regex; without it this script would act on prose tokens that are" >&2
  echo "      not checks. Refusing rather than guessing." >&2
  # Name the root and the candidates. A refusal that does not say WHERE it looked
  # cannot be acted on, and a resolved root that never reaches the output is a root
  # nothing can prove was consulted.
  echo "      Resolved project root: $AI_DLC_ROOT" >&2
  echo "      Looked for:" >&2
  echo "        $AI_DLC_ROOT/core/skills/ai-dlc/enforcement-map.yaml" >&2
  echo "        $AI_DLC_ROOT/.claude/skills/ai-dlc/enforcement-map.yaml" >&2
  echo "        $AI_DLC_SELF_DIR/../skills/ai-dlc/enforcement-map.yaml" >&2
  exit 2
fi

CATALOG="$(sed -n 's/^  - id: *"\{0,1\}\([^"#]*\)"\{0,1\} *$/\1/p' "$ENFORCEMENT_MAP" \
           | sed 's/[[:space:]]*$//' | grep . || true)"
CATALOG_N="$(grep -c . <<<"$CATALOG" || true)"
if [ "$CATALOG_N" -lt 2 ]; then
  echo "FAIL: derived only $CATALOG_N check ids from $ENFORCEMENT_MAP." >&2
  echo "      That is a parse failure, not a small catalog. Refusing to validate against" >&2
  echo "      a catalog this script did not read." >&2
  exit 2
fi

# ---- 3. Extract one record per entry ---------------------------------------
# Grammar-independent by construction. The reference consumer writes entry headers as
# `## [<title>] [<author>] - <ts> — <summary>`, NOT the `## S<N>-` form an earlier reading
# of this corpus recorded: a `^## S[0-9]+-` anchor matches 6 of ~22 real entries and fails
# OPEN on the rest. So entries are flushed on ANY level-2/3 heading and every field is
# matched ANYWHERE in the entry body, never at line start.
#
# THE STATUS RULE IS THE ONE IN validate-escalation-status-vocabulary.sh's section 3, AND
# THE POINT OF THE POINTER IS THE RULE, NOT THE LINE RANGE. Both readers resolve an entry
# to the LAST CANONICAL `**Status:**` if it has one and the LAST ANYWHERE otherwise; that
# script's comment carries the four properties and the corpus measurement. This one used to
# say "same idiom" while both took the FIRST occurrence, and first-wins is wrong HERE for a
# consequence that script does not have: an appended `**Status:** SUPPRESSED` resolved to
# the entry's FILING token, and that value is the join Check 2 and Check 26 use to decide
# whether a suppression is in force. A suppression authorised by an appended line was read
# as never having been authorised at all. The INLINE rule is that script's too: a line opening
# `**[ID]** Status: <TOKEN>` is an entry of its own, last line per ID wins (INLINE ENTRIES
# below), and the `##` entry it sits in keeps its own `**Status:**` as before.
#
# Fields are emitted in an order no field name prefixes another's value, and each is
# delimited, so a `Suppresses:` cannot cross-match `Suppresses-something:`.
#
# The ninth field is the WAIVER KEY (rules.waiver_id): the header without its `## `/`### `
# marker, trailing whitespace stripped. The tenth is the SOURCE, `P` for this file and `A` for
# the archive beside it. One program parses both files, so a key and a status mean the same
# thing wherever the entry lives. The eleventh is an INLINE entry's line number and the twelfth
# its malformed reasons; both are empty on a `##`/`###` entry.
#
# INLINE ENTRIES, ported from validate-escalation-status-vocabulary.sh's INLINE paragraph with
# the opener regex byte-identical: a line OPENING `**[ID]** Status: <TOKEN>` is an entry of its
# own, whatever `## ` span it sits in. Its status is TOKEN (the word right after `Status:`,
# `(none)` when there is none), and the LAST line carrying that ID wins. Its span closes at a
# blank line, a `#{2,3} ` header or the next inline line. A field inside the span belongs to the
# inline entry, not to the enclosing `##` record: a `Check <N>` named there is the inline
# entry's, so an inline RESOLVED or OVERRIDDEN reaches the terminal arm below. The one exception
# is a `**Status:**` line, which stays with the enclosing `##` record exactly as that validator
# reads it. An inline entry is PARSED and never LISTED: its waiver key is empty, so it resolves
# no waiver, supersedes nothing, and emits no --waivers and no --in-force row. A SUPPRESSED
# token, `**Suppresses:**` or `**Expires after:**` anywhere in its spans FAILs as malformed: a
# suppression is a `##` entry, and only a `##` entry carries the key a waiver joins on.
US="$(printf '\037')"
SL_REC_AWK='
  function flush(   k) {
    if (header == "") return
    k = header
    if (!sub(/^### /, "", k)) sub(/^## /, "", k)
    sub(/[[:space:]]+$/, "", k)
    # A timed decision stands in for an absent quote: its time is resolved after the parse, from `@<id>`.
    if (authline == "" && timed != "") { authts = "@" timed; authline = "Timed decision: " timed }
    printf "%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037\037\n", header, status, supp, expires, authts, named, suppcat, authline, k, src
  }
  # An inline span line: a check it names is the inline entry one, and a suppression field in it
  # is recorded as a malformed reason, never as a field of the enclosing entry.
  function ifield(line, id,   s, tok, r) {
    r = ""
    if (line ~ /\*\*Suppresses:\*\*/) r = r " **Suppresses:**"
    if (line ~ /\*\*Expires after:\*\*/) r = r " **Expires after:**"
    if (r != "" && index(imal[id], r) == 0) imal[id] = imal[id] r
    s = line
    while (match(s,/[Cc]heck[[:space:]]+(H?[0-9]+[a-z]?|GM[0-9]+)/)) {
      tok=substr(s,RSTART,RLENGTH)
      sub(/^[Cc]heck[[:space:]]+/,"",tok)
      if (index("," inamed[id] ",", "," tok ",") == 0) inamed[id] = (inamed[id]=="" ? tok : inamed[id] "," tok)
      s=substr(s,RSTART+RLENGTH)
    }
  }
  icur != "" && (/^[[:space:]]*$/ || /^#{2,3} / || /^\*\*\[[^]]*\]\*\*[[:space:]]+[Ss]tatus:/) { icur = "" }
  /^#{2,3} / { flush(); header=$0; status=""; supp=""; expires=""; authts=""; named=""; suppcat=""; authline=""; timed=""; canon=0; next }
  /^\*\*\[[^]]*\]\*\*[[:space:]]+[Ss]tatus:/ {
    iid = $0; sub(/^\*\*\[/, "", iid); sub(/\]\*\*.*$/, "", iid)
    s = $0; sub(/^\*\*\[[^]]*\]\*\*[[:space:]]+[Ss]tatus:[[:space:]]*/, "", s)
    itok = "(none)"
    if (match(s, /^[`*]*[A-Za-z_]+/)) { itok = substr(s, RSTART, RLENGTH); gsub(/[`*]/, "", itok) }
    if (!(iid in istat)) iord[++ni] = iid
    istat[iid] = itok; iline[iid] = NR; icur = iid
    # LAST LINE PER ID WINS for its fields too: a new line for the ID drops what earlier spans named.
    inamed[iid] = ""; imal[iid] = ""
    if (itok == "SUPPRESSED" && index(imal[iid], " SUPPRESSED") == 0) imal[iid] = imal[iid] " SUPPRESSED"
    ifield($0, iid)
    next
  }
  icur != "" { ifield($0, icur); if ($0 !~ /\*\*[Ss]tatus:\*\*/) next }
  /\*\*[Ss]tatus:\*\*/ {
    # A prose mention cannot displace a field, in either direction.
    if (canon && $0 !~ /^\*\*[Ss]tatus:\*\*/) next
    s=$0; sub(/^.*\*\*[Ss]tatus:\*\*[[:space:]]*/,"",s)
    if (match(s,/[A-Z_]+/)) {
      status=substr(s,RSTART,RLENGTH)
      if ($0 ~ /^\*\*[Ss]tatus:\*\*/) canon=1
    }
    next
  }
  /\*\*Suppresses:\*\*/ {
    if (supp == "") {
      s=$0; sub(/^.*\*\*Suppresses:\*\*[[:space:]]*/,"",s)
      gsub(/`/,"",s)
      # optional [catalog] prefix, kept as its own field for the in-force join, then the id
      # up to the em/en dash or hyphen separator
      if (match(s,/^\[[^]]*\]/)) suppcat=substr(s,RSTART+1,RLENGTH-2)
      sub(/^\[[^]]*\][[:space:]]*/,"",s)
      sub(/[[:space:]]*(—|–|-)[[:space:]].*$/,"",s)
      gsub(/^[[:space:]]+|[[:space:]]+$/,"",s)
      supp=s
    }
    next
  }
  /\*\*Expires after:\*\*/ {
    if (expires == "") {
      s=$0; sub(/^.*\*\*Expires after:\*\*[[:space:]]*/,"",s)
      if (match(s,/[0-9]+/)) expires=substr(s,RSTART,RLENGTH)
    }
    next
  }
  /^\*\*Timed decision:\*\*/ {
    if (timed == "" && match($0, /DP-[0-9]+-[0-9]+/)) timed = substr($0, RSTART, RLENGTH)
    next
  }
  /\*\*Operator authorization:\*\*/ {
    if (authts == "") {
      s=$0; sub(/^.*\*\*Operator authorization:\*\*[[:space:]]*/,"",s)
      # The line is carried VERBATIM as its own field, and no quote is extracted here. The
      # quoted-segment parser a verifying caller needs is held to exactly three copies by an
      # invariant whose site list is DERIVED, so this file forwards the line unparsed rather
      # than becoming a fourth.
      if (authline == "") authline=s
      if (match(s,/[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}/))
        authts=substr(s,RSTART,RLENGTH)
    }
    next
  }
  {
    s=$0
    while (match(s,/[Cc]heck[[:space:]]+(H?[0-9]+[a-z]?|GM[0-9]+)/)) {
      tok=substr(s,RSTART,RLENGTH)
      sub(/^[Cc]heck[[:space:]]+/,"",tok)
      if (index("," named ",", "," tok ",") == 0) named = (named=="" ? tok : named "," tok)
      s=substr(s,RSTART+RLENGTH)
    }
  }
  END {
    flush()
    for (i = 1; i <= ni; i++) {
      iid = iord[i]
      printf "**[%s]**\037%s\037\037\037\037%s\037\037\037\037%s\037%d\037%s\n", iid, istat[iid], inamed[iid], src, iline[iid], imal[iid]
    }
  }
'
RECORDS="$(awk -v src=P "$SL_REC_AWK" "$SL_MAIN")"

ENTRIES_N="$(grep -c . <<<"$RECORDS")"
[ -n "$RECORDS" ] || ENTRIES_N=0

# THE PRE-PASS TABLE: every entry of this file, then every entry of the archive beside it, in
# the record layout above. Built BEFORE the entry loop, so a waiver is resolved against the whole
# corpus and never against the entries read so far. Section 6c and the terminal arm read it; a
# lookup takes the FIRST row whose key matches, so this file wins over the archive. Its rows
# feed no counter and no stdout row; they are only ever looked up. $ARCHIVE is resolved above the
# absent- and empty-file exits.
SL_TABLE="$RECORDS"
if [ -f "$ARCHIVE" ]; then
  SL_TABLE="${SL_TABLE}
$(awk -v src=A "$SL_REC_AWK" "$ARCHIVE")"
fi

# THE TIME OF A TIMED DECISION is its own entry's `**Proceeds at:**`, wherever that entry lives; the
# lifetime counts from it. An id no entry dates leaves the field empty, and the shape arm refuses it.
# Whether the decision was shown and let pass is timed-decision.sh's answer, asked by the callers that
# verify a citation.
case "$SL_TABLE" in *"$US@DP-"*)
  SL_DP="$(awk '
    function out() { if (id != "" && at != "" && !(id in seen)) { seen[id] = 1; print id " " at } }
    /^#{2,3} / { out(); id = ""; at = ""; next }
    /^\*\*Veto window:\*\*/ { if (match($0, /DP-[0-9]+-[0-9]+/)) id = substr($0, RSTART, RLENGTH); next }
    /^\*\*Proceeds at:\*\*/ { if (match($0, /[0-9]{4}-[0-9]{2}-[0-9]{2}[T ][0-9]{2}:[0-9]{2}/)) { at = substr($0, RSTART, RLENGTH) ":00"; sub(/ /, "T", at) } }
    END { out() }' "$SL_MAIN" $([ ! -f "$ARCHIVE" ] || printf '%s' "$ARCHIVE"))"
  while IFS=' ' read -r sl_id sl_at; do
    [ -n "$sl_id" ] || continue
    RECORDS="${RECORDS//"$US@$sl_id$US"/$US$sl_at$US}"; SL_TABLE="${SL_TABLE//"$US@$sl_id$US"/$US$sl_at$US}"
  done <<<"$SL_DP"
  while :; do
    case "$SL_TABLE" in *"$US@DP-"*) ;; *) break ;; esac
    sl_id="${SL_TABLE#*"$US@DP-"}"; sl_id="DP-${sl_id%%"$US"*}"
    RECORDS="${RECORDS//"$US@$sl_id$US"/$US$US}"; SL_TABLE="${SL_TABLE//"$US@$sl_id$US"/$US$US}"
  done ;;
esac

# ---- 4. Gate timeline from the metrics -------------------------------------
# Distinct gate events, ascending. One gate emits many per-check rows sharing a `ts`.
GATE_TS=""
if [ -n "$GATE_METRICS" ] && [ -f "$GATE_METRICS" ]; then
  GATE_TS="$(LC_ALL=C awk "$JSTR_AWK"'
    { t = jstr($0, "ts"); if (t != "") print t }
  ' "$GATE_METRICS" | sort -u)"
fi
GATES_N="$(grep -c . <<<"${GATE_TS:-}" || true)"
[ -n "$GATE_TS" ] || GATES_N=0

# latest_verdict <check-id> [catalog] -> "<verdict>\t<ts>" at the most recent gate that recorded it
#
# THE ROW'S `ts` TRAVELS WITH ITS VERDICT, because the verdict is the PREVIOUS gate's. This file is
# written only by Check 12, which runs after Check 2 invokes this script, so the newest row is never
# the current gate's. A fix landing between two gates is invisible here, and the four candidate
# repairs were each measured and refuted upstream (BL-195). What this can do is make a stale
# FAIL LEGIBLE: the expiry message names the `ts` of the row it read and says whose record it is.
#
# THE JOIN IS (catalog, check), NEVER check ALONE. The record schema names `catalog` for
# exactly this reason -- gate-validation.md:964 says it "is what makes a consumer's `check`
# numbers un-conflatable with this catalog's" and "never attribute across catalogs by
# number". Keying on the id alone answers a `[core]` suppression from whichever catalog
# happened to write the newest row.
#
# Measured on the reference consumer, 1828 rows across five metrics files: 34 check ids
# carry rows under two or more catalogs against 37 that carry one, and 11 of the ids in
# THIS catalog are among them (`2a 3a 3b 5 17 18 21 24 27 30 34`). Driving the pre-fix
# reader, `latest_verdict 18` answered PASS out of an `extension:gate-validation-push` row
# while the core verdict for 18 was a different value; control, a single-catalog id,
# answered from `core`. Both directions of the consequence are live: an extension FAIL
# fabricates a violation against a core check, and an extension PASS ACQUITS a core check
# that is still failing -- the fail-open direction, and the one a lifetime arm must not have.
#
# Today no suppression on that consumer names a colliding id (0, against a control of 6
# entries naming check 16), so the consequence is LATENT and the mechanism is not. The
# sibling that consumes these rows already joins this way -- validate-gate-adjudication.sh
# keys `in_force` on `(catalog, check_id)` and its header records the same defect measured
# and closed there: "a bare `16` covered an extension check `16` in a catalog the entry
# never named." Two readers of one corpus disagreeing on the join key is the defect.
#
# AN ENTRY WITH NO `[catalog]` BRACKET RESOLVES AS `core`, matching that sibling's `cat or
# "core"`. The bracket is mandatory per escalations.md but the shape arm requires only the
# id, so an author error that drops it must not buy WIDER coverage than writing it
# correctly would: a bare id can only ever have named a check in this catalog, because
# that is the only catalog whose ids this script resolves.
#
# THE THIRD FIELD IS THE ROW'S `waiver_id`, empty on every row that is not FAIL_WAIVED. It
# travels with the verdict for the ts's reason: the terminal arm's stand-down and the waiver
# arm both key on the waiver of the SAME row whose verdict they read. Callers split on the
# first and last tab, so the ts is the middle field.
latest_verdict() {
  local id="$1"
  local cat="${2:-}"
  [ -n "$cat" ] || cat="core"
  [ -n "$GATE_METRICS" ] && [ -f "$GATE_METRICS" ] || { printf '%s\n' ""; return 0; }
  LC_ALL=C awk -v want="$id" -v wantcat="$cat" "$JSTR_AWK"'
    {
      c = jstr($0, "check")
      if (c != want) next
      g = jstr($0, "catalog")
      if (g == "") g = "core"
      if (g != wantcat) next
      t = jstr($0, "ts")
      v = jstr($0, "verdict")
      w = jstr($0, "waiver_id")
      if (t >= bestt) { bestt = t; bestv = v; bestw = w }
    }
    END { print bestv "\t" bestt "\t" bestw }
  ' "$GATE_METRICS"
}

# sl_lookup <waiver-id> -> 0 and LK_STATUS LK_SUPPCAT LK_SUPP LK_SRC (P or A) LK_EXPIRES LK_AUTHTS
# set from the FIRST pre-pass table row whose key equals the id; 1, all six empty, when none does.
# The id must already be stripped. An empty id resolves to nothing, never to a blank table line.
# Through ENVIRON, never `-v`, which strips a level of backslash escaping from a free-text header.
# LK_EXPIRES and LK_AUTHTS carry the lifetime, so a SUPPRESSED waiver the terminal arm resolves
# through is judged by sl_in_force exactly as --in-force judges a live one.
LK_STATUS=""; LK_SUPPCAT=""; LK_SUPP=""; LK_SRC=""; LK_EXPIRES=""; LK_AUTHTS=""
sl_lookup() {
  local r
  LK_STATUS=""; LK_SUPPCAT=""; LK_SUPP=""; LK_SRC=""; LK_EXPIRES=""; LK_AUTHTS=""
  [ -n "$1" ] || return 1
  r="$(K="$1" LC_ALL=C awk -F "$US" '$9 != "" && $9 == ENVIRON["K"] { print $2 FS $7 FS $3 FS $10 FS $4 FS $5; exit }' <<<"$SL_TABLE")"
  [ -n "$r" ] || return 1
  IFS="$US" read -r LK_STATUS LK_SUPPCAT LK_SUPP LK_SRC LK_EXPIRES LK_AUTHTS <<<"$r"
  return 0
}

# gates_since <iso-ts> <check-id> [catalog] -> count of distinct gate events recorded strictly after
# it that RECORDED A ROW for (catalog, check), i.e. gates whose manifest loaded the suppressed check.
# Check 12 writes one row per check the gate's manifest loaded, NA included (GATE_METRIC v1), so a
# gate type that does not load the check writes no row for it and is not charged to its lifetime.
# The join is latest_verdict's: (catalog, check), an empty catalog resolving as `core`.
# A key that NO row in the file carries (a check write_metrics never emits, a retired one) is charged every
# gate after the authorization, so its suppression still expires.
gates_since() {
  local since="$1" id="$2" cat="${3:-}"
  [ -n "$cat" ] || cat="core"
  [ -n "$GATE_TS" ] || { printf '0\n'; return 0; }
  LC_ALL=C awk -v s="$since" -v want="$id" -v wantcat="$cat" "$JSTR_AWK"'
    {
      t = jstr($0, "ts")
      if (t > s && !(t in allseen)) { allseen[t] = 1; na++ }
      if (jstr($0, "check") != want) next
      g = jstr($0, "catalog"); if (g == "") g = "core"
      if (g != wantcat) next
      keyed = 1
      if (t > s && !(t in seen)) { seen[t] = 1; n++ }
    }
    END { print (keyed ? n : na) + 0 }
  ' "$GATE_METRICS"
}

# sl_past_lifetime <authts> <expires> <check-id> [catalog] -> 0 when the suppression of (catalog,
# check) authorized at <authts> has had more than <expires> gates recorded since that recorded the
# check (gates_since), with SL_ELAPSED set to that count. THE ONE expiry count: the expiry arm asks
# it of a live SUPPRESSED entry whose shape it has already checked, and sl_in_force negates it.
# Every other reader asks sl_in_force, which also holds the 1..3 cap.
SL_ELAPSED=0
sl_past_lifetime() {
  SL_ELAPSED="$(gates_since "$1" "$3" "${4:-}")"
  [ "$SL_ELAPSED" -gt "$2" ]
}

# sl_auth_future <authts> -> 0 when the authorization timestamp is later than the clock by more than
# SL_CLOCK_TOL_S (header, "THE CLOCK"). THE ONE clock comparison: sl_in_force asks it, and so does the
# gate-mode shape arm that names a future-dated entry. Both sides are the 19-character UTC form the
# record extractor and section 0 produce, compared as 14-digit integers, so no locale collation and
# no fork. The caller guarantees a non-empty timestamp.
sl_auth_future() {
  [ "${1//[!0-9]/}" -gt "$SL_CLOCK_LIMIT_N" ]
}

# sl_in_force <expires> <authts> <check-id> [catalog] -> 0 when a SUPPRESSED entry carrying these two fields is IN FORCE,
# with SL_ELAPSED set to the gates counted against it. THE ONE spelling of "in force": the
# --in-force/--waivers listing asks it, so do the supersession test below and the terminal arm's
# acquittal through a SUPPRESSED waiver, live or archived. The lifetime must
# be READABLE -- an expiry that is an integer in 1..3 and a non-empty authorization timestamp -- or
# the entry is not in force; an authorization later than the clock (sl_auth_future) is not in force,
# because it counts 0 gates until that date and would never expire; a timeline recording no gate
# counts 0 elapsed (the fresh-consumer case);
# otherwise it is the negation of sl_past_lifetime. It overwrites SL_ELAPSED, so a caller holding
# another entry's count copies it out first.
sl_in_force() {
  case "$1" in ''|*[!0-9]*) return 1 ;; esac
  [ "$1" -ge 1 ] && [ "$1" -le 3 ] || return 1
  [ -n "$2" ] || return 1
  ! sl_auth_future "$2" || return 1
  if [ "$GATES_N" -eq 0 ]; then SL_ELAPSED=0; return 0; fi
  ! sl_past_lifetime "$2" "$1" "$3" "${4:-}"
}

# sl_superseder <check> <catalog-or-empty> <expired wkey> <expired authts> -> 0, with SS_SHORT set
# to the superseding entry's 92-character key, when THIS file holds a fresh authorization for the
# same target (header, "SUPERSESSION"); 1, SS_SHORT empty, when none does. The row filter is the
# five structural conditions; the lifetime is sl_in_force's, asked per candidate. Strings reach awk
# through ENVIRON and every compare is forced to a string compare.
SS_SHORT=""
sl_superseder() {
  local cands x a h g="$2"
  SS_SHORT=""
  [ -n "$g" ] || g=core
  cands="$(C="$1" G="$g" W="$3" T="$4" LC_ALL=C awk -F "$US" '
    $10 "" == "P" && $11 "" == "" && $2 "" == "SUPPRESSED" && $9 "" != ENVIRON["W"] "" && $3 "" == ENVIRON["C"] "" \
      && ($7 == "" ? "core" : $7 "") == ENVIRON["G"] "" && $5 "" != ENVIRON["T"] "" { print $4 FS $5 FS $1 }
  ' <<<"$SL_TABLE")"
  [ -n "$cands" ] || return 1
  while IFS="$US" read -r x a h; do
    [ -n "${h:-}" ] || continue
    if sl_in_force "$x" "$a" "$1" "$g"; then SS_SHORT="$(printf '%s' "$h" | cut -c1-92)"; return 0; fi
  done <<<"$cands"
  return 1
}

# ---- 5. Baseline -----------------------------------------------------------
# R5's rule, unchanged: a baseline must not outlive its cause. Every baselined key that
# STOPS reproducing is itself a failure, so the file cannot quietly accumulate entries
# that no longer describe anything.
BASELINE_KEYS=""
if [ -n "$BASELINE" ]; then
  if [ ! -f "$BASELINE" ]; then
    echo "FAIL: --baseline '$BASELINE' is not readable. A baseline that cannot be read" >&2
    echo "      would silently suppress nothing and read like a clean run." >&2
    exit 2
  fi
  BASELINE_KEYS="$(grep -v '^[[:space:]]*#' "$BASELINE" | grep -v '^[[:space:]]*$' || true)"
fi
baselined() { [ -n "$BASELINE_KEYS" ] && ( grep -qxF "$1" ) <<<"$BASELINE_KEYS"; }

# ---- 6. Adjudicate ---------------------------------------------------------
bad=0
superseded_n=0
suppressed_n=0
terminal_naming_n=0
malformed_attempt_n=0
unknown_n=0
matched_baseline=""

# Records are delimited by the ASCII UNIT SEPARATOR (0x1f), not a tab. Tab is IFS
# WHITESPACE, so `read` collapses a run of consecutive tabs into ONE delimiter and every
# empty field between them disappears — an entry with no `**Suppresses:**` silently shifts
# its later fields left and `named` arrives empty, which reads exactly like an entry that
# names no check. 0x1f is non-whitespace, so empty fields are preserved positionally, and
# it cannot occur in markdown prose the way `|` or `~` can.
in_force_n=0
unresolved_n=0
waivers_n=0
SL_TARGETS="|"   # every `<catalog>/<check>` a SUPPRESSED entry of this file names; section 6c reads it
while IFS="$US" read -r header status supp expires authts named suppcat authline wkey _src iline imal; do
  [ -n "${header:-}" ] || continue

  # --- an INLINE entry (header, "INLINE ENTRIES"): parsed, never listed. Sited above `short`, so
  # an inline entry that never reaches the terminal arm costs no fork. ---
  if [ -n "${iline:-}" ]; then
    if [ -n "${imal:-}" ]; then
      malformed_attempt_n=$((malformed_attempt_n + 1))
      bad=$((bad + 1))
      echo "FAIL: malformed inline entry -- its span carries:$imal." >&2
      echo "      VIOLATION entry: $ESCALATIONS:$iline $header (last line carrying that ID)" >&2
      echo '      A suppression is a `##` entry: an inline `**[ID]** Status:` line has no waiver key,' >&2
      echo "      so its target, expiry and citation are never joined. Move it to a \`##\` entry." >&2
      continue
    fi
    [ "$WAIVERS" -eq 1 ] && continue
    case "${status:-}" in RESOLVED|OVERRIDDEN) ;; *) continue ;; esac
  fi
  # `short` is the message and --baseline key and is unchanged; `wkey` is the waiver join key,
  # computed by the record extractor. The header comment's "TWO KEYS" paragraph says why they differ.
  short="$(printf '%s' "$header" | cut -c1-92)"

  # --- a suppression declared by its fields but classified as something else ---
  # Sited ABOVE the case, not inside it as an else, because the case branches on the
  # status token and the status token is the thing that is wrong. An entry reaching a
  # RESOLVED/OVERRIDDEN branch with these fields is the same silent discard.
  if [ "${status:-}" != "SUPPRESSED" ] && { [ -n "$supp" ] || [ -n "$expires" ]; }; then
    malformed_attempt_n=$((malformed_attempt_n + 1))
    key="ATTEMPT:$(printf '%s' "$short" | tr -d ' ')"
    if baselined "$key"; then
      matched_baseline="$matched_baseline$key
"
    else
      bad=$((bad + 1))
      echo "FAIL: suppression fields on an entry that does not classify as SUPPRESSED." >&2
      echo "      VIOLATION entry: $short" >&2
      echo "      Parsed **Status:** as '${status:-(none)}'; the entry carries" \
           "${supp:+**Suppresses:** $supp}${supp:+ }${expires:+**Expires after:** $expires}." >&2
      echo "      The status token is read as the first [A-Z_] run after the label, so a" >&2
      echo "      trailing parenthetical naming another disposition does not change it." >&2
      echo "      Those fields are adjudicated for SUPPRESSED and for nothing else, so as" >&2
      echo "      written this entry's target, expiry and citation are never examined." >&2
      echo "      Set the status to SUPPRESSED, or remove the fields." >&2
      echo "      Baseline key: $key" >&2
    fi
  fi

  case "${status:-}" in
    SUPPRESSED)
      suppressed_n=$((suppressed_n + 1))
      SL_TARGETS="$SL_TARGETS${suppcat:-core}/$supp|"
      # --- shape ---
      malformed=""
      [ -n "$supp" ]    || malformed="$malformed **Suppresses:**"
      [ -n "$expires" ] || malformed="$malformed **Expires after:**"
      [ -n "$authts" ]  || malformed="$malformed **Operator authorization:** (or a **Timed decision:** whose entry carries **Proceeds at:**)"
      if [ -n "$malformed" ]; then
        bad=$((bad + 1))
        echo "FAIL: malformed SUPPRESSED entry -- missing:$malformed" >&2
        echo "      VIOLATION entry: $short" >&2
        echo "      A suppression without a target, a lifetime and an operator citation is" >&2
        echo "      an OVERRIDDEN with a new name. Those three fields are what make it" >&2
        echo "      expire, and what make the expiry checkable." >&2
        continue
      fi
      if [ "$expires" -lt 1 ] || [ "$expires" -gt 3 ]; then
        bad=$((bad + 1))
        echo "FAIL: **Expires after:** $expires gates is outside the permitted 1..3." >&2
        echo "      VIOLATION entry: $short" >&2
        continue
      fi
      # A future-dated authorization (header, "THE CLOCK"). Gate mode only: --in-force and --waivers
      # simply do not list it, because sl_in_force refuses it. This arm is what fails an entry that is
      # itself the waiver on its check's FAIL_WAIVED row, which the expiry arm and section 6c, each
      # counting 0 gates since a date that has not come, would keep green until that date.
      if [ "$IN_FORCE" -ne 1 ] && sl_auth_future "$authts"; then
        bad=$((bad + 1))
        echo "FAIL: **Operator authorization:** $authts is later than the clock, $SL_NOW ($SL_CLOCK_SRC)," >&2
        echo "      by more than the ${SL_CLOCK_TOL_S} s a hand-typed stamp may run ahead." >&2
        echo "      VIOLATION entry: $short" >&2
        echo "      A suppression authorized in the future counts 0 gates at every gate until that date," >&2
        echo "      so its **Expires after:** never binds. It is not in force, waives nothing and" >&2
        echo "      supersedes nothing. Write the timestamp of the operator turn that authorized it." >&2
        continue
      fi
      if ! ( grep -qxF "$supp" ) <<<"$CATALOG"; then
        unknown_n=$((unknown_n + 1))
        bad=$((bad + 1))
        echo "FAIL: **Suppresses:** names '$supp', which is not a check in the catalog." >&2
        echo "      VIOLATION entry: $short" >&2
        echo "      Catalog: $ENFORCEMENT_MAP ($CATALOG_N ids). A suppression whose target" >&2
        echo "      does not exist suppresses nothing and expires never." >&2
        continue
      fi
      # --- the in-force query: within lifetime, whatever the check's latest verdict ---
      # A lifetime that cannot be COUNTED is not a licence. The lifetime arm below declines
      # to adjudicate when no metrics file was found and says so; the query must do the
      # same, because its rows become gate passage. Measured before this guard: an expired
      # entry read as in force at 0 elapsed from any cwd where the timeline did not
      # resolve, and again with --gate-metrics pointed at a missing file. A metrics file
      # that EXISTS and records no gate is the genuine fresh-consumer case and stays in
      # force at 0 elapsed.
      if [ "$IN_FORCE" -eq 1 ]; then
        if [ -z "$GATE_METRICS" ] || [ ! -f "$GATE_METRICS" ]; then
          unresolved_n=$((unresolved_n + 1))
          echo "NOTE: entry '$supp' -- NOT listed in force: no gate-metrics.jsonl was found, so" >&2
          echo "      its lifetime cannot be counted. Pass --gate-metrics <file>, or set" >&2
          echo "      AI_DLC_PROJECT_ROOT to the root that carries one; the process cwd is not" >&2
          echo "      consulted. A lifetime that cannot be counted is not a licence." >&2
          continue
        fi
        if sl_in_force "$expires" "$authts" "$supp" "$suppcat"; then
          elapsed="$SL_ELAPSED"
          in_force_n=$((in_force_n + 1))
          if [ "$WAIVERS" -eq 1 ]; then
            waivers_n=$((waivers_n + 1))
            printf '%s\t%s\t%s\t%s\t%s\t%s\n' "SUPPRESSED" "$suppcat" "$supp" "$expires" "$authline" "$wkey"
          else
            printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$suppcat" "$supp" "$expires" "$elapsed" "$authline" "$short"
          fi
        fi
        continue
      fi
      # --- lifetime ---
      if [ "$GATES_N" -eq 0 ]; then
        echo "NOTE: entry '$supp' -- expiry NOT-APPLICABLE, no gate-metrics.jsonl found," >&2
        echo "      so elapsed gates cannot be counted. Shape was checked; lifetime was not." >&2
        continue
      fi
      vrow="$(latest_verdict "$supp" "$suppcat")"
      verdict="${vrow%%$'\t'*}"
      vts="${vrow#*$'\t'}"; vts="${vts%%$'\t'*}"
      vwid="${vrow##*$'\t'}"; vwid="${vwid%"${vwid##*[![:space:]]}"}"
      if sl_past_lifetime "$authts" "$expires" "$supp" "$suppcat"; then
        elapsed="$SL_ELAPSED"
        # FAIL_WAIVED is still failing for THIS entry only when THIS entry is the waiver the row
        # names, so a SUPPRESSED waiver expires on this same lifetime. A row waived by another id
        # is that waiver's failure, judged in section 6c (header, "THE WAIVED VERDICT").
        if [ "$verdict" = "FAIL" ] || { [ "$verdict" = "FAIL_WAIVED" ] && [ "$vwid" = "$wkey" ]; }; then
          # SUPERSESSION (header): a fresh in-force authorization for the same target stands this
          # expiry down, loudly. `$elapsed` is THIS entry's count; the lookup overwrites SL_ELAPSED.
          if sl_superseder "$supp" "$suppcat" "$wkey" "$authts"; then
            superseded_n=$((superseded_n + 1))
            echo "WARN: superseded: check '$supp' [${suppcat:-core}] -- expired entry '$short' ($elapsed gate(s) that recorded the check since authorization, **Expires after:** $expires; latest verdict $verdict at row ts $vts) is stood down by the in-force SUPPRESSED entry '$SS_SHORT'." >&2
            continue
          fi
          key="EXPIRED:$supp"
          if baselined "$key"; then
            matched_baseline="$matched_baseline$key
"
          else
            bad=$((bad + 1))
            echo "FAIL: suppression of check '$supp' is past its lifetime and the check is" >&2
            echo "      STILL FAILING. Authorized $authts, **Expires after:** $expires gate(s)," >&2
            echo "      $elapsed gate(s) that recorded this check since; latest recorded verdict is $verdict." >&2
            echo "      Verdict source: the row at ts $vts in $GATE_METRICS -- the PREVIOUS" >&2
            echo "      gate's recorded verdict. This gate's own row is written by Check 12," >&2
            echo "      which runs after Check 2." >&2
            echo "      VIOLATION entry: $short" >&2
            echo "      The prior citation may not be re-cited. Obtain fresh operator" >&2
            echo "      authorization as a NEW entry, or fix the underlying failure." >&2
            echo "      A NEW SUPPRESSED entry in this file for the same [catalog] check, in force," >&2
            echo "      authorized at a different timestamp, stands this FAIL down at the next run" >&2
            echo "      (a WARN: superseded: line names both entries); its window is charged only" >&2
            echo "      by gates that record a row for this check." >&2
          fi
        fi
        # expired but no longer failing: the cause was fixed. Nothing to report.
      fi
      ;;
    RESOLVED|OVERRIDDEN)
      # --waivers lists every OVERRIDDEN entry: it may stand behind a FAIL_WAIVED verdict, and
      # does not expire by gate count (header, "THE WAIVED VERDICT").
      if [ "$WAIVERS" -eq 1 ]; then
        if [ "$status" = "OVERRIDDEN" ]; then
          waivers_n=$((waivers_n + 1))
          printf '%s\t%s\t%s\t%s\t%s\t%s\n' "OVERRIDDEN" "" "" "" "$authline" "$wkey"
        fi
        continue
      fi
      # --- the loophole: a terminal entry closing a check that is still red ---
      [ -n "$named" ] || continue
      hit=""
      IFS=',' read -ra ids <<<"$named"
      for id in "${ids[@]:-}"; do
        [ -n "${id:-}" ] || continue
        ( grep -qxF "$id" ) <<<"$CATALOG" || continue
        # `core` is not a default here, it is the only answer this arm can mean. The id
        # reached this line by surviving the CATALOG membership test on the line above,
        # and CATALOG is derived from THIS distribution's enforcement-map -- so a prose
        # `Check <n>` in a terminal entry has necessarily named a check in this catalog.
        # Passing the entry's own `suppcat` would be wrong: a RESOLVED entry carrying a
        # stray non-core bracket would then ask for a verdict in a catalog whose ids were
        # never resolved, and every such entry would silently stop being checked.
        vrow="$(latest_verdict "$id" core)"
        tverdict="${vrow%%$'\t'*}"
        # THE STAND-DOWNS (header, "THE WAIVED VERDICT"). The row id is stripped exactly as
        # section 6c strips it, so the two compares agree.
        if [ "$tverdict" = "FAIL_WAIVED" ]; then
          tw="${vrow##*$'\t'}"; tw="${tw%"${tw##*[![:space:]]}"}"
          # Both statuses: this entry IS the waiver the row names.
          if [ -n "$tw" ] && [ "$tw" = "$wkey" ]; then continue; fi
          # OVERRIDDEN only: the id resolves, in the pre-pass table, to another OVERRIDDEN entry
          # or to a SUPPRESSED entry whose target is (core, this check) by section 6c's test AND
          # which is IN FORCE by sl_in_force, the predicate --in-force lists by: an expiry in 1..3,
          # a readable authorization, within its lifetime. A suppression not in force, live or
          # archived, acquits nothing, so an archived `**Expires after:** 18` buys no 18 gates.
          if [ "$status" = OVERRIDDEN ] && sl_lookup "$tw"; then
            case "$LK_STATUS" in
              OVERRIDDEN) continue ;;
              SUPPRESSED) if [ "$LK_SUPP" = "$id" ] && [ "${LK_SUPPCAT:-core}" = core ] \
                             && sl_in_force "$LK_EXPIRES" "$LK_AUTHTS" "$LK_SUPP" "$LK_SUPPCAT"; then continue; fi ;;
            esac
            # SUPERSESSION, terminal twin (header): the row's waiver is a SUPPRESSED entry whose own
            # target is (core, this check), and a fresh in-force authorization for that target
            # stands this entry down, loudly. A waiver suppressing another check or another catalog
            # is not the authorization the fresh entry renews, and stands nothing down. No lifetime
            # test is spelled here because the acquittal above already took every such waiver that
            # is in force by sl_in_force: one reaching this line is past its lifetime, outside 1..3,
            # or has none readable, and each reads as expired. Gate mode only: --in-force also walks
            # this arm, and its stderr stays.
            if [ "$id" = "$LK_SUPP" ] && [ core = "${LK_SUPPCAT:-core}" ]; then
              if [ "$IN_FORCE" -ne 1 ] && [ "$LK_STATUS" = SUPPRESSED ] && sl_superseder "$id" core "$tw" "$LK_AUTHTS"; then
                superseded_n=$((superseded_n + 1))
                tts="${vrow#*$'\t'}"; tts="${tts%%$'\t'*}"
                echo "WARN: superseded: check '$id' [core] -- OVERRIDDEN entry '$short' names it, recorded FAIL_WAIVED at row ts $tts under the expired waiver '$(printf '%s' "$tw" | cut -c1-92)'; stood down by the in-force SUPPRESSED entry '$SS_SHORT'." >&2
                continue
              fi
            fi
          fi
        fi
        [ "$tverdict" = "FAIL" ] || [ "$tverdict" = "FAIL_WAIVED" ] || continue
        hit="$hit $id"
      done
      [ -n "$hit" ] || continue
      terminal_naming_n=$((terminal_naming_n + 1))
      key="TERMINAL:$(printf '%s' "$short" | tr -d ' ')"
      if baselined "$key"; then
        matched_baseline="$matched_baseline$key
"
        continue
      fi
      bad=$((bad + 1))
      echo "FAIL: a $status entry names check(s)$hit, which are recorded FAILING." >&2
      echo "      VIOLATION entry: $short${iline:+ (inline, $ESCALATIONS:$iline)}" >&2
      echo "      $status closes a QUESTION and names no check, so nothing joins this" >&2
      echo "      entry to the failure it is standing in front of. Use SUPPRESSED with" >&2
      echo "      **Suppresses:**, **Expires after:** and an operator citation, or fix it." >&2
      echo "      Baseline key: $key" >&2
      ;;
  esac
done <<EOF
$RECORDS
EOF

# ---- 6b. The in-force query answers here, with its counts, and never with exit 1 ------
if [ "$WAIVERS" -eq 1 ]; then
  echo "WAIVERS: entries_scanned=$ENTRIES_N suppressed=$suppressed_n waivers=$waivers_n lifetime_unresolved=$unresolved_n gates_recorded=$GATES_N catalog=$CATALOG_N $SL_CLOCK_SHOW metrics=${GATE_METRICS:-(none found)}" >&2
  exit 0
fi
if [ "$IN_FORCE" -eq 1 ]; then
  if [ -n "$GATE_METRICS" ] && [ -f "$GATE_METRICS" ]; then
    echo "IN-FORCE: entries_scanned=$ENTRIES_N suppressed=$suppressed_n in_force=$in_force_n gates_recorded=$GATES_N catalog=$CATALOG_N $SL_CLOCK_SHOW metrics=$GATE_METRICS" >&2
  else
    echo "IN-FORCE: entries_scanned=$ENTRIES_N suppressed=$suppressed_n in_force=$in_force_n lifetime_unresolved=$unresolved_n gates_recorded=NONE catalog=$CATALOG_N $SL_CLOCK_SHOW metrics=(none found)" >&2
  fi
  exit 0
fi

# ---- 6c. Every FAIL_WAIVED latest row names a waiver that resolves, and every adopted FAIL keeps its suppression
# Header, "THE WAIVED VERDICT". The population is the latest row per (catalog, check); the
# join is rules.waiver_id's exact equality against every entry's `wkey`, read from the pre-pass
# table. An id resolving only in the sibling `pending-archive.md` is named in a NOTE, never
# silently; an archived OVERRIDDEN waiver is acquitted there, an archived SUPPRESSED one judged.
waived_n=0
adopted_n=0
while IFS="$(printf '\t')" read -r wcat wcheck wts wv wid; do
  [ -n "${wcheck:-}" ] || continue
  # An adopted FAIL (header, "A REMOVED SUPPRESSION"): any SUPPRESSED entry here for its target is judged by
  # the entry loop, so the one question left is whether there is one.
  if [ "$wv" = FAIL ]; then
    adopted_n=$((adopted_n + 1))
    case "$SL_TARGETS" in *"|$wcat/$wcheck|"*) continue ;; esac
    if ! ( grep -qxF "$wcheck" ) <<<"$CATALOG"; then
      echo "NOTE: check '$wcheck' [$wcat] is recorded FAIL at ts $wts under a suppression that is gone, and the" >&2
      echo "      catalog $ENFORCEMENT_MAP no longer carries that check. Not adjudicated." >&2
      continue
    fi
    # In the archive? The table's archive rows, by the target test the archived waiver takes below.
    warch="$(C="$wcheck" G="$wcat" LC_ALL=C awk -F "$US" '
      $10 "" == "A" && $2 "" == "SUPPRESSED" && $3 "" == ENVIRON["C"] "" && ($7 == "" ? "core" : $7 "") == ENVIRON["G"] "" { h = $9 }
      END { print h }' <<<"$SL_TABLE")"
    bad=$((bad + 1))
    echo "FAIL: check '$wcheck' [$wcat] is recorded FAIL at ts $wts and let through under a suppression that is gone." >&2
    echo "      VIOLATION check '$wcheck' [$wcat]: no SUPPRESSED entry in $ESCALATIONS names it." >&2
    echo "      Check 26 adopts a plain FAIL only under an in-force SUPPRESSED entry for the check, so one" >&2
    echo "      stood at that gate and was since deleted, moved or rewritten under another status. That does" >&2
    echo "      not close a failing check. Source: $GATE_METRICS" >&2
    if [ -n "$warch" ]; then
      # Opens with VIOLATION, as the line above: the gate's REMEDY carries only lines that open with such a token.
      echo "      VIOLATION the archive holds its entry, the lead moves it back: $ARCHIVE, '$(printf '%s' "$warch" | cut -c1-92)'" >&2
    fi
    echo "      The lead restores the entry; that clears this FAIL only while the entry is within its lifetime. Past" >&2
    echo "      it, the lead files a NEW SUPPRESSED entry for [$wcat] $wcheck on fresh operator authorization, also when" >&2
    echo "      the check is already repaired: the FAIL stands until a gate records the check not failing." >&2
    continue
  fi
  waived_n=$((waived_n + 1))
  wid="${wid%"${wid##*[![:space:]]}"}"
  if [ -z "$wid" ]; then
    bad=$((bad + 1))
    echo "FAIL: check '$wcheck' [$wcat] is recorded FAIL_WAIVED at ts $wts with NO waiver_id." >&2
    echo "      rules.waiver_id requires a non-empty id on every FAIL_WAIVED: a waiver that names" >&2
    echo "      no entry cannot be joined to the operator authority behind it. Source: $GATE_METRICS" >&2
    continue
  fi
  # The pre-pass table, this file first: `wrec` is empty unless the id names an entry HERE.
  wrec=""; wsrc=""
  if sl_lookup "$wid"; then wsrc="$LK_SRC"; [ "$wsrc" = P ] && wrec="$LK_STATUS$US$LK_SUPPCAT$US$LK_SUPP"; fi
  if [ -z "$wrec" ]; then
    if [ "$wsrc" = A ]; then
      echo "NOTE: check '$wcheck' [$wcat] FAIL_WAIVED at ts $wts names an entry archived to $ARCHIVE;" >&2
      if [ "$LK_STATUS" != SUPPRESSED ]; then
        echo "      the row is the previous gate's, recorded before the entry was moved. Not adjudicated." >&2
        continue
      fi
      # AN ARCHIVED SUPPRESSED WAIVER IS JUDGED, NOT ACQUITTED (header, "THE WAIVED VERDICT"). No
      # protocol step archives one, so moving it must buy nothing a live entry would not have: the
      # target test, then supersession, then in force by sl_in_force. The target test runs FIRST: a
      # waiver suppressing another check is not the authorization a fresh entry renews, so it stands
      # nothing down, exactly as the terminal twin's own-target guard reads it.
      echo "      It is SUPPRESSED, so its target and its lifetime are judged as a live waiver's are." >&2
      if [ "$LK_SUPP" != "$wcheck" ] || [ "${LK_SUPPCAT:-core}" != "$wcat" ]; then
        bad=$((bad + 1))
        echo "FAIL: check '$wcheck' [$wcat] is recorded FAIL_WAIVED under the SUPPRESSED entry" >&2
        echo "      VIOLATION '$wid', which suppresses [${LK_SUPPCAT:-core}] '$LK_SUPP' and nothing else. A suppression" >&2
        echo "      waives the check it names. The entry is archived to $ARCHIVE." >&2
        continue
      fi
      wshort="$(printf '%s' "$wid" | cut -c1-92)"
      if sl_superseder "$wcheck" "$wcat" "$wid" "$LK_AUTHTS"; then
        superseded_n=$((superseded_n + 1))
        echo "WARN: superseded: check '$wcheck' [$wcat] -- archived waiver '$wshort' (FAIL_WAIVED at row ts $wts) is stood down by the in-force SUPPRESSED entry '$SS_SHORT'." >&2
        continue
      fi
      if ! sl_in_force "$LK_EXPIRES" "$LK_AUTHTS" "$LK_SUPP" "$LK_SUPPCAT"; then
        bad=$((bad + 1))
        wel="an uncountable number of"; [ -n "$LK_AUTHTS" ] && wel="$(gates_since "$LK_AUTHTS" "$LK_SUPP" "$LK_SUPPCAT")"
        echo "FAIL: check '$wcheck' [$wcat] is recorded FAIL_WAIVED at ts $wts under the ARCHIVED SUPPRESSED" >&2
        echo "      VIOLATION entry '$wshort', which is not in force: **Expires after:** ${LK_EXPIRES:-(none)}," >&2
        echo "      authorized ${LK_AUTHTS:-(no timestamp)}, $wel gate(s) that recorded this check since, clock $SL_NOW ($SL_CLOCK_SRC)." >&2
        echo "      In force means an expiry in 1..3, an authorization not later than the clock, and no" >&2
        echo "      more gates that recorded this check than the expiry. Moving a suppression into the" >&2
        echo "      archive does not renew it." >&2
        echo "      Obtain fresh operator authorization as a NEW SUPPRESSED entry in $ESCALATIONS," >&2
        echo "      or fix the underlying failure." >&2
      fi
      continue
    fi
    bad=$((bad + 1))
    echo "FAIL: check '$wcheck' [$wcat] is recorded FAIL_WAIVED at ts $wts under waiver_id" >&2
    echo "      VIOLATION '$wid', which names NO entry in $ESCALATIONS. A waiver is an escalation entry's" >&2
    echo "      header verbatim after its '## ' (rules.waiver_id); one that resolves to nothing" >&2
    echo "      waives nothing, and the check is a FAIL." >&2
    continue
  fi
  wstatus="$LK_STATUS"
  case "$wstatus" in
    OVERRIDDEN) : ;;  # no gate-count bound: Check 22's per-spawn naming bounds it (header)
    SUPPRESSED)
      wscat="$LK_SUPPCAT"
      wsupp="$LK_SUPP"
      if [ "$wsupp" != "$wcheck" ] || [ "${wscat:-core}" != "$wcat" ]; then
        bad=$((bad + 1))
        echo "FAIL: check '$wcheck' [$wcat] is recorded FAIL_WAIVED under the SUPPRESSED entry" >&2
        echo "      VIOLATION '$wid', which suppresses [${wscat:-core}] '$wsupp' and nothing else. A suppression" >&2
        echo "      waives the check it names." >&2
      fi
      # Its lifetime is the expiry arm's, applied to this entry in section 6 above.
      ;;
    *)
      bad=$((bad + 1))
      echo "FAIL: check '$wcheck' [$wcat] is recorded FAIL_WAIVED under waiver_id '$wid'," >&2
      echo "      whose entry classifies as '${wstatus:-(none)}', neither OVERRIDDEN nor SUPPRESSED." >&2
      echo "      Only an operator's OVERRIDDEN or SUPPRESSED disposition can waive a FAIL." >&2
      ;;
  esac
done <<EOF
$WAIVED_ROWS
EOF

# ---- 7. A baseline may not outlive its cause -------------------------------
if [ -n "$BASELINE_KEYS" ]; then
  while IFS= read -r key; do
    [ -n "${key:-}" ] || continue
    if ! ( grep -qxF "$key" ) <<<"$matched_baseline"; then
      bad=$((bad + 1))
      echo "FAIL: baselined key no longer reproduces: $key" >&2
      echo "      A baseline that outlives its cause silently suppresses a check that has" >&2
      echo "      started passing. Remove the line from $BASELINE." >&2
    fi
  done <<EOF
$BASELINE_KEYS
EOF
fi

SUMMARY="entries_scanned=$ENTRIES_N suppressed=$suppressed_n terminal_naming_check=$terminal_naming_n malformed_attempt=$malformed_attempt_n waived_rows=$waived_n adopted_fail_rows=$adopted_n gates_recorded=$GATES_N catalog=$CATALOG_N superseded=$superseded_n $SL_CLOCK_SHOW"
if [ "$bad" -gt 0 ]; then
  echo "FAIL: $bad suppression-lifetime violation(s). $SUMMARY" >&2
  exit 1
fi

echo "OK: $SUMMARY -- no suppression is past its lifetime on a still-failing check."
echo "  escalations:   $ESCALATIONS"
echo "  catalog:       $ENFORCEMENT_MAP"
echo "  gate metrics:  ${GATE_METRICS:-(none given)}"
echo "  baseline:      ${BASELINE:-(none given)}"
exit 0
}
# Executed, it runs; sourced, it has defined vlt_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vlt_main "$@"
