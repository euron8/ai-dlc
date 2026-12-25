#!/usr/bin/env bash
# artifact-path-config.sh — the ONE resolver for what artifact-path-grammar.md declares.
#
#   artifact-path-config.sh --scan-roots    [--root <dir>] [--grammar <file>]
#   artifact-path-config.sh --areas         [--root <dir>] [--grammar <file>]
#   artifact-path-config.sh --token-re
#   artifact-path-config.sh --token-re-prescribed
#   artifact-path-config.sh --slot-re
#   artifact-path-config.sh --slot-re-prescribed
#   artifact-path-config.sh --conceal-re-prescribed
#   artifact-path-config.sh --conceal-id-re-prescribed
#   artifact-path-config.sh --conceal-var-re-prescribed
#   artifact-path-config.sh --grammar-file  [--root <dir>] [--grammar <file>]
#   artifact-path-config.sh --consumer-file [--root <dir>]
#   artifact-path-config.sh --consumer-syntax [--root <dir>]
#   artifact-path-config.sh --not-sprint-ids  [--root <dir>]
#
# `--root` wins wherever it appears. With none, the root is RESOLVED (override, then a walk up
# from this file's own install path, then CLAUDE_PROJECT_DIR, then a walk up from the cwd) and
# an unresolvable one is a refusal -- never the process cwd, which answers about whichever tree
# the caller stood in. The six ERE modes need no tree and answer even then.
#
# WHY THIS EXISTS, and it is a measurement rather than tidiness. Three shipped programs had
# already grown their OWN copy of the same four-line extraction -- `migrate-artifact-paths.sh`,
# `validate-enforcement-map.sh`'s I82, and (as of this release) the conformance validator. The
# awk in the first two was byte-identical, which is what a fork looks like the day before it
# stops being one: widen `areas:` in the grammar and whichever copy nobody edited goes on
# governing a smaller tree while reporting the same clean line. `CLAUDE.md` says to bind two
# files that must agree; the strongest binding available here is that there is only one copy.
#
# WHAT IT RESOLVES:
#
#   --scan-roots    the ```scan-roots fenced block. What the enforcement READS. Wider than the
#                   areas on purpose: rule 2 forbids a sprint token in any basename, including
#                   paths that are not sprint artifacts at all.
#   --areas         core's `areas:` block JOINED with the consumer's, read from the file named
#                   by `consumer_artifact_paths_file:` in layer-contract.yaml. Where an `s<N>/`
#                   directory may live. Sorted and de-duplicated.
#   --token-re      the ERE that decides whether ONE path component of a REAL FILENAME carries a
#                   sprint token. Digits, because an expanded filename has no other kind.
#                   Printed rather than defined by each caller, for the same reason as above.
#   --token-re-prescribed
#                   the same rule over a path written in PROSE, where the sprint is a placeholder
#                   (`s<N>`, a bare `N`, `*`) and never a digit. Two expressions because they read
#                   two different string sets -- and one home, because the release that gave them
#                   two had a checker matching neither of its own subject's spellings.
#   --slot-re / --slot-re-prescribed
#                   whether ONE component IS the reserved sprint slot -- the exemption every
#                   token check needs and every caller used to hand-list. Anchored to a whole
#                   component, and split into a real-path form (digits) and a prose form
#                   (placeholder or digits) for the same reason the token pair is.
#   --conceal-re-prescribed
#                   whether ONE placeholder in a prescribed BASENAME names a thing whose
#                   expansion carries a sprint. The token pair above reads what a prescription
#                   SPELLS; this reads what it HIDES, and the grammar's own "what a syntactic
#                   check cannot catch" section is the measurement it comes from. Prose only --
#                   an expanded filename has no placeholders, so there is no real-path twin.
#   --conceal-var-re-prescribed
#                   the shell twin of the concealing-placeholder rule, for a prescription written
#                   with a `${VAR}` expansion where the prose form writes `<id>`. THREE lines: the
#                   ERE a BASENAME must match to carry an expansion, then the ERE for a whole
#                   component that IS the slot (`s${N}`, `s$N`), then the ERE for a component that
#                   carries `s${VAR}` as a prefix-token (`s${N}-dev-...`). A path whose basename
#                   carries an expansion and that has no component matching the second line, or
#                   any component matching the third that is not the slot, is flagged. A
#                   separate mode, so --slot-re-prescribed answers its other callers unchanged.
#   --grammar-file  the grammar path this resolver settled on, so a caller can report it.
#   --consumer-file the contract-declared consumer artifact-paths file. Printed whether or not
#                   it exists, because "go write this file" is the correct remedy when it does
#                   not, and only a missing CONTRACT leaves it unnameable.
#   --consumer-syntax
#                   one line per UNREADABLE declaration in the consumer file, or nothing: an
#                   `area:`-shaped file with no readable `areas:` block, a `not-sprint-ids:` header
#                   carrying an inline value or no readable entry, and each `not-sprint-ids:` entry
#                   that cannot be a mask. A consumer file or a layer-contract.yaml that exists and
#                   could not be read in full is one such line. Diagnostic only: a finding is a
#                   line, never an exit code.
#   --not-sprint-ids
#                   the consumer's `not-sprint-ids:` block: literal ids that carry a sprint-token
#                   shape and are NOT sprints (`s93-2`, `adr-s162`). Printed lowercased,
#                   de-duplicated, one per line; only the entries that can be a mask (no `/`, no
#                   whitespace or control character, and a --token-re match of their own). Empty
#                   output, exit 0, when the file or the block is absent; a file that exists and
#                   could not be read in full is a refusal (exit 2), as it is for --areas. The three
#                   readers of real filenames mask each id out of a component before reading its tokens
#                   (apc_mask below); a component that is wholly a sprint token is never masked.
#
# SOURCED, this file defines apc_main and the mask helpers (apc_mask_load, apc_mask,
# apc_unmask) and runs nothing.
#
# Exit codes:
#   0  -- resolved; the answer is on stdout
#   2  -- usage error, no readable grammar, or an extraction that came back EMPTY. An empty
#         area set makes every area inferred and an empty scan-root set makes every tree
#         conforming, so both are refusals rather than empty output. Also a read that FAILED, at
#         the start (permissions) or partway (a byte that is not valid text in the locale); what
#         was read before the failure is never the answer, and the tool's own line is on stderr:
#           the grammar               --areas, --scan-roots
#           the consumer file         --areas, --not-sprint-ids
#           layer-contract.yaml       --areas, --not-sprint-ids, --consumer-file
#         --scan-roots, --grammar-file and the ERE modes never use the contract, so they answer
#         without it. --consumer-syntax reports a failed read as a line, exit 0.

# --- the not-sprint-id mask, for the bash readers (sourced) ---------------------------------
#
# apc_mask_load <ids, one per line, lowercase>  -- once per run; builds one literal,
#   case-insensitive glob per id (`[sS]93\-2`). No process is started, here or per component.
# apc_mask <component>  -> _APC_MASK_OUT: the component with every occurrence of a declared id
#   bounded on the left by the component start or `-` and on the right by the component end, `-`
#   or `.` replaced by a placeholder (\001, letters other than `s`, \001), which no sprint-token
#   expression and no strip can match. The bounding `-` stays. _APC_MASK_K placeholders were
#   written; _APC_MASK_T[k] holds the original text of placeholder k. A component that is wholly
#   a sprint token (`s7`, `Sprint-7`) is returned unchanged: a declaration never hides a slot.
# apc_unmask <string> -> _APC_UNMASK_OUT: every placeholder of the last apc_mask restored.
_APC_MASK_N=0
_APC_MASK_K=0
_APC_MASK_OUT=""
_APC_UNMASK_OUT=""
_APC_MASK_WHOLE_RE='^([sS]|[sS][pP][rR][iI][nN][tT]-)[0-9]+$'
apc_mask_load() {
  local _ml_id _ml_g _ml_i _ml_ch _ml_pre
  local _ml_lo='abcdefghijklmnopqrstuvwxyz' _ml_up='ABCDEFGHIJKLMNOPQRSTUVWXYZ'
  _APC_MASK_N=0
  while IFS= read -r _ml_id; do
    [ -n "$_ml_id" ] || continue
    _ml_g=""; _ml_i=0
    while [ "$_ml_i" -lt "${#_ml_id}" ]; do
      _ml_ch="${_ml_id:$_ml_i:1}"
      case "$_ml_lo" in
        *"$_ml_ch"*) _ml_pre="${_ml_lo%%"$_ml_ch"*}"; _ml_g="${_ml_g}[${_ml_ch}${_ml_up:${#_ml_pre}:1}]" ;;
        *)           _ml_g="${_ml_g}\\${_ml_ch}" ;;
      esac
      _ml_i=$((_ml_i + 1))
    done
    _APC_MASK_G[$_APC_MASK_N]="$_ml_g"
    _APC_MASK_L[$_APC_MASK_N]="${#_ml_id}"
    _APC_MASK_N=$((_APC_MASK_N + 1))
  done <<EOF
$1
EOF
}
_apc_ph() { # <k> -> _APC_PH: placeholder k, its digits spelled with the letters a-j
  local _ph_d="$1" _ph_c=""
  while [ -n "$_ph_d" ]; do
    case "${_ph_d:$((${#_ph_d} - 1))}" in
      0) _ph_c="a$_ph_c" ;; 1) _ph_c="b$_ph_c" ;; 2) _ph_c="c$_ph_c" ;; 3) _ph_c="d$_ph_c" ;;
      4) _ph_c="e$_ph_c" ;; 5) _ph_c="f$_ph_c" ;; 6) _ph_c="g$_ph_c" ;; 7) _ph_c="h$_ph_c" ;;
      8) _ph_c="i$_ph_c" ;; *) _ph_c="j$_ph_c" ;;
    esac
    _ph_d="${_ph_d%?}"
  done
  _APC_PH=$'\001'"$_ph_c"$'\001'
}
apc_mask() {
  local _mk_rest _mk_out _mk_pre _mk_after _mk_g _mk_l _mk_j=0 _mk_ph _mk_left
  _APC_MASK_K=0
  _APC_MASK_OUT="$1"
  [ "$_APC_MASK_N" -gt 0 ] || return 0
  [[ $1 =~ $_APC_MASK_WHOLE_RE ]] && return 0
  while [ "$_mk_j" -lt "$_APC_MASK_N" ]; do
    _mk_g="${_APC_MASK_G[$_mk_j]}"; _mk_l="${_APC_MASK_L[$_mk_j]}"
    _mk_rest="$_APC_MASK_OUT"; _mk_out=""
    while [ -n "$_mk_rest" ]; do
      _mk_pre="${_mk_rest%%$_mk_g*}"
      [ "$_mk_pre" != "$_mk_rest" ] || break
      _mk_after="${_mk_rest:$((${#_mk_pre} + _mk_l))}"
      _mk_left="${_mk_out}${_mk_pre}"
      if { [ -z "$_mk_left" ] || [ "${_mk_left:$((${#_mk_left} - 1))}" = "-" ]; } \
         && case "$_mk_after" in ""|-*|.*) true ;; *) false ;; esac; then
        _apc_ph "$_APC_MASK_K"; _mk_ph="$_APC_PH"
        _APC_MASK_T[$_APC_MASK_K]="${_mk_rest:${#_mk_pre}:$_mk_l}"
        _APC_MASK_K=$((_APC_MASK_K + 1))
        _mk_out="${_mk_left}${_mk_ph}"
        _mk_rest="$_mk_after"
      else
        _mk_out="${_mk_left}${_mk_rest:${#_mk_pre}:1}"
        _mk_rest="${_mk_rest:$((${#_mk_pre} + 1))}"
      fi
    done
    _APC_MASK_OUT="${_mk_out}${_mk_rest}"
    _mk_j=$((_mk_j + 1))
  done
}
apc_unmask() {
  local _um_s="$1" _um_k=0 _um_ph _um_pre
  while [ "$_um_k" -lt "$_APC_MASK_K" ]; do
    _apc_ph "$_um_k"; _um_ph="$_APC_PH"
    while :; do
      _um_pre="${_um_s%%"$_um_ph"*}"
      [ "$_um_pre" != "$_um_s" ] || break
      _um_s="${_um_pre}${_APC_MASK_T[$_um_k]}${_um_s#*"$_um_ph"}"
    done
    _um_k=$((_um_k + 1))
  done
  _APC_UNMASK_OUT="$_um_s"
}

apc_main() {
set -uo pipefail

# --- AI_DLC_ROOT ------------------------------------------------------------
# Inline on purpose, in every script that needs it: a shared lib cannot fix this,
# because locating the lib is the same unsolved problem. install.sh splits what
# shares a parent in core/, so no fixed hop count from $0 reaches the root in both
# layouts. core/fixtures/validator-path-resolution asserts both agree.
#
# THIS IS THE DEFAULT, NOT THE ANSWER, and the chain therefore does NOT exit here.
# `--root` is this script's documented contract and must still win, and the six ERE
# modes are properties of the grammar's RULES rather than of a checkout -- they answer
# with no readable tree at all, which is a property the header below already claims and
# an `exit 2` up here would silently retract. So the chain substitutes an unresolvable
# path (`validate-gate-adjudication.sh`'s idiom) and the refusal is sited at the one
# place a root is actually consumed, where it can say which of the two it is.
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
AI_DLC_ROOT="${AI_DLC_ROOT:-/nonexistent}"
# --- end AI_DLC_ROOT --------------------------------------------------------

PROG="artifact-path-config.sh"
MODE=""
ROOT=""
GRAMMAR_ARG=""

# THE ERE FOR ONE COMPONENT, defined here and nowhere else. `s`/`S`/`sprint-` followed by
# digits, bounded by a component edge or a `-`/`.` -- the four positions measured in the
# reference consumer's tree. It is deliberately NOT anchored to a whole component: the suffix
# form (`architecture-adversarial-s288-pass2.md`) is the position a whole-component match
# misses, and it was 173 files.
TOKEN_RE='(^|-)(s|S|sprint-)[0-9]+($|[-.])'

# THE SAME RULE OVER A PRESCRIPTION, WHICH IS A DIFFERENT STRING SET AND WAS A SECOND HOME.
# `TOKEN_RE` above reads EXPANDED filenames, which is all its callers read, so digits are the
# only sprint it can meet. A path written in PROSE names the sprint with a placeholder --
# `s<N>`, a bare `N`, or `*` -- and none of those is a digit.
#
# THE FORK THIS CLOSES, and it is the exact shape this file was created to stop. I82 in
# `validate-enforcement-map.sh` scans core's prescriptions and had grown its OWN widened copy of
# this expression, beside a header here claiming to be the single home of the sprint-token
# expression. The claim was true of the digits form and false of the rule.
#
# WHY IT MATTERS RATHER THAN BEING TIDY: measured on the reference consumer, the two artifact-path
# defects in its layer entries are written `s<N>-carry-over-evaluation.md` and
# `config-integrity-snapshot-s<N>.json`. A checker built on the digits form matches NEITHER and
# reports a clean zero on its own subject -- this repo's named defect class, reached by picking
# the wrong one of two expressions that both look right.
#
# THE RESERVED SLOT IS NOT A VIOLATION AND IS NOT IN THIS ERE, and the exemption has its own
# home below rather than being restated by each caller. Encoding it here would make the ERE
# answer two questions.
TOKEN_RE_PRESCRIBED='(^|-)(s|S|sprint-)(<N>|N|\*|[0-9]+)($|[-.])'

# THE SLOT ITSELF, and it exists because the sentence above used to end "a caller tests them by
# whole-component equality" -- and every caller that did wrote out a HAND-LIST of the spellings
# it happened to think of.
#
# MEASURED, on the reference consumer, at the release that fixed it: `validate-layer-entries.sh`
# skipped the literal strings `s<N>` and `s*` and nothing else, so a prescription naming a
# CONCRETE slot -- `docs/retro/s294/retro.md` -- was flagged as carrying a sprint token outside
# the slot. That path IS the slot, correctly spelt, and it is the rewrite W11's own message
# prescribes. **All SEVEN of the consumer's remaining W11 rows were that shape**: the clause was
# reporting its own remedy back as the defect, which is the one failure mode that teaches an
# operator to stop reading a check.
#
# TWO EXPRESSIONS, for the same reason as the token pair above: a PROSE path spells the slot with
# a placeholder or with digits, an expanded FILENAME only ever with digits. A caller that reads
# real paths must not accept `s<N>` as a directory that exists.
SLOT_RE_PRESCRIBED='^s(<N>|N|\*|[0-9]+)$'
SLOT_RE='^s[0-9]+$'

# THE PLACEHOLDER THAT HIDES A SPRINT. `TOKEN_RE_PRESCRIBED` above reads what a prescription
# SPELLS; a prescription can also DECLINE to spell it, and `<story-id>-review.md` matches nothing
# in that expression while expanding to `S292-ff-s3-...-review.md` on a real sprint. Two sprints
# apart, the same consumer filed the same defect from that one prescription, each time found at
# push time in a real filename rather than at prescription time.
#
# THE NARROWING, and it is the whole content of this expression. Not every placeholder hides a
# sprint: over core's own prescriptions the basename placeholders are `<artifact>`, `<M>`, `<N>`,
# `<type>`, `<slug>`, `<story-id>` and `<story-index>`, and only two of those name something the
# pipeline mints sprint-scoped. So the match is on the placeholder's NAME, by hyphen-delimited
# segment: `sprint` names the sprint, `N` is this grammar's own spelling of the sprint number, and
# `id` is the segment every sprint-scoped identifier in the pipeline ends on. Segment equality and
# not substring is load-bearing -- `<candidate>` and `<identifier>` contain `id` and name nothing
# sprint-scoped, and a substring match would report both.
#
# A CALLER MUST STILL SUBTRACT `TOKEN_RE_PRESCRIBED`'s OWN SUBJECT. `sprint-<N>.md` matches this
# too, and it is a VISIBLE token that the token expression already owns; reporting it here would
# make one defect two findings and put the remedy in two places.
CONCEAL_RE_PRESCRIBED='<([^>]*-)?(id|N|sprint)(-[^>]*)?>'

# THE SUBSET THE RESERVED SLOT DOES NOT EXCUSE, and it is a correction rather than an addition.
# A caller may exempt a prescription that already sits inside `s<N>/`, on the reasoning that the
# sprint is then in the directory where the grammar puts it. That reasoning holds for a
# placeholder naming the SPRINT (`<N>`, `<sprint>`) and FAILS for one naming an ID: an id the
# pipeline mints is spelled sprint-first (`s306-1`, `S292-1` in the reference consumer's own
# history), so `s<N>/<story-id>-review.md` expands to a BASENAME carrying the sprint even though
# the slot is correctly placed.
#
# MEASURED against the shipping consumer validator, which is the authority here because it reads
# real filenames: `validate-artifact-paths.sh` exempts only the component AT `slotidx`, and a
# basename is never at `slotidx`. So `docs/reviews/s306/s306-1-code-review.md` is a BLOCKING path
# on a consumer while `docs/reviews/s306/1-code-review.md` is clean. A prescription-time check
# that acquits the first one sends an author to a push-time failure by way of its own remedy.
CONCEAL_ID_RE_PRESCRIBED='<([^>]*-)?id(-[^>]*)?>'

# THE `${VAR}` TWIN OF THE TWO ABOVE. A shell script that prints a brief writes the placeholder as an
# expansion; the NAME is not judged (it may hold an id or a whole slot), only the spelling: an
# expansion in the basename with no slot component anywhere in the path. A component `s${N}` /
# `s$N` is the slot with its number expanded. Line 1 is the basename ERE, line 2 the slot ERE, line 3 the
# sprint-token ERE for a component that carries `s${VAR}` / `s$VAR` as a prefix-token (`s${N}-dev-...`)
# and is not the whole-component slot of line 2: the `${VAR}` twin of the token expression.
CONCEAL_VAR_RE_PRESCRIBED='\$(\{[A-Za-z_]|[A-Za-z_])
^s\$(\{[A-Za-z_][A-Za-z0-9_]*\}|[A-Za-z_][A-Za-z0-9_]*)$
(^|-)(s|S|sprint-)\$(\{[A-Za-z_][A-Za-z0-9_]*\}|[A-Za-z_][A-Za-z0-9_]*)($|[-.])'

while [ $# -gt 0 ]; do
  case "$1" in
    --scan-roots|--areas|--token-re|--token-re-prescribed|--slot-re|--slot-re-prescribed|--conceal-re-prescribed|--conceal-id-re-prescribed|--conceal-var-re-prescribed|--grammar-file|--consumer-file|--consumer-syntax|--not-sprint-ids)
      [ -z "$MODE" ] || { echo "$PROG: two modes given ('$MODE' and '$1'); it answers one question per call" >&2; exit 2; }
      MODE="$1"; shift ;;
    --root) ROOT="${2:-}"; [ -n "$ROOT" ] || { echo "$PROG: --root needs a directory" >&2; exit 2; }; shift 2 ;;
    --grammar) GRAMMAR_ARG="${2:-}"; [ -n "$GRAMMAR_ARG" ] || { echo "$PROG: --grammar needs a file" >&2; exit 2; }; shift 2 ;;
    -h|--help) sed -n '2,40p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "$PROG: unknown option '$1'" >&2
       echo "usage: $PROG --scan-roots|--areas|--token-re|--token-re-prescribed|--slot-re|--slot-re-prescribed|--conceal-re-prescribed|--conceal-id-re-prescribed|--conceal-var-re-prescribed|--grammar-file|--consumer-file|--consumer-syntax|--not-sprint-ids [--root <dir>] [--grammar <file>]" >&2
       exit 2 ;;
  esac
done

[ -n "$MODE" ] || { echo "$PROG: no mode given" >&2
                    echo "usage: $PROG --scan-roots|--areas|--token-re|--token-re-prescribed|--slot-re|--slot-re-prescribed|--conceal-re-prescribed|--conceal-id-re-prescribed|--conceal-var-re-prescribed|--grammar-file|--consumer-file|--consumer-syntax|--not-sprint-ids [--root <dir>] [--grammar <file>]" >&2
                    exit 2; }

# --token-re answers before any tree is consulted. It is a property of the grammar's RULES, not
# of a particular checkout, and making it need a readable tree would mean a caller cannot ask
# what a sprint token is without first standing somewhere that has one.
if [ "$MODE" = "--token-re" ]; then printf '%s\n' "$TOKEN_RE"; exit 0; fi
if [ "$MODE" = "--token-re-prescribed" ]; then printf '%s\n' "$TOKEN_RE_PRESCRIBED"; exit 0; fi
if [ "$MODE" = "--slot-re" ]; then printf '%s\n' "$SLOT_RE"; exit 0; fi
if [ "$MODE" = "--slot-re-prescribed" ]; then printf '%s\n' "$SLOT_RE_PRESCRIBED"; exit 0; fi
if [ "$MODE" = "--conceal-re-prescribed" ]; then printf '%s\n' "$CONCEAL_RE_PRESCRIBED"; exit 0; fi
if [ "$MODE" = "--conceal-id-re-prescribed" ]; then printf '%s\n' "$CONCEAL_ID_RE_PRESCRIBED"; exit 0; fi
if [ "$MODE" = "--conceal-var-re-prescribed" ]; then printf '%s\n' "$CONCEAL_VAR_RE_PRESCRIBED"; exit 0; fi

# THE ROOT, DECIDED HERE AND NOWHERE EARLIER. `--root` is read first because it is the stated
# contract; only when the caller gave none does the resolved default apply. It used to be `.`,
# which is not a default but a reading of wherever the caller happened to be standing: driven by
# hand from another ai-dlc checkout this resolved THAT checkout's layer-contract.yaml and
# artifact-path-grammar.md and reported about them silently, since every other cwd is a refusal.
#
# THE TWO SHIPPING CALLERS PASS `--root` EXPLICITLY, and that is what keeps this change
# behaviour-preserving for them. `validate-artifact-paths.sh` and `migrate-artifact-paths.sh` cd
# to their own `$ROOT` and used to hand this script the cwd by omission; with the default
# resolved from THIS file's install path instead, a distribution copy pointed at a consumer with
# `--root` would have read the distribution's own grammar. They now say which tree they mean.
if [ -z "$ROOT" ]; then
  ROOT="$AI_DLC_ROOT"
  [ "$ROOT" != "/nonexistent" ] || {
    echo "$PROG: no --root was given and no project root could be resolved -- not from" >&2
    echo "  $AI_DLC_SELF_DIR, not from AI_DLC_PROJECT_ROOT or CLAUDE_PROJECT_DIR, and not by" >&2
    echo "  walking up from $(pwd). Refusing rather than reading '.': the grammar and the layer" >&2
    echo "  contract would then come from whichever tree the caller was standing in, which is a" >&2
    echo "  wrong answer that looks exactly like a right one. Pass --root or set" >&2
    echo "  AI_DLC_PROJECT_ROOT." >&2
    exit 2; }
fi

# RESOLVE --grammar BEFORE the cd, for migrate-artifact-paths.sh's reason exactly: it is the
# caller's path, relative to where THEY are standing, and this then changes directory.
if [ -n "$GRAMMAR_ARG" ]; then
  case "$GRAMMAR_ARG" in /*) : ;; *) GRAMMAR_ARG="$(pwd)/$GRAMMAR_ARG" ;; esac
fi

[ -d "$ROOT" ] || { echo "$PROG: not a directory: $ROOT" >&2; exit 2; }
cd "$ROOT" || exit 2

# THE CONSUMER LAYOUT FIRST, THE DISTRIBUTION SECOND, and never one located by walking up from
# the other (I33). install.sh splits what shares a parent here.
CONTRACT=""
for c in ".claude/skills/ai-dlc/layer-contract.yaml" "core/skills/ai-dlc/layer-contract.yaml"; do
  [ -f "$c" ] && CONTRACT="$c" && break
done

# A read that failed, at the start or partway: the phrase every message about one carries, and the
# --consumer-syntax form, which is a line and exit 0.
UNREAD="could not be read in full (its permissions, or a byte that is not valid text in this locale)"
syntax_unread() { printf '%s\n' "UNREADABLE DECLARATION: $1 $UNREAD, so what the project declares is unknown."; exit 0; }
contract_value() { sed -n 's/^consumer_artifact_paths_file:[[:space:]]*//p' "$CONTRACT"; }

# --scan-roots and --grammar-file never use the contract's answer, so an unreadable one does not
# stop them; every other mode that reaches this point does.
CONSUMER_AREAS_REL=""
if [ -n "$CONTRACT" ]; then
  if [ "$MODE" = "--consumer-syntax" ]; then
    CONSUMER_AREAS_REL="$(contract_value 2>/dev/null)" || syntax_unread "$CONTRACT"
  else
    CONSUMER_AREAS_REL="$(contract_value)" || case "$MODE" in
      --scan-roots|--grammar-file) CONSUMER_AREAS_REL="" ;;
      *) echo "$PROG: $CONTRACT $UNREAD, so the consumer file it names is unknown. Refusing rather than answering as if the project declared nothing." >&2; exit 2 ;;
    esac
  fi
  CONSUMER_AREAS_REL="$(head -1 <<<"$CONSUMER_AREAS_REL" | sed 's/[[:space:]]*$//' | tr -d '"')"
fi

if [ "$MODE" = "--consumer-file" ]; then
  [ -n "$CONSUMER_AREAS_REL" ] || { echo "$PROG: layer-contract.yaml declares no consumer_artifact_paths_file:. That is a broken install, not a paperwork gap -- nothing can name where a consumer declares its own areas." >&2; exit 2; }
  printf '%s\n' "$CONSUMER_AREAS_REL"; exit 0
fi

# ONE EXTRACTOR FOR EVERY BLOCK IN BOTH FILES, parameterised by its header. Core's grammar and the
# consumer's declaration carry the same `areas:` block in the same shape, the consumer file also
# carries `not-sprint-ids:` in that shape, and two copies of this awk is how they start disagreeing
# about what a block is. The header sits at column 0 alone on its line; each entry is indented
# exactly two spaces; the next column-0 line ends the block.
block_of() { awk -v h="$1:" '$0==h{f=1;next} f&&/^[^ ]/{f=0} f&&/^  [^ ]/{gsub(/^  /,"");print}' "$2"; }
areas_of() { block_of areas "$1"; }
# The refusals for a consumer file and a grammar whose read failed; awk's own line precedes each.
grammar_unread() { echo "$PROG: $GRAMMAR $UNREAD, so what it declares is unknown. Refusing rather than answering from the part that was read." >&2; exit 2; }
consumer_unread() { echo "$PROG: $CONSUMER_AREAS_REL $UNREAD, so what it declares is unknown. Refusing rather than answering as if it declared nothing." >&2; exit 2; }

# A not-sprint id that can be a mask: lowercased, no `/`, no whitespace or control character, and
# a sprint-token match of its own (an entry without one would mask nothing). Reads entries on
# stdin; prints the valid ones (VALID=1) or the invalid ones (VALID=0), in file order.
nsi_filter() { awk -v re="$TOKEN_RE" -v want="$1" '{ l = tolower($0); ok = (l !~ /[\/[:space:][:cntrl:]]/ && l ~ re); if (want == 1 && ok && !seen[l]++) print l; if (want == 0 && !ok) print $0 }'; }

if [ "$MODE" = "--not-sprint-ids" ]; then
  [ -n "$CONSUMER_AREAS_REL" ] && [ -f "$CONSUMER_AREAS_REL" ] || exit 0
  _nsi="$(block_of not-sprint-ids "$CONSUMER_AREAS_REL")" || consumer_unread
  nsi_filter 1 <<<"$_nsi" || exit 2
  exit 0
fi

GRAMMAR=""
if [ -n "$GRAMMAR_ARG" ]; then
  [ -f "$GRAMMAR_ARG" ] || { echo "$PROG: --grammar names no readable file: $GRAMMAR_ARG" >&2; exit 2; }
  GRAMMAR="$GRAMMAR_ARG"
else
  for c in ".claude/skills/ai-dlc/artifact-path-grammar.md" \
           "core/skills/ai-dlc/artifact-path-grammar.md"; do
    [ -f "$c" ] && GRAMMAR="$c" && break
  done
fi
[ -n "$GRAMMAR" ] || { echo "$PROG: cannot find artifact-path-grammar.md under $(pwd)." >&2
                       echo "  It declares the scan roots and the areas every caller works from;" >&2
                       echo "  guessing them would govern a tree the grammar never named." >&2; exit 2; }

if [ "$MODE" = "--grammar-file" ]; then printf '%s\n' "$GRAMMAR"; exit 0; fi

if [ "$MODE" = "--scan-roots" ]; then
  out="$(awk '/^```scan-roots$/{f=1;next} f&&/^```/{f=0} f' "$GRAMMAR")" || grammar_unread
  out="$(grep -E '.' <<<"$out")"
  [ -n "$out" ] || { echo "$PROG: extracted ZERO scan roots from $GRAMMAR. An empty root set reports a fully-conforming tree without reading one file." >&2; exit 2; }
  printf '%s\n' "$out"; exit 0
fi

# --consumer-syntax -- one line per UNREADABLE declaration, or nothing.
#
# WHY THIS EXISTS AS A SEPARATE MODE. The template shipped `area: <path>` one per line for seven
# releases while `areas_of()` above has only ever read an `areas:` block, so a consumer following
# its own scaffolded documentation declared nothing and was told, on every run, to declare it.
# The template is now correct and that fixes NOTHING for a consumer that already has one:
# `install.sh` scaffolds this file only when it is ABSENT and preserves it otherwise, by design,
# because it is consumer-owned. So the correction cannot arrive by pull and the diagnosis has to.
#
# THE PREDICATE IS THE CONJUNCTION, AND EACH HALF ALONE IS A FALSE POSITIVE. A file with a
# readable `areas:` block that ALSO mentions `area:` in its prose is fine and must stay silent;
# a file with neither is an undeclared set, which is a legal answer here and not an error. Only
# `area:`-shaped lines present WITH nothing readable is the unreadable-declaration state.
#
# ANCHORED AT COLUMN 0 AND REQUIRING THE VALUE, so the template's own indented worked example --
# which is deliberately inert and which a consumer is told to de-indent -- cannot trip it.
if [ "$MODE" = "--consumer-syntax" ]; then
  [ -n "$CONSUMER_AREAS_REL" ] || exit 0
  [ -f "$CONSUMER_AREAS_REL" ] || exit 0
  _areas="$(areas_of "$CONSUMER_AREAS_REL" 2>/dev/null)" || syntax_unread "$CONSUMER_AREAS_REL"
  if [ -z "$_areas" ] \
     && ( grep -qE '^area:[[:space:]]*[^[:space:]]' "$CONSUMER_AREAS_REL" ); then
    printf '%s\n' "UNREADABLE DECLARATION: ${CONSUMER_AREAS_REL} carries $(grep -cE '^area:[[:space:]]*[^[:space:]]' "$CONSUMER_AREAS_REL") 'area:' line(s) and no readable 'areas:' block, so NONE of them is being read. The one reader takes an 'areas:' header at column 0 with each area indented exactly two spaces beneath it. Rewrite the block in that shape; the areas below are inferred only because the declaration could not be parsed."
  fi
  # THE not-sprint-ids: BLOCK, read by the same extractor. A column-0 header line that is not
  # exactly `not-sprint-ids:` (an inline value, trailing whitespace, a CR), a non-blank line inside
  # the block that is not two spaces then a non-space, a header with no readable entry beneath it,
  # and an entry that cannot be a mask are each named here so a typo is never silently inert.
  # One awk pass names the first two shapes; the block runs from the exact header to the next line
  # whose first character is not whitespace. A tab or CR is shown as \t or \r.
  grep -qE '^not-sprint-ids:' "$CONSUMER_AREAS_REL" || exit 0
  _nsi="$(block_of not-sprint-ids "$CONSUMER_AREAS_REL" 2>/dev/null)" || syntax_unread "$CONSUMER_AREAS_REL"
  awk -v f="$CONSUMER_AREAS_REL" '
    function shown(s) { gsub(/\t/, "\\t", s); gsub(/\r/, "\\r", s); return s }
    /^not-sprint-ids:/ && $0 != "not-sprint-ids:" {
      printf "UNREADABLE DECLARATION: %s carries a %cnot-sprint-ids:%c header line %c%s%c that is not exactly %cnot-sprint-ids:%c (a value, trailing whitespace or a carriage return on the same line), so it is not read. Put the header alone on its line at column 0 and each id on its own line beneath it, indented exactly two spaces.\n", f, 39, 39, 39, shown($0), 39, 39, 39
    }
    $0 == "not-sprint-ids:" { b = 1; next }
    b && /^[^[:space:]]/ { b = 0 }
    b && $0 !~ /^[[:space:]]*$/ && $0 !~ /^  [^ ]/ {
      printf "UNREADABLE DECLARATION: %s %cnot-sprint-ids:%c line %c%s%c is not read: an entry is indented exactly two spaces, then the id, with no tab.\n", f, 39, 39, 39, shown($0), 39
    }' "$CONSUMER_AREAS_REL"
  if grep -qxE 'not-sprint-ids:' "$CONSUMER_AREAS_REL" && [ -z "$_nsi" ]; then
    printf '%s\n' "UNREADABLE DECLARATION: ${CONSUMER_AREAS_REL} carries a 'not-sprint-ids:' header with no readable entry beneath it, so no id is declared. Indent each id exactly two spaces beneath the header."
  fi
  [ -n "$_nsi" ] || exit 0
  _bad_list="$(nsi_filter 0 <<<"$_nsi")" || { echo "$PROG: could not check the 'not-sprint-ids:' entries in ${CONSUMER_AREAS_REL}; the entry filter failed." >&2; exit 2; }
  [ -n "$_bad_list" ] || exit 0
  while IFS= read -r _bad; do
    printf '%s\n' "UNREADABLE DECLARATION: ${CONSUMER_AREAS_REL} 'not-sprint-ids:' entry '${_bad}' is not read: an entry is one id exactly as a filename component spells it, with no '/', whitespace or control character, and carrying a sprint-token shape of its own (an entry with none would mask nothing)."
  done <<<"$_bad_list"
  exit 0
fi

CORE_AREAS="$(areas_of "$GRAMMAR")" || grammar_unread
[ -n "$CORE_AREAS" ] || { echo "$PROG: extracted ZERO areas from $GRAMMAR. Without them every area is inferred and every caller reports nothing." >&2; exit 2; }

# THE CONSUMER'S OWN AREAS ARE READ, NOT ONLY POINTED AT. Core prescribes the grammar; the
# CONSUMER declares its own areas. Declaring one is the act that stops it being inferred, and
# that is only true if something reads the declaration -- a remedy pointing at a file no reader
# consults is the inert-mechanism class.
CONSUMER_AREAS=""
if [ -n "$CONSUMER_AREAS_REL" ] && [ -f "$CONSUMER_AREAS_REL" ]; then
  CONSUMER_AREAS="$(areas_of "$CONSUMER_AREAS_REL")" || consumer_unread
fi

printf '%s\n%s\n' "$CORE_AREAS" "$CONSUMER_AREAS" | grep -E '.' | sort -u
exit 0
}
# Executed, it runs; sourced, it has defined apc_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
apc_main "$@"
