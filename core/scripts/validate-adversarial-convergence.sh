#!/usr/bin/env bash
# validate-adversarial-convergence.sh -- the adversarial review cycle must CONVERGE,
# and when it STOPS it must have a sanctioned way to start again.
#
# WHY THIS EXISTS (v0.48.0). v0.46.0 gave the adversary permission to converge --
# "a clean verdict is a valid outcome" -- but gave it no VOCABULARY to declare one.
# The SKILL_INVOCATION_PROVENANCE schema had no verdict field at all, so the role
# invented one. The measured result on S289's research-requirements cycle:
#
#   pass 4 returned 0 CRITICAL, 0 MAJOR, wrote "The repair wave converged" in its
#   prose -- and then stamped `verdict: EXIT CONDITION NOT MET`, the identical
#   string pass 3 emitted. The lead read the prose, applied the two one-line
#   deletions, and passed the S5 planning gate anyway. The gate therefore passed
#   while the last adversarial artifact of record said the exit condition was NOT
#   met. Termination came from the lead overriding the adversary's own field, not
#   from the machinery converging.
#
# WHY IT GREW A RESUME CONTRACT (v0.59.0). Rule 8 named two events (a repair pass,
# a divergent pass) and one instruction (STOP). It never named the state that ENDS
# the stop. So each downstream mechanism invented its own, and they contradicted:
#
#   this script, arm D:      "resolve the divergence ... then re-run the cycle to a
#                             clean pass."                    <- REQUIRES the pass
#   ai-dlc-continue.sh:261:  "Do NOT dispatch another adversarial pass, and do NOT
#                             clear the pause flag to get past this."
#                                                             <- FORBIDS the pass
#
# The gate required the terminal pass the hook forbade. Measured on the reference
# consumer: seventeen passes, four divergent, and a lead that -- correctly reading
# both -- concluded no legal move existed and parked the pipeline on an escalation.
#
# The missing noun is RESOLUTION, and arm F is where it becomes real:
#
#   STOP -> ADJUDICATE -> RESOLVE -> VERIFY
#
#   A repair edits the artifact to close findings on UNCHANGED scope.
#   A resolution changes WHAT IS UNDER REVIEW.
#   Rule 8 forbids the repair pass. Arm D requires the verification pass.
#   The RESOLUTION is what separates them, and it is a file.
#
# WHAT IT CHECKS. Given a pass series (pass1..passN artifacts for ONE step's
# adversarial cycle), each carrying a SKILL_INVOCATION_PROVENANCE block:
#
#   A  VOCABULARY   every pass declares `verdict:` from the enumerated set, and --
#                   since v0.59.0 -- the severity counts that verdict is adjudicated
#                   against. See the note on arm A; an omitted count used to turn
#                   arm E off for free.
#   B  CONSISTENCY  the verdict agrees with the severity residue it reports.
#   C  DIVERGENCE   CRITICALs rising IN PRIOR SCOPE is a HARD_BLOCK, not a reason
#                   for another pass (Rule 8).
#   D  TERMINAL     the LAST pass in the series must be EXIT_CONDITION_MET. This
#                   is the gate-passed-over-an-unmet-verdict catch.
#   E  STALL        a blocking MAJOR count held ABOVE the exit ceiling, at zero CRITICAL,
#                   across K passes is a cycle that is neither converging nor diverging.
#                   Another pass is not the remedy. A plateau at or below the ceiling is
#                   not a stall -- it is a met exit condition, and arm B adjudicates it.
#   F  RESOLUTION   a pass that FOLLOWS a hard block must declare the RESOLUTION
#                   record that authorized it. This is the sanctioned exit, and
#                   the thing that makes a repair pass distinguishable from a
#                   verification pass.
#   G  CHRONOLOGY   the series must be monotone in time. A pass that claims to
#                   follow another but was written BEFORE it is not part of this
#                   cycle -- it is the tail of a dead one.
#
# IT IS COUNT-BLIND. Rule 8's intensity table names EVALUATIONS, not pass counts, and
# the only thing that ends a cycle is the terminal pass stamping EXIT_CONDITION_MET. A
# series that converges in one pass is a converged series, at every intensity. Arm D is
# the whole rule.
#
# USAGE
#   validate-adversarial-convergence.sh --series <path-prefix>
#       Globs <path-prefix>*, orders by the passN in each filename.
#       e.g. --series _bmad-output/planning-artifacts/s289-rr-adversarial-pass
#   validate-adversarial-convergence.sh <file> [<file>...]
#       Explicit series, in pass order.
#   validate-adversarial-convergence.sh --series <prefix> --cycle-state
#       Adjudicates an IN-PROGRESS cycle for the hooks. See below.
#   validate-adversarial-convergence.sh --series <prefix> --kind-check [--transcript-dir <dir>]
#       READ-ONLY, exit 0 always, decides nothing: one line per resolution kind for a record that would
#       resolve the LAST pass, `KIND <kind> RUNNABLE` or `KIND <kind> REFUSED <arm>: <reason>`, from the
#       series state alone. It cannot judge the edit a kind authorizes: whether a proposed cut passes, on a
#       byte fall or on a quoted span of at least 20 bytes removed, is known only once the cut is written.
#   ... [--transcript <file>]
#       The session transcript arm D reads when a pass cites operator_authorization.
#       Without it that citation cannot be checked and the run says so by name. Passed
#       through to validate-steering-budget.sh, which owns the genuine-operator predicate.
#   ... [--transcript-dir <dir>]
#       The transcript CORPUS, and it takes precedence over --transcript. gate-validation.md
#       REQUIRES it at every call site it prescribes and the hooks pass it; --transcript
#       alone is the degraded form this tool still accepts for a corpus with no readable
#       JSONL. A resolution record OUTLIVES the session that wrote it,
#       while `transcript_path` is always the session ASKING permission -- never the one
#       in which the operator spoke. Checking one file therefore made every record
#       unverifiable across a handoff or /clear: the citation reported
#       NOMATCH, the record stopped counting, and --cycle-state regressed RESOLVED ->
#       STALLED -> rc 3 -> every dispatch denied. The failure was also INVERTED against
#       honesty -- with NO transcript the hook path fails OPEN and the record counts, but
#       with a readable transcript merely lacking the quote it failed CLOSED, so supplying
#       ground truth was strictly worse than supplying none.
#
#       THE BOUNDARY LIST EXCLUDES AUTO-COMPACT, AND THAT IS A MEASUREMENT RATHER THAN AN
#       OMISSION. This sentence read "a handoff, /clear or auto-compact" at five sites across
#       four files, and the auto-compact clause is false on Claude Code: a compaction continues
#       in the SAME transcript file under one `sessionId`, so a record and the operator message
#       it cites stay in one file across it. Measured over this project's transcripts, keyed on
#       the structural compaction-boundary record rather than a substring -- the substring is
#       contaminated because these sessions discuss compaction in prose -- every boundary found
#       sits MID-file with conversation on both sides. `steps/retro.md` and
#       `validate-steering-budget.sh` carry the same correction. **The REMEDY is unchanged and
#       was never wrong**: `--transcript-dir` is unconditional and stays correct for the two
#       boundaries that do start a new file. Only the justification over-enumerated -- which is
#       the shape that put a false rule into retro.md's steerability audit, so do not restore it.
#
# EXIT (gate mode)
#   0  the cycle converged: every pass is adjudicable, consistent, non-divergent,
#      chronological, every hard block was resolved on the record, and the last
#      pass stamps EXIT_CONDITION_MET.
#   1  any check above failed (offenders named), or no series was resolved.
#   2  a producer this script reads did not run (reason on stderr) -- no verdict.
vac_main() {
set -u

SERIES_PREFIX=""
CYCLE_STATE=0
# --kind-check runs the --cycle-state path and prints its own lines where that path would emit. KIND_DONE
# is 1 once they are printed; any earlier exit prints every kind REFUSED (kind_unread).
KIND_CHECK=0
KIND_DONE=0
TRANSCRIPT=""
TRANSCRIPT_DIR=""
FILES=()
CITE_KEYS=(); CITE_OUTS=(); CITE_RCS=(); CITE_ASKED=0   # the citation answers of this run (record_core)
# THE FIXTURE SEAM (--arms). CONTRACT:
#   --arms <csv>, a subset of K,K2,K3,L,H,J2,J3 (the gate-only arms), runs everything a full run runs --
#   argument parsing, ordering, arms A to J, --cycle-state, the terminal arm D and the exit -- and, of the
#   gate-only arms, ONLY the ones named. A named arm runs this file's own code, not a copy: the seam is a
#   guard on each arm's top-level entry (`ac_on <arm>`), nothing else. Its lines are the lines a full run
#   prints for that arm; ERRORS and the exit count only the arms that ran.
#   ABSENT, `ac_on` answers yes for every arm and the run is byte-identical to one without the option.
#   It exists so check-24 can ask one arm a question without paying for the arms that do not answer it;
#   it is not a consumer interface. An unknown arm name is exit 1, never a silent full run.
AC_ARMS=""; AC_ARMS_SEEN=""
ac_on() { [ -z "$AC_ARMS" ] && return 0; case ",$AC_ARMS," in *",$1,"*) return 0 ;; esac; return 1; }

while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
    --series) SERIES_PREFIX="$2"; shift 2 ;;
    --cycle-state) CYCLE_STATE=1; shift ;;
    --kind-check) KIND_CHECK=1; CYCLE_STATE=1; shift ;;
    --transcript) TRANSCRIPT="${2:-}"; shift 2 ;;
    --transcript-dir) TRANSCRIPT_DIR="${2:-}"; shift 2 ;;
    --arms)
      [ -z "${AC_ARMS_SEEN:-}" ] || { echo "--arms given twice: pass one comma list of K,K2,K3,L,H,J2,J3" >&2; exit 1; }
      AC_ARMS_SEEN=1
      AC_ARMS="${2:-}"
      case ",${AC_ARMS}," in ,,) echo "--arms needs a list of K,K2,K3,L,H,J2,J3" >&2; exit 1 ;; esac
      case "$AC_ARMS" in *[!A-Z0-9,]*|,*|*,|*,,*) echo "--arms: '$AC_ARMS' is not a comma list of K,K2,K3,L,H,J2,J3" >&2; exit 1 ;; esac
      for _ac_a in ${AC_ARMS//,/ }; do
        case "$_ac_a" in K|K2|K3|L|H|J2|J3|P1J) ;; *) echo "--arms: unknown arm '$_ac_a' (known: K,K2,K3,L,H,J2,J3)" >&2; exit 1 ;; esac
      done
      shift 2 ;;
    -h|--help) awk 'NR == 1 { next } !/^#/ { exit } { print }' "${BASH_SOURCE[0]}"; exit 0 ;;
    -*) echo "unknown argument: $1 (see --help)" >&2; exit 1 ;;
    *) FILES+=("$1"); shift ;;
  esac; [ "$#" -lt "$_args_left" ] || { echo "$1 needs a value" >&2; exit 2; }
done
[ -z "$AC_ARMS" ] || echo "SUBSET RUN (--arms $AC_ARMS): gate-only arms not named were skipped; not a gate verdict" >&2

kind_unread() { # the EXIT half of --kind-check: a series this run could not read refuses every kind, exit 0
  local k
  [ "$KIND_DONE" -eq 1 ] || for k in CUT_SCOPE REVERT_REPAIR CHANGE_APPROACH RESTART_CYCLE REOPEN_AFTER_MET; do
    echo "KIND $k REFUSED SERIES: the series could not be read; run --cycle-state on it and repair what it names"
  done
  exit 0
}
[ "$KIND_CHECK" -eq 0 ] || trap kind_unread EXIT

# The sibling steering-budget validator owns THE genuine-operator predicate (Check B
# and its --cite mode). Resolve it relative to $0 so this works in both the
# distribution layout (core/scripts/) and the consumer layout (scripts/).
STEER_SCRIPT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/validate-steering-budget.sh"
# A `resolves_divergence:` record resolves by the ONE rule in resolve-record.sh beside this script (the merge's
# cross-shard agreement asks it too), sourced on first use; sets RESOLVED_REC. Absent: no verdict.
ac_resolve_record() {
  declare -F resolve_record >/dev/null || . "${STEER_SCRIPT%/*}/resolve-record.sh" \
    || { echo "ERROR: resolve-record.sh is missing beside this script (${STEER_SCRIPT%/*}); reinstall ai-dlc. No verdict." >&2; exit 2; }
  resolve_record "$@"
}

# -----------------------------------------------------------------------------
# --cycle-state: adjudicate a RUNNING cycle, for the hooks.
# -----------------------------------------------------------------------------
# Runs ORDERING + A + B + C + E + F + G. Runs *NOT* D.
#
# ARM D MUST NOT RUN HERE, and that is not an ergonomic choice -- it is what makes
# the shell-out safe. A healthy in-progress cycle legitimately sits at
# EXIT_CONDITION_NOT_MET; that is what "not finished yet" looks like. A hook calling
# this script in gate mode would get exit 1 on every healthy cycle and pause the
# pipeline continuously -- a guard that fires on COMPLIANCE, which is the failure
# ai-dlc-continue.sh's own Check 0 comment names as worse than having no guard at all.
#
# stdout: exactly one line, "<STATE>\t<terminal-pass-file>"; UNFILLED alone adds a third field, the one-line
# instruction that lifts it (record, field, value), which the hooks print as written.
#
#   UNFILLED   a resolution record's ONLY failure is its after-state (AFTER-STATE, above validate_record).
#              Walked: a pass followed the record, and an after field still opens with PENDING or
#              artifact_sha_after differs from the bytes the pass declaring it reviewed. Ranked before
#              every other state. Terminal: the record resolves the LAST pass and its after-state is one
#              its kind does not accept, where a filled record would answer RESOLVED. Ranked after
#              REOPENED and CEILING. No operator adjudication is owed: the record is completed and the
#              state lifts.
#   CONTINUE   the cycle is running and healthy. Another pass is permitted.
#   CONVERGED  the terminal pass stamps EXIT_CONDITION_MET. Nothing left to do.
#   RESOLVED   the terminal pass STOPPED (divergent or stalled) AND a valid
#              resolution record for it exists. The VERIFICATION pass is permitted.
#   DIVERGENT  the terminal pass stamps DIVERGENT_HARD_BLOCK, unresolved.
#   STALLED    arm E fires, unresolved.
#   CAPPED     arm M fires, in a series the era binds: the terminal pass is p3 or later and does not
#              stamp EXIT_CONDITION_MET and is not PROVISIONAL, unresolved; or a pass walked past a capped one with no valid
#              record. Ranked after STALLED, before CONVERGED.
#   REOPENED   arm J fires: a pass ran after EXIT_CONDITION_MET on different artifact bytes.
#   CEILING    arm I fires: the resolution ceiling is spent on unanchored resolution kinds.
#
# exit 0  CONTINUE | CONVERGED | RESOLVED  -- another pass is permitted
# exit 3  UNFILLED | DIVERGENT | STALLED | CAPPED | REOPENED | CEILING  -- another pass is NOT the remedy
# exit 1  no series, or the series is un-adjudicable (ordering/vocabulary broken)
#
# THE HOOKS HOLD NO LOGIC. They shell out, read the exit code, and deny on 3. They
# do not know what a resolution record is, they do not parse a verdict, and they do
# not order a series. One predicate, ONE implementation -- v0.54.3 shipped the other
# way round ("one predicate, two implementations, and the tool wins") and it cost a
# release. RESOLVED is precisely the state that lets the hooks stay this dumb: the
# question "may I dispatch?" is answered here, not there.

# -----------------------------------------------------------------------------
# Series resolution.
# -----------------------------------------------------------------------------
# EXCLUSIONS. A resolution record and a repair record live in the same directory as
# the passes and, named carelessly, carry a `p<N>` token. Swept into the series they
# get an order_key and then either collide with the real pass N (the DUPES arm fires
# and the gate fails on a HEALTHY cycle) or are adjudicated as a verdict-less pass
# (arm A fails). Either way the failure is undiagnosable and lands on a cycle that
# did nothing wrong. Exclude them by name, here, once.
# NOT A PASS EITHER: a name that does not end `.md`, or a `*-focus.*` brief written beside the pass it
# scopes. Both carry the pass number and neither carries a verdict.
if [ -n "$SERIES_PREFIX" ]; then
  for f in "$SERIES_PREFIX"*; do
    [ -f "$f" ] || continue
    case "$(basename "$f")" in
      *-resolution-p*|*-repair-p*|*-repair-*) continue ;;
    esac
    case "${f##*/}" in *-focus.*) continue ;; *.md) ;; *) continue ;; esac
    FILES+=("$f")
  done
fi

if [ "${#FILES[@]}" -eq 0 ]; then
  if [ "$CYCLE_STATE" -eq 1 ]; then
    # No cycle is running. Nothing to stop. The hooks must not block on this.
    exit 1
  fi
  echo "FAIL: no adversarial pass artifacts resolved."
  if [ -n "$SERIES_PREFIX" ]; then
    echo "      --series '$SERIES_PREFIX' matched nothing; pass the path prefix the pass files share, ending"
    echo "      before the pass number (see --help), or list the pass files themselves."
  else
    echo "      pass --series <path-prefix> or an explicit file list."
  fi
  echo
  echo "An adversarial cycle that wrote no artifact is a cycle that did not run."
  echo "Rule 20: the file IS the deliverable; an absent file is non-delivery."
  exit 1
fi

# Order by the pass number embedded in the filename.
#
# THIS FUNCTION WAS THE BUG, AND IT FAILED EXACTLY WHERE IT MATTERED. It matched only
# `pass<N>` — but the reference consumer names its artifacts `...-p13.md`, so EVERY file
# in a 13-pass series fell to the `*)` arm, took key 999, and `sort -s` (stable) left them
# in the shell's glob order: 1 10 11 12 13 2 3 4 5 6 7 8 9. Lexicographic.
#
# Both order-dependent checks then read garbage:
#   C  compared p13 against p2 as if adjacent, inventing rises and missing the real ones.
#   D  read the LAST pass as p9 — not p13. Check D exists to make "the gate passed while
#      the last artifact said NOT met" impossible, and at >=10 passes it could do precisely
#      that, in either direction.
# It is dormant below ten passes and activates at ten — i.e. it breaks in the long-cycle
# case it exists to police, and nowhere else. That is why nobody saw it.
#
# ORDERING IS THIS FILE'S JOB AND ONLY THIS FILE'S JOB. v0.57.0's hook picked the
# "newest" pass with `ls -t` -- mtime, not pass number -- which is the same mistake,
# reintroduced nine releases later in a different file. The hooks now ask this script.
order_key() { # -> zero-padded pass number, or empty if the name carries none
  local b tok
  b="$(basename "$1")"; b="${b%.md}"
  # LAST `pass<N>` / `p<N>` token in the name: `...-pass4-verification` -> 4, `...-p13` -> 13.
  tok="$(printf '%s' "$b" | grep -oE '(pass|p)[0-9]+' | tail -1)"
  tok="${tok//[!0-9]/}"
  [ -n "$tok" ] || return 0
  printf '%03d' "$tok" 2>/dev/null || return 0
}

UNORDERABLE=()
KEYED=()
for f in "${FILES[@]}"; do
  k="$(order_key "$f")"
  if [ -z "$k" ]; then UNORDERABLE+=("$f"); else KEYED+=("$k $f"); fi
done

# Two files claiming the same pass number cannot be chained: any order we pick is a guess,
# and C/D would silently adjudicate the guess. Say so instead.
DUPES="$(printf '%s\n' "${KEYED[@]:-}" | awk '{print $1}' | sort | uniq -d)"

# THE ORDERING IS STAGED AND ITS STATUS READ. It used to read `done < <(printf | sort)`, which
# discards sort's status: a sort that failed returned NO passes, and every check below judged an
# empty series. This file does not set `pipefail`, so sort is staged ALONE. A sort that did not
# run exits 2 -- neither converged (0) nor a failed check (1), because nothing was checked.
AC_T="$(mktemp -d "${TMPDIR:-/tmp}/validate-adversarial-convergence.XXXXXX")" || {
  echo "validate-adversarial-convergence.sh: the staging directory did not run (mktemp failed); no verdict" >&2
  exit 2
}
trap 'rm -rf "$AC_T"' EXIT
[ "$KIND_CHECK" -eq 0 ] || trap 'rm -rf "$AC_T"; kind_unread' EXIT
printf '%s\n' "${KEYED[@]:-}" > "$AC_T/keyed" || {
  echo "validate-adversarial-convergence.sh: staging the pass keys did not run; no verdict" >&2
  exit 2
}
_ac_rc=0
sort -k1,1n "$AC_T/keyed" > "$AC_T/sorted" || _ac_rc=$?
if [ "$_ac_rc" -ne 0 ]; then
  echo "validate-adversarial-convergence.sh: ordering the passes by number did not run (sort exited $_ac_rc); no verdict" >&2
  exit 2
fi
SORTED=()
SORTED_KEY=()
while IFS= read -r line; do
  [ -n "$line" ] && { SORTED+=("${line#* }"); SORTED_KEY+=("${line%% *}"); }
done < "$AC_T/sorted"

# ---- provenance field extraction -------------------------------------------
# The block is an HTML comment; fields are `key: value` lines inside it.
block_field() {
  # $1 file, $2 key
  awk -v key="$2" '
    /SKILL_INVOCATION_PROVENANCE v1/ { inblk=1; next }
    /SKILL_INVOCATION_PROVENANCE_END/ { inblk=0 }
    inblk {
      if ($0 ~ "^" key ":") { sub("^" key ":[ \t]*", ""); print; exit }
    }
  ' "$1"
}

# ---- resolution-record field extraction ------------------------------------
# The resolution record is the RESUME CONTRACT made into a file. Separate block
# name, separate schema, separate producer: the LEAD writes it under the operator's
# adjudication, not the adversary. (An adversary that restated the lead's chosen
# resolution kind would be echoing the claim it is supposed to be independent of.)
record_field() {
  # $1 file, $2 key
  [ -f "$1" ] || return 0
  awk -v key="$2" '
    /ADVERSARIAL_RESOLUTION v1/ { inblk=1; next }
    /ADVERSARIAL_RESOLUTION_END/ { inblk=0 }
    inblk {
      if ($0 ~ "^" key ":") { sub("^" key ":[ \t]*", ""); print; exit }
    }
  ' "$1"
}

# The first token of a record value, lowercased: backticks and leading blanks removed, then cut
# at the first blank, `.`, `,`, `;` or dash (ASCII, em or en). `none. The sixth-file ...` and
# `none (Recommended)` both read `none`; `LR-S1-1 (...)` reads `lr`; a bare `-` reads empty.
first_token() {
  local t
  t="$(printf '%s' "$1" | tr -d '`')"
  t="${t#"${t%%[![:space:]]*}"}"
  t="${t%%[[:space:].,;-]*}"
  t="${t%%—*}"
  t="${t%%–*}"
  printf '%s' "$t" | tr '[:upper:]' '[:lower:]'
}

# Severity count for one class. Prefers the structured field the v0.48.0 schema
# mandates (findings_critical:); falls back to parsing the free-text `findings:`
# summary line so a pre-v0.48.0 artifact is still adjudicable where it can be.
# Prints the integer, or empty when neither source yields one.
severity_count() {
  # $1 file, $2 CRITICAL|MAJOR|MINOR
  local f="$1" class="$2" lower structured free
  lower="$(printf '%s' "$class" | tr '[:upper:]' '[:lower:]')"

  structured="$(block_field "$f" "findings_${lower}")"
  structured="$(printf '%s' "$structured" | tr -cd '0-9')"
  if [ -n "$structured" ]; then
    printf '%s' "$structured"
    return
  fi

  # Fallback: "findings: 14 (4 CRITICAL, 6 MAJOR, ...)" / "findings: 7 CRITICAL, 6 MAJOR, ..."
  free="$(block_field "$f" 'findings')"
  printf '%s' "$free" | grep -oiE '[0-9]+[ ]+'"$class" | head -1 | tr -cd '0-9'
}

normalize_verdict() {
  printf '%s' "$1" \
    | tr '[:lower:]' '[:upper:]' \
    | sed -e 's/[^A-Z]\{1,\}/_/g' -e 's/^_//' -e 's/_$//'
}

VALID_VERDICTS="EXIT_CONDITION_MET EXIT_CONDITION_NOT_MET DIVERGENT_HARD_BLOCK"

# THE EXIT CRITERIA, AS ONE DECLARATION WITH NAMED READERS.
#
# Until now the criteria were the literal `0` written into arm B twice and into arm E's
# accumulator once, and the sentence "zero CRITICAL and zero MAJOR" restated in five places
# across four shipped files. Nothing joined the six. The operator has moved the MAJOR half to
# THREE OR FEWER, and a number restated six times is six chances to move only five of them --
# so it becomes a constant here and every other site CITES this line rather than repeating it.
#
# IT KEYS ON THE BLOCKING COUNT, NOT THE RAW ONE, AND THAT IS NOT A STYLE CHOICE. `blocking`
# is `findings_major` less `findings_major_underived`. Applying the ceiling to the RAW count
# would make a residue that is LEGAL TODAY illegal: 4 MAJOR all underived is 0 blocking and
# stamps EXIT_CONDITION_MET on shipped machinery, and a raw ceiling of 3 refuses it. A
# loosening of the criteria that makes an existing exit illegal is a regression wearing a
# release note, so the ceiling sits on the count arm B already adjudicates.
#
# THE CEILING LICENSES AN EXIT; IT DOES NOT COMPEL ONE. Two readers, not three, and the arm
# that is deliberately NOT a reader is the whole of this paragraph.
#
#   arm B, the MET half     -- READS IT. A verdict claiming convergence above the ceiling is
#                              refused: you may not call 4 blocking MAJOR converged.
#   arm E, the accumulator  -- READS IT. A plateau INSIDE the criteria is a series that MAY
#                              exit, so it is not a cycle that cannot terminate. Not a stall.
#   arm B, the NOT_MET half -- DOES NOT READ IT, and stays keyed on a fully clean residue.
#                              A reviewer holding 1-3 blocking MAJOR and choosing to run
#                              another pass is making a legitimate call, not an error.
#
# WHY THAT ASYMMETRY, MEASURED RATHER THAN REASONED. The first cut of this change made arm B a
# BICONDITIONAL -- NOT_MET at or below the ceiling was an error, on the principle that the
# residue decides the verdict. Driven over the reference consumer's own history, that spelling
# turned 32 of its 75 adversarial series from PASS to FAIL, with 0 going the other way. Every
# one of the 32 was a mid-cycle pass that stamped NOT_MET at 1-3 blocking MAJOR, which was the
# CORRECT verdict under the criteria in force when it was written. A criteria loosening must
# not retroactively convict correct data; `mechanism-design.md` says a check must not error on
# correct data, and this is that rule meeting a real corpus. The same run against this spelling
# is 75/75 unchanged.
#
# The residue still decides the verdict in the direction that matters: it decides what you may
# NOT claim. What you may DECLINE to claim is the reviewer's judgment.
CRITICAL_EXIT_CEILING=0
MAJOR_EXIT_CEILING=3
# THE BLOCKING FORMULA, declared once (BL-1175 item 6). merge-adversarial-shards.sh loads this function
# (ri_formula_load) as it reads the ceilings above; the main loop below calls it for arms B and E.
#   blocking_major <major> <underived> <repair_introduced> -> BLOCKING_MAJOR
#   = major - max(underived, repair_introduced). No per-finding underived marker exists, so the max avoids
#   subtracting one MAJOR twice. An underived count above major subtracts nothing (arm B refuses it).
#   CRITICAL is not in it: a CRITICAL always blocks, whatever its class.
blocking_major() {
  local m="$1" u="${2:-0}" r="${3:-0}" x
  BLOCKING_MAJOR="$m"
  [ -n "$m" ] && [ "$u" -le "$m" ] 2>/dev/null || return 0
  x="$u"
  [ "$r" -gt "$x" ] 2>/dev/null && x="$r"
  [ "$x" -le "$m" ] && BLOCKING_MAJOR=$((m - x))
  return 0
}
# THE PROVISIONAL PASS, declared once; merge-adversarial-shards.sh loads both functions as it loads blocking_major.
# A pass inside MAJOR_EXIT_CEILING only because the repair-introduced count was subtracted does not close the
# series: its MAJORs are repaired and ONE full-width pass, the confirming pass, decides. The confirming pass is not
# provisional again: it closes on the same discount, and numbered 3 or more and not met it caps as any pass does.
#   provisional_counts <ceiling> <critical> <major> <underived> <repair_introduced> -> 0 when the counts are inside
#     the ceiling only through repair_introduced: major - underived > ceiling >= major - max(underived, repair_introduced)
#   provisional_pass <ceiling> <merged 0|1> <attestation> <share measure> <verdict> <critical> <major> <underived>
#     <repair_introduced> -> 0 when the pass is provisional: merged, attested, measured by words, stamped
#     EXIT_CONDITION_NOT_MET, 0 CRITICAL, and provisional_counts holds. The verdict is part of it: a confirming pass
#     that closed MET, or a pass a shard stamped DIVERGENT_HARD_BLOCK, can have the same counts and is neither.
# Anything absent or unreadable is not provisional. A pass merged before the measure was named carries none.
provisional_counts() {
  local n
  for n in "$@"; do case "$n" in ""|*[!0-9]*) return 1 ;; esac; done
  [ "$2" -eq 0 ] && [ $(($3 - $4)) -gt "$1" ] || return 1
  blocking_major "$3" "$4" "$5"
  [ "$BLOCKING_MAJOR" -le "$1" ]
}
provisional_pass() {
  [ "$2" = 1 ] && [ "$3" = attested ] && [ "$4" = words ] && [ "$5" = EXIT_CONDITION_NOT_MET ] || return 1
  provisional_counts "$1" "$6" "$7" "$8" "$9"
}

# THE DISPATCH-ID GRAMMAR, declared once; merge-adversarial-shards.sh reads both lines from here as
# it reads the ceilings above. The PREFIXES are what arm K and K3 accept as "carries an id": a
# merged `shard_tool_use_ids:` token is `<key>=<prefix><more>`. The ERE is a REAL harness id, the only
# self-reported value the merge compares. Derived from what subagent metas carry on the operator's
# machine (`toolUseId` across ~/.claude/projects/*/*/subagents/, 11551 ids): `toolu_` and 24
# base64url characters, `[0-9A-Za-z_-]` (9079; 139 of them carry `-` or `_`, as in
# `toolu_-lekg_1HYXyz7m029Dhl7p8n`), `toolu_`, 13 digits, `_` and a counter (2472), and `call_` and
# 32 hex characters under a local-model lead (none in that recount; kept because the prefix list
# declares `call_`). A fabricated `toolu_cross1_g1_dispatch` matches none of the three. Every ERE
# alternative opens with a declared prefix.
DISPATCH_ID_PREFIXES="toolu_ call_"
DISPATCH_ID_ERE='^(toolu_[0-9A-Za-z_-]{24}|toolu_[0-9]{13}_[0-9]+|call_[0-9a-f]{32})$'

# THE RESOLUTION ENUM -- and the member that is NOT in it is the point.
#
# FREEZE_SCOPE IS DELIBERATELY ABSENT. DIVERGENT_HARD_BLOCK is stamped only when
# `findings_critical_prior_scope` RISES -- CRITICALs found in text a previous pass
# had ALREADY reviewed, which is text that is ALREADY FROZEN. Freezing it again
# removes nothing: the verification pass reads the same bytes, finds the same
# CRITICALs, and stamps NOT_MET. Freezing can never clear a prior-scope hard block,
# BY CONSTRUCTION.
#
# This is not hypothetical. On the reference consumer the lead offered "freeze the
# brief and ship it" as its starred recommendation, the operator authorized it, and
# it could not pass this gate -- because no wording of it ever could. An enum member
# that cannot fire reads exactly like one that passes.
#
# (FREEZE is the right remedy for a MOVING ARTIFACT -- arm D's SCOPE_GREW branch --
# which is a different failure with a different shape. The two got conflated because
# they look alike from the outside. They have opposite remedies.)
VALID_RESOLUTIONS="REVERT_REPAIR CHANGE_APPROACH CUT_SCOPE RESTART_CYCLE REOPEN_AFTER_MET"

# THE ERA OF THE CAP (arm M, CAPPED) AND THE DERIVED WIDTH (arm N), ONE EVENT FOR THE GATE AND THE HOOKS.
# A series is BOUND when the installed rulebook above its passes
# (`.claude/skills/ai-dlc/steps/_gate-procedures.md`, the first found walking up from the series' first
# pass) carries ERA_TOKEN, AND its FIRST pass's invoked_at is at or after the OLDEST commit that added
# ERA_TOKEN to that installed file ON THIS BRANCH (`git log --first-parent --diff-merges=first-parent -S`,
# committer date, UTC): a token that arrives by a merge is dated by the merge, never by the commit on
# the merged branch, which predates its arrival here. Never the engine's install
# commit: an engine self-update lands before the rulebook's reconcile merge, and a series opened between
# the two is still under the old rulebook. The hooks reach the same verdict because they do not compute
# it: they read `--cycle-state`, which calls the same era_resolve.
#   no installed rulebook, or no token in it     NOTOKEN: neither arm binds, and nothing is printed.
#   token, first pass before the commit          LEGACY: nothing binds; the gate prints PENDING.
#   token, first invoked_at not ISO 8601 UTC     LEGACY.
#   token, inside a git work tree with no commit adding it (untracked, only uncommitted, or a shallow
#   clone, whose boundary commit `-S` would read as the install)   LEGACY: the commit that will add it
#                                                postdates every series now on disk, so this is the
#                                                verdict the committed state gives them.
#   token, and no git work tree at all           BOUND: the installed token is the only evidence, and
#                                                every series is bound.
# ONE IMPLEMENTATION. ERA_TOKEN, era_cmp and era_resolve are read by merge-adversarial-shards.sh from
# this file (count-guarded, as it reads at_key), so the merge stamps its derived set exactly where arm N binds.
ERA_TOKEN='A p3 that does not stamp'
# THE NARROWING ERA (BL-911): document and subject passes are narrowed by part content only in a series
# BOUND under this second token, resolved by the same era_resolve (the merge swaps it in for one call,
# d_nera); a LEGACY or NOTOKEN series keeps the full map with a `full width:` reason. Read by the merge.
NARROW_ERA_TOKEN='narrows by part content'
ERA_STATE=""
ERA_STAMP=""
ERA_ROOT=""
# era_cmp <first invoked_at> <stamp> -> 0 when the series opened at or after the stamp. Fork-free.
era_cmp() {
  local a="${1:0:19}"
  case "$a" in [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]) ;; *) return 1 ;; esac
  ! [[ "${a}Z" < "$2" ]]
}
# era_resolve <series first pass file> <its invoked_at> -> ERA_STATE notoken|legacy|bound, ERA_STAMP,
# ERA_ROOT. Computed once per process, lazily: only a run with a cap or width candidate pays for it.
era_resolve() {
  [ -z "$ERA_STATE" ] || return 0
  local w g
  ERA_STATE=notoken; ERA_STAMP=""; ERA_ROOT=""
  w="$(cd "$(dirname "$1")" 2>/dev/null && pwd)"
  while [ -n "$w" ]; do
    if [ -f "$w/.claude/skills/ai-dlc/steps/_gate-procedures.md" ]; then ERA_ROOT="$w"; break; fi
    w="${w%/*}"
  done
  [ -n "$ERA_ROOT" ] || return 0
  grep -qF -- "$ERA_TOKEN" "$ERA_ROOT/.claude/skills/ai-dlc/steps/_gate-procedures.md" 2>/dev/null || return 0
  # One subshell: `NOGIT`, `NOSTAMP`, or the oldest committer date (UTC) of a commit adding the token.
  # A git hook exports GIT_DIR/GIT_WORK_TREE, which would redirect `git -C`; unset, as arm K does.
  g="$( ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
    command -v git >/dev/null 2>&1 || { echo NOGIT; exit 0; }
    [ "$(git -C "$ERA_ROOT" rev-parse --is-inside-work-tree 2>/dev/null)" = true ] || { echo NOGIT; exit 0; }
    [ "$(git -C "$ERA_ROOT" rev-parse --is-shallow-repository 2>/dev/null)" = false ] || { echo NOSTAMP; exit 0; }
    s="$(TZ=UTC0 git -C "$ERA_ROOT" log --first-parent --diff-merges=first-parent --no-patch --no-color -S"$ERA_TOKEN" --date=format-local:%Y-%m-%dT%H:%M:%SZ --format=%cd \
      -- .claude/skills/ai-dlc/steps/_gate-procedures.md 2>/dev/null | tail -n 1)"
    echo "${s:-NOSTAMP}" ) )"
  case "$g" in
    NOGIT) ERA_STATE=bound ;;
    [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z)
      ERA_STAMP="$g"; ERA_STATE=bound; era_cmp "${2:-}" "$ERA_STAMP" || ERA_STATE=legacy ;;
    *) ERA_STATE=legacy ;;
  esac
}
# THE CAP. A pass numbered 3 or more that does not stamp EXIT_CONDITION_MET caps its series. Keyed on
# the pass NUMBER, never on its position in the series (s321 architecture starts at p2).
cap_capped() { case "${1:-}" in ""|*[!0-9]*) return 1 ;; esac; [ "$1" -ge 3 ] && [ "$2" != "EXIT_CONDITION_MET" ]; }
# n_keys <shard_tool_use_ids value> -> its NUMERIC keys de-padded, sorted, space-joined (cross keys dropped).
n_keys() {
  printf '%s\n' $1 | awk -F"$PAIR_SEP" -v re="^(${DISPATCH_ID_PREFIXES// /|})." 'NF >= 2 && $1 ~ /^[0-9]+$/ && $2 ~ re { print $1 + 0 }' \
    | LC_ALL=C sort -n -u | tr '\n' ' '
}

# Passes that found CRITICALs in scope the previous pass never saw. Derived from
# findings_critical vs findings_critical_prior_scope; Check D turns it into the
# remedy. Stays 0 for a pre-v0.52.0 series (absent field => prior == crit).
SCOPE_GREW=0

ERRORS=0
UNADJUDICABLE=0   # ordering/vocabulary broken: we cannot say anything about this cycle
# A PASS OVER AN UNBOUNDED SCAN IS NOT THE PASS THIS GATE MEANS TO GIVE, AND IT LOOKED
# IDENTICAL. F6 bounds the citation scan to the moment the record claims, and `cite_ts` requires
# `T` between the date and the time -- so a space, a lowercase `t` or a date-only value yields no
# bound and the record is verified against the whole window instead of the instant it names, by a
# one-character edit to the field the writer controls. Not refused: a record whose field carries
# no parseable timestamp may still cite a real operator turn, and refusing it would fail a good
# citation for a reason that is not about whether the operator spoke. COUNTED, and printed on the
# PASS line, so a gate log tells a bounded pass from an unbounded one.
CITE_UNBOUNDED=0
ERR_SEEN=""   # every message err printed, so the gate can tell a reported after-state failure from a silent one
err() {
  ERRORS=$((ERRORS + 1))
  ERR_SEEN="$ERR_SEEN$2"
  [ "$CYCLE_STATE" -eq 1 ] && { printf 'FAIL (%s): %s\n' "$1" "$2" >&2; return; }
  printf 'FAIL (%s): %s\n' "$1" "$2"
}

if [ "$CYCLE_STATE" -eq 0 ]; then
  echo "adversarial convergence -- ${#SORTED[@]} pass artifact(s)"
  echo
fi

# --- ORDERING ---------------------------------------------------------------
# Report what could not be chained, rather than folding it in and adjudicating the fold.
for f in "${UNORDERABLE[@]:-}"; do
  [ -n "$f" ] || continue
  UNADJUDICABLE=1
  err "ORDER" "$f carries no pass number in its filename (expected \`pass<N>\` or \`p<N>\`).
      It cannot be placed in the series, and C/D are order-dependent: chaining it on a
      guess is how a 13-pass cycle got adjudicated in the order 1,10,11,12,13,2,3..."
done
if [ -n "$DUPES" ]; then
  UNADJUDICABLE=1
  err "ORDER" "two or more artifacts claim the same pass number ($(printf '%s' "$DUPES" | sed 's/^0*//' | tr '\n' ' ')).
      Any chaining is a guess. Give each pass a distinct number."
fi
# NO PASS COULD BE ORDERED: every file is UNORDERABLE, so the series below is empty. Stop on the
# ORDER findings: every arm past here judges the ordered series, and arm D on an empty one reports a
# terminal pass with no path. --cycle-state keeps its un-adjudicable contract (exit 1, empty stdout).
if [ "${#SORTED[@]}" -eq 0 ]; then
  [ "$CYCLE_STATE" -eq 1 ] && exit 1
  echo "FAIL: $ERRORS convergence violation(s)."
  exit 1
fi

# THE ORDERING KEY FOR `invoked_at`, owned here and EVAL'D by merge-adversarial-shards.sh
# (count-guarded, the way join-remediator-shards.sh takes repair_field), so arm G and the
# merge's earliest-shard pick order by one definition. The raw strings do not order across the
# two stamped forms: `.` sorts before `Z`, so `...:19.497Z` compares EARLIER than `...:19Z`.
# The key is the seconds prefix plus the fraction right-padded to nine digits, so both forms
# order by time and `19Z` equals `19.000Z`. Fork-free; sets AT_KEY. Keep it ONE line beginning
# `at_key() {` -- that line is what the merge extracts.
at_key() { local f="${1:19}"; f="${f#.}"; f="${f%Z}"; f="${f}000000000"; AT_KEY="${1:0:19}.${f:0:9}"; }

# THE COMPARISON KEY FOR AN `artifact_sha` VALUE (a pass's, or a resolution record's
# before/after). Two shapes are legal: one sha, or -- for a pass merge-adversarial-shards.sh
# joined from shards -- a list of `<stem>=<sha>` pairs, one per story. A list is keyed as its
# pairs sorted by stem, so two lists are equal exactly when every stem carries the same sha,
# whatever order each was written in. Anything else keeps the old hex-only reading, which
# every single-file series was already compared on.
# THE OLD READING WAS `tr -cd '0-9a-fA-F'` ON EVERY VALUE, and on a list it concatenated the
# hex letters of the stem NAMES with the shas: a record listing the same stories in another
# order read as a different state (F4 "never saw"), so a sharded hard block could not be
# resolved by a genuine revert. Sets SHA_KEY. Forks only for a list, to sort it.
# The list is word-split UNQUOTED on purpose, so globbing is off for the split: a stem carrying
# `*` or `?` would otherwise expand against the working directory. Restored on every return.
# THE PAIR SEPARATOR IS `=` OR `@`, and the key is built in the `=` form, so a record written in
# either form compares equal to the same bytes written in the other. `@` exists because a
# keyword-bearing stem before `=` is the shape gitleaks generic-api-key matches in a consumer.
# READERS FIRST: emitters and teachers stay on `=` until a later release, because a consumer pull
# can carry this validator or the schema apart from the scripts and roles that write the lists.
# `[=@]` is the one separator class; PAIR_SEP carries it to every awk split below.
PAIR_SEP='[=@]'
sha_key() {
  local v="$1" t glob_off=0
  case "$-" in *f*) glob_off=1 ;; esac
  set -f
  case "$v" in
    *[=@]*)
      SHA_KEY=""
      for t in $v; do
        case "$t" in [!=@]*[=@][0-9a-fA-F]*) ;; *) SHA_KEY="$(printf '%s' "$v" | tr -cd '0-9a-fA-F')"; [ "$glob_off" = 1 ] || set +f; return 0 ;; esac
      done
      SHA_KEY="$(printf '%s\n' $v | tr 'A-F@' 'a-f=' | LC_ALL=C sort | tr '\n' ' ')"
      SHA_KEY="${SHA_KEY% }" ;;
    *) SHA_KEY="$(printf '%s' "$v" | tr -cd '0-9a-fA-F')" ;;
  esac
  [ "$glob_off" = 1 ] || set +f
}

PREV_CRIT=""
PREV_FILE=""
PREV_MAJOR=""
PREV_AT=""
PREV_AT_KEY=""
LAST_VERDICT=""
LAST_FILE=""
LAST_CRIT=""
LAST_MAJOR=""

# Per-pass arrays. Arm F chains a divergent pass to its successor, so it needs the
# series as a whole, not a rolling window. Arm H (repair-record) needs each pass's
# severity residue and its bare pass number, neither of which survives the rolling
# PREV_*/LAST_* window.
P_FILE=()
P_VERDICT=()
P_SHA=()
P_RESOLVES=()
P_AT=()
P_CRIT=()
P_MAJOR=()
P_RI=()
P_RI_HAS=()
P_NUM=()
# Arm C's verdict per pass, held until the series is known (see the arm-C resolution block
# after arm F). P_CDIV[i] is 1 iff pass i diverged on prior scope without stamping
# DIVERGENT_HARD_BLOCK; P_CDIV_MSG[i] is the error arm C would raise for it, rendered here
# because PREV_CRIT and PREV_FILE are rolling and are gone by the time it is raised.
P_CDIV=()
P_CDIV_MSG=()

# --- E. STALL (the plateau rung) --------------------------------------------
# Rule 8 had exactly two terminal states: CONVERGED (at the exit criteria) and DIVERGENT
# (CRITICALs rising). Everything else was "run another pass", unbounded. There was no cap
# and no plateau detector anywhere in core. The criteria themselves are declared once, at
# CRITICAL_EXIT_CEILING / MAJOR_EXIT_CEILING above; this arm reads them rather than
# restating the numbers.
#
# S290's brief cycle sat at CRITICAL=0 / MAJOR=1 for passes 11, 12 and 13 -- thirteen
# passes, ~12 hours -- and NOTHING fired. It was not converging (MAJOR>0) and not diverging
# (CRITICALs at zero), so it fell through both rungs into "keep going". Worse, Check D's own
# advice for that shape was *"run another pass to a clean verdict"* -- which is the
# instruction that produced passes 11, 12 and 13.
#
# The shape is REPAIR-INDUCED, and that is what makes another pass futile: the artifact
# keeps asserting a universally-quantified claim nobody verified mechanically; each pass
# falsifies it with one more counterexample and the repair rewrites the prose. Another
# pass buys another counterexample. The remedy is not another pass.
#
# THRESHOLD, BACKTESTED (not chosen for elegance). Against every adversarial series the
# reference consumer has with severity data -- s289-rr, s289-teststrategy, s290-brief:
#   K=2  fires on s290-brief at pass 13. No false fire: it never blocks a cycle that had
#        already stamped EXIT_CONDITION_MET.
#   K=3  fires NOWHERE in the entire corpus -- including the 13-pass loop it exists to
#        catch. A rung that has never fired is indistinguishable from no rung.
#
# THAT BACKTEST NO LONGER SUPPORTS K=2 AND IS KEPT AS HISTORY, NOT AS EVIDENCE. It was taken
# when any nonzero blocking MAJOR counted toward the run. s290-brief's plateau was 0 CRITICAL
# / 1 blocking MAJOR, which is INSIDE the new exit criteria, so under MAJOR_EXIT_CEILING=3 the
# one series this threshold was calibrated on no longer accumulates a run at all. K is
# therefore uncalibrated against consumer data: the corpus holds no series that plateaus above
# the ceiling, so no value of K can be shown to fire or to false-fire on it. K=2 is retained
# because it is the value the arm shipped with and the reachability of the arm is asserted by
# the fixture rather than by the corpus -- NOT because a measurement chose it. Re-backtest when
# a consumer series plateaus above the ceiling; until one does, this rung's only live evidence
# is check-24's `stalled` case.
STALL_THRESHOLD=2
STALL_RUN=0
STALL_FROM=""
# v0.59.0 -- THE PEAK. Hoisting E out of the terminal `case` is NOT sufficient on its
# own, and believing it was is how this nearly shipped still-broken. On the live series
# STALL_RUN reaches 3 at p13/p14 and then RESETS at p15 (a CRITICAL appears, which is
# arm C's business). At the terminal pass the RUN is 0 -- so a hoisted E keyed on the
# run is still false, and still silent, on the exact series it was written for.
# The stall is a property of the SERIES, so remember its peak.
STALL_PEAK=0
STALL_PEAK_FROM=""
STALL_PEAK_AT=""

k2_sha() {  # $1 file -> sha256 hex on stdout; the merge's own spelling
  if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1
  else sha256sum "$1" | cut -d' ' -f1; fi
}
k2_resolve_file() {  # $1 pass file, $2 artifact token -> K2_FILE (empty when no FILE resolves)
  K2_FILE=""
  kt="$2"
  [ -n "$kt" ] || return 0
  case "$kt" in */) return 0 ;; /*) [ -f "$kt" ] && K2_FILE="$kt"; return 0 ;; esac
  case "$1" in /*/*) kd="${1%/*}" ;; */*) kd="$PWD/${1%/*}" ;; *) kd="$PWD" ;; esac
  while [ -n "$kd" ]; do
    if [ -f "$kd/$kt" ]; then K2_FILE="$kd/$kt"; return 0; fi
    kd="${kd%/*}"
  done
  return 0
}
# THE RECOVERY OF NOTARIZED BYTES (arm J2's story-id set, and the ATTESTATION's `differs` pass). The notarized
# sha is a sha256 and the repository may be sha1, so `--find-object` cannot resolve it; every committed version of
# the path (`git log --all`) is hashed until one matches. ONE history walker serves both readers.
# $1 the file, $2 the sha256 wanted, $3 the file to write -> J2T_BEFORE ($3, holding those bytes) or empty.
j2t_recover() {
  local d b c
  J2T_BEFORE=""
  command -v git >/dev/null 2>&1 || return 0
  d="$(dirname "$1")"; b="${1##*/}"
  for c in $( ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
                git -C "$d" log --all --format=%H -- "./$b" ) 2>/dev/null); do
    ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
      git -C "$d" show "${c}:./$b" ) > "$3" 2>/dev/null || continue
    if [ "$(k2_sha "$3")" = "$2" ]; then J2T_BEFORE="$3"; return 0; fi
  done
}
# $1 pass file -> `<underived> <repair_introduced> <has_ri> <merged> <measure> <paired>`: the header lines the main
# loop reads (`-` for an absent count; has_ri 1 only when the line is present; merged 1 only when the block carries
# `shard_tool_use_ids:`, a line only the merge writes; measure the first word of `repair_share_measure:`, `-` when
# absent; paired `findings_critical_paired:`, 0 when absent). Every field is non-empty: two readers split it by position.
ac_hdr_counts() {
  awk '/SKILL_INVOCATION_PROVENANCE v1/ { inblk = 1; next } /SKILL_INVOCATION_PROVENANCE_END/ { inblk = 0 }
    inblk && !("u" in g) && /^findings_major_underived:/ { g["u"] = 1; v = $0; sub(/^findings_major_underived:/, "", v); gsub(/[^0-9]/, "", v); u = v }
    inblk && !("r" in g) && /^findings_major_repair_introduced:/ { g["r"] = 1; v = $0; sub(/^findings_major_repair_introduced:/, "", v); gsub(/[^0-9]/, "", v); r = v }
    inblk && /^shard_tool_use_ids:/ { s = 1 }
    inblk && !("m" in g) && /^repair_share_measure:/ { g["m"] = 1; sh = $2 }
    inblk && !("p" in g) && /^findings_critical_paired:/ { g["p"] = 1; v = $0; sub(/^findings_critical_paired:/, "", v); gsub(/[^0-9]/, "", v); pq = v }
    END { print (u == "" ? "-" : u), (r == "" ? "-" : r), ("r" in g) ? 1 : 0, s + 0, (sh == "" ? "-" : sh), pq + 0 }' "$1"
}

# A SIBLING ASKED IN PROCESS (BL-1175 item 15). The merge and the seal are sourced in a subshell and their own entry
# (merge_main, seal_main) answers, so no second program is started; the subshell keeps their functions, globals and `exit`
# out of this shell, and its stdout, stderr and exit status are the program's. The isolation covers exactly this: shell
# options (-u, -f, -e, -x, pipefail), IFS and OPTIND are reset, and ERA_TOKEN ERA_STATE ERA_STAMP ERA_ROOT NARROW_ERA_TOKEN
# BLOCKING_MAJOR PREV_FILE PREV_CRIT are unset. Every other validator global and every validator function stays visible to
# the sourced file. An absent file answers 127, as the missing-script start did. $1 the sibling, $2 its entry, the rest
# its arguments.
ac_inproc() {
  [ -f "$1" ] || return 127
  (
    set +eufx +o pipefail; IFS=$' \t\n'; OPTIND=1; hash -r
    unset ERA_TOKEN ERA_STATE ERA_STAMP ERA_ROOT NARROW_ERA_TOKEN BLOCKING_MAJOR PREV_FILE PREV_CRIT
    . "$1" || exit 90
    ent="$2"; shift 2
    "$ent" "$@"
  )
}
# ONE BATCH FOR A SERIES' RE-DERIVATIONS (BL-1175 item 15). Arms N and R each re-derive per pass through the merge;
# `merge_main --batch` answers every candidate pass in one in-process call, each pass's own output and its own exit status.
# $1 the merge, then `derived-set:<pass>` / `repair-introduced:<pass>` arguments -> $AC_T/batch.<n>.out and batch.<n>.rc
# for the n-th argument. A row the merge never wrote (it died mid-batch) has no .rc.
ac_batch() {
  local m="$1"
  shift
  rm -f "$AC_T"/batch.*.out "$AC_T"/batch.*.rc
  ac_inproc "$m" merge_main --batch "$@" 2>/dev/null | awk -v d="$AC_T/batch" '
    /^@@BATCH-END [0-9]+$/ { f = d "." k ".rc"; print $2 > f; close(f); close(d "." k ".out"); k = 0; next }
    /^@@BATCH [0-9]+$/ { k = $2; f = d "." k ".out"; printf "" > f; next }
    k > 0 { print > (d "." k ".out") }'
}
ac_batch_get() { # $1 argument number -> B_OUT, B_RC (exit 2 when the merge wrote no row)
  B_OUT=""; B_RC=2
  [ -f "$AC_T/batch.$1.rc" ] || return 0
  B_RC="$(<"$AC_T/batch.$1.rc")"; B_OUT="$(<"$AC_T/batch.$1.out")"
}
# THE ATTESTATION (BL-1175 items 11 and 13). The merge appends a `program:merge-adversarial-shards` row for
# every pass file it writes to the tracked write ledger; `content-seal.sh --program-row` answers, in one ledger
# read for the whole series, whether the newest such row records the bytes on disk (at any clone root).
#   attested   the row records the bytes: the header counts are believed.
#   differs    the pass HAS a row and its bytes are not the row's: `findings_major_underived:` and
#              `findings_major_repair_introduced:` are NOT believed and read 0, so every MAJOR blocks (arms B and
#              E), and `findings_critical:` / `findings_major:` read as the larger of the header and the body's own
#              finding headings (`merge-adversarial-shards.sh --body-counts`, one in-process call for the series), so lowering
#              a header count alone buys no exit. A finding deleted from the body together with its count is not seen.
#              Where git history holds a version of the pass whose sha256 is the row's, those bytes are recovered
#              (j2t_recover) and ALL their header counts are believed instead, CRITICAL and MAJOR as the larger of
#              the recovered and the body's; shallow or absent history, or no match, is the disbelief above.
#   none       no row (a pass merged before the merge wrote rows, or no ledger): counts believed as recorded; a merged
#              pass 2 or later that subtracts an underived or repair-introduced count prints one PENDING line. In a
#              series opened under the era token (era-token.sh's ai_dlc_era_open), where the merge writes a row for
#              every pass it writes, that pass's underived and repair-introduced counts are NOT believed and read 0,
#              with a NOTE instead: a lost row, an unreadable or malformed ledger, or no ledger at all. Pre-era: PENDING.
# `repair_introduced_keys:` is never disbelieved (keys only make J3 stricter). An unreadable ledger attests nothing.
[ -f "$(dirname "${BASH_SOURCE[0]}")/era-token.sh" ] && . "$(dirname "${BASH_SOURCE[0]}")/era-token.sh"
declare -F ai_dlc_era_open >/dev/null || ai_dlc_era_open() { AI_DLC_ERA_OPEN=""; return 1; }
P_ATT=()
P_PROV=(); prov=0; prov_shape=0
P_BC=()
P_REC=()
att_st=""
case "${SORTED[0]}" in */planning-artifacts/*) att_st="${SORTED[0]%%/planning-artifacts/*}" ;; esac
if [ -n "$att_st" ] && [ -f "$att_st/planning-artifacts/.artifact-writes.jsonl" ]; then
  att_seal="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/content-seal.sh"
  att_rc=0; att_out="$(ac_inproc "$att_seal" seal_main --program-row "$att_st" merge-adversarial-shards "${SORTED[@]}" 2>/dev/null)" || { att_rc=$?; att_out=""; }
  [ "$att_rc" -ne 2 ] || echo "WARN (ATTESTATION): ledger $att_st/planning-artifacts/.artifact-writes.jsonl unreadable -- every pass read as unattested-none" >&2
  [ -n "$att_out" ] || [ "$att_rc" -eq 2 ] || [ "$CYCLE_STATE" -eq 1 ] || echo "NOTE (ATTESTATION): the write ledger under $att_st could not be read through $att_seal; no merged pass is attested"
  att_i=0; att_c=(); att_ci=()
  while IFS= read -r att_l; do
    [ -n "$att_l" ] || continue
    P_ATT[$att_i]="${att_l##*$'\t'}"
    [ "${P_ATT[$att_i]}" != differs ] || { att_c+=("${SORTED[$att_i]}"); att_ci+=("$att_i"); }
    att_i=$((att_i + 1))
  done <<< "$att_out"
  if [ "${#att_c[@]}" -gt 0 ]; then
    att_merge="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/merge-adversarial-shards.sh"
    att_bc="$(ac_inproc "$att_merge" merge_main --body-counts "${att_c[@]}" 2>/dev/null)" || att_bc=""
    # THE ROW'S BYTES (BL-1175 item 13): the ledger row holds only a sha256, so the bytes the merge wrote are
    # recovered from git history by content (j2t_recover) and their header counts are the ones believed. Shallow or
    # absent history, or no version hashing to the row: no recovery, the disbelief below. One jq for the series, the
    # row per path the way content-seal.sh --program-row keys it (newest row wins).
    att_sp="$(cd "$att_st" 2>/dev/null && pwd -P)" || att_sp=""
    att_sn="${att_st%/}"; att_sn="${att_sn##*/}"
    att_tab="$(jq -rn '
      reduce (inputs | select(type == "object") | select(.kind == "content-seal") | select(.actor == "program:merge-adversarial-shards")
              | select((.path | type) == "string")) as $x ({}; .[$x.path] = ($x.sha256 // ""))
      | to_entries[] | .key + "\t" + (.value | tostring)' "$att_st/planning-artifacts/.artifact-writes.jsonl" 2>/dev/null)" || att_tab=""
    att_k=0
    for att_f in "${att_c[@]}"; do
      att_idx="${att_ci[$att_k]}"; att_k=$((att_k + 1))
      att_fd="${att_f%/*}"; [ "$att_fd" != "$att_f" ] || att_fd=.
      att_lp="$(cd "$att_fd" 2>/dev/null && pwd -P)" || continue
      [ -n "$att_sp" ] || continue
      att_key="${att_sn}/${att_lp#"$att_sp"/}/${att_f##*/}"
      att_dig="$(printf '%s\n' "$att_tab" | awk -F '\t' -v k="$att_key" '$1 == k { d = $2 } END { print d }')"
      [ -n "$att_dig" ] || continue
      j2t_recover "$att_f" "$att_dig" "$AC_T/att-rec-$att_idx"
      [ -n "$J2T_BEFORE" ] || continue
      att_rc_h="$(ac_hdr_counts "$J2T_BEFORE")"
      att_rc_c="$(severity_count "$J2T_BEFORE" CRITICAL)"; att_rc_m="$(severity_count "$J2T_BEFORE" MAJOR)"
      P_REC[$att_idx]="${att_rc_c:--} ${att_rc_m:--} $att_rc_h"
    done
    att_i=0
    while IFS="$(printf '\t')" read -r _ att_bcc att_bcm; do
      [ -n "$att_bcm" ] || continue
      P_BC[${att_ci[$att_i]}]="$att_bcc $att_bcm"; att_i=$((att_i + 1))
    done <<< "$att_bc"
  fi
fi
att_i=0

for f in "${SORTED[@]}"; do
  raw_verdict="$(block_field "$f" 'verdict')"
  verdict="$(normalize_verdict "$raw_verdict")"
  crit="$(severity_count "$f" CRITICAL)"
  major="$(severity_count "$f" MAJOR)"

  # findings_major_underived partitions the MAJOR count the way prior_scope partitions the
  # CRITICAL one: of your MAJORs, how many are underived-but-not-falsified -- a count, a
  # universal, a call-site list or a negative asserted with no derivation, which you have NOT
  # shown to be false. `adversary.md` grades those a MAJOR "whether or not you can yet falsify
  # it", so UNPROVEN used to block the exit exactly as hard as WRONG, and the discharge for
  # unproven is to ADD a derivation -- an edit, which is what the next pass reviews.
  #
  # ABSENT MEANS ZERO, AND THAT IS THE OPPOSITE DEFAULT TO prior_scope's ON PURPOSE. There,
  # absent means ALL, because assuming a cycle has not progressed is the safe assumption. Here
  # the safe assumption is that a MAJOR blocks: absent => underived := 0 => `blocking` is
  # exactly `major` => this degrades to EXACTLY the pre-split predicate. Every block written
  # before this field existed keeps its verdict, and a producer that never emits it can only be
  # stricter, never laxer. A default of "all" here would let an omission RELEASE the exit.
  #
  # findings_major_repair_introduced (BL-1175 item 6) is the MERGE's count of MAJORs the predecessor's repair
  # wrote (merge-adversarial-shards.sh, THE REPAIR-INTRODUCED CLASS). ABSENT MEANS ZERO, as underived does,
  # and it is read only from a MERGED pass (its block carries `shard_tool_use_ids:`, a line only the merge
  # writes): a pass an adversary wrote itself never classes its own findings. Arm R re-derives it at the gate.
  # One read for the three lines: each value is block_field's (the first line of that key in a block),
  # with every non-digit dropped.
  set -- $(ac_hdr_counts "$f")
  underived="${1:--}"; ri="${2:--}"; ri_has="${3:-0}"
  [ "$underived" = "-" ] && underived=0
  [ "${4:-0}" = 1 ] || ri_has=0
  # findings_critical_paired: how many CRITICALs the merge counted once although a part shard and the cross shard both
  # filed them. ABSENT MEANS ZERO, and it is read only from a merged pass.
  merged="${4:-0}"; measure="${5:--}"; paired="${6:-0}"
  [ "$merged" = 1 ] || paired=0
  P_RI+=("$ri"); P_RI_HAS+=("$ri_has")
  { [ "$ri" = "-" ] || [ "${4:-0}" != 1 ]; } && ri=0
  att="${P_ATT[$att_i]:-none}"; att_pn="${SORTED_KEY[$att_i]:-0}"; att_i=$((att_i + 1))
  if [ "$att" = none ] && [ "${4:-0}" = 1 ] && [ "$((10#$att_pn))" -ge 2 ] && { [ "$underived" != 0 ] || [ "$ri" != 0 ]; }; then
    att_sb="${f##*/}"; att_fd="${f%/*}"; [ "$att_fd" != "$f" ] || att_fd=.
    if [ -n "$att_st" ] && ai_dlc_era_open "$att_fd" "${att_sb%-adversarial-p*}" "$((10#$att_pn))"; then
      att_msg="NOTE (ATTESTATION): $f has no program:merge-adversarial-shards row in a readable write ledger, and its series opened under the era token, where the merge writes one for every pass it writes; its findings_major_underived=$underived and findings_major_repair_introduced=$ri are not believed and read 0: every MAJOR blocks. Re-merge the pass from its shards (move the file aside first)."
      underived=0; ri=0
    else
      att_msg="PENDING (ATTESTATION): $f has no program:merge-adversarial-shards row in the write ledger (merged before the merge wrote one, or no ledger), so its findings_major_underived=$underived and findings_major_repair_introduced=$ri are believed as recorded."
    fi
    if [ "$CYCLE_STATE" -eq 1 ]; then printf '%s\n' "$att_msg" >&2; else printf '%s\n' "$att_msg"; fi
  fi
  if [ "$att" = differs ]; then
    att_rec="${P_REC[$((att_i - 1))]:-}"
    if [ -n "$att_rec" ]; then
      # `<crit> <major>` then ac_hdr_counts' six fields, of the bytes the merge row records, recovered from git.
      set -- $att_rec
      att_msg="NOTE (ATTESTATION): $f is not attested (its newest program:merge-adversarial-shards row records other bytes); those bytes were recovered from git history and their header counts are read: findings_critical=$1 findings_major=$2 findings_major_underived=${3} findings_major_repair_introduced=${4}."
      if [ "$CYCLE_STATE" -eq 1 ]; then printf '%s\n' "$att_msg" >&2; else printf '%s\n' "$att_msg"; fi
      crit="$1"; major="$2"; underived="$3"; ri="$4"
      [ "$crit" != "-" ] || crit=""
      [ "$major" != "-" ] || major=""
      [ "$underived" != "-" ] || underived=0
      [ "$ri" != "-" ] || ri=0
      [ "${6:-0}" = 1 ] || { underived=0; ri=0; }
      # The measure and the merged mark come from the recovered bytes too: `-` there is a pass that never had the field.
      merged="${6:-0}"; measure="${7:--}"; paired="${8:-0}"; [ "$merged" = 1 ] || paired=0
    elif [ "$underived" != 0 ] || [ "$ri" != 0 ]; then
      att_why="its newest program:merge-adversarial-shards row in the write ledger records other bytes"
      att_msg="NOTE (ATTESTATION): $f is not attested ($att_why), so its findings_major_underived=$underived and findings_major_repair_introduced=$ri are not believed and read 0: every MAJOR blocks. Re-merge the pass from its shards (move the file aside first), or restore the bytes the merge wrote."
      if [ "$CYCLE_STATE" -eq 1 ]; then printf '%s\n' "$att_msg" >&2; else printf '%s\n' "$att_msg"; fi
    fi
    [ -n "$att_rec" ] || { underived=0; ri=0; paired=0; }
    att_bcc="${P_BC[$((att_i - 1))]:-}"; att_bcm="${att_bcc#* }"; att_bcc="${att_bcc% *}"
    # The body heads each paired CRITICAL twice; the pair count is believed only from the recovered bytes.
    [ -z "$att_bcc" ] || [ "$paired" -gt "$att_bcc" ] || att_bcc=$((att_bcc - paired))
    if [ -n "$att_bcm" ] && { { [ -n "$crit" ] && [ "$att_bcc" -gt "$crit" ]; } || { [ -n "$major" ] && [ "$att_bcm" -gt "$major" ]; }; }; then
      att_msg="NOTE (ATTESTATION): $f is not attested and its body heads $att_bcc CRITICAL / $att_bcm MAJOR findings, more than its header's findings_critical=$crit / findings_major=$major; the larger counts are read."
      if [ "$CYCLE_STATE" -eq 1 ]; then printf '%s\n' "$att_msg" >&2; else printf '%s\n' "$att_msg"; fi
      [ -n "$crit" ] && [ "$att_bcc" -gt "$crit" ] && crit="$att_bcc"
      [ -n "$major" ] && [ "$att_bcm" -gt "$major" ] && major="$att_bcm"
    fi
  fi
  blocking_major "$major" "$underived" "$ri"; blocking="$BLOCKING_MAJOR"
  invoked_at="$(block_field "$f" 'invoked_at')"

  P_FILE+=("$f")
  P_VERDICT+=("$verdict")
  sha_key "$(block_field "$f" 'artifact_sha')"; P_SHA+=("$SHA_KEY")
  P_RESOLVES+=("$(block_field "$f" 'resolves_divergence')")
  # invoked_at bounds the pause window: a resolution citation must point at an
  # operator message at or after the divergent pass that opened the block (arm F).
  P_AT+=("$invoked_at")
  P_CRIT+=("$crit")
  P_MAJOR+=("$major")
  P_NUM+=("$(order_key "$f" | sed 's/^0*//')")   # bare pass number for the repair-record glob (arm H)
  # THE PROVISIONAL PASS (declared beside blocking_major): `prev_prov` is the pass before this one's answer.
  prev_prov="${prov:-0}"; prev_shape="${prov_shape:-0}"; prov=0; prov_shape=0
  if provisional_pass "$MAJOR_EXIT_CEILING" "$merged" attested "$measure" "$verdict" "$crit" "$major" "$underived" "$ri"; then
    prov_shape=1; [ "$att" != attested ] || prov=1
  fi
  P_PROV+=("$prov")

  if [ "$CYCLE_STATE" -eq 0 ]; then
    printf '  %s\n' "$f"
    printf '    verdict=%s critical=%s major=%s\n' \
      "${verdict:-<none>}" "${crit:-<unparseable>}" "${major:-<unparseable>}"
  fi

  # --- A. VOCABULARY --------------------------------------------------------
  if [ -z "$verdict" ]; then
    UNADJUDICABLE=1
    err "A -- VOCABULARY" "$f declares no 'verdict:' in its SKILL_INVOCATION_PROVENANCE block.
      A pass with no verdict is un-adjudicable: the cycle cannot be shown to have
      converged, and the gate downstream has nothing to read. Emit one of:
      $VALID_VERDICTS"
  elif ! printf '%s' "$VALID_VERDICTS" | tr ' ' '\n' | grep -qx "$verdict"; then
    UNADJUDICABLE=1
    err "A -- VOCABULARY" "$f declares verdict '$raw_verdict', which is not in the
      enumerated set. Free-text verdicts are why v0.46.0 half-landed. Emit one of:
      $VALID_VERDICTS"
  else
    # v0.59.0 -- THE COUNTS ARE PART OF THE VOCABULARY, and omitting one was a free
    # bypass of arm E. severity_count returns EMPTY on an unparseable pass, and an
    # empty count RESETS the stall run (an un-adjudicable pass proves nothing, so it
    # cannot be counted toward a plateau). Arm A required only `verdict:`. Net effect:
    # drop `findings_major:` from ONE pass and arm E goes dark for the whole series,
    # silently, with the gate still green. A check you can switch off by omission is
    # not a check.
    # Zero migration cost: a pass that declares no verdict already fails A above, and
    # a pass that declares one is required by adversary.md to declare the counts.
    if [ -z "$crit" ] || [ -z "$major" ]; then
      UNADJUDICABLE=1
      err "A -- VOCABULARY" "$f stamps '$verdict' but its severity counts are not derivable
      (findings_critical=${crit:-<missing>}, findings_major=${major:-<missing>}).
      A verdict is adjudicated AGAINST the residue it reports -- arms B, C and E all
      read these. Without them the verdict is an assertion with nothing behind it, and
      arm E in particular goes SILENT for the entire series. Declare both."
    fi
  fi

  # --- G. CHRONOLOGY --------------------------------------------------------
  # A series is a CHAIN: pass N+1 reviews the repair of pass N. That claim is a claim
  # about TIME, and until v0.59.0 nothing checked it.
  #
  # Failure caught: a cycle is RESTARTED (Rule 8's own remedy for a moving artifact --
  # "freeze scope, shrink the sprint, RESTART") and the new cycle writes pass1, pass2,
  # pass3 over the dead cycle's files. The dead cycle ran to p17. Passes p4..p17 are
  # STILL ON DISK. The glob chains them onto the new passes, arm D reads dead-p17 as the
  # terminal artifact, and the gate fails with "the series ends at p17 with
  # DIVERGENT_HARD_BLOCK" -- over a cycle that converged cleanly at new-p3. The lead
  # cannot diagnose it, because every artifact named in the failure is real.
  # Measured: the reference consumer was about to do exactly this.
  # False-positive cost: a backdated or hand-edited `invoked_at`. Both are forgery of
  #   the record the gate reads, and neither should pass.
  # Removal condition: retire when the restart path has run clean for two sprints AND
  #   the archive step is enforced somewhere earlier than here.
  # Compared on at_key, never on the raw string: a pass written 497 ms after its predecessor
  # stamps `19.497Z` against `19Z`, which the raw comparison read as a chronology break.
  if [ -n "$invoked_at" ] && [ -n "$PREV_AT" ] && [ -n "$PREV_FILE" ]; then
    at_key "$invoked_at"
    if [[ "$AT_KEY" < "$PREV_AT_KEY" ]]; then
      err "G -- CHRONOLOGY" "$f claims to follow $PREV_FILE, but it was written FIRST
      ($invoked_at, against $PREV_AT). A pass reviews the repair of the pass before it;
      one that predates its own predecessor reviewed something else.
      TWO THINGS PRODUCE THIS, and they have different remedies. Check which before you act:
        (a) A DEAD CYCLE'S TAIL. A restarted cycle overwrites pass 1..N and leaves N+1..M of
            the ABANDONED series on disk, where the glob chains them onto the new passes and
            the gate adjudicates the corpse. Tell: the out-of-order passes are OLDER than the
            whole live cycle and their content answers a different artifact.
            FIX: archive the abandoned series (the RESTART_CYCLE resolution). Do not delete
            it -- retro reads it.
        (b) A MIS-STAMPED \`invoked_at\`. The pass is genuinely part of this cycle and someone
            typed the wrong date, or stamped a date where a timestamp belongs. Tell: the
            neighbours are contiguous and the content follows on.
            FIX: correct the field to when the pass ACTUALLY ran. Do not back-fit it to make
            this check pass -- the ordering it protects is real.
      Stamp \`invoked_at\` to the second (ISO 8601). A date alone cannot order two passes that
      ran on the same day, which is most of them."
    fi
  fi

  # --- B. CONSISTENCY -------------------------------------------------------
  if [ -n "$crit" ] && [ -n "$major" ]; then
    # THE PARTITION CANNOT EXCEED THE WHOLE, and this arm is the only thing standing between the
    # split and a free exit. Every other guard here reads a residue an author is motivated to
    # report honestly; this one reads the field an author is motivated to inflate, because
    # underived == major buys EXIT_CONDITION_MET outright. Catches a typo and a dishonest field
    # in the same assertion, exactly as arm C does for prior_scope.
    if [ "$underived" -gt "$major" ]; then
      err "B -- CONSISTENCY" "$f declares findings_major_underived=$underived but only
      $major MAJOR. The partition cannot exceed the whole. If the intent was 'all of them',
      write the number: an inflated partition is the one edit that turns this split into a
      free EXIT_CONDITION_MET, which is why it is refused rather than clamped."
    fi
    if [ "$ri" -gt "$major" ]; then
      err "B -- CONSISTENCY" "$f declares findings_major_repair_introduced=$ri but only
      $major MAJOR. The merge counts repair-introduced MAJORs among findings_major; a count above it
      is an edited block. Re-merge the pass."
    fi
    if [ "$verdict" = "EXIT_CONDITION_MET" ] \
       && { [ "$crit" -gt "$CRITICAL_EXIT_CEILING" ] || [ "$blocking" -gt "$MAJOR_EXIT_CEILING" ]; }; then
      err "B -- CONSISTENCY" "$f stamps EXIT_CONDITION_MET while reporting
      $crit CRITICAL and $blocking blocking MAJOR ($major MAJOR less $underived underived$([ "$ri" -eq 0 ] || printf ', or %s repair-introduced where that is more' "$ri")).
      The exit criteria are $CRITICAL_EXIT_CEILING CRITICAL and at most $MAJOR_EXIT_CEILING
      blocking MAJOR (team-roles/adversary.md severity ladder: MINOR/NIT is the nitpick bucket,
      and a MAJOR whose only defect is a missing derivation is counted in
      findings_major_underived and does not block). A CRITICAL, or a blocking MAJOR count above
      the ceiling, is neither. This verdict claims a convergence the residue contradicts."
    fi
    # THE CONFIRMING PASS. A MET that rests on the repair-introduced discount closes the series only right after a
    # provisional pass. Off for a pass that names no measure. A predecessor whose header reads provisional and whose
    # ledger row is gone is PENDING: the merge read that row when it stamped this pass.
    if [ "$verdict" = "EXIT_CONDITION_MET" ] && [ "$merged" = 1 ] && [ "$measure" = words ] && [ "$prev_prov" -eq 0 ] \
       && provisional_counts "$MAJOR_EXIT_CEILING" "$crit" "$major" "$underived" "$ri"; then
      if [ "$prev_shape" -eq 1 ] && [ "${P_ATT[$((att_i - 2))]:-none}" = none ]; then
        [ "$CYCLE_STATE" -eq 1 ] || echo "PENDING (B -- CONSISTENCY): $f closes on the repair-introduced discount after $PREV_FILE, whose header reads provisional and which has no program:merge-adversarial-shards row in a readable write ledger."
      else
        err "B -- CONSISTENCY" "$f stamps EXIT_CONDITION_MET with $major MAJOR less $underived underived, above the
      ceiling of $MAJOR_EXIT_CEILING; only the $ri its predecessor's repair wrote bring it inside, and the pass before it
      (${PREV_FILE:-none}) was not provisional. Such a pass is stamped EXIT_CONDITION_NOT_MET: repair its MAJORs, then
      dispatch ONE full-width pass, which may close on the same discount. Re-merge the pass from its shards."
      fi
    fi
    # KEYED ON A FULLY CLEAN RESIDUE, NOT ON THE CEILING -- see the declaration's own note.
    # A pass holding 1-3 blocking MAJOR may legitimately choose another pass; a pass holding
    # NOTHING has nothing left to find and cannot. A provisional pass is not one: its MAJORs are all
    # repair-introduced, each is still owed its repair, and the confirming pass after it decides.
    if [ "$verdict" = "EXIT_CONDITION_NOT_MET" ] && [ "$prov" -eq 0 ] \
       && [ "$crit" -le "$CRITICAL_EXIT_CEILING" ] && [ "$blocking" -eq 0 ]; then
      err "B -- CONSISTENCY" "$f reports 0 CRITICAL and 0 blocking MAJOR and still stamps
      EXIT_CONDITION_NOT_MET. Under the severity ladder that residue IS 'only nitpicks remain'
      -- the exit condition is MET and there is nothing left for another pass to close. This is
      the S289 pass-4 shape: the review converged, said so in its prose, and then refused to say
      so in the field the gate reads. Stamp EXIT_CONDITION_MET, or reclassify the residue.
      (A residue of 1 to $MAJOR_EXIT_CEILING blocking MAJOR is NOT this case: the criteria let
      you exit there, and declining to is your call. This arm does not fire on it.)"
    fi
  fi

  # --- C. DIVERGENCE (scope-relative) ---------------------------------------
  # findings_critical counts a POPULATION. Comparing two of them across passes
  # assumes both counted the same document -- and between pass N and N+1 the sprint
  # can ADD SCOPE, at which point the comparison is not a comparison.
  #
  # Measured on the reference consumer, S290: CRITICALs ran 3,1,1,2,2,2,3,2 and the
  # bare predicate hard-blocked twice (p4: 2>1, p7: 3>2). BOTH times its stated cause
  # was false. Pass 7, first line: "The rise is NOT pass 6's repairs injecting
  # defects -- I probed those and they hold. Every new CRITICAL is in the scope the
  # sprint ADDED after pass 6 closed." The adversary wrote PROSE to override the field
  # it had just stamped -- v0.48.0's defect inverted, and it cost two operator
  # adjudications. The two conditions have OPPOSITE remedies: "your repairs are bad"
  # vs "the sprint grew; cut it".
  #
  # findings_critical_prior_scope partitions the count: of your CRITICALs, how many
  # sit in text the PREVIOUS pass also reviewed. Only THOSE are comparable.
  #
  # FAIL-CLOSED DEFAULT: absent field => prior := crit => this degrades to EXACTLY
  # the pre-v0.52.0 predicate. It can only make C stricter, never laxer, so the
  # missing field cannot be used to dodge a hard block.
  prior="$(block_field "$f" 'findings_critical_prior_scope' | tr -cd '0-9')"
  [ "$att" = differs ] && prior=""
  [ -z "$prior" ] && prior="$crit"

  # Sanity: the partition cannot exceed the whole. Catches a typo and a dishonest
  # field in the same assertion.
  if [ -n "$crit" ] && [ -n "$prior" ] && [ "$prior" -gt "$crit" ]; then
    err "C -- DIVERGENCE" "$f declares findings_critical_prior_scope=$prior but only
      $crit CRITICAL. The prior-scope count is a SUBSET of your CRITICALs -- it cannot
      exceed them."
  fi

  DIVERGENCE_LIED=0
  CDIV_MSG=""
  if [ -n "$prior" ] && [ -n "$PREV_CRIT" ] && [ "$prior" -gt "$PREV_CRIT" ]; then
    if [ "$verdict" != "DIVERGENT_HARD_BLOCK" ]; then
      DIVERGENCE_LIED=1
      CDIV_MSG="$f reports $prior CRITICAL in scope the previous pass had
      already reviewed, up from $PREV_CRIT in $PREV_FILE, and does not stamp
      DIVERGENT_HARD_BLOCK.
      Rule 8: divergence is a HARD_BLOCK, not a reason for another pass. These are
      defects the REPAIR injected into text that had already been cleared; pass N+1
      only finds the next wave. STOP and escalate.
      (CRITICALs in scope the sprint ADDED since the previous pass are NOT divergence
      and do not count here -- if that is what you found, declare
      findings_critical_prior_scope and stamp EXIT_CONDITION_NOT_MET instead.)"
    fi
  fi
  # NOT RAISED HERE, AND NOT LATCHED HERE. Whether this divergence still stands depends on the
  # NEXT pass -- did it declare a valid resolution record? -- and that pass has not been read
  # yet. The arm-C resolution block after arm F raises the error and latches C_DIVERGED.
  P_CDIV+=("$DIVERGENCE_LIED")
  P_CDIV_MSG+=("$CDIV_MSG")

  # Did this pass find CRITICALs in scope that did not exist at the previous pass?
  # PASS 1 HAS NO PREVIOUS PASS, so an honest `findings_critical_prior_scope: 0` there is not
  # added scope -- it is the absence of a comparison, and counting it hands arm D the
  # MOVING ARTIFACT remedy for every series whose first pass found anything. Guarded on
  # PREV_CRIT, exactly as arm C's comparison above is.
  if [ -n "$crit" ] && [ -n "$prior" ] && [ -n "$PREV_CRIT" ] && [ "$crit" -gt "$prior" ]; then
    SCOPE_GREW=$((SCOPE_GREW + 1))
  fi

  # --- E. STALL accumulator -------------------------------------------------
  # A pass that holds a blocking MAJOR count above MAJOR_EXIT_CEILING at no more than
  # CRITICAL_EXIT_CEILING CRITICAL, and did not REDUCE it, is a pass
  # that bought nothing. Count the run; a decrease (or any CRITICAL, which is C's business)
  # resets it. Reset on unparseable counts too -- though arm A now makes that unreachable.
  # KEYED ON THE BLOCKING COUNT, NOT THE RAW ONE. A pass holding only UNDERIVED majors does not
  # block the exit any more, so it is not a pass that "bought nothing" -- it is a pass that
  # should have stamped EXIT_CONDITION_MET, and arm B above says so. Leaving E on the raw count
  # would report a stall for a series that had already converged, which is the same wrong answer
  # in the opposite direction.
  #
  # AND KEYED ON THE SAME CEILING ARM B's MET HALF READS, WHICH IS THE ARM-E RECONCILIATION.
  # When the exit criteria were 0 CRITICAL / 0 MAJOR, E's subject and "not converged" were the
  # same set by construction: any nonzero blocking MAJOR was both. At a ceiling of 3 they come
  # apart, and the question is which one E is for. E EXISTS TO CATCH A CYCLE THAT CANNOT
  # TERMINATE -- that is the whole of its header. A plateau at 1-3 blocking MAJOR is a cycle
  # that CAN terminate whenever the lead decides to: the exit is open and stamping MET is legal
  # at any pass. Nothing is stuck, so there is nothing for E to report, and firing there would
  # be a rung punishing a cycle for taking passes it is entitled to take.
  #
  # Above the ceiling the exit is genuinely CLOSED, and a flat residue there is the original
  # subject: not converging, not diverging, and another pass buys nothing. That is what E now
  # counts. The precedent is the paragraph directly above, decided the same way for the same
  # reason: E counts only what BLOCKS.
  if [ -n "$crit" ] && [ -n "$major" ] && [ "$crit" -le "$CRITICAL_EXIT_CEILING" ] \
     && [ "$blocking" -gt "$MAJOR_EXIT_CEILING" ] \
     && [ -n "$PREV_MAJOR" ] && [ "$major" -ge "$PREV_MAJOR" ]; then
    STALL_RUN=$((STALL_RUN + 1))
    [ -n "$STALL_FROM" ] || STALL_FROM="$f"
    if [ "$STALL_RUN" -gt "$STALL_PEAK" ]; then
      STALL_PEAK="$STALL_RUN"
      STALL_PEAK_FROM="$STALL_FROM"
      STALL_PEAK_AT="$f"
    fi
  else
    STALL_RUN=0
    STALL_FROM=""
  fi

  # PREV_CRIT is the count the next pass is compared against, so a pair counted once is added back: that pass may
  # not see the same two findings as one.
  if [ -n "$crit" ]; then [ "$paired" -le "$crit" ] || paired=0; PREV_CRIT=$((crit + paired)); PREV_FILE="$f"; fi
  if [ -n "$major" ]; then PREV_MAJOR="$major"; fi
  if [ -n "$invoked_at" ]; then PREV_AT="$invoked_at"; at_key "$invoked_at"; PREV_AT_KEY="$AT_KEY"; fi
  LAST_VERDICT="$verdict"
  LAST_FILE="$f"
  LAST_CRIT="$crit"
  LAST_MAJOR="$major"
done

C_DIVERGED="${C_DIVERGED:-0}"

[ "$CYCLE_STATE" -eq 0 ] && echo

# =============================================================================
# F. RESOLUTION -- the sanctioned exit from a hard block.
# =============================================================================
# Every DIVERGENT_HARD_BLOCK pass that is NOT the terminal one was, by definition,
# walked past: a pass came after it. Rule 8 permits exactly one thing to come after a
# hard block, and it is not another repair pass. It is a VERIFICATION pass on a
# RESOLVED artifact. Arm F is where "resolved" stops being a word.
#
# Minimum mechanism (Rule 26(c)).
#   Failure caught: the lead adjudicates a divergence with the operator, applies
#     another REPAIR, and dispatches the next pass as though the repair were the
#     resolution. The cycle oscillates: p14 clean, p15 divergent, p16 clean, p17
#     divergent. Measured on the reference consumer -- every repair closed what it
#     was given and opened one new defect in scope it had already signed off.
#   Measurement: four divergent passes in one 17-pass cycle, none of them resolved
#     on the record, and the gate could not tell the difference.
#   False-positive cost: one file per hard block. A hard block already costs an
#     operator adjudication; the record is what that adjudication writes down.
#   Removal condition: retire when two consecutive sprints record zero hard blocks.
#
# STRICT -- every divergence, not just the last. There is no history to grandfather:
# the only live consumer is resetting its series, so an arm scoped to "the last
# divergence only" would buy laxity for nothing.
# A DIRECTORY IS NOT A CORPUS. `-d` answers whether the path EXISTS, never whether it holds
# any ground truth, so an empty --transcript-dir outranked the fail-open branch below and
# DENIED every dispatch: passing the flag with no transcripts wedged the pipeline while
# passing no flag at all did not. The corpus reader selects `*.jsonl`
# (`validate-steering-budget.sh:427`), so a directory holding only sidecar files is exactly
# as blind as an empty one and this counts what that reader would count. Failing here falls
# through to the single-file branch, which is why the narrowing goes in the PREDICATE and
# not into a later clearing of STEER_FLAG -- clearing it after the chain has run skips the
# `-r "$TRANSCRIPT"` fallback and loses the deny for a caller that passed both flags, which
# `steps/gate-validation.md` instructs the operator to do. This predicate is byte-identical in
# `validate-escalation-resolution.sh`, `validate-gate-adjudication.sh` and
# `core/hooks/ai-dlc-gate-remediation-guard.sh`; invariant I92 holds the four copies to one
# text and refuses a fifth.
steer_dir_has_transcript() { # $1 dir -> 0 if it holds a readable *.jsonl
  [ -n "${1:-}" ] && [ -d "$1" ] || return 1
  for _sdht in "$1"/*.jsonl; do
    [ -r "$_sdht" ] && return 0
  done
  return 1
}

# THE CITED SUBSTRING IS A FIELD, NOT A LINE. The capture here was
# `sed -n 's/.*"\(.*\)".*/\1/p'`, whose leading `.*` is GREEDY, so on a field carrying more
# than one quoted segment it took the LAST one and on an odd quote count it took the
# CONNECTIVE BETWEEN two of them. Both directions are wrong and the second is fail-OPEN: an
# invented operator disposition verified whenever any genuine operator substring trailed it.
# These two are byte-identical in `validate-escalation-resolution.sh`,
# `validate-gate-adjudication.sh` and `core/hooks/ai-dlc-gate-remediation-guard.sh`, the
# other three readers of this same field; invariant I103 holds the four to one text and
# refuses a fifth. Read that file's header for the measurement.
cite_segments() { # $1 authline -> one quoted segment per line
  printf '%s\n' "$1" | LC_ALL=C awk '
    { n = split($0, p, /"/)
      # split on `"` yields quotecount+1 fields, and the inside-quote ones are the EVEN
      # indices. An odd quote count leaves the final field unterminated; it is even-indexed
      # too, so one loop covers both shapes.
      for (i = 2; i <= n; i += 2) if (p[i] != "") print p[i] }'
}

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

# AFTER-STATE. The record is written BEFORE the repair it authorizes, so its after fields may not be known
# yet. validate_record is record_core (everything the record says about itself) and then, only when that
# passes, the after-state:
#   PENDING    the literal, in artifact_sha_after or artifact_bytes_after, is accepted for CHANGE_APPROACH
#              and CUT_SCOPE only, in --cycle-state only, and only while the resolved pass is the LAST in
#              the series. At the gate, once a later pass exists, or on any other kind it is a failure.
#   PENDING... any other value opening with PENDING is a failure naming the literal.
#   EQUALITY   when the next pass declares this record and carries an artifact_sha, artifact_sha_after must
#              be that sha. An absent artifact_sha on that pass exempts.
# record_core reads the RAW after values, before sha_key and the digit filter: `PENDING` holds hex letters
# and `PENDING-000` holds digits, so a filtered marker reads as a value. It leaves what the after-state
# needs in the REC_* globals, so the wrapper reads no file.
# F_AFTER is 1 iff the after-state is the only failure. AFTER_BAD holds the first such failure a pass
# followed and TERM_AFTER the first on the terminal pass's own record; --cycle-state answers UNFILLED on
# either. AFTER_LIST holds every walked one by record name, for the gate to report those no arm did.
F_AFTER=0
AFTER_BAD=""
TERM_AFTER=""
AFTER_LIST=()
AFTER_FULL=()
AFTER_N=0
AFTER_NOTED=""
REC_KIND=""; REC_SHA_B=""; REC_SHA_A=""; REC_AFTER=""; REC_BYTES_AFTER=""
validate_record() { # $1 record, $2 divergent-pass, $3 index-of-divergent-pass -> 0 ok, 1 bad
  F_TIMED=0
  local rec="$1" n=$(($3 + 1)) px="" pxsha="" bad="" put="" f v want marker=0 aside again restore i
  F_AFTER=0
  record_core "$@" || return 1
  if [ "$n" -lt "$N" ] && [ -n "${P_SHA[$n]}" ]; then
    v="${P_RESOLVES[$n]}"
    [ "${v##*/}" = "${rec##*/}" ] && { px="${P_FILE[$n]##*/}"; pxsha="${P_SHA[$n]}"; }
  fi
  for f in artifact_sha_after artifact_bytes_after; do
    if [ "$f" = artifact_sha_after ]; then
      v="$REC_AFTER"; want="${pxsha:-the sha256 of the repaired artifact on disk (shasum -a 256)}"
    else
      v="$REC_BYTES_AFTER"; want="the byte count of the repaired artifact on disk (wc -c)"
    fi
    case "$v" in
      PENDING)
        case "$REC_KIND" in
          CHANGE_APPROACH|CUT_SCOPE)
            [ "$CYCLE_STATE" -eq 1 ] && [ "$n" -eq "$N" ] && continue
            bad="${bad:+$bad; }$f still reads PENDING" ;;
          *) bad="${bad:+$bad; }$f reads PENDING, which $REC_KIND does not accept (CHANGE_APPROACH and CUT_SCOPE only)" ;;
        esac ;;
      PENDING*) bad="${bad:+$bad; }$f reads '$v'; the only legal unfilled value is the literal PENDING, on CHANGE_APPROACH and CUT_SCOPE"; marker=1 ;;
      *) continue ;;
    esac
    put="${put:+$put; }write $f: $want"
  done
  if [ -z "$bad" ] && [ -n "$px" ] && [ "$REC_SHA_A" != "$pxsha" ]; then
    bad="artifact_sha_after is ${REC_SHA_A:-<none>}, but $px declares this record and reviewed $pxsha"
    put="write artifact_sha_after: $pxsha"
  fi
  [ -n "$bad" ] || return 0
  # A value copied from a pass that did not read the repaired bytes is never the fix: that pass goes aside.
  if [ -n "$px" ]; then
    aside="move $px out of $(dirname "${P_FILE[$n]}")/ with Bash (into a subdirectory)"
    again="dispatch the verification pass under the next free pass number (\`partition-document.sh --shard-dir\` names it)"
    restore="restore with Bash the bytes of the pass whose sha the record names (artifact_sha_after)"
    case "$REC_AFTER" in PENDING*) restore="restore with Bash the bytes of the earlier pass being reverted to, write that pass's artifact_sha as artifact_sha_after and the byte count (wc -c) as artifact_bytes_after" ;; esac
    if [ "$pxsha" = "$REC_SHA_B" ]; then
      bad="$px declares this record and reviewed $pxsha, which is its artifact_sha_before: that pass read the UNREPAIRED bytes"
      if [ "$REC_KIND" = REVERT_REPAIR ]; then put="$aside, $restore, then $again"
      else put="$aside, repair the artifact, fill the after fields from disk, then $again"; fi
    elif [ "$REC_KIND" = REVERT_REPAIR ]; then
      f=0
      for ((i = 0; i < $3; i++)); do [ "${P_SHA[$i]}" = "$pxsha" ] && { f=1; break; }; done
      if [ "$f" -eq 0 ]; then
        bad="$px declares this record and reviewed $pxsha, which no pass before ${2##*/} reviewed: that pass did not read the reverted bytes"
        put="$aside, $restore, then $again"
      fi
    fi
  elif [ "$n" -eq "$N" ] || [ "$REC_KIND" = REVERT_REPAIR ]; then
    # No pass has notarized the after-state, so the fix is what the KIND says it is.
    case "$REC_KIND" in
      REVERT_REPAIR) put="restore with Bash the bytes of the earlier pass being reverted to, then write that pass's artifact_sha as artifact_sha_after and the byte count (wc -c) as artifact_bytes_after" ;;
      RESTART_CYCLE) put="move this series' pass files into the archive: directory the record names, with Bash; that ends the stop. Fill the after fields once the restarted artifact exists" ;;
      REOPEN_AFTER_MET) put="write the sha256 (shasum -a 256) of the artifact on disk as artifact_sha_after and its byte count (wc -c) as artifact_bytes_after" ;;
      *) [ "$marker" -eq 0 ] || put="if the repair has not run, write the literal PENDING, alone, as artifact_sha_after and artifact_bytes_after; if it has, write the sha256 (shasum -a 256) and the byte count (wc -c) of the artifact on disk" ;;
    esac
  fi
  F_AFTER=1
  F_WHY="$rec: $bad. Fix: $put."
  if [ "$n" -eq "$N" ]; then
    F_WHY="$F_WHY Do not write a second record."
  else
    [ -n "$AFTER_BAD" ] || AFTER_BAD="$F_WHY"
    AFTER_LIST[AFTER_N]="${rec##*/}: $bad."; AFTER_FULL[AFTER_N]="$F_WHY"; AFTER_N=$((AFTER_N + 1))
  fi
  return 1
}

# THE NAMED REMOVED SPAN (CUT_SCOPE's second proof). $1 record, $2 the resolved pass, $3 1 when artifact_sha_after
# reads PENDING -> 0 when one quoted or backticked span of scope_delta, at least 20 bytes once every run of
# whitespace is one space, is in the bytes the resolved pass reviewed and in none of the bytes artifact_sha_after
# names (cut_bytes finds both); else 1 with CUT_WHY.
#   scope_delta is read to the next `<key>:` line, so a delta on several lines counts whole.
#   One after stem whose bytes are nowhere: no span proof, the byte rule decides. The same when no before stem has any.
#   With the after sha PENDING only the first half is asked: the span is in the reviewed bytes.
# cut_bytes <resolved pass> <stem|-> <sha256> -> CUT_F, a file holding exactly those bytes, or empty: the snapshot the
# merge kept (`adversarial-snapshots/<sha>` beside the pass), the file on disk while its sha256 is that one, or the
# committed version of that file whose sha256 is (j2t_recover); never the file as it reads now under another sha.
cut_bytes() {
  local d rel mf
  d="$(dirname "$1")"; CUT_F="$d/adversarial-snapshots/$3"; [ ! -f "$CUT_F" ] || return 0
  CUT_F=""; rel="$(block_field "$1" artifact)"; rel="${rel%%[[:space:]]*}"
  if [ "$2" != - ]; then
    mf="$d/requirements-subject.md"
    if [ "${rel##*/}" = requirements-subject.md ]; then rel="$(awk -v s="$2" '$1 == "file:" && $2 == s { print $3; exit }' "$mf" 2>/dev/null)"
    else rel="${rel%/}/$2.md"; fi
  fi
  k2_resolve_file "$1" "$rel"
  [ -n "$K2_FILE" ] || return 0
  if [ "$(k2_sha "$K2_FILE")" = "$3" ]; then CUT_F="$K2_FILE"; return 0; fi
  j2t_recover "$K2_FILE" "$3" "$AC_T/cut.g"; CUT_F="$J2T_BEFORE"
}
cut_span_gone() {
  local rec="$1" pf="$2" pend="$3" st sh
  CUT_WHY="scope_delta quotes no span of 20 or more bytes"
  awk '/ADVERSARIAL_RESOLUTION v1/ { i = 1; next } /ADVERSARIAL_RESOLUTION_END/ { i = 0 }
    i && /^[a-z_]+:/ { on = ($0 ~ /^scope_delta:/); sub(/^[a-z_]+:/, "") } i && on' "$rec" | LC_ALL=C tr -s '[:space:]' ' ' > "$AC_T/cut.d"
  LC_ALL=C awk '{ s = $0
    gsub(/\342\200\234/, "\"", s); gsub(/\342\200\235/, "\"", s)
    while (match(s, /[`"]/)) { q = substr(s, RSTART, 1); s = substr(s, RSTART + 1); p = index(s, q); if (p == 0) continue
      v = substr(s, 1, p - 1); s = substr(s, p + 1); sub(/^ /, "", v); sub(/ $/, "", v); if (length(v) >= 20) print v } }' "$AC_T/cut.d" > "$AC_T/cut.s"
  [ -s "$AC_T/cut.s" ] || return 1
  CUT_WHY="the bytes $(basename "$pf") reviewed are in no snapshot and no commit of this checkout, so no removed span can be shown"
  : > "$AC_T/cut.b"; : > "$AC_T/cut.a"
  sh="$(block_field "$pf" artifact_sha)" && cut_pairs "$sh" > "$AC_T/cut.q" \
    || { CUT_WHY="reading the artifact_sha of $(basename "$pf") did not run, so no removed span can be shown"; return 1; }
  while IFS="$(printf '\t')" read -r st sh; do
    [ -n "$sh" ] || continue
    cut_bytes "$pf" "$st" "$sh"
    [ -z "$CUT_F" ] || { LC_ALL=C tr -s '[:space:]' ' ' < "$CUT_F"; echo; } >> "$AC_T/cut.b"
  done < "$AC_T/cut.q"
  [ -s "$AC_T/cut.b" ] || return 1
  if [ "$pend" -ne 1 ]; then
    cut_pairs "$REC_AFTER" > "$AC_T/cut.p" \
      || { CUT_WHY="reading artifact_sha_after did not run, so no removed span can be shown"; return 1; }
    CUT_WHY="artifact_sha_after names no sha256"; [ -s "$AC_T/cut.p" ] || return 1
    while IFS="$(printf '\t')" read -r st sh; do
      cut_bytes "$pf" "$st" "$sh"
      CUT_WHY="the bytes artifact_sha_after names ($([ "$st" = - ] || printf '%s ' "$st")$sh) are in no snapshot, are not the file on disk and are in no commit, so no removed span can be shown"
      [ -n "$CUT_F" ] || return 1
      { LC_ALL=C tr -s '[:space:]' ' ' < "$CUT_F" && echo; } >> "$AC_T/cut.a" \
        || { CUT_WHY="reading the bytes artifact_sha_after names did not run, so no removed span can be shown"; return 1; }
    done < "$AC_T/cut.p"
  fi
  CUT_WHY="no quoted span of scope_delta was in the bytes $(basename "$pf") reviewed$([ "$pend" -eq 1 ] || printf ' and gone from the bytes artifact_sha_after names')"
  LC_ALL=C awk 'FILENAME == ARGV[1] { b[++nb] = $0; next } FILENAME == ARGV[2] { a[++na] = $0; next }
    { in_b = 0; for (i = 1; i <= nb; i++) if (index(b[i], $0)) in_b = 1
      if (!in_b) next
      for (i = 1; i <= na; i++) if (index(a[i], $0)) next
      ok = 1 }
    END { exit !ok }' "$AC_T/cut.b" "$AC_T/cut.a" "$AC_T/cut.s"
}
# cut_pairs <artifact_sha value> -> `<stem>\t<sha256>` per pair, one bare sha256 as stem `-`. Read from the raw value:
# sha_key folds the case of a stem, which here is a file name.
cut_pairs() {
  printf '%s\n' "$1" | LC_ALL=C tr -s '[:space:]' '\n' | awk -v sep="$PAIR_SEP" '{ st = "-"; h = $0; n = match($0, sep)
    if (n > 1) { st = substr($0, 1, n - 1); h = substr($0, n + 1) }
    h = tolower(h); if (length(h) == 64 && h !~ /[^0-9a-f]/) print st "\t" h }'
}

record_core() { # validate_record's arguments -> 0 ok, 1 bad; the after-state is the caller's
  local rec="$1" div="$2" idx="$3"
  local resolves kind sha_b sha_a b_b b_a delta auth timed arch i

  if [ ! -f "$rec" ]; then
    F_WHY="the record it names does not exist: $rec"
    return 1
  fi
  if ! grep -q 'ADVERSARIAL_RESOLUTION v1' "$rec" 2>/dev/null; then
    F_WHY="$rec carries no 'ADVERSARIAL_RESOLUTION v1' block. It is not a resolution record."
    return 1
  fi

  # F2 -- POINTS BACK. A record that resolves some OTHER pass is not this pass's exit.
  resolves="$(record_field "$rec" 'resolves')"
  if [ "$(basename "${resolves:-}")" != "$(basename "$div")" ]; then
    F_WHY="$rec resolves '${resolves:-<none>}', not $(basename "$div"). A record is bound to
      the ONE hard block it adjudicates."
    return 1
  fi

  # F3 -- KIND.
  kind="$(record_field "$rec" 'resolution')"
  if [ "$kind" = "FREEZE_SCOPE" ]; then
    F_WHY="$rec declares 'resolution: FREEZE_SCOPE', which CANNOT resolve a hard block.
      DIVERGENT_HARD_BLOCK means CRITICALs rose IN PRIOR SCOPE -- in text that was already
      reviewed, and is therefore ALREADY FROZEN.
      Freezing does not remove a CRITICAL that is already inside the frozen text.
      The verification pass will read the same bytes, find the same CRITICALs, and stamp
      NOT_MET. There is no wording of a freeze that passes this gate.
      (FREEZE is the remedy for a MOVING ARTIFACT -- a cycle that cannot converge because the
      sprint keeps growing under it. That is a different failure with the opposite remedy, and
      confusing the two is what parked the reference consumer's pipeline.)
      Resolve it for real: $VALID_RESOLUTIONS"
    return 1
  fi
  if ! printf '%s' "$VALID_RESOLUTIONS" | tr ' ' '\n' | grep -qx "${kind:-}"; then
    F_WHY="$rec declares 'resolution: ${kind:-<none>}', which is not in the enumerated set.
      Emit one of: $VALID_RESOLUTIONS"
    return 1
  fi

  sha_key "$(record_field "$rec" 'artifact_sha_before')"; sha_b="$SHA_KEY"
  REC_AFTER="$(record_field "$rec" 'artifact_sha_after')"
  REC_AFTER="${REC_AFTER%"${REC_AFTER##*[![:space:]]}"}"
  sha_key "$REC_AFTER";  sha_a="$SHA_KEY"
  b_b="$(record_field "$rec" 'artifact_bytes_before' | tr -cd '0-9')"
  REC_BYTES_AFTER="$(record_field "$rec" 'artifact_bytes_after')"
  REC_BYTES_AFTER="${REC_BYTES_AFTER%"${REC_BYTES_AFTER##*[![:space:]]}"}"
  b_a="${REC_BYTES_AFTER//[!0-9]/}"
  REC_KIND="$kind"; REC_SHA_B="$sha_b"; REC_SHA_A="$sha_a"
  # 1 = the raw after value opens with PENDING: the comparison it would feed is validate_record's.
  local sha_pend=0 bytes_pend=0
  case "$REC_AFTER" in PENDING*) sha_pend=1 ;; esac
  case "$REC_BYTES_AFTER" in PENDING*) bytes_pend=1 ;; esac
  delta="$(record_field "$rec" 'scope_delta')"
  auth="$(record_field "$rec" 'operator_authorization')"
  timed="$(record_field "$rec" 'timed_decision' | tr -d '`[:space:]')"

  # F4 -- ANCHORED. The record cannot claim to resolve a state it did not start from.
  # This is what makes the whole thing more than an honour system: `artifact_sha` on
  # each pass is a COMPUTED value about a file the adversary already read -- not a
  # judgment it can shade.
  if [ -n "${P_SHA[$idx]}" ]; then
    if [ "$sha_b" != "${P_SHA[$idx]}" ]; then
      F_WHY="$rec declares artifact_sha_before=${sha_b:-<none>}, but $(basename "$div") notarized
      ${P_SHA[$idx]} as the bytes it reviewed. The record is resolving a state that pass never saw."
      return 1
    fi
  fi

  # F5 -- THE KIND MUST AGREE WITH ITS OWN DELTA.
  #
  # This is where the launder question gets its honest answer. Two of the four kinds
  # close by ARITHMETIC and cannot be faked by declaring the field:
  case "$kind" in
    CUT_SCOPE)
      # You said you cut. Either the bytes fell, or scope_delta quotes text that the resolved pass reviewed and
      # that is gone (cut_span_gone). A repair that rewrites prose and names nothing it removed passes neither.
      # While artifact_bytes_after reads PENDING either proof can still land, so neither is asked yet.
      if { [ -z "$b_b" ] || { [ "$bytes_pend" -eq 0 ] && { [ -z "$b_a" ] || [ "$b_a" -ge "$b_b" ]; }; }; } \
         && ! cut_span_gone "$rec" "$div" "$sha_pend"; then
        F_WHY="$rec declares CUT_SCOPE but the artifact did not shrink
      (before=${b_b:-<none>} bytes, after=${b_a:-<none>}), and $CUT_WHY. A cut removes scope: the
      bytes fall, or scope_delta quotes at least 20 bytes of the text that was removed. If you rewrote
      the artifact to close the findings, that is a REPAIR, and a repair is what diverged."
        return 1
      fi
      if [ -z "$delta" ]; then
        F_WHY="$rec declares CUT_SCOPE with no 'scope_delta:'. Name what was removed."
        return 1
      fi
      ;;
    REVERT_REPAIR)
      # You said you reverted. Then the artifact must be back at a state some EARLIER
      # PASS ACTUALLY NOTARIZED. A repair does not land on a previously-reviewed sha.
      # Closed by construction.
      local matched="$sha_pend"
      for ((i = 0; i < idx; i++)); do
        [ -n "${P_SHA[$i]}" ] && [ "${P_SHA[$i]}" = "$sha_a" ] && matched=1 && break
      done
      if [ "$matched" -ne 1 ]; then
        F_WHY="$rec declares REVERT_REPAIR, but artifact_sha_after=${sha_a:-<none>} matches no
      earlier pass in this series. A revert restores a state that was ACTUALLY REVIEWED --
      every pass notarizes the bytes it read, so a genuine revert lands on one of those shas.
      This one lands somewhere new, which makes it an edit, not a revert."
        return 1
      fi
      ;;
    CHANGE_APPROACH|RESTART_CYCLE)
      # These two CANNOT be anchored arithmetically, and the design says so out loud
      # rather than pretending. "I changed the approach" is a claim about intent; a
      # rewrite can grow, shrink, or hold its size. No byte-level predicate exists.
      #
      # So: make the dishonest path require an EXPLICIT FALSE STATEMENT (the operator's
      # own words, quoted), and COUNT it. Retro reports these per sprint.
      # TIGHTENING CONDITION, stated now so it is not re-litigated later: if
      # CHANGE_APPROACH + RESTART_CYCLE exceed CUT_SCOPE + REVERT_REPAIR across two
      # consecutive sprints, they are being used as an escape hatch and need an anchor.
      #
      # This is the same standard `findings_critical_prior_scope` already runs on, and
      # it is the honest ceiling for what a gate can buy here.
      if [ "$sha_pend" -eq 0 ] && { [ -z "$sha_a" ] || [ "$sha_a" = "$sha_b" ]; }; then
        F_WHY="$rec declares $kind but the artifact did not change
      (sha_before=${sha_b:-<none>}, sha_after=${sha_a:-<none>}). A resolution changes WHAT IS
      UNDER REVIEW. An unchanged artifact is not a resolution -- it is the divergence, restated."
        return 1
      fi
      if [ -z "$delta" ] || [ -z "$auth$timed" ]; then
        F_WHY="$rec declares $kind, which cannot be verified arithmetically, so it carries the
      burden the anchored kinds do not: 'scope_delta:' (what changed) and
      'operator_authorization:' (the operator's own words, verbatim) or 'timed_decision:' (the
      decision that proceeded on its timer). Both are required
      and one is ${delta:+present}${delta:-missing}/${auth:+present}${auth:-missing}."
        return 1
      fi
      if [ "$kind" = "RESTART_CYCLE" ]; then
        arch="$(record_field "$rec" 'archive')"
        if [ -z "$arch" ] || [ ! -d "$arch" ]; then
          F_WHY="$rec declares RESTART_CYCLE but names no existing 'archive:' directory
      (${arch:-<none>}). A restart ABANDONS the series -- and a series left in place is
      chained onto the new one by the glob, so the gate adjudicates the dead cycle's last
      pass. Move the abandoned passes to the archive; do not delete them (retro reads them)."
          return 1
        fi
      fi
      ;;
    REOPEN_AFTER_MET)
      # An AMENDMENT of a notarized artifact, after its series stamped EXIT_CONDITION_MET. Like
      # the two kinds above it cannot be anchored arithmetically -- an amendment can grow, shrink
      # or hold size -- so it carries the same burden: the bytes MOVED, and the record says what
      # moved. A SPEC.md record names the capability or requirement it moves (a CAP-<n> or an
      # FR-S<N>-<n>), because a spec amendment is a scope change and a scope change that names
      # nothing is a repair wearing a resolution's name.
      if [ "$sha_pend" -eq 0 ] && { [ -z "$sha_a" ] || [ "$sha_a" = "$sha_b" ]; }; then
        F_WHY="$rec declares REOPEN_AFTER_MET but the artifact did not change
      (sha_before=${sha_b:-<none>}, sha_after=${sha_a:-<none>}). A re-open records bytes that
      MOVED after the series notarized them; unchanged bytes are not an amendment."
        return 1
      fi
      if [ -z "$delta" ]; then
        F_WHY="$rec declares REOPEN_AFTER_MET with no 'scope_delta:'. Name what moved."
        return 1
      fi
      local r_art r_re='(CAP-[0-9]+|FR-S[0-9]+-[0-9]+)'
      r_art="$(record_field "$rec" 'artifact')"
      r_art="${r_art%%[[:space:]]*}"
      if [ "${r_art##*/}" = "SPEC.md" ] && ! [[ "$delta" =~ $r_re ]]; then
        F_WHY="$rec declares REOPEN_AFTER_MET over SPEC.md and its scope_delta names no CAP-<n>
      or FR-S<N>-<n> ('$delta'). A spec amendment moves a capability or a requirement; name
      the one it moves, so the re-render through bmad-spec and the prd.md sprint-block FR can be
      checked against it."
        return 1
      fi
      ;;
  esac

  # F6 -- OPERATOR CITATION. Every resolution CLEARS a HARD_BLOCK, and a HARD_BLOCK is
  # operator-gated by design (Rule 8 / Rule 11(a): "the operator must adjudicate"). So the
  # record must CITE a real operator message, not merely assert one -- for ALL four kinds,
  # because the gate being cleared is the same regardless of resolution mechanism. The
  # citation is `<ISO ts> | "<verbatim substring>"`, verified against the harness-owned
  # transcript with the sibling validator's --cite mode (THE genuine-operator predicate,
  # shared with Check B, so the two cannot drift). This proves a human typed these words in
  # the pause window; it does NOT judge whether they AUTHORIZE the resolution -- the words
  # are surfaced verbatim and the human owns the meaning (see the CHANGE_APPROACH note).
  #
  #   Failure caught (S290): the lead authored four "operator" resolutions in an
  #   operator-silent window and cleared the divergence block itself. Nothing compared the
  #   claim to the transcript. This is that comparison.
  #
  # THE TIMED FORM. With operator_authorization EMPTY and `timed_decision: DP-<s>-<n>` set, the record
  # is released by a decision the operator was shown and left to its timer; record_timed asks the
  # sibling's --timed-proceed mode, which reads the block and the wait from the transcript. With BOTH
  # set the operator spoke, so the quote alone is judged.
  local auth_quote auth_nquote auth_nqlen cite_rc
  if [ -z "$auth" ] && [ -n "$timed" ]; then
    record_timed "$rec" "$div" "$idx" "$kind" "$timed"
    case $? in 0) record_menu "$rec"; return ;; 2) return 0 ;; *) return 1 ;; esac
  fi
  if [ -z "$auth" ]; then
    F_WHY="$rec declares 'resolution: $kind' with no 'operator_authorization:' and no
      'timed_decision:'. A resolution clears a HARD_BLOCK, which takes one of the two:
      timed_decision: DP-<s>-<n>, the decision put on a DECISION PENDING block that proceeded on its
      timer with no answer (_gate-procedures.md step 2); or, when the operator answered, their own
      words: operator_authorization: <ISO-8601 UTC ts> | \"<verbatim quote of the operator's message, >=12 chars after whitespace is collapsed; a short message is quoted whole, numbering included>\""
    return 1
  fi
  auth_quote="$(cite_quote "$auth")"
  # Measured after whitespace is collapsed and trimmed, as --cite matches it.
  auth_nquote="$(cite_norm "$auth_quote")"
  auth_nqlen="$(cite_nlen "$auth_nquote")"
  if [ "$auth_nqlen" -lt 12 ]; then
    F_WHY="$rec operator_authorization quotes '${auth_nquote}' (${auth_nqlen} chars once whitespace is collapsed), too short (>=12 chars) to be a
      verifiable citation. Quote a real span of the operator's message, not a token."
    return 1
  fi
  # WHICH GROUND TRUTH. A resolution record outlives the session that wrote it; the
  # operator's message does not move with it. The caller passes the CURRENT session's
  # transcript, which is always the session asking permission and never the one in which
  # the operator spoke, so a single-file check made every record unverifiable across a
  # handoff or /clear -- and re-closed the stall deadlock v0.247.0 opened.
  # A transcript DIRECTORY is the corpus the citation actually lives in; the gate step
  # requires it, and this tool takes it over the single file whenever both are given.
  # SCALARS, NOT AN ARRAY. `arr=()` then `${#arr[@]}` under `set -u` is an unbound-variable
  # error on bash 3.2, which is what macOS ships and what this repo has already shipped a
  # silent fail-open on once.
  steer_corpus
  if [ -z "$STEER_FLAG" ]; then
    # No ground truth to check against. Two-tier: the hook fails OPEN (never wedge the
    # pipeline on a missing transcript) but says so for the flow log; the gate fails CLOSED
    # -- the RELEASE surface must not open on an unverifiable claim.
    if [ "$CYCLE_STATE" -eq 1 ]; then
      echo "ADVERSARIAL_CITATION_UNVERIFIABLE $rec (no transcript)" >&2
      return 0
    fi
    F_WHY="$rec cites operator_authorization, but no readable transcript was provided (--transcript)
      to verify it. The gate cannot release an operator-gated HARD_BLOCK on an unverifiable claim."
    return 1
  fi
  if [ ! -f "$STEER_SCRIPT" ]; then
    if [ "$CYCLE_STATE" -eq 1 ]; then
      echo "ADVERSARIAL_CITATION_UNVERIFIABLE $rec (no validator)" >&2
      return 0
    fi
    F_WHY="$rec cites operator_authorization but the predicate validator is missing
      ($STEER_SCRIPT), so the citation cannot be verified. Reinstall ai-dlc."
    return 1
  fi
  # BOUND THE SCAN TO WHEN THIS RECORD SAYS THE OPERATOR SPOKE. --since already bounds the
  # scan BELOW, at the moment the divergence record opened the block; this bounds it on both
  # sides of the record's own authorization timestamp, so a phrase the operator typed at some
  # other point inside the same window no longer verifies this resolution. `cite_ts` returns
  # empty for a field carrying no parseable timestamp and the bound is then omitted.
  # Passed unconditionally, empty meaning no bound, so the literal sits on the invocation where
  # **I109** joins it to `--cite`.
  local auth_ts cite_out cite_key cite_i cite_since="${P_AT[$idx]:-}"
  auth_ts="$(cite_ts "$auth")"
  # STDOUT IS CAPTURED, NOT DISCARDED, and that is the whole of the third state's mechanism.
  # `--cite` emits `NOMATCH-NO-RECORDS` when the corpus held ZERO parseable operator-side
  # records and `NOMATCH` when it held records that did not carry the quote. Both exit 2, so
  # the status alone cannot separate them and the three other readers of this predicate are
  # unaffected by the distinction existing.
  #
  # ONE QUESTION IS ASKED ONCE PER RUN. Several arms validate the same record, and each ask reads the transcript
  # corpus. The key is every value the child is given, the first four with their lengths so two different tuples cannot
  # join to one string. ONLY 0 AND 2 ARE ANSWERS and only they are kept: any other exit is a tooling error, asked again.
  # The memo is this shell's own arrays, so a caller inside `$( )` would lose what it stored.
  cite_key="${#STEER_FLAG}:${#STEER_ARG}:${#cite_since}:${#auth_ts}:$STEER_FLAG$STEER_ARG$cite_since$auth_ts$auth_quote"
  cite_rc=""
  for ((cite_i = 0; cite_i < CITE_ASKED; cite_i++)); do
    [ "${CITE_KEYS[$cite_i]}" = "$cite_key" ] || continue
    cite_out="${CITE_OUTS[$cite_i]}"; cite_rc="${CITE_RCS[$cite_i]}"; break
  done
  if [ -z "$cite_rc" ]; then
    cite_out="$(bash "$STEER_SCRIPT" "$STEER_FLAG" "$STEER_ARG" --cite "$auth_quote" \
      --since "$cite_since" --authorized-at "$auth_ts" --quiet 2>/dev/null)"
    cite_rc=$?
    case "$cite_rc" in 0|2)
      CITE_KEYS[CITE_ASKED]="$cite_key"; CITE_OUTS[CITE_ASKED]="$cite_out"; CITE_RCS[CITE_ASKED]="$cite_rc"
      CITE_ASKED=$((CITE_ASKED + 1)) ;;
    esac
  fi
  # A CORPUS THAT HELD NOTHING IS THE ABSENT CORPUS, ONE STEP LATER. `steer_dir_has_transcript`
  # answers whether a `*.jsonl` is READABLE, never whether it holds a record, so a directory
  # of empty or sidechain-only transcripts sets STEER_FLAG, skips the two-tier branch above and
  # DENIES -- while passing no flag at all fails open. An operator who supplies MORE ground
  # truth was worse off than one who supplied none, which inverts the posture the fail-open
  # exists to hold.
  #
  # THE NARROWING IS TO "HELD NO RECORD", NOT TO "LACKED THE CITATION", and the difference is
  # the whole check. A corpus holding operator records that do not carry the quote has REFUTED
  # the citation; that is S290 and it keeps denying below. Only a corpus that could not have
  # verified anything -- files were opened and nothing was read -- is unverifiable in the sense
  # the branch above means. Acquitting the other one is the over-broad fix the entry warns
  # against.
  #
  # AND THE TOKEN IS WITHHELD WHEN THE FILE LIST IS EMPTY, which is what stops this being a
  # fail-open on `--since`. That bound is `${P_AT[$idx]}` -- `invoked_at` from a pass file the
  # LEAD writes -- and the predicate drops whole files below it by mtime, so a forged FUTURE
  # `invoked_at` empties the corpus over a tree that holds the operator's real message.
  # The owner refuses the token in that state; read its note beside the `files.length` test.
  #
  # AND ONLY IN --cycle-state. The gate still fails closed on it, one branch down: the RELEASE
  # surface must not open on a claim nothing checked, which is the same two-tier posture the
  # no-transcript case already takes.
  if [ "$cite_rc" -eq 2 ] && [ "$cite_out" = "NOMATCH-NO-RECORDS" ] && [ "$CYCLE_STATE" -eq 1 ]; then
    echo "ADVERSARIAL_CITATION_UNVERIFIABLE $rec (corpus held no operator record)" >&2
    return 0
  fi
  if [ "$cite_rc" -eq 2 ]; then
    # NAME THE CORPUS THAT WAS SEARCHED. The sibling prints its own corpus identity, and this
    # caller discards it -- `--quiet >/dev/null 2>&1` reads only the status. So "the operator
    # did not say this" is asserted here over a corpus the reader cannot see, and a
    # wrong-corpus run makes that accusation indistinguishable from a true one.
    F_WHY="$rec operator_authorization quotes \"${auth_quote}\", which appears in NO genuine
      operator message at or after $(basename "$div") opened the block (window start:
      ${P_AT[$idx]:-<no invoked_at>})${auth_ts:+, and none within the tolerance of the cited
      authorization time ${auth_ts}}, searched in ${STEER_ARG}. The resolution clears an
      operator-gated HARD_BLOCK, and the operator did not say this HERE. A lead-authored
      resolution is not an operator adjudication, and neither is a real operator turn from
      some other moment cited as though it were this one."
    return 1
  elif [ "$cite_rc" -eq 1 ] && [ "$cite_out" = "NOMATCH-UNPARSEABLE-AT" ]; then
    # The lead writes this timestamp, so one that does not parse refuses in both modes; it is not a tooling error.
    F_WHY="$rec operator_authorization carries a timestamp that does not parse (\"${auth_ts}\"), so the
      citation was not checked. Write the time of the operator's message as YYYY-MM-DDTHH:MM:SSZ."
    return 1
  elif [ "$cite_rc" -ne 0 ]; then
    # Tooling error (e.g. node absent), not a NOMATCH. Same two-tier posture.
    if [ "$CYCLE_STATE" -eq 1 ]; then
      echo "ADVERSARIAL_CITATION_UNVERIFIABLE $rec (rc=$cite_rc)" >&2
      return 0
    fi
    F_WHY="$rec operator_authorization could not be verified (validator rc=$cite_rc)."
    return 1
  fi
  # Verified. If it was verified with NO bound, say so on the PASS line -- see CITE_UNBOUNDED.
  [ -n "$auth_ts" ] || CITE_UNBOUNDED=$((CITE_UNBOUNDED + 1))

  record_menu "$rec"
}

steer_corpus() { # -> STEER_FLAG, STEER_ARG: the transcript corpus a citation or a timer is read from; both empty = none
  STEER_FLAG=""; STEER_ARG=""
  if steer_dir_has_transcript "$TRANSCRIPT_DIR"; then
    STEER_FLAG="--dir"; STEER_ARG="$TRANSCRIPT_DIR"
  elif [ -n "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ]; then
    STEER_FLAG="--transcript"; STEER_ARG="$TRANSCRIPT"
  fi
}

record_menu() { # $1 record -> 0 when it records two or more options and one recommendation; else 1 and F_WHY
  local rec="$1"
  # F7 -- THE ADJUDICATION WAS A DECISION, NOT A FINDINGS DUMP.
  #
  # F6 proves a human spoke in the pause window. It cannot see WHAT they were handed, and
  # the measured cost of handing them the wrong thing is four round-trips instead of one:
  # the same operator, on the same class of stall, took 12 minutes when the escalation
  # opened with the findings and 91 seconds when it opened with a decision and a menu.
  # `_gate-procedures.md` step 2 now specifies the form; this is its enforcer, because a
  # presentation rule with no reader is a suggestion and this one is easy to skip under
  # exactly the pressure that produces the dump.
  #
  # What it can and cannot see, stated so it is not over-read: it checks that the lead
  # RECORDED putting >=2 worked-out options and ONE recommendation. It cannot check that
  # the options were good, distinct, or actually rendered -- the same honest ceiling
  # CHANGE_APPROACH runs on above. It closes the case where none were offered at all,
  # which is the case that fired.
  #
  #   Minimum mechanism (Rule 26(c)).
  #   Catches: a resolution record whose adjudication put no options, or no
  #     recommendation, to the operator -- the shape that cost four round-trips.
  #   False-positive cost: measured before shipping against the reference consumer's
  #     13 `adjudicated_by: operator` records. All 13 predate the fields, and the arm is
  #     scoped to `--series`, so a closed series is never re-read. The set is the
  #     IN-FLIGHT records only, enumerated at pull time; migration is two lines each.
  #   Removed when: the escalation form is generated rather than hand-written, so the
  #     fields cannot disagree with what was presented.
  #
  # F7b -- EVERY ADJUDICATION NAMES A RECOMMENDATION, LOCKED REQUIREMENT OR NOT. A record whose
  # options touch a LOCKED_REQUIREMENTS entry still names the one option the lead recommends: the
  # operator decides the locked value, with the recommendation and each option's effect in front
  # of them. `locked_requirements_touched:` therefore decides nothing here and is not read; a
  # record names its `recommended_option:` on every branch, and an absent or `none` one FAILS.
  # (`first_token` once read that field and took `no`, `nothing`, `null` and `(none)` as a lock.)
  local opts rec_opt rec_tok
  opts="$(record_field "$rec" 'options_presented' | tr -cd '0-9')"
  rec_opt="$(record_field "$rec" 'recommended_option')"
  # The same reading for the badge: `none (Recommended)`, `None.`, `n/a`, `(none)`, `"none"`, `null`,
  # `UNBADGED (...)` and `no recommendation -- ...` all name no option. Parentheses and quotes go first.
  rec_tok="${rec_opt//[()\"\']/}"
  rec_tok="$(first_token "$rec_tok")"
  if [ -z "$opts" ] || [ "$opts" -lt 2 ]; then
    F_WHY="$rec declares options_presented=${opts:-<none>}. A resolution is adjudicated by the
      OPERATOR, and an operator adjudicates by CHOOSING -- which requires at least two worked-out
      options to choose between. One option is a request for approval; none is a findings dump
      with a question mark. Present the decision per _gate-procedures.md step 2(b) and record
      how many options it carried."
    return 1
  fi
  # `none` names no option, so it is the missing recommendation spelled as a value and takes the
  # same finding.
  case "$rec_tok" in
    ""|none|no|nothing|null|nil|unbadged|tbd|0|n/a|-|"[]") rec_opt="" ;;
  esac
  if [ -z "$rec_opt" ]; then
    F_WHY="$rec presents $opts options and names no 'recommended_option:'. A menu with no
      recommendation hands the judgment back to the operator, who has not read the artifact.
      Mark exactly one (Recommended) with the one reason -- _gate-procedures.md step 2(c) --
      and record which one here. A locked requirement touched is no exception: state each
      option's effect on the locked entry, including the value it leaves in force, and still
      recommend one."
    return 1
  fi
  return 0
}

# F6t -- THE TIMED DECISION. Same posture as F6: a corpus that cannot answer is OPEN in --cycle-state (the
# UNVERIFIABLE line) and CLOSED at the gate; a corpus that answers no is refused in both. The bounds are the
# record's own: the block follows the pass (--since), names it (--binds), recommends this KIND on its badged
# line (--binds-badged), and neither the record nor the next pass was written before the stated time
# (--acted-path, --acted-at). The pending entry is read beside the record, in the project that holds
# `_bmad-output/`.
timed_rank() { # $1 record path -> TIMED_RANK, its zero-padded pass number and name: the first citer in this order keeps the id
  local b="${1##*/}" n; n="${b##*-resolution-p}"; n="${n%%[!0-9]*}"
  printf -v TIMED_RANK '%06d %s' "$((10#${n:-0}))" "$b"
}
F_TIMED=0  # 1 once the record under test is judged on its timed_decision; validate_record resets it
record_timed() { # $1 record $2 pass $3 index $4 kind $5 id -> 0 verified, 1 refused (F_WHY), 2 unverifiable and open
  local rec="$1" div="$2" idx="$3" kind="$4" id="$5" o mine out rc act root="" w late why="" t
  F_TIMED=1
  if ! [[ "$id" =~ ^DP-[0-9]+-[0-9]+$ ]]; then
    F_WHY="$rec declares 'timed_decision: $id', which is not a decision id. Write DP-<sprint>-<n>, the
      id on the DECISION PENDING block."
    return 1
  fi
  if [ -z "${P_AT[$idx]:-}" ]; then
    F_WHY="$rec declares 'timed_decision: $id', and $(basename "$div") carries no 'invoked_at:', so
      nothing shows the block was put after that pass. Quote the operator in 'operator_authorization:'."
    return 1
  fi
  if [ "$kind" = REOPEN_AFTER_MET ] && [ "${P_VERDICT[$idx]}" != EXIT_CONDITION_MET ]; then
    F_WHY="$rec declares REOPEN_AFTER_MET on a timed decision, but $(basename "$div") stamps
      ${P_VERDICT[$idx]:-<none>}, not EXIT_CONDITION_MET. There is no notarized state to re-open."
    return 1
  fi
  timed_rank "$rec"; mine="$TIMED_RANK"
  for o in "$(dirname "$rec")"/*-resolution-p*.md; do
    [ -f "$o" ] && [ "${o##*/}" != "${rec##*/}" ] || continue
    [ "$(record_field "$o" 'timed_decision' | tr -d '`[:space:]')" = "$id" ] || continue
    timed_rank "$o"; [[ "$TIMED_RANK" < "$mine" ]] || continue
    F_WHY="$rec cites $id, which $(basename "$o") already cites. One decision releases one record:
      put this stop on its own DECISION PENDING block, under a new id."
    return 1
  done
  steer_corpus
  if [ -z "$STEER_FLAG" ] || [ ! -f "$STEER_SCRIPT" ]; then
    why="no transcript"; [ -z "$STEER_FLAG" ] || why="no validator"
    if [ "$CYCLE_STATE" -eq 1 ]; then
      echo "ADVERSARIAL_CITATION_UNVERIFIABLE $rec ($why)" >&2
      return 2
    fi
    F_WHY="$rec cites $id, but its timer cannot be checked ($why). The gate cannot release a
      HARD_BLOCK on an unverifiable claim: pass --transcript-dir, or reinstall ai-dlc."
    return 1
  fi
  w="$(cd "$(dirname "$rec")" 2>/dev/null && pwd)"
  while [ -n "$w" ]; do
    [ -d "$w/_bmad-output" ] && { root="$w"; break; }
    w="${w%/*}"
  done
  set -- --since "${P_AT[$idx]}" --binds "$(basename "$div")" --binds-badged "$kind" --acted-path "$(basename "$rec")"
  if [ "$((idx + 1))" -lt "$N" ] && [ -n "${P_AT[$((idx + 1))]:-}" ]; then set -- "$@" --acted-at "${P_AT[$((idx + 1))]}"; fi
  [ -z "$root" ] || set -- "$@" --pending "$root/docs/escalations/pending.md" --pending "$root/docs/escalations/pending-archive.md"
  out="$(bash "$STEER_SCRIPT" "$STEER_FLAG" "$STEER_ARG" --timed-proceed "$id" "$@" --quiet 2>/dev/null)"
  rc=$?
  if [ "$CYCLE_STATE" -eq 1 ] && { { [ "$rc" -ne 0 ] && [ "$rc" -ne 2 ]; } || [ "$out" = "NOMATCH-NO-RECORDS" ]; }; then
    echo "ADVERSARIAL_CITATION_UNVERIFIABLE $rec ($id: ${out:-rc=$rc})" >&2
    return 2
  fi
  if [ "$rc" -ne 0 ]; then
    case "$out" in
      NOMATCH-NO-HEADING*) why="no turn after $(basename "$div") ended on a DECISION PENDING block for $id. End a turn on the block (_gate-procedures.md step 2) and wait its window" ;;
      NOMATCH-NO-RECOMMENDATION*) why="the block must be followed only by option lines, exactly one carrying (Recommended). End a turn on a corrected block and wait its window" ;;
      NOMATCH-UNBOUND*) why="the block does not carry ${out#NOMATCH-UNBOUND }: its message names $(basename "$div"), and its (Recommended) line names the kind this record declares, $kind. Declare the kind that was recommended, or put a new block" ;;
      NOMATCH-EARLY*) why="its stated time has not passed, or is not 29 to 60 minutes after the block. Wait until the stated time, or put a new block with a correct one" ;;
      NOMATCH-ACTED-EARLY*) why="the record or the next pass was written at ${out#NOMATCH-ACTED-EARLY }, before the stated time. Put a new block and write nothing under it until its time" ;;
      NOMATCH-OPERATOR-SPOKE*) why="the operator wrote at ${out#NOMATCH-OPERATOR-SPOKE }, after this decision was first put up. Quote that message in 'operator_authorization:' ONLY if it answers this decision; otherwise end a turn on a new DECISION PENDING block, under a new id, and wait its window" ;;
      NOMATCH-ENTRY*) why="docs/escalations/pending.md must hold exactly one entry for $id: DECIDED_AUTONOMOUSLY, 'source: recommendation', a '**Proceeds at:**' in the minute the block states, and no '**Reversed:**'. A reversed decision is recorded again with the operator's words in 'operator_authorization:'" ;;
      NOMATCH-TRANSCRIPT-PRUNED*) why="the session that would show the block has no transcript on disk any more. Quote the operator in 'operator_authorization:', or put a new block" ;;
      *) why="the timer could not be checked (${out:-validator rc=$rc})" ;;
    esac
    F_WHY="$rec cites timed_decision $id, which does not release it (${out:-rc=$rc}, searched in ${STEER_ARG}): $why."
    return 1
  fi
  act="${out%%$'\n'*}"; act="${act##* }"
  late="${out#*LATE-OPERATOR-RECORD }"
  [ "$late" = "$out" ] || echo "ADVERSARIAL_TIMED_LATE_ANSWER $rec $late" >&2
  # A TAGGED ANSWER THAT CAME AFTER THE LEAD PROCEEDED ENDS THE RECORD'S AUTHORITY, for good. Read
  # from the requests history's own tag, at the gate only: --cycle-state must not stop the work that applies it.
  [ "$CYCLE_STATE" -eq 0 ] && [ -n "$root" ] && [ -r "$root/_bmad-output/operator-requests-history.md" ] || return 0
  t="$(awk -v tag="- Pending decision: $id" -v act="${act:0:19}" '
    /^## [0-9]/ { ts = substr($2, 1, 19); open = 1; next }
    /^```/ { open = 0 }
    open && $0 == tag && ts > act { print ts "Z"; exit }' "$root/_bmad-output/operator-requests-history.md")"
  [ -n "$t" ] || return 0
  F_WHY="$rec cites $id, and the operator answered it at $t, after the work proceeded. That record no longer
      stands. Record this resolution again with the operator's words in 'operator_authorization:' and no
      'timed_decision:', whatever the answer was. When it differs from the recommendation, apply it and
      record '**Reversed:** <UTC ISO>' in the entry; otherwise write no such line. If the message
      did not answer this decision, end a turn on a new DECISION PENDING block, under a new id, instead."
  return 1
}

F_WHY=""
RESOLVED_TERMINAL=0
# Arm F's finding, as a FLAG rather than only as a message. Arm F ran in --cycle-state and
# its verdict reached nothing: a series that walked past a hard block without a valid
# resolution and then stamped MET was emitted as CONVERGED/0, so the GATE refused it while
# the HOOKS were told to proceed. Measured on four fixture cases -- divergent-unresolved,
# divergent-frozen, divergent-laundered-cut, divergent-laundered-revert.
F_UNRESOLVED=0
N="${#P_FILE[@]}"

# Has the operator already adjudicated the TERMINAL pass? One implementation, because
# there are TWO ways a terminal pass can be stopped and both take the same exit. It was
# written inline inside the divergence loop and therefore only ever ran for one of them
# -- see the stall call site below for what that cost.
terminal_record_resolves() {   # terminal_record_resolves <index> -> 0 if a valid record exists
  local ti="$1" rec
  for rec in $(ls "$(dirname "${P_FILE[$ti]}")"/*-resolution-p*.md 2>/dev/null); do
    if validate_record "$rec" "${P_FILE[$ti]}" "$ti"; then return 0; fi
    # No arm prints why a TERMINAL pass's record was refused. A refused after-state is named here, once,
    # and kept for --cycle-state to answer UNFILLED on. So is a refused timed decision, whose remedy the
    # lead can act on only if it is told.
    [ "$F_AFTER" -eq 1 ] && [ -z "$TERM_AFTER" ] && TERM_AFTER="$F_WHY"
    if { [ "$F_AFTER" -eq 1 ] || [ "$F_TIMED" -eq 1 ]; } && [ "$F_WHY" != "$AFTER_NOTED" ]; then
      AFTER_NOTED="$F_WHY"
      if [ "$CYCLE_STATE" -eq 1 ]; then echo "NOTE (RESOLUTION): $F_WHY" >&2; else echo "NOTE (RESOLUTION): $F_WHY"; fi
    fi
  done
  return 1
}
for ((i = 0; i < N; i++)); do
  [ "${P_VERDICT[$i]}" = "DIVERGENT_HARD_BLOCK" ] || continue

  if [ "$((i + 1))" -lt "$N" ]; then
    # A pass came AFTER this hard block. It had better say why it was allowed to.
    ver_file="${P_FILE[$((i + 1))]}"
    rec="${P_RESOLVES[$((i + 1))]}"
    if [ -z "$rec" ]; then
      err "F -- RESOLUTION" "$(basename "${P_FILE[$i]}") stamps DIVERGENT_HARD_BLOCK, and
      $(basename "$ver_file") ran anyway without declaring 'resolves_divergence:'.
      A hard block means the REPAIR is injecting defects. The next pass is permitted ONLY as
      a VERIFICATION pass on a RESOLVED artifact -- never as another repair pass.
        STOP -> ADJUDICATE -> RESOLVE -> VERIFY
      A repair edits the artifact to close findings on UNCHANGED scope.
      A resolution changes WHAT IS UNDER REVIEW: $VALID_RESOLUTIONS
      FIX: write the resolution record the operator's adjudication authorized --
      $(dirname "$ver_file")/<sprint>-<artifact>-resolution-p$((i + 1)).md -- and have the
      verification pass declare it in 'resolves_divergence:'."
      F_UNRESOLVED=1
      continue
    fi
    # Resolve the record path relative to the artifact directory when it is bare.
    ac_resolve_record "$rec" "$ver_file"; rec="$RESOLVED_REC"
    if ! validate_record "$rec" "${P_FILE[$i]}" "$i"; then
      err "F -- RESOLUTION" "$(basename "$ver_file") claims to resolve
      $(basename "${P_FILE[$i]}"), but $F_WHY"
      F_UNRESOLVED=1
    fi
  else
    # The hard block IS the terminal pass. Arm D owns that failure at the gate -- but
    # --cycle-state needs to know whether the operator has already adjudicated it, because
    # that is exactly the moment the verification pass becomes legal.
    terminal_record_resolves "$i" && RESOLVED_TERMINAL=1
  fi
done

# THE SAME QUESTION, FOR A DIVERGENCE NOBODY STAMPED.
#
# Arm C detects a divergence on the residue, not on the label: a pass whose prior-scope
# CRITICALs rose and which did not stamp DIVERGENT_HARD_BLOCK is still DIVERGING, and
# --cycle-state must STOP on the condition, not on the honesty of the label. But arm C raised
# its error and latched `C_DIVERGED` INLINE, while the loop above -- the only reader of
# resolution records on the divergence path -- `continue`s past every pass that is not stamped
# DIVERGENT_HARD_BLOCK. So an arm-C pass's record was never read, and nothing could clear the
# latch.
#
# THE COST WAS A DEADLOCK. A sharded pass is never stamped: the shard merge stamps
# DIVERGENT_HARD_BLOCK only when a shard declared it, and a divergence that exists only in the
# SUMMED prior-scope count is one no shard saw. Measured on a consumer's real sharded
# architecture series, copied to scratch with a valid CUT_SCOPE record beside it: DIVERGENT/3,
# and the record changed nothing. Releasing only the terminal lookup took that series to
# RESOLVED/0 -- and then the verification pass the record authorizes re-latched it, DIVERGENT/3
# and gate exit 1, because arm C's error was raised before any record was known. One dispatch
# released, then the same deadlock one pass later. The consumer cannot re-stamp the pass: its
# shards notarize the pre-cut document sha.
#
# So an arm-C pass is a hard block for RESOLUTION purposes, exactly as a stamped one is. Not
# terminal: resolved iff the next pass declares a record `validate_record` accepts against it.
# Terminal: arm C's error stands at the gate (as arm D's does for a stamped terminal block),
# and --cycle-state asks the same terminal question the stamped and stall paths ask.
#
# ORDERING. This block must sit AFTER the loop above, so the record path resolves exactly as
# arm F's does, and BEFORE the stall block below, which reads RESOLVED_TERMINAL. Indexed on
# `ci`, never `i`, so no line here is spelled the same as a line in arm F.
for ((ci = 0; ci < N; ci++)); do
  [ "${P_CDIV[$ci]}" = "1" ] || continue

  if [ "$((ci + 1))" -lt "$N" ]; then
    cdiv_ver="${P_FILE[$((ci + 1))]}"
    cdiv_rec="${P_RESOLVES[$((ci + 1))]}"
    if [ -n "$cdiv_rec" ]; then
      ac_resolve_record "$cdiv_rec" "$cdiv_ver"; cdiv_rec="$RESOLVED_REC"
      if validate_record "$cdiv_rec" "${P_FILE[$ci]}" "$ci"; then
        continue
      fi
      err "F -- RESOLUTION" "$(basename "$cdiv_ver") claims to resolve
      $(basename "${P_FILE[$ci]}"), but $F_WHY"
    fi
    err "C -- DIVERGENCE" "${P_CDIV_MSG[$ci]}"
    C_DIVERGED=1
  else
    err "C -- DIVERGENCE" "${P_CDIV_MSG[$ci]}"
    C_DIVERGED=1
    terminal_record_resolves "$ci" && RESOLVED_TERMINAL=1
  fi
done

# THE SAME QUESTION, FOR THE OTHER WAY A TERMINAL PASS STOPS.
#
# `RESOLVED_TERMINAL` was assigned in exactly one place: inside the loop above, whose
# first line is `[ "${P_VERDICT[$i]}" = "DIVERGENT_HARD_BLOCK" ] || continue`. A STALLED
# terminal pass stamps `EXIT_CONDITION_NOT_MET` -- that is what a stall IS -- so it was
# `continue`d past and the flag stayed 0 forever. Both readers of the flag on the stall
# path (arm E's gate error below, and the emit block's STALL branch) then tested a value
# that could never be 1. `RESOLVED` was unreachable for a stall and that branch was dead
# code.
#
# THE COST WAS A DEADLOCK, NOT A COSMETIC GAP. Arm E's own remedy text instructs the lead
# to "resolve on the record and run ONE verification pass", and `ai-dlc-acknowledge.sh`
# denies every dispatch on rc 3. So the sanctioned exit from a stall was closed: you wrote
# the record arm E asked for, the state stayed STALLED/rc 3, and the verification pass the
# remedy names could not be dispatched. The only way forward was to forge the terminal
# pass's verdict -- the one thing the notarization exists to prevent.
#
# Reported as a consumer push candidate against a LIVE stalled series, with the verdict
# token as the sole variable between the two arms. Reproduced here before the fix.
#
# The stall condition is recomputed rather than read from `STALL_LIVE`, because that
# variable is set by arm E BELOW this point and reading it here would be the same
# ordering mistake one line over.
if [ "$RESOLVED_TERMINAL" -eq 0 ] && [ "$N" -gt 0 ] \
   && [ "$LAST_VERDICT" != "EXIT_CONDITION_MET" ] \
   && [ "$STALL_PEAK" -ge "$STALL_THRESHOLD" ]; then
  terminal_record_resolves "$((N - 1))" && RESOLVED_TERMINAL=1
fi

# =============================================================================
# E. STALL -- hoisted (v0.59.0).
# =============================================================================
# WHY IT WAS INSIDE THE `case`, AND WHY THAT WAS THE BUG. Arm E used to live in the
# `*)` branch of the terminal-verdict switch. A series ending DIVERGENT_HARD_BLOCK
# takes arm D's branch and E was NEVER EVALUATED.
#
# Measured on the reference consumer's live series: it held 0 CRITICAL / 1 MAJOR
# across passes 11, 12, 13 and 14, so the stall run reached 3 against K=2. E was TRUE
# at p13 and TRUE at p14 -- and nothing ran the validator mid-cycle, so it never
# spoke. Then p15 diverged and E went STRUCTURALLY DARK for the rest of the series.
# Had it fired at p13 the cycle would have stopped four passes before the first of the
# two divergences that produced the escalation.
#
# A rung that goes dark exactly when the cycle it polices goes wrong reads exactly like
# a rung that passed. That is this repo's recurring defect class, and this is an
# instance of it sitting one rung away from v0.57.0's fix for the same thing.
#
# E is a property of the SERIES. Only its SUPPRESSION is a property of the terminal
# verdict: a cycle that stalled and then CONVERGED did terminate, and E exists to stop
# cycles that do not terminate, not to punish slow ones.
STALL_LIVE=0
if [ "$LAST_VERDICT" != "EXIT_CONDITION_MET" ] && [ "$STALL_PEAK" -ge "$STALL_THRESHOLD" ]; then
  STALL_LIVE=1
  if [ "$RESOLVED_TERMINAL" -eq 0 ]; then
    err "E -- STALL" "the cycle held a blocking MAJOR count ABOVE the exit ceiling of
      $MAJOR_EXIT_CEILING at $CRITICAL_EXIT_CEILING CRITICAL across $((STALL_PEAK + 1))
      consecutive passes (from $STALL_PEAK_FROM through $STALL_PEAK_AT).
      It is neither converging nor diverging -- it is STALLED, and no other rung catches that:
      blocking MAJOR above the ceiling means not converged, CRITICAL at the ceiling means not
      divergent, so the cycle falls through to 'run another pass' forever.
      ANOTHER PASS IS NOT THE REMEDY. A plateau at zero CRITICAL is repair-induced: each repair
      rewrites the prose around a claim nobody verified, and the next pass falsifies the rewrite
      with one more counterexample. Passes are buying counterexamples, not convergence.
      The cycle should have STOPPED at $STALL_PEAK_AT.
      Do ONE of these, then resolve on the record and run ONE verification pass:
        (a) VERIFY THE DISPUTED FACT MECHANICALLY. If the artifact asserts a universal
            ('all seven sites are correct'), stop arguing it in prose -- enumerate it in
            code and paste the enumeration. A universal nobody checked is what the
            adversary keeps falsifying.
        (b) CUT THE CLAIM. If it cannot be verified cheaply, delete it. An unverifiable
            assertion is not load-bearing; it is the thing generating the MAJORs.
        (c) ESCALATE to the operator with the standing MAJOR and its cost. A HARD_BLOCK
            the operator adjudicates in one turn beats a cycle that never terminates."
  fi
fi

# =============================================================================
# I. RESOLUTION CEILING -- the sanctioned exit, taken more than once.
# =============================================================================
# WHAT ARM E CANNOT SEE, BY CONSTRUCTION. Arms C, D and E all stop a cycle, and all
# three take the SAME exit: a resolution record clears the state and the verification
# pass resumes. `terminal_record_resolves` is what suppresses them. So a cycle that is
# stopped, released, stopped again and released again presents to every one of those
# rungs as a cycle that keeps being legitimately resolved. The rung fires each time and
# is satisfied each time. Nothing counts how often.
#
# THIS ARM WAS SPECIFIED AS A PASS CEILING AND THE MEASUREMENT REFUTED THAT. Across the
# reference consumer's 80 series, a ceiling of 4 passes fires 3 times: once on a series
# where arm E ALREADY fires at the same pass (0 CRITICAL / 1,1,2 MAJOR over p4-p6 -- the
# stall run is never reset, so E is live at p5, measured `rc=3 STALLED`), and twice on
# cycles that converged one pass later. One duplicate, two false fires, no unique catch.
# A pass count was the wrong noun. The 7-pass series did not run long because nothing
# stopped it -- it was stopped and adjudicated THREE times, and each adjudication cited
# operator words that pass --cite. What was unbounded was the RELEASE, not the cycle.
#
# THE SPLIT IS NOT A JUDGMENT CALL -- IT IS THIS FILE'S OWN, at the CHANGE_APPROACH arm
# of validate_record: "if CHANGE_APPROACH + RESTART_CYCLE exceed CUT_SCOPE +
# REVERT_REPAIR across two consecutive sprints, they are being used as an escape hatch
# and need an anchor." That tightening condition was written down and never evaluated.
# This arm is its per-series half; the cross-sprint count it actually describes is a
# different mechanism and is NOT claimed here.
#
#   ANCHORED   CUT_SCOPE     -- bytes FALL, or scope_delta names a removed span (F5).
#              REVERT_REPAIR -- artifact_sha_after must match a sha an EARLIER PASS
#              NOTARIZED (F5). Neither can be obtained
#              by relabelling a field, which is what makes them a release rather than a
#              second escape hatch.
#   UNANCHORED CHANGE_APPROACH, RESTART_CYCLE -- "no byte-level predicate exists", as
#              F5 says out loud. A second one of these is the cycle trying again at the
#              same size, which is the shape that does not terminate.
#
# WHY IT DOES NOT WEDGE, WHICH IS THE WHOLE DESIGN. The obvious form -- "more than one
# record -> exit 3" -- denies the verification pass the SECOND record exists to
# authorize, at the moment it is written. That is v0.247.0/v0.248.0's deadlock reopened
# one arm over, and it is why the predicate keys on the KIND of the newest record rather
# than on the count alone: the release is always available, always one field, and
# arithmetically closed. On the measured series the operator supplied CUT_SCOPE one pass
# later of their own accord; this arm asks for it at the pass where the second
# unanchored release was written instead.
#
#   Failure caught: a cycle takes the sanctioned exit repeatedly, each time with a kind
#     nothing can check, and every rung reports RESOLVED.
#   Measurement: 6 resolution records across 809 planning artifacts; exactly one series
#     holds more than one, and it is the 20.3-hour architecture cycle -- 1 catch, 0 false
#     fires over the whole corpus.
#   False-positive cost: one operator turn, spent choosing an anchored kind.
#   Removal condition: retire when two consecutive sprints record zero series holding
#     more than one valid resolution record.
RESOLUTION_CEILING="${AI_DLC_RESOLUTION_CEILING:-1}"
CEILING_LIVE=0
CEILING_COUNT=0
CEILING_KIND=""
CEILING_REC=""
CEILING_AT=""
if [ "$N" -gt 0 ]; then
  ceil_top=-1
  for ceil_rec in $(ls "$(dirname "${P_FILE[0]}")"/*-resolution-p*.md 2>/dev/null); do
    # Records for OTHER series share the directory. Bind each one to a pass in THIS
    # series by its own `resolves:` target; an unbindable record is not ours to count.
    ceil_target="$(basename "$(record_field "$ceil_rec" 'resolves')")"
    [ -n "$ceil_target" ] || continue
    ceil_idx=-1
    for ((ci = 0; ci < N; ci++)); do
      if [ "$(basename "${P_FILE[$ci]}")" = "$ceil_target" ]; then ceil_idx=$ci; break; fi
    done
    [ "$ceil_idx" -ge 0 ] || continue
    # Only a VALID record counts. An invalid one is arm F's failure, not a release, and
    # counting it here would fail a cycle twice for one defect.
    # A record whose only failure is its AFTER-STATE is still a release: leaving it unfilled must not lower
    # the count.
    validate_record "$ceil_rec" "${P_FILE[$ceil_idx]}" "$ceil_idx" || [ "$F_AFTER" -eq 1 ] || continue
    CEILING_COUNT=$((CEILING_COUNT + 1))
    if [ "$ceil_idx" -gt "$ceil_top" ]; then
      ceil_top="$ceil_idx"
      CEILING_KIND="$(record_field "$ceil_rec" 'resolution')"
      CEILING_REC="$ceil_rec"
      CEILING_AT="$(basename "${P_FILE[$ceil_idx]}")"
    fi
  done
fi
# Suppressed by convergence for the same reason arm E is: this arm exists to stop cycles
# that do not terminate, not to punish one that did. A gate over a converged series never
# fires it, so no already-shipped cycle fails retroactively.
if [ "$CEILING_COUNT" -gt "$RESOLUTION_CEILING" ] && [ "$LAST_VERDICT" != "EXIT_CONDITION_MET" ]; then
  case "$CEILING_KIND" in
    CHANGE_APPROACH|RESTART_CYCLE)
      CEILING_LIVE=1
      err "I -- CEILING" "this series has taken the sanctioned resolution exit $CEILING_COUNT times
      (ceiling: $RESOLUTION_CEILING), and the most recent release -- $(basename "$CEILING_REC"), resolving
      $CEILING_AT -- declares '$CEILING_KIND', which no byte-level predicate can check.
      THE CYCLE IS NOT BEING STOPPED TOO LATE. It is being RELEASED too cheaply. Arms C, D
      and E each stop this series and each is satisfied by a record; none of them counts how
      many. The divergence contract sanctions ONE stop-adjudicate-resolve-verify per cycle.
      Beyond it, 'change the approach' is the cycle trying again at the same size, and that
      is the shape that does not terminate.
      ANOTHER UNANCHORED RESOLUTION IS NOT THE REMEDY. Re-adjudicate to a kind that closes
      by arithmetic, and the block lifts on the same pass:
        CUT_SCOPE      -- the artifact SHRINKS, or 'scope_delta:' quotes 20 or more bytes
                          that were removed; 'scope_delta:' names what went either way.
                          This is the one the measured instance reached on its own, one
                          pass later than here.
        REVERT_REPAIR  -- 'artifact_sha_after:' must match bytes an EARLIER PASS in this
                          series notarized. A revert lands on a state that was reviewed.
      Neither can be obtained by editing the kind field, which is exactly why they are the
      release and '$CEILING_KIND' is not.
      (Operator override, for a document that genuinely needs it: AI_DLC_RESOLUTION_CEILING.)" ;;
  esac
fi

# =============================================================================
# J. RE-OPEN -- a pass ran after the series had already stamped EXIT_CONDITION_MET.
# =============================================================================
# THIS IS ARM F GENERALISED, AND ARM F SHOULD HAVE CAUGHT IT. Arm F's rule is that a
# pass following a TERMINAL state must declare the record that authorised it, and it
# keys on `DIVERGENT_HARD_BLOCK`. `EXIT_CONDITION_MET` is terminal too -- it is the
# state the whole gate exists to reach -- so running a pass after it walks past a
# terminal state in exactly the way running a pass after a hard block does. Arm F was
# keyed on the wrong predicate, not missing a concept.
#
# THE MEASURED CASE. One consumer's `research-requirements` series reached
# EXIT_CONDITION_MET at pass 2 and was re-opened by an Advanced Elicitation run that
# edited the artifact AFTER convergence. That cost a fresh five-pass sub-cycle
# (adversarial p3 -> repair -> p4 fresh MAJOR -> repair -> p5 MET) and nothing in Rule 8
# governed it, because nothing named the state it walked past.
#
# THE PREDICATE KEYS ON `artifact_sha`, AND IT USED TO KEY ON `blocking > 0`. The old
# form asked whether the successor pass FOUND anything; this one asks the question that
# actually defines a re-open -- did the artifact MOVE after it was signed off.
#
# WHY IT CHANGED (v0.413.0). The `blocking > 0` narrowing was justified by Rule 8's
# per-intensity pass FLOOR: across 28 series the naive form ("a MET pass followed by any
# pass") fired 5 times and two were called false -- `s290-discovery` p1 MET -> p2 MET and
# `s292-stories` p1 MET -> p2 MET -- on the grounds that a `full` cycle whose p1 already
# converged still OWED its second pass. v0.413.0 retired that floor, so the justification
# is gone. RE-MEASURING THE TWO CASES ALSO SHOWED THE OLD COMMENT WAS WRONG ABOUT THEM:
# they are NOT the same shape.
#
#   s292-stories  p1 sha 307b013da152 -> p2 sha 307b013da152   SAME bytes. Re-reviewed,
#                 same contract, same residue, nothing learned and nothing lost.
#   s290-discovery p1 sha 0db9fd8392bf -> p2 sha cd1450150cd7  DIFFERENT bytes, same
#                 `artifact: product-brief.md`. The brief MOVED after it was notarised.
#                 That is a re-open by this arm's own definition, and the old predicate
#                 let it through only because the successor happened to find nothing.
#
# Measured over the reference consumer at the time of the change: 71 series, 161
# consecutive pass pairs, 6 of them following a MET pass. Keying on the sha leaves 5
# fires and exempts 1 -- the same-bytes pass -- against the old form's 4 fires and 2
# exemptions. One new catch, zero new false positives, and the exemption is now closed
# BY CONSTRUCTION: identical bytes under an identical contract cannot yield a different
# residue, so re-reviewing them costs nothing and can never be a re-open.
#
# AN ABSENT SHA ON EITHER SIDE EXEMPTS, and that is a deliberate fail-open. The field
# postdates the earliest passes, and a check that errors on pre-migration data is one the
# operator turns off. In the measured corpus the field is present on 161 of 161 pairs, so
# the tolerance costs nothing there; `reopen-sha-absent` in the fixture pins it so it
# cannot be silently withdrawn.
REOPEN_LIVE=0
REOPEN_AT=""
REOPEN_FROM=""
for ((i = 0; i + 1 < N; i++)); do
  [ "${P_VERDICT[$i]}" = "EXIT_CONDITION_MET" ] || continue
  j=$((i + 1))
  # Fail open where the evidence is absent: a pass with no notarised sha cannot be
  # compared, and guessing is worse than abstaining.
  [ -n "${P_SHA[$i]}" ] && [ -n "${P_SHA[$j]}" ] || continue
  # Same bytes, same contract, same residue -- re-reviewing them costs nothing.
  [ "${P_SHA[$i]}" != "${P_SHA[$j]}" ] || continue
  nxt_block=$(( ${P_CRIT[$j]:-0} + ${P_MAJOR[$j]:-0} ))
  REOPEN_LIVE=1
  REOPEN_FROM="$(basename "${P_FILE[$i]}")"
  REOPEN_AT="$(basename "${P_FILE[$j]}")"
  if [ -z "${P_RESOLVES[$j]}" ]; then
    err "J -- REOPEN" "$REOPEN_FROM stamps EXIT_CONDITION_MET and $REOPEN_AT ran after it
      against DIFFERENT BYTES -- ${P_SHA[$i]} then ${P_SHA[$j]} -- reporting $nxt_block
      CRITICAL+MAJOR finding(s).
      EXIT_CONDITION_MET IS A FREEZE POINT. The same bytes reviewed under the same contract
      yield the same residue, so a CHANGED artifact_sha after a MET pass is proof the artifact
      MOVED after it was signed off -- that is a RE-OPEN, and it costs a fresh sub-cycle.
      A pass that re-reviews the SAME sha finds the same residue and costs nothing; this one
      is not that, whatever it happened to find.
      The cycle is ORDERED: Party Mode -> Advanced Elicitation -> Adversarial Review.
      Elicitation runs BEFORE the convergence cycle, never after it. The measured instance of
      this arm was exactly that -- an elicitation editing an artifact its series had already
      notarised, buying a five-pass sub-cycle nobody scheduled.
      Declare it on the record: write a resolution with 'resolution: REOPEN_AFTER_MET' naming
      what moved and why, and have $REOPEN_AT cite it with 'resolves_divergence:'. After MET,
      an improvement is deferred to the NEXT step's artifact or it re-opens this series on the
      record -- it does not simply happen."
  else
    # A declared re-open is a sanctioned exit, exactly as a resolved hard block is -- and only
    # when the record it cites IS one. This door used to accept any string in
    # `resolves_divergence:`, so a series citing a record that was never written, or one that
    # resolves some other pass, or one no operator authorized, walked through it. The citation
    # is now held to the same validate_record arm F holds a hard block's to: it must exist,
    # point back at THIS MET pass, anchor on the sha that pass notarized, agree with its own
    # kind (F5) and cite the operator (F6, F7).
    j_rec="${P_RESOLVES[$j]}"
    ac_resolve_record "$j_rec" "${P_FILE[$j]}"; j_rec="$RESOLVED_REC"
    if validate_record "$j_rec" "${P_FILE[$i]}" "$i"; then
      REOPEN_LIVE=0
    else
      err "J -- REOPEN" "$REOPEN_AT re-opens $REOPEN_FROM citing '${P_RESOLVES[$j]}', but $F_WHY
      A re-open is sanctioned by a VALID record, not by the field naming one. Write the
      'resolution: REOPEN_AFTER_MET' record against $REOPEN_FROM (_gate-procedures.md, the
      amendment procedure) and cite it."
    fi
  fi
done

# =============================================================================
# M. CAP -- the series is bounded at p3 (BL-911).
# =============================================================================
# A pass numbered 3 or more that does not stamp EXIT_CONDITION_MET (cap_capped) STOPS the series as a
# stall does. Runs in --cycle-state and at the gate, for a BOUND series only (era_resolve, above). A PROVISIONAL
# pass (P_PROV) is exempt at each of the three reads below: --cycle-state answers CONTINUE and the confirming pass
# runs. The confirming pass is not exempt: numbered 3 or more and not met, it caps.
#   terminal   a capped terminal pass is CAP_LIVE: --cycle-state answers CAPPED (rc 3) until a resolution
#              record validate_record accepts against it exists (terminal_record_resolves, the
#              RESOLVED_TERMINAL site below), then RESOLVED (rc 0) and the verification pass may run.
#   walked     a pass after a capped pass must declare that record in `resolves_divergence:`, held to
#              validate_record (F2: it resolves the capped pass itself). Missing or invalid is FAIL (M)
#              and CAP_UNRESOLVED, which --cycle-state reads as CAPPED. A capped pass that is
#              DIVERGENT_HARD_BLOCK, or diverged by arm C's residue, is arm F's and the arm-C block's.
#   The record kinds are VALID_RESOLUTIONS, unchanged: "repair it once more" is CHANGE_APPROACH, which
#   arm I's RESOLUTION_CEILING counts; CUT_SCOPE is anchored on a byte fall or a named removed span, and
#   REVERT_REPAIR on a notarized sha.
#   LEGACY     a series the era leaves unbound: nothing binds; the gate prints one PENDING line.
# Fork-free unless a capped pass exists.
CAP_LIVE=0
CAP_UNRESOLVED=0
cap_any=0
for ((i = 0; i < N; i++)); do cap_capped "${P_NUM[$i]}" "${P_VERDICT[$i]}" && [ "${P_PROV[$i]}" != 1 ] && { cap_any=1; break; }; done
if [ "$cap_any" -eq 1 ]; then
  era_resolve "${P_FILE[0]}" "${P_AT[0]:-}"
  if [ "$ERA_STATE" = bound ]; then
    for ((i = 0; i + 1 < N; i++)); do
      cap_capped "${P_NUM[$i]}" "${P_VERDICT[$i]}" && [ "${P_PROV[$i]}" != 1 ] || continue
      [ "${P_VERDICT[$i]}" = "DIVERGENT_HARD_BLOCK" ] && continue
      [ "${P_CDIV[$i]}" = "1" ] && continue
      cap_ver="${P_FILE[$((i + 1))]}"
      cap_rec="${P_RESOLVES[$((i + 1))]}"
      cap_name="$(basename "${P_FILE[$i]}")"
      if [ -z "$cap_rec" ]; then
        err "M -- CAP" "$cap_name is pass ${P_NUM[$i]} and stamps ${P_VERDICT[$i]:-<none>}, which CAPS the
      series, and $(basename "$cap_ver") ran after it without declaring 'resolves_divergence:'.
      A series is bounded at p3: a p3 that does not converge STOPS exactly as a stall does.
        STOP -> ADJUDICATE -> RESOLVE -> VERIFY
      FIX: write the record the operator's adjudication authorized --
      $(dirname "$cap_ver")/<artifact>-resolution-p${P_NUM[$i]}.md, 'resolves: $cap_name', one of
      $VALID_RESOLUTIONS ('repair it once more' is CHANGE_APPROACH) -- and have the next pass declare it."
        CAP_UNRESOLVED=1
        continue
      fi
      ac_resolve_record "$cap_rec" "$cap_ver"; cap_rec="$RESOLVED_REC"
      if ! validate_record "$cap_rec" "${P_FILE[$i]}" "$i"; then
        err "M -- CAP" "$(basename "$cap_ver") follows $cap_name, which CAPS the series, and claims to
      resolve it, but $F_WHY"
        CAP_UNRESOLVED=1
      fi
    done
    if cap_capped "${P_NUM[$((N - 1))]}" "$LAST_VERDICT" && [ "${P_PROV[$((N - 1))]}" != 1 ] && [ "$LAST_VERDICT" != "DIVERGENT_HARD_BLOCK" ]; then
      CAP_LIVE=1
      [ "$RESOLVED_TERMINAL" -eq 1 ] || { terminal_record_resolves "$((N - 1))" && RESOLVED_TERMINAL=1; }
    fi
  elif [ "$ERA_STATE" = legacy ] && [ "$CYCLE_STATE" -eq 0 ]; then
    echo "PENDING (M -- CAP): the series opened (${P_AT[0]:-<none>}) before the installed rulebook's cap"
    echo "      sentence was committed (${ERA_STAMP}). Legacy series: a capped pass in it is not bound."
  fi
fi

# =============================================================================
# --cycle-state: emit and exit. Arm D does NOT run.
# =============================================================================
if [ "$CYCLE_STATE" -eq 1 ]; then
  if [ "$UNADJUDICABLE" -eq 1 ]; then
    exit 1
  fi
  if [ "$KIND_CHECK" -eq 1 ]; then
    # Each kind against the arm that would refuse a record of it over the LAST pass. The ceiling line asks
    # arm I's own test with the count as it would be: a terminal pass whose counted record is being
    # re-adjudicated adds none.
    kc_n=$((N - 1)); kc_count="$CEILING_COUNT"; kc_met=0; kc_rev=0
    [ "${ceil_top:--1}" -eq "$kc_n" ] || kc_count=$((kc_count + 1))
    kc_now="${P_SHA[$kc_n]}"
    kc_art="$(block_field "$LAST_FILE" 'artifact')"; kc_art="${kc_art%%[[:space:]]*}"
    case "$kc_now" in *=*) ;; *) [ -n "$kc_art" ] && [ -f "$kc_art" ] && kc_now="$(k2_sha "$kc_art")" ;; esac
    for ((i = 0; i < N; i++)); do
      [ "${P_VERDICT[$i]}" = EXIT_CONDITION_MET ] && kc_met=1
      [ "$i" -lt "$kc_n" ] && [ -n "${P_SHA[$i]}" ] && [ "${P_SHA[$i]}" != "$kc_now" ] && kc_rev=1
    done
    echo "KIND CUT_SCOPE RUNNABLE"
    if [ "$kc_rev" -eq 1 ]; then echo "KIND REVERT_REPAIR RUNNABLE"
    else echo "KIND REVERT_REPAIR REFUSED F: no pass before $(basename "$LAST_FILE") notarized bytes other than the ones on disk"; fi
    for kc_k in CHANGE_APPROACH RESTART_CYCLE; do
      if [ "$kc_count" -gt "$RESOLUTION_CEILING" ] && [ "$LAST_VERDICT" != EXIT_CONDITION_MET ]; then
        echo "KIND $kc_k REFUSED I: it would be release $kc_count of this series, over the ceiling of $RESOLUTION_CEILING"
      else echo "KIND $kc_k RUNNABLE"; fi
    done
    if [ "$kc_met" -eq 1 ]; then echo "KIND REOPEN_AFTER_MET RUNNABLE"
    else echo "KIND REOPEN_AFTER_MET REFUSED J: no pass of this series stamps EXIT_CONDITION_MET"; fi
    KIND_DONE=1
    exit 0
  fi
  STATE="CONTINUE"
  RC=0
  DIV_LIVE=0
  if [ "$LAST_VERDICT" = "DIVERGENT_HARD_BLOCK" ] || [ "$C_DIVERGED" -eq 1 ] \
   || [ "$F_UNRESOLVED" -eq 1 ]; then DIV_LIVE=1; fi

  # EVERY DENY-WORTHY RUNG OUTRANKS "the last pass stamped MET", AND THAT ORDERING IS THE
  # WHOLE MECHANISM. A rung placed after the thing it polices cannot fire -- this file
  # already paid for that twice (arm E inside arm D's case, then the CEILING hoist), and
  # both fixes moved one branch without asking what else sat behind the same door.
  #
  # WHAT SAT BEHIND IT. `--cycle-state` runs arms C, E, F and J, but a series that walked
  # past an unresolved hard block and then reached MET leaves LAST_VERDICT =
  # EXIT_CONDITION_MET, so a CONVERGED branch reached first answered CONVERGED/0 and every
  # one of those rungs went silent. The GATE refused those same series (exit 1) while the
  # HOOKS were told to proceed -- two readers of one predicate disagreeing, which is
  # precisely what this file's "THE HOOKS HOLD NO LOGIC" contract exists to prevent.
  # Measured on the fixture: divergent-unresolved, divergent-frozen,
  # divergent-laundered-cut and divergent-laundered-revert all failed the gate and all
  # reported CONVERGED/0 here.
  #
  # ONLY THE rc-3 CONDITIONS ARE HOISTED, and that is deliberate. A divergence or stall
  # that was RESOLVED on the record and then ran to MET has converged, and must keep
  # saying so -- hoisting the resolved states too would relabel every healthy recovered
  # series as RESOLVED and lose the distinction the hooks report to the operator.
  #
  # A WALKED UNFILLED IS FIRST. An unfilled record also fails the arm that reads it, so any state ranked
  # above it would send the lead to the operator for a field the lead can fill. A TERMINAL one is ranked
  # where filling the record gives RESOLVED: below REOPENED and CEILING, which a filled record does not
  # lift, and not while a pass walked past an earlier capped one with no valid record.
  if [ -n "$AFTER_BAD" ]; then
    STATE="UNFILLED"; RC=3
  elif [ "$REOPEN_LIVE" -eq 1 ]; then
    STATE="REOPENED"; RC=3
  elif [ "$CEILING_LIVE" -eq 1 ]; then
    STATE="CEILING"; RC=3
  elif [ -n "$TERM_AFTER" ] && [ "$RESOLVED_TERMINAL" -ne 1 ] && [ "$CAP_UNRESOLVED" -eq 0 ]; then
    STATE="UNFILLED"; RC=3; AFTER_BAD="$TERM_AFTER"
  elif [ "$DIV_LIVE" -eq 1 ] && [ "$RESOLVED_TERMINAL" -ne 1 ]; then
    STATE="DIVERGENT"; RC=3
  elif [ "$STALL_LIVE" -eq 1 ] && [ "$RESOLVED_TERMINAL" -ne 1 ]; then
    STATE="STALLED"; RC=3
  elif [ "$CAP_UNRESOLVED" -eq 1 ] || { [ "$CAP_LIVE" -eq 1 ] && [ "$RESOLVED_TERMINAL" -ne 1 ]; }; then
    STATE="CAPPED"; RC=3
  elif [ "$LAST_VERDICT" = "EXIT_CONDITION_MET" ]; then
    STATE="CONVERGED"
  elif [ "$DIV_LIVE" -eq 1 ] || [ "$STALL_LIVE" -eq 1 ] || [ "$CAP_LIVE" -eq 1 ]; then
    STATE="RESOLVED"
  fi
  printf '%s\t%s%s\n' "$STATE" "$LAST_FILE" "${AFTER_BAD:+	$AFTER_BAD}"
  exit "$RC"
fi

# AN AFTER-STATE FAILURE NO ARM REPORTED IS REPORTED HERE, ONCE. Arms F, C, J and M print the record a pass
# cites; arm I reads every record of the series and prints none, so an unfilled record no pass cites would
# leave the gate silent. Matched on the record's file name, because a citation may spell its path another way.
for ((i = 0; i < AFTER_N; i++)); do
  case "$ERR_SEEN" in *"${AFTER_LIST[$i]}"*) continue ;; esac
  err "F -- RESOLUTION" "${AFTER_FULL[$i]}"
done

# =============================================================================
# K. SHARD -- a pass over a MULTI-FILE artifact is the merge of a sharded review.
# =============================================================================
# GATE ONLY, like H and D: the hooks call --cycle-state on every turn and this arm reads git.
#
# Rule 28 ("Split dispatch", files axis): an artifact of two or more files is reviewed by one
# adversary per file plus one cross-file adversary, and `merge-adversarial-shards.sh` joins
# them into the ONE pass file this series reads, writing `shard_tool_use_ids:` into its block.
# A pass over such an artifact WITHOUT that line was written by one whole-subject reviewer.
#
#   subject    the TERMINAL pass only -- `$LAST_FILE`, the same pass arm D reads. An earlier
#              unsharded pass followed by a sharded terminal pass is RECOVERED: the remedy this
#              arm prints (re-run sharded, written as the next pass number) is only satisfiable
#              if the arm stops reading the pass it superseded. Keyed on every pass, one
#              whole-subject pass failed its series forever and no action could clear it.
#   candidate  the pass's `artifact:` (first token, trailing `/` dropped) resolves, walking up
#              from the pass file's directory, to a DIRECTORY holding two or more `*.md`
#              entries -- the SAME set the merge lists (`for f in "$STORIES_DIR"/*.md` with
#              `[ -e ]`), so this arm never demands a merge the merge would refuse -- and its
#              `shard_tool_use_ids:` carries no `<key>=toolu_...` token.
#   FAIL       the series' FIRST pass is at or after the first commit stamping
#              `.claude/.ai-dlc-version` at K_RELEASE or later.
#   PENDING    no such stamp, no git work tree, or a first pass stamped before it, or an
#              `invoked_at` that is not ISO 8601 UTC. Printed, never counted.
#
# A comma list in `artifact:` names files, not a directory, and resolves to nothing; such a
# series is not a candidate. That is residue, not a pass: the arm cannot see a multi-file review
# spelled as a list.
#
# FALSE-POSITIVE SET. On the reference consumer as pulled, every directory-artifact series
# predates the stamp, so every candidate is PENDING and none fails; the narrowing is the stamp
# date keyed on the series' FIRST pass (a series opened before the release finishes under the
# rules it opened under). The stamp reader copies validate-scope-confirmation.sh's
# `sdi_first_stamp_epoch` shape with this release and a UTC ISO date in place of an epoch, so
# the comparison is a string compare and costs no `date` fork.
K_RELEASE="0.663.0"

k_count_md() {   # $1 dir -> K_COUNT, the merge's own story count. No subshell.
  K_COUNT=0
  for k_md in "$1"/*.md; do [ -e "$k_md" ] && K_COUNT=$((K_COUNT + 1)); done
}
k_has_ids() {    # $1 the shard_tool_use_ids: value -> 0 when it carries a <key>=<DISPATCH_ID_PREFIXES> token
  local kp
  for kp in $DISPATCH_ID_PREFIXES; do
    case " $1" in *="$kp"?*) return 0 ;; esac
  done
  return 1
}
k_resolve() {    # $1 pass file, $2 artifact token -> K_DIR (empty when no directory resolves)
  K_DIR=""
  kt="${2%/}"
  [ -n "$kt" ] || return 0
  case "$kt" in /*) [ -d "$kt" ] && K_DIR="$kt"; return 0 ;; esac
  case "$1" in /*/*) kd="${1%/*}" ;; */*) kd="$PWD/${1%/*}" ;; *) kd="$PWD" ;; esac
  while [ -n "$kd" ]; do
    if [ -d "$kd/$kt" ]; then K_DIR="$kd/$kt"; return 0; fi
    kd="${kd%/*}"
  done
  return 0
}
k_stamp_parse() {  # git log -p text on stdin -> earliest UTC ISO commit stamping >= K_RELEASE
  awk -v rel="$K_RELEASE" '
    function ge(a, b,   x, y, i) {
      split(a, x, "."); split(b, y, ".")
      for (i = 1; i <= 3; i++) {
        if ((x[i] + 0) > (y[i] + 0)) return 1
        if ((x[i] + 0) < (y[i] + 0)) return 0
      }
      return 1
    }
    /^C [0-9][0-9][0-9][0-9]-/ { t = $2; next }
    /^\+version:/ {
      v = $0; sub(/^\+version:[[:space:]]*/, "", v); sub(/[[:space:]].*$/, "", v)
      if (v != "" && ge(v, rel) && (best == "" || t < best)) best = t
    }
    END { if (best != "") print best }'
}

K_CAND=""
if ac_on K && [ "$N" -gt 0 ]; then
  # ONE awk over the TERMINAL pass file: `<file>\t<artifact>\t<shard_tool_use_ids>`. Not every
  # pass -- see `subject` above; an earlier whole-subject pass is superseded, not a finding.
  k_rows="$(awk '
    FNR == 1 { if (NR > 1) print f "\t" a "\t" s; f = FILENAME; a = ""; s = ""; inb = 0 }
    /SKILL_INVOCATION_PROVENANCE v1/ { inb = 1; next }
    /SKILL_INVOCATION_PROVENANCE_END/ { inb = 0; next }
    inb && a == "" && /^artifact:/ { a = $0; sub(/^artifact:[ \t]*/, "", a); sub(/[ \t].*$/, "", a) }
    inb && s == "" && /^shard_tool_use_ids:/ { s = $0; sub(/^shard_tool_use_ids:/, "", s); if (s == "") s = " " }
    END { if (NR > 0) print f "\t" a "\t" s }' "$LAST_FILE")" || {
    echo "validate-adversarial-convergence.sh: arm K could not read the pass files; no verdict" >&2
    exit 2
  }
  while IFS="$(printf '\t')" read -r kf ka ks; do
    [ -n "$kf" ] || continue
    k_resolve "$kf" "$ka"
    [ -n "$K_DIR" ] || continue
    k_count_md "$K_DIR"
    [ "$K_COUNT" -ge 2 ] || continue
    k_has_ids "$ks" && continue
    K_CAND="${K_CAND}${kf}	${K_DIR}	${K_COUNT}
"
  done <<EOF
$k_rows
EOF
fi

if [ -n "$K_CAND" ]; then
  k_first="$(basename "${P_FILE[0]}")"
  k_at="${P_AT[0]:-}"
  k_root=""
  k_walk="$(dirname "${P_FILE[0]}")"
  k_walk="$(cd "$k_walk" 2>/dev/null && pwd)"
  while [ -n "$k_walk" ]; do
    if [ -f "$k_walk/.claude/.ai-dlc-version" ]; then k_root="$k_walk"; break; fi
    k_walk="${k_walk%/*}"
  done
  k_stamp=""
  if [ -n "$k_root" ] && command -v git >/dev/null 2>&1; then
    # A git hook exports GIT_DIR/GIT_WORK_TREE, which would redirect `git -C` to the hook's own
    # repository -- the distribution, under the suite. Unset, as validate-scope-confirmation.sh does.
    k_stamp="$( ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
                  TZ=UTC0 git -C "$k_root" log --no-color --no-ext-diff -p \
                    --date=format-local:%Y-%m-%dT%H:%M:%SZ --format='C %cd' \
                    -- .claude/.ai-dlc-version 2>/dev/null ) | k_stamp_parse)"
  fi
  k_term="${LAST_FILE##*/}"
  case "$k_at" in
    [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) k_atok=1 ;;
    *) k_atok=0 ;;
  esac
  if [ -z "$k_stamp" ]; then
    echo "PENDING (K -- SHARD): the terminal pass ${k_term} reviews a multi-file artifact and carries no shard_tool_use_ids:,"
    echo "      and no commit${k_root:+ in $k_root} stamps .claude/.ai-dlc-version at ${K_RELEASE} or later -- not owed yet."
  elif [ "$k_atok" -eq 0 ]; then
    echo "PENDING (K -- SHARD): the terminal pass ${k_term} reviews a multi-file artifact and carries no shard_tool_use_ids:,"
    echo "      and the series' first pass ${k_first} has no ISO 8601 UTC invoked_at ('${k_at}') to date against ${k_stamp}."
  elif [[ "$k_at" < "$k_stamp" ]]; then
    echo "PENDING (K -- SHARD): the terminal pass ${k_term} reviews a multi-file artifact and carries no shard_tool_use_ids:,"
    echo "      and the series opened (${k_first}, ${k_at}) before ${K_RELEASE} was stamped (${k_stamp}). Legacy series."
  else
    while IFS="$(printf '\t')" read -r kf kdir kn; do
      [ -n "$kf" ] || continue
      err "K -- SHARD" "$(basename "$kf") reviews $kdir, a directory of $kn story files, and its
      provenance block carries no 'shard_tool_use_ids:'. The series opened (${k_at}) after
      ${K_RELEASE} was stamped (${k_stamp}), so Rule 28's files axis binds it: one adversary per
      file plus one cross-file adversary, joined by scripts/ai-dlc/merge-adversarial-shards.sh,
      which writes this pass file and that line. A whole-subject pass over ${kn} files is the
      dispatch the split exists to replace. Re-run the pass sharded and write it as the NEXT
      pass number -- the merge refuses to overwrite a differing pass file. This arm reads only
      the series' terminal pass, so a sharded merged pass after this one clears it; the earlier
      whole-subject pass stays on disk and is superseded, not re-read."
    done <<EOF
$K_CAND
EOF
  fi
fi

# =============================================================================
# K2. SECTIONS -- a pass over ONE shardable document is the merge of a sectioned review.
# =============================================================================
# GATE ONLY, like K: --cycle-state has exited above, and this arm reads git.
#
# Rule 28 ("Split dispatch", sections axis): a single document that
# `partition-document.sh --map` partitions is reviewed by one adversary per part plus one
# cross-section adversary, and `merge-adversarial-shards.sh --document` joins them into the
# ONE pass file this series reads, writing `shard_tool_use_ids:` into its block. A pass over
# such a document WITHOUT that line was written by one whole-subject reviewer. A document the
# map calls SERIAL is Rule 28's exception 4 -- one adversary is the dispatch, and this arm
# passes it.
#
#   subject    the TERMINAL pass only, `$LAST_FILE`, for arm K's reason: the remedy below is
#              a NEXT pass, and an arm reading every pass could never be cleared by it.
#   candidate  in this order, each gate cheaper than the next --
#              (1) `artifact:` (first token) resolves, walking up from the pass file's
#                  directory, to a regular FILE (`k2_resolve_file`, the file-resolving sibling
#                  of `k_resolve`; a directory is arm K's subject, not this one's);
#              (2) `shard_tool_use_ids:` carries no `<key>=toolu_...` token (`k_has_ids`);
#              (3) `partition-document.sh` sits beside this script -- the same resolution as
#                  STEER_SCRIPT, which holds in the distribution layout (`core/scripts/`) and
#                  the consumer layout (`scripts/ai-dlc/`) alike;
#              (4) the file's bytes on disk ARE the bytes the pass notarized: its sha256 equals
#                  the pass's `artifact_sha`. The map is a property of the CURRENT bytes, and a
#                  repaired document may partition differently from the one reviewed;
#              (5) `--map` exits 0, asked of the partitioner IN FORCE at the terminal pass
#                  (`k2_pd_in_force`, below), or of today's copy with a FALLBACK line printed.
#                  Exit 3 (`SERIAL:`) is exception 4 and passes, silently.
#   FAIL       the series' FIRST pass is at or after the first commit stamping
#              `.claude/.ai-dlc-version` at K2_RELEASE or later (`k_stamp_parse`).
#   PENDING    printed, never counted: the program is absent, it answered with neither 0 nor
#              3, the pass carries no single sha256 or the disk sha moved, no such stamp, no
#              git work tree, a first pass opened before the stamp, or a first `invoked_at`
#              that is not ISO 8601 UTC.
#
# THE PROGRAM IS A SIBLING, AND ITS ABSENCE IS NEVER A FAILURE. A consumer carries whatever it
# last installed; a validator that arrived without its partitioner, or a hand-copied one,
# would otherwise fail every single-document series for a reason that is about the install
# and not about the review. A program that answers with anything but 0 or 3 is PENDING for
# the same reason -- one odd document must not wedge a gate on an exit 2 about a sibling.
# The map interface is self-probed before its first real use (a two-part document exits 0, a
# one-part document exits 3); a program failing that probe is PENDING, named, for the run.
#
# FALSE-POSITIVE SET, and how it reached zero. The first cut keyed on "a file artifact with no
# shard line" and would have named every whole-document pass the reference consumer ever ran
# -- every one of them legitimate, because no release before this one offered a sectioned
# review. Three narrowings bring it to zero, each measured on that consumer as pulled:
# the MAP (a SERIAL document is a correct whole-subject review, never a finding); the SHA
# gate (a document repaired after its terminal pass is judged by bytes nobody reviewed, so the
# arm abstains rather than guess what the reviewer saw); and the STAMP keyed on the series'
# FIRST pass, as arm K does -- no commit there stamps K2_RELEASE, so every surviving candidate
# is PENDING and none fails. `K_RELEASE` is rebound for the one `k_stamp_parse` call rather
# than the parser being copied.
#
# THE MAP IS ASKED OF THE PARTITIONER IN FORCE AT THE PASS, NOT OF TODAY'S. A consumer's
# self-update replaces `partition-document.sh`, and a document the installed copy called SERIAL
# when the lead dispatched one adversary can partition under the copy installed since -- so a
# today's-map read convicts a dispatch that obeyed the program it ran under. Measured on the
# reference consumer: its `docs/architecture.md` at the bytes one series reviewed is SERIAL
# (rc 3) under the copy installed when that series ran and an 8-part map (rc 0) under the copy
# one self-update later. The rule, and why each choice is the deterministic one:
#   time    the TERMINAL pass's `invoked_at` -- the dispatch this arm judges. The stamp gate
#           below keys on the FIRST pass instead, and the two are different questions: whether
#           the rule was owed for this series at all, against which program this dispatch was
#           made. Do not "align" them.
#   commit  the newest commit on HEAD's FIRST-PARENT chain whose committer date is at or before
#           that time (`rev-list -1 --first-parent --before=`, inclusive, `Z` parsed as UTC).
#           Committer date is when a change landed; first-parent is what the branch carried.
#           That key is WRONG after a merge: a sprint branch that self-updated, dispatched, and
#           was then squash- or true-merged has its update dated at the merge on main's
#           first-parent chain, after the pass, so the time key reads the OLDER copy -- and an
#           older copy calling the document SERIAL would acquit. So the commit that first ADDED
#           the terminal pass file (`log --diff-filter=A`, full history) is resolved too, and its
#           copy compared: when they differ, the arm prints `PENDING (K2 -- SECTIONS): in-force
#           partitioner ambiguous (<time> vs <added>)` and judges nothing. An untracked pass file
#           has no added commit and keeps the time key alone.
#   copy    the blob at THIS validator's own partitioner path relative to the root, read as
#           `<commit>:./<rel>` with `git -C <root>` (so a root below the git toplevel resolves),
#           both sides compared under `pwd -P`. Run from a staged file under $AC_T, so it holds
#           in either layout; it needs no sibling. A copy that fails the map probe is PENDING.
#   NOT     the spawn ledger's `shard` field. It is parsed from the lead's own prompt and folds
#           to `none (N)`, and it joins a pass by tool_use_id for a small minority of passes: an
#           input the reviewed party writes about itself is not evidence of the program in force.
# FALLBACK, MARKED. No root, no git, a terminal `invoked_at` that is not ISO 8601 UTC, this
# validator not under the root (the distribution layout), no commit at or before the time
# (empty or shallow history), or the path not tracked at that commit: the map is asked of
# today's copy and the run prints `FALLBACK (K2 partitioner): <reason>` beside the verdict --
# including a SILENT one -- so a verdict read off the wrong program is never indistinguishable
# from one read off the right program.
K2_RELEASE="0.665.0"
K2_PD="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/partition-document.sh"
K2_PD_AMBIG=""

k2_pd_in_force() {  # $1 root ("" = none)  $2 terminal invoked_at  $3 terminal pass file
                    # -> K2_RUN, K2_PD_FROM, K2_PD_FALLBACK, K2_PD_AMBIG
  K2_RUN="$K2_PD"; K2_PD_FROM="the CURRENT ${K2_PD}"; K2_PD_FALLBACK=""; K2_PD_AMBIG=""
  K2_PD_COMMIT=""; K2_PD_RELDIR=""   # read by arm K3, which pins its sibling at the same commit
  local pdp rootp rel c
  if [ -z "$1" ]; then
    K2_PD_FALLBACK="no directory above the series carries .claude/.ai-dlc-version, so no install history can be read"; return 0
  fi
  if ! command -v git >/dev/null 2>&1; then K2_PD_FALLBACK="git is not on PATH"; return 0; fi
  case "$2" in
    [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) ;;
    *) K2_PD_FALLBACK="the terminal pass has no ISO 8601 UTC invoked_at ('$2') to date the install against"; return 0 ;;
  esac
  pdp="$(cd "$(dirname "$K2_PD")" 2>/dev/null && pwd -P)"
  rootp="$(cd "$1" 2>/dev/null && pwd -P)"
  if [ -z "$pdp" ] || [ -z "$rootp" ]; then K2_PD_FALLBACK="the root or this validator's directory does not resolve"; return 0; fi
  if [ "$pdp" = "$rootp" ]; then rel="partition-document.sh"
  else
    case "$pdp" in
      "$rootp"/*) rel="${pdp#"$rootp"/}/partition-document.sh" ;;
      *) K2_PD_FALLBACK="this validator is not installed under $1 (the distribution layout), so no copy of its partitioner is tracked there"; return 0 ;;
    esac
  fi
  c="$( ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
          git -C "$1" rev-list -1 --first-parent --before="$2" HEAD 2>/dev/null ) )"
  if [ -z "$c" ]; then
    K2_PD_FALLBACK="no commit in $1 at or before $2 (no work tree, an empty history, or a shallow one)"; return 0
  fi
  if ! ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
         git -C "$1" cat-file blob "${c}:./${rel}" 2>/dev/null ) > "$AC_T/k2-pd-in-force.sh"; then
    K2_PD_FALLBACK="${rel} is not tracked at ${c:0:12}, the commit in force at $2"; return 0
  fi
  K2_RUN="$AC_T/k2-pd-in-force.sh"
  K2_PD_FROM="the copy of ${rel} in force at ${c:0:12}"
  K2_PD_COMMIT="$c"; K2_PD_RELDIR="${rel%partition-document.sh}"
  # THE ADDED-COMMIT CROSS-CHECK. The commit that first ADDED the terminal pass file on HEAD's
  # history carries the branch the pass was written on: the sprint commit through a true merge,
  # the squash commit through a squash. Its partitioner differing from the time-resolved one
  # means a merge re-dated the install, and the time key cannot say which copy ran.
  local passp passrel a
  passp="$(cd "$(dirname "$3")" 2>/dev/null && pwd -P)/$(basename "$3")"
  case "$passp" in "$rootp"/*) passrel="${passp#"$rootp"/}" ;; *) return 0 ;; esac
  a="$( ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
          git -C "$1" log --diff-filter=A --format=%H HEAD -- "./${passrel}" 2>/dev/null ) | tail -1)"
  [ -n "$a" ] || return 0
  if ! ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
         git -C "$1" cat-file blob "${a}:./${rel}" 2>/dev/null ) > "$AC_T/k2-pd-at-add.sh"; then
    : > "$AC_T/k2-pd-at-add.sh"
  fi
  cmp -s "$AC_T/k2-pd-in-force.sh" "$AC_T/k2-pd-at-add.sh" || K2_PD_AMBIG="${c:0:12} vs ${a:0:12}"
}

# THE STAMP HISTORY, READ ONCE PER ROOT. K2 and J2 both date a series against the first commit
# stamping `.claude/.ai-dlc-version`; each parses the same `git log -p` text with its own release
# bound to K_RELEASE. Staged to a file so the second arm pays no second `git` fork. Sets STAMP_LOG
# (an empty file when there is no git or no history). A git hook exports GIT_DIR/GIT_WORK_TREE,
# which would redirect `git -C` to the hook's own repository -- unset, as arm K does.
#
# STAMP_WHY names why the history CANNOT be trusted to hold the first stamp, and is empty when it
# can: `no git -- git is not on PATH` (K2's sentence), `no git -- <root> is not inside a git work
# tree` (a copied tree), `shallow clone -- ...` (the graft hides every commit before it, and the
# graft commit reads as ADDING the stamp, so the first stamp it yields is too late). Arm L reads it;
# the other arms do not yet, so their verdicts are unchanged by it. One fork, cached with the log.
STAMP_ROOT=""
STAMP_LOG="$AC_T/stamp-log"
STAMP_WHY=""
stamp_log() {  # $1 root
  [ "$1" = "$STAMP_ROOT" ] && [ -f "$STAMP_LOG" ] && return 0
  STAMP_ROOT="$1"; STAMP_WHY=""
  : > "$STAMP_LOG" || { echo "validate-adversarial-convergence.sh: the stamp history could not stage; no verdict" >&2; exit 2; }
  command -v git >/dev/null 2>&1 || { STAMP_WHY="no git -- git is not on PATH"; return 0; }
  local sw
  sw="$( ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
           git -C "$1" rev-parse --is-inside-work-tree --is-shallow-repository 2>/dev/null ) )" \
    || { STAMP_WHY="no git -- $1 is not inside a git work tree, so no install history can be read"; return 0; }
  case "$sw" in
    *true*true*) STAMP_WHY="shallow clone -- $1 is a shallow repository, so the commits before its graft, and any stamp among them, are not in the history" ;;
    true*) ;;
    *) STAMP_WHY="no git -- $1 is not inside a git work tree, so no install history can be read"; return 0 ;;
  esac
  ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
    TZ=UTC0 git -C "$1" log --no-color --no-ext-diff -p \
      --date=format-local:%Y-%m-%dT%H:%M:%SZ --format='C %cd' \
      -- .claude/.ai-dlc-version 2>/dev/null ) > "$STAMP_LOG"
  return 0
}

# THE EXEMPTION'S PASS 1 (BL-1208). A coe pass 2 or later written as the single final adversary is accepted only when the
# series' pass 1 was sectioned (`shard_tool_use_ids:` present) or was SERIAL on its own bytes (Rule 28 exception 4: the map
# run on pass 1's notarized document answers 3). K2 reads only the terminal pass, so nothing else judges pass 1.
# $1 the pass-1 file -> K2_P1_STATE ok | unsharded | pending, K2_P1_WHY (the pending reason). No verdict on bytes that
# cannot be recovered: pending, never fail.
k2_p1_check() {
  local row a h s doc sv bytes w
  K2_P1_STATE=pending; K2_P1_WHY=""
  if [ ! -f "$1" ]; then K2_P1_WHY="its pass 1 (${1##*/}) is not on disk"; return 0; fi
  row="$(awk '
    /SKILL_INVOCATION_PROVENANCE v1/ { inb = 1; next }
    /SKILL_INVOCATION_PROVENANCE_END/ { inb = 0; next }
    inb && !ha && /^artifact:/ { ha = 1; a = $0; sub(/^artifact:[ \t]*/, "", a); sub(/[ \t].*$/, "", a) }
    inb && !hs && /^artifact_sha:/ { hs = 1; h = $0; sub(/^artifact_sha:[ \t]*/, "", h); sub(/[ \t].*$/, "", h) }
    inb && !hi && /^shard_tool_use_ids:/ { hi = 1; s = $0; sub(/^shard_tool_use_ids:/, "", s) }
    END { print a "\t" h "\t" s }' "$1")" || { K2_P1_WHY="its pass 1 could not be read"; return 0; }
  IFS="$(printf '\t')" read -r a h s <<EOF
$row
EOF
  if k_has_ids "$s"; then K2_P1_STATE=ok; return 0; fi
  sv="$K2_FILE"; k2_resolve_file "$1" "$a"; doc="$K2_FILE"; K2_FILE="$sv"
  if [ -z "$doc" ]; then K2_P1_WHY="its pass 1 artifact ('${a}') does not resolve to a file"; return 0; fi
  h="$(printf '%s' "$h" | tr 'A-F' 'a-f')"
  case "$h" in *[!0-9a-f]*) h="" ;; esac
  if [ "${#h}" -ne 64 ]; then K2_P1_WHY="its pass 1 artifact_sha is not one sha256"; return 0; fi
  bytes="$doc"
  if [ "$(k2_sha "$doc")" != "$h" ]; then
    j2t_recover "$doc" "$h" "$AC_T/k2-p1-bytes.md"
    if [ -z "$J2T_BEFORE" ]; then K2_P1_WHY="the bytes pass 1 reviewed (${h}) are not on disk and not in history"; return 0; fi
    bytes="$J2T_BEFORE"
  fi
  w="$(dirname "${P_FILE[0]}")"; w="$(cd "$w" 2>/dev/null && pwd)"
  K2_P1_ROOT=""
  while [ -n "$w" ]; do
    if [ -f "$w/.claude/.ai-dlc-version" ]; then K2_P1_ROOT="$w"; break; fi
    w="${w%/*}"
  done
  k2_pd_in_force "$K2_P1_ROOT" "${P_AT[$((N - 1))]:-}" "$LAST_FILE"
  if [ ! -f "$K2_PD" ] || [ -n "$K2_PD_AMBIG" ]; then K2_P1_WHY="the partitioner in force cannot be asked about pass 1's bytes"; return 0; fi
  bash "$K2_RUN" --map "$bytes" >/dev/null 2>&1; w=$?
  case "$w" in
    3) K2_P1_STATE=ok ;;
    0) K2_P1_STATE=unsharded ;;
    *) K2_P1_WHY="${K2_PD_FROM} --map on pass 1's bytes exited ${w}, neither a map (0) nor SERIAL (3)" ;;
  esac
  return 0
}

K2_CAND=""
if ac_on K2 && [ "$N" -gt 0 ]; then
  # ONE awk over the TERMINAL pass: `<artifact>\t<artifact_sha>\t<shard_tool_use_ids>`. The sha is
  # read here rather than from P_SHA, whose hex filter would fold a files-mode `stem=sha` list
  # into one run of hex -- a merged pass never reaches the sha step, but this arm owns its read.
  k2_row="$(awk '
    /SKILL_INVOCATION_PROVENANCE v1/ { inb = 1; next }
    /SKILL_INVOCATION_PROVENANCE_END/ { inb = 0; next }
    inb && !ha && /^artifact:/ { ha = 1; a = $0; sub(/^artifact:[ \t]*/, "", a); sub(/[ \t].*$/, "", a) }
    inb && !hs && /^artifact_sha:/ { hs = 1; h = $0; sub(/^artifact_sha:[ \t]*/, "", h); sub(/[ \t].*$/, "", h) }
    inb && !hi && /^shard_tool_use_ids:/ { hi = 1; s = $0; sub(/^shard_tool_use_ids:/, "", s) }
    END { print a "\t" h "\t" s }' "$LAST_FILE")" || {
    echo "validate-adversarial-convergence.sh: arm K2 could not read the terminal pass; no verdict" >&2
    exit 2
  }
  IFS="$(printf '\t')" read -r k2a k2h k2s <<EOF
$k2_row
EOF
  k2_term="${LAST_FILE##*/}"
  k2_resolve_file "$LAST_FILE" "$k2a"
  # A pass naming the requirements SUBJECT MANIFEST reviews four files, not one document: it is
  # arm K3's subject, and a one-part subject's single adversary is K3's exception 4, not K2's.
  [ "${K2_FILE##*/}" = "requirements-subject.md" ] && K2_FILE=""
  # THE CARRY-OVER EVALUATION'S PASS 2 AND LATER ARE ONE FINAL ADVERSARY (BL-1208; steps/carry-over-evaluation.md,
  # "Pass 2 is ONE final adversary pass, no shards"), so a terminal `coe-adversarial-p<M>.md` with M >= 2 owes no
  # shard ids. Pass 1 stays sectioned; any other series stays K2's.
  k2_coe=0
  case "$k2_term" in
    coe-adversarial-p[0-9]*.md)
      k2_pn="${k2_term#coe-adversarial-p}"; k2_pn="${k2_pn%.md}"
      case "$k2_pn" in *[!0-9]*) ;; *) [ "$((10#$k2_pn))" -ge 2 ] && k2_coe=1 ;; esac ;;
  esac
  K2_P1_STATE=""
  [ "$k2_coe" -eq 1 ] && ! k_has_ids "$k2s" && k2_p1_check "${LAST_FILE%/*}/coe-adversarial-p1.md"
  if [ "$K2_P1_STATE" = ok ]; then
    echo "NOTE (K2 -- SECTIONS): ${k2_term} is a carry-over-evaluation pass 2 or later, written as the single final adversary the step prescribes; it owes no shard_tool_use_ids:."
  elif [ "$K2_P1_STATE" = pending ]; then
    echo "PENDING (K2 -- SECTIONS): ${k2_term} is a carry-over-evaluation pass 2 or later written as the single final adversary, and whether the series' pass 1"
    echo "      was sectioned cannot be told: ${K2_P1_WHY} -- not judged."
  elif [ "$K2_P1_STATE" = unsharded ]; then
    err "K2 -- SECTIONS" "${k2_term} is a carry-over-evaluation pass 2 or later written as the single final adversary, but the series' pass 1
      (coe-adversarial-p1.md) carries no 'shard_tool_use_ids:' and the document it reviewed partitions under partition-document.sh --map.
      The single-adversary exemption holds only when pass 1 was sectioned or its own document mapped SERIAL (Rule 28 exception 4).
      Re-run pass 1 sectioned (scripts/ai-dlc/merge-adversarial-shards.sh --document) and write the next pass number."
  elif [ -n "$K2_FILE" ] && ! k_has_ids "$k2s"; then
    if [ ! -f "$K2_PD" ]; then
      echo "PENDING (K2 -- SECTIONS): the terminal pass ${k2_term} reviews one document and carries no shard_tool_use_ids:,"
      echo "      and ${K2_PD} is not installed beside this validator -- whether it partitions cannot be asked."
    else
      k2_disk="$(k2_sha "$K2_FILE")"
      case "$k2h" in
        [0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F]*) k2hok=1 ;;
        *) k2hok=0 ;;
      esac
      k2h_lc="$(printf '%s' "$k2h" | tr 'A-F' 'a-f')"
      k2_bytes_ok=0
      if [ "$k2hok" -eq 0 ] || [ "${#k2h}" -ne 64 ]; then
        echo "PENDING (K2 -- SECTIONS): the terminal pass ${k2_term} reviews ${K2_FILE} and carries no shard_tool_use_ids:,"
        echo "      but its artifact_sha ('${k2h}') is not one sha256, so the bytes it reviewed cannot be named."
      elif [ "$k2h_lc" != "$k2_disk" ]; then
        echo "PENDING (K2 -- SECTIONS): the terminal pass ${k2_term} reviews ${K2_FILE} and carries no shard_tool_use_ids:,"
        echo "      but the document on disk (${k2_disk}) is not the bytes it notarized (${k2h_lc}) -- judged only on reviewed bytes."
      else
        # The root, walked up from the FIRST pass as the stamp gate below walks it, then the
        # partitioner in force at the TERMINAL pass (see the header above K2_RELEASE).
        k2_root=""
        k2_walk="$(dirname "${P_FILE[0]}")"
        k2_walk="$(cd "$k2_walk" 2>/dev/null && pwd)"
        while [ -n "$k2_walk" ]; do
          if [ -f "$k2_walk/.claude/.ai-dlc-version" ]; then k2_root="$k2_walk"; break; fi
          k2_walk="${k2_walk%/*}"
        done
        k2_pd_in_force "$k2_root" "${P_AT[$((N - 1))]:-}" "$LAST_FILE"
        if [ -n "$K2_PD_FALLBACK" ]; then
          echo "FALLBACK (K2 partitioner): ${k2_term} is judged by ${K2_PD_FROM}, not the copy in force at the pass --"
          echo "      ${K2_PD_FALLBACK}."
        fi
        k2_bytes_ok=1
      fi
      # Only reviewed bytes reach here; an ambiguous copy is PENDING before any map is asked.
      if [ "$k2_bytes_ok" -eq 1 ] && [ -n "$K2_PD_AMBIG" ]; then
        echo "PENDING (K2 -- SECTIONS): in-force partitioner ambiguous (${K2_PD_AMBIG}) -- the terminal pass ${k2_term} was"
        echo "      dated under one copy and committed under another (a merge re-dated the install); not judged."
      elif [ "$k2_bytes_ok" -eq 1 ]; then
        # The map interface, probed once, immediately before its first real use.
        printf '## a\nx\n## b\ny\n' > "$AC_T/k2-two.md" && printf '## a\nx\n' > "$AC_T/k2-one.md" || {
          echo "validate-adversarial-convergence.sh: arm K2 map probe could not stage; no verdict" >&2; exit 2; }
        bash "$K2_RUN" --map "$AC_T/k2-two.md" >/dev/null 2>&1; k2q2=$?
        bash "$K2_RUN" --map "$AC_T/k2-one.md" >/dev/null 2>&1; k2q1=$?
        if [ "$k2q2" -ne 0 ] || [ "$k2q1" -ne 3 ]; then
          echo "PENDING (K2 -- SECTIONS): ${K2_PD_FROM} failed its map probe (two-part document exited ${k2q2}, want 0;"
          echo "      one-part document exited ${k2q1}, want 3) -- its answer about ${K2_FILE} is not read."
        else
          k2_map="$(bash "$K2_RUN" --map "$K2_FILE" 2>&1)"; k2rc=$?
          if [ "$k2rc" -eq 0 ]; then
            k2_parts="$(printf '%s\n' "$k2_map" | grep -c .)" || k2_parts=0
            K2_CAND="${K2_FILE}	${k2_parts}"
          elif [ "$k2rc" -ne 3 ]; then
            echo "PENDING (K2 -- SECTIONS): ${K2_PD_FROM} --map ${K2_FILE} exited ${k2rc}, neither a map (0) nor SERIAL (3):"
            echo "      $(printf '%s\n' "$k2_map" | head -1)"
          fi
        fi
      fi
    fi
  fi
fi

if [ -n "$K2_CAND" ]; then
  k2_doc="${K2_CAND%	*}"; k2_parts="${K2_CAND##*	}"
  k2_first="$(basename "${P_FILE[0]}")"
  k2_at="${P_AT[0]:-}"
  # k2_root was walked above, before the partitioner in force was resolved.
  k2_stamp=""
  if [ -n "$k2_root" ]; then
    stamp_log "$k2_root"
    k2_stamp="$(K_RELEASE="$K2_RELEASE" k_stamp_parse < "$STAMP_LOG")"
  fi
  case "$k2_at" in
    [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) k2_atok=1 ;;
    *) k2_atok=0 ;;
  esac
  if [ -z "$k2_stamp" ]; then
    echo "PENDING (K2 -- SECTIONS): the terminal pass ${k2_term} reviews ${k2_doc}, which partitions into ${k2_parts} parts,"
    echo "      and no commit${k2_root:+ in $k2_root} stamps .claude/.ai-dlc-version at ${K2_RELEASE} or later -- not owed yet."
  elif [ "$k2_atok" -eq 0 ]; then
    echo "PENDING (K2 -- SECTIONS): the terminal pass ${k2_term} reviews ${k2_doc}, which partitions into ${k2_parts} parts,"
    echo "      and the series' first pass ${k2_first} has no ISO 8601 UTC invoked_at ('${k2_at}') to date against ${k2_stamp}."
  elif [[ "$k2_at" < "$k2_stamp" ]]; then
    echo "PENDING (K2 -- SECTIONS): the terminal pass ${k2_term} reviews ${k2_doc}, which partitions into ${k2_parts} parts,"
    echo "      and the series opened (${k2_first}, ${k2_at}) before ${K2_RELEASE} was stamped (${k2_stamp}). Legacy series."
  else
    err "K2 -- SECTIONS" "${k2_term} reviews ${k2_doc}, which partition-document.sh --map splits into
      ${k2_parts} parts (asked of ${K2_PD_FROM}), and its provenance block carries no 'shard_tool_use_ids:'. The series opened
      (${k2_at}) after ${K2_RELEASE} was stamped (${k2_stamp}), so Rule 28's sections axis binds it:
      one adversary per part plus one cross-section adversary, joined by
      scripts/ai-dlc/merge-adversarial-shards.sh --document, which writes this pass file and that
      line. Re-run the pass sectioned and write it as the NEXT pass number. This arm reads only
      the series' terminal pass, so a sectioned merged pass after this one clears it."
  fi
fi

# =============================================================================
# K3. SUBJECT -- the requirements series reviews the SUBJECT, sharded by its map.
# =============================================================================
# GATE ONLY, like K and K2: --cycle-state has exited above, and this arm reads git.
#
# The requirements step reviews four files as ONE subject (brief, the one SPEC, prd.md,
# s<N>/architecture-impact.md), mapped by `partition-subject.sh --map` over what changed since the
# base its manifest `s<N>/requirements-subject.md` records, and joined by
# `merge-adversarial-shards.sh --subject`. Measured on the reference consumer before this arm: its
# requirements series reviewed `prd.md` alone, sectioned by `--document`, so brief, SPEC and
# architecture-impact were never in a sharded pass and K2 passed it -- the series was "sharded"
# over a quarter of its subject.
#
#   subject    the TERMINAL pass, `$LAST_FILE`, for arm K's reason (the remedy is a NEXT pass).
#   candidate  its basename is `requirements-adversarial-p<M>.md` in an `s<N>/` directory. That
#              string test is the whole cost for every other series: the manifest
#              read, the git reads and the map all sit BEHIND it (as J2's sit behind its drift).
#              WIDENED at K3B_RELEASE: ANY `<stem>-adversarial-p<M>.md` in an `s<N>/` directory
#              that holds `requirements-subject.md`, whose terminal `artifact:` resolves to that
#              manifest or to a file it names, is judged as the requirements series. A lead that
#              named its series `prd-*` (a `--document prd.md` merge), or a one-part subject's
#              adversary that wrote its pass under another stem, no longer escapes the subject axis
#              by its NAME. The cost for every other series stays one `[ -f ]` on the pass's own
#              directory, fork-free; the artifact is resolved only behind it, and a series whose
#              artifact is not a manifest file drops out there. A widened candidate is stamp-gated
#              on K3B_RELEASE, not K3_RELEASE, so a series opened before the widening shipped reads
#              PENDING rather than being convicted retroactively.
#              WIDENED FALSE-POSITIVE SET, measured: the reference consumer as pulled holds no
#              subject manifest, so no series reaches the widened branch (0 invocations). On a
#              CONSTRUCTED population -- its latest sprint with a manifest seeded over its four
#              subject files -- the only widened-eligible series are the `--document`-shaped ones
#              this widening exists for; every other series names a file outside the manifest and
#              drops out at the artifact test. The narrowing that reached zero is the manifest's
#              own file set: the sprint's other series review their own artifacts, never a stem.
#   offence    (a) `artifact:` does not resolve to `s<N>/requirements-subject.md` -- a whole-PRD,
#                  a `--document prd.md` merge, any other file; or
#              (b) it does, and the SET of `shard_tool_use_ids:` keys is not the map's ordinal set
#                  plus `cross` -- IDENTITY, never a count: a merge under another base can carry
#                  the right number of shards over the wrong parts. A map that answers SERIAL (one
#                  part) owes NO shard line, and a pass carrying one is the same offence.
#   PENDING    printed, never counted, and judged on nothing:
#              - the notarized bytes are not the disk bytes -- for the manifest, EVERY stem's disk
#                sha must equal its `<stem>=<sha>` token; for any other file, its one sha256.
#                This gate does NOT exclude the cumulative stems (`prd.md`, the brief) the way
#                J2 does, on purpose: `partition-subject.sh --map` maps the WORKING TREE against
#                the manifest's base, so after a legitimate mid-sprint `prd.md` rewrite (the
#                architecture step's Rule 25(a) consolidation) the map is over bytes the dispatch
#                never saw, and judging the shard key set against it would convict a dispatch that
#                obeyed the map in force -- K2's measured case. Such a series reads PENDING here;
#                a drift of a sprint-scoped stem after MET is J2's to judge, per stem;
#              - the manifest is absent or names no base;
#              - the partitioner in force at the terminal pass cannot be pinned the way K2 pins
#                it (`k2_pd_in_force`, the same commit for both siblings), or the pinned
#                `partition-document.sh` has no `--scope-ref` (a copy that predates the scope
#                cannot map a subject), or `partition-subject.sh` is not tracked at that commit;
#                or the map answers neither 0 nor 3;
#              - the stamp gate: the series' FIRST pass precedes the first commit stamping
#                `.claude/.ai-dlc-version` at K3_RELEASE or later, or no such commit exists, or
#                the first `invoked_at` is not ISO 8601 UTC. `stamp_log` is read once per root.
#   FALLBACK   no root, no git, or this validator outside the root (the distribution layout):
#              today's two siblings are asked and a `FALLBACK (K3 partitioner)` line says so.
#
# FALSE-POSITIVE SET, and how it reached zero: on the reference consumer as pulled every
# requirements series predates the stamp, so every candidate is PENDING. The narrowings are the
# stamp keyed on the FIRST pass (a series finishes under the rules it opened under), the bytes gate
# (a subject repaired after its terminal pass is judged by nothing), and the pin (a map read off a
# later partitioner convicts a dispatch that obeyed the one it ran under -- K2's measured case).
#
# THE CROSS KEYS (K3C_RELEASE). The cross half of the want-set is the PINNED partitioner's
# `partition-document.sh --cross-groups <K>` (K = the map's part count): `cross` when it prints one
# group, `cross-1 .. cross-<G>` otherwise -- the shard set `merge-adversarial-shards.sh` requires.
# A pinned copy with no `--cross-groups` predates the cross groups, so its want-set is {cross}: a
# dispatch obeyed the program in force. A pass carrying the OLD shape (ordinals plus one `cross`)
# where the pinned copy prints several groups is dated against K3C_RELEASE, not K3_RELEASE, so a
# series opened before the cross groups shipped reads PENDING rather than being convicted.
# THE LONE CROSS (K3D_RELEASE). From K3D_RELEASE the dispatch owes ONE cross adversary (BL-811), and
# merge-adversarial-shards.sh merges a lone `cross` at any K. A pass whose key set is the ordinals
# plus one `cross` is therefore ACQUITTED when its series opened at or after K3D_RELEASE's stamp
# (k3_opened_after); before that stamp it keeps the K3C_RELEASE verdict unchanged. The grouped set
# stays accepted at every date. K3D_RELEASE is written as a placeholder on the branch and stamped
# with the release version at cut; k3_release_guard refuses the placeholder, exit 2.
K3_RELEASE="0.735.0"
K3B_RELEASE="0.738.0"
K3C_RELEASE="0.744.0"
K3D_RELEASE="0.952.0"
k3_keys() {  # $1 a shard_tool_use_ids value -> its key set, numeric keys de-padded, sorted, one per line
  printf '%s\n' $1 | awk -F= -v re="^(${DISPATCH_ID_PREFIXES// /|})." 'NF >= 2 && $2 ~ re { k = $1; if (k ~ /^[0-9]+$/) k = k + 0; print k }' | LC_ALL=C sort -u
}
k3_want() {  # $1 a map file (rc 0), $2 the cross keys (space-separated) -> the ordinal set plus them, de-padded, sorted
  { awk -F'\t' '$1 ~ /^[0-9]+$/ { print $1 + 0 }' "$1"; printf '%s\n' $2; } | LC_ALL=C sort -u
}
k3_xkeys() {  # $1 a --cross-groups output -> `cross` for one row, `cross-1 .. cross-<G>` otherwise
  awk -F'\t' '$1 ~ /^[0-9]+$/ { n++ } END { if (n == 1) print "cross"; else for (i = 1; i <= n; i++) printf "%scross-%d", (i > 1 ? " " : ""), i; print "" }' "$1"
}
# $1 the sprint dir (physical), $2 a resolved physical file -> 0 when $2 is that sprint's subject
# manifest or a file the manifest names (rooted as K3 roots it, at the first `file:` row's dir).
k3_names() {
  local mf="$1/requirements-subject.md" first w root="" k st rel
  [ -n "$2" ] && [ -f "$mf" ] || return 1
  [ "$2" = "$mf" ] && return 0
  first="$(awk '/^file: / { print $3; exit }' "$mf")"; w="$1"
  while [ -n "$w" ] && [ "$w" != "/" ]; do
    if [ -n "$first" ] && [ -f "$w/$first" ]; then root="$w"; break; fi
    w="${w%/*}"
  done
  [ -n "$root" ] || return 1
  while read -r k st rel; do
    [ "$k" = "file:" ] && [ -n "$rel" ] || continue
    [ "$2" = "$root/$rel" ] && return 0
  done < "$mf"
  return 1
}
k3_rel="$K3_RELEASE"; k3_wide=0
case "$LAST_FILE" in */*) k3_pd="${LAST_FILE%/*}" ;; *) k3_pd=. ;; esac
case "${LAST_FILE##*/}" in
  requirements-adversarial-p[0-9]*.md)
    k3_dir="$(cd "$(dirname "$LAST_FILE")" 2>/dev/null && pwd -P)"
    case "${k3_dir##*/}" in s[0-9]*) k3_go=1 ;; *) k3_go=0 ;; esac ;;
  *-adversarial-p[0-9]*.md)
    # THE WIDENED CANDIDATE (K3B_RELEASE). One fork-free `[ -f ]` is the whole cost for a series
    # whose directory holds no subject manifest; everything below it is paid only beside one.
    k3_go=0
    if [ -f "$k3_pd/requirements-subject.md" ]; then
      k3_dir="$(cd "$k3_pd" 2>/dev/null && pwd -P)"
      case "${k3_dir##*/}" in s[0-9]*) k3_go=1; k3_wide=1; k3_rel="$K3B_RELEASE" ;; esac
    fi ;;
  *) k3_go=0 ;;
esac
ac_on K3 || k3_go=0
if [ "$N" -gt 0 ] && [ "$k3_go" -eq 1 ] && [ "$k3_wide" -eq 1 ]; then
  # A widened candidate is judged only when its terminal artifact is the manifest or a file the
  # manifest names; any other series in the sprint reviews its own artifact and drops out here.
  k3_wart="$(block_field "$LAST_FILE" 'artifact')"; k3_wart="${k3_wart%%[[:space:]]*}"
  k2_resolve_file "$LAST_FILE" "$k3_wart"; k3_wf="$K2_FILE"
  [ -z "$k3_wf" ] || k3_wf="$(cd "$(dirname "$k3_wf")" 2>/dev/null && pwd -P)/${k3_wf##*/}"
  k3_names "$k3_dir" "$k3_wf" || k3_go=0
fi
if [ "$N" -gt 0 ] && [ "$k3_go" -eq 1 ]; then
  # The stamp this candidate is dated against: K3_RELEASE for a `requirements-` series, K3B_RELEASE
  # for a widened one, K3C_RELEASE for a pass in the pre-groups cross shape (rebound below, and
  # checked again there).
  k3_release_guard() {
    # The bound release must be a release: a placeholder such as `0.0.0-CUT` reads as 0.0.0 to the
    # stamp parser, so every stamped series would be dated against it and convicted. Refused here,
    # where the value is bound, so only a pass that actually reaches it loses its verdict.
    if ! [[ "$k3_rel" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
      echo "validate-adversarial-convergence.sh: arm K3 is bound to release '${k3_rel}', which is not <major>.<minor>.<patch>; this validator shipped unstamped. No verdict." >&2
      exit 2
    fi
  }
  k3_release_guard
  # k3_opened_after -> 0 when the series' first pass is an ISO 8601 UTC invoked_at at or after the
  # stamp of the release bound in k3_rel, in the consumer root above that pass; 1 otherwise (no root,
  # no stamp, no ISO date, or earlier). The same reads the finding's dating below makes.
  k3_opened_after() {
    local at="${P_AT[0]:-}" sw sroot="" st=""
    sw="$(cd "$(dirname "${P_FILE[0]}")" 2>/dev/null && pwd)"
    while [ -n "$sw" ]; do
      if [ -f "$sw/.claude/.ai-dlc-version" ]; then sroot="$sw"; break; fi
      sw="${sw%/*}"
    done
    [ -n "$sroot" ] || return 1
    stamp_log "$sroot"
    st="$(K_RELEASE="$k3_rel" k_stamp_parse < "$STAMP_LOG")"
    [ -n "$st" ] || return 1
    case "$at" in
      [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) ;;
      *) return 1 ;;
    esac
    ! [[ "$at" < "$st" ]]
  }

  k3_term="${LAST_FILE##*/}"
  k3_mf="$k3_dir/requirements-subject.md"
  k3_art="$(block_field "$LAST_FILE" 'artifact')"; k3_art="${k3_art%%[[:space:]]*}"
  # Lowercase the VALUES only: a stem name (`SPEC`) carries letters in A-F too.
  k3_sha="$(block_field "$LAST_FILE" 'artifact_sha' | awk -v sep="$PAIR_SEP" '{ for (i = 1; i <= NF; i++) { n = match($i, sep)
    if (n) $i = substr($i, 1, n) tolower(substr($i, n + 1)); else $i = tolower($i) } print }')"
  k3_ids="$(block_field "$LAST_FILE" 'shard_tool_use_ids')"
  k2_resolve_file "$LAST_FILE" "$k3_art"; k3_file="$K2_FILE"
  [ -z "$k3_file" ] || k3_file="$(cd "$(dirname "$k3_file")" 2>/dev/null && pwd -P)/${k3_file##*/}"
  k3_why=""; k3_pending=""
  if [ "$k3_file" != "$k3_mf" ]; then
    # (a) not the subject. Judged only on the bytes it reviewed.
    if [ -z "$k3_file" ]; then
      k3_pending="its artifact '${k3_art}' resolves to no file, so the bytes it reviewed cannot be named"
    elif [ "${#k3_sha}" -ne 64 ] || [ "$(k2_sha "$k3_file")" != "$k3_sha" ]; then
      k3_pending="it reviews ${k3_file}, whose disk bytes are not the one sha256 it notarized ('${k3_sha}')"
    else
      k3_why="it reviews ${k3_file}, not the requirements subject (its 'artifact:' must be ${k3_mf})"
    fi
  elif [ ! -f "$k3_mf" ]; then
    k3_pending="the subject manifest ${k3_mf} is gone"
  else
    # (b) the subject: every stem's disk bytes, then the map in force.
    k3_root=""; k3_first_rel="$(awk '/^file: / { print $3; exit }' "$k3_mf")"
    k3_w="$k3_dir"
    while [ -n "$k3_w" ] && [ "$k3_w" != "/" ]; do
      if [ -n "$k3_first_rel" ] && [ -f "$k3_w/$k3_first_rel" ]; then k3_root="$k3_w"; break; fi
      k3_w="${k3_w%/*}"
    done
    k3_nstem=0; k3_moved=""
    if [ -n "$k3_root" ]; then
      while read -r k3_k k3_st k3_rel; do
        [ "$k3_k" = "file:" ] || continue
        k3_nstem=$((k3_nstem + 1))
        k3_n="$(printf '%s\n' $k3_sha | awk -F "$PAIR_SEP" -v s="$k3_st" '$1 == s { print $2; exit }')"
        [ -f "$k3_root/$k3_rel" ] && [ -n "$k3_n" ] && [ "$(k2_sha "$k3_root/$k3_rel")" = "$k3_n" ] || k3_moved="$k3_moved $k3_st"
      done < "$k3_mf"
    fi
    if [ -z "$k3_root" ] || { [ "$k3_nstem" -ne 2 ] && [ "$k3_nstem" -ne 4 ]; }; then
      k3_pending="the subject manifest ${k3_mf} does not name two or four files under one root"
    elif [ -n "$k3_moved" ]; then
      k3_pending="the disk bytes of${k3_moved} are not the bytes it notarized -- judged only on reviewed bytes"
    else
      # The partitioner in force at the terminal pass: K2's pin, both siblings at one commit.
      k3_vroot=""; k3_vw="$k3_dir"
      while [ -n "$k3_vw" ]; do
        if [ -f "$k3_vw/.claude/.ai-dlc-version" ]; then k3_vroot="$k3_vw"; break; fi
        k3_vw="${k3_vw%/*}"
      done
      k2_pd_in_force "$k3_vroot" "${P_AT[$((N - 1))]:-}" "$LAST_FILE"
      mkdir -p "$AC_T/k3" || { echo "validate-adversarial-convergence.sh: arm K3 could not stage; no verdict" >&2; exit 2; }
      k3_ps_from=""
      if [ -n "$K2_PD_FALLBACK" ]; then
        cp "$(dirname "$K2_PD")/partition-subject.sh" "$AC_T/k3/partition-subject.sh" 2>/dev/null \
          && cp "$K2_PD" "$AC_T/k3/partition-document.sh" 2>/dev/null && k3_ps_from="the CURRENT partition-subject.sh"
        [ -n "$k3_ps_from" ] || k3_pending="partition-subject.sh or partition-document.sh is not installed beside this validator"
        [ -n "$k3_ps_from" ] && echo "FALLBACK (K3 partitioner): ${k3_term} is judged by ${k3_ps_from} -- ${K2_PD_FALLBACK}."
      elif [ -n "$K2_PD_AMBIG" ]; then
        k3_pending="the in-force partitioner is ambiguous (${K2_PD_AMBIG}); a merge re-dated the install"
      elif ! ( unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR
               git -C "$k3_vroot" cat-file blob "${K2_PD_COMMIT}:./${K2_PD_RELDIR}partition-subject.sh" 2>/dev/null ) > "$AC_T/k3/partition-subject.sh"; then
        k3_pending="partition-subject.sh is not tracked at ${K2_PD_COMMIT:0:12}, the commit in force at the terminal pass"
      else
        cp "$K2_RUN" "$AC_T/k3/partition-document.sh" && k3_ps_from="the copy in force at ${K2_PD_COMMIT:0:12}"
      fi
      if [ -z "$k3_pending" ] && ! grep -q -- '--scope-ref' "$AC_T/k3/partition-document.sh"; then
        k3_pending="the partition-document.sh ${k3_ps_from} has no --scope-ref, so it cannot map a subject"
      fi
      if [ -z "$k3_pending" ]; then
        k3_sprint="${k3_dir##*/}"; k3_sprint="${k3_sprint#s}"
        bash "$AC_T/k3/partition-subject.sh" --map "$k3_sprint" --manifest "$k3_mf" > "$AC_T/k3-real" 2> "$AC_T/k3-err"; k3rc=$?
        k3_have="$(k3_keys "$k3_ids" | tr '\n' ' ')"
        if [ "$k3rc" -eq 3 ]; then
          [ -z "$k3_have" ] || k3_why="the subject maps to ONE part ($(head -1 "$AC_T/k3-real")), which one adversary reviews, yet the pass carries shard_tool_use_ids '${k3_ids# }'"
        elif [ "$k3rc" -eq 0 ]; then
          # The cross keys, from the SAME pinned partitioner (see THE CROSS KEYS above).
          k3_k="$(grep -c . "$AC_T/k3-real")" || k3_k=0
          k3_xk="cross"
          if grep -q -- '--cross-groups' "$AC_T/k3/partition-document.sh"; then
            if bash "$AC_T/k3/partition-document.sh" --cross-groups "$k3_k" > "$AC_T/k3-groups" 2>/dev/null; then
              k3_xk="$(k3_xkeys "$AC_T/k3-groups")"
            else
              k3_pending="the partition-document.sh ${k3_ps_from} carries --cross-groups but did not answer it for ${k3_k} parts"
            fi
          fi
          if [ -z "$k3_pending" ]; then
            k3_want_s="$(k3_want "$AC_T/k3-real" "$k3_xk" | tr '\n' ' ')"
            # A requirements (subject) pass is never narrowed (merge-adversarial-shards.sh derive_set), so
            # its want-set is the full map even after the first pass.
            if [ "$k3_have" != "$k3_want_s" ]; then
              k3_lone=0; [ "$k3_have" = "$(k3_want "$AC_T/k3-real" cross | tr '\n' ' ')" ] && k3_lone=1
              # THE LONE CROSS (K3D_RELEASE): ordinals plus one `cross` is the dispatched shape for a
              # series opened at or after K3D_RELEASE's stamp, and acquitted there. Before it, that
              # shape keeps its old verdict, dated against K3C_RELEASE below.
              k3_dok=0
              if [ "$k3_lone" -eq 1 ]; then k3_rel="$K3D_RELEASE"; k3_release_guard; k3_opened_after && k3_dok=1; fi
              if [ "$k3_dok" -eq 0 ]; then
                k3_why="its shard_tool_use_ids key set {${k3_have% }} is not the subject map's ordinals plus cross groups {${k3_want_s% }} (asked of ${k3_ps_from}, base read from ${k3_mf})"
                k3_rel="$K3_RELEASE"; [ "$k3_wide" -eq 1 ] && k3_rel="$K3B_RELEASE"
                # The pre-groups shape (ordinals plus one `cross`) is dated against K3C_RELEASE.
                if [ "$k3_lone" -eq 1 ]; then k3_rel="$K3C_RELEASE"; k3_release_guard; fi
              fi
            fi
          fi
        else
          k3_pending="partition-subject.sh --map ${k3_sprint} exited ${k3rc}, neither a map (0) nor SERIAL (3): $(head -1 "$AC_T/k3-err")"
        fi
      fi
    fi
  fi
  if [ -n "$k3_pending" ]; then
    echo "PENDING (K3 -- SUBJECT): the terminal pass ${k3_term}: ${k3_pending}."
  elif [ -n "$k3_why" ]; then
    k3_first="$(basename "${P_FILE[0]}")"; k3_at="${P_AT[0]:-}"
    k3_sroot=""; k3_sw="$(cd "$(dirname "${P_FILE[0]}")" 2>/dev/null && pwd)"
    while [ -n "$k3_sw" ]; do
      if [ -f "$k3_sw/.claude/.ai-dlc-version" ]; then k3_sroot="$k3_sw"; break; fi
      k3_sw="${k3_sw%/*}"
    done
    k3_stamp=""
    if [ -n "$k3_sroot" ]; then
      stamp_log "$k3_sroot"
      k3_stamp="$(K_RELEASE="$k3_rel" k_stamp_parse < "$STAMP_LOG")"
    fi
    case "$k3_at" in
      [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) k3_atok=1 ;;
      *) k3_atok=0 ;;
    esac
    if [ -z "$k3_stamp" ]; then
      echo "PENDING (K3 -- SUBJECT): the terminal pass ${k3_term}: ${k3_why};"
      echo "      no commit${k3_sroot:+ in $k3_sroot} stamps .claude/.ai-dlc-version at ${k3_rel} or later -- not owed yet."
    elif [ "$k3_atok" -eq 0 ]; then
      echo "PENDING (K3 -- SUBJECT): the terminal pass ${k3_term}: ${k3_why};"
      echo "      the series' first pass ${k3_first} has no ISO 8601 UTC invoked_at ('${k3_at}') to date against ${k3_stamp}."
    elif [[ "$k3_at" < "$k3_stamp" ]]; then
      echo "PENDING (K3 -- SUBJECT): the terminal pass ${k3_term}: ${k3_why};"
      echo "      the series opened (${k3_first}, ${k3_at}) before ${k3_rel} was stamped (${k3_stamp}). Legacy series."
    else
      err "K3 -- SUBJECT" "${k3_term}: ${k3_why}. The series opened (${k3_at}) after ${k3_rel}
      was stamped (${k3_stamp}), so the requirements step's subject axis binds it (Rule 28, \"Split
      dispatch\": subject): one adversary per part scripts/ai-dlc/partition-subject.sh --map prints,
      plus ONE cross-part adversary reading every part, writing cross.md (the per-group cross-1..cross-<G>
      of scripts/ai-dlc/partition-document.sh --cross-groups <K> is accepted too), joined by scripts/ai-dlc/merge-adversarial-shards.sh --subject,
      which writes this pass file with 'artifact:' = the subject manifest. A subject that maps to one
      part is reviewed by one adversary that writes the pass itself, naming the manifest, with no
      shard line. Re-run the pass that way and write it as the NEXT pass number; this arm reads only
      the series' terminal pass."
    fi
  fi
fi

# =============================================================================
# N. WIDTH -- a sharded pass after the series' first dispatches exactly its derived set (BL-911).
# =============================================================================
# GATE ONLY: it re-derives through merge-adversarial-shards.sh and reads git (era_resolve).
#   subject    every pass after the series' first whose `shard_tool_use_ids:` carries a numeric
#              `<key>=<id>` token (k_has_ids) -- a merged sharded pass, a cross-only one included: a
#              cross-only pass is the narrowest subset, the one this arm most exists to judge.
#   owed       `merge-adversarial-shards.sh --derived-set <pass>`, the merge's own derivation, recomputed
#              from the pass's notarized record. A files (stories) pass owes the FULL map, with a `full
#              width:` reason, when it dispatched every ordinal of its map; any other files pass (an
#              older engine's narrowed one) owes the parts whose bytes changed since the series
#              predecessor and the parts the predecessor's CRITICAL and MAJOR findings cite. An input it
#              cannot read widens the owed set to the full map, never narrows it. A document or subject
#              pass is narrowed by part CONTENT (its own and its predecessor's `part_sha:`), and owes
#              the full map, with a `full width:` reason, where either list is absent or unjoinable, the
#              predecessor's header reads provisional (the confirming pass), or the series is not bound under
#              NARROW_ERA_TOKEN.
#   FAIL      (a) no `shard_set_derived_from:`; (b) it names another file than the series predecessor
#              (the previous pass IN SERIES ORDER, never literal M-1); (c) the dispatched ordinal set is
#              not EQUAL to the owed set -- a superset re-reviews what nothing changed, a subset (the
#              false-MET direction) leaves a changed or still-open part unreviewed.
#   PENDING    printed, never counted: the derivation refused, or the series is LEGACY (era_resolve).
#   NOTOKEN    the installed rulebook carries no ERA_TOKEN: the arm is silent and forks nothing.
n_cand=""
for ((i = 1; i < N; i++)); do
  k_has_ids "$(block_field "${P_FILE[$i]}" 'shard_tool_use_ids')" && n_cand="$n_cand $i"
done
r_cand=""
for ((i = 1; i < N; i++)); do
  [ "${P_RI_HAS[$i]:-0}" = 1 ] && r_cand="$r_cand $i"
done
AC_BA=(); AC_BN=(); AC_BR=(); ac_bn=0; ac_bm=""
if [ -n "$n_cand" ]; then
  era_resolve "${P_FILE[0]}" "${P_AT[0]:-}"
  if [ "$ERA_STATE" = bound ]; then
    N_MERGE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/merge-adversarial-shards.sh"
    [ -f "$N_MERGE" ] || { echo "validate-adversarial-convergence.sh: arm N cannot re-derive: $N_MERGE is absent; no verdict" >&2; exit 2; }
    ac_bm="$N_MERGE"
    for i in $n_cand; do ac_bn=$((ac_bn + 1)); AC_BA+=("derived-set:${P_FILE[$i]}"); AC_BN[$i]="$ac_bn"; done
  fi
fi
if [ -n "$r_cand" ]; then
  R_MERGE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/merge-adversarial-shards.sh"
  [ -f "$R_MERGE" ] || { echo "validate-adversarial-convergence.sh: arm R cannot re-derive: $R_MERGE is absent; no verdict" >&2; exit 2; }
  ac_bm="$R_MERGE"
  for i in $r_cand; do ac_bn=$((ac_bn + 1)); AC_BA+=("repair-introduced:${P_FILE[$i]}"); AC_BR[$i]="$ac_bn"; done
fi
[ "$ac_bn" -eq 0 ] || ac_batch "$ac_bm" "${AC_BA[@]}"
if [ -n "$n_cand" ]; then
  if [ "$ERA_STATE" = legacy ]; then
    echo "PENDING (N -- WIDTH): the series opened (${P_AT[0]:-<none>}) before the installed rulebook's derived-width"
    echo "      sentence was committed (${ERA_STAMP}). Legacy series: its later passes owe the full map."
  elif [ "$ERA_STATE" = bound ]; then
    for i in $n_cand; do
      n_f="${P_FILE[$i]}"; n_b="$(basename "$n_f")"; n_pred="$(basename "${P_FILE[$((i - 1))]}")"
      n_from="$(block_field "$n_f" 'shard_set_derived_from')"; n_from="${n_from%%[[:space:]]*}"
      if [ -z "$n_from" ]; then
        err "N -- WIDTH" "$n_b is a sharded pass after the series' first and carries no 'shard_set_derived_from:'.
      Dispatch the parts scripts/ai-dlc/merge-adversarial-shards.sh --derived-map <its shard dir> prints
      (the whole map for stories, the repaired and cited parts otherwise), plus the cross shard,
      and merge them; the merge stamps the line. Re-run the pass that way as the NEXT pass number."
        continue
      fi
      if [ "$(basename "$n_from")" != "$n_pred" ]; then
        err "N -- WIDTH" "$n_b derives its shard set from '$n_from', but its predecessor in this series is $n_pred."
        continue
      fi
      ac_batch_get "${AC_BN[$i]}"; n_out="$B_OUT"; n_rc="$B_RC"
      case "$n_rc" in
        0)
          n_owe="$(printf '%s\n' "$n_out" | awk -F'\t' 'NF == 1 && /^[0-9]+$/' | LC_ALL=C sort -n -u | tr '\n' ' ')"
          n_have="$(n_keys "$(block_field "$n_f" 'shard_tool_use_ids')")"
          if [ "$n_have" != "$n_owe" ]; then
            err "N -- WIDTH" "$n_b dispatched parts {${n_have% }} but owed {${n_owe% }}, derived from $n_pred
      (the parts the repair changed, and the parts its CRITICAL and MAJOR findings cite$(printf '%s\n' "$n_out" | awk -F'\t' '$1 == "FULL" { print "; full width: " $2; exit }')).
      The dispatched set must EQUAL the derived set: a superset re-reviews what nothing changed, and a
      subset leaves a changed or still-open part unreviewed, which is how a pass stamps a false MET."
          fi ;;
        *) echo "PENDING (N -- WIDTH): $n_b: the derivation did not answer (exit $n_rc): $(printf '%s\n' "$n_out" | head -1)" ;;
      esac
    done
  fi
fi

# =============================================================================
# R. REPAIR-INTRODUCED -- the header's count is the merge's own join, re-derived (BL-1175 item 6).
# =============================================================================
# GATE ONLY, like N: --cycle-state has exited above. Arms B and E read the HEADER count
# (`findings_major_repair_introduced:`); this arm re-derives it through
# `merge-adversarial-shards.sh --repair-introduced <pass>` (THE REPAIR-INTRODUCED CLASS there), never
# reimplementing the join, and the re-derivation writes nothing.
#   subject    every pass after the series' first whose block carries the field. A pass with no field
#              (merged before this release, or written by one adversary) reads 0 and forks nothing.
#   FAIL       both snapshots readable (the derivation answers, exit 0) and its count, or its key list (J3
#              trusts `repair_introduced_keys:`), differs from the header.
#   PENDING    printed, never counted: a snapshot absent or unreadable, or the derivation refused.
# The join runs under the measure the pass's own header names (`repair_share_measure:`; none: lines at 25%).
# CALIBRATION of the merge's 25% changed-byte ceiling for the LINE measure, measured by `--repair-introduced` itself (its `H` rows)
# over graph blobs, read-only, each snapshot hashing to the pass's notarized artifact_sha:
#   s321 architecture p3->p4        18.2%   (50870 of 278143 bytes)
#   s321 test-strategy p4->p5       10.6%   (9509 of 89571)
#   s323 coe p1->p2                 16.5%   (53883 of 325556)
#   s322 ARCHITECTURE-SPINE p1->p2  49.7%   (16998 of 34180)
# so the ceiling passes the three ordinary repairs and trips on the spine rewrite.
# s324 (four rows over the ceiling, one of them the coe counterfactual with no RI field, then the nearest row under it; changed 0 verdicts; the threshold stays 25%):
#   s324 stories p2 (eight stems)   25.2-50.5%
#   s324 ARCHITECTURE-SPINE p2      46.7%
#   s324 coe p2                     26.2%   (counterfactual: its header has no RI field)
#   s324 story-5-9 p4               40.2%
#   s324 requirements p2 SPEC       22.4%   (nearest under the ceiling)
if [ -n "$r_cand" ]; then
  for i in $r_cand; do
    r_f="${P_FILE[$i]}"; r_b="$(basename "$r_f")"
    ac_batch_get "${AC_BR[$i]}"; r_out="$B_OUT"; r_rc="$B_RC"
    case "$r_rc" in
      0)
        r_got="$(printf '%s\n' "$r_out" | awk -F'\t' '$1 == "REPAIR-INTRODUCED" { print $2 "|" $4; exit }')"
        r_hk="$(block_field "$r_f" 'repair_introduced_keys')"; r_hk="$(printf '%s' "$r_hk" | tr -s ' \t' ' ')"; r_hk="${r_hk# }"; r_hk="${r_hk% }"
        if [ "$r_got" != "${P_RI[$i]}|$r_hk" ]; then
          err "R -- REPAIR-INTRODUCED" "$r_b declares findings_major_repair_introduced=${P_RI[$i]} with keys {${r_hk}}, but the merge's
      join over its snapshots derives ${r_got%%|*} with keys {${r_got#*|}} (merge-adversarial-shards.sh --repair-introduced $r_b).
      The count is the merge's, never an author's: arms B and E subtract it from findings_major.
      Re-merge the pass from its shards, or restore the block the merge wrote."
        fi ;;
      *) echo "PENDING (R -- REPAIR-INTRODUCED): $r_b: the derivation did not answer (exit $r_rc): $(printf '%s\n' "$r_out" | head -1)" ;;
    esac
  done
fi

# =============================================================================
# L. ELICITATION -- the stories step's Advanced Elicitation ran in the SHARDED shape.
# =============================================================================
# GATE ONLY, like K: --cycle-state has exited above, and this arm reads git.
#
# `_gate-procedures.md` validation-cycle item 2: a `stories/` of two or more files is elicited by one
# adversary per story ordinal, each writing `s<N>/shards/stories-elicitation/<ordinal>.md`, plus ONE
# cross-story adversary briefed with every ordinal, writing `cross.md`, never one voice. The cross
# part is accepted as `cross.md` alone OR the complete `cross-1..G` set of `--cross-groups K` (the
# shape before this rule, so older dirs judge unchanged); a partial `cross-<g>` set is cause (c).
# Measured reason: per-story shards 26 unique survivors on s319 (32 with s320, provisional) against 2 (3)
# for the cross groups, over the s319-s320 stories elicitation.
# A one-file `stories/` is ONE adversary at `shard: 1/1`, writing `01.md`.
# No merge reads that directory, so before this arm nothing read which shape ran.
#
#   subject    the sprint of the series: the terminal pass is `stories-adversarial-p<M>.md` in an
#              `s<N>/` directory. That string test is the whole cost for every other series.
#   K          `*.md` in `s<N>/stories/`, counted as arm K counts (`k_count_md`, the merge's own
#              set). K = 0 is silent: no stories, nothing elicited.
#   intensity  the pipeline snapshot's `validation_intensity` when its `sprint_id` is N and the value is
#              a Rule 8 intensity (`l_snap`): a revision is recorded there and nowhere else. Otherwise
#              (another sprint, `none`, absent, off-table) `validation_intensity:` from the first of
#              `s<N>/sprint-status.yaml`, the planning
#              canonical, the implementation canonical whose `sprint:` is N. Only `full` owes
#              Advanced Elicitation (SKILL.md Rule 8's table); the other three are NOT-OWED.
#              Unresolved or off-table is PENDING, never a finding.
#   record     `s<N>/stories-elicitation*.md` EXCEPT `*-repair*` (a remediator's record, not the
#              elicitation's); the glob catches the renamed `stories-elicitation-p1.md`.
#   want set   NAMES, never a count, derived by their owners: the ordinals
#              `merge-adversarial-shards.sh --map` prints for this `stories/` (asked through a staged
#              `s<N>/shards/stories-p1/` beside a link to the real `stories/`, because `--map` derives
#              the stories dir from the shard-dir path and refuses the elicitation dir's name), plus
#              the keys of `partition-document.sh --cross-groups <K>` (`k3_xkeys`), for which a
#              lone `cross.md` stands in. `--map` refuses K < 2, so K = 1's set {01} is item 2's
#              prose. Ordinals compare numerically.
#   verdicts   PASS -- the shard dir holds exactly the want set (a record beside it is the merged
#              summary and is allowed); at K = 1 a record alone is NOT-OWED, one voice being the
#              shape. FAIL, every cause listed together:
#                (a) single voice -- a record and no shard dir, K >= 2;
#                (b) ordinals missing, listed;
#                (c) cross shards short -- neither `cross.md` alone nor the complete `cross-1..G`:
#                    "<n> cross shard(s) where G=<G> are owed", both accepted forms listed and any
#                    off-shape cross file named;
#                (d) wrong names present, listed (not `<digits>.md`/`cross*.md`, out of 1..K, a
#                    duplicate ordinal, `cross.md` beside the complete `cross-1..G`, or any cross
#                    file where none is owed);
#                (e) owed-absent -- `full`, no record and no shard dir.
#
# INTENSITY REVISION, the second verdict of this arm: Rule 8 ends `carry-over-single` past 2 stories and
# assigns it only to the carry-over variant. Over the intensity resolved above and K, FAIL when it is
# `carry-over-single` and (i) K > 2, or (ii) the snapshot's `pipeline_variant` is set, not `none` and not
# `carry-over` (route.md's variant list holds that one carry-over name). `full` versus `standard` is NOT
# judged: no script knows the service code paths. Known false positive: a `.md` file in `stories/`
# that is not a story is counted, and the message says to move it out. It is judged only when the
# snapshot's `sprint_id` is N, the CURRENT sprint, so a re-run over an old series is silent; an absent or
# `none` variant is silent. It carries no era: the current sprint can still be revised.
#
# A RECORD IS JUDGED BY THE RULE OF THE RELEASE IT WAS PRODUCED UNDER. Item 2's sharded shape
# shipped at L_RELEASE (0.782.0, 6fe903b6); a single voice over two or more stories was legal before
# it. The cross groups shipped at 0.744.0 (60b467dc), so one bound gates both: anything elicited
# after 0.782.0 was stamped is after 0.744.0 too. The record's DATE is the earliest ISO `invoked_at`
# across the record and shard files; owed-absent has none and dates by the series' first pass,
# because elicitation precedes the adversarial series. It is compared, as K/K2/K3 compare, against
# the first commit stamping `.claude/.ai-dlc-version` at L_RELEASE or later. Earlier, or no stamp
# at or after L_RELEASE anywhere in a readable history: PENDING, printed with the cause today's rule
# would name, never counted. WHEN THE HISTORY CANNOT BE READ the era is UNKNOWN, which is not the
# same as "before": the line reads `PENDING (L -- ELICITATION): era unknown -- <reason>: ...` with
# today's cause on the same line, never FAIL and never a silent PASS. The reasons, tested in order:
#   stamp absent  no directory above the sprint carries `.claude/.ai-dlc-version`;
#   no git        `git` is not on PATH, or the root is not inside a git work tree (a copied tree)
#                 -- `stamp_log`'s STAMP_WHY, the vocabulary K2's fallback already uses;
#   shallow clone `rev-parse --is-shallow-repository` is true: the graft commit reads as ADDING the
#                 stamp, so the first L_RELEASE stamp it yields is too LATE and a pre-release
#                 record would read as post-release -- the one degradation that FAILed before;
#   undated       no ISO `invoked_at` in any record or shard file (owed-absent: the first pass);
#   stamp absent  no commit at or before the record's date carries `.claude/.ai-dlc-version`.
#
# THE ERA KEY IS THE STAMP, NOT A TOKEN IN THE RECORD, and the token form was measured and rejected.
# The ledger's stamped-guard pattern works because a PROGRAM writes its key whether or not the row
# complies; an elicitation record is written by the lead following prose, and the FAIL subject is a
# record written in the WRONG shape, so a token only the era-correct brief writes is absent on
# exactly the violations and every violation would read PENDING. Measured on the reference
# consumer's s314-s318 records, read-only: 0.782.0 changed prose only, and s318's single-voice record
# (invoked 2026-10-13, the day before 0.782.0 was committed) already carries both `seat-complete:`
# and `shard:`, while s317's pre-0.782.0 cross shard carries `shard:`. False negative of the stamp
# key: a post-release record with no ISO `invoked_at` reads PENDING. False positive: none found --
# the stamp is the consumer's own install.
#
# FALSE-POSITIVE SET, and how it reached zero. The narrowings, in order: the subject is a stories
# series in an `s<N>/` directory; `*-repair*` records are excluded (the reference consumer's s316,
# s317 and s318 each carry an elicitation REPAIR record, and s317's only `stories-elicitation*` file
# beside its 22-file shard dir is one -- counted as a record it would have read s317 as a voice);
# intensity is read before shape, so a sprint that owed no elicitation is NOT-OWED under any era;
# and the era bound above, which is what keeps a resumed or re-gated old sprint from wedging.
# PREDICTION, to be REPLACED by the measured census of the reference consumer's s310-s319 (run the
# validator per sprint over `s<N>/stories-adversarial-p`): under TODAY's rule -- s310 (e), s314 (a),
# s315 (a, the `-p1` record), s316 (a), s317 PASS (its lone `cross.md` is the whole cross part), s318
# (a); s311 carry-over-single, s312 lightweight and s313 standard NOT-OWED; s319 no stories series.
# Under each record's ERA: s310 and s314-s318 PENDING, s311-s313 NOT-OWED, FAIL set EMPTY.
# THE FAIL PATH WAS PROVEN ONLY BY A SEEDED PROBE AT AUTHORING: no sprint on that corpus was elicited
# after the consumer installed 0.782.0, so no real input reaches it. The real-corpus receipt is
# OWED, not covered -- the reference consumer's NEXT stories elicitation, run through the
# era-correct path, is the first input that can fire or pass this arm on its merits.
#
# THE SUBJECT CAN MOVE UNDER THE RECORD, and that was the second narrowing. The owed set is derived
# from TODAY's `stories/` at gate time, but the elicitation ran earlier in the stories step: a sprint
# shrunk under Rule 8, or a story split or renamed by a repair, changes K after a correctly sharded
# elicitation, and judging that dir against today's K FAILed it. The narrowing is keyed on what the
# shards THEMSELVES record -- the `shard: <i>/<K>` / `shard: cross/<K>` line the dispatch guard's
# grammar gives every shard brief (core/hooks/ai-dlc-dispatch-guard.sh, "THE SHARD LINE"), taken as
# the FIRST such line at column 0 of EACH shard file, anywhere in it (`l_kparse`):
#   no file carries one        judged against today's K, exactly as before -- no acquittal;
#   they disagree, or one records a K outside 1..999
#                              FAIL (f), naming every file's K, through the era gate like any cause;
#   one K, today's             judged against today's K, the plain judge: no verdict moves at equality;
#   one K, SMALLER than today's  judged against today's K as usual (FAIL through the era gate), with
#                              `shards record K=<x>` appended for the reader. NEVER a PENDING: a dir
#                              complete for a smaller K is an elicitation that never reached the
#                              stories added since, and `shard: 1/1` -- the line the spawn ledger
#                              tells a single-voice dispatch to write -- records K=1, so honouring a
#                              smaller K would acquit one voice over any number of stories;
#   one K, LARGER than today's, and EVERY story file in today's stories/ named among the elicited
#                              subjects (`l_cover`) -- the shrink direction, and the only one
#                              honoured (`l_kuse`): the dir is judged against THAT K -- ordinals
#                              1..K_rec plus the keys of
#                              `partition-document.sh --cross-groups K_rec`. Complete for it:
#                              PENDING, named `stories/ changed since the elicitation: shards record
#                              K=<x>, stories/ holds <y>`. Short or misnamed for it: FAIL with the
#                              causes judged against K_rec and a `judged against the K=<x> the shard
#                              headers record` suffix, so a shrunk `stories/` never acquits an
#                              under-sharded elicitation.
#   a LARGER K whose subjects miss a current story
#                              judged against today's K (FAIL through the era gate), with `shards
#                              record K=<x>, but they never name the story file(s) stories/ holds:
#                              <names>` (or `the shards name no subjects`) appended -- and a FAIL
#                              even where that judge alone would PASS. A shrink WITH
#                              REPLACEMENT -- stories deleted and a new one added -- leaves K_rec > K
#                              and a dir complete for K_rec while the new story was never elicited.
# THE SUBJECTS ARE READ BY NAME, NEVER BY MTIME (a clone or checkout rewrites every mtime): the
# union of each shard's `artifact:` basename when it names one `.md` file under THIS sprint's
# `s<N>/stories/` (an ordinal shard writes its story's path, absolute or relative: s317's 04, 13 and 18
# are relative, the rest absolute) and every `<name>=` of `artifact_sha:` when that shard's `artifact:`
# is this sprint's `s<N>/stories/` dir (a cross shard writes the dir and one `<name>=<sha>` per story);
# another sprint's same-named file covers nothing (`l_insprint`). Both through `block_field`, the provenance-block reader this
# file already owns. merge-adversarial-shards.sh's `field` reads the same keys; the merge is sourced only inside ac_inproc's subshell, never into this shell.
# Lines inside a ``` or ~~~ fence are not read, as the dispatch guard's grammar does not read them.
# That PENDING is NOT era-gated: it prints whatever the stamp says, because the shape was right for the
# subject the shards reviewed. Its acquittal set, stated: a dir complete for a recorded K LARGER than
# today's whose subjects name every current story. The grow direction was first honoured too and
# acquitted the single-voice `shard: 1/1` dir this arm exists to fail; it is judged against today's K.
# Measured on the reference consumer's s317 shard dir,
# read-only: 2 of its 22 shard files carry the line (`03.md` as `shard: 03/21 ...`, `cross.md` as
# `shard: cross/21 cross`, matching its 21 stories), so the signal is contract-backed and corpus-thin:
# most real dirs fall to the first row and are judged exactly as before. A single-voice record (no
# shard dir) records no K and is judged as today.
L_RELEASE="0.782.0"

# $1 pipeline-snapshot.md -> L_SN (its sprint_id's digits), L_SI (validation_intensity) and L_SVAR
# (pipeline_variant), each the first word of the FIRST column-0 bullet of that key, emphasis and backticks
# dropped (gate_run.py's compose_entry reads the same bullet). Fork-free; all empty when there is no file.
l_snap() {
  L_SN=""; L_SI=""; L_SVAR=""; l_smk='[!*`"[:space:]]'
  [ -f "$1" ] && [ -r "$1" ] || return 0
  while IFS= read -r l_sl || [ -n "$l_sl" ]; do
    case "$l_sl" in [-*]*sprint_id*:*|[-*]*validation_intensity*:*|[-*]*pipeline_variant*:*) ;; *) continue ;; esac
    l_sk="${l_sl%%:*}"; l_sk="${l_sk//[-*[:space:]]/}"
    l_sv="${l_sl#*:}"; l_sv="${l_sv#"${l_sv%%$l_smk*}"}"; l_sv="${l_sv%%[!A-Za-z0-9-]*}"
    case "$l_sk" in
      sprint_id) [ -n "$L_SN" ] || L_SN="${l_sv%%[!0-9]*}" ;;
      validation_intensity) [ -n "$L_SI" ] || L_SI="$l_sv" ;;
      pipeline_variant) [ -n "$L_SVAR" ] || L_SVAR="$l_sv" ;;
    esac
    [ -z "$L_SN" ] || [ -z "$L_SI" ] || [ -z "$L_SVAR" ] || break
  done < "$1"
}

l_records() {  # $1 sprint dir -> L_RECS, the elicitation record basenames (repair records excluded)
  L_RECS=""
  for l_r in "$1"/stories-elicitation*.md; do
    [ -f "$l_r" ] || continue
    case "${l_r##*/}" in *-repair*) continue ;; esac
    L_RECS="${L_RECS}${L_RECS:+ }${l_r##*/}"
  done
}

# $1 shard dir -> L_KREC, the one K its shard files' `shard:` lines record (empty when none carries
# one), and L_KBAD, cause (f), when they disagree or one records K outside 1..999. Every file is
# read, never the first alone: the reference consumer's own 01.md carries no shard line.
l_kparse() {
  L_KREC=""; L_KBAD=""
  set -- "$1"/*.md
  [ -e "$1" ] || return 0
  l_kr="$(awk '
    FNR == 1 { got = 0; inf = 0 }
    inf && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { inf = 0; next } }
    !inf && /^[ \t]*(```+[^`]*|~~~+.*)$/ { inf = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    !got && !inf && /^shard:[ \t]*(cross(-[0-9]+)?|[0-9]+)\/[0-9]/ {
      v = $0; sub(/^shard:[ \t]*[^\/]*\//, "", v); r = v; sub(/^[0-9]+/, "", r)
      if (r != "" && r !~ /^[ \t]/) next
      sub(/[^0-9].*$/, "", v); n = FILENAME; sub(/.*\//, "", n); printf "%s=%d\n", n, v + 0; got = 1
    }' "$@")" || { L_KBAD="(f) the shard files could not be read for their shard: lines"; return 0; }
  l_kall=""; l_kv=""; l_kx=""
  for l_kt in $l_kr; do
    l_kall="$l_kall $l_kt"; l_kx="${l_kt##*=}"
    { [ "${#l_kx}" -le 3 ] && [ "$l_kx" -ge 1 ]; } || L_KBAD=x
    if [ -z "$l_kv" ]; then l_kv="$l_kx"; elif [ "$l_kx" != "$l_kv" ]; then L_KBAD=x; fi
  done
  if [ -n "$L_KBAD" ]; then L_KBAD="(f) the shard: lines do not record one K in 1..999:$l_kall"; else L_KREC="$l_kv"; fi
}
# $1 recorded K, $2 today's K -> 0 when the recorded K is honoured: ONLY when it is LARGER (a shrunk
# stories/). Equal, smaller or absent -> 1, and the dir is judged against today's K by the plain judge.
l_kuse() { [ -n "$1" ] && [ "$1" -gt "$2" ]; }
# $1 path, $2 a sprint-rooted suffix (`s<N>/stories/...`) -> 0 when the path IS the suffix or ends in
# `/` + the suffix. The leading `/` is the boundary: `s19/stories/` never satisfies `s9/stories/`.
l_insprint() { case "$1" in "$2"|*/"$2") return 0 ;; esac; return 1; }
# $1 shard dir, $2 stories dir, $3 sprint number -> L_UNCOV (today's story names the shards never
# name, space-led) and L_NONAMES=1 when no shard names a subject of THIS sprint. Names, never mtimes;
# read with block_field (header). A name counts only under this sprint's stories/: an ordinal's
# `artifact:` file (absolute or relative) must lie at `s<N>/stories/<name>.md`, and a cross shard's
# `<name>=` entries count only when its `artifact:` dir is `s<N>/stories/` -- another sprint's file of
# the same basename covers nothing here.
l_cover() {
  L_UNCOV=""; L_NONAMES=""; l_cn=" "; l_csfx="s$3/stories/"
  l_cglob=0; case "$-" in *f*) l_cglob=1 ;; esac
  for l_cf in "$1"/*.md; do
    [ -f "$l_cf" ] || continue
    l_ca="$(block_field "$l_cf" artifact)"; l_ca="${l_ca%"${l_ca##*[![:space:]]}"}"
    case "$l_ca" in
      */) ;;
      *.md) l_cb="${l_ca##*/}"; l_insprint "$l_ca" "$l_csfx$l_cb" && l_cn="$l_cn${l_cb%.md} " ;;
    esac
    l_insprint "$l_ca" "$l_csfx" || continue
    set -f
    for l_ct in $(block_field "$l_cf" artifact_sha); do
      case "$l_ct" in ?*[=@]*) l_cn="$l_cn${l_ct%%[=@]*} " ;; esac
    done
    [ "$l_cglob" = 1 ] || set +f
  done
  [ "$l_cn" != " " ] || { L_NONAMES=1; return 0; }
  for l_cs in "$2"/*.md; do
    [ -e "$l_cs" ] || continue
    l_cs="${l_cs##*/}"; l_cs="${l_cs%.md}"
    case "$l_cn" in *" $l_cs "*) ;; *) L_UNCOV="$L_UNCOV $l_cs" ;; esac
  done
}

# THE DELTA (BL-733). A story split or added after a correctly sharded elicitation owes only the
# stories no ORDINAL shard names and the cross groups that hold one of them, elicited into a SIBLING
# dir `s<N>/shards/stories-elicitation-delta-k<K>/` at today's K: `<story-basename>.md` per owed
# story and ONE `cross.md` (or, accepted too, `cross-<g>.md` for every owed group), each shard line
# at K. No root
# record is written for it: `l_records` globs `stories-elicitation*.md`, so one would read as a voice.
#   ORDINAL COVERAGE IS READ FROM ORDINAL SHARDS ONLY -- a non-cross file whose `artifact:` is ONE
#   `.md` under this sprint's `s<N>/stories/`. A cross shard's `<name>=` entries never acquit an
#   ordinal: a cross voice read every story without being any story's own adversary, and a
#   `shard: 1/1` single voice over the dir would otherwise acquit every story it names.
#   OWED GROUPS ARE KEYED ON NAMES, NEVER ON THE INDEX LIST: every group of today's
#   `--cross-groups K` holding an ordinal whose story (by `--map`) no base ordinal names. A pair of
#   two stories the base names was read by the base's own cross groups, which cover every pair at any
#   K. Measured on the reference consumer's s319 split (2.3 -> 2.3a/2.3b at ordinals 08 and 09,
#   K 19 -> 20): owed {1,4,5}; a diff of the two index lists answers {3,5,6}.
#   THE BASE MUST BE COMPLETE FOR ITS OWN K -- its recorded K, or its ordinal-file count where no file
#   records one -- judged by `l_judge`, so an under-sharded base is never topped up by a delta.
# $1 shard dir, $2 sprint number -> L_ONAMES, the story names its ORDINAL shards name (space-led and
# -trailed). Cross files are never read here.
l_onames() {
  L_ONAMES=" "; l_osfx="s$2/stories/"
  for l_of in "$1"/*.md; do
    [ -f "$l_of" ] || continue
    case "${l_of##*/}" in cross.md|cross-*.md) continue ;; esac
    l_oa="$(block_field "$l_of" artifact)"; l_oa="${l_oa%"${l_oa##*[![:space:]]}"}"
    case "$l_oa" in
      */) ;;
      *.md) l_ob="${l_oa##*/}"; l_insprint "$l_oa" "$l_osfx$l_ob" && L_ONAMES="$L_ONAMES${l_ob%.md} " ;;
    esac
  done
}
# $1 base shard dir, $2 sprint number, $3 today's `--map` output, $4 today's `--cross-groups` output
# -> L_DBAD (why the base is not a complete elicitation for its own K; empty when it is), L_DKB (that
# K), L_DU (today's stories no base ordinal names) and L_DG (the owed cross keys), each space-led.
l_delta_owed() {
  L_DBAD=""; L_DU=""; L_DG=""; L_DX=" none"; L_DKB=0
  l_kparse "$1"
  if [ -n "$L_KBAD" ]; then L_DBAD="$L_KBAD"; return 0; fi
  L_DKB="$L_KREC"; l_dents=""
  if [ -z "$L_DKB" ]; then
    L_DKB=0
    for l_df in "$1"/*.md; do
      l_do="${l_df##*/}"; l_do="${l_do%.md}"
      case "$l_do" in ""|*[!0-9]*) ;; *) [ -f "$l_df" ] && L_DKB=$((L_DKB + 1)) ;; esac
    done
  fi
  for l_df in "$1"/*; do [ -e "$l_df" ] && l_dents="${l_dents}${l_df##*/}${l_NL}"; done
  if [ "$L_DKB" -lt 1 ]; then L_DBAD="the base holds no ordinal shard"; return 0; fi
  # A `shard: 1/1` base is complete for K=1 and is still one voice: it is topped up only by a delta
  # owing EVERY story, because its dir-form names never acquit an ordinal (l_onames).
  l_dw=""; l_di=0
  while [ "$l_di" -lt "$L_DKB" ]; do l_di=$((l_di + 1)); l_dw="$l_dw${l_dw:+ }$l_di"; done
  if [ "$L_DKB" -ge 2 ]; then
    bash "$K2_PD" --cross-groups "$L_DKB" > "$AC_T/l-dbgroups" 2>/dev/null \
      || { L_DBAD="partition-document.sh --cross-groups ${L_DKB} did not answer"; return 0; }
    l_dw="$l_dw $(k3_xkeys "$AC_T/l-dbgroups")"
  fi
  l_judge full "$L_DKB" "$l_dw" 0 1 "$l_dents"
  if [ "$L_V" != PASS ]; then L_DBAD="${L_WHY}, judged as a K=${L_DKB} elicitation"; return 0; fi
  l_onames "$1" "$2"
  # A base whose ordinal files name no story of this sprint -- the `shard: 1/1` voice over the dir,
  # or shards naming another sprint -- elicited no story as its own adversary: nothing to top up.
  if [ "$L_ONAMES" = " " ]; then
    L_DBAD="no ordinal shard in it names one story file under s$2/stories/ (a single voice over the dir is not a base)"; return 0
  fi
  l_dr="$(awk -F'\t' -v named="$L_ONAMES" '
    FNR == NR { if ($1 ~ /^[0-9]+$/) { n = $2; sub(/\.md$/, "", n)
                  if (index(named, " " n " ") == 0) { u[$1 + 0] = 1; printf "U %s\n", n } }
                next }
    $1 ~ /^[0-9]+$/ { r++; m = split($2, ix, ","); for (i = 1; i <= m; i++) if ((ix[i] + 0) in u) own[r] = 1 }
    END { for (i = 1; i <= r; i++) if (own[i]) printf "G %s\n", (r == 1 ? "cross" : "cross-" i) }' "$3" "$4")" \
    || { L_DBAD="the delta could not be derived from --map and --cross-groups"; return 0; }
  while read -r l_dt l_dv; do
    case "$l_dt" in U) L_DU="$L_DU $l_dv" ;; G) L_DG="$L_DG $l_dv" ;; esac
  done <<< "$l_dr"
  # The cross part as printed: one `cross.md` whenever a story is owed, the per-group names accepted.
  L_DX=" none"; [ -z "$L_DU" ] || L_DX=" cross.md (or all of${L_DG})"
}
# $1 delta dir, $2 sprint number, $3 today's K -> L_V (PASS | FAIL) and L_WHY, against L_DU / L_DG.
# An owed story is covered only by `<story>.md` whose `artifact:` names that story under s<N>/stories/.
l_delta_judge() {
  l_dcov=" "; l_dhave=" "; l_dwrong=""; l_dmo=""; l_dmx=""; L_WHY=""
  for l_df in "$1"/*; do
    [ -e "$l_df" ] || continue
    l_dn="${l_df##*/}"; l_dhave="$l_dhave$l_dn "
    case "$l_dn" in
      cross.md)
        [ -n "$L_DU" ] || l_dwrong="$l_dwrong $l_dn" ;;
      cross-*.md)
        case "$L_DG " in *" ${l_dn%.md} "*) ;; *) l_dwrong="$l_dwrong $l_dn" ;; esac ;;
      *.md)
        case "$L_DU " in
          *" ${l_dn%.md} "*)
            l_da="$(block_field "$l_df" artifact)"; l_da="${l_da%"${l_da##*[![:space:]]}"}"
            if l_insprint "$l_da" "s$2/stories/$l_dn"; then l_dcov="$l_dcov${l_dn%.md} "
            else l_dwrong="$l_dwrong $l_dn(artifact: ${l_da:-none})"; fi ;;
          *) l_dwrong="$l_dwrong $l_dn" ;;
        esac ;;
      *) l_dwrong="$l_dwrong $l_dn" ;;
    esac
  done
  for l_ds in $L_DU; do case "$l_dcov" in *" $l_ds "*) ;; *) l_dmo="$l_dmo $l_ds.md" ;; esac; done
  # One `cross.md` is owed when any story is; every owed `cross-<g>.md` is accepted in its place.
  l_dgn=""
  for l_dx in $L_DG; do
    l_dgn="$l_dgn $l_dx.md"
    case "$l_dhave" in *" $l_dx.md "*) ;; *) l_dmx="$l_dmx $l_dx.md" ;; esac
  done
  case "$l_dhave" in *" cross.md "*) l_dmx="" ;; *) [ -n "$l_dgn" ] || [ -z "$L_DU" ] || l_dmx=" cross.md" ;; esac
  [ -z "$l_dmo" ] || L_WHY="(b) delta ordinals missing:${l_dmo}"
  [ -z "$l_dmx" ] || L_WHY="${L_WHY}${L_WHY:+; }(c) delta cross shard missing: cross.md (or every owed group:${l_dgn}; missing:${l_dmx})"
  [ -z "$l_dwrong" ] || L_WHY="${L_WHY}${L_WHY:+; }(d) wrong names present in the delta:${l_dwrong}"
  l_kparse "$1"
  if [ -n "$L_KBAD" ]; then L_WHY="${L_WHY}${L_WHY:+; }${L_KBAD} (the delta)"
  elif [ -n "$L_KREC" ] && [ "$L_KREC" != "$3" ]; then
    L_WHY="${L_WHY}${L_WHY:+; }(f) the delta's shard: lines record K=${L_KREC}, not today's K=$3"
  fi
  if [ -n "$L_WHY" ]; then L_V=FAIL; else
    L_V=PASS
    L_WHY="shards/stories-elicitation/ is complete for its K=${L_DKB} and shards/stories-elicitation-delta-k$3/ holds exactly the delta owed (stories:${L_DU:- none}; cross:${L_DX})"
  fi
}

# $1 intensity  $2 K  $3 want set (space-separated, ordinals de-padded)  $4 record present 0/1
# $5 shard dir present 0/1  $6 shard dir entries, one basename per line -> L_V (PASS | FAIL |
# NOT-OWED | UNJUDGED) and L_WHY. Fork-free.
l_judge() {
  L_V=""; L_WHY=""
  case "$1" in
    full) ;;
    standard|lightweight|carry-over-single)
      L_V="NOT-OWED"; L_WHY="validation_intensity is $1, whose Rule 8 row runs no Advanced Elicitation"; return 0 ;;
    *) L_V="UNJUDGED"; L_WHY="validation_intensity '${1}' is not a Rule 8 intensity"; return 0 ;;
  esac
  if [ "$4" -eq 0 ] && [ "$5" -eq 0 ]; then
    L_V="FAIL"; L_WHY="(e) owed-absent: validation_intensity is full and there is no stories-elicitation record and no shards/stories-elicitation/ directory"
    return 0
  fi
  if [ "$5" -eq 0 ]; then
    if [ "$2" -eq 1 ]; then
      L_V="NOT-OWED"; L_WHY="one story: a single elicitation voice is the shape (shard: 1/1)"; return 0
    fi
    L_V="FAIL"; L_WHY="(a) single voice: a stories-elicitation record and no shards/stories-elicitation/ directory over $2 stories"
    return 0
  fi
  l_have=""; l_wrong=""; l_xoff=""
  l_glob=0; case "$-" in *f*) l_glob=1 ;; esac
  set -f
  l_ifs="$IFS"; IFS='
'
  for l_e in $6; do
    [ -n "$l_e" ] || continue
    case "$l_e" in
      cross.md) l_key="cross" ;;
      cross-*.md)
        l_g="${l_e#cross-}"; l_g="${l_g%.md}"
        case "$l_g" in ""|*[!0-9]*) l_key="" ;; *) l_key="cross-$((10#$l_g))" ;; esac ;;
      *.md)
        l_o="${l_e%.md}"
        case "$l_o" in ""|*[!0-9]*) l_key="" ;; *) l_key="$((10#$l_o))" ;; esac ;;
      *) l_key="" ;;
    esac
    if [ -z "$l_key" ]; then l_wrong="$l_wrong $l_e"; continue; fi
    case " $l_have " in *" $l_key "*) l_wrong="$l_wrong $l_e(duplicate)"; continue ;; esac
    l_have="$l_have $l_key"
    case " $3 " in
      *" $l_key "*) ;;
      *) case "$l_key" in cross*) l_xoff="$l_xoff $l_e" ;; *) l_wrong="$l_wrong $l_e" ;; esac ;;
    esac
  done
  IFS="$l_ifs"
  [ "$l_glob" = 1 ] || set +f
  l_mo=""; l_mx=""; l_xo=0; l_xh=0; l_xnames=""
  for l_w in $3; do
    case "$l_w" in
      cross*)
        l_xo=$((l_xo + 1)); l_xnames="$l_xnames $l_w.md"
        case " $l_have " in *" $l_w "*) l_xh=$((l_xh + 1)) ;; *) l_mx="$l_mx $l_w" ;; esac ;;
      *)
        # Printed at the merge's zero-pad width, the digit count of K.
        case " $l_have " in *" $l_w "*) ;; *) l_p="00000$l_w"; l_p="${l_p:$((${#l_p} - ${#2}))}"; l_mo="$l_mo $l_p.md" ;; esac ;;
    esac
  done
  # A lone `cross.md` is the whole cross part where cross-1..G are owed, but only ALONE: beside any
  # `cross-<g>` it is neither accepted form, and beside the complete set it is a stray (d).
  if [ -n "$l_mx" ] && [ "$l_xh" -eq 0 ] && [ "$l_xoff" = " cross.md" ]; then l_mx=""; l_xoff=""; fi
  if [ -n "$l_mo" ]; then L_WHY="(b) ordinals missing:${l_mo}"; fi
  if [ -n "$l_mx" ]; then
    L_WHY="${L_WHY}${L_WHY:+; }(c) cross shards short: ${l_xh} cross shard(s) where G=${l_xo} are owed (owed: cross.md, or all of${l_xnames})${l_xoff:+; found instead:${l_xoff}}"
  else
    l_wrong="${l_wrong}${l_xoff}"
  fi
  if [ -n "$l_wrong" ]; then L_WHY="${L_WHY}${L_WHY:+; }(d) wrong names present:${l_wrong}"; fi
  if [ -n "$L_WHY" ]; then L_V="FAIL"; else L_V="PASS"; L_WHY="shards/stories-elicitation/ holds exactly the owed set"; fi
  return 0
}

l_sd=""
case "${LAST_FILE##*/}" in
  stories-adversarial-p[0-9]*.md) l_sd="$(cd "$(dirname "$LAST_FILE")" 2>/dev/null && pwd -P)" ;;
esac
l_n="${l_sd##*/}"; l_n="${l_n#s}"
case "${l_sd##*/}" in s[0-9]*) case "$l_n" in *[!0-9]*) l_sd="" ;; esac ;; *) l_sd="" ;; esac
ac_on L || l_sd=""
K_COUNT=0
[ -z "$l_sd" ] || k_count_md "$l_sd/stories"
if [ -n "$l_sd" ] && [ "$K_COUNT" -ge 1 ]; then
  l_k="$K_COUNT"
  l_NL='
'

  l_term="${LAST_FILE##*/}"
  l_int=""; l_int_src=""
  l_snap "${l_sd%/*/*}/pipeline-snapshot.md"
  if [ "$L_SN" = "$l_n" ]; then
    case "$L_SI" in full|standard|lightweight|carry-over-single) l_int="$L_SI"; l_int_src="${l_sd%/*/*}/pipeline-snapshot.md" ;; esac
  fi
  [ -n "$l_int" ] || for l_ss in "$l_sd/sprint-status.yaml" "${l_sd%/*}/sprint-status.yaml" "${l_sd%/*/*}/implementation-artifacts/sprint-status.yaml"; do
    [ -f "$l_ss" ] || continue
    l_row="$(awk '
      function val(s) { sub(/^[^:]*:[ \t]*/, "", s); sub(/[ \t]+#.*$/, "", s); gsub(/"/, "", s); sub(/[ \t]+$/, "", s); return s }
      /^sprint:/ && sp == "" { sp = val($0) }
      /^validation_intensity:/ && vi == "" { vi = val($0) }
      END { printf "%s %s", sp, vi }' "$l_ss")"
    [ "${l_row%% *}" = "$l_n" ] || continue
    l_int="${l_row#* }"; l_int_src="$l_ss"; break
  done
  # INTENSITY REVISION (see the header): the current sprint only.
  if [ "$L_SN" = "$l_n" ] && [ "$l_int" = carry-over-single ]; then
    [ "$l_k" -le 2 ] || err "L -- INTENSITY REVISION" "s${l_n}: validation_intensity is carry-over-single with ${l_k} story file(s) in ${l_sd}/stories; Rule 8 ends carry-over-single past 2 stories: revise to full when 3 or more stories touch service code paths, otherwise to standard, with snapshot-update.sh --set validation_intensity <value> 'Sprint Context' (a .md in that directory that is not a story counts: move it out)."
    case "$L_SVAR" in
      ""|none|carry-over) ;;
      *) err "L -- INTENSITY REVISION" "s${l_n}: validation_intensity is carry-over-single on pipeline_variant ${L_SVAR}; Rule 8: carry-over-single may only be assigned to carry-over variants. Record the intensity the stories owe with snapshot-update.sh --set validation_intensity <value> 'Sprint Context'." ;;
    esac
  fi
  l_records "$l_sd"
  l_rec=0; [ -z "$L_RECS" ] || l_rec=1
  l_xd="$l_sd/shards/stories-elicitation"
  l_dir=0; l_ents=""
  if [ -d "$l_xd" ]; then
    l_dir=1
    for l_f in "$l_xd"/*; do
      [ -e "$l_f" ] || continue
      l_ents="${l_ents}${l_f##*/}${l_NL}"
    done
  fi
  l_pending=""; l_want=""
  if [ -z "$l_int" ]; then
    l_pending="no sprint-status.yaml beside ${l_sd} declares sprint ${l_n} with a validation_intensity, and pipeline-snapshot.md records none for it"
  elif [ "$l_int" = "full" ] && [ "$l_k" -ge 2 ] && [ "$l_dir" -eq 1 ]; then
    # The want set, from its owners. Absence of either sibling is never a failure (K2's rule).
    l_merge="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/merge-adversarial-shards.sh"
    l_pd="$K2_PD"   # the self-located sibling K2 and K3 resolve; never a walk up (I33)
    if [ ! -f "$l_merge" ] || [ ! -f "$l_pd" ]; then
      l_pending="merge-adversarial-shards.sh or partition-document.sh is not installed beside this validator"
    else
      mkdir -p "$AC_T/l/s$l_n/shards/stories-p1" && ln -s "$l_sd/stories" "$AC_T/l/s$l_n/stories" || {
        echo "validate-adversarial-convergence.sh: arm L could not stage the ordinal map; no verdict" >&2; exit 2; }
      ac_inproc "$l_merge" merge_main --map "$AC_T/l/s$l_n/shards/stories-p1" > "$AC_T/l-map" 2>&1; l_mrc=$?
      l_ords="$(awk -F'\t' '$1 ~ /^[0-9]+$/ { printf "%s%d", s, $1 + 0; s = " " }' "$AC_T/l-map")"
      l_nord="$(awk -F'\t' '$1 ~ /^[0-9]+$/ { n++ } END { print n + 0 }' "$AC_T/l-map")"
      if [ "$l_mrc" -ne 0 ] || [ "$l_nord" != "$l_k" ]; then
        l_pending="merge-adversarial-shards.sh --map answered rc ${l_mrc} with ${l_nord} ordinal(s) for ${l_k} stories: $(head -1 "$AC_T/l-map")"
      elif ! bash "$l_pd" --cross-groups "$l_k" > "$AC_T/l-groups" 2>/dev/null; then
        l_pending="partition-document.sh --cross-groups ${l_k} did not answer"
      else
        l_want="$l_ords $(k3_xkeys "$AC_T/l-groups")"
      fi
    fi
  elif [ "$l_k" -eq 1 ]; then
    l_want="1"
  fi
  # THE RECORDED K (see the header): a shard dir whose shard: lines record one K LARGER than today's is
  # judged against that K. Complete for it -> the named PENDING; short for it -> FAIL, never acquitted.
  # Equal or smaller: l_kuse refuses, and the plain today's-K judge below runs unchanged. Larger but a
  # current story the shards never name (l_cover): refused too, and that judge FAILs naming it.
  l_kmsg=""; l_kfail=""; l_kcov=""; L_KREC=""; L_KBAD=""
  if [ -z "$l_pending" ] && [ "$l_int" = "full" ] && [ "$l_dir" -eq 1 ]; then
    l_kparse "$l_xd"
    if l_kuse "$L_KREC" "$l_k"; then
      l_cover "$l_xd" "$l_sd/stories" "$l_n"
      if [ -n "$L_NONAMES" ]; then l_kcov="the shards name no subjects"
      elif [ -n "$L_UNCOV" ]; then l_kcov="they never name the story file(s) stories/ holds:$L_UNCOV"; fi
    fi
    if [ -z "$l_kcov" ] && l_kuse "$L_KREC" "$l_k"; then
      l_kw=""; l_ki=0
      while [ "$l_ki" -lt "$L_KREC" ]; do l_ki=$((l_ki + 1)); l_kw="$l_kw${l_kw:+ }$l_ki"; done
      if [ "$L_KREC" -ge 2 ]; then
        if [ ! -f "$K2_PD" ]; then
          l_pending="partition-document.sh is not installed beside this validator, so the cross groups of the K=${L_KREC} the shard headers record cannot be derived"
        elif ! bash "$K2_PD" --cross-groups "$L_KREC" > "$AC_T/l-kgroups" 2>/dev/null; then
          l_pending="partition-document.sh --cross-groups ${L_KREC} did not answer"
        else
          l_kw="$l_kw $(k3_xkeys "$AC_T/l-kgroups")"
        fi
      fi
      if [ -z "$l_pending" ]; then
        l_judge full "$L_KREC" "$l_kw" "$l_rec" 1 "$l_ents"
        if [ "$L_V" = PASS ]; then
          l_kmsg="stories/ changed since the elicitation: shards record K=${L_KREC}, stories/ holds ${l_k}"
        else
          l_kfail="${L_WHY}; judged against the K=${L_KREC} the shard headers record (stories/ holds ${l_k})"
        fi
      fi
    fi
  fi
  # THE DELTA (BL-733, see l_delta_owed): judged only where today's owed set was derived (full, K >= 2,
  # a base dir). A delta dir present decides the verdict -- PASS only over a base complete for its own
  # K and a delta holding exactly the owed names; absent, the owed delta is NAMED in the remedy, and
  # the full re-run is named only where no base is complete for its own K. L_KREC/L_KBAD are restored:
  # the recorded-K branch above owns them.
  l_dd="$l_sd/shards/stories-elicitation-delta-k$l_k"; l_dmode=0; l_dhint=""
  if [ -z "$l_pending" ] && [ "$l_int" = "full" ] && [ "$l_dir" -eq 1 ] && [ "$l_k" -ge 2 ] && [ -n "$l_want" ]; then
    l_ksv="$L_KREC"; l_kbsv="$L_KBAD"
    l_delta_owed "$l_xd" "$l_n" "$AC_T/l-map" "$AC_T/l-groups"
    # A delta dir decides only where a delta is owed or the base cannot be topped up; with nothing
    # owed over a complete base, the judgments above stand (the recorded-K PENDING among them).
    if [ -d "$l_dd" ] && { [ -n "$L_DBAD" ] || [ -n "$L_DU" ]; }; then
      l_dmode=1
      if [ -n "$L_DBAD" ]; then
        l_dv=FAIL; l_dwhy="(g) shards/stories-elicitation-delta-k${l_k}/ tops up a base that is not a complete elicitation: ${L_DBAD}"
      else
        l_delta_judge "$l_dd" "$l_n" "$l_k"; l_dv="$L_V"; l_dwhy="$L_WHY"
      fi
    elif [ -z "$L_DBAD" ] && [ -n "$L_DU" ]; then
      l_dhint="stories:${L_DU}; cross:${L_DX}"
    fi
    L_KREC="$l_ksv"; L_KBAD="$l_kbsv"
  fi
  if [ "$l_dmode" -eq 1 ]; then l_kmsg=""; l_kfail=""; fi
  if [ -n "$l_pending" ]; then
    echo "PENDING (L -- ELICITATION): ${l_term}: the stories elicitation of s${l_n} could not be judged: ${l_pending}."
  elif [ -n "$l_kmsg" ]; then
    echo "PENDING (L -- ELICITATION): ${l_term}: s${l_n}: ${l_kmsg};"
    echo "      shards/stories-elicitation/ holds exactly the set owed at K=${L_KREC}, so it is not judged against today's stories/."
  else
    if [ "$l_dmode" -eq 1 ]; then
      L_V="$l_dv"; L_WHY="$l_dwhy"
    elif [ -n "$l_kfail" ]; then
      L_V="FAIL"; L_WHY="$l_kfail"
    else
      l_judge "$l_int" "$l_k" "$l_want" "$l_rec" "$l_dir" "$l_ents"
      if [ "$L_V" = FAIL ] && [ -n "$L_KREC" ] && [ "$L_KREC" -lt "$l_k" ]; then
        L_WHY="${L_WHY}; shards record K=${L_KREC}, fewer than the ${l_k} stories/ holds"
      fi
      # A larger K the subjects do not vouch for is never a pass: a dir that happens to fit today's K
      # while its shards record a larger one, naming none of today's stories, FAILs on that alone.
      if [ -n "$l_kcov" ]; then
        if [ "$L_V" = FAIL ]; then L_WHY="${L_WHY}; shards record K=${L_KREC}, but ${l_kcov}"
        else L_V="FAIL"; L_WHY="shards record K=${L_KREC}, but ${l_kcov}"; fi
      fi
      if [ -n "$L_KBAD" ]; then
        if [ "$L_V" = PASS ]; then L_WHY="$L_KBAD"; else L_WHY="${L_WHY}; ${L_KBAD}"; fi
        L_V="FAIL"
      fi
    fi
    case "$L_V" in
      PASS|NOT-OWED)
        echo "OK (L -- ELICITATION): ${l_term}: s${l_n} ${L_V} -- ${L_WHY} (${l_k} stories, intensity ${l_int} from ${l_int_src})." ;;
      UNJUDGED)
        echo "PENDING (L -- ELICITATION): ${l_term}: the stories elicitation of s${l_n} could not be judged: ${L_WHY} (${l_int_src})." ;;
      FAIL)
        # The ERA. The earliest ISO invoked_at across the record(s) and shard files; owed-absent
        # dates by the series' first pass.
        l_at=""
        l_files=""
        for l_r in $L_RECS; do l_files="$l_files$l_sd/$l_r$l_NL"; done
        if [ "$l_dir" -eq 1 ]; then
          for l_f in "$l_xd"/*.md; do [ -f "$l_f" ] && l_files="$l_files$l_f$l_NL"; done
        fi
        if [ -n "$l_files" ]; then
          : > "$AC_T/l-at"
          while IFS= read -r l_f; do
            [ -n "$l_f" ] && block_field "$l_f" invoked_at >> "$AC_T/l-at"
          done <<< "$l_files"
          l_at="$(awk '$1 ~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]/ { if (m == "" || $1 < m) m = $1 } END { print m }' "$AC_T/l-at")"
          l_at_from="the elicitation's earliest invoked_at"
        else
          l_at="${P_AT[0]:-}"; l_at_from="the series' first pass ${P_FILE[0]##*/}"
        fi
        l_root=""; l_w="$l_sd"
        while [ -n "$l_w" ]; do
          if [ -f "$l_w/.claude/.ai-dlc-version" ]; then l_root="$l_w"; break; fi
          l_w="${l_w%/*}"
        done
        l_stamp=""; l_era=""
        case "$l_at" in
          [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]*) l_atok=1 ;;
          *) l_atok=0 ;;
        esac
        # THE ERA KEY DEGRADES TO PENDING, NAMED, never to FAIL and never to a silent PASS. In this
        # order, because each later test needs what the earlier one established: a root to read,
        # a history that can hold the first stamp (STAMP_WHY), a date to look the stamp up at,
        # and a stamp present at that date.
        if [ -z "$l_root" ]; then
          l_era="stamp absent -- no directory above ${l_sd} carries .claude/.ai-dlc-version, so no install history can be read"
        else
          stamp_log "$l_root"
          if [ -n "$STAMP_WHY" ]; then
            l_era="$STAMP_WHY"
          elif [ "$l_atok" -eq 0 ]; then
            l_era="undated -- ${l_at_from} carries no ISO 8601 UTC invoked_at ('${l_at}')"
          elif [ -z "$(awk -v at="$l_at" '/^C [0-9][0-9][0-9][0-9]-/ && $2 <= at { print "y"; exit }' "$STAMP_LOG")" ]; then
            l_era="stamp absent -- no commit in ${l_root} at or before ${l_at} (${l_at_from}) carries .claude/.ai-dlc-version"
          else
            l_stamp="$(K_RELEASE="$L_RELEASE" k_stamp_parse < "$STAMP_LOG")"
          fi
        fi
        if [ -n "$l_era" ]; then
          echo "PENDING (L -- ELICITATION): era unknown -- ${l_era}: ${l_term}: s${l_n}: ${L_WHY};"
          echo "      the record cannot be dated against the ${L_RELEASE} install, so today's rule is not applied to it."
        elif [ -z "$l_stamp" ]; then
          echo "PENDING (L -- ELICITATION): ${l_term}: s${l_n}: ${L_WHY};"
          echo "      no commit in ${l_root} stamps .claude/.ai-dlc-version at ${L_RELEASE} or later -- not owed yet."
        elif [[ "$l_at" < "$l_stamp" ]]; then
          echo "PENDING (L -- ELICITATION): ${l_term}: s${l_n}: ${L_WHY};"
          echo "      the elicitation is dated ${l_at} (${l_at_from}), before ${L_RELEASE} was stamped (${l_stamp}). Judged by its era's rule: legal then."
        elif [ -n "$l_dhint" ] || [ "$l_dmode" -eq 1 ]; then
          # THE DELTA REMEDY (BL-733): the base is complete for its own K, so only the stories no
          # ordinal shard names and the cross groups holding one of them are owed.
          if [ -z "$l_dhint" ]; then l_dhint="stories:${L_DU:- none}; cross:${L_DX}"; fi
          err "L -- ELICITATION" "s${l_n}'s stories elicitation over ${l_k} stories is not the sharded shape: ${L_WHY}.
      It is dated ${l_at} (${l_at_from}), after ${L_RELEASE} was stamped (${l_stamp}), so
      _gate-procedures.md validation-cycle item 2 binds it. shards/stories-elicitation/ is complete
      for the K it was elicited at, so ONLY THE DELTA is owed -- ${l_dhint} -- one adversary per
      owed story writing s${l_n}/shards/stories-elicitation-delta-k${l_k}/<story-basename>.md and ONE
      cross-story adversary writing cross.md there, each briefed at shard: <i>/${l_k}. Elicit the
      delta (item 2, the delta clause) before this gate."
        else
          err "L -- ELICITATION" "s${l_n}'s stories elicitation over ${l_k} stories is not the sharded shape: ${L_WHY}.
      It is dated ${l_at} (${l_at_from}), after ${L_RELEASE} was stamped (${l_stamp}), so
      _gate-procedures.md validation-cycle item 2 binds it: one adversary per story ordinal
      (scripts/ai-dlc/merge-adversarial-shards.sh --map) plus ONE cross-story adversary briefed with
      every ordinal, each writing s${l_n}/shards/stories-elicitation/<ordinal>.md or cross.md (the
      complete cross-<g>.md set of --cross-groups <K> is accepted too); one story is ONE adversary at
      shard: 1/1 writing 01.md. No shard dir complete for its own K exists to top up with a delta,
      so re-run the elicitation in that shape before this gate."
        fi ;;
    esac
  fi
fi

# =============================================================================
# H. REPAIR-RECORD -- the repair between two passes was delegated and recorded.
# =============================================================================
# GATE ONLY -- never in --cycle-state. A running cycle may sit between a repair
# and the record's write; only at the gate is the record owed. (Same reason arm D
# is gate-only: firing on a healthy in-progress state pauses the pipeline on
# compliance.)
#
# Rule 28 / carry-over-evaluation.md §3a: a repair is the remediator's job --
# "the lead does not repair the artifact itself" -- delivered as ONE repair record
# per pass at `<dir>/s<N>-<artifact>-repair-p<M>.md`, which the next pass verifies
# against. The record is EXCLUDED from the pass series above (the `*-repair-p*`
# exclusion) so it never collides with a pass number -- and that exclusion meant
# nothing, until here, asserted it EXISTS. A lead that repairs inline and writes no
# record produces a pass series byte-identical to a delegated one: the findings fall
# either way, and arms A-G pass over it. That is the S295 defect.
#
# WHAT THIS PROVES, AND WHAT IT DOES NOT. Arm H proves a STRUCTURED repair record
# exists for every pass whose findings a later pass verified as repaired. It does
# NOT prove a `remediator` subagent, rather than the lead, authored it: a subagent's
# context leaves no transcript on disk, the sibling --cite predicate is operator-only,
# and the provenance tool_use_id is shape-only. Existence + structure is the honest
# floor and it is what separates "repaired inline, no record" from "delegated";
# authorship attribution is a separate, later mechanism.
#
# Minimum mechanism (Rule 26(c)).
#   Failure caught: the lead repairs a planning artifact inline, from its compacted
#     summary -- the exact context-saturation failure the remediator role exists to
#     end -- and writes no record. Measured on the reference consumer's S295
#     carry-over cycle: the lead repaired passes 1 and 2 itself, no record was written
#     for either, and the violation surfaced only when pass 3 went looking for the
#     record it was contracted to verify against.
#   False-positive cost: one directory glob + a three-field structure grep per pass
#     whose findings demonstrably FELL. A delegated cycle always leaves the record on
#     disk (remediator.md contract; Rule 20 "the file is the deliverable"), so a
#     compliant cycle pays nothing.
#   Removal condition: retire when the `remediator` role is retired under its own
#     condition (two consecutive sprints of clean inline repair) -- with no delegation
#     boundary left, arm H protects nothing.
#
# THE FIELD READER (v0.355.0). One label, optionally wrapped in the emphasis markdown
# puts on a field name, anchored to the start of the line, colon immediately after.
#
#   accepts:  `- disposition:`  `- **disposition:**`  `  _edit:_`  '`derivation:`'
#   rejects:  `- **edit sites:**`   `- derivation (a qualifier):`
#             `### Derivation 1 — ...`   any prose line containing the word
#
# THE ANCHOR IS WHAT KEEPS THIS ARM ABLE TO FIRE, not the tightness of the class. A
# sentence mentioning "derivation" mid-line cannot match at any width of wrapper, and a
# RENAMED field does not match either -- which is the whole boundary, and it is the one
# `repair-record-off-label` in check-24 holds. Widening far enough to admit `edit sites:`
# would require a predicate that also matches ordinary prose, and an arm H that cannot
# fire reads exactly like one that passed.
#
# Measured on the reference consumer at 0.354.0, before this widened: 74 repair records,
# 37 read UNSTRUCTURED, and 35 of those 37 carry all three fields in plain sight. The
# taught template in `core/team-roles/remediator.md` writes the labels unbolded and this
# reader read exactly that form, so the teaching and the checker agreed with each other
# and disagreed with every record actually written. Arm H fired on 10 of 46 live series;
# after this, 5 -- and those 5 are the control that it still fires.
#
# BOUND TO THE TAUGHT FORM. `core/team-roles/remediator.md` states that the gate reads
# these labels literally, and `check-24-adversarial-convergence/run.sh` EVALS the one-line
# definition below out of this file and applies it to the three field lines it extracts
# from that one. It runs this code, not a copy of it, so the two cannot drift and no
# re-transcribed regex can be wrong in the fixture and right here. Two consequences:
# keep the definition on ONE line beginning `repair_field() {`, and keep the body
# single-quoted so the source text is what grep receives.
#   $1 field label   $2 candidate file
repair_field() { grep -qE '^[[:space:]-]*([*_`]{1,2})?'"$1"'([*_`]{1,2})?:' "$2"; }

# THE RECORD IS NAMED BY ITS SERIES, NOT BY ITS SUFFIX. The glob this arm read until H_RELEASE,
# `<dir>/*-repair-p<M>.md`, is satisfied by ANY record for pass number M in the directory -- a
# party-round repair, a gate repair, another series' repair -- so a series whose own repair was
# done inline passed on a neighbour's record. The name `_gate-procedures.md` and
# `join-remediator-shards.sh` write is `<artifact>-repair-p<M>.md` beside
# `<artifact>-adversarial-p<M>.md`, and that exact name is what is owed now.
#
#   stem      the pass file's basename up to the LAST `pass<N>`/`p<N>` token -- the token
#             `order_key` numbers the pass by -- with the trailing `-` and one trailing
#             `-adversarial` dropped: `prd-adversarial-p3` -> `prd`,
#             `s289-rr-adversarial-pass4-verification` -> `s289-rr`. Fork-free (`h_stem`).
#   owed      `<dir>/<stem>-repair-p<M>.md`, read with the same three-field reader.
#   FOREIGN   the owed record is absent or unstructured AND a structured record of another name
#             satisfies the old glob -- the one case the old arm passed and this one does not.
#             FAIL when the series' FIRST pass is at or after the first commit stamping
#             `.claude/.ai-dlc-version` at H_RELEASE or later (`k_stamp_parse`, K_RELEASE
#             rebound, the history read once per root by `stamp_log`); PENDING, printed and
#             never counted, otherwise -- no root, no git, no such stamp, a first pass opened
#             before it, or a first `invoked_at` that is not ISO 8601 UTC.
#   unchanged every case the old glob FAILED still fails with its old message, and an owed
#             record that is structured passes. Nothing the old arm refused is acquitted here.
#
# FALSE-POSITIVE SET, and how it reached zero: on the reference consumer as pulled, the series
# satisfied only by a differently-named record are all legacy -- no commit there stamps
# H_RELEASE -- so every one reads PENDING and none fails. The stamp keyed on the series' FIRST
# pass is the whole narrowing, as it is for K, K2 and J2. The cost is paid only on the FOREIGN
# case: a compliant series reads one file and never globs, probes, walks or forks git.
H_RELEASE="0.733.0"
h_stem() {  # $1 pass file -> H_STEM (empty when the name carries no pass number)
  local b="${1##*/}"
  b="${b%.md}"
  H_STEM=""
  [[ "$b" =~ $H_STEM_RE ]] || return 0
  b="${BASH_REMATCH[1]}"
  b="${b%-}"
  H_STEM="${b%-adversarial}"
}
H_STEM_RE='^(.*)(pass|p)[0-9]+'
H_GATE=""   # unset until the first FOREIGN case asks: owed | pending-<reason>
h_gate() {  # -> H_GATE, H_GATE_MSG; the stamp is read once per run
  [ -n "$H_GATE" ] && return 0
  local h_root="" h_walk h_at="${P_AT[0]:-}" h_stamp=""
  h_walk="$(cd "$(dirname "${P_FILE[0]}")" 2>/dev/null && pwd)"
  while [ -n "$h_walk" ]; do
    if [ -f "$h_walk/.claude/.ai-dlc-version" ]; then h_root="$h_walk"; break; fi
    h_walk="${h_walk%/*}"
  done
  if [ -n "$h_root" ]; then
    stamp_log "$h_root"
    h_stamp="$(K_RELEASE="$H_RELEASE" k_stamp_parse < "$STAMP_LOG")"
  fi
  case "$h_at" in
    [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) h_atok=1 ;;
    *) h_atok=0 ;;
  esac
  if [ -z "$h_stamp" ]; then
    H_GATE=pending
    H_GATE_MSG="no commit${h_root:+ in $h_root} stamps .claude/.ai-dlc-version at ${H_RELEASE} or later -- not owed yet."
  elif [ "$h_atok" -eq 0 ]; then
    H_GATE=pending
    H_GATE_MSG="the series' first pass $(basename "${P_FILE[0]}") has no ISO 8601 UTC invoked_at ('${h_at}') to date against ${h_stamp}."
  elif [[ "$h_at" < "$h_stamp" ]]; then
    H_GATE=pending
    H_GATE_MSG="the series opened ($(basename "${P_FILE[0]}"), ${h_at}) before ${H_RELEASE} was stamped (${h_stamp}). Legacy series."
  else
    H_GATE=owed
    H_GATE_MSG="the series opened (${h_at}) after ${H_RELEASE} was stamped (${h_stamp})"
  fi
}

h_n="$N"; ac_on H || h_n=0
for ((h = 0; h + 1 < h_n; h++)); do
  # A verification pass after a RESOLUTION is arm F's business, not a repair pass.
  [ -n "${P_RESOLVES[$((h + 1))]:-}" ] && continue
  # A divergent pass is owned by arms C/D/F: its "repair" is the injected defect, and
  # requiring a clean repair record there would double-report the divergence.
  [ "${P_VERDICT[$h]}" = "DIVERGENT_HARD_BLOCK" ] && continue

  c0="${P_CRIT[$h]:-}"; m0="${P_MAJOR[$h]:-}"
  c1="${P_CRIT[$((h + 1))]:-}"; m1="${P_MAJOR[$((h + 1))]:-}"
  # Unparseable counts already failed arm A; without them had/fell is undefined -- skip.
  { [ -n "$c0" ] && [ -n "$m0" ] && [ -n "$c1" ] && [ -n "$m1" ]; } || continue

  # A repair is PROVABLE only when this pass had findings and the next reports fewer
  # (an edit closed them). No fall => no proof a repair landed here: a plateau is arm
  # E's, a rise is arm C's. Fire only on the provable case -- the conservative floor
  # keeps arm H off cycles where nothing can be shown to have been repaired.
  had=0; { [ "$c0" -gt 0 ] || [ "$m0" -gt 0 ]; } && had=1
  fell=0; { [ "$c1" -lt "$c0" ] || [ "$m1" -lt "$m0" ]; } && fell=1
  { [ "$had" -eq 1 ] && [ "$fell" -eq 1 ]; } || continue

  M="${P_NUM[$h]:-}"
  [ -n "$M" ] || continue   # an unorderable pass already failed the ORDER check
  dir="$(dirname "${P_FILE[$h]}")"

  # The OWED record first: a structured `<stem>-repair-p<M>.md` settles the pass with no glob.
  h_stem "${P_FILE[$h]}"
  h_own="$dir/${H_STEM}-repair-p${M}.md"
  rec=""; rec_unstructured=""; h_foreign=""
  if [ -n "$H_STEM" ] && [ -f "$h_own" ] && [ -s "$h_own" ] && repair_field disposition "$h_own" \
     && repair_field edit "$h_own" && repair_field derivation "$h_own"; then
    rec="$h_own"
  else
    for cand in "$dir"/*-repair-p"$M".md; do
      [ -f "$cand" ] && [ -s "$cand" ] || continue
      # Structured per remediator.md: at least one finding block carrying a disposition,
      # an edit site, and a derivation line. An empty or narrative-only file fails.
      if repair_field disposition "$cand" \
         && repair_field edit "$cand" \
         && repair_field derivation "$cand"; then
        rec="$cand"; break
      fi
      rec_unstructured="$cand"
    done
    # Only a structured record of ANOTHER name reaches here with rec set: the FOREIGN case.
    [ -n "$rec" ] && h_foreign="$rec"
  fi

  if [ -n "$h_foreign" ]; then
    h_gate
    h_want="${H_STEM:+${H_STEM}-repair-p${M}.md}"
    if [ "$H_GATE" = owed ]; then
      # A record under this series' stem but not the owed name (`<stem>-adversarial-repair-p<M>`)
      # is most likely this series' own record misnamed; any other name is most likely another
      # repair's. The remedy differs, so the message says which -- and never asserts ownership.
      case "$(basename "$h_foreign")" in
        # A lane round's record (BL-716) is written beside round one's by the lane join; it stands
        # in for nothing and must never be renamed onto the owed path, whose record is what is missing.
        "${H_STEM:-.}"-serial-repair-p*) h_fix="It is a lane round's record, which the lane join writes AFTER round one's: do not rename it. The missing record is round one's own, ${h_want:-<stem>-repair-p$M.md}, which the round-one join writes; write or re-join it there." ;;
        "${H_STEM:-.}"-*) h_fix="If it records THIS series' repair, rename it to the owed path; otherwise write this series' own record there." ;;
        *) h_fix="Its name does not carry this series' stem, so it is most likely another repair's -- another series, a party or elicitation round, or a gate repair. Write this series' own record at the owed path; do not rename a record that belongs to a different repair." ;;
      esac
      err "H -- REPAIR-RECORD" "$(basename "${P_FILE[$h]}")'s findings were repaired before
      $(basename "${P_FILE[$((h + 1))]}") (fell ${c0}C/${m0}M -> ${c1}C/${m1}M), and the record
      this series owes, $dir/${h_want:-<stem>-repair-p$M.md}, is $( [ -f "$h_own" ] && echo 'not a structured record' || echo 'absent').
      The only structured record for pass $M is $(basename "$h_foreign"), which is not this
      series' prescribed name. A record is matched to its series by NAME:
      <artifact>-repair-p<M>.md beside <artifact>-adversarial-p<M>.md (_gate-procedures.md,
      Adversarial repair dispatch; join-remediator-shards.sh writes that name).
      ${H_GATE_MSG}, so the exact name is owed.
      ${h_fix}"
    else
      echo "PENDING (H -- REPAIR-RECORD): $(basename "${P_FILE[$h]}") is satisfied only by $(basename "$h_foreign"), not by"
      echo "      ${h_want:-<stem>-repair-p$M.md} -- ${H_GATE_MSG}"
    fi
  elif [ -n "$rec" ]; then
    :   # delegated and recorded -- nothing owed
  elif [ -n "$rec_unstructured" ]; then
    err "H -- REPAIR-RECORD" "$(basename "${P_FILE[$((h + 1))]}") verifies a repair of
      $(basename "${P_FILE[$h]}") (findings fell ${c0}C/${m0}M -> ${c1}C/${m1}M), and a repair
      record exists at $rec_unstructured but is not a structured record: it lacks one of
      'disposition:', 'edit:', 'derivation:' (remediator.md).

      THE LABEL IS READ LITERALLY, so check the label before you check whether the field is
      there. Each of the three must open a line, with the colon immediately after it:

        - disposition: repaired          - **disposition:** repaired      <- both read
        - edit: <file:line>              - **edit:** <file:line>
        - derivation:                    - **derivation:**

      Emphasis around the label is fine (\`**\`, \`_\`, backticks). RENAMING the field is not,
      and these are the forms that get written by accident:

        - **edit sites:** ...                  -> the label is 'edit', not 'edit sites'
        - derivation (why this matters): ...   -> move the qualifier after the colon
        ### Derivation 1 — ...                 -> a heading is not the field; add the line

      A repair record written from a compacted summary reads like prose; a remediator's
      record derives every claim it asserts."
  else
    err "H -- REPAIR-RECORD" "$(basename "${P_FILE[$h]}")'s findings were repaired before
      $(basename "${P_FILE[$((h + 1))]}") (fell ${c0}C/${m0}M -> ${c1}C/${m1}M), but no repair
      record $dir/*-repair-p$M.md exists.
      carry-over-evaluation.md §3a: 'the lead does not repair the artifact itself' -- a
      dispatched remediator writes the record the next pass verifies against (a file-sharded
      repair: the one record join-remediator-shards.sh writes). A missing record is
      the lead having repaired inline; the pass series alone cannot tell that from a delegated
      repair, which is why this arm reads the record, not the series."
  fi
done

# =============================================================================
# J2. TERMINAL DRIFT -- the file the terminal MET pass notarized moved, and nothing says how.
# =============================================================================
# GATE ONLY, like K, K2 and H: --cycle-state has exited above, and this arm reads git.
#
# Arm J sees a re-open only when a LATER PASS runs over moved bytes. An artifact edited after
# its series stamped EXIT_CONDITION_MET, with no later pass, broke no gate: the gate read the
# pass file and never the artifact. Measured on the reference consumer, two sprints running --
# a SPEC.md moved after MET through an out-of-band residue repair, and another moved twice
# through a gate repair and a re-derive -- each disclosed in prose nothing reads.
#
#   subject    the TERMINAL pass, `$LAST_FILE`, when it stamps EXIT_CONDITION_MET; its
#              `artifact:` resolves (k2_resolve_file) to ONE regular file; its `artifact_sha:` is
#              ONE sha256; and the file is a SPEC.md or lives under `planning-artifacts/s<N>/`.
#   PASS       the file's sha256 on disk equals the notarized sha; or a CHAIN of repair links
#              runs from the notarized sha to the disk sha. A link is any `*-repair-p*.md` in the
#              pass directory whose `artifact:` resolves to the same file, whose
#              `artifact_sha_before:` / `artifact_sha_after:` are each one sha256, and which is
#              structured for arm H (disposition, edit, derivation). Each link's before is the
#              previous link's after. A record's FIRST triple is its link; when those do not complete the
#              chain, the walk is repeated with every LATER triple whose own segment is structured
#              (j2_segments), identity and repeated pairs dropped.
#   FAIL       no complete chain; or two links share the before the walk stands on (a fork --
#              both are named). The series' FIRST pass is at or after the first commit stamping
#              `.claude/.ai-dlc-version` at J2_RELEASE or later (`k_stamp_parse`, K_RELEASE
#              rebound, the history read once per root by `stamp_log`).
#   PENDING    printed, never counted: no such stamp, no git work tree, a first pass opened
#              before the stamp, or a first `invoked_at` that is not ISO 8601 UTC.
#
# THE REMEDY FOR A SCOPE CHANGE IS A RE-OPEN, NOT A LINK. One REOPEN_AFTER_MET record from the
# notarized sha to the disk sha plus ONE verify pass in this series makes the verify pass
# terminal; its sha is the disk sha, this arm is quiet, and arm J owns the record.
#
# THE REQUIREMENTS SUBJECT, PER STEM (J2S_RELEASE). When the terminal MET pass's `artifact:`
# resolves to its own sprint's `s<N>/requirements-subject.md` and `artifact_sha:` is a
# `<stem>=<sha>` list, every manifest stem that j2_in_subject admits (the SPEC.md and
# `s<N>/architecture-impact.md`), whose notarized token is one sha256 and whose disk bytes differ
# from it, needs its own complete chain, walked by j2_walk. Unchanged stems are not judged. A
# link is an ENTRY of any `*repair*.md` in the pass directory structured for arm H -- the glob is
# widened here only, so the reference consumer's `requirements-repair-adv-p<M>.md` and
# `requirements-repair-el.md` count; the single-file glob above is unchanged. An entry naming the
# manifest contributes the stem's pair from its two lists (`join-remediator-shards.sh --subject`
# writes them); an entry naming the stem's file contributes its one pair (a per-file triple, or
# the serial remediator's appended triple). `repair_entries` reads EVERY entry of a record --
# `repair_value` stops at the first, which on the consumer's three-triple records would hand
# every stem the `prd.md` pair. Identity links (x -> x, the join's unchanged stems) and repeated
# pairs are dropped before the walk, or an unchanged stem beside a real link reads as a fork.
# Same PENDING ladder as above, keyed on J2S_RELEASE. FAIL names each stem.
#   NARROWING, recorded as residue: `prd.md` and the product brief are NOT judged, as above,
#   although the manifest names them. The architecture step's Rule 25(a) consolidation rewrites
#   `prd.md` mid-sprint, legitimately and with no repair record -- measured on the reference
#   consumer: sprint 317's prd moved after its requirements series met, in commit bdbfd63e. A
#   later-sprint bound was considered and dropped: Check 24 sweeps only the current sprint, so a
#   sprint whose successor exists is never re-judged and the bound could never decide anything.
#   FALSE-POSITIVE SET: the reference consumer holds no subject manifest, so no series reaches
#   this branch (0). On a CONSTRUCTED population -- sprint 317's requirements series with its
#   terminal pass re-pointed at a seeded manifest over the four files as notarized -- the moved
#   stems are SPEC.md and architecture-impact.md; the consumer's per-file triples chain both
#   (or the series predates the stamp), and the prd, which moved with no record, is the narrowing.
#
# RESIDUE, stated so it is not read as coverage: cumulative documents -- `prd.md`,
# `product-brief.md`, `docs/architecture.md` -- are edited by every sprint and are not in the
# subject; a comma list in `artifact:` resolves to no file; a directory is arm K's. None of
# those is judged, the subject manifest's cumulative stems included. A repair link is existence +
# structure: a repair record written for what was really a scope change is a false statement
# this arm cannot see, and a pass file's `artifact_sha` can be rewritten by whoever writes it.
#
# FALSE-POSITIVE SET, and how it reached zero, measured over the reference consumer's three
# latest sprints (eleven terminal series). Unnarrowed, every single-file series whose artifact
# moved after MET fires -- five. Three narrowings: the CUMULATIVE-DOC exclusion (one of the five
# is `docs/architecture.md`); REPAIR-LINK acceptance (each of the remaining four has a repair
# record that, carrying the two sha fields remediator.md now teaches, is the link); and the
# STAMP keyed on the series' FIRST pass -- no commit there stamps J2_RELEASE, so every candidate
# is PENDING and none fails.
J2_RELEASE="0.669.0"
J2S_RELEASE="0.738.0"
# A STORY SPLIT IS A SCOPE CHANGE FOR THE TEST STRATEGY (BL-736, operator ruling batch 238). When the
# single-file walk above reaches the disk sha over a `test-strategy.md`, the chain's two ENDPOINTS --
# the notarized bytes and the disk bytes -- are compared by the STORY-ID SET the strategy maps tests
# to; intermediate links are never committed, so only the endpoints are read. A different set is a
# scope change, which item 1's repair path does not carry: it needs ONE REOPEN_AFTER_MET record and
# ONE verify pass, whose terminal sha is the disk sha (and then this arm never runs).
#   THE SET is the STORY COLUMN of each mapping row (found by header name, at j2t_ids), id DOTTED
#   (`2.3`, `2.3a`) -- never a whole-file scan: the row ids keep `ST319-2.3-01` after a split, so a
#   whole-file set reads a merge back to 2.3 as unchanged. Measured on the reference consumer's s319
#   strategy: 19 ids at fb1161c0e, 21 at 765de28f0 (+2.3a +2.3b).
#   THE NOTARIZED BYTES are recovered from git by CONTENT: the notarized sha is a sha256 and the
#   repository may be sha1, so `--find-object` cannot resolve it; every committed version of the path
#   (`git log --all`) is hashed until one matches. None matches, or either side maps no row: PENDING,
#   named -- never FAIL (a pre-migration state must not wedge live work) and never "unchanged".
#   THE ERA is J2T_RELEASE on the J2 ladder, keyed on the series' first pass, so a series that
#   followed the old item 1 is PENDING, not retroactively failed.
#   SCOPE: test-strategy.md only -- that is the ruling's subject; no other artifact is judged here.
J2T_RELEASE="0.913.0"
# $1 file -> the sorted story-id set of its mapping rows' story column, one per line.
#   THE STORY COLUMN is found BY HEADER NAME (BL-1175 item 21): the header row above a table's
#   separator names a cell `story` or `story id` (any case), and each `| ST<N>-... |` row of that
#   table yields that cell. A table with no such header cell yields nothing. The id is the dotted
#   form, a sprint prefix `S<N>-` stripped (`S323-1.1` reads `1.1`), so the strategy-rows.sh table
#   `| Strategy id | Case | Story id |`, the two-column `| Strategy id | Story id |` and the older
#   `| id | story | ... |` read alike.
#   A TABLE WITH NO STORY COLUMN takes its story from the governing `#+ Story <dotted>` heading (the first
#   dotted id on the heading; any other heading resets it), and its rows are `S<N>-<d>.<d>-..` /
#   `S<d>.<d>-..` / `ST<N>-..` ids (s320 `S1.1-AC1`, s322 `S322-1.1-AC1`).
j2t_ids() {
  awk 'function trim(s) { sub(/^[ \t]+/, "", s); sub(/[ \t]+$/, "", s); return s }
       !/^\|/ {
         col = 0; prev = ""
         if (/^#+[ \t]/) {
           hs = ""
           if (match($0, /[Ss]tory[ \t]+[0-9]+\.[0-9]+[a-z]?/)) { hs = substr($0, RSTART, RLENGTH); sub(/^[Ss]tory[ \t]+/, "", hs) } }
         next }
       /^\|[ \t:|-]*-[ \t:|-]*$/ {
         col = 0; n = split(prev, h, "|")
         for (i = 2; i < n; i++) { t = tolower(trim(h[i])); if (t == "story" || t == "story id") { col = i; break } }
         prev = ""; next }
       { prev = $0 }
       /^\|[ \t]*`?S(T?[0-9]+-)?[0-9]/ {
         if (col == 0) { if (hs != "") print hs; next }
         n = split($0, c, "|"); if (col >= n) next
         v = trim(c[col]); sub(/^S[0-9]+-/, "", v)
         if (v ~ /^[0-9]+\.[0-9]+[a-z]?$/) print v }' "$1" | sort -u
}
j2_in_subject() {  # $1 resolved file -> 0 when it is a sprint-scoped single artifact
  case "$1" in
    */SPEC.md|SPEC.md) return 0 ;;
    */planning-artifacts/s[0-9]*/*) return 0 ;;
  esac
  return 1
}
j2_is_sha() {  # $1 value -> 0 when it is exactly one sha256
  [ "${#1}" -eq 64 ] || return 1
  case "$1" in *[!0-9a-fA-F]*) return 1 ;; esac
  return 0
}
# The VALUE of a repair-record field, read with the emphasis tolerance repair_field has: the
# label opens the line, optionally wrapped in `*`, `_` or backticks, colon immediately after.
# Prints the first token of the value with emphasis and backticks removed. `artifact` does not
# read `artifact_sha_before:` -- the colon must follow the label.
repair_value() {  # $1 label  $2 file
  awk -v l="$1" '
    { if (match($0, "^[[:space:]-]*[*_`]?[*_`]?" l "[*_`]?[*_`]?:")) {
        v = substr($0, RSTART + RLENGTH)
        sub(/^[*_`]+[[:space:]]+/, "", v); sub(/^[[:space:]]+/, "", v); gsub(/[`*]/, "", v)
        sub(/[[:space:]].*$/, "", v); print v; exit } }' "$2"
}
# THE CHAIN WALK. $1 start sha  $2 target sha  $3 links file (`<before>\t<after>\t<record>`).
# Sets J2_END to complete | incomplete | fork, and J2_FORK to the records of the two forking
# triples (one record named twice when it carries both).
j2_walk() {
  local cur="$1" steps=0 hits next first b a r
  J2_END=incomplete; J2_FORK=""
  while [ "$steps" -lt 64 ]; do
    if [ "$cur" = "$2" ]; then J2_END=complete; return 0; fi
    hits=0; next=""; first=""
    while IFS="$(printf '\t')" read -r b a r; do
      [ -n "$b" ] && [ "$b" = "$cur" ] || continue
      hits=$((hits + 1))
      if [ -z "$first" ]; then first="$r"; next="$a"; else J2_FORK="$first $r"; fi
    done < "$3"
    if [ "$hits" -ge 2 ]; then J2_END=fork; return 0; fi
    [ "$hits" -eq 1 ] || return 0
    cur="$next"
    steps=$((steps + 1))
  done
}

# THE SUBJECT'S LINKS (J2S_RELEASE). A requirements repair record carries SEVERAL entries: the
# join's subject form (`artifact:` = the manifest, each sha line a `<stem>=<sha>` list), and per-file
# triples (`artifact:` = one subject file, one sha each) -- the reference consumer's records carry
# three per-file triples apiece, and the serial cross-part remediator appends its own triple after
# the join's. `repair_value` reads the FIRST label and stops, so it would hand every stem the first
# triple's shas. This reader emits EVERY entry, in order: `<artifact>\t<before>\t<after>`, an entry
# opening at each `artifact:` label (same emphasis tolerance and line anchor as repair_value), the
# sha values kept WHOLE so a list survives. No apostrophe may appear in the awk text below.
repair_entries() {  # $1 file
  awk -v sep="$PAIR_SEP" '
    function val(  v) { v = substr($0, RSTART + RLENGTH); sub(/^[*_`]+[[:space:]]+/, "", v)
      gsub(/[`*]/, "", v); sub(/^[[:space:]]+/, "", v); sub(/[[:space:]]+$/, "", v); return v }
    function low(v,  n, i, t, o) { n = split(v, t, /[[:space:]]+/); o = ""
      for (i = 1; i <= n; i++) { if (t[i] == "") continue; e = match(t[i], sep)
        t[i] = e ? substr(t[i], 1, e) tolower(substr(t[i], e + 1)) : tolower(t[i]); o = o (o == "" ? "" : " ") t[i] }
      return o }
    function flush() { if (a != "") printf "%s\t%s\t%s\n", a, b, f; a = ""; b = ""; f = "" }
    match($0, /^[[:space:]-]*[*_`]?[*_`]?artifact[*_`]?[*_`]?:/) { flush(); a = val(); sub(/[[:space:]].*$/, "", a); next }
    match($0, /^[[:space:]-]*[*_`]?[*_`]?artifact_sha_before[*_`]?[*_`]?:/) { if (a != "" && b == "") b = low(val()); next }
    match($0, /^[[:space:]-]*[*_`]?[*_`]?artifact_sha_after[*_`]?[*_`]?:/) { if (a != "" && f == "") f = low(val()); next }
    END { flush() }' "$1"
}
# THE LATER TRIPLES of a single-file record (arm J2's second walk). Prints the triple lines of every entry
# of $1 whose OWN segment -- its `artifact:` line up to the next one -- carries disposition, edit and
# derivation. Lines inside a code fence are a quotation and are not read. repair_entries reads the output.
# No apostrophe may appear in the awk text below.
j2_segments() {  # $1 record
  awk '
    function lab(k) { return match($0, "^[[:space:]-]*[*_`]?[*_`]?" k "[*_`]?[*_`]?:") }
    function flush() { if (d && e && v) printf "%s", s; s = ""; d = e = v = 0 }
    /^[[:space:]]*(```|~~~)/ { fence = !fence; next }
    fence { next }
    lab("artifact") { flush(); s = $0 "\n"; next }
    lab("artifact_sha_before") || lab("artifact_sha_after") { s = s $0 "\n"; next }
    lab("disposition") { d = 1 }
    lab("edit") { e = 1 }
    lab("derivation") { v = 1 }
    END { flush() }' "$1"
}
# One stem's sha out of a `<stem>=<sha>` (or `<stem>@<sha>`) list, fork-free. Prints nothing when
# the stem is absent; `SPEC` never matches `SPE=`, because the token must open with the whole stem
# and its separator.
j2s_tok() {  # $1 stem  $2 list -> sha (lowercased by the caller)
  local t
  for t in $2; do
    case "$t" in "$1"[=@]*) printf '%s' "${t#"$1"?}"; return 0 ;; esac
  done
  return 0
}
# A stem's links out of the rows file (`<stem>\t<before>\t<after>\t<record>`): identity links
# dropped (the join writes every stem on both sides, so an unchanged stem reads x -> x, and beside
# a real x -> y that self-loop would be a second hit from x -- a FORK, a false FAIL) and repeated
# (before, after) pairs kept once (the same link restated by a second record is one link).
j2s_links() {  # $1 stem  $2 rows file
  awk -F'\t' -v s="$1" '$1 == s && $2 != $3 && !seen[$2 FS $3]++ { print $2 "\t" $3 "\t" $4 }' "$2"
}

if ac_on J2 && [ "$N" -gt 0 ] && [ "$LAST_VERDICT" = "EXIT_CONDITION_MET" ]; then
  j2_art="$(block_field "$LAST_FILE" 'artifact')"
  j2_sha="$(block_field "$LAST_FILE" 'artifact_sha' | tr 'A-F' 'a-f')"
  j2_sha="${j2_sha%"${j2_sha##*[![:space:]]}"}"
  k2_resolve_file "$LAST_FILE" "$j2_art"; j2_file="$K2_FILE"
  if [ -n "$j2_file" ] && j2_is_sha "$j2_sha" && j2_in_subject "$j2_file"; then
    j2_disk="$(k2_sha "$j2_file")"
    if [ -n "$j2_disk" ] && [ "$j2_disk" != "$j2_sha" ]; then
      : > "$AC_T/j2-links"
      for j2_rec in "$(dirname "$LAST_FILE")"/*-repair-p*.md; do
        [ -f "$j2_rec" ] || continue
        j2_ra="$(repair_value artifact "$j2_rec")"
        [ -n "$j2_ra" ] || continue
        k2_resolve_file "$j2_rec" "$j2_ra"
        [ "$K2_FILE" = "$j2_file" ] || continue
        j2_b="$(repair_value artifact_sha_before "$j2_rec" | tr 'A-F' 'a-f')"
        j2_a="$(repair_value artifact_sha_after "$j2_rec" | tr 'A-F' 'a-f')"
        j2_is_sha "$j2_b" && j2_is_sha "$j2_a" || continue
        repair_field disposition "$j2_rec" && repair_field edit "$j2_rec" \
          && repair_field derivation "$j2_rec" || continue
        printf '%s\t%s\t%s\n' "$j2_b" "$j2_a" "${j2_rec##*/}" >> "$AC_T/j2-links"
      done
      j2_walk "$j2_sha" "$j2_disk" "$AC_T/j2-links"
      # THE FALLBACK. Each record's FIRST triple is its link; only when those do not reach the disk sha is
      # the walk repeated with the LATER triples added. Never one pass over all of them: a record may carry
      # a triple another record supersedes, and beside a chain that already completes it reads as a fork.
      if [ "$J2_END" != complete ]; then
        awk '{ print "f\t" $0 }' "$AC_T/j2-links" > "$AC_T/j2-all"
        for j2_rec in "$(dirname "$LAST_FILE")"/*-repair-p*.md; do
          [ -f "$j2_rec" ] || continue
          j2_segments "$j2_rec" > "$AC_T/j2-seg"
          repair_entries "$AC_T/j2-seg" > "$AC_T/j2-ent"
          while IFS="$(printf '\t')" read -r j2_ra j2_b j2_a; do
            j2_b="${j2_b%% *}"; j2_a="${j2_a%% *}"
            j2_is_sha "$j2_b" && j2_is_sha "$j2_a" || continue
            k2_resolve_file "$j2_rec" "$j2_ra"
            [ "$K2_FILE" = "$j2_file" ] || continue
            printf 'f\t%s\t%s\t%s\n' "$j2_b" "$j2_a" "${j2_rec##*/}" >> "$AC_T/j2-all"
          done < "$AC_T/j2-ent"
        done
        j2s_links f "$AC_T/j2-all" > "$AC_T/j2-links"
        j2_walk "$j2_sha" "$j2_disk" "$AC_T/j2-links"
      fi
      if [ "$J2_END" = complete ] && [ "${j2_file##*/}" = "test-strategy.md" ]; then
        # THE STORY-ID SET (BL-736, header at J2T_RELEASE): the row id keeps `2.3` while the story column
        # says `2.3a`, so only the column reader gets `2.3a`.
        j2t_term="${LAST_FILE##*/}"
        j2t_recover "$j2_file" "$j2_sha" "$AC_T/j2t-before"
        j2t_why=""; j2t_diff=""
        if [ -z "$J2T_BEFORE" ]; then
          j2t_why="no committed version of ${j2_file##*/} hashes to the notarized ${j2_sha}, so its story-id set cannot be read"
        else
          j2t_b="$(j2t_ids "$J2T_BEFORE" | tr '\n' ' ')"; j2t_a="$(j2t_ids "$j2_file" | tr '\n' ' ')"
          if [ -z "$j2t_b" ] || [ -z "$j2t_a" ]; then
            j2t_why="the notarized or the disk strategy maps no '| ST<N>-... |' row under a header naming a 'Story id' column, so the story-id set is unjudged"
          elif [ "$j2t_b" != "$j2t_a" ]; then
            j2t_diff="$(printf '%s\n' $j2t_b | sort > "$AC_T/j2t-b"; printf '%s\n' $j2t_a | sort > "$AC_T/j2t-a"
                        comm -23 "$AC_T/j2t-b" "$AC_T/j2t-a" | sed 's/^/-/' | tr '\n' ' '
                        comm -13 "$AC_T/j2t-b" "$AC_T/j2t-a" | sed 's/^/+/' | tr '\n' ' ')"
          fi
        fi
        if [ -n "$j2t_why" ]; then
          echo "PENDING (J2 -- DRIFT): ${j2t_term}: a repair chain carries ${j2_file} from ${j2_sha} to ${j2_disk}, and ${j2t_why}."
        elif [ -n "$j2t_diff" ]; then
          j2t_root=""; j2t_w="$(cd "$(dirname "${P_FILE[0]}")" 2>/dev/null && pwd)"
          while [ -n "$j2t_w" ]; do
            if [ -f "$j2t_w/.claude/.ai-dlc-version" ]; then j2t_root="$j2t_w"; break; fi
            j2t_w="${j2t_w%/*}"
          done
          j2t_stamp=""
          if [ -n "$j2t_root" ]; then stamp_log "$j2t_root"; j2t_stamp="$(K_RELEASE="$J2T_RELEASE" k_stamp_parse < "$STAMP_LOG")"; fi
          j2t_at="${P_AT[0]:-}"; j2t_atok=0
          case "$j2t_at" in [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) j2t_atok=1 ;; esac
          j2t_what="the repair chain changes the story-id set the strategy maps tests to (${j2t_diff% }): a story split or merge is a SCOPE change, not a repair on unchanged scope"
          if [ -z "$j2t_stamp" ]; then
            echo "PENDING (J2 -- DRIFT): ${j2t_term}: ${j2t_what};"
            echo "      no commit${j2t_root:+ in $j2t_root} stamps .claude/.ai-dlc-version at ${J2T_RELEASE} or later -- not owed yet."
          elif [ "$j2t_atok" -eq 0 ]; then
            echo "PENDING (J2 -- DRIFT): ${j2t_term}: ${j2t_what};"
            echo "      the series' first pass has no ISO 8601 UTC invoked_at ('${j2t_at}') to date against ${j2t_stamp}."
          elif [[ "$j2t_at" < "$j2t_stamp" ]]; then
            echo "PENDING (J2 -- DRIFT): ${j2t_term}: ${j2t_what};"
            echo "      the series opened (${j2t_at}) before ${J2T_RELEASE} was stamped (${j2t_stamp}). Legacy series."
          else
            err "J2 -- DRIFT" "${j2t_term} stamps EXIT_CONDITION_MET over ${j2_file} at ${j2_sha}, and a
      repair chain carries it to ${j2_disk} -- but ${j2t_what}.
      Amend it as a scope change (_gate-procedures.md, the amendment procedure, items 2-4): ONE
      'resolution: REOPEN_AFTER_MET' record from ${j2_sha} to ${j2_disk}, operator-authorized,
      and ONE verify pass in this series citing it, which becomes terminal over the bytes on disk."
          fi
        fi
      fi
      if [ "$J2_END" != complete ]; then
        j2_term="${LAST_FILE##*/}"
        j2_first="$(basename "${P_FILE[0]}")"
        j2_at="${P_AT[0]:-}"
        j2_root=""
        j2_walkup="$(cd "$(dirname "${P_FILE[0]}")" 2>/dev/null && pwd)"
        while [ -n "$j2_walkup" ]; do
          if [ -f "$j2_walkup/.claude/.ai-dlc-version" ]; then j2_root="$j2_walkup"; break; fi
          j2_walkup="${j2_walkup%/*}"
        done
        j2_stamp=""
        if [ -n "$j2_root" ]; then
          stamp_log "$j2_root"
          j2_stamp="$(K_RELEASE="$J2_RELEASE" k_stamp_parse < "$STAMP_LOG")"
        fi
        case "$j2_at" in
          [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) j2_atok=1 ;;
          *) j2_atok=0 ;;
        esac
        if [ "$J2_END" = fork ]; then
          j2_what="two repair triples both start from the same sha (${J2_FORK}), so the file's history forks and neither can be the one that produced the bytes on disk"
        else
          j2_what="no chain of repair records runs from the notarized sha to the disk sha"
        fi
        if [ -z "$j2_stamp" ]; then
          echo "PENDING (J2 -- DRIFT): ${j2_term} notarized ${j2_file} at ${j2_sha}, the file on disk is ${j2_disk}, and ${j2_what};"
          echo "      no commit${j2_root:+ in $j2_root} stamps .claude/.ai-dlc-version at ${J2_RELEASE} or later -- not owed yet."
        elif [ "$j2_atok" -eq 0 ]; then
          echo "PENDING (J2 -- DRIFT): ${j2_term} notarized ${j2_file} at ${j2_sha}, the file on disk is ${j2_disk}, and ${j2_what};"
          echo "      the series' first pass ${j2_first} has no ISO 8601 UTC invoked_at ('${j2_at}') to date against ${j2_stamp}."
        elif [[ "$j2_at" < "$j2_stamp" ]]; then
          echo "PENDING (J2 -- DRIFT): ${j2_term} notarized ${j2_file} at ${j2_sha}, the file on disk is ${j2_disk}, and ${j2_what};"
          echo "      the series opened (${j2_first}, ${j2_at}) before ${J2_RELEASE} was stamped (${j2_stamp}). Legacy series."
        else
          err "J2 -- DRIFT" "${j2_term} stamps EXIT_CONDITION_MET over ${j2_file} at ${j2_sha}, and the file on
      disk is ${j2_disk}: it MOVED after the series notarized it, and ${j2_what}.
      A notarized artifact is amended on the record, one of two ways (_gate-procedures.md, the
      amendment procedure):
        REPAIR   a residue or gate repair on unchanged scope -- a structured repair record in
                 $(dirname "$LAST_FILE") naming this file in 'artifact:' and carrying
                 'artifact_sha_before:' / 'artifact_sha_after:' (whole-file sha256), each
                 before equal to the previous after, from ${j2_sha} to ${j2_disk}.
        REOPEN   a scope change -- ONE 'resolution: REOPEN_AFTER_MET' record from ${j2_sha} to
                 ${j2_disk}, operator-authorized, and ONE verify pass in this series citing it.
                 The verify pass becomes terminal and notarizes the bytes on disk."
        fi
      fi
    fi
  elif [ -n "$j2_file" ] && [ "${j2_file##*/}" = "requirements-subject.md" ]; then
    case "$j2_sha" in *[=@]*) j2s_go=1 ;; *) j2s_go=0 ;; esac
    j2s_dir="$(cd "$(dirname "$LAST_FILE")" 2>/dev/null && pwd -P)"
    case "${j2s_dir##*/}" in s[0-9]*) ;; *) j2s_go=0 ;; esac
    j2s_mf="$j2s_dir/requirements-subject.md"
    [ "$(cd "$(dirname "$j2_file")" 2>/dev/null && pwd -P)/${j2_file##*/}" = "$j2s_mf" ] || j2s_go=0
    if [ "$j2s_go" -eq 1 ]; then
      # Values lowercased, stem names untouched (`SPEC` carries A-F letters), as K3 reads them.
      j2s_sha="$(block_field "$LAST_FILE" 'artifact_sha' | awk -v sep="$PAIR_SEP" '{ for (i = 1; i <= NF; i++) { n = match($i, sep)
        if (n) $i = substr($i, 1, n) tolower(substr($i, n + 1)); else $i = tolower($i) } print }')"
      j2s_first="$(awk '/^file: / { print $3; exit }' "$j2s_mf")"; j2s_root=""; j2s_w="$j2s_dir"
      while [ -n "$j2s_w" ] && [ "$j2s_w" != "/" ]; do
        if [ -n "$j2s_first" ] && [ -f "$j2s_w/$j2s_first" ]; then j2s_root="$j2s_w"; break; fi
        j2s_w="${j2s_w%/*}"
      done
      # The judged stems that MOVED: sprint-scoped (j2_in_subject -- SPEC.md, s<N>/*), a notarized
      # sha that is one sha256, and disk bytes that differ. Unchanged stems are not judged.
      j2s_moved=""
      if [ -n "$j2s_root" ]; then
        while read -r j2s_k j2s_st j2s_rel; do
          [ "$j2s_k" = "file:" ] && [ -n "$j2s_rel" ] || continue
          j2_in_subject "$j2s_root/$j2s_rel" || continue
          [ -f "$j2s_root/$j2s_rel" ] || continue
          j2s_n="$(j2s_tok "$j2s_st" "$j2s_sha")"
          j2_is_sha "$j2s_n" || continue
          j2s_d="$(k2_sha "$j2s_root/$j2s_rel")"
          [ -n "$j2s_d" ] && [ "$j2s_d" != "$j2s_n" ] && j2s_moved="${j2s_moved}${j2s_st} ${j2s_rel} ${j2s_n} ${j2s_d}
"
        done < "$j2s_mf"
      fi
      if [ -n "$j2s_moved" ]; then
        # THE LINK ROWS: every repair record in the pass directory -- `*repair*.md`, so the
        # reference consumer's `requirements-repair-adv-p<M>.md` and `requirements-repair-el.md`
        # count beside `*-repair-p<M>.md` -- structured for arm H; each of its entries naming the
        # manifest contributes every judged stem's pair from its lists, and each naming one judged
        # stem's file contributes that stem's pair.
        : > "$AC_T/j2s-all"
        for j2s_rec in "$j2s_dir"/*repair*.md; do
          [ -f "$j2s_rec" ] || continue
          repair_field disposition "$j2s_rec" && repair_field edit "$j2s_rec" \
            && repair_field derivation "$j2s_rec" || continue
          repair_entries "$j2s_rec" > "$AC_T/j2s-ent"
          while IFS="$(printf '\t')" read -r j2s_ea j2s_eb j2s_ef; do
            k2_resolve_file "$j2s_rec" "$j2s_ea"; [ -n "$K2_FILE" ] || continue
            j2s_ep="$(cd "$(dirname "$K2_FILE")" 2>/dev/null && pwd -P)/${K2_FILE##*/}"
            while read -r j2s_st j2s_rel j2s_n j2s_d; do
              [ -n "$j2s_st" ] || continue
              if [ "$j2s_ep" = "$j2s_mf" ]; then
                j2s_b="$(j2s_tok "$j2s_st" "$j2s_eb")"; j2s_a="$(j2s_tok "$j2s_st" "$j2s_ef")"
              elif [ "$j2s_ep" = "$j2s_root/$j2s_rel" ]; then
                j2s_b="$j2s_eb"; j2s_a="$j2s_ef"
              else
                continue
              fi
              j2_is_sha "$j2s_b" && j2_is_sha "$j2s_a" \
                && printf '%s\t%s\t%s\t%s\n' "$j2s_st" "$j2s_b" "$j2s_a" "${j2s_rec##*/}" >> "$AC_T/j2s-all"
            done <<J2SEOF
$j2s_moved
J2SEOF
          done < "$AC_T/j2s-ent"
        done
        j2s_bad=""
        while read -r j2s_st j2s_rel j2s_n j2s_d; do
          [ -n "$j2s_st" ] || continue
          j2s_links "$j2s_st" "$AC_T/j2s-all" > "$AC_T/j2s-links"
          j2_walk "$j2s_n" "$j2s_d" "$AC_T/j2s-links"
          [ "$J2_END" = complete ] && continue
          if [ "$J2_END" = fork ]; then
            j2s_what="two repair triples both start from the same sha (${J2_FORK}), so its history forks"
          else
            j2s_what="no chain of repair records runs from the notarized sha to the disk sha"
          fi
          j2s_bad="${j2s_bad}        ${j2s_st} (${j2s_rel}): notarized ${j2s_n}, on disk ${j2s_d}; ${j2s_what}.
"
        done <<J2SEOF
$j2s_moved
J2SEOF
        if [ -n "$j2s_bad" ]; then
          j2_term="${LAST_FILE##*/}"; j2_first="$(basename "${P_FILE[0]}")"; j2_at="${P_AT[0]:-}"
          j2_root=""; j2_walkup="$(cd "$(dirname "${P_FILE[0]}")" 2>/dev/null && pwd)"
          while [ -n "$j2_walkup" ]; do
            if [ -f "$j2_walkup/.claude/.ai-dlc-version" ]; then j2_root="$j2_walkup"; break; fi
            j2_walkup="${j2_walkup%/*}"
          done
          j2_stamp=""
          if [ -n "$j2_root" ]; then
            stamp_log "$j2_root"
            j2_stamp="$(K_RELEASE="$J2S_RELEASE" k_stamp_parse < "$STAMP_LOG")"
          fi
          case "$j2_at" in
            [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) j2_atok=1 ;;
            *) j2_atok=0 ;;
          esac
          if [ -z "$j2_stamp" ]; then
            printf 'PENDING (J2 -- DRIFT): %s notarized the requirements subject %s, and a sprint-scoped stem moved after MET:\n%s' "$j2_term" "$j2s_mf" "$j2s_bad"
            echo "      no commit${j2_root:+ in $j2_root} stamps .claude/.ai-dlc-version at ${J2S_RELEASE} or later -- not owed yet."
          elif [ "$j2_atok" -eq 0 ]; then
            printf 'PENDING (J2 -- DRIFT): %s notarized the requirements subject %s, and a sprint-scoped stem moved after MET:\n%s' "$j2_term" "$j2s_mf" "$j2s_bad"
            echo "      the series' first pass ${j2_first} has no ISO 8601 UTC invoked_at ('${j2_at}') to date against ${j2_stamp}."
          elif [[ "$j2_at" < "$j2_stamp" ]]; then
            printf 'PENDING (J2 -- DRIFT): %s notarized the requirements subject %s, and a sprint-scoped stem moved after MET:\n%s' "$j2_term" "$j2s_mf" "$j2s_bad"
            echo "      the series opened (${j2_first}, ${j2_at}) before ${J2S_RELEASE} was stamped (${j2_stamp}). Legacy series."
          else
            err "J2 -- DRIFT" "${j2_term} stamps EXIT_CONDITION_MET over the requirements subject ${j2s_mf},
      and these stems MOVED after the series notarized them, each with nothing on the record:
${j2s_bad}      A notarized stem is amended on the record, one of two ways (_gate-procedures.md, the
      amendment procedure):
        REPAIR   a residue or gate repair on unchanged scope -- a structured repair record in
                 ${j2s_dir} whose entry names the manifest (per-stem '<stem>=<sha>' lists) or
                 that stem's file (one sha256) in 'artifact:', with 'artifact_sha_before:' /
                 'artifact_sha_after:', each before equal to the previous after, per stem.
        REOPEN   a scope change -- ONE 'resolution: REOPEN_AFTER_MET' record over the manifest and
                 ONE verify pass in this series citing it; the verify pass becomes terminal and
                 notarizes the bytes on disk."
          fi
        fi
      fi
    fi
  fi
fi

# =============================================================================
# J3. OPEN MAJOR AT MET -- every MAJOR the terminal MET pass leaves is repaired or deferred on a record.
# =============================================================================
# GATE ONLY, like K, K2, H and J2: --cycle-state has exited above, and this arm reads git. It is never
# a --cycle-state rc: a running cycle that stops on it would deny the very dispatch that closes it
# (ai-dlc-acknowledge.sh and ai-dlc-continue.sh deny on rc 3).
#
# Rule 7 (SKILL.md): after the series stamps EXIT_CONDITION_MET, a finding is DEFERRED to the next
# step's artifact or it re-opens the series on this record. Arm B adjudicates MET on the BLOCKING count
# against MAJOR_EXIT_CEILING, so a MET pass may carry MAJORs -- and any number of underived ones -- that
# nothing afterwards has to answer for. Measured on the reference consumer: of 115 MET blocks, 42 carry
# findings_major > 0, two of them underived-only (blocking 0), and 0 carry any deferral.
#
#   subject    the TERMINAL pass, `$LAST_FILE`, named `<stem>-adversarial-p<M>.md`, stamping MET with a
#              raw findings_major > 0. THE KEY IS THE RAW COUNT, NOT `blocking`: an underived MAJOR is
#              still a filed finding (adversary.md), and keying on blocking acquits major == underived.
#   key        `<shard-file>#<id>` -- the remediator's `source:` grammar (remediator.md, "a party repair
#              names the seat finding"), byte for byte: the shard file from the merged pass's
#              `## Shard:` heading (`story 01` -> 1.md, `section 1` -> 1.md, `cross-story group 2 (...)`
#              -> cross-2.md, a bare `cross-story` -> cross.md), the id the finding's `### ` heading read
#              as join-remediator-shards.sh src_ids reads a seat heading (emphasis and brackets dropped,
#              a `Finding ` prefix dropped, `[A-Za-z0-9][A-Za-z0-9.-]*`, trailing `[.-]` stripped, a digit
#              required), so `### F-1: title` keys `F-1` and `### MAJOR — ...` keys nothing. Keys are
#              counted DISTINCT. An unsharded pass keys on its own basename (`<pass file>#<id>`). Only
#              `### ` headings inside a `## Findings` section, outside fences, whose first severity word
#              is MAJOR (merge-adversarial-shards.sh, FINDING GRAMMAR). A token qualified by THIS pass's
#              shard dir (`<stem>-p<M>/1.md#F-1`) is the same key; one qualified by another pass is not.
#              THE SHARD ORDINAL IS COMPARED AS A NUMBER, on the key and on every record token alike
#              (`01.md` and `1.md` are one shard, as are `cross-01.md` and `cross-1.md`): a merge over K>=10
#              shards writes `## Shard: part 01` (norm_ord pads to the width of K) while the shard file is
#              `1.md` and its repair names `source: 1.md#F-1`. Measured on the reference consumer, read-only:
#              s318 requirements-adversarial-p1.md:23 `## Shard: part 01`, shards/requirements-p1/1.md,
#              requirements-repair-p1.md:20 `- source: 1.md#F-1`. The merged bytes are not changed.
#              The successor-side MENTION check below stays verbatim: it compares a deferral record's
#              token with the digest's text, two hand-written spellings with no derived key between them.
#              HEADING RECOGNITION IS THE MERGE'S, NOT A RESTATEMENT OF IT: the fence lines are
#              parse_shard's (== src_ids'), so a fence closes only on a bare run of its own character at
#              least as long as its opener (a ```` fence holding a bare ``` stays open); the id lines are
#              src_ids'; the `## Findings` match is the merge's exact `^## Findings[ \t]*$` (so
#              `## Findings (pass 2)` is no findings section here either); sev() is parse_shard's. The
#              copies are bound byte for byte (modulo indentation) by the finding-grammar-binding fixture.
#              UNTIL THE FIRST `## Shard:` HEADING the match is the PREFIX `^## Findings`, because no merge
#              wrote those lines: an unsharded pass is the adversary's own file, and the reference consumer
#              writes `## Findings introduced by the repair` over its MAJORs (s316
#              requirements-adversarial-p2.md, `### N1: MAJOR`), keyed `<pass file>#N1` as before BL-958.
#              The test is "no `## Shard:` seen YET", not "none in the whole file": it is one streaming read,
#              and the merge writes only its title, its verdict line and the fenced `## Shard ordinal map`
#              above its first `## Shard:`, so a sharded pass's preamble holds no findings section the merge
#              made -- a hand-written one there is under no shard, so `<pass file>#<id>` is its only key.
#              The two readings differ only on a sharded pass with a `## Findings...` heading above its first
#              `## Shard:`; graph `main`, read-only, has 0 of them among 75 sharded passes (364 in all), so
#              the choice moves no consumer key and rests on what the merge writes. 1 of its 289 unsharded
#              passes carries a non-exact `## Findings...` heading: s316's, above.
#   CLOSED     (a) REPAIRED: a `source:` token of a `disposition: repaired` entry in
#              `<stem>-repair-p<M>.md` or `<stem>-serial-repair-p<M>.md` -- pass M's own records, never
#              an earlier pass's, whose ids collide -- structured for arm H, whose OWN triple is a link.
#              The remediator writes one `artifact:`/`artifact_sha_before:`/`artifact_sha_after:`
#              triple above the entries it covers, so a token is tied to the triple above it; that
#              triple's before differs from its after (an identity triple moved no bytes) and is a sha
#              the terminal pass notarized (its `artifact_sha`, or one `<stem>=<sha>` member). One
#              linked triple closes no token under another triple or in the other record.
#              (b) DEFERRED: a pair `- source: <key>` / `- deferred-to: <step>` in
#              `<stem>-deferral-p<M>.md` beside the pass, `<step>` equal to the successor J3_SUCCESSORS
#              declares for the stem. A stem with no row (stories, architecture) has no successor
#              artifact that carries a finding forward, so only (a) closes its MAJORs.
#              A key the pass lists in `repair_introduced_keys:` (BL-1175 item 6: a MAJOR the merge counted
#              non-blocking because the predecessor's repair wrote it) closes ONLY under (a), never (b): its
#              targeted fix and the lead's check are the record that buys the non-blocking count.
#   FAIL       a key closed by neither, a key deferred to another step, or fewer MAJOR headings than
#              findings_major (a MAJOR nothing can name is one nothing can close) -- when the series'
#              FIRST pass is at or after the first commit stamping `.claude/.ai-dlc-version` at
#              J3_RELEASE or later (`k_stamp_parse`, K_RELEASE rebound).
#   PENDING    printed, never counted: no such stamp, a first pass before it, or a first invoked_at that
#              is not ISO 8601 UTC.
#
# THE SUCCESSOR'S HALF (J3 -- DEFERRAL). At the successor's own Check 24, every `- source:` key a
# `*-deferral-p*.md` in the sprint dir defers to THIS series' stem must appear verbatim in the context
# artifact J3_SUCCESSORS declares for it (`requirements-context.md`, `architecture-context.md`), where
# the successor restates it as an input -- on token boundaries (the char before is not in
# `[A-Za-z0-9._/-]`, the char after not in `[A-Za-z0-9.-]`), so `cross-1.md#F-1` and `1.md#F-10` do not
# name `1.md#F-1`. Same era ladder, on the successor series' first pass.
#   LIMIT, stated so it is not read as coverage: that is a MENTION, not a resolution. The arm proves the
#   finding reached the next step's input; whether the next step's artifact answered it is that step's
#   own adversarial cycle. A key names a shard file and an id, so two deferral records to one step whose
#   keys coincide are satisfied by one mention.
#
# INTENDED TIGHTENING, stated so a reader does not take J2 for J3: a repair chain whose entries name no
# `source:` ids satisfies J2 (the bytes moved on the record) and closes nothing here.
#
# FALSE-POSITIVE SET. On the reference consumer as committed, no repo stamps J3_RELEASE, so every
# subject is PENDING and none fails. With the constant lowered below its stamp, the s320 stories series
# (3 MAJORs, each named by a `source:` token of its pass-4 repair records, linked from the notarized
# per-story shas) is CLOSED, and the s320 coe series (3 underived MAJORs, deferred only in prose) FAILS --
# the shape this arm exists for.
# PLACEHOLDER: the release owner sets J3_RELEASE to this release's VERSION at the gate.
J3_RELEASE="0.949.0"
# THE DEFERRAL MAP, declared once: `<series stem>:<step file>:<successor step>:<successor context artifact>`.
# Each row's successor is the step file's `nextStepFile:`, and its context artifact is the digest that
# successor writes to `s<N>/`; the check-24 fixture binds both against the step files.
J3_SUCCESSORS="coe:carry-over-evaluation:requirements:requirements-context.md
carry-over-evaluation:carry-over-evaluation:requirements:requirements-context.md
requirements:requirements:architecture:architecture-context.md
research-requirements:research-requirements:architecture:architecture-context.md"

j3_succ() {  # $1 series stem -> J3_SUCC, J3_CTX (both empty when the stem declares no successor)
  local row
  J3_SUCC=""; J3_CTX=""
  while IFS= read -r row; do
    [ "${row%%:*}" = "$1" ] || continue
    row="${row#*:}"; row="${row#*:}"
    J3_SUCC="${row%%:*}"; J3_CTX="${row#*:}"; return 0
  done <<J3EOF
$J3_SUCCESSORS
J3EOF
}
j3_ctx_for() {  # $1 successor step -> J3_CTX, the context artifact of the first row naming it
  local row s
  J3_CTX=""
  while IFS= read -r row; do
    s="${row#*:}"; s="${s#*:}"
    [ "${s%%:*}" = "$1" ] || continue
    J3_CTX="${s#*:}"; return 0
  done <<J3EOF
$J3_SUCCESSORS
J3EOF
}
# $1 pass file -> one `<shard-file>#<id>` per MAJOR finding heading. No apostrophe in the awk text.
# $2 = 1 also keys CRITICAL headings (arm P1J); default MAJOR only.
j3_keys() {
  awk -v base="${1##*/}" -v crit="${2:-0}" '
    function sev(h,   best, bp, i, w, p) {
      best = ""; bp = 0
      split("CRITICAL MAJOR MINOR NIT", w, " ")
      for (i = 1; i <= 4; i++) {
        p = index(h, w[i])
        if (p > 0 && (bp == 0 || p < bp)) { bp = p; best = w[i] }
      }
      return best == "" ? "NONE" : best
    }
    /SKILL_INVOCATION_PROVENANCE v1/ { skip = 1; next }
    /SKILL_INVOCATION_PROVENANCE_END/ { skip = 0; next }
    skip { next }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    /^## Shard: / { shd = 1 }
    /^## Shard: / { h = substr($0, 11); sh = "?"; fnd = 0
      if (match(h, /^cross-(story|section|part) group [0-9]+/)) { split(substr(h, RSTART, RLENGTH), a, " "); sh = "cross-" (a[3] + 0) ".md" }
      else if (h ~ /^cross-(story|section|part)[ \t]*$/) sh = "cross.md"
      else if (match(h, /^(story|section|part) [0-9]+/)) { split(substr(h, RSTART, RLENGTH), a, " "); sh = (a[2] + 0) ".md" }
      next }
    !shd && /^## Findings/ { fnd = 1; next }
    /^## / { fnd = ($0 ~ /^## Findings[ \t]*$/); next }
    /^### / && fnd && (sev($0) == "MAJOR" || (crit == 1 && sev($0) == "CRITICAL")) {
      s = $0; sub(/^#+[ \t]+/, "", s); gsub(/[*`_]/, "", s); gsub(/[][]/, "", s); sub(/^[ \t]+/, "", s)
      sub(/^[Ff]inding[ \t]+/, "", s)
      if (match(s, /^[A-Za-z0-9][A-Za-z0-9.-]*/)) {
        t = substr(s, 1, RLENGTH); sub(/[.-]+$/, "", t)
        if (t ~ /[0-9]/) { k = (sh == "" ? base : sh) "#" t; if (!seen[k]++) print k }
      }
    }' "$1"
}
# The label reader both record readers share: the label opens the line, emphasis tolerated as arm H
# reads it, colon immediately after; sets v to the value with emphasis and backticks removed.
J3_LAB='function lab(n,   r) { r = "^[[:space:]-]*[*_`]?[*_`]?" n "[*_`]?[*_`]?:"
  if (match($0, r)) { v = substr($0, RSTART + RLENGTH); sub(/^[*_`]+[[:space:]]+/, "", v); gsub(/[`*]/, "", v)
    sub(/^[[:space:]]+/, "", v); return 1 }
  return 0 }'
# $1 repair record -> `T\t<triple>\t<before>\t<after>` per triple (the `artifact:` label opens one, as
# repair_entries reads it; first before/after kept, lowercased), and `S\t<triple>\t<token>` per `source:`
# token of an entry whose disposition is `repaired`, tied to the triple above it (0: above any triple).
# Every T row ends with the triple's `artifact:` value as a trailing field.
# $2 = 1 (arm P1J) also prints `H\t<triple>\t<header>\t<shard file>` for each triple inside a `<!-- shard:` block
# of a record the parallel join assembled whose `artifact:` value equals its header's: a triple stands above the
# first shard marker (the join's header) and its after equals the sha256 of the record's
# `partition-document.sh: ASSEMBLED:` line. A part is the join-written section only: the last block ends at its
# marker line plus the line count of `<record dir>/shards/<record stem>/<shard file>` (join-remediator-shards.sh
# fp_open reads the same extent); a triple beyond it is the serial remediator's tail and never a part, and a block
# whose shard file cannot be opened has no H row. Default: no H row.
j3_sources() {
  local _rd="${1%/*}" _rs="${1##*/}"; [ "$_rd" != "$1" ] || _rd="."
  awk -v hm="${2:-0}" -v sd="${_rd}/shards/${_rs%.md}" "$J3_LAB"'
    function flush() { if (tr > 0) { print "T\t" tr "\t" bf "\t" af "\t" ar[tr]; ta[tr] = af } }
    hm == 1 && /partition-document\.sh: ASSEMBLED: .* sha256=[0-9a-fA-F]+/ { a = $0; sub(/.* sha256=/, "", a); sub(/[^0-9a-fA-F].*$/, "", a); asm = tolower(a) }
    /^<!-- shard:/ { if (!insh) { insh = 1; hdr = tr }; ms++; mn[ms] = $0; sub(/^<!-- shard:[ \t]*/, "", mn[ms]); sub(/[ \t]*-->.*$/, "", mn[ms]); ml[ms] = FNR }
    /^### / || /^<!-- shard:/ { src = ""; next }
    lab("artifact") { flush(); tr++; bf = ""; af = ""; ar[tr] = v; sub(/[[:space:]]+$/, "", ar[tr]); if (insh && hdr > 0) { part[tr] = 1; pb[tr] = ms; pl[tr] = FNR }; next }
    lab("artifact_sha_before") { if (tr > 0 && bf == "") { bf = tolower(v); sub(/[[:space:]]+$/, "", bf) }; next }
    lab("artifact_sha_after") { if (tr > 0 && af == "") { af = tolower(v); sub(/[[:space:]]+$/, "", af) }; next }
    lab("source") { src = v; next }
    lab("disposition") { split(v, d, /[[:space:]]+/)
      if (tolower(d[1]) == "repaired" && src != "") { n = split(src, t, /[[:space:],;]+/); for (i = 1; i <= n; i++) if (t[i] != "") print "S\t" tr + 0 "\t" t[i] }
      src = ""; next }
    END { flush()
      if (hm == 1 && hdr > 0 && asm != "" && ta[hdr] == asm) {
        for (b = 1; b <= ms; b++) { ok[b] = 0; f = sd "/" mn[b]
          if (mn[b] != "" && mn[b] !~ /\//) { r = getline z < f; if (r >= 0) { ok[b] = 1; sn[b] = (r > 0); while ((getline z < f) > 0) sn[b]++ }; close(f) } }
        for (i = hdr + 1; i <= tr; i++) if ((i in part) && ar[i] == ar[hdr]) { b = pb[i]
          if (ok[b] && (b < ms || pl[i] <= ml[b] + sn[b])) print "H\t" i "\t" hdr "\t" mn[b] } } }' "$1"
}
# $1 deferral record -> `<token>\t<step>` per deferred key.
j3_deferrals() {
  awk "$J3_LAB"'
    lab("source") { src = v; next }
    lab("deferred-to") { split(v, d, /[[:space:]]+/)
      if (src != "") { n = split(src, t, /[[:space:],;]+/); for (i = 1; i <= n; i++) if (t[i] != "") print t[i] "\t" d[1] }
      src = ""; next }' "$1"
}
j3_era() {  # $1 pass dir -> J3_ERA: `owed`, or the PENDING reason
  local w root="" at="${P_AT[0]:-}"
  w="$(cd "$(dirname "${P_FILE[0]}")" 2>/dev/null && pwd)"
  while [ -n "$w" ]; do
    if [ -f "$w/.claude/.ai-dlc-version" ]; then root="$w"; break; fi
    w="${w%/*}"
  done
  J3_STAMP=""
  if [ -n "$root" ]; then stamp_log "$root"; J3_STAMP="$(K_RELEASE="$J3_RELEASE" k_stamp_parse < "$STAMP_LOG")"; fi
  if [ -z "$J3_STAMP" ]; then
    J3_ERA="no commit${root:+ in $root} stamps .claude/.ai-dlc-version at ${J3_RELEASE} or later -- not owed yet."
    return 0
  fi
  case "$at" in
    [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) ;;
    *) J3_ERA="the series' first pass $(basename "${P_FILE[0]}") has no ISO 8601 UTC invoked_at ('${at}') to date against ${J3_STAMP}."; return 0 ;;
  esac
  if [[ "$at" < "$J3_STAMP" ]]; then
    J3_ERA="the series opened ($(basename "${P_FILE[0]}"), ${at}) before ${J3_RELEASE} was stamped (${J3_STAMP}). Legacy series."
  else
    J3_ERA=owed
  fi
}

J3_ARM=0; j3_b="${LAST_FILE##*/}"; j3_m=""; j3_stem=""
case "$j3_b" in
  *-adversarial-p[0-9]*".md")
    j3_m="${j3_b##*-adversarial-p}"; j3_m="${j3_m%.md}"; j3_stem="${j3_b%-adversarial-p*}"
    case "$j3_m" in ""|*[!0-9]*) ;; *) [ -n "$j3_stem" ] && J3_ARM=1 ;; esac ;;
esac
ac_on J3 || J3_ARM=0
j3_dir="$(dirname "${LAST_FILE:-.}")"
J3_OPEN=0
[ "$N" -gt 0 ] && [ "$J3_ARM" -eq 1 ] && [ "$LAST_VERDICT" = "EXIT_CONDITION_MET" ] \
  && [ "${LAST_MAJOR:-0}" -gt 0 ] 2>/dev/null && J3_OPEN=1
J3_INBOUND=0
if [ "$N" -gt 0 ] && [ "$J3_ARM" -eq 1 ]; then
  for j3_r in "$j3_dir"/*-deferral-p*.md; do [ -f "$j3_r" ] && { J3_INBOUND=1; break; }; done
fi
if [ "$J3_OPEN" -eq 1 ]; then
  j3_pd="${j3_stem}-p${j3_m}"
  j3_keys "$LAST_FILE" > "$AC_T/j3-keys"
  j3_nk=0; while IFS= read -r j3_l; do [ -n "$j3_l" ] && j3_nk=$((j3_nk + 1)); done < "$AC_T/j3-keys"
  j3_unkeyed=$((LAST_MAJOR - j3_nk))
  # The notarized shas: one sha256, or each member of a `<stem>=<sha>` list, lowercased.
  for j3_t in $(block_field "$LAST_FILE" 'artifact_sha'); do
    printf '%s\n' "${j3_t#*[=@]}"
  done | tr 'A-F' 'a-f' > "$AC_T/j3-nsha"
  # A token closes only when the triple it sits under is a link: its before differs from its after
  # (an identity triple moved no bytes) and a before member is a sha this pass notarized.
  : > "$AC_T/j3-tok"; j3_recs=""
  for j3_rec in "$j3_dir/${j3_stem}-repair-p${j3_m}.md" "$j3_dir/${j3_stem}-serial-repair-p${j3_m}.md"; do
    [ -f "$j3_rec" ] || continue
    repair_field disposition "$j3_rec" && repair_field edit "$j3_rec" && repair_field derivation "$j3_rec" || continue
    j3_recs="$j3_recs ${j3_rec##*/}"
    j3_sources "$j3_rec" | awk -F'\t' 'FILENAME == ARGV[1] { if ($0 != "") n[$0] = 1; next }
      $1 == "T" && $3 != $4 { m = split($3, t, /[[:space:]]+/)
        for (i = 1; i <= m; i++) { s = t[i]; sub(/^[^=@]*[=@]/, "", s); if (s in n) lk[$2] = 1 } }
      $1 == "S" { st[++ns] = $2; sk[ns] = $3 }
      END { for (i = 1; i <= ns; i++) if (st[i] in lk) print sk[i] }' "$AC_T/j3-nsha" - >> "$AC_T/j3-tok"
  done
  j3_succ "$j3_stem"
  : > "$AC_T/j3-def"
  [ -f "$j3_dir/${j3_stem}-deferral-p${j3_m}.md" ] && j3_deferrals "$j3_dir/${j3_stem}-deferral-p${j3_m}.md" > "$AC_T/j3-def"
  # The keys the merge counted REPAIR-INTRODUCED (non-blocking at MET): (a) REPAIRED closes them, (b) never.
  : > "$AC_T/j3-ri"
  for j3_t in $(block_field "$LAST_FILE" 'repair_introduced_keys'); do printf '%s\n' "$j3_t"; done > "$AC_T/j3-ri"
  j3_bad="$(awk -F'\t' -v pd="$j3_pd" -v succ="$J3_SUCC" -v m="$j3_m" '
    function norm(t,   p) { if (index(t, pd "/") == 1) t = substr(t, length(pd) + 2)
      else { p = index(t, "/" pd "/"); if (p) t = substr(t, p + length(pd) + 2) }
      if (match(t, /^[0-9]+\.md#/)) t = (substr(t, 1, RLENGTH - 4) + 0) substr(t, RLENGTH - 3)
      else if (match(t, /^cross-[0-9]+\.md#/)) t = "cross-" (substr(t, 7, RLENGTH - 10) + 0) substr(t, RLENGTH - 3)
      return t }
    FILENAME == ARGV[1] { if ($0 != "") k[++nk] = $0; next }
    FILENAME == ARGV[2] { r[norm($1)] = 1; next }
    FILENAME == ARGV[3] { d[norm($1)] = $2; next }
    FILENAME == ARGV[4] { if ($0 != "") ri[norm($1)] = 1; next }
    END { for (i = 1; i <= nk; i++) { x = k[i]; if (x in r) continue
            if ((x in d) && (x in ri)) { print "        " x ": repair-introduced (repair_introduced_keys), so non-blocking at MET only on its targeted repair; deferred to " d[x] ", which never closes it"; continue }
            if (x in d) { if (succ != "" && d[x] == succ) continue
              if (succ == "") print "        " x ": deferred to " d[x] ", but this step declares no successor that carries a finding forward"
              else print "        " x ": deferred to " d[x] ", not to " succ ", the step after this one" }
            else print "        " x ": repaired on no linked record of pass " m " and deferred by none" } }' \
    "$AC_T/j3-keys" "$AC_T/j3-tok" "$AC_T/j3-def" "$AC_T/j3-ri")"
  if [ "$j3_unkeyed" -gt 0 ]; then
    j3_bad="${j3_bad:+$j3_bad
}        ${j3_unkeyed} of findings_major ${LAST_MAJOR} carry no MAJOR \`### \` heading under \`## Findings\`, so no key names them.
        A MAJOR heading may be present and still key nothing: no digit-bearing leading token
        (\`### MAJOR — ...\`), a duplicate of another heading's key in the same shard, hidden by an
        unclosed fence, or, in a sharded pass, under a \`## \` section that is not exactly \`## Findings\`
        (\`## Findings (pass 2)\` is none). The keyed form is \`### F-<n> — MAJOR — <title>\`, closed by \`source: <shard-file>#F-<n>\`."
  fi
  if [ -n "$j3_bad" ]; then
    j3_era "$j3_dir"
    if [ "$J3_ERA" != owed ]; then
      printf 'PENDING (J3 -- OPEN MAJOR): %s stamps EXIT_CONDITION_MET with MAJORs neither repaired nor deferred on a record:\n%s\n' "$j3_b" "$j3_bad"
      echo "      $J3_ERA"
    else
      if [ -n "$J3_SUCC" ]; then
        j3_defer="DEFER    dispatch a remediator to write $j3_dir/${j3_stem}-deferral-p${j3_m}.md, one pair per MAJOR:
                   - source: <key>
                   - deferred-to: ${J3_SUCC}
                 and restate each key in s<N>/${J3_CTX} (checked at ${J3_SUCC}'s Check 24)."
      else
        j3_defer="DEFER    not open to this step: '${j3_stem}' declares no successor in J3_SUCCESSORS,
                 so only a repair closes its MAJORs."
      fi
      err "J3 -- OPEN MAJOR" "${j3_b} stamps EXIT_CONDITION_MET over findings_major ${LAST_MAJOR}, and these
      MAJORs are left open -- Rule 7: after MET a finding is DEFERRED to the next step's artifact or it
      re-opens the series on this record:
${j3_bad}
      Close each one on the record (repair records read:${j3_recs:- none}):
        REPAIR   a dispatched remediator's ${j3_stem}-repair-p${j3_m}.md (or -serial-repair-p${j3_m}.md)
                 whose entry names the key in 'source:' (<shard-file>#<id>), with 'disposition: repaired',
                 and an 'artifact_sha_before:' equal to a sha this pass notarized.
        ${j3_defer}
        REOPEN   or dispatch another pass in this series."
    fi
  fi
fi

# =============================================================================
# P1J. OPENING-PASS JOIN -- every CRITICAL/MAJOR of the carry-over series' opening pass is on a repair record
# (BL-1175).
# =============================================================================
# GATE ONLY, like J3. The carry-over evaluation's second adversarial pass is ONE final pass scoped by the
# document's diff from the draft (carry-over-evaluation.md), so nothing re-reads what the opening pass's repair did
# with each finding: this arm joins them mechanically.
#   opening    O, the pass number of the series' first pass file in the sprint dir: 1, or a restarted cycle's first
#              pass (RESTART_CYCLE archived the dead cycle's passes). FAIL output for O = 1 is headed `PASS-1 JOIN`,
#              for O >= 2 `OPENING-PASS JOIN (pass O)`.
#   subject    the series stem `coe` (or `carry-over-evaluation`) once a pass after the opening one exists; the key
#              set is pass O's `<shard-file>#<id>` CRITICAL and MAJOR headings, derived by j3_keys (J3's key
#              grammar, CRITICAL added) and compared against pass O's own records only: `coe-p1/cross.md#F-2`
#              and `coe-p2/cross.md#F-2` are two keys.
#   closed     a `source:` token of a `disposition: repaired` entry of `<stem>-repair-p<O>.md` or
#              `<stem>-serial-repair-p<O>.md` under a triple linked from pass O's notarized sha (J3's link), or of
#              a `disposition: escalated` entry in either record (the operator owns it).
#   FAIL       a key closed by neither, or fewer CRITICAL/MAJOR headings than the header's counts.
#   SKIP       printed, never counted: the series opened under the old engine, whatever engine finishes it.
#              The era key is era-token.sh's ai_dlc_era_open asked for pass O, answering O itself:
#              shards/<stem>-p<O>/.era (partition-document.sh --shard-dir writes the token there at pass 1 and at a
#              restarted cycle's first pass, SERIAL passes included; the merge copies it into a merged pass 1 only
#              when .era carries it), or, at O = 1 for a series with no pass-1 shard dir, the token line in the
#              pass-1 file. At O >= 2 that .era must also carry era-token.sh's restart marker line naming O, which
#              only the current producer writes: a restart stamped without it, or not stamped, prints
#              `SKIP (...) pre-era restart`. No version or git history is read.
# The E4 era token: one definition, era-token.sh beside this script.
AI_DLC_ERA_TOKEN=""; . "$(dirname "${BASH_SOURCE[0]}")/era-token.sh" 2>/dev/null || AI_DLC_ERA_TOKEN=""   # absent copy: no token written, no era judged
declare -F ai_dlc_era_open >/dev/null || ai_dlc_era_open() { AI_DLC_ERA_OPEN=""; return 1; }
j3p1_escalated() {  # $1 repair record -> one `source:` token per `disposition: escalated` entry
  awk "$J3_LAB"'
    /^### / || /^<!-- shard:/ { src = ""; next }
    lab("source") { src = v; next }
    lab("disposition") { split(v, d, /[[:space:]]+/)
      if (tolower(d[1]) == "escalated" && src != "") { n = split(src, t, /[[:space:],;]+/); for (i = 1; i <= n; i++) if (t[i] != "") print t[i] }
      src = ""; next }' "$1"
}
P1J_ARM=0
case "$j3_stem" in coe|carry-over-evaluation)
  case "$j3_m" in ""|*[!0-9]*) ;; *) [ "$N" -ge 2 ] && P1J_ARM=1 ;; esac ;;
esac
[ "$P1J_ARM" -eq 1 ] && { ac_on P1J || P1J_ARM=0; }
# The opening pass O: the series' first pass file in the sprint dir. A restart (O >= 2) is judged only when its own
# shard dir's .era carries the token (ai_dlc_era_open answers O itself) AND the restart marker naming O.
p1j_o=""; p1j_hd="P1J -- PASS-1 JOIN"
if [ "$P1J_ARM" -eq 1 ]; then
  p1j_o="${P_FILE[0]##*/}"; p1j_o="${p1j_o#"${j3_stem}"-adversarial-p}"; p1j_o="${p1j_o%.md}"
  case "$p1j_o" in ""|*[!0-9]*) p1j_o="" ;; esac
  [ -n "$p1j_o" ] && [ "${P_FILE[0]##*/}" = "${j3_stem}-adversarial-p${p1j_o}.md" ] || p1j_o=""
fi
if [ -n "$p1j_o" ] && [ "$p1j_o" != 1 ]; then
  p1j_hd="P1J -- OPENING-PASS JOIN (pass ${p1j_o})"
  if ! { ai_dlc_era_open "$j3_dir" "$j3_stem" "$p1j_o" \
      && [ -n "${AI_DLC_ERA_RESTART:-}" ] && grep -qxF -- "${AI_DLC_ERA_RESTART} ${p1j_o}" "$j3_dir/shards/${j3_stem}-p${p1j_o}/.era" 2>/dev/null; }; then
    echo "SKIP (${p1j_hd}): ${P_FILE[0]##*/} opens a restarted cycle whose shards/${j3_stem}-p${p1j_o}/.era is absent or lacks the era token or the '${AI_DLC_ERA_RESTART:-ai-dlc-era-restart:} ${p1j_o}' line: pre-era restart."
    p1j_o=""
  fi
fi
if [ -n "$p1j_o" ]; then
  p1j_f="${P_FILE[0]}"; p1j_pd="${j3_stem}-p${p1j_o}"
  p1j_era=""
  ai_dlc_era_open "$j3_dir" "$j3_stem" "$p1j_o" && [ "$AI_DLC_ERA_OPEN" = "$p1j_o" ] && p1j_era=1
  j3_keys "$p1j_f" 1 > "$AC_T/p1j-keys"
  p1j_nk=0; while IFS= read -r p1j_l; do [ -n "$p1j_l" ] && p1j_nk=$((p1j_nk + 1)); done < "$AC_T/p1j-keys"
  p1j_c="$(block_field "$p1j_f" 'findings_critical')"; p1j_m="$(block_field "$p1j_f" 'findings_major')"
  case "$p1j_c" in ""|*[!0-9]*) p1j_c=0 ;; esac
  case "$p1j_m" in ""|*[!0-9]*) p1j_m=0 ;; esac
  p1j_unkeyed=$((p1j_c + p1j_m - p1j_nk))
  { for p1j_t in $(block_field "$p1j_f" 'artifact_sha'); do printf '%s\n' "${p1j_t#*[=@]}"; done
    for p1j_t in $(block_field "$p1j_f" 'part_sha'); do printf '%s\n' "${p1j_t#*[=@]}"; done; } | tr 'A-F' 'a-f' > "$AC_T/p1j-nsha"
  : > "$AC_T/p1j-tok"; : > "$AC_T/p1j-src"; p1j_ri=0
  for p1j_rec in "$j3_dir/${j3_stem}-repair-p${p1j_o}.md" "$j3_dir/${j3_stem}-serial-repair-p${p1j_o}.md"; do
    [ -f "$p1j_rec" ] || continue
    p1j_ri=$((p1j_ri + 1))
    j3p1_escalated "$p1j_rec" >> "$AC_T/p1j-tok"
    j3_sources "$p1j_rec" 1 | awk -F'\t' -v r="$p1j_ri" '{ print r "\t" $0 }' >> "$AC_T/p1j-src"
  done
  # THE LINK, over both records of pass O: a triple that moved bytes is linked when a before member is a sha
  # pass O notarized (artifact_sha or part_sha) or the after of a linked triple (a lane starts from the parallel
  # join's bytes, a fan-in from the lane's), to a fixpoint; an identity triple is linked only on a sha a linked
  # edit reached (already repaired, nothing left to edit), never on a notarized sha. One exception: a part triple
  # of the join-assembled record (H row: same artifact as its header) whose before and after both equal its
  # header's before is linked when its header is (a section shard that left the document untouched).
  awk -F'\t' 'function shas(x, out,   m, i, s, t) { m = split(x, t, /[[:space:]]+/); for (i = 1; i <= m; i++) { s = t[i]; sub(/^[^=@]*[=@]/, "", s); if (s != "") out[s] = 1 } }
    FILENAME == ARGV[1] { if ($0 != "") L[$0] = 1; next }
    function nx(t,   f) { f = t; sub(/#.*/, "", f); sub(/^.*\//, "", f)
      if (match(f, /^[0-9]+\.md$/)) return (substr(f, 1, RLENGTH - 3) + 0) ".md"
      if (match(f, /^cross-[0-9]+\.md$/)) return "cross-" (substr(f, 7, RLENGTH - 9) + 0) ".md"
      return f }
    $2 == "T" { k = $1 ":" $3; tk[++nt] = k; bf[k] = $4; af[k] = $5; art[k] = $6; next }
    $2 == "H" { hd[$1 ":" $3] = $1 ":" $4; hx[$1 ":" $3] = nx($5); next }
    $2 == "S" { st[++ns] = $1 ":" $3; sk[ns] = $4 }
    END {
      do { ch = 0
        for (i = 1; i <= nt; i++) { k = tk[i]; if ((k in lk) || bf[k] == af[k]) continue
          split("", b); shas(bf[k], b); for (s in b) if (s in L) { lk[k] = 1; break }
          if (k in lk) { ch = 1; split("", a); shas(af[k], a); for (s in a) { if (!(s in L) || (s in R)) { R[s] = 1; RA[s SUBSEP art[k]] = 1 }; L[s] = 1 } } }
      } while (ch)
      for (i = 1; i <= nt; i++) { k = tk[i]; if ((k in lk) || bf[k] != af[k]) continue
        split("", b); shas(bf[k], b); for (s in b) if ((s SUBSEP art[k]) in RA) { lk[k] = 1; break } }
      for (k in hd) if (!(k in lk) && (hd[k] in lk) && bf[k] != "" && bf[k] == af[k] && bf[k] == bf[hd[k]]) { lk[k] = 1; hl[k] = 1 }
      for (i = 1; i <= ns; i++) if ((st[i] in lk) && (!(st[i] in hl) || nx(sk[i]) == hx[st[i]])) print sk[i] }' "$AC_T/p1j-nsha" "$AC_T/p1j-src" >> "$AC_T/p1j-tok"
  p1j_bad="$(awk -v pd="$p1j_pd" -v o="$p1j_o" '
    function norm(t,   p) { if (index(t, pd "/") == 1) t = substr(t, length(pd) + 2)
      else { p = index(t, "/" pd "/"); if (p) t = substr(t, p + length(pd) + 2) }
      if (match(t, /^[0-9]+\.md#/)) t = (substr(t, 1, RLENGTH - 4) + 0) substr(t, RLENGTH - 3)
      else if (match(t, /^cross-[0-9]+\.md#/)) t = "cross-" (substr(t, 7, RLENGTH - 10) + 0) substr(t, RLENGTH - 3)
      return t }
    FILENAME == ARGV[1] { if ($0 != "") k[++nk] = $0; next }
    { r[norm($1)] = 1 }
    END { for (i = 1; i <= nk; i++) if (!(k[i] in r)) print "        " k[i] ": on no linked pass-" o " repair entry" }' \
    "$AC_T/p1j-keys" "$AC_T/p1j-tok")"
  if [ "$p1j_unkeyed" -gt 0 ]; then
    p1j_bad="${p1j_bad:+$p1j_bad
}        ${p1j_unkeyed} of findings_critical ${p1j_c} + findings_major ${p1j_m} carry no keyed \`### \` heading under \`## Findings\`."
  fi
  if [ -z "$p1j_era" ]; then
    echo "SKIP (${p1j_hd}): ${p1j_f##*/} carries no '${AI_DLC_ERA_TOKEN}' line: a series the old engine opened, pre-era."
  elif [ -n "$p1j_bad" ]; then
    err "${p1j_hd}" "${p1j_f##*/} files CRITICAL/MAJOR findings the pass-${p1j_o} repair never answered:
${p1j_bad}
      Close each key in ${j3_stem}-repair-p${p1j_o}.md (or -serial-repair-p${p1j_o}.md): an entry whose 'source:' names
      <shard-file>#<id>, 'disposition: repaired' under a triple whose 'artifact_sha_before:' is a sha pass ${p1j_o}
      notarized (artifact_sha or part_sha) or the 'artifact_sha_after:' of such a triple (a lane or fan-in), or
      inside a part of the record the parallel join assembled that left the header's before untouched, or
      'disposition: escalated'."
  fi
fi

if [ "$J3_INBOUND" -eq 1 ]; then
  : > "$AC_T/j3-in"
  for j3_r in "$j3_dir"/*-deferral-p*.md; do
    [ -f "$j3_r" ] || continue
    j3_deferrals "$j3_r" | awk -F'\t' -v s="$j3_stem" -v r="${j3_r##*/}" '$2 == s { print $1 "\t" r }' >> "$AC_T/j3-in"
  done
  j3_ctx_for "$j3_stem"
  if [ -s "$AC_T/j3-in" ] && [ -n "$J3_CTX" ]; then
    j3_cf="$j3_dir/$J3_CTX"
    [ -f "$j3_cf" ] || { j3_cf="$AC_T/j3-no-context"; : > "$j3_cf"; }
    # A mention is the key on token boundaries: `1.md#F-1` is not named by `cross-1.md#F-1` or `1.md#F-10`.
    j3_miss="$(awk -F'\t' -v pc='[A-Za-z0-9._/-]' -v nc='[A-Za-z0-9.-]' 'FILENAME == ARGV[1] { all = all "\n" $0; next }
      { r = all; hit = 0
        while ((p = index(r, $1)) > 0) { pre = substr(r, p - 1, 1); post = substr(r, p + length($1), 1)
          if ((p == 1 || pre !~ pc) && (post == "" || post !~ nc)) { hit = 1; break }
          r = substr(r, p + 1) }
        if (!hit) print "        " $1 " (" $2 ")" }' "$j3_cf" "$AC_T/j3-in")"
    [ -f "$j3_dir/$J3_CTX" ] || j3_miss="        $J3_CTX does not exist in $j3_dir
$j3_miss"
    if [ -n "$j3_miss" ]; then
      j3_era "$j3_dir"
      if [ "$J3_ERA" != owed ]; then
        printf 'PENDING (J3 -- DEFERRAL): keys deferred to %s are not named in %s:\n%s\n' "$j3_stem" "$J3_CTX" "$j3_miss"
        echo "      $J3_ERA"
      else
        err "J3 -- DEFERRAL" "findings deferred to ${j3_stem} are not carried into its input. A deferral record
      in ${j3_dir} defers each key below to ${j3_stem}, and ${J3_CTX} -- the context digest this
      step writes before it drafts -- does not name it:
${j3_miss}
      Restate each key verbatim in ${j3_dir}/${J3_CTX}, as a requirement input this step answers."
      fi
    fi
  fi
fi

# --- D. TERMINAL ------------------------------------------------------------
case "$LAST_VERDICT" in
  EXIT_CONDITION_MET) ;;
  DIVERGENT_HARD_BLOCK)
    err "D -- TERMINAL" "the series ends at $LAST_FILE with DIVERGENT_HARD_BLOCK.
      The cycle diverged and was never brought back. A gate cannot pass over an escalated
      hard block. The exit exists, and it is not another repair pass:
        STOP -> ADJUDICATE -> RESOLVE -> VERIFY
      1. STOP. No further pass on the artifact as it stands.
      2. ADJUDICATE. Put the divergence to the operator. The operator picks the KIND.
      3. RESOLVE. Change WHAT IS UNDER REVIEW -- $VALID_RESOLUTIONS -- and write the
         resolution record. (A repair edits the artifact to close findings on unchanged
         scope. That is what diverged. It is not a resolution.)
      4. VERIFY. Run ONE pass on the resolved artifact, as the NEXT PASS NUMBER IN THIS
         SAME SERIES, declaring 'resolves_divergence:'. Do not start a new series --
         the glob spans both, the pass numbers collide, and the gate fails on a cycle
         that did nothing wrong." ;;
  "")
    err "D -- TERMINAL" "the series ends at $LAST_FILE with no verdict at all.
      The gate has nothing to read." ;;
  *)
    # E has already fired above if it applies; do not also hand this shape D's generic
    # "run another pass" advice, which on a repair-induced plateau IS the defect.
    if [ "$STALL_LIVE" -eq 1 ] || [ "$CEILING_LIVE" -eq 1 ]; then
      :
    elif [ "$SCOPE_GREW" -gt 0 ]; then
      # The cycle is not failing to converge. It is being asked to converge on a
      # MOVING ARTIFACT, and it cannot. S290 ran EIGHT passes this way: every repair
      # subtracted, and the sprint grew underneath them faster than the passes could
      # cut. "Run another pass" is the advice that produced passes 2 through 8.
      err "D -- TERMINAL" "the series ends at $LAST_FILE with $LAST_VERDICT after
      $SCOPE_GREW pass(es) that found CRITICALs in scope ADDED since the pass before
      them.
      The cycle is not failing to converge -- it is being asked to converge on a
      MOVING ARTIFACT. Another pass is NOT the remedy: the next one will review
      whatever was added since this one, and the series will not terminate.
      FREEZE the artifact under review, CUT the added scope (Rule 25(d)), and run the
      cycle to a clean pass on the frozen scope. The exit condition is reachable --
      it is reachable the moment the document stops moving."
    else
      err "D -- TERMINAL" "the series ends at $LAST_FILE with $LAST_VERDICT.
      The gate is being asked to pass over an adversarial cycle whose own last
      artifact says the exit condition is not met. Either run another pass to a
      clean verdict, or -- if the residue is already clean -- stamp the verdict the
      residue supports. Do not pass the gate by overriding the field in prose."
    fi ;;
esac

if [ "$ERRORS" -gt 0 ]; then
  echo "FAIL: $ERRORS convergence violation(s)."
  exit 1
fi

echo "PASS: the cycle converged -- last pass stamps EXIT_CONDITION_MET, no divergent pass"
echo "      left unresolved, every verdict adjudicable, the series in chronological order."
echo "      unbounded-citation: ${CITE_UNBOUNDED} verified with no timestamp bound."
exit 0
}
# Loadable: sourcing defines vac_main and runs nothing; run as a program, it runs vac_main.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vac_main "$@"
