#!/bin/bash
#
# AI/DLC Sprint-Scope Confirmation Validator  (Check 34)
#
# WHAT IT ASKS. Did the Rule 3(d) sprint-scope pause point actually happen, and does
# the routing record's claim about it resolve to an operator selection the lead did
# not write?
#
# WHY IT IS NOT PART OF CHECK 33. Check 33 joins the identifiers in the captured ask
# to the LOCKED block, and on the 5 of 23 measured asks that name no identifier it
# correctly reports NOT-APPLICABLE. Hanging the scope-confirmation verdict off that
# check would make it silent on roughly a fifth of sprints while still printing a
# clean line -- a check that cannot fire, which is this repo's recurring defect. The
# pause point is unconditional, so its verifier has to be too.
#
# WHY IT IS NOT PART OF CHECK 27. Check 27 is scoped to non-bug planning variants and
# asks whether a defect was subordinated. Different subject, narrower population.
#
# THE SELF-DECLARATION HOLE THIS CLOSES. `scope_confirmed` is a field the LEAD writes
# about a conversation the LEAD had. On its own it is worth nothing: the router that
# misresolved the scope also writes the boolean saying the operator blessed it. What
# makes it checkable is `scope_confirmed_cite` -- a SHA256 into
# `operator-answers-history.md`, which is written by the PostToolUse hook from the
# hook's own payload before any agent sees it. The lead can choose which hash to copy;
# it cannot author the record the hash resolves to.
#
# THE MIGRATION DISCRIMINATOR IS DERIVED, NOT DECLARED. The obvious rule -- "no
# `scope_confirmed` field means the snapshot predates this release, report PENDING" --
# is indistinguishable from a lead on the current release that simply skipped the
# pause point, and it fails in the OPEN direction on exactly the conduct the check
# exists to catch. So pre-migration is decided by an artifact no agent authors:
#
#   * no `operator-answers-history.md` at all -> the capture hook is not installed,
#     nothing could have been recorded whatever the lead did, and there is no evidence
#     in either direction. PENDING (exit 3), reported loudly.
#   * the file exists -> the hook is live, so a missing or unresolvable
#     `scope_confirmed` is the lead's, and it FAILS.
#
# A `none` CITE IS NOT A FREE PASS. `scope_confirmed_cite: none` is honest only when
# there was nothing to cite. If the capture file holds entries and the record still
# says `none`, the pause point either did not happen or its answer was not the one
# recorded -- both FAIL. `none` against an empty file passes, because that is the
# operator dismissing the prompt and the lead saying so.
#
# THE TIMED FORM. `scope_confirmed: timed` with `scope_confirmed_cite: DP-<s>-<n>` names the scope
# decision the operator was shown and let pass. timed-decision.sh decides it, bound to
# `Confirm scope S<sprint_id> <user_request_cite>` and to each id in scope_deferred_items, and it is
# read BEFORE the capture-hook question: no hook-written answer is owed. The operator's own reply
# inside the window counts when it is that confirmation; any other reply is a correction.
#
# NEVER A CLEAN LINE ON AN ABSENCE. `answers_entries_scanned:` prints on every path,
# including PENDING and NOT-APPLICABLE. A run that scanned nothing and a run that
# scanned forty healthy entries must not look alike.
#
# USAGE
#   validate-scope-confirmation.sh [--snapshot PATH] [--answers PATH]
#       [--backlog PATH] [--requests PATH] [--escalations PATH] [--repo DIR] [--quiet]
#   --requests defaults to _bmad-output/operator-requests-history.md and --escalations to
#   docs/escalations/pending.md; both feed the locked-scope deferral arm at the end.
#   --backlog defaults to _bmad-output/planning-artifacts/carry-over-backlog.md; its
#   archive is read from carry-over-backlog-archive.md beside it. --repo is the git work
#   tree the scope_deferred_items legacy rule dates the release in (default: the root).
#
# EXIT
#   0  scope_confirmed present, well-formed, its cite resolves, and
#      scope_deferred_items is `none` or lists only filed, not-CLOSED carry-over ids
#   1  missing, malformed, or a cite / deferred id that resolves to nothing; or a live
#      DEFERRAL_REQUEST, filed after the scope answer, naming a confirmed-scope item
#   2  input unreadable -- no snapshot at the resolved path, or a scope_deferred_items
#      list whose carry-over backlog or archive exists and cannot be read (or whose
#      status lookup exits non-zero or returns no verdict), or an operator history whose
#      entries `td_entries` of timed-decision.sh did not list. A FAIL, never a pass.
#   3  PENDING: a timed scope decision that cannot be verified from here; routing record predates the routing-record release, the capture
#      hook is not installed, or scope_deferred_items is absent on a record whose
#      scope answer predates the release that introduced it. Never a silent pass.

vscf_main() {
set -u

# --- AI_DLC_ROOT ------------------------------------------------------------
# Resolve the project root by walking UP for a marker, never by a fixed number of
# `..` hops. This script runs from three layouts:
#   <root>/core/scripts/X      distribution
#   <root>/scripts/ai-dlc/X    consumer, v0.126.0+
#   <root>/scripts/X           consumer, pre-v0.126.0
# and no fixed hop count fits all three. v0.126.0 moved the validators one level
# deeper, which silently turned every `dirname $0/..` root into <root>/scripts:
# this script then found no docs/retro/, printed "Scanned 0 retros, 0 gates
# declared, 0 dormant" and exited 0 — a check that could no longer fire, reading
# exactly like one that passed.
# Inline on purpose, in every script that needs it: a shared lib cannot fix this,
# because locating the lib is the same unsolved problem. Duplication is correct
# here. core/fixtures/validator-path-resolution asserts both layouts agree.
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

PROJECT_DIR="$AI_DLC_ROOT"
SNAPSHOT="${PROJECT_DIR}/_bmad-output/pipeline-snapshot.md"
ANSWERS="${PROJECT_DIR}/_bmad-output/operator-answers-history.md"
BACKLOG="${PROJECT_DIR}/_bmad-output/planning-artifacts/carry-over-backlog.md"
REQUESTS="${PROJECT_DIR}/_bmad-output/operator-requests-history.md"
ESCALATIONS_PATH="${PROJECT_DIR}/docs/escalations/pending.md"
REPO="$PROJECT_DIR"
QUIET=0

while [ $# -gt 0 ]; do
  case "$1" in
    --snapshot) SNAPSHOT="$2"; shift 2 ;;
    --answers)  ANSWERS="$2";  shift 2 ;;
    --backlog)  BACKLOG="$2";  shift 2 ;;
    --requests) REQUESTS="$2"; shift 2 ;;
    --escalations) ESCALATIONS_PATH="$2"; shift 2 ;;
    --repo)     REPO="$2";     shift 2 ;;
    --quiet)    QUIET=1; shift ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

say() { [ "$QUIET" -eq 1 ] || printf '%s\n' "$*"; }

if [ ! -f "$SNAPSHOT" ]; then
  echo "answers_entries_scanned: 0" >&2
  echo "FAIL: cannot read the pipeline snapshot -- no such file: $SNAPSHOT" >&2
  echo "      Exit 2 is a FAIL. A scope-confirmation verdict computed against a" >&2
  echo "      snapshot that is not there would be a verdict about nothing." >&2
  exit 2
fi

# THE TWO OPERATOR HISTORIES ARE READ THROUGH ONE READER, `td_entries` of timed-decision.sh, beside this script. A message may
# hold a heading, a fence, a `- SHA256:` line or a whole quoted entry, so a line of the file says nothing until that
# program has said whether it is a field of an entry or text inside one. An entry's hash is its own field line, above its
# body; its ids are read from its body.
#
# hist_rows <file>         one row per entry, in file order: `E <heading time> <hash>`, or `X ...` for one the reader calls
#                          malformed (no `- Bytes:` count, or a count its body does not match).
# hist_rows <file> <hash>  FOUND and then the body of the newest well-formed entry with that hash; MALFORMED when only
#                          malformed entries carry it; NONE when no entry does.
# Exit non-zero: the reader is missing, failed, or did not reach the end of the file. That is never "no entries".
#
# A MALFORMED ENTRY IS NEVER A RESOLVED CITE: where its body ends is not known, so neither is what the operator said in it.
# It refuses nothing by standing in the file, so an old one costs a later sprint nothing.
hist_rows() {
  # Loaded into the subshell, not started: the file defines its functions and returns.
  ( . "$AI_DLC_SELF_DIR/timed-decision.sh" && td_entries "$1" ) < /dev/null 2>/dev/null \
    | HIST_CITE="${2:-}" LC_ALL=C awk '
      function keep() {
        if (sha != "" && want == "") print (bad ? "X" : "E"), ts, sha
        if (sha != "" && sha == want) { if (bad) nbad++; else { found = 1; last = body } }
        ts = ""; sha = ""; body = ""; bad = 0
      }
      BEGIN { want = ENVIRON["HIST_CITE"] }
      /^H / { keep(); ts = $2; next }
      /^X/ { bad = 1; next }
      /^B/ { if (want != "" && sha == want) body = body substr($0, 3) "\n"; next }
      /^F - SHA256: [0-9a-f]+$/ { if (ts != "" && sha == "") sha = $4; next }
      /^Z/ { whole = 1 }
      END {
        if (!whole) exit 1
        keep()
        if (want != "") printf "%s\n%s", (found ? "FOUND" : nbad ? "MALFORMED" : "NONE"), last
      }'
}
hist_refuse() {   # $1 = the history file hist_rows could not read
  echo "FAIL: cannot read the entries of $1" >&2
  echo "      The file is unreadable, or ${AI_DLC_SELF_DIR}/timed-decision.sh is missing or could not list" >&2
  echo "      it. Exit 2 is a FAIL: entries that were not read are not entries that are not there." >&2
  exit 2
}

# Entry count first, so every path below can print it. Entries, not `## ` headings: the header
# block of the file carries prose that must never score as an entry. A file that could not be read
# prints 0 here and is refused below, at the first line that needs an answer.
ANS_ROWS=""; ANS_READ=0
if [ -f "$ANSWERS" ]; then ANS_ROWS="$(hist_rows "$ANSWERS")" || ANS_READ=1; fi
ENTRIES="$(grep -c . <<<"$ANS_ROWS")" || ENTRIES=0

say "answers_entries_scanned: ${ENTRIES}"
say "  snapshot: ${SNAPSHOT}"
say "  answers:  ${ANSWERS}"
say "  backlog:  ${BACKLOG}"

# -----------------------------------------------------------------------------
# FIELD EXTRACTION, AND WHY IT IS NOT ANCHORED TO THE START OF A LINE.
# -----------------------------------------------------------------------------
# There are two routing-record grammars in the wild and a parser that knows only one
# is worse than useless, because it fails in whichever direction that grammar happens
# to miss. The synthetic form is one field per line:
#
#     - scope_confirmed: confirmed
#
# The form the reference consumer actually writes is a prose bullet with the fields
# inline and backticked, several to a line:
#
#     - **Routing record (Step 6, written once, never rewritten):** `user_request_verbatim`
#       ... `bug_signal_present: no`. `carryover_or_sprint_signal_present: yes`.
#       `clarification_asked: n-a`.
#
# An anchored `^[[:space:]]*-` pattern reads the second one as a snapshot with no
# routing record at all -- which this check would report as PENDING, the fail-OPEN
# direction, on the one real snapshot available to measure against. It was written
# anchored, and the corpus said so.
#
# Both values this check reads are single tokens from closed sets (confirmed|corrected;
# a hex digest or `none`), so the value runs to the first space, backtick or sentence
# punctuation. Nothing here needs to survive a value containing spaces, and a parser
# that tried would swallow the rest of a prose line.
# NORMALIZE THE LINE, THEN MATCH. ENUMERATING WRAPPERS AROUND THE NAME IS WHAT FAILED.
#
# This used to spell the backtick as an optional character on each side of the NAME, which
# handles exactly the two grammars its own comment block documents and misparses every other
# one. Two of the failures are silent and one of them is an ACCUSATION:
#
#   - **scope_confirmed:** confirmed    ->  `**`    -> FAIL "not one of confirmed|corrected"
#   - **scope_confirmed**: confirmed    ->  empty   -> FAIL "a Rule 3(d) pause point that did
#                                                      not happen"
#
# The second is the harsher one: a well-formed snapshot carrying a correct value is read as
# evidence the lead skipped a MANDATORY operator pause. `scope_confirmed_cite` reached the
# same fate through the same function.
#
# THE FILED REPORT NAMED TWO GRAMMARS AND SIX WERE MEASURED. Driving the pre-fix function over
# a grammar table, the ones it got wrong were: bold with the colon inside the span, bold with
# the colon outside it, a BACKTICKED VALUE (the value class excluded a backtick, so
# `` `confirmed` `` matched nothing and returned empty), a bold span wrapping the whole pair
# (`confirmed**`), `__underscore bold__`, and a bold name with a backticked value. Only the
# first two were reported.
#
# WHY THE REPORT'S PRESCRIBED FIX WAS NOT ADOPTED -- it was transcribed and RUN, and it does
# not fix the case the report itself reproduces. It places the wrapper BEFORE the colon while
# the colon-inside form puts the closing `**` BETWEEN the colon and the value, so that form
# still returns `**`; on the colon-outside form it is strictly worse, capturing the whole line
# as the value. It also spells its alternation `\|`, a GNU BRE extension this machine's `grep`
# honours and BSD `sed` does not -- and the second leg here IS a `sed`, so half of it would
# have applied with no error at all.
#
# WHAT STILL DOES NOT PARSE, STATED RATHER THAN IMPLIED: single-character emphasis around the
# name -- `*scope_confirmed*` or `_scope_confirmed_`. A single `_` CANNOT be stripped, because
# the field name contains one; stripping it destroys the name this function is looking for.
# Both forms return empty here and returned empty before, so neither is a regression, and
# neither appears in the producer's output. This is the residue, and it is named because a
# separation that makes a wrong answer unlikely is not one that makes it unconstructible.
#
# KEEP THIS FUNCTION SELF-CONTAINED. The distribution's backlog receipt for this defect lifts it by
# its own definition boundaries -- `sed -n '/^field_of() {/,/^}/p'` -- and evals it alone, so a
# correct fix that delegated to a helper would leave the helper undefined and report the defect
# STILL-LIVE against working code. Measured: the helper-delegating form exits 9 there.
field_of() {
  sed -e 's/\*\*//g' -e 's/__//g' -e 's/`//g' "$2" 2>/dev/null \
    | grep -o "$1[[:space:]]*:[[:space:]]*[^[:space:]]\{1,\}" \
    | head -1 \
    | sed -e "s/^.*$1[[:space:]]*:[[:space:]]*//" -e 's/[.,;:]\{1,\}$//'
}

# --- routing record present at all? -----------------------------------------
# `user_request_verbatim` is the field the routing record has carried since the
# release that created the record. Its absence means there is no routing record to
# read, not that this check failed. Matched as a bare token rather than as
# `name:` -- the consumer grammar above names the field and then describes it in
# prose, with the colon nowhere near it.
if ! grep -q 'user_request_verbatim' "$SNAPSHOT"; then
  say "PENDING: EXAMINED NOTHING — the snapshot carries no routing record, so it was written before the"
  say "         router recorded one. Nothing to confirm; this is not a skipped pause point."
  exit 3
fi

# --- the timed form -----------------------------------------------------------
VALUE="$(field_of scope_confirmed "$SNAPSHOT")"
CITE=""; TIMED_TS=""
if [ "$VALUE" = timed ]; then
  CITE="$(field_of scope_confirmed_cite "$SNAPSHOT")"
  T_S="$(field_of sprint_id "$SNAPSHOT")"; T_H="$(field_of user_request_cite "$SNAPSHOT")"; T_H="${T_H#SHA256:}"
  case "$CITE:$T_S:$T_H" in
    DP-[0-9]*-[0-9]*:[0-9]*:?*) ;;
    *)
      echo "FAIL: scope_confirmed is 'timed', which needs scope_confirmed_cite: DP-<s>-<n>, an integer sprint_id" >&2
      echo "      and a user_request_cite; read '${CITE:-absent}', '${T_S:-absent}' and '${T_H:-absent}'." >&2
      exit 1 ;;
  esac
  set -- "$CITE" --release Confirm scope "S$T_S" "$T_H"
  for t_id in $(sed -e 's/[*`]//g' "$SNAPSHOT" | grep -o 'scope_deferred_items[[:space:]]*:.*' | grep -o 'CO-S[0-9]*-[A-Z0-9-]*'); do
    set -- "$@" --also "$t_id"
  done
  T_OUT="$( ( AI_DLC_PROJECT_ROOT="$PROJECT_DIR" bash "$AI_DLC_SELF_DIR/timed-decision.sh" verify "$@" --pending "$ESCALATIONS_PATH" --pending "${ESCALATIONS_PATH%.md}-archive.md" ) 2>&1)"; T_RC=$?
  T_L="${T_OUT%%$'\n'*}"
  if [ "$T_RC" -eq 4 ]; then
    if printf '%s\n' "$T_OUT" | awk -v w="Confirm scope S$T_S" '/^BODY / { l = substr($0, 6); sub(/ [(]Recommended[)]$/, "", l); if (l == w || index(l, w " ") == 1) ok = 1 } END { exit !ok }'; then
      T_RC=0
    else
      echo "FAIL: the operator answered the scope decision ${CITE} with something other than 'Confirm scope S${T_S}':" >&2
      printf '%s\n' "$T_OUT" | sed 's/^/      /' >&2
      echo "      Apply that reply to the scope and put the corrected scope as a new decision." >&2
      exit 1
    fi
  fi
  case "$T_RC" in
    0) TIMED_TS="$(printf '%s\n' "$T_L" | awk '{ sub(/([.][0-9]+)?Z?$/, "", $2); print $2 "Z" }')" ;;
    3|126|127) say "PENDING: the scope decision ${CITE} could not be verified here: ${T_L}"; exit 3 ;;
    *)
      echo "FAIL: the scope decision ${CITE} does not release this sprint's scope: ${T_L}" >&2
      exit 1 ;;
  esac
  say "PASS  scope_confirmed: timed; ${CITE} was shown to the operator and released this scope (${T_L})."
fi

# --- is the capture hook live? ----------------------------------------------
if [ -z "$TIMED_TS" ] && [ ! -f "$ANSWERS" ]; then
  say "PENDING: no operator-answers-history.md, so the PostToolUse capture hook is not"
  say "         installed on this consumer. Whatever the lead did at the pause point,"
  say "         nothing could have recorded it, and a FAIL here would blame the lead for"
  say "         a missing hook. Install it and this check becomes decidable."
  exit 3
fi
[ -n "$TIMED_TS" ] || [ "$ANS_READ" -eq 0 ] || hist_refuse "$ANSWERS"

# --- the field itself --------------------------------------------------------
if [ -z "$VALUE" ]; then
  echo "FAIL: the routing record carries no 'scope_confirmed' field, and the capture" >&2
  echo "      hook IS installed (${ENTRIES} recorded answers), so this is a Rule 3(d)" >&2
  echo "      pause point that did not happen rather than a consumer that predates it." >&2
  echo "      route.md Step 6 makes the sprint-scope confirmation MANDATORY and" >&2
  echo "      unconditional; a sprint may not plan against a scope no operator saw." >&2
  exit 1
fi

case "$VALUE" in
  confirmed|corrected|timed) ;;
  *)
    echo "FAIL: scope_confirmed is '${VALUE}', which is not one of confirmed|corrected|timed." >&2
    echo "      'n-a' is deliberately no value: it would assert the pause point" >&2
    echo "      did not apply, and it always applies -- every sprint resolves a scope." >&2
    exit 1 ;;
esac

# --- the cite ----------------------------------------------------------------
[ -n "$TIMED_TS" ] || CITE="$(field_of scope_confirmed_cite "$SNAPSHOT")"
# The hook's record line is `- SHA256: <hex>`, and a lead copying "the SHA256: value" off it
# naturally carries the label: graph wrote `SHA256:<hex>` in 3 snapshot commits, and every one
# resolved bare. Exactly ONE literal `SHA256:` is stripped HERE, at the assignment, so the resolve
# below and the deferred-items timestamp join both read the bare hex. Not `${CITE#*:}` (any
# label would pass), not case-folded, not repeated (`SHA256:SHA256:<hex>` stays refused).
CITE="${CITE#SHA256:}"
if [ -z "$CITE" ]; then
  echo "FAIL: scope_confirmed is '${VALUE}' but there is no scope_confirmed_cite." >&2
  echo "      Without it the field is the lead's account of a conversation the lead had," >&2
  echo "      which is the self-declaration hole the cite exists to close. Copy the" >&2
  echo "      SHA256 of the matching operator-answers-history.md entry, or write 'none'." >&2
  exit 1
fi

if [ -n "$TIMED_TS" ]; then
  : # verified above
elif [ "$CITE" = "none" ]; then
  if [ "$ENTRIES" -gt 0 ]; then
    echo "FAIL: scope_confirmed_cite is 'none', but operator-answers-history.md holds" >&2
    echo "      ${ENTRIES} recorded answers. 'none' claims the operator selected nothing" >&2
    echo "      this hook could see; the hook says otherwise. Either the pause point's" >&2
    echo "      answer was never recorded as the confirmation, or a different answer was." >&2
    echo "      Cite the entry, do not write 'none' over it." >&2
    exit 1
  fi
  say "PASS  scope_confirmed: ${VALUE}; cite 'none' against an empty capture file."
  say "      Honest gap: the operator dismissed the prompt and the lead said so."
else
  case "$CITE" in
    *[!0-9a-f]* | "")
      echo "FAIL: scope_confirmed_cite '${CITE}' is not a hex SHA256 and is not 'none'." >&2
      exit 1 ;;
  esac

  if ! grep -q "^E [^ ]* ${CITE}\$" <<<"$ANS_ROWS"; then
    if grep -q "^X [^ ]* ${CITE}\$" <<<"$ANS_ROWS"; then
      echo "FAIL: scope_confirmed_cite '${CITE}' names a malformed entry in" >&2
      echo "      ${ANSWERS}: its \`- Bytes:\` count is missing or does not match its body, so" >&2
      echo "      where the operator's answer ends is not known. Ask the scope question again and cite the new entry." >&2
      exit 1
    fi
    echo "FAIL: scope_confirmed_cite '${CITE}' resolves to no entry in" >&2
    echo "      ${ANSWERS} (${ENTRIES} entries scanned)." >&2
    echo "      The hash must be COPIED from a hook-written record, never computed by the" >&2
    echo "      lead: a hash the lead computed over text the lead chose resolves perfectly" >&2
    echo "      and proves nothing. A cite that resolves to nothing is a fabricated one." >&2
    exit 1
  fi

  say "PASS  scope_confirmed: ${VALUE}; cite resolves to a hook-written answer record."
fi

# =============================================================================
# ARM: scope_deferred_items -- every part of the ask the confirmed scope DEFERRED
# is a durable carry-over item, not a sentence in a question nobody re-reads.
# =============================================================================
# THE DEFECT. route.md Step 6 asks the operator about "anything in the ask you are
# deliberately NOT taking this sprint, named", the operator ratifies a phase split, and
# the only durable record of the deferred phase was the lead-authored question text --
# which no hash covers and no later step reads. The deferred half of the ask then
# existed nowhere a retro sweep or a carry-over evaluation would find it.
#
# WHAT IS CHECKED. `scope_deferred_items` is `none` or a single-line bracketed list of
# carry-over ids. Every token must match `CO-S[0-9]+-[A-Z0-9-]+` (the id grammar
# carry-over-evaluation.md owns), and every id must resolve to a `### <id>` heading in
# the live backlog OR in `carry-over-backlog-archive.md` beside it (retro moves items
# there), whose FIRST status line -- `**Status:** X` or `**Status: X` -- is not CLOSED.
#
# ITS OWN EXTRACTOR, AND field_of IS LEFT ALONE. field_of stops at the first space by
# design (its values come from closed single-token sets), so reused here it reads
# `[CO-S1-A,` and resolves only the FIRST id of a list: a second, fabricated id would
# pass unexamined. deferred_items_of reads the whole value, after the same
# `**`/`__`/backtick normalisation.
#
# THE LEGACY RULE IS A TIMESTAMP JOIN, NOT AN ABSENCE. An absent field is exactly what a
# lead who skipped the backlog write produces, so "absent = legacy" fails open on the
# conduct this arm exists to catch -- the same reasoning the scope_confirmed arm above
# records. Legacy is decided from two records no agent authors: the `## <ISO>Z` heading
# the capture hook wrote above the entry scope_confirmed_cite resolves to, and the commit
# time of the FIRST commit whose `.claude/.ai-dlc-version` reads `version:` >= the
# release that ships this field. Answer at or after that commit -> the field was owed ->
# FAIL. Answer before it, no such commit, no git, or no answer to date -> PENDING (exit
# 3). Both sides are epoch seconds: the heading is parsed with an explicit UTC zone and
# git reports %ct, which carries none. `installed_at` in the version file is NOT used --
# install.sh does not rewrite it on upgrade (the reference consumer's reads 2026-06-13
# beside version 0.658.0).
#
# HOW THE FALSE-POSITIVE SET WAS MEASURED. Run against a scratch copy of the reference
# consumer's live snapshot, answers history, carry-over backlog and archive: the live
# snapshot has no routing record (PENDING before this arm is reached). Run against the
# newest archived routing record carrying scope_confirmed (sprint 314, the phase split
# this arm was written for), with the consumer's own git history: PENDING, because its
# answer (2026-09-26T07:29:05Z) predates any commit stamping this release. FP set on
# the available corpus: empty. Narrowing that got it there: the heading join requires
# the id followed by a space or end of line (61 of 63 live headings are `### <id> ...`;
# the other 2 are not carry-over ids), and the status is the FIRST status line in the
# item section, because the consumer keeps superseded status lines below the current one.
#
# RESIDUE, NAMED. (1) This arm cannot verify that `none` is honest: what was deferred
# lives in the lead-authored question, which no hash covers, and whether a scope
# "deferred" something is a predicate about intent with no act to observe. (2) A cite of
# `none` has no answer timestamp, so an absent field beside it is PENDING. (3) A Step 6
# run after an upgrade's files landed but before its stamp commit reads as legacy.
# (4) Only CLOSED is terminal here; an id resolving to another terminal spelling passes.
# (5) A cited hash recurring on both sides of the release stamp is dated by its NEWEST
# entry, so a legacy record whose answer body the operator repeats after the upgrade
# FAILS. The remedy is one line (`scope_deferred_items: none` or the filed ids), and the
# other reading fails open on every repeated one-word answer.
SDI_RELEASE="0.659.0"

deferred_items_of() {   # prints @<value> when the field is present, nothing when absent
  sed -e 's/\*\*//g' -e 's/__//g' -e 's/`//g' "$1" 2>/dev/null \
    | grep -o 'scope_deferred_items[[:space:]]*:.*' \
    | head -1 \
    | sed -e 's/^scope_deferred_items[[:space:]]*:[[:space:]]*/@/' -e 's/[[:space:]]*$//'
}

# status_of <id> <file> -> "NOHEAD" | "NOSTATUS" | "S <status text>"
# The C locale is load-bearing now that the lookup's exit is read: under a UTF-8 locale BSD awk
# aborts with `towc: multibyte conversion failure` on one non-UTF-8 byte inside the item's
# section, and that abort would refuse a readable OPEN item as an unreadable corpus. The program
# compares bytes only (`==`, `index`), so a byte locale does not change what it matches.
status_of() {
  LC_ALL=C awk -v id="$1" '
    found && /^(# |## |### )/ { exit }
    !found && $1 == "###" && $2 == id { found = 1; next }
    found && index($0, "**Status:**") { print "S " substr($0, index($0, "**Status:**") + 11); done = 1; exit }
    found && index($0, "**Status: ")  { print "S " substr($0, index($0, "**Status: ") + 10); done = 1; exit }
    END { if (!found) print "NOHEAD"; else if (!done) print "NOSTATUS" }
  ' "$2"
}

# Versions compare numerically per component: "0.66.0" is OLDER than "0.659.0".
# A git hook exports GIT_DIR/GIT_WORK_TREE, which would silently redirect `git -C` to the
# hook's own repository; the two git calls below run with them unset.
sdi_git() { ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR; git "$@" ); }

sdi_first_stamp_epoch() {   # $1 = repo dir; prints the epoch of the first qualifying commit
  sdi_git -C "$1" log --no-color --no-ext-diff -p --format='C %ct' -- .claude/.ai-dlc-version 2>/dev/null \
    | awk -v rel="$SDI_RELEASE" '
        function ge(a, b,   x, y, i) {
          split(a, x, "."); split(b, y, ".")
          for (i = 1; i <= 3; i++) {
            if ((x[i] + 0) > (y[i] + 0)) return 1
            if ((x[i] + 0) < (y[i] + 0)) return 0
          }
          return 1
        }
        /^C [0-9]+$/ { t = $2 + 0; next }
        /^\+version:/ {
          v = $0; sub(/^\+version:[[:space:]]*/, "", v); sub(/[[:space:]].*$/, "", v)
          if (v != "" && ge(v, rel) && (best == "" || t < best)) best = t
        }
        END { if (best != "") print best }'
}

sdi_utc_epoch() {   # $1 = YYYY-MM-DDTHH:MM:SSZ, read as UTC whatever the caller TZ is
  if date -u -d '@0' +%s >/dev/null 2>&1; then
    TZ=UTC date -u -d "$1" +%s 2>/dev/null        # GNU
  else
    TZ=UTC date -j -u -f '%Y-%m-%dT%H:%M:%SZ' "$1" +%s 2>/dev/null   # BSD
  fi
}

# The hook's timestamp on the NEWEST entry carrying the cited hash. Shared by the
# deferred-items legacy join and the locked-scope window, so both date the answer alike.
answer_ts() {
  [ -z "$TIMED_TS" ] || { printf '%s\n' "$TIMED_TS"; return; }
  awk -v c="$CITE" '$1 == "E" && $3 == c { t = $2 } END { print t }' <<<"$ANS_ROWS"
}

ARCHIVE="$(dirname "$BACKLOG")/carry-over-backlog-archive.md"
SDI_RC=0
SDI_RAW="$(deferred_items_of "$SNAPSHOT")"

if [ -z "$SDI_RAW" ]; then
  # --- absent: decide legacy from the timestamp join ------------------------
  ANS_TS=""
  if [ "$CITE" != "none" ]; then
    # The NEWEST entry carrying the hash, not the first. The hash covers the answer body
    # alone, so a short answer recurs: the reference consumer's live cite resolves to three
    # entries whose body is `Confirmed`, dated 08-22, 08-27 and 09-28. Taking the first
    # would date a post-release confirmation to a pre-release duplicate and read a skipped
    # write as legacy -- the fail-open direction.
    ANS_TS="$(answer_ts)"
  fi
  ANS_EPOCH=""
  case "$ANS_TS" in
    [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z)
      ANS_EPOCH="$(sdi_utc_epoch "$ANS_TS")" ;;
  esac
  if [ -z "$ANS_EPOCH" ]; then
    say "PENDING: scope_deferred_items is absent and the confirmation has no hook-written"
    say "         answer timestamp (cite '${CITE}'), so whether the field was owed cannot be decided."
    SDI_RC=3
  elif ! command -v git >/dev/null 2>&1 || ! sdi_git -C "$REPO" rev-parse --git-dir >/dev/null 2>&1; then
    say "PENDING: scope_deferred_items is absent and ${REPO} is not a git work tree, so the"
    say "         release that introduced the field cannot be dated against the answer."
    SDI_RC=3
  else
    STAMP_EPOCH="$(sdi_first_stamp_epoch "$REPO")"
    if [ -z "$STAMP_EPOCH" ]; then
      say "PENDING: scope_deferred_items is absent and no commit in ${REPO} stamps"
      say "         .claude/.ai-dlc-version at ${SDI_RELEASE} or later -- this consumer predates the field."
      SDI_RC=3
    elif [ "$ANS_EPOCH" -lt "$STAMP_EPOCH" ]; then
      say "PENDING: scope_deferred_items is absent, and the scope answer (${ANS_TS}, epoch ${ANS_EPOCH})"
      say "         predates the first commit stamping ${SDI_RELEASE}+ (epoch ${STAMP_EPOCH}). Legacy record."
      SDI_RC=3
    else
      echo "FAIL: the routing record carries no 'scope_deferred_items' field, and the scope" >&2
      echo "      answer it cites (${ANS_TS}) was given on ${SDI_RELEASE} or later, which owes it." >&2
      echo "      route.md Step 6: file every deferred part of the ask in carry-over-backlog.md" >&2
      echo "      and record their ids, or write 'scope_deferred_items: none'." >&2
      SDI_RC=1
    fi
  fi
else
  SDI_VAL="${SDI_RAW#@}"
  SDI_LIST=""; SDI_ISLIST=0
  case "$SDI_VAL" in
    none | none[[:space:].,\;]*)
      say "PASS  scope_deferred_items: none (whether nothing was deferred is not checkable here)." ;;
    \[*\]*)
      SDI_ISLIST=1; SDI_LIST="${SDI_VAL#\[}"; SDI_LIST="${SDI_LIST%%]*}" ;;
    *)
      echo "FAIL: scope_deferred_items is '${SDI_VAL}' -- not 'none' and not a single-line" >&2
      echo "      bracketed list such as [CO-S315-X, CO-S315-Y]. A block list or an unclosed" >&2
      echo "      bracket reads as nothing, so it is refused rather than guessed at." >&2
      SDI_RC=1 ;;
  esac
  if [ "$SDI_ISLIST" -eq 1 ]; then
    # A CORPUS THAT CANNOT BE READ IS A REFUSAL, NEVER A LOOKUP THAT FOUND NOTHING. Three layers,
    # each with a subject the others cannot see (core/fixtures/scope-confirmation, the
    # unreadable-corpus cells):
    #   1. here, before any lookup: a backlog or archive that EXISTS and is not a readable
    #      regular file refuses, including an archive this list would never have reached;
    #   2. the lookup's own exit status: awk that cannot open its file prints nothing and exits
    #      non-zero WITHOUT running END, so its empty output is not a verdict;
    #   3. the verdict case accepts `S <status>` as FOUND and nothing else -- the empty string
    #      used to fall into a catch-all arm and was acquitted as "found, not CLOSED", so a
    #      CLOSED id and an id never filed both passed at exit 0 against a mode-000 backlog.
    for sdi_f in "$BACKLOG" "$ARCHIVE"; do
      if [ -e "$sdi_f" ] && { [ ! -f "$sdi_f" ] || [ ! -r "$sdi_f" ]; }; then
        echo "FAIL: cannot read the carry-over corpus -- not a readable regular file: $sdi_f" >&2
        echo "      Exit 2 is a FAIL. A deferred id resolved against a file that could not be" >&2
        echo "      read would be a verdict about nothing, in whichever direction it fell." >&2
        exit 2
      fi
    done
    SDI_N=0
    set -f
    for tok in $(printf '%s' "$SDI_LIST" | tr ',' ' '); do
      SDI_N=$((SDI_N + 1))
      if ! grep -Eq '^CO-S[0-9]+-[A-Z0-9-]+$' <<<"$tok"; then
        echo "FAIL: scope_deferred_items token '${tok}' is malformed -- ids are CO-S<N>-<DESCRIPTOR>." >&2
        SDI_RC=1; continue
      fi
      where="$BACKLOG"; st="NOHEAD"; sdi_lrc=0
      if [ -f "$BACKLOG" ]; then st="$(status_of "$tok" "$BACKLOG")" || sdi_lrc=$?; fi
      if [ "$sdi_lrc" -eq 0 ] && [ "$st" = "NOHEAD" ] && [ -f "$ARCHIVE" ]; then
        where="$ARCHIVE"; st="$(status_of "$tok" "$ARCHIVE")" || sdi_lrc=$?
      fi
      if [ "$sdi_lrc" -ne 0 ]; then
        echo "FAIL: cannot read the carry-over corpus -- the status lookup for '${tok}' exited ${sdi_lrc}: ${where}" >&2
        echo "      Exit 2 is a FAIL. Its output ('${st}') is not a verdict." >&2
        exit 2
      fi
      case "$st" in
        NOHEAD)
          echo "FAIL: scope_deferred_items id '${tok}' resolves to no '### ${tok}' heading in" >&2
          echo "      ${BACKLOG} or its archive. A deferred part that was never filed is lost." >&2
          SDI_RC=1 ;;
        NOSTATUS)
          echo "FAIL: '${tok}' in ${where} carries no status line (**Status:** OPEN at minimum)." >&2
          SDI_RC=1 ;;
        "S "*)
          st="${st#S }"; st="${st#"${st%%[![:space:]]*}"}"
          case "$st" in
            CLOSED*)
              echo "FAIL: scope_deferred_items id '${tok}' resolves to a CLOSED item in ${where}." >&2
              echo "      A part deferred at this sprint's ratification cannot already be closed." >&2
              SDI_RC=1 ;;
          esac ;;
        *)
          echo "FAIL: cannot read the carry-over corpus -- the status lookup for '${tok}' returned" >&2
          echo "      '${st}', which is no verdict: ${where}" >&2
          echo "      Exit 2 is a FAIL. Only 'S <status>' is a found item; anything else is refused." >&2
          exit 2 ;;
      esac
    done
    set +f
    if [ "$SDI_N" -eq 0 ]; then
      echo "FAIL: scope_deferred_items is an empty list; write 'none' when nothing was deferred." >&2
      SDI_RC=1
    fi
    say "deferred_items_checked: ${SDI_N}"
    [ "$SDI_RC" -eq 0 ] && say "PASS  scope_deferred_items: ${SDI_N} id(s), each a filed, not-CLOSED carry-over item."
  fi
fi

# =============================================================================
# ARM: locked scope -- a live DEFERRAL_REQUEST may not name an item the operator
# confirmed at Step 6.
# =============================================================================
# THE DEFECT. carry-over-evaluation.md section 4 lets the lead write a DEFERRAL_REQUEST,
# proceed with everything else, and leave review to the production validation checkpoint.
# Applied to an item the operator confirmed at route.md Step 6, that is a scope cut the
# operator first sees after the sprint shipped without it. Measured on the reference
# consumer's sprint 319: item 5 of a confirmed scope was deferred at 21:42Z, the next two
# operator questions did not mention it, and the operator found it two hours later.
#
# THE LOCKED SET IS DERIVED, NEVER DECLARED. Its members are every carry-over id the
# operator's own ask names (the hook-written entry `user_request_cite` resolves to) plus
# every `CO-S<sprint_id>-` id -- the items this sprint filed for its ask. The sprint-319
# item carried no id in the ask; it was filed as `CO-S319-...` by the evaluation that
# deferred it, so an ask-only join scores the motivating case clean. Either leg that cannot
# be read (no resolvable ask cite, no integer sprint_id) prints a SKIP line naming itself.
#
# THE ENTRIES ADJUDICATED. Every entry in the escalations file whose canonical status line
# (one OPENING its line, last one wins, as validate-escalation-status-vocabulary.sh reads
# it) is DEFERRAL_REQUEST, and whose header timestamp is at or after the hook's timestamp
# on the cited scope answer. An entry whose header carries no parseable timestamp, or a
# record with no answer timestamp (cite `none`), is adjudicated -- the fail-closed side.
# INLINE ENTRIES, read as that validator reads them: a line OPENING `**[ID]** Status: <TOKEN>`
# is an entry of its own (span to a blank line, a `#{2,3} ` header or the next inline line),
# keyed by ID, the LAST line carrying that ID winning, so every inline entry is judged at the
# end of the file. Its status is TOKEN; its timestamp is the enclosing `## ` header's (none
# when that header carries none: adjudicated); its ids are read from its own span only. The
# `## ` entry it sits in is read as before.
# A deferral the operator RESOLVED carries a terminal status and is not read: putting it
# to the operator (a Rule 12 HARD_BLOCK, which Check 2 blocks on) is the permitted path.
# An entry that names ANY id `scope_deferred_items` lists is a deferral the operator
# ratified at Step 6, and is not refused whatever else it names.
#
# HOW THE FALSE-POSITIVE SET WAS MEASURED. Driven over all 78 commits of the reference
# consumer whose snapshot carries `scope_confirmed` (sprints 305-319), each with that
# commit's own snapshot, answers, requests, escalations and backlog. The first cut refused
# 2 commits (both sprint 316, same two entries): the operator answered "Tiers 1-4, defer
# stretch" at Step 6, the lead listed CARRIER ids `CO-S316-DEFER-...` in
# scope_deferred_items, and each entry named both its carrier and the original
# `CO-S315-...` id the ask named -- so a per-id exclusion missed the original. Narrowed to
# the per-ENTRY ratification above: 0 refusals across the 78, and the s319 motivating entry
# at its filed status still refused. Earlier narrowing, measured on the same corpus: the
# time window opened at the NEWEST copy of the cited answer (opened at the earliest copy it
# refused 10 commits, sprints 309 and 315, all live deferrals from sprints 301 and 314 that
# predate the confirmation they were joined to) and the canonical-status read (prose quoting
# `DEFERRAL_REQUEST` inside a RESOLVED entry is not a status).
#
# RESIDUE, NAMED. (1) A confirmed item that never received a carry-over id and is named in
# a deferral only by prose ("item 5") is not joinable, and passes. (2) An entry that names
# a ratified deferred id beside a separate locked id passes whole.
ESC_FILE="$ESCALATIONS_PATH"
LS_RC=0
co_ids() { grep -o 'CO-S[0-9][0-9]*-[A-Z0-9-]*[A-Z0-9]' 2>/dev/null | awk '!seen[$0]++'; }
if [ -e "$ESC_FILE" ] && { [ ! -f "$ESC_FILE" ] || [ ! -r "$ESC_FILE" ]; }; then
  echo "FAIL: cannot read the escalations file -- not a readable regular file: $ESC_FILE" >&2
  exit 2
elif [ ! -f "$ESC_FILE" ]; then
  say "locked_scope_deferrals_scanned: 0 (no escalations file at ${ESC_FILE}; nothing deferred)"
else
  LS_SPRINT="$(field_of sprint_id "$SNAPSHOT")"
  case "$LS_SPRINT" in *[!0-9]* | "") LS_SPRINT="" ;; esac
  LS_REQ_CITE="$(field_of user_request_cite "$SNAPSHOT")"; LS_REQ_CITE="${LS_REQ_CITE#SHA256:}"
  LS_ASK_IDS=""
  # Each leg records whether it RAN, at the site that decides it, so the closing line can
  # name the legs that contributed and never claim the whole property after a SKIP. A cite
  # that is a hash but matches no entry in the requests file is a skipped leg, not a leg that
  # ran and found nothing; an entry that resolves and names no id (the sprint-319 ask) ran. A cite
  # that resolves only to a malformed entry is a skipped leg too, and the line says which it was.
  LS_ASK_LEG=skip; LS_ASK_WHY="no resolvable user_request_cite"
  if [ -f "$REQUESTS" ] && [ -n "$LS_REQ_CITE" ] && [ "$LS_REQ_CITE" != "none" ]; then
    LS_ASK="$(hist_rows "$REQUESTS" "$LS_REQ_CITE")" || hist_refuse "$REQUESTS"
    case "$LS_ASK" in
      FOUND*) LS_ASK_LEG=ran; LS_ASK_IDS="$(co_ids <<<"$LS_ASK")" ;;
      MALFORMED*) LS_ASK_WHY="user_request_cite names a malformed entry, whose text cannot be delimited" ;;
    esac
  fi
  if [ "$LS_ASK_LEG" = skip ]; then
    say "SKIP  locked-scope ask leg: ${LS_ASK_WHY} (cite '${LS_REQ_CITE:-absent}', requests"
    say "      ${REQUESTS}), so ids the operator's ask named are NOT joined; only CO-S<sprint_id>- ids are."
  fi
  [ -n "$LS_SPRINT" ] || say "SKIP  locked-scope sprint leg: the snapshot carries no integer sprint_id, so CO-S<N>- ids are NOT joined."
  LS_DEFERRED=" $(printf '%s' "${SDI_LIST:-}" | tr ',' ' ') "
  LS_FROM=""
  if [ "$CITE" != "none" ]; then
    # The NEWEST entry carrying the hash opens the window, as in the legacy join above. A
    # short answer recurs across sprints (`Confirmed`), and the earliest copy dates the window
    # months back: measured, that reading refused 10 of 78 commits on the reference consumer,
    # every one a deferral from an earlier sprint whose answer body the operator later repeated.
    LS_FROM="$(answer_ts)"
    case "$LS_FROM" in
      [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) ;;
      *) LS_FROM="" ;;
    esac
  fi
  # ONE awk pass over the escalations file. Both timestamps are fixed-width ISO-8601 UTC, so
  # they order lexically and no per-entry date fork is needed. The first version walked the
  # entries in a shell loop with a fork per body line and cost 18s on the reference
  # consumer's 5232-line pending.md against 0.1s for the rest of this validator.
  LS_OUT="$(LC_ALL=C awk -v from="$LS_FROM" -v sprint="$LS_SPRINT" -v deferred="$LS_DEFERRED" \
                         -v ask=" $(printf '%s' "$LS_ASK_IDS" | tr '\n' ' ') " '
    function judge1(h, stv, tsv, s,   id, hit, seen, ratified) {
      if (h == "" || stv != "DEFERRAL_REQUEST") return
      if (tsv != "" && from != "" && tsv < from) return
      n++; hit = ""; ratified = 0; split("", seen)
      while (match(s, /CO-S[0-9]+-[A-Z0-9-]*[A-Z0-9]/)) {
        id = substr(s, RSTART, RLENGTH); s = substr(s, RSTART + RLENGTH)
        if (id in seen) continue
        seen[id] = 1
        if (index(deferred, " " id " ")) ratified = 1
        if ((sprint != "" && index(id, "CO-S" sprint "-") == 1) || index(ask, " " id " ")) hit = hit " " id
      }
      if (hit != "" && !ratified) printf "HIT\t%s\t%s\n", h, hit
    }
    function judge() { judge1(hdr, st, ts, hdr "\n" body) }
    # INLINE ENTRY: see THE ENTRIES ADJUDICATED above. The span closes at a blank line, a
    # `#{2,3} ` header or the next inline line; no `next`, so the `## ` record reads as before.
    icur != "" && (/^[[:space:]]*$/ || /^#{2,3} / || /^\*\*\[[^]]*\]\*\*[[:space:]]+[Ss]tatus:/) { icur = "" }
    /^\*\*\[[^]]*\]\*\*[[:space:]]+[Ss]tatus:/ {
      iid = $0; sub(/^\*\*\[/, "", iid); sub(/\]\*\*.*$/, "", iid)
      s = $0; sub(/^\*\*\[[^]]*\]\*\*[[:space:]]+[Ss]tatus:[[:space:]]*/, "", s)
      itok = "(none)"
      if (match(s, /^[`*]*[A-Za-z_]+/)) { itok = substr(s, RSTART, RLENGTH); gsub(/[`*]/, "", itok) }
      if (!(iid in istat)) iord[++ni] = iid
      istat[iid] = itok; its[iid] = h2ts; ibody[iid] = ""; icur = iid
      iloc[iid] = FILENAME ":" NR " **[" iid "]**"
    }
    icur != "" { ibody[icur] = ibody[icur] $0 "\n" }
    /^#{2,3} / {
      judge(); hdr = $0; st = ""; body = ""; ts = ""
      if (match($0, /[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z/))
        ts = substr($0, RSTART, RLENGTH)
      if ($0 ~ /^## /) h2ts = ts
      next
    }
    hdr != "" && /^\*\*[Ss]tatus:\*\*/ {
      v = $0; sub(/^\*\*[Ss]tatus:\*\*[[:space:]]*/, "", v)
      if (match(v, /[A-Z_]+/)) st = substr(v, RSTART, RLENGTH)
    }
    hdr != "" { body = body $0 "\n" }
    END {
      judge()
      for (i = 1; i <= ni; i++) { k = iord[i]; judge1(iloc[k], istat[k], its[k], ibody[k]) }
      printf "N\t%d\n", n
    }' "$ESC_FILE")"
  LS_AWK_RC=$?
  LS_N="$(printf '%s\n' "$LS_OUT" | sed -n 's/^N	//p')"
  if [ "$LS_AWK_RC" -ne 0 ] || [ -z "$LS_N" ]; then
    echo "FAIL: cannot read the escalations file ${ESC_FILE} (awk exited ${LS_AWK_RC}, no count)." >&2
    echo "      Exit 2 is a FAIL: a deferral scan that did not run is not a clean one." >&2
    exit 2
  fi
  LS_BAD=0
  while IFS='	' read -r k h ids; do
    [ "$k" = HIT ] || continue
    LS_BAD=$((LS_BAD + 1))
    echo "FAIL: a live DEFERRAL_REQUEST defers an item the operator confirmed at Step 6:" >&2
    echo "      entry: ${h}" >&2
    echo "      locked id(s):${ids}" >&2
    echo "      carry-over-evaluation.md section 4: a confirmed item is never deferred by the" >&2
    echo "      lead. Put the deferral to the operator as a Rule 12 HARD_BLOCK and record the" >&2
    echo "      answer on this entry (RESOLVED with its Operator authorization line)." >&2
  done <<EOF
$LS_OUT
EOF
  say "locked_scope_deferrals_scanned: ${LS_N} (sprint ${LS_SPRINT:-unknown}; ask ids $(printf '%s\n' "$LS_ASK_IDS" | grep -c .); window from ${LS_FROM:-the start of the file})"
  # The closing line names the legs that ran. Only both legs running earns the full claim; a
  # skipped leg leaves part of the confirmed scope unjoined, and the line says which part.
  # The exit is the same in every branch: a SKIP is visible, never a refusal.
  LS_ASK_N="$(printf '%s\n' "$LS_ASK_IDS" | grep -c .)" || LS_ASK_N=0
  if [ "$LS_BAD" -gt 0 ]; then
    LS_RC=1
  elif [ "$LS_ASK_LEG" = ran ] && [ -n "$LS_SPRINT" ]; then
    say "PASS  no live DEFERRAL_REQUEST names a confirmed-scope item (ask leg: ${LS_ASK_N} id(s); sprint leg: CO-S${LS_SPRINT}- ids)."
  elif [ "$LS_ASK_LEG" = ran ]; then
    say "PARTIAL  locked-scope arm: only the ask leg ran (${LS_ASK_N} id(s)); the sprint leg was SKIPPED, so CO-S<N>- items are NOT checked."
  elif [ -n "$LS_SPRINT" ]; then
    say "PARTIAL  locked-scope arm: only the sprint leg ran (CO-S${LS_SPRINT}- ids); the ask leg was SKIPPED, so ids the operator's ask named are NOT checked."
  else
    say "SKIP  locked-scope arm: both legs SKIPPED; the locked set is empty and ${LS_N} live deferral(s) were scanned against nothing."
  fi
fi

[ "$LS_RC" -eq 1 ] && exit 1
exit "$SDI_RC"
}
# Executed, it runs; sourced, it has defined vscf_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vscf_main "$@"
