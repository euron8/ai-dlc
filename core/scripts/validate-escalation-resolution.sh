#!/usr/bin/env bash
# validate-escalation-resolution.sh -- an operator-gated HARD_BLOCK must not be marked
# RESOLVED by an operator who never spoke.
#
# WHY THIS EXISTS (v0.61.0). gate-validation.md Check 2 ("no unresolved HARD_BLOCKs") reads
# docs/escalations/pending.md and blocks on any HARD_BLOCK that is not RESOLVED. But "RESOLVED"
# was a token the LEAD writes, checked by nobody. A HARD_BLOCK exists precisely because the
# decision is the operator's (Rule 8 / Rule 11(a)); marking it RESOLVED asserts the operator
# adjudicated it. Nothing tied that assertion to a real operator message.
#
# Measured on the reference consumer's S290: during a window with ZERO operator messages, the
# lead authored six `## S290-* Lead (...)` escalation entries and flipped each to RESOLVED --
# "operator dispositions" the operator never made. The consumer's own carry-over-evaluation
# filed CO-S290-ESCALATION-SCHEMA-AND-CHECK2-VALIDATOR against exactly this gap. This is it.
#
# WHAT IT CHECKS. For each escalation entry in the CURRENT sprint whose Status is RESOLVED or
# OVERRIDDEN (the two operator-decision terminal states), the entry MUST carry an
# `Operator authorization:` CITATION -- an ISO timestamp plus a verbatim substring of the
# operator's own message -- and that substring must appear in a GENUINE operator message in the
# session transcript. Verification delegates to validate-steering-budget.sh --cite, THE
# genuine-operator predicate (shared with Rule 29 Check B and the convergence validator's F6),
# so there is one definition of "a real human said this", never several that can drift.
# The gate mode also verifies a SUPPRESSED entry's citation, in pending.md and in the sibling
# pending-archive.md, when its header names the current sprint OR validate-suppression-lifetime.sh
# lists it in force at this gate, whatever sprint its header names; the note above the parser
# carries that scope.
#
# SCOPE IS THE CURRENT SPRINT, and that is load-bearing. pending.md accumulates RESOLVED entries
# from many prior sprints, resolved in sessions this transcript never saw. Requiring a
# current-transcript citation for all of them would fail every gate on legacy data. The entry
# headers carry the sprint (`## S290-...`, `### HB-S290-...`), so we check only this sprint's
# resolutions -- the ones whose operator adjudication, if real, is in THIS transcript. The one
# widening is a SUPPRESSED entry still in force at this gate, whatever sprint it names: it still
# waives a FAIL, and its authorization is at most a few gates old (the note above the parser).
#
# DECIDED_AUTONOMOUSLY is deliberately NOT required to cite. It is the honest-attribution escape
# valve: a decision the lead genuinely made on its own is labeled as such (and Check 2 treats it
# as informational, non-blocking). The dishonest move this stops is claiming the OPERATOR decided.
#   THE RELABEL. An entry of this sprint that an earlier commit of the escalations file holds as
#   HARD_BLOCK and the working tree holds as DECIDED_AUTONOMOUSLY FAILs unless it carries a verified
#   `**Timed decision:**`. A header written twice is skipped, because the two entries cannot be told
#   apart; a shallow clone or a file with no history prints PENDING and fails nothing. Not seen: a
#   relabel before the entry's first commit, and a header edited together with its status.
#
# A TIMED DECISION is the alternative to the citation: `**Timed decision:** DP-<s>-<n>` names the
# decision the operator was shown and let pass. `timed-decision.sh verify` decides it, bound to the
# whole entry. An entry carrying both is judged by its citation alone.
#
# --any-authorized: THE SAME DEFINITION, ASKED WITHOUT A TRANSCRIPT. `core-paths.sh
# --audit-diff` offers the operator an escape hatch from the core-layer-immutability backstop,
# and until now it decided whether one had been granted with `grep -q 'Operator authorization:'`
# over the whole of pending.md. That is a SECOND definition of "the operator authorized this",
# and it had already drifted from this one in every direction that matters: it counts a line in
# the file preamble that belongs to no entry, a line inside an entry the lead resolved on its own
# authority (`DECIDED_AUTONOMOUSLY`, which escalations.md says needs no citation and is not an
# operator adjudication), and prose that merely SAYS the words. Measured on the reference
# consumer: of the 8 lines that satisfy the grep, one sits in the preamble, three are prose
# discussing the convention -- one of them the sentence "No `Operator authorization:` citation
# exists or is required for this status" -- and four are real fields, of which one is on a
# DECIDED_AUTONOMOUSLY entry. The negation of the thing satisfied the check for the thing.
#
# So the hatch now ASKS THIS SCRIPT, which owns the grammar, instead of restating a looser one.
# This mode answers the one question a caller with no transcript can answer: does this file
# carry at least one citation that is SHAPED like a citation and sits on an entry whose status
# says the operator, not the lead, decided? It does NOT claim the citation covers any particular
# change -- that is still the adjudicator's call, and --audit-diff still says so in its output.
#
# --transcript-dir: THE CORPUS THE CITATION ACTUALLY LIVES IN, and it takes precedence over
# --transcript. A sprint spans sessions; an escalation resolved on Monday is re-gated on Friday,
# and `transcript_path` is always the session ASKING permission -- never the one in which the
# operator spoke. Checking a single file therefore rejected adjudications the operator really
# made, and this arm fails CLOSED, so the rejection reads as an accusation: the entry is reported
# as the S290 fabrication and the gate stops. Supplying ground truth was strictly worse than
# supplying none, because a readable transcript merely LACKING the quote fails while an absent
# one at least names its own ignorance.
#
# MEASURED ON THE REFERENCE CONSUMER, not inferred. The gate invocation gate-validation.md
# specifies, run against the live pending.md at the current sprint with the newest session
# transcript, failed 4 of 4 operator-resolved HARD_BLOCKs. All four quotes are GENUINE -- a
# --dir scan of the 382-transcript corpus matches every one (control: an invented phrase
# NOMATCHes, so the scan discriminates). Three of the four are AskUserQuestion option labels,
# which is the shape a real adjudication takes when the lead offers choices.
#
# This is the same defect validate-adversarial-convergence.sh carries a dir arm for, in the
# sibling that shares its citation predicate. Fixing one and not the other left the deadlock
# reachable through the other door.
#
# USAGE
#   validate-escalation-resolution.sh --escalations <pending.md> --sprint <N> [--transcript PATH]
#   validate-escalation-resolution.sh --escalations <pending.md> --sprint <N> [--transcript-dir DIR]
#   validate-escalation-resolution.sh --any-authorized <pending.md>
#   validate-escalation-resolution.sh --any-authorized <pending.md> --timed-release <KIND> --timed-target <T>... [--pending P]...
#   (a timed entry answers --any-authorized only under --timed-release, the kind and targets of
#   timed-decision.sh; without it a timed entry is not counted)
#   (gate-validation.md Check 2 requires --transcript-dir at its call site; --transcript
#   alone is the degraded form this tool accepts for a corpus with no readable JSONL)
#
# EXIT
#   0  every entry in scope (current-sprint RESOLVED/OVERRIDDEN/SUPPRESSED, and every in-force
#      SUPPRESSED) cites a verified operator message (or none are in scope); --any-authorized: at
#      least one well-formed citation on a terminal entry
#   1  an entry in scope cites no genuine operator message, or omits the citation, or
#      (gate mode) no transcript was provided to verify against; --any-authorized: no entry in
#      the file carries a well-formed operator citation
#   2  bad arguments / (gate mode) an escalations path that exists but is not a regular
#      file, or could not be read, or the in-force set was owed and could not be read (the
#      sibling validate-suppression-lifetime.sh absent or refusing) -- `REFUSED:` on stderr
ver_main() {
set -u

# A DIRECTORY IS NOT A CORPUS. `-d` answers whether the path EXISTS, never whether it holds
# any ground truth. With nothing to search, the message below reports the operator as having
# said nothing — an accusation, where the true state is that the gate had no corpus. The
# corpus reader selects `*.jsonl` (`validate-steering-budget.sh:427`), so a directory holding
# only sidecar files is exactly as blind as an empty one and this counts what that reader
# would count. Failing here falls through to the single-file branch. This predicate is
# byte-identical in `validate-adversarial-convergence.sh`, `validate-gate-adjudication.sh`
# and `core/hooks/ai-dlc-gate-remediation-guard.sh`; invariant I92 holds the four copies to
# one text and refuses a fifth.
steer_dir_has_transcript() { # $1 dir -> 0 if it holds a readable *.jsonl
  [ -n "${1:-}" ] && [ -d "$1" ] || return 1
  for _sdht in "$1"/*.jsonl; do
    [ -r "$_sdht" ] && return 0
  done
  return 1
}

# THE CITED SUBSTRING IS A FIELD, NOT A LINE, AND A GREEDY REGEX READS THE WRONG HALF OF IT.
# This used to be `sed -n 's/.*"\(.*\)".*/\1/p'`, whose leading `.*` is GREEDY, so the capture
# is whatever sits between the LAST opening quote and the last quote on the line. Both of its
# failure directions are wrong and the second is a bypass of the fabrication this script exists
# to stop. Measured with this script against one frozen transcript corpus, the same two quotes
# with only their ORDER swapped:
#     "<genuine operator words>" / "<invented>"  -> exit 1, accusing the lead of S290
#     "<invented>" / "<genuine operator words>"  -> exit 0, ACCEPTED
# so an invented operator disposition notarized whenever any genuine operator substring trailed
# it. On an ODD quote count the capture is the CONNECTIVE BETWEEN two quotes: the reference
# consumer's own `"1. RETIRE" and "This work was already done in` captured ` and `, five
# characters, and failed as "too short" while naming none of the operator's words.
#
# A citation is also routinely MULTI-LINE -- the producing awk is line-oriented, so the closing
# quote sits on a line it never reads -- and the old fallback then kept the opening `"` inside
# the needle, which no operator message contains. Six of the reference consumer's 106
# reader-parsed citations are that shape.
#
# So: read the field as SEGMENTS. The first segment long enough to verify is the citation; an
# unterminated trailing quote yields its tail, because that is operator text and not a stray.
# Measured over those 106, one entry each, against one frozen corpus: 33 FAIL before, 31 after,
# the two that moved are both the multi-line shape, and NO row moved from pass to fail. What
# this does NOT do is notarize a SECOND quoted segment beside a verified one -- the field has
# always carried free prose after the quote, so that residue is the grammar's, not this
# parser's. A conjunction over every segment was built and scored and produced a byte-identical
# fail set on that corpus.
#
# SAY WHICH SET A NUMBER WAS TAKEN OVER, because two right answers differ by a factor here.
# **106 is what the READER parses** -- the FIRST authorization line of each RESOLVED/OVERRIDDEN
# entry, which is all `flush()` above ever emits -- taken over the 713 distinct blobs of the
# reference consumer's `pending.md` and `pending-archive.md`. Every auth line on a terminal
# entry is 110; every auth line ANYWHERE in those two files is **129, of which 15 are not the
# clean two-quote shape**. A second hand measured 129 and was right about a different question.
# The three narrowings were computed in one invocation over one blob set so only the narrowing
# varies.
#
# AND THE POPULATION EXCLUDED THE OTHER TWO READERS' OWN CORPORA.
# `validate-adversarial-convergence.sh` parses this same field out of `*-resolution-p<N>.md`,
# and on the reference consumer that corpus holds 28 citations, 4 of them not two-quote. The
# needle moves on 3, all 24 clean ones are unmoved, and one CITATION goes NOMATCH -> MATCH: a
# genuine `"Route A (Recommended)"` operator answer whose LAST quoted segment is the file
# quoting its own closure line, so the greedy capture asked the transcript for a sentence the
# file wrote about itself.
#
# THAT IS A CLAIM ABOUT THE CITATION DECISION AND NOT ABOUT THE SHIPPING VERDICT, AND THE
# DIFFERENCE WAS FOUND BY DRIVING THE VALIDATOR RATHER THAN ITS PREDICATE. On that record F6
# is never reached: arm A fails first because the provenance block declares no `verdict:`, so
# both builds exit 1 with byte-identical output (control: the two builds differ). The false
# accusation is LATENT there, not live. Isolating a predicate and reading a movement its own
# control flow never reaches is the mirror of this repo's rule that a defect in the CALLER
# stays invisible when you isolate the subject.
cite_segments() { # $1 authline -> one quoted segment per line
  printf '%s\n' "$1" | LC_ALL=C awk '
    { n = split($0, p, /"/)
      # split on `"` yields quotecount+1 fields, and the inside-quote ones are the EVEN
      # indices. An odd quote count leaves the final field unterminated; it is even-indexed
      # too, so one loop covers both shapes.
      for (i = 2; i <= n; i += 2) if (p[i] != "") print p[i] }'
}

# The first segment long enough to be verifiable, or empty. Callers fall back to the whole
# post-`|` remainder, which is what a citation carrying no quote at all leaves them.
# The quote as `validate-steering-budget.sh --cite` measures it: every run of ECMAScript `\s`
# whitespace one space, the ends trimmed. The 12-character floor is measured on THIS, never on
# the raw bytes -- a raw `${#quote}` scored `"          yes"` as 13 and twelve spaces as 12, and
# the predicate then matched 3 characters and the empty string against any operator turn. The
# predicate owns the floor and refuses a short needle itself (NOMATCH-SHORT); a caller's check
# is the message, and for `--any-authorized`, which never calls the predicate, the whole check.
#
# THE SET IS NODE'S, RENDERED AS UTF-8 BYTE SEQUENCES, because bash cannot run the predicate's
# regex without a node fork per segment and `[[:space:]]` under LC_ALL=C is ASCII only: an NBSP-
# or U+2000-padded `yes` counted AUTHORIZED. The non-ASCII members are U+00A0, U+1680,
# U+2000-U+200A, U+2028, U+2029, U+202F, U+205F, U+3000 and U+FEFF. Invariant I120 derives the
# set from node and drives this body against every member and against the near-misses node
# excludes (U+0085, U+180E, U+200B), so the rendering cannot drift from the definition silently.
cite_norm() { # $1 text -> ECMAScript-\s runs collapsed to one space, ends trimmed
  printf '%s' "$1" | LC_ALL=C awk '
    { s = s (NR > 1 ? " " : "") $0 }
    END {
      gsub("\302\240|\341\232\200|\342\200[\200-\212]|\342\200\250|\342\200\251|\342\200\257|\342\201\237|\343\200\200|\357\273\277", " ", s)
      gsub("[ \t\013\014\015]+", " ", s)
      sub("^ ", "", s); sub(" $", "", s)
      printf "%s", s }'
}

# The length the predicate's floor reads: UTF-16 code units, which is JavaScript's `.length`.
# `${#}` is neither -- bytes under LC_ALL=C, characters under a UTF-8 locale -- so a six-letter
# accented quote was 12 to one caller and 6 to the predicate. Every byte that is not a UTF-8
# continuation byte starts one character, and a four-byte lead starts one that JS counts twice.
cite_nlen() { # $1 text -> length in UTF-16 code units
  local LC_ALL=C _cn_t="$1" _cn_n=0 _cn_p _cn_c _cn_a
  while [ -n "$_cn_t" ]; do
    _cn_p="${_cn_t:0:256}"; _cn_t="${_cn_t:256}"
    _cn_c="${_cn_p//[$'\200'-$'\277']/}"; _cn_a="${_cn_p//[!$'\360'-$'\367']/}"
    _cn_n=$((_cn_n + ${#_cn_c} + ${#_cn_a}))
  done
  printf '%s' "$_cn_n"
}

cite_quote() { # $1 authline
  _cq_segs="$(cite_segments "$1")"
  [ -n "$_cq_segs" ] || _cq_segs="$(printf '%s' "${1#*|}" | sed 's/^[[:space:]]*//; s/[[:space:]]*$//')"
  _cq_pick=""
  _cq_long=""
  while IFS= read -r _cq_seg; do
    [ "${#_cq_seg}" -gt "${#_cq_long}" ] && _cq_long="$_cq_seg"
    _cq_n="$(cite_nlen "$(cite_norm "$_cq_seg")")"
    [ "$_cq_n" -ge 12 ] || continue
    [ -n "$_cq_pick" ] || _cq_pick="$_cq_seg"
  done <<CITEEOF
$_cq_segs
CITEEOF
  # Nothing verifiable. Name the LONGEST segment anyway, so the "too short" message quotes
  # something the reader can find in the file instead of a fragment between two quotes.
  [ -n "$_cq_pick" ] || _cq_pick="$_cq_long"
  printf '%s' "$_cq_pick"
}

# The citation's own TIMESTAMP -- the `<ISO ts>` half of `<ISO ts> | "<verbatim quote>"`, which
# is what says WHEN the record claims the operator spoke. Without it the --cite corpus is the
# project's entire session history, and any twelve-character phrase the operator ever typed
# verifies a citation filed today; the sibling prints `MATCH <ts>` and every caller sent it to
# /dev/null, so the one output that could have refuted the claim was the one nobody read.
# Callers pass it as `--authorized-at`, and the sibling owns the tolerance.
#
# EMPTY WHEN THE FIELD CARRIES NO PARSEABLE TIMESTAMP, and the caller then passes no bound and
# gets the unbounded answer. The grammar of this field is enforced elsewhere and not every
# producer requires the timestamp -- on the reference consumer 1 of 26 authorization rows is
# written `2026-08-26, this session, verbatim: "..."` and cites a real operator turn. Refusing
# that row here would fail a genuine citation for a reason that is not about whether the
# operator spoke, which is a check that wedges live work.
cite_ts() { # $1 authline
  printf '%s\n' "$1" | LC_ALL=C awk '
    got { next }
    { if (match($0, /[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-][0-9]{2}:?[0-9]{2})?/)) {
        printf "%s", substr($0, RSTART, RLENGTH); got = 1 } }'
}

ESCALATIONS=""
SPRINT=""
TRANSCRIPT=""
TRANSCRIPT_DIR=""
ANY_AUTHORIZED=0
TIMED_RELEASE=""; TIMED_TARGETS=""; TIMED_PENDING=""
# EVERY PASS OF THIS LOOP CONSUMES AN ARGUMENT, OR THE RUN REFUSES. Each flag below takes a value
# and leaves with `shift 2`; with the flag as the LAST argument there is one positional left, and
# bash's `shift 2` then changes nothing and returns 1 without stopping the script. `$#` never
# drops, and the loop re-reads the same flag forever at 100% CPU. Observed on the reference
# consumer's pending.md, base build, `--escalations <f> --sprint 322 --any-authorized`: 12+
# minutes at full CPU and no output; reproduced as an xtrace that repeats the dispatch until a
# file-size cap kills it. It is non-termination keyed on the ARGUMENT LIST, not on the input's
# size: the same file with a value after the flag finishes at once. The guard
# compares the count before and after the dispatch, so it holds for every flag that takes a value,
# including one added later, and it never reads the value -- `--transcript ""` stays legal.
# It sits OUTSIDE the MODE_DISPATCH markers, which I53 parses as the list of modes.
while [ $# -gt 0 ]; do
  _argc=$#
  case "$1" in
# MODE_DISPATCH_BEGIN
    --escalations) ESCALATIONS="${2:-}"; shift 2 ;;
    --sprint)      SPRINT="${2:-}"; shift 2 ;;
    --transcript)  TRANSCRIPT="${2:-}"; shift 2 ;;
    --transcript-dir) TRANSCRIPT_DIR="${2:-}"; shift 2 ;;
    --any-authorized) ANY_AUTHORIZED=1; ESCALATIONS="${2:-}"; shift 2 ;;
    --timed-release) TIMED_RELEASE="${2:-}"; shift 2 ;;
    --timed-target) TIMED_TARGETS="$TIMED_TARGETS${TIMED_TARGETS:+$'\n'}${2:-}"; shift 2 ;;
    --pending) TIMED_PENDING="$TIMED_PENDING${TIMED_PENDING:+$'\n'}${2:-}"; shift 2 ;;
# MODE_DISPATCH_END
    -h|--help)     sed -n '2,40p' "${BASH_SOURCE[0]}"; exit 0 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
  [ $# -lt "$_argc" ] || { echo "REFUSED: $1 needs a value and none follows it; nothing was examined." >&2; exit 2; }
done

# The sibling steering-budget validator owns THE genuine-operator predicate (--cite). Resolve it
# relative to $0 so this works in the distribution (core/scripts/) and the consumer (scripts/).
STEER_SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/validate-steering-budget.sh"

if [ "$ANY_AUTHORIZED" -eq 1 ]; then
  [ -n "$ESCALATIONS" ] || { echo "FAIL: --any-authorized <pending.md> needs a path" >&2; exit 2; }
  # An absent file is a clean state for the gate mode above and the OPPOSITE here: no file is no
  # citation, and a caller asking "was this authorized?" must not read "nothing to check" as yes.
  [ -f "$ESCALATIONS" ] || { echo "NONE: no escalations file ($ESCALATIONS), so no operator citation exists."; exit 1; }
  SPRINT_NUM=""
  # The archive is never read here: this mode asks about the ONE file its caller named.
  ESC_MAIN="$ESCALATIONS"; ESC_ARCH=/dev/null
else
  if [ -z "$ESCALATIONS" ] || [ -z "$SPRINT" ]; then
    echo "FAIL: --escalations <pending.md> and --sprint <N> are required" >&2
    exit 2
  fi
  # A path that EXISTS but is not a regular file is not the absent state: a directory, a
  # fifo or a dangling symlink fails `-f` and would take the no-file branch below, whose
  # line Check 2a reads as a pass. `-L` beside `-e` because a dangling symlink fails `-e`.
  if { [ -e "$ESCALATIONS" ] || [ -L "$ESCALATIONS" ]; } && [ ! -f "$ESCALATIONS" ]; then
    echo "REFUSED: escalations path $ESCALATIONS exists but is not a regular file; nothing was examined." >&2
    exit 2
  fi
  # THE SIBLING ARCHIVE IS READ FOR ITS CURRENT-SPRINT SUPPRESSED ENTRIES (see the SUPPRESSED note
  # at the parser below). It is resolved HERE, above the absent- and empty-file exits, because a
  # fabricated waiver written straight into the archive beside an empty or absent pending.md must
  # not exit through `EXAMINED NOTHING` before the archive is read. An archive that exists and
  # cannot be read refuses, for the reason the escalations file does: a skipped read reads as clean.
  ESC_ARCH="$(dirname "$ESCALATIONS")/pending-archive.md"
  if { [ -e "$ESC_ARCH" ] || [ -L "$ESC_ARCH" ]; } && { [ ! -f "$ESC_ARCH" ] || [ ! -r "$ESC_ARCH" ]; }; then
    echo "REFUSED: escalation archive $ESC_ARCH exists but is not a readable regular file; nothing was examined." >&2
    exit 2
  fi
  [ -f "$ESC_ARCH" ] || ESC_ARCH=/dev/null
  # No escalations file is a legitimate clean state -- nothing to adjudicate.
  [ -f "$ESCALATIONS" ] || [ "$ESC_ARCH" != /dev/null ] || { echo "OK: EXAMINED NOTHING — no escalations file ($ESCALATIONS); nothing to check."; exit 0; }
  # A FILE THAT EXISTS AND HOLDS NO NON-WHITESPACE BYTE IS THE ABSENT STATE, AND SAYS SO. It
  # used to fall through to the parser, parse zero records, and print the ordinary
  # "no S<N> ... requires an operator citation" line -- a verdict over entries when there were
  # no entries, byte-identical to a file full of legacy resolutions.
  #
  # THE PREDICATE IS THE BYTES, NOT THE RECORD COUNT, AND THAT WAS MEASURED. On the reference
  # consumer 41 of 891 versions of pending.md parse to zero records, and some of those hold
  # live entries in a shape this parser cannot read; "zero parsed records" would relabel a
  # grammar failure as nothing having been there. None of the 891 is empty or
  # whitespace-only. `grep` exits 1 only when it READ the file and found nothing; an
  # unreadable file exits 2 and REFUSES (exit 2, `REFUSED:` on stderr). It used to fall
  # through, the parser's read failure was swallowed, and the run printed the ordinary
  # "no S<N> ... requires an operator citation" line over a file nobody read. Unreadable is
  # the mode bit AND the status together, so a caller that CAN read a mode-000 file is not
  # refused on the bit alone.
  #
  # BELOW THE --any-authorized SPLIT, deliberately. There an empty file is no citation and
  # must stay `NONE:` / exit 1; a check hoisted above the split would answer "authorized".
  # An absent pending.md reaches here only beside an archive, and is read as /dev/null.
  ESC_MAIN="$ESCALATIONS"
  [ -f "$ESCALATIONS" ] || ESC_MAIN=/dev/null
  grep -q '[^[:space:]]' "$ESC_MAIN" 2>/dev/null
  ESC_BLANK_RC=$?
  if [ "$ESC_BLANK_RC" -eq 1 ]; then
    [ "$ESC_ARCH" != /dev/null ] || { echo "OK: EXAMINED NOTHING — escalations file present but empty ($ESCALATIONS); nothing to check."; exit 0; }
  fi
  if [ "$ESC_BLANK_RC" -gt 1 ]; then
    if [ ! -r "$ESCALATIONS" ]; then
      echo "REFUSED: escalations file $ESCALATIONS could not be read; nothing was examined." >&2
    else
      echo "REFUSED: reading escalations file $ESCALATIONS failed (grep exited $ESC_BLANK_RC); nothing was examined." >&2
    fi
    exit 2
  fi

  # Normalize the sprint token: accept "290" or "S290".
  SPRINT_NUM="$(printf '%s' "$SPRINT" | tr -cd '0-9')"
  [ -n "$SPRINT_NUM" ] || { echo "FAIL: --sprint must contain a number (got '$SPRINT')" >&2; exit 2; }
fi

# Split pending.md into entries and, for each CURRENT-SPRINT entry whose Status is RESOLVED or
# OVERRIDDEN, emit one TAB-separated record:
#   <header>\t<STATUS>\t<decision-question-or-__NODQ__>\t<timed-decision-id-or-__NOTIMED__>\t<auth-line-or-__MISSING__>.
# The auth line is whatever follows an "Operator authorization:" (or "operator_authorization:")
# label, verbatim, so bash can parse the timestamp + quoted substring exactly as F6 does.
#
# THE DECISION/QUESTION FIELD IS NEVER EMPTY, AND THAT IS LOAD-BEARING. Tab is IFS whitespace, so
# bash 3.2's `read` merges a run of tabs: `H<TAB>RESOLVED<TAB><TAB>AUTH` reads as three fields and
# the auth text lands in the third variable, leaving the fourth empty -- every entry with no
# Decision/Question line would then read as carrying no citation. An absent or empty value is
# written as the sentinel `__NODQ__`, and a tab inside the text is written as a space. The value
# is read only by the lead-interpretation rule below; the auth field is last so it keeps any tab
# it carries, exactly as before. The HEADER is written with its tabs as spaces for the same
# reason: a tab in a `## ` line otherwise shifts every later field one variable right, so the
# auth variable reads `dq<TAB>auth` and the quote cited is the Decision/Question text. Status
# cannot carry a tab (it is `[A-Z_]+`), so these two replacements are the whole set.
#
# A CURRENT-SPRINT SUPPRESSED ENTRY IS VERIFIED TOO, IN THE GATE MODE ONLY. Its
# `**Operator authorization:**` line has the RESOLVED/OVERRIDDEN grammar (escalations.md), and
# for a check whose enforcement-map `adjudication` is `script` nothing else verifies it: Check 26
# reads only `adjudication: llm` checks, and the remediation guard's arm 7b runs on an edit, not
# at a gate. So the waiver that lets Check 2 pass a failing script check was an unverified quote.
# `--any-authorized` stays RESOLVED/OVERRIDDEN only: core-paths.sh asks it whether the OPERATOR
# DECIDED something, and a suppression is not that decision (the `anyauth != 1` conjunct).
#
# THE SIBLING `pending-archive.md` IS READ FOR SUPPRESSED ENTRIES ONLY, because an archived
# in-force waiver acquits like a live one at the suppression-lifetime gate (BL-961), so a fabricated entry
# written straight into the archive must not bypass this check. Its RESOLVED/OVERRIDDEN entries
# were gated in the sprint that archived them and stay out of scope.
#
# HOW THE FALSE-POSITIVE SET REACHED ZERO, measured on byte copies of the reference consumer's
# pending.md and pending-archive.md against its 153-transcript corpus. With every SUPPRESSED
# entry in scope regardless of sprint, 17 of pending.md's 23 FAIL, and all 17 are authorized
# 2026-08-10..2026-09-05, before the corpus's earliest transcript (2026-10-07): the operator's
# words are gone from the corpus, not missing from the operator. Scoped to the current sprint by
# header, as the RESOLVED/OVERRIDDEN check already is, the gate run at --sprint 322 checks 6
# (4 RESOLVED/OVERRIDDEN, 1 SUPPRESSED in pending.md, 1 in the archive), rc 0, FP set empty.
#
# THE SCOPE IS A UNION, AND (c) CLOSED THE TWO GAPS THE HEADER SCOPE LEFT (BL-960, operator ruling
# (c)). A header carrying no sprint token was never in scope (`## story-2.2 [lead] ...`), and a
# previous sprint's SUPPRESSED entry still in force at this gate was not verified -- yet each could
# waive a FAIL_WAIVED row, because validate-suppression-lifetime.sh does not filter by sprint. The
# gate mode now checks (i) every entry whose header names THIS sprint, unchanged, and (ii) every
# SUPPRESSED entry that sibling LISTS in force (`--waivers`, its SUPPRESSED rows, joined on the waiver
# key: the header without `## `/`### `, trailing whitespace stripped), in pending.md and in the
# archive, whatever sprint its header names. The in-force predicate is the sibling's own
# (sl_in_force), asked with this gate's own inputs: the same script beside this one, the same
# --escalations path Check 2 passes it, and its own default resolution of gate-metrics.jsonl and the
# enforcement map, which Check 2 already trusts to grant passage -- so no new trust root, and no
# call cycle (the sibling never invokes this script). A state that moves an entry OUT of the
# in-force set moves it out of what the sibling acquits too: with no metrics file it lists nothing
# and waives nothing. For the archive the set is a SUPERSET of what its section 6c acquits (that
# also needs a FAIL_WAIVED row naming the entry, its own target, and no superseder): it checks more,
# never less. The sibling's citation field is NOT re-parsed here; the key selects the entry and this
# parser reads the citation, so the quoted-segment parser gains no copy.
#
# THE SIBLING IS ASKED ONLY WHEN IT COULD ANSWER: a probe pass (probe=1) names each file holding an
# entry that carries a `**Suppresses:**` line (the sibling's own field regex, matched anywhere),
# and an in-force entry always carries one. No such entry, no call. Owed and unanswerable -- the
# sibling absent, or exiting non-zero -- REFUSES (exit 2): a skipped read reads as clean.
# THE PROBE COVERS HEADER-SCOPE ENTRIES TOO, because the two scripts do not read a status alike:
# this parser takes `**Status:**` only at line start, and the sibling falls back to a mid-line
# mention. A current-sprint entry written `- **Status:** SUPPRESSED` read here as no status (out of
# scope) while the sibling listed it in force and it waived a FAIL_WAIVED row, so a probe owed only
# outside the header scope let a fabricated current-sprint waiver through with rc 0. Each entry is
# still one record: the in-force join only decides whether it is emitted and under which status.
#
# HOW THE NEW SCOPE'S FALSE-POSITIVE SET WAS MEASURED, on a file:// clone of the reference
# consumer at 19b4b327f against its 156-transcript corpus (oldest 2026-10-07). At HEAD the
# in-force population is 1, and it names the current sprint (S322): off-sprint 0, no-sprint 0.
# Replayed over 246 distinct (file, metrics, map) blob states of its history, with each state's
# commit time as --now, 20 distinct (file, key) entries were ever in force; classified against the
# sprint of the first gate recorded after each state (the gate that reads it), 18 are outside the
# header scope: 15 a previous sprint's entry in pending.md, 1 in the archive, 2 with no sprint
# token. 17 are authorized 2026-08-10..2026-09-06, before the corpus's oldest transcript, and FAIL
# against it today (corpus retention, not the predicate: the longest any entry stayed in force
# after its authorization was 15.9 days);
# the 1 authorized inside the corpus horizon (S320's, read at S321's first gate) verifies. FP set
# inside the horizon: 0 of 1. Driven end to end at real states: S321's first gate checks 1 more
# entry than the header scope did, rc 0; the S306 state FAILs on 16 pre-horizon entries.
er_records() { # $1 probe (1 = name the files owing the in-force set) -> records on stdout
awk -v sprint="$SPRINT_NUM" -v anyauth="$ANY_AUTHORIZED" -v probe="$1" '
  function ekey(h,   x) {
    x = h
    if (!sub(/^### /, "", x)) sub(/^## /, "", x)
    sub(/[[:space:]]+$/, "", x)
    return x
  }
  BEGIN {
    n = split(ENVIRON["ER_INF_P"], t, "\n"); for (i = 1; i <= n; i++) if (t[i] != "") infp[t[i]] = 1
    n = split(ENVIRON["ER_INF_A"], t, "\n"); for (i = 1; i <= n; i++) if (t[i] != "") infa[t[i]] = 1
  }
  function flush(   hs, inf, st) {
    if (header == "") return
    hs = (header ~ ("[Ss]" sprint "([^0-9]|$)"))
    # probe 2: the current-sprint DECIDED_AUTONOMOUSLY entries, for the relabel check.
    if (probe == 2) { if (hs && harch == 0 && status == "DECIDED_AUTONOMOUSLY") print (timed == "" ? "-" : timed) "\t" header; return }
    if (probe == 1) {
      if (anyauth != 1 && hassupp && !(harch in owed)) { owed[harch] = 1; print (harch == 1 ? "A" : "P") }
      return
    }
    # In force at this gate by the sibling, whatever its header names and whatever status this
    # parser read: the sibling classified it SUPPRESSED, and that is the status it waives under.
    inf = (anyauth != 1 && ((harch == 0 && (ekey(header) in infp)) || (harch == 1 && (ekey(header) in infa))))
    st = (inf ? "SUPPRESSED" : status)
    if (!inf) {
    if (status != "RESOLVED" && status != "OVERRIDDEN" && !(status == "SUPPRESSED" && anyauth != 1)) return
    # The archive contributes its SUPPRESSED entries only; its RESOLVED/OVERRIDDEN ones were
    # gated in the sprint that archived them.
    if (harch == 1 && status != "SUPPRESSED") return
    # --any-authorized asks about the FILE, so every terminal entry is in scope. The gate mode is
    # in scope only if the header names THIS sprint (S<N> not followed by another digit).
    if (!(anyauth == 1 || hs)) return
    }
      hh = header
      gsub(/\t/, " ", hh)
      printf "%s\t%s\t%s\t%s\t%s\n", hh, st, (dq == "" ? "__NODQ__" : dq), (timed == "" || auth != "" ? "__NOTIMED__" : timed), (auth == "" ? "__MISSING__" : auth)
  }
  # A FILE BOUNDARY ENDS AN ENTRY: the last entry of pending.md must not absorb the archive lines
  # that precede its first header, and it keeps the origin it was read under.
  FNR == 1 { flush(); header = "" }
  /^#{2,3} / {
    flush()
    header = $0; status = ""; auth = ""; timed = ""; dq = ""; gotdq = 0; hassupp = 0; harch = inarch
    next
  }
  /\*\*Suppresses:\*\*/ { hassupp = 1 }
  # Status token: first ALL-CAPS word after the label.
  /^\*\*[Ss]tatus:\*\*/ {
    s = $0
    sub(/^\*\*[Ss]tatus:\*\*[[:space:]]*/, "", s)
    if (match(s, /[A-Z_]+/)) status = substr(s, RSTART, RLENGTH)
    next
  }
  # Operator-authorization citation line (with or without ** markdown, _ or space).
  #
  # THE LABEL MUST OPEN THE LINE. escalations.md writes this as a FIELD of an entry, beside
  # **Status:** and **Context:**, and a field is the thing at the start of its own line. This
  # test used to be "the label appears anywhere on the line", which also matched an entry
  # discussing the convention in prose -- including, on the reference consumer, a sentence
  # reading "No `Operator authorization:` citation exists or is required for this status."
  # A body that says a citation does not exist is not a citation. Leading blockquote, list and
  # emphasis markers are stripped first so `> `, `- ` and `**` spellings all still count.
  {
    lbl = $0
    gsub(/^[[:space:]>*_-]+/, "", lbl)
  }
  tolower(lbl) ~ /^operator[_ ]authorization:/ {
    a = $0
    sub(/^[^:]*:[[:space:]]*/, "", a)
    if (auth == "") auth = a
    next
  }
  /^\*\*Timed decision:\*\*/ {
    if (timed == "" && match($0, /DP-[0-9]+-[0-9]+/)) timed = substr($0, RSTART, RLENGTH)
    next
  }
  # The Decision/Question field, line-leading like the auth label. The first one counts. The
  # value loses the label and then any leading emphasis or space the label left behind.
  tolower(lbl) ~ /^decision\/question:/ {
    if (gotdq) next
    gotdq = 1
    d = lbl
    sub(/^[^:]*:/, "", d)
    sub(/^[*_[:space:]]+/, "", d)
    gsub(/\t/, " ", d)
    dq = d
    next
  }
  END { flush() }
' inarch=0 "$ESC_MAIN" inarch=1 "$ESC_ARCH"
}

# The in-force set, owed only where the probe named a file (see the scope note above).
ER_INF_P=""; ER_INF_A=""
if [ "$ANY_AUTHORIZED" -ne 1 ]; then
  ER_OWED="$(er_records 1)"
  if [ -n "$ER_OWED" ]; then
    SUPP_SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/validate-suppression-lifetime.sh"
    for ER_SIDE in P A; do
      case "$ER_OWED" in *"$ER_SIDE"*) ;; *) continue ;; esac
      ER_F="$ESCALATIONS"; [ "$ER_SIDE" = A ] && ER_F="$ESC_ARCH"
      # rc and stdout only: in this mode the sibling reports malformed entries on stderr at exit 0.
      # An ABSENT sibling is this same branch (bash exits 127), never a separate guard.
      ER_ROWS="$( ( bash "$SUPP_SCRIPT" --waivers --escalations "$ER_F" 2>/dev/null ) )"
      ER_RC=$?
      if [ "$ER_RC" -ne 0 ]; then
        echo "REFUSED: an entry in $ER_F carries **Suppresses:**, and" >&2
        echo "         $SUPP_SCRIPT --waivers, which says whether it is in force at this gate," >&2
        echo "         exited $ER_RC (127: it is not installed beside this script); nothing was verified." >&2
        exit 2
      fi
      ER_KEYS="$(printf '%s\n' "$ER_ROWS" | awk -F '\t' '$1 == "SUPPRESSED" { k = $6; for (i = 7; i <= NF; i++) k = k "\t" $i; print k }')"
      if [ "$ER_SIDE" = P ]; then ER_INF_P="$ER_KEYS"; else ER_INF_A="$ER_KEYS"; fi
    done
  fi
fi
export ER_INF_P ER_INF_A
RECORDS="$(er_records 0)"

# er_timed <DP id> <KIND> <target>... -> timed-decision.sh's answer in ET_OUT, its exit as status. The
# corpus is the one this run was given; the entry is read from the files this run was given.
TIMED_SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/timed-decision.sh"
er_timed() {
  local dp="$1" p; shift
  ET_OUT="timed-decision.sh is not beside this script. Reinstall ai-dlc."
  [ -f "$TIMED_SCRIPT" ] || return 3
  set -- "$dp" --release "$@"
  if steer_dir_has_transcript "$TRANSCRIPT_DIR"; then set -- "$@" --dir "$TRANSCRIPT_DIR"
  elif [ -n "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ]; then set -- "$@" --transcript "$TRANSCRIPT"; fi
  if [ -n "$TIMED_PENDING" ]; then
    while IFS= read -r p; do set -- "$@" --pending "$p"; done <<<"$TIMED_PENDING"
  else
    set -- "$@" --pending "$ESC_MAIN"
    [ "$ESC_ARCH" = /dev/null ] || set -- "$@" --pending "$ESC_ARCH"
  fi
  ET_OUT="$( ( bash "$TIMED_SCRIPT" verify "$@" 2>&1 ) )" || return $?
  case "$ET_OUT" in *$'\n'"LATE-OPERATOR-RECORD "*) echo "NOTE: $dp: ${ET_OUT#*$'\n'} -- read that message; when it answers this decision write **Reversed:**, or, for an act already done, put the remedy as a new decision" ;; esac
}

# er_lr <Decision/Question value> -> lr_id and lr_disp of a lead-interpretation entry, both empty for any other.
# The id is `LR-S<digits>-<digits>`, and it must OPEN the value, directly before the label.
er_lr() {
  local lr_cand lr_n lr_s lr_m
  lr_id=""; lr_disp=""
  case "$1" in
    "LR-S"*" (lead interpretation)"*)
      lr_cand="${1%%" (lead interpretation)"*}"
      lr_n="${lr_cand#LR-S}"; lr_s="${lr_n%%-*}"; lr_m="${lr_n#*-}"
      case "$lr_s:$lr_m" in
        :*|*:|*[!0-9:]*) ;;
        *) [ "$lr_n" != "$lr_s" ] && lr_id="$lr_cand" ;;
      esac ;;
  esac
  [ -n "$lr_id" ] || return 0
  lr_disp="${1#"$lr_id (lead interpretation)"}"
  case "$lr_disp" in *" -- "*) lr_disp="${lr_disp#* -- }" ;; *) lr_disp="" ;; esac
}

# er_timed_entry <header> <Decision/Question value> <DP id> -> 0 when the timed decision releases this entry.
# A lead-interpretation entry is released by its own disposition, whether the window passed or the
# operator typed that disposition inside it; any other typed reply is no disposition.
er_timed_entry() {
  local want w l rc
  er_lr "$2"
  if [ -z "$lr_id" ]; then er_timed "$3" ENTRY "$1"; rc=$?; [ "$rc" -ne 4 ] || ET_OUT="$ET_OUT
the operator answered inside the window: record that message as this entry's Operator authorization"; return "$rc"; fi
  case "$lr_disp" in
    confirm*) want="Confirm" ;;
    descope*) want="Strike Reword" ;;
    *) ET_OUT="its Decision/Question line records neither confirm nor descope after ' -- '"; return 2 ;;
  esac
  for w in $want; do
    er_timed "$3" "$w" "$lr_id"; rc=$?
    if [ "$rc" -eq 4 ]; then
      while IFS= read -r l; do
        l="${l#BODY }"; l="${l% (Recommended)}"
        for w in $want; do [ "$l" != "$w $lr_id" ] || return 0; done
      done <<<"$ET_OUT"
      ET_OUT="$ET_OUT
the operator's typed reply holds no line that is exactly ${want// / $lr_id or } $lr_id: put a new block quoting it"
      return 4
    fi
    case "$ET_OUT" in NOMATCH-UNBOUND*) ;; *) return "$rc" ;; esac
  done
  return "$rc"
}

# --- the relabel (header, "THE RELABEL") --------------------------------------------------------
RELABELLED=0
if [ "$ANY_AUTHORIZED" -ne 1 ] && [ "$ESC_MAIN" != /dev/null ] && grep -q '^\*\*[Ss]tatus:\*\*.*DECIDED_AUTONOMOUSLY' "$ESC_MAIN"; then
  ER_DA="$(er_records 2)"
  if [ -n "$ER_DA" ]; then
    er_git() { ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR; cd "$(dirname "$ESC_MAIN")" 2>/dev/null && git "$@" ) 2>/dev/null; }
    ER_WHY=""
    ER_SHALLOW="$(er_git rev-parse --is-shallow-repository)" || ER_WHY="the escalations file is in no git work tree"
    [ "$ER_SHALLOW" != true ] || ER_WHY="this is a shallow clone"
    ER_BASE="$(basename "$ESC_MAIN")"
    [ -n "$ER_WHY" ] || [ -n "$(er_git log -1 --format=%H -- "$ER_BASE")" ] || ER_WHY="the escalations file has no committed version"
    if [ -n "$ER_WHY" ]; then
      echo "PENDING: ${ER_WHY}, so a HARD_BLOCK relabelled DECIDED_AUTONOMOUSLY cannot be read here." >&2
    else
      # One pass over the file's patches. An entry enters a patch with its header and its status together; the
      # context lines carry a status changed later. DUP: one patch adds the header twice, or the file holds it twice.
      ER_HB="$(er_git log -p -U8 --no-color --no-ext-diff --no-renames --format=tformat:@@@ -- "$ER_BASE" \
        | LC_ALL=C awk -v da="$ER_BASE" '
            NR == FNR { if ($0 ~ /^###? /) { h = $0; sub(/[ \t\r]+$/, "", h); if (++cur[h] == 2) dup[h] = 1 } next }
            /^@@@$/ { split("", add); h = ""; next }
            /^@@ / { h = ""; next }
            /^[-+ ]###? / { c = substr($0, 1, 1); h = substr($0, 2); sub(/[ \t\r]+$/, "", h); if (c == "+" && ++add[h] == 2) dup[h] = 1; next }
            h != "" && /^[-+ ]\*\*[Ss]tatus:\*\*[ \t]*HARD_BLOCK/ { hb[h] = 1 }
            END { for (h in hb) print (h in dup ? "DUP" : "HB") "\t" h }' "$ESC_MAIN" -)"
      while IFS="$(printf '\t')" read -r er_dp er_h; do
        [ -n "$er_h" ] || continue
        er_h="${er_h%"${er_h##*[![:space:]]}"}"
        case $'\n'"$ER_HB"$'\n' in *$'\n'"HB"$'\t'"$er_h"$'\n'*) ;; *) continue ;; esac
        ET_OUT="it names no **Timed decision:**"
        if [ "$er_dp" != - ]; then er_timed "$er_dp" ENTRY "$er_h" && continue; fi
        RELABELLED=$((RELABELLED + 1))
        echo "FAIL: [$(printf '%s' "$er_h" | sed -E 's/^#+ //' | cut -c1-60)] was committed as HARD_BLOCK and is now DECIDED_AUTONOMOUSLY." >&2
        echo "      A hard block is not the lead's to relabel. Mark it RESOLVED with the operator's own words, or with" >&2
        echo "      **Timed decision:** DP-<s>-<n>. This entry: ${ET_OUT%%$'\n'*}" >&2
      done <<<"$ER_DA"
    fi
  fi
fi

# --- --any-authorized: shape only, no transcript, no sprint ------------------------------------
# Reports the COUNTS it compared, because "no citation found" and "no entry was ever examined"
# are different facts and a caller that cannot tell them apart will read the second as the first.
if [ "$ANY_AUTHORIZED" -eq 1 ]; then
  TERMINAL=0; AUTHORIZED=0; FIRST=""
  # The Decision/Question field is read and not used: this mode stays shape-only, with no
  # lead-interpretation rule. It is read so that `authline` holds exactly the auth text.
  while IFS="$(printf '\t')" read -r header status _dq timed authline; do
    [ -n "$header" ] || continue
    TERMINAL=$((TERMINAL + 1))
    if [ "$timed" != "__NOTIMED__" ] && [ -n "$TIMED_RELEASE" ]; then
      set --
      while IFS= read -r t; do set -- "$@" "$t"; done <<<"$TIMED_TARGETS"
      if er_timed "$timed" "$TIMED_RELEASE" "$@"; then
        AUTHORIZED=1; FIRST="$(printf '%s' "$header" | sed -E 's/^#+ //' | cut -c1-72)"
        echo "AUTHORIZED: timed decision ${timed}, shown to the operator and not answered, releases ${TIMED_RELEASE} $(printf '%s' "$TIMED_TARGETS" | tr '\n' ' ')"
        echo "  ${ET_OUT%%$'\n'*}. First: ${FIRST}"
        exit 0
      fi
      TIMED_WHY="${TIMED_WHY:-}
  ${timed}: ${ET_OUT%%$'\n'*}"
    fi
    [ "$authline" = "__MISSING__" ] && continue
    [ -n "$authline" ] || continue
    # NORMALISED, because this is the whole check here: --any-authorized never calls --cite.
    nquote="$(cite_norm "$(cite_quote "$authline")")"
    [ "$(cite_nlen "$nquote")" -lt 12 ] && continue
    AUTHORIZED=$((AUTHORIZED + 1))
    [ -n "$FIRST" ] || FIRST="$(printf '%s' "$header" | sed -E 's/^#+ //' | cut -c1-72)"
  done <<EOF
$RECORDS
EOF
  if [ "$AUTHORIZED" -gt 0 ]; then
    echo "AUTHORIZED: ${AUTHORIZED} of ${TERMINAL} RESOLVED/OVERRIDDEN entr(ies) in ${ESCALATIONS} carry a"
    echo "  well-formed 'Operator authorization:' citation. First: ${FIRST}"
    exit 0
  fi
  echo "NONE: ${TERMINAL} RESOLVED/OVERRIDDEN entr(ies) in ${ESCALATIONS}, none carrying a well-formed"
  echo "  'Operator authorization:' field (a line-leading label, an ISO timestamp and a verbatim"
  echo "  operator quote of >=12 characters -- escalations.md). A DECIDED_AUTONOMOUSLY entry is the"
  echo "  lead's own call and is not one; prose naming the convention is not one either."
  [ -z "${TIMED_WHY:-}" ] || echo "  Timed decisions read and refused:$TIMED_WHY"
  exit 1
fi

if [ -z "$RECORDS" ] && [ "$RELABELLED" -gt 0 ]; then
  echo "FAIL: ${RELABELLED} S${SPRINT_NUM} HARD_BLOCK(s) relabelled DECIDED_AUTONOMOUSLY." >&2
  exit 1
fi
if [ -z "$RECORDS" ]; then
  echo "OK: no S${SPRINT_NUM} RESOLVED/OVERRIDDEN escalation requires an operator citation."
  exit 0
fi

# ONE CITATION QUERY PER RUN, NOT ONE PER ENTRY. Each query reads the transcripts around its cited
# time, and the whole corpus when it does not verify there, so the sibling is asked once, with --cite-batch, for every entry that carries a citation line,
# the first time the loop below reaches its citation check (a run whose entries all stop earlier
# asks nothing). Each row is `<CHECKED index><TAB><cite_ts><TAB><cite_quote>` of one RECORDS row,
# read exactly as the loop reads it; the loop then takes each entry's rc and corpus report by its
# index. Anything that leaves an entry without its own answer -- the batch exited non-zero, its
# reply is not one well-formed frame per row ending in `END`, or the loop's corpus is not the one
# the batch was asked over -- gives that entry rc 1, the `could not be verified` FAIL.
# Bash 3.2 indexed arrays, read only as `${a[$i]:-}`, which is defined under `set -u`.
CB_DONE=0; CB_OK=0; CB_BRC=0; CB_FLAG=""; CB_ARG=""; CB_ROWS=""
CB_NL='
'
CB_TAB="$(printf '\t')"
CB_RC=(); CB_ERR=(); CB_SENT=()
cb_store() { # the frame just read -> CB_RC/CB_ERR at its index; 1 if it names no sent row or a second answer
  while :; do case "$cb_acc" in *"$CB_NL") cb_acc="${cb_acc%"$CB_NL"}" ;; *) break ;; esac; done
  [ "${CB_SENT[$cb_id]:-}" = 1 ] && [ -z "${CB_RC[$cb_id]:-}" ] || return 1
  CB_RC[$cb_id]="$cb_rc"; CB_ERR[$cb_id]="$cb_acc"; cb_got=$((cb_got + 1))
}
er_cite_batch() {
  CB_DONE=1; CB_FLAG="$STEER_FLAG"; CB_ARG="$STEER_ARG"
  cb_i=0; cb_sent=0
  while IFS="$CB_TAB" read -r cb_h _cb_s _cb_d _cb_t cb_a; do
    [ -n "$cb_h" ] || continue
    cb_i=$((cb_i + 1))
    { [ "$cb_a" = "__MISSING__" ] || [ -z "$cb_a" ]; } && continue
    CB_ROWS="$CB_ROWS$(printf '%s\t%s\t%s' "$cb_i" "$(cite_ts "$cb_a")" "$(cite_quote "$cb_a")")$CB_NL"
    CB_SENT[$cb_i]=1; cb_sent=$((cb_sent + 1))
  done <<EOF
$RECORDS
EOF
  CB_OUT="$(bash "$STEER_SCRIPT" "$STEER_FLAG" "$STEER_ARG" --cite-batch "$CB_ROWS" --quiet 2>/dev/null)"
  CB_BRC=$?
  [ "$CB_BRC" -eq 0 ] || return 0
  cb_got=0; cb_end=0; cb_lo=0; cb_le=0; cb_acc=""
  while IFS= read -r cb_l; do
    [ "$cb_end" -eq 0 ] || return 0
    if [ "$cb_lo" -gt 0 ]; then cb_lo=$((cb_lo - 1)); continue; fi
    if [ "$cb_le" -gt 0 ]; then
      cb_acc="$cb_acc$cb_l$CB_NL"; cb_le=$((cb_le - 1))
      [ "$cb_le" -gt 0 ] || cb_store || return 0
      continue
    fi
    if [ "$cb_l" = END ]; then cb_end=1; continue; fi
    IFS="$CB_TAB" read -r cb_id cb_rc cb_lo cb_le cb_x <<<"$cb_l"
    case "$cb_id" in ''|0*|*[!0-9]*) return 0 ;; esac
    case "$cb_rc:$cb_lo:$cb_le" in *[!0-9:]*|:*|*::*|*:) return 0 ;; esac
    [ -z "$cb_x" ] || return 0
    cb_acc=""
    [ "$cb_le" -gt 0 ] || cb_store || return 0
  done <<EOF
$CB_OUT
EOF
  [ "$cb_end" -eq 1 ] && [ "$cb_lo" -eq 0 ] && [ "$cb_le" -eq 0 ] && [ "$cb_got" -eq "$cb_sent" ] && CB_OK=1
  return 0
}

FAIL=0
FAILN=0
CHECKED=0
CHECKED_S=0
CHECKED_T=0
UNBOUNDED=0
# LOOP-CARRIED, AND READ AFTER THE LOOP BY THE PASS LINE. A `while ... done <<EOF` is not a
# subshell, so the last verified row's corpus report survives to the bottom of this file. It is
# initialised here because the PASS line must be able to say "the verifier named no corpus"
# rather than print a blank, and a blank is the state this whole section exists to end.
CITE_REPORT=""
while IFS="$(printf '\t')" read -r header status dq timed authline; do
  [ -n "$header" ] || continue
  CHECKED=$((CHECKED + 1))
  [ "$status" = SUPPRESSED ] && CHECKED_S=$((CHECKED_S + 1))
  short="$(printf '%s' "$header" | sed -E 's/^#+ //; s/ - [0-9].*$//' | cut -c1-60)"

  if [ "$timed" != "__NOTIMED__" ]; then
    er_timed_entry "$header" "$dq" "$timed"; rc=$?
    if [ "$rc" -eq 0 ]; then CHECKED_T=$((CHECKED_T + 1)); continue; fi
    echo "FAIL: [$short] is $status and names timed decision $timed, which does not release it:" >&2
    printf '%s\n' "$ET_OUT" | sed 's/^/      /' >&2
    if [ "$rc" -eq 3 ]; then
      echo "      The gate cannot accept a timed decision it cannot verify; the operator's own words still resolve it." >&2
    fi
    FAIL=1; FAILN=$((FAILN + 1)); continue
  fi

  if [ "$authline" = "__MISSING__" ] || [ -z "$authline" ]; then
    echo "FAIL: [$short] is $status but carries no 'Operator authorization:' citation." >&2
    echo "      A $status HARD_BLOCK asserts the operator adjudicated it. Cite the operator's own" >&2
    echo "      words: Operator authorization: <ISO-8601 UTC ts> | \"<verbatim quote of the operator's message, >=12 chars after whitespace is collapsed; a short message is quoted whole, numbering included>\"" >&2
    echo "      or name the timed decision the operator let pass: **Timed decision:** DP-<s>-<n>" >&2
    echo "      If you decided this yourself, its status is DECIDED_AUTONOMOUSLY, not $status." >&2
    FAIL=1; FAILN=$((FAILN + 1)); continue
  fi

  quote="$(cite_quote "$authline")"
  # The floor is measured AFTER whitespace is collapsed and trimmed, as --cite matches it; the
  # raw quote still goes to the predicate, which owns the floor and refuses it again itself.
  nquote="$(cite_norm "$quote")"
  nqlen="$(cite_nlen "$nquote")"
  if [ "$nqlen" -lt 12 ]; then
    echo "FAIL: [$short] operator authorization quotes '${nquote}' (${nqlen} chars once whitespace is collapsed), too short (>=12 chars) to verify." >&2
    FAIL=1; FAILN=$((FAILN + 1)); continue
  fi

  # A LEAD-INTERPRETATION ENTRY RESOLVES ONLY ON AN EXACT DISPOSITION OPTION. requirements.md §3
  # derives a `(lead interpretation)` bullet's state from the captured answer body: a whole body
  # of exactly `Confirm <id>` keeps it, `Strike <id>` or `Reword <id>` descopes it, each with or
  # without ` (Recommended)`, and any other body -- free text, or an option followed by more
  # text -- is UNDECIDED, which is never filed as a disposition. The entry's Decision/Question
  # line is written `LR-S<N>-<m> (lead interpretation) -- confirm, ...` or `... -- descope, ...`,
  # so it names the id and the disposition the quote must be. Without this a genuine free-text
  # reply verified as the operator's disposition, because the citation check below asks only
  # whether the operator SAID the words.
  #
  # THIS RULE ONLY ADDS A REFUSAL. On a pass the entry still goes through the transcript check
  # below; an exact option nobody chose is still a fabrication. Every entry whose
  # Decision/Question value does not OPEN with the id and label is untouched.
  er_lr "$dq"
  if [ -n "$lr_id" ]; then
    lr_body="${nquote% (Recommended)}"
    lr_ok=0
    case "$lr_disp" in
      descope*) { [ "$lr_body" = "Strike $lr_id" ] || [ "$lr_body" = "Reword $lr_id" ]; } && lr_ok=1; lr_want="Strike $lr_id or Reword $lr_id" ;;
      confirm*) [ "$lr_body" = "Confirm $lr_id" ] && lr_ok=1; lr_want="Confirm $lr_id" ;;
      *) lr_want="" ;;
    esac
    if [ "$lr_ok" -ne 1 ]; then
      if [ -z "$lr_want" ]; then
        echo "FAIL: [$short] is a $lr_id (lead interpretation) entry marked $status, but its Decision/Question line records" >&2
        echo "      neither disposition: after ' -- ' it must open with confirm or descope (requirements.md §3)." >&2
      else
        echo "FAIL: [$short] is a $lr_id (lead interpretation) entry marked $status, and its operator authorization" >&2
        echo "      quotes '${nquote}', which is not the exact answer body $lr_want (optionally with ' (Recommended)')." >&2
        echo "      requirements.md §3: any other body is UNDECIDED, which is never filed as a disposition --" >&2
        echo "      the entry stays paused and the lead puts the question again." >&2
      fi
      FAIL=1; FAILN=$((FAILN + 1)); continue
    fi
  fi

  # The corpus wins over the single file. A resolution OUTLIVES the session that recorded it,
  # so the one transcript a caller can name is the least likely place the operator spoke.
  # SCALARS, NOT AN ARRAY. `arr=()` then `${#arr[@]}` under `set -u` is an unbound-variable
  # error on bash 3.2, which is what macOS ships and what this repo has already shipped a
  # silent fail-open on once.
  STEER_FLAG=""; STEER_ARG=""
  if steer_dir_has_transcript "$TRANSCRIPT_DIR"; then
    STEER_FLAG="--dir"; STEER_ARG="$TRANSCRIPT_DIR"
  elif [ -n "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ]; then
    STEER_FLAG="--transcript"; STEER_ARG="$TRANSCRIPT"
  fi
  if [ -z "$STEER_FLAG" ]; then
    # Gate fails CLOSED: an operator-gated resolution cannot be accepted with no ground truth to
    # verify it against. (This runs at the gate; there is no fail-open hook tier here.)
    echo "FAIL: [$short] is $status and cites an operator, but no readable transcript was provided" >&2
    echo "      (--transcript-dir, or --transcript) to verify it. The gate cannot accept an" >&2
    echo "      unverifiable operator disposition." >&2
    FAIL=1; FAILN=$((FAILN + 1)); continue
  fi
  if [ ! -f "$STEER_SCRIPT" ]; then
    echo "FAIL: [$short] cannot verify the citation -- $STEER_SCRIPT is missing. Reinstall ai-dlc." >&2
    FAIL=1; FAILN=$((FAILN + 1)); continue
  fi

  # CAPTURE THE SIBLING'S OWN CORPUS REPORT; DO NOT RESTATE IT. It prints
  # `cite: scanned <N> transcript(s) from <corpus>`, with `, of <M>` after it when the transcripts
  # around the cited time answered (M is the corpus size), which is the only line in this system that
  # says WHICH corpus state a verdict came from. This caller used to discard it, and that is
  # half of PC-S340-VALIDATE-ESCALATION-RESOLUTION-NONDETERMINISTIC-ON-BYTE-IDENTICAL-INPUT:
  # a transcript directory is LIVE -- measured, its listing digest moved four times across ten
  # runs while the session writing it was merely idle -- so two runs over a byte-identical
  # pending.md are two runs over two different corpora, and nothing in the output said so.
  # The batch frame carries that stderr, and its stdout is not read.
  # BOUND THE SCAN TO WHEN THIS ENTRY SAYS THE OPERATOR SPOKE. Unbounded, the corpus is the
  # project's whole session history and any phrase the operator ever typed verifies a citation
  # filed today. `cite_ts` returns empty for a field carrying no parseable timestamp, and the
  # bound is then omitted -- see its own note.
  # THE BOUND RIDES IN EVERY ROW, WITH AN EMPTY VALUE MEANING NO BOUND. The row writer in
  # er_cite_batch puts `cite_ts` of the same authline beside `cite_quote` on one line, and
  # **I109** binds that line to the batch call -- the EMISSION SITE, which is the only place a
  # reader that quietly stopped passing the bound would show up.
  ts="$(cite_ts "$authline")"
  [ "$CB_DONE" -eq 1 ] || er_cite_batch
  rc=1; CITE_REPORT=""
  case "$CB_BRC" in 0|2) ;; *) rc="$CB_BRC" ;; esac
  if [ "$CB_OK" -eq 1 ] && [ "$STEER_FLAG" = "$CB_FLAG" ] && [ "$STEER_ARG" = "$CB_ARG" ] && [ -n "${CB_RC[$CHECKED]:-}" ]; then
    rc="${CB_RC[$CHECKED]}"; CITE_REPORT="${CB_ERR[$CHECKED]:-}"
  fi
  if [ "$rc" -eq 2 ]; then
    # NAME THE CORPUS THAT WAS SEARCHED. The sibling prints its own corpus identity and this
    # caller discards it, so this accusation is otherwise made over a corpus the reader cannot
    # see -- and a wrong-corpus run reads exactly like a real S290 fabrication.
    #
    # TWO WHOLE SENTENCES, ONE PER BRANCH, rather than one sentence with the timestamp spliced
    # into it. Interpolating `${ts:+…}` into a fixed line printed `        . A lead-authored`
    # when the field carried no parseable timestamp -- a sentence fragment where the reader
    # needs the reason -- and the unbounded branch went on claiming the sibling's line below
    # says which of the two failures this is, which only a BOUNDED scan can say.
    echo "FAIL: [$short] operator authorization quotes \"${quote}\", which appears in NO genuine" >&2
    if [ -n "$ts" ]; then
      echo "      operator message in the transcript searched (${STEER_ARG}) within the tolerance of" >&2
      echo "      the cited authorization time ${ts}. A lead-authored 'operator disposition' is not" >&2
      echo "      an operator adjudication. This is the S290 failure. The sibling's own line below" >&2
      echo "      says which of the two it is: nothing carried these words at all, or the operator" >&2
      echo "      said them at some other moment than the one cited." >&2
    else
      echo "      operator message in the transcript searched (${STEER_ARG}). A lead-authored" >&2
      echo "      'operator disposition' is not an operator adjudication. This is the S290 failure." >&2
      echo "      This entry's citation carries no parseable ISO-8601 timestamp, so the scan was" >&2
      echo "      NOT bounded to when it claims the operator spoke -- it searched the whole corpus" >&2
      echo "      and still found nothing. Write the timestamp as <YYYY-MM-DD>T<HH:MM:SS>Z." >&2
    fi
    [ -n "$CITE_REPORT" ] && printf '      %s\n' "$CITE_REPORT" >&2
    FAIL=1; FAILN=$((FAILN + 1)); continue
  elif [ "$rc" -ne 0 ]; then
    echo "FAIL: [$short] operator authorization could not be verified (validator rc=$rc)." >&2
    FAIL=1; FAILN=$((FAILN + 1)); continue
  fi
  # A PASS OVER AN UNBOUNDED SCAN IS NOT THE PASS THIS GATE MEANS TO GIVE, AND IT LOOKED
  # IDENTICAL. `cite_ts` requires `T` between the date and the time, so a space, a lowercase
  # `t` or a date-only value yields no bound and the row is verified against the project's
  # WHOLE session history -- which is the state this check was built to end, reachable by a
  # one-character edit to the field the writer controls. It is not refused: one live row on the
  # reference consumer genuinely carries no parseable timestamp and cites a real operator turn,
  # so refusing would fail a good citation for a reason that is not about whether the operator
  # spoke. It is COUNTED, and the count is printed on the PASS line below, so a gate log can
  # tell a bounded pass from an unbounded one without re-reading pending.md.
  [ -n "$ts" ] || UNBOUNDED=$((UNBOUNDED + 1))
done <<EOF
$RECORDS
EOF

if [ "$FAIL" -ne 0 ] || [ "$RELABELLED" -gt 0 ]; then
  [ "$RELABELLED" -eq 0 ] || echo "FAIL: ${RELABELLED} S${SPRINT_NUM} HARD_BLOCK(s) relabelled DECIDED_AUTONOMOUSLY." >&2
  [ "$FAIL" -eq 0 ] || echo "FAIL: ${FAILN} of ${CHECKED} S${SPRINT_NUM} operator-resolved HARD_BLOCK(s) not backed by a real operator message." >&2
  exit 1
fi
# THE STATUS SET IS NAMED WITH ITS COUNTS. This line said `RESOLVED/OVERRIDDEN` while it counted
# SUPPRESSED entries too; the split is now printed, and the `OK: all <n> S<N> RESOLVED/OVERRIDDEN`
# prefix is kept byte-stable for the readers that match on it.
echo "OK: all ${CHECKED} S${SPRINT_NUM} RESOLVED/OVERRIDDEN/SUPPRESSED escalation(s) in scope cite a verified operator message (RESOLVED/OVERRIDDEN $((CHECKED - CHECKED_S)), SUPPRESSED ${CHECKED_S}). unbounded-citation: ${UNBOUNDED} verified with no timestamp bound."
# NAME THE CORPUS ON THE PASS PATH TOO, WHICH IS THE FAIL-OPEN DIRECTION. The accusation branch
# above already prints the sibling's corpus report; this branch captured the same string and
# threw it away, so the ONE verdict an operator cannot falsify -- a pass -- was also the one that
# never said what it was taken over. The transcript corpus is a SECOND input alongside
# pending.md: measured, a byte-identical pending.md moved FAIL -> OK when the corpus gained one
# `.jsonl`, and nothing in the OK line said a thing had changed. A pass over the right corpus and
# a pass over a nearly-empty one were the same bytes.
#
# THE VALUE, NOT A CONSTANT. `CITE_REPORT` is the sibling's own line, carrying the file COUNT and
# the resolved corpus path, so it MOVES with the corpus. A fixed sentence here would render
# identically over one transcript and over two hundred, which is the state being fixed.
#
# AFTER THE OK LINE, NOT BEFORE IT. The verdict stays the first token on stdout; readers that
# take the first line get the same bytes they always did.
#
# THE DEFAULT HAS A SUBJECT AND IS NOT PADDING: the report is the SIBLING's stderr, and a
# sibling that verifies a citation without naming its corpus leaves it empty. A consumer runs
# its OWN installed pair, so that is a version skew and not a hypothetical. Rendering `      `
# with nothing after it reads as a display bug rather than as the missing fact it is, so the
# absence is stated in words -- this line always carries a sentence.
echo "      ${CITE_REPORT:-cite: the citation verifier named no corpus on this run.}"
[ "$CHECKED_T" -eq 0 ] || echo "      timed-decision: ${CHECKED_T} of these are released by a verified timed decision, not a quoted message."
exit 0
}
# Loadable: sourcing defines ver_main and runs nothing; run as a program, it runs ver_main.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
ver_main "$@"
