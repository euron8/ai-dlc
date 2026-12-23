#!/usr/bin/env bash
# sprint-status.sh — the PRODUCER + READER of the sprint-status envelope.
#
# THE SCHEMA IS NOT IN THIS FILE. It is in schemas/sprint-status.json, which this script LOADS:
# the key grammar, the field list, and the header text all come from there.
#
# Why this exists (v0.75.0): sprint-status.yaml was the only major pipeline artifact with no
# mechanical producer in core/ — no creator, no template, no schema, no rotation. `sprint_id`, the
# pipeline's sprint identity, was derived by ~25 lines of PROSE in route.md Step 6 that the model
# executed by hand ("mechanically derived" there meant "by rule", not "by code"). Getting it wrong
# stamps every draft of the sprint one number off, permanently, in the filename.
#
# Usage:
#   sprint-status.sh --render                  # print the canonical BEGIN/END GENERATED header
#   sprint-status.sh --check <file>            # fail if <file>'s envelope is missing/malformed
#   sprint-status.sh sprint-id [--root <dir>]  # print the resolved sprint_id (route.md Step 6)
#   sprint-status.sh roll --sprint <N> [--name <s>] [--variant <s>] [--intensity <s>] [--root <dir>]
#                                              # freeze-of-closed-sprint + roll-forward; every
#                                              # refusal is decided before any write (two phases)
#   sprint-status.sh check-stories [--require-done] [--sprint <N>] [--root <dir>]
#                                              # gate-validation.md Check 5: every story entry's
#                                              # `status:` equals the status in the story file it
#                                              # names, in every canonical copy; `deferred_acs`
#                                              # parsed, compared across views, owed ids printed.
#                                              # --require-done (deploy-validate.md section 1): an
#                                              # entry whose `status:` is not `done` is also a
#                                              # FINDING. It keys on STATUS ONLY: a `done` entry
#                                              # with no `deferred_acs` field stays a REPORT, as
#                                              # without the flag, because a pre-field envelope
#                                              # would otherwise wedge. Measured on the reference
#                                              # consumer's s316 at its HEAD 73b2943f: 17 of 17
#                                              # entries `review`, each named in a gate-3 section.
#                                              # --story <key|story-file|gate index> (check-stories
#                                              # and derive-stories): only the entries it names, as
#                                              # story_selector_keys resolves it (an entry key
#                                              # verbatim; a story file by basename; `1-4`/`1.4`
#                                              # through its story file, else stem-names). An index
#                                              # is never matched against a key literally. A filter
#                                              # that selects no entry compares nothing (exit 4 / 3),
#                                              # except under --lead-root <dir> when <dir>'s views
#                                              # carry the entry: SKIP (exit 5, story-absent).
#   sprint-status.sh story-status --ref <sha> [--root <repo>] <story-file>
#                                              # ONE story's status and its implementation-view
#                                              # row's status, both read AT <sha> (git show),
#                                              # never the working tree. validate-handoff-evidence.sh
#                                              # calls it at gate 1's frozen sha.
#   sprint-status.sh list-stories --ref <sha> [--root <repo>]
#                                              # every implementation-view entry AT <sha>:
#                                              # key, status, declared file:, resolved file;
#                                              # exit 2 when the view gives no answer there.
#                                              # merge-review-shards.sh STORY-BIND reads it.
#   sprint-status.sh view-history --ref <sha> [--base <sha>] [--root <repo>] <story-file>
#                                              # every declared `file:` value some commit of the
#                                              # implementation view added or removed, from the
#                                              # commit that created the sprint's stories directory
#                                              # (by ancestry) to <sha>; `since` line first, exit 2
#                                              # on any git error, a shallow repository, a story
#                                              # outside that directory, or a `sprint:` that differs
#                                              # at --base. merge-review-shards.sh STORY-BIND reads it.
#   sprint-status.sh derive-stories [--check] [--story <yaml key>] [--sprint <N>] [--root <dir>]
#                                              # the WRITE half of that same join: rewrite each
#                                              # derivable field's value from the story file;
#                                              # --story limits it to that one entry in each view
#                                              # (no entry of that key: exit 3, nothing written)
#   sprint-status.sh list-stories [--resolved] [--root <dir>]
#                                              # one line per IMPLEMENTATION-view entry, in yaml
#                                              # order: `<key>\t<status>\t<file>`, `-` for an
#                                              # absent field; --resolved adds a fourth column,
#                                              # the root-relative file resolve_story_file picks
#                                              # under the view's `sprint:` (`-` for none or
#                                              # several; exit 2 when the view has no `sprint:`).
#                                              # validate-gate3-tables.sh check 7 reads that
#                                              # form. The working tree, never a ref; the
#                                              # same root and canonical path check-stories reads,
#                                              # through the same entry parser. The planning view
#                                              # is never read. Exit 0 printed (empty allowed: no
#                                              # `stories:` key, or roll's empty block), 2 with ONE
#                                              # stderr line when unevaluable — no canonical on
#                                              # disk, unreadable, or a `stories:` block that
#                                              # yields no entry key (the LIST form).
#   sprint-status.sh list-edges [--holds] [--root <dir>]
#                                              # one line per `needs_tip` edge (a story file's
#                                              # frontmatter key: ONE inline list of story names):
#                                              # `<key>\t<pred key>\t<pred token>`, the token
#                                              # `dev/sprint-<N>/story-<e>-<i>` from the predecessor's
#                                              # FILE name and `s<N>/stories/` directory; --holds
#                                              # prints per edge the exact `bash scripts/ai-dlc/snapshot-update.sh
#                                              # --open-item 'held: <key> until <token> since <epoch>'`
#                                              # (epoch: AI_DLC_NOW, else now). Exit 0 (empty: no key),
#                                              # 2 with ONE stderr line: a name resolving to no story,
#                                              # a self-edge, a cycle, a predecessor with no
#                                              # s<N>/stories/story-<e>-<i>-*.md file, a block list.
#
# DERIVE-STORIES, AND WHY THE FIELD SET IS DECLARED RATHER THAN CONSTANT. `check-stories` reads
# the entry-to-story-file join and reports drift; nothing in core could write the derived value
# back, so a consumer that wanted that kept its own tool. The one that exists derives NINE fields
# while schemas/sprint-status.json declares TWO story-entry fields, exactly ONE of which is among
# the nine. Hand-listing the other eight in core would be a second home for a schema — I28 and I48
# both bite — so the CONSUMER declares them, in the file the contract names as
# `consumer_story_fields_file:`, and core owns everything else: the parse, both canonical views,
# the story-file resolution, the frontmatter read and the byte-verbatim write.
#
# `status` IS NOT DECLARABLE. It comes from the schema's own `story_entry_fields`, because it is
# the field Check 5 depends on and a consumer must not be able to declare its way out of it. The
# declaration ADDS to that floor and cannot subtract from it.
#
# THE WRITE IS BYTE-VERBATIM EXCEPT FOR THE VALUE TOKEN, and that is a requirement rather than a
# courtesy: this envelope is hand-edited by six actors across a sprint, so a tool that re-emits it
# loses their inline comments, their field order and their block scalars on every run.
#
# CHECK 5 HAD NO ENFORCER. Its own text says "Run: Read both files, compare status values
# programmatically" and core shipped no program — enforcement-map.yaml carried `enforcer: []` for it
# while dev.md, qa.md, code-reviewer.md, implementation.md and retro.md all restate the duty. The
# reference consumer wrote the executable core described, three times, and each one went vacuously
# green at least once: one globbed `story-<N>-*` at a corpus named `story-S<N>-*` and printed
# "checked 0 story files" beside its success line; one compared zero derivable fields for a whole
# sprint and reported clean; one read a `**Status:**` block that its own story files no longer
# carried. `check-stories` is core's version, and the count is part of its contract: it prints how
# many entries it parsed and how many comparisons it made, and it never exits 0 on zero.
#
# BOTH MODES COUNT DISTINCT STORIES AND PRINT THE PER-VIEW WORK SEPARATELY. The two canonical
# views carry the same sprint's `stories:` mapping, so a per-view sum reports one story as two.
# `derive-stories` did exactly that for four releases, on the summary line whose count is the
# contract, and its `--check` — the mode a gate runs — printed no entry count at all. That number
# is the only half of the envelope-vs-corpus comparison core can supply: the derive resolves files
# FROM the entries, so it can never see a story file the envelope omits, and the consumer's own
# membership rule is what supplies the other side. Core owns the denominator; it does not own,
# and must not infer, which files on disk are stories.
#
# ROTATION HAPPENS AT PIPELINE START, NOT AT CLOSE. `roll` freezes the closed sprint to
# s<N>/sprint-status.yaml and writes the new envelope in ONE step. A rotate-at-close prunes the
# `status: done` block that sprint-id must read and leaves a preamble-only file; the reference
# consumer did that until it retired its close-sweep. Rotating at start keeps the predecessor's
# terminal state readable exactly until its successor exists, and sprint-id REFUSES a
# preamble-only canonical (exit 1) rather than reconstruct the number from the frozen archives.
#
# ROLL IS TWO PHASES. Phase 1 reads every view and decides its outcome with NO write, collecting
# EVERY refusal: a view not closed, a divergent freeze, a divergent BMAD relocation target, a freeze
# slot or relocation target that exists and is not a regular file, a slot directory s<N> that exists
# and is not a directory, a view AHEAD of the target, views
# that disagree on `sprint:` (rule 5's text; a view already at the target is exempt only when every
# view behind it is at exactly target-1, the half-rolled tree a re-run completes), and a
# preamble-only view beside a view that would be written (sprint-id's degenerate-view text, exit 1).
# Any refusal exits (3, or 1 when the only refusal is the degenerate view) before a byte is written,
# naming every refusing view and path, each with a remedy. Phase 2 performs the writes. It is NOT
# atomic: an I/O failure there exits 1 with the earlier writes in place.
#
# A BMAD COPY IN A FREEZE SLOT IS NOT A FREEZE. A slot file with no top-level `sprint:` and a
# column-0 `development_status:` key is a BMAD sprint-status the BMAD planner wrote there; roll
# moves it byte-for-byte (os.replace) to s<N>/bmad-sprint-status.yaml and writes the real freeze
# into the slot, or removes the slot copy when that name already holds identical bytes. Beside an
# identical legacy freeze it is relocated and nothing is written into the slot. DELIBERATE MISS: a
# BMAD refresh over a slot that already holds a freeze leaves both keys, which is a freeze that
# DIFFERS, and gets the atomic exit 3, not a relocation.
#
# Exit codes:
#   0  — success
#   1  — fail-closed (schema unreadable, canonical malformed, byte-verify failed)
#        sprint-id also: a canonical exists with no top-level `sprint:` key (preamble-only). The
#        current-state record is gone; the number is never re-derived from the frozen archives.
#   2  — usage error
#   3  — HARD_BLOCK: the two canonical copies disagree on `sprint:`. Never guess which is
#        authoritative (route.md Step 6 rule 5). Surface both and wait for the operator.
#        derive-stories also: MATCHED NO STORY FILES. Compared nothing because there was nothing
#        to compare against, which is not the same answer as compared-and-clean.
#        close also: a story in some view still carries `deferred_acs` ids, or carries the field
#        in a shape this parser cannot read as a list. Refused before ANY view is written — an AC
#        still owed to deploy-validate §4b must not be stamped closed (schema $deferred_acs_comment).
#   4  — check-stories only: NOTHING WAS COMPARED (no canonical on disk, or no `stories:` key in
#        the sprint that is live). Its own code, never folded into 0, because "compared nothing"
#        and "compared and found no drift" are the two states every consumer implementation of
#        this check conflated. Check 5's prose decides which is acceptable: at an implementation
#        gate a 4 FAILS (a sprint in flight with no story entries), at a planning-phase gate it is
#        the exemption that check already states.
#        derive-stories also: it MATCHED story files and some story got ZERO comparisons — every
#        declared field, `status` included, was unreadable for it. Same distinction, one grain
#        down, and it is separate from 3 because "found nothing to read" and "read nothing from
#        what it found" have different remedies.
#   5  — check-stories and derive-stories with --story and --lead-root only: the filter selects NO
#        entry in --root's canonical copies and at least one in --lead-root's (`SKIPPED
#        reason=story-absent`): the story's entry is absent from the story worktree, as in one
#        branched before the story was added to the sprint. Its own code so a caller can SKIP it
#        without skipping 3 or 4. An entry absent from both trees is the empty filter's 4 / 3.
#
# Compatible with bash 3.2+ and Python 3 stdlib (no PyYAML — hence JSON for the schema, and a line
# parser for the flat YAML envelope, matching validate-audit-anchors.sh).

# --- AI_DLC_ROOT ------------------------------------------------------------
# Resolve the project root by walking UP for a marker, never by a fixed number of
# `..` hops. This script runs from three layouts:
#   <root>/core/scripts/X      distribution
#   <root>/scripts/ai-dlc/X    consumer, v0.126.0+
#   <root>/scripts/X           consumer, pre-v0.126.0
# and no fixed hop count fits all three. v0.126.0 moved the validators one level
# deeper, which silently turned every `dirname $0/..` root into <root>/scripts —
# here that put .claude/schemas/ out of reach and every invocation failed closed.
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
ss_main() {
set -uo pipefail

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

SCRIPT_DIR="$AI_DLC_SELF_DIR"

# Resolve the schema in both layouts (distribution core/schemas, consumer .claude/schemas), with an
# env override for tests. No built-in copy: if it cannot be found we fail closed, never guess.
# Script-relative first — that is the package this copy shipped in — then the resolved root.
# The INSTALL root, walked up from this script's own directory, is the LAST candidate: in the
# consumer layout the script-relative one is scripts/schemas/, which never exists, so an override
# naming a root with no .claude/schemas/ failed closed (BL-300). Last, as in BL-299's pair, so a
# root carrying its own schema still wins. An empty walk adds no candidate.
AI_DLC_INSTALL_ROOT="$(ai_dlc_resolve_root "$AI_DLC_SELF_DIR" || true)"
if [ -n "${AI_DLC_SPRINT_STATUS_SCHEMA:-}" ] && [ -f "${AI_DLC_SPRINT_STATUS_SCHEMA}" ]; then
  SCHEMA="$AI_DLC_SPRINT_STATUS_SCHEMA"
elif [ -f "$SCRIPT_DIR/../schemas/sprint-status.json" ]; then
  SCHEMA="$(cd "$SCRIPT_DIR/../schemas" && pwd)/sprint-status.json"
elif [ -n "$AI_DLC_ROOT" ] && [ -f "$AI_DLC_ROOT/core/schemas/sprint-status.json" ]; then
  SCHEMA="$AI_DLC_ROOT/core/schemas/sprint-status.json"
elif [ -n "$AI_DLC_ROOT" ] && [ -f "$AI_DLC_ROOT/.claude/schemas/sprint-status.json" ]; then
  SCHEMA="$AI_DLC_ROOT/.claude/schemas/sprint-status.json"
elif [ -n "$AI_DLC_INSTALL_ROOT" ] && [ -f "$AI_DLC_INSTALL_ROOT/.claude/schemas/sprint-status.json" ]; then
  SCHEMA="$AI_DLC_INSTALL_ROOT/.claude/schemas/sprint-status.json"
else
  echo "sprint-status: FAIL — cannot find schemas/sprint-status.json (the source of truth; this" >&2
  echo "  script has no built-in copy and will not guess). Looked in $SCRIPT_DIR/../schemas/ and" >&2
  echo "  ${AI_DLC_ROOT:-<unresolved project root>}/{core,.claude}/schemas/ and" >&2
  echo "  ${AI_DLC_INSTALL_ROOT:-<unresolved install root>}/.claude/schemas/." >&2
  exit 1
fi

MODE=""; FILE=""; PROJECT_ROOT=""; SPRINT=""; NAME=""; VARIANT=""; INTENSITY=""; EVIDENCE=""; CLOSED_AT=""; RETRO_DOC=""

case "${1:-}" in
  --render)   MODE="render"; shift ;;
  --check)    MODE="check"; FILE="${2:-}"; shift 2 2>/dev/null || shift ;;
  sprint-id)  MODE="sprint-id"; shift ;;
  roll)       MODE="roll"; shift ;;
  close)      MODE="close"; shift ;;
  check-stories) MODE="check-stories"; shift ;;
  derive-stories) MODE="derive-stories"; shift ;;
  story-status) MODE="story-status"; shift ;;
  list-stories) MODE="list-stories"; shift ;;
  list-edges) MODE="list-edges"; shift ;;
  view-history) MODE="view-history"; shift ;;
  stem-names) MODE="stem-names"; shift ;;
  "")         echo "usage: sprint-status.sh --render | --check <file> | sprint-id | roll --sprint <N> | close --evidence <text> | check-stories [--require-done] [--sprint <N>] [--story <key|story-file|idx> [--lead-root <dir>]] | derive-stories [--check] [--sprint <N>] [--story <key|story-file|idx> [--lead-root <dir>]] | list-stories [--resolved] | story-status --ref <sha> [--root <repo>] <story-file> | view-history --ref <sha> [--base <sha>] [--root <repo>] <story-file> | stem-names --sprint <N> --keys <keys> <idx>" >&2; exit 2 ;;
  *)          echo "sprint-status: unknown command '$1'" >&2; exit 2 ;;
esac

DRY=""; REQUIRE_DONE=""; REF=""; BASE=""; WITH_KEY=""; KEYS=""; RESOLVED=""; STORY_ONLY=""; LEAD_ROOT=""; HOLDS=""
while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
    --story)     [ "$MODE" = "check-stories" ] || [ "$MODE" = "derive-stories" ] || { echo "sprint-status: --story is a flag of check-stories and derive-stories" >&2; exit 2; }
                 STORY_ONLY="${2:-}"; shift 2 2>/dev/null || shift
                 [ -n "$STORY_ONLY" ] || { echo "sprint-status: --story takes an entry key, a story file or a gate index" >&2; exit 2; } ;;
    --lead-root) [ "$MODE" = "check-stories" ] || [ "$MODE" = "derive-stories" ] || { echo "sprint-status: --lead-root is a flag of check-stories and derive-stories" >&2; exit 2; }
                 LEAD_ROOT="${2:-}"; shift 2 2>/dev/null || shift
                 [ -n "$LEAD_ROOT" ] || { echo "sprint-status: --lead-root takes the lead checkout's root" >&2; exit 2; } ;;
    --resolved)  [ "$MODE" = "list-stories" ] || { echo "sprint-status: --resolved is a flag of list-stories" >&2; exit 2; }
                 RESOLVED="1"; shift ;;
    --holds)     [ "$MODE" = "list-edges" ] || { echo "sprint-status: --holds is a flag of list-edges" >&2; exit 2; }
                 HOLDS="1"; shift ;;
    --with-key)  [ "$MODE" = "view-history" ] || { echo "sprint-status: --with-key is a flag of view-history" >&2; exit 2; }
                 WITH_KEY="1"; shift ;;
    --keys)      [ "$MODE" = "stem-names" ] || { echo "sprint-status: --keys is a flag of stem-names" >&2; exit 2; }
                 KEYS="${2:-}"; shift 2 2>/dev/null || shift ;;
    --ref)       [ "$MODE" = "story-status" ] || [ "$MODE" = "list-stories" ] || [ "$MODE" = "view-history" ] || { echo "sprint-status: --ref is a flag of story-status, list-stories and view-history" >&2; exit 2; }
                 REF="${2:-}"; shift 2 2>/dev/null || shift ;;
    --base)      [ "$MODE" = "view-history" ] || { echo "sprint-status: --base is a flag of view-history" >&2; exit 2; }
                 BASE="${2:-}"; shift 2 2>/dev/null || shift ;;
    --require-done) [ "$MODE" = "check-stories" ] || { echo "sprint-status: --require-done is a flag of check-stories" >&2; exit 2; }
                 REQUIRE_DONE="1"; shift ;;
    --check)     [ "$MODE" = "derive-stories" ] || { echo "sprint-status: --check is a mode of its own, or a flag of derive-stories" >&2; exit 2; }
                 DRY="1"; shift ;;
    --root)      PROJECT_ROOT="${2:-}"; shift 2 ;;
    --sprint)    SPRINT="${2:-}"; shift 2 ;;
    --name)      NAME="${2:-}"; shift 2 ;;
    --variant)   VARIANT="${2:-}"; shift 2 ;;
    --intensity) INTENSITY="${2:-}"; shift 2 ;;
    --evidence)  EVIDENCE="${2:-}"; shift 2 ;;
    --closed-at) CLOSED_AT="${2:-}"; shift 2 ;;
    --retro-doc) RETRO_DOC="${2:-}"; shift 2 ;;
    -*)          echo "sprint-status: unknown option '$1'" >&2; exit 2 ;;
    *)           if { [ "$MODE" = "story-status" ] || [ "$MODE" = "view-history" ] || [ "$MODE" = "stem-names" ]; } && [ -z "$FILE" ]; then FILE="$1"; shift
                 else echo "sprint-status: unknown option '$1'" >&2; exit 2; fi ;;
  esac; [ "$#" -lt "$_args_left" ] || { echo "sprint-status: $1 needs a value" >&2; exit 2; }
done
if { [ "$MODE" = "story-status" ] || [ "$MODE" = "view-history" ]; } && { [ -z "$REF" ] || [ -z "$FILE" ]; }; then
  echo "usage: sprint-status.sh $MODE --ref <sha> [--root <repo>] <story-file>" >&2; exit 2
fi

if [ "$MODE" = "check" ] && [ -z "$FILE" ]; then
  echo "usage: sprint-status.sh --check <file>" >&2; exit 2
fi
if [ "$MODE" = "check" ] && [ ! -r "$FILE" ]; then
  echo "sprint-status: FAIL — cannot read '$FILE'" >&2; exit 1
fi
if [ "$MODE" = "roll" ] && [ -z "$SPRINT" ]; then
  echo "usage: sprint-status.sh roll --sprint <N>" >&2; exit 2
fi
if [ "$MODE" = "close" ] && [ -z "$EVIDENCE" ]; then
  echo "usage: sprint-status.sh close --evidence <text> [--sprint <N>] [--closed-at <date>] [--retro-doc <path>]" >&2; exit 2
fi

[ -n "$PROJECT_ROOT" ] || PROJECT_ROOT="$(pwd)"

command -v python3 >/dev/null 2>&1 || { echo "sprint-status: FAIL — python3 required" >&2; exit 1; }

# The derivable-field list's LOCATION comes from the contract's declaration, never from a literal
# here — a reader that restates the path passes every agreement check while the declaration moves
# out from under it. Both layouts, because this script runs in both. An UNREADABLE contract is not
# an error here: the derive's own arm reports it as a worklist and exits 0, exactly as the trunk
# audit does, so a consumer that predates the declaration is not wedged by it.
STORY_FIELDS_FILE=""
for _lc in "$PROJECT_ROOT/.claude/skills/ai-dlc/layer-contract.yaml" \
           "$PROJECT_ROOT/core/skills/ai-dlc/layer-contract.yaml"; do
  [ -f "$_lc" ] || continue
  _rel="$(sed -n 's/^consumer_story_fields_file:[[:space:]]*//p' "$_lc" | head -1 | sed 's/[[:space:]]*$//')"
  [ -n "$_rel" ] && STORY_FIELDS_FILE="$PROJECT_ROOT/$_rel"
  STORY_FIELDS_REL="$_rel"
  break
done

# `python3 -I`: isolated, so neither the caller's cwd (sys.path[0] for `-`) nor PYTHONPATH nor user site-packages can
# supply a module this program imports; a planted json.py there would otherwise answer story-status and view-history
# for STORY-BIND. The body imports the standard library only, and every input arrives in the variables below.
MODE="$MODE" FILE="$FILE" SCHEMA="$SCHEMA" PROJECT_ROOT="$PROJECT_ROOT" \
SPRINT="$SPRINT" NAME="$NAME" VARIANT="$VARIANT" INTENSITY="$INTENSITY" \
EVIDENCE="$EVIDENCE" CLOSED_AT="$CLOSED_AT" RETRO_DOC="$RETRO_DOC" \
DRY="$DRY" REQUIRE_DONE="$REQUIRE_DONE" REF="$REF" BASE="$BASE" WITH_KEY="$WITH_KEY" KEYS="$KEYS" RESOLVED="$RESOLVED" STORY_ONLY="$STORY_ONLY" LEAD_ROOT="$LEAD_ROOT" HOLDS="$HOLDS" STORY_FIELDS_FILE="${STORY_FIELDS_FILE:-}" \
STORY_FIELDS_REL="${STORY_FIELDS_REL:-}" SELF_DIR="$SCRIPT_DIR" \
GIT_NO_REPLACE_OBJECTS=1 GIT_GRAFT_FILE=/dev/null/ai-dlc-no-grafts python3 -I - <<'PY'
import json, os, re, sys
from pathlib import Path

mode   = os.environ["MODE"]
schema = json.loads(Path(os.environ["SCHEMA"]).read_text())
root   = Path(os.environ["PROJECT_ROOT"])

KEYS       = schema["keys"]
SPRINT_RE  = re.compile(KEYS["sprint_re"],       re.M)
STATUS_RE  = re.compile(KEYS["status_re"],       re.M)
HOUSE_RE   = re.compile(KEYS["housekeeping_re"], re.M)
STORIES_RE = re.compile(KEYS["stories_re"])
STORY_KEY_RE   = re.compile(KEYS["story_key_re"])
STORY_FIELD_RE = re.compile(KEYS["story_field_re"])
DEFERRED_ID_RE = re.compile(KEYS["deferred_ac_id_re"])
# Not a valid field name, so no reader keyed on a declared field can ever collide with it.
DEFERRED_MISINDENT = "deferred_acs!misindented"

SFILE         = schema["story_file"]
# A TEMPLATE, NOT A PATH. The sprint slot moved out of the story FILENAME and into the DIRECTORY
# (artifact-path-grammar.md rule 2), so the corpus location is a function of the sprint rather than
# a constant. Read from the schema, never restated here: I84 binds the single home.
STORIES_DIR_T = SFILE["stories_dir"]
SPRINT_SLOT   = SFILE["stories_dir_sprint_placeholder"]
FM_STATUS_RE  = re.compile(SFILE["frontmatter_status_re"], re.M)
HDR_STATUS_RE = re.compile(SFILE["header_status_re"],      re.M)
HDR_CUT_RE    = re.compile(SFILE["header_value_cut"])

def fail(msg, code=1):
    sys.stderr.write("sprint-status: FAIL — %s\n" % msg)
    sys.exit(code)

# The two canonical copies. The collapse to a single path is a later release; until then sprint-id
# must honour route.md Step 6 rule 5 (copies disagree -> HARD_BLOCK), so it reads BOTH.
VIEWS = {
    "implementation": root / "_bmad-output/implementation-artifacts/sprint-status.yaml",
    "planning":       root / "_bmad-output/planning-artifacts/sprint-status.yaml",
}
# implementation is the primary: it is where every writer already writes (dev, code-reviewer, the
# lead at three steps) and where the one unattended runtime reader (ai-dlc-precompact.sh) points.
PRIMARY = "implementation"

# THE FREEZE DESTINATION IS THE PATH GRAMMAR'S, AND THE OLD SPELLING IS STILL READABLE.
# `roll` composed `<area>/sprint-status/sprint-<N>.yaml` until v0.341.0 — the PRE-MIGRATION form.
# `migrate-artifact-paths.sh` maps exactly that path onto `<area>/s<N>/sprint-status.yaml`, and
# `validate-artifact-paths.sh` BLOCKS on it, so on a migrated consumer the next genuine roll wrote
# a path that failed their own pre-push. Measured with a control in one tree: the old form was the
# single BLOCKING row and the migrated sibling was not reported at all.
#
# THE WRITER MOVES; THE OLD SPELLING STAYS READABLE. Every consumer that has not run the migration
# still holds its history under the old spelling, so `roll`'s idempotency check honours a freeze in
# EITHER form rather than mint a second archive beside it. No resolver reads these archives: the
# current sprint comes from the canonical's own `sprint:` + `status:` (resolve_sprint_id).
#
# THE SLOT CAN HOLD SOMETHING THAT IS NOT A FREEZE. The BMAD planner, pointed at a sprint's slot,
# writes its own sprint-status there (no `sprint:`, a `development_status:` map). is_bmad_copy()
# recognises it per view, and roll relocates it to BMAD_RELOCATED_NAME beside the slot instead of
# refusing — see the file header for the two-phase rule that decides it with no write first.
def frozen_path(view, n):
    """The grammar form: the sprint slot is the DIRECTORY, never the basename."""
    return VIEWS[view].parent / ("s%d" % n) / "sprint-status.yaml"

def legacy_frozen_path(view, n):
    """The pre-migration form. Read, never written."""
    return VIEWS[view].parent / "sprint-status" / ("sprint-%d.yaml" % n)

# A BMAD sprint-status copy in a freeze slot: no top-level `sprint:` AND a column-0
# `development_status:` key, block or inline (`{}`), bare, commented, or with a value.
BMAD_DEV_STATUS_RE = re.compile(r"^development_status:(?:[ \t]*$|[ \t]*\{|[ \t]*#|[ \t]+\S)", re.M)
BMAD_RELOCATED_NAME = "bmad-sprint-status.yaml"

def is_bmad_copy(text):
    """True iff `text` is a BMAD-written sprint-status, never a freeze. A file with a `sprint:` key
    is a freeze whatever else it carries; a file with neither key is not recognisably BMAD."""
    return parse(text)[0] is None and BMAD_DEV_STATUS_RE.search(text) is not None

def not_a_file(p):
    """True iff something is at `p` (a dangling symlink included) and it is not a regular file:
    roll can neither freeze into it nor move a BMAD copy onto it, so phase 1 refuses it."""
    return os.path.lexists(str(p)) and not p.is_file()

def parse(text):
    """Return (sprint:int|None, status:str|None). None means the key is absent: a preamble-only
    canonical, which `sprint-id` and `close` refuse and `roll` steps past."""
    m = SPRINT_RE.search(text)
    s = STATUS_RE.search(text)
    return (int(m.group(1)) if m else None,
            s.group(1) if s else None)

def view_newlines(text):
    """A view read from a ref, with the newlines a working-tree read_text() gives: `\\r\\n` and a lone
    `\\r` become `\\n`, so a CRLF view parses as the same view rather than as one with no `sprint:`."""
    return text.replace("\r\n", "\n").replace("\r", "\n")

def read_view(view):
    p = VIEWS[view]
    if not p.is_file():
        return None
    return parse(p.read_text())

def render_header():
    return "\n".join(schema["header_lines"])

def rule5_msg(sprints):
    """route.md Step 6 rule 5's refusal text. ONE home: sprint-id and roll print the same words."""
    detail = ", ".join("%s=%s" % (v, n) for v, n in sorted(sprints.items()))
    return ("the two sprint-status.yaml copies disagree on `sprint:` (%s). Never guess which is "
            "authoritative — surface both and wait (route.md Step 6 rule 5, Rule 11 HARD_BLOCK)."
            % detail)

def degenerate_msg(degenerate):
    """A degenerate (preamble-only) view's refusal and remedy. ONE home: sprint-id and roll."""
    return ("the current-state record is gone: %s exist%s with no top-level `sprint:` key. The "
            "current sprint is read ONLY from that record (`sprint: <N>` + `status:`), never "
            "derived from the frozen archives. Restore `sprint: <N>` and `status:` (`done` if "
            "sprint <N> closed) in %s before anything resolves."
            % (", ".join(str(VIEWS[v]) for v in degenerate), "s" if len(degenerate) == 1 else "",
               "that file" if len(degenerate) == 1 else "each"))

def resolve_sprint_id():
    """The mechanical replacement for route.md Step 6's prose. Every branch below is a state that
    actually occurs in a real tree — including the preamble-only one the prose has no case for."""
    seen = {}
    for v in VIEWS:
        r = read_view(v)
        if r is not None:
            seen[v] = r

    # Rule 5: the copies disagree on `sprint:` -> HARD_BLOCK. Never guess.
    sprints = {v: r[0] for v, r in seen.items() if r[0] is not None}
    if len(set(sprints.values())) > 1:
        fail(rule5_msg(sprints), code=3)

    order = [PRIMARY] + [v for v in VIEWS if v != PRIMARY]
    rec = next((seen[v] for v in order if v in seen), None)

    # Rule 2: no copy on disk at all -> greenfield.
    if rec is None:
        return 1

    # THE CURRENT-STATE RECORD IS THE CANONICAL'S OWN `sprint:` + `status:` LINES, and nothing
    # else. `close` writes `status: done` beside the `sprint:` it leaves in place, and `roll` replaces
    # both only when the successor exists, so a tree driven by core's own writers always carries
    # them. History is never read here: a resolver that derives the current sprint from the frozen
    # `s<N>/` archives returns a different answer the moment those archives are deleted, and
    # deleting history must change nothing.
    #
    # A view that EXISTS with no `sprint:` key is therefore a destroyed record, never a state to
    # resolve. Read as greenfield it re-stamps a live project from 1 and destroys the prior
    # sprint's drafts, and every scoped reader silently collapses to `s1/`. It REFUSES, the same
    # exit `close` gives the same state, and it refuses when ANY view is degenerate — even beside a
    # view that does carry the key — because that is the tree `close` would refuse too, and
    # picking the readable copy is a guess about which one the operator meant to keep.
    degenerate = sorted(v for v, r in seen.items() if r[0] is None)
    if degenerate:
        fail(degenerate_msg(degenerate), code=1)

    sprint, status = rec

    # Rule 3: the prior sprint is closed and a new pipeline is starting.
    if status == "done":
        return sprint + 1
    # Rule 4: still in flight — this is a re-plan, not a new sprint.
    return sprint

def check_file(path):
    text = Path(path).read_text()
    sprint, status = parse(text)
    problems = []
    if sprint is None:
        problems.append("missing required top-level `sprint: <N>` (integer)")
    if status is None:
        problems.append("missing required top-level `status: <value>`")
    for m in HOUSE_RE.finditer(text):
        n = int(m.group(1))
        if sprint is not None and n != sprint:
            problems.append("`sprint_%d_housekeeping:` does not match `sprint: %d`" % (n, sprint))
    if problems:
        for p in problems:
            sys.stderr.write("sprint-status: %s: %s\n" % (path, p))
        return 1
    return 0

def write_verified(path, text, what):
    """Write, then read back and byte-compare. A write that is not read back is a claim, not a
    fact — the reference consumer shipped a rotation that reported success while writing nothing."""
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)
    on_disk = path.read_text()
    if on_disk != text:
        fail("%s: post-write read-back DIVERGED at %s. Wrote %d bytes, read %d."
             % (what, path, len(text), len(on_disk)))

def roll():
    target = int(os.environ["SPRINT"])
    moved = []

    # CREATION. This artifact has never had a creator: no step file, no template, no installer seed
    # — it simply appeared, hand-written, on whichever sprint someone first needed it. If no view
    # exists, seed the PRIMARY one only. Seeding both would mint the second copy that the whole
    # two-view drift problem is made of.
    if not any(v.is_file() for v in VIEWS.values()):
        write_verified(VIEWS[PRIMARY], new_envelope(target), "create")
        print("sprint-status: created %s at sprint %d" % (VIEWS[PRIMARY], target))
        return 0

    # PHASE 1 — DECIDE. Every view is read and its outcome decided with NO write; every refusal is
    # collected, so one run names every refusing view and path, and any refusal exits before a byte
    # is written anywhere.
    seen = {}
    for view, canonical in VIEWS.items():
        if canonical.is_file():
            text = canonical.read_text()
            seen[view] = (text,) + parse(text)

    refusals = []   # (exit code, message)
    plans = []      # (view, relocate, freeze_text_or_None)

    # E: a view AHEAD of the target would be rolled backward.
    for view, (text, sprint, status) in seen.items():
        if sprint is not None and sprint > target:
            refusals.append((3, "%s canonical %s holds sprint %d, AHEAD of the target %d — rolling "
                             "would move it backward. Remedy: set `sprint:` in %s back to the "
                             "sprint it should hold, or re-run `sprint-status.sh roll --sprint %d`."
                             % (view, VIEWS[view], sprint, target, VIEWS[view], sprint)))

    # F: the views must agree on `sprint:` (rule 5). A view already AT the target is exempt only
    # when EVERY view behind it is at exactly target-1: that is the half of a half-rolled tree, and
    # completing it is what a re-run is for. Any other behind view (target-2 or older) beside a view
    # at the target is a disagreement no roll produced, so the target-level view joins the comparison.
    behind = {v: r[1] for v, r in seen.items() if r[1] is not None and r[1] < target}
    compared = dict(behind)
    if any(s != target - 1 for s in behind.values()):
        compared.update((v, r[1]) for v, r in seen.items() if r[1] == target)
    if len(set(compared.values())) > 1:
        refusals.append((3, rule5_msg(compared) + " Remedy: make %s carry the same `sprint:` and "
                         "`status:`, then re-run roll."
                         % " and ".join(str(VIEWS[v]) for v in sorted(compared))))

    for view, (text, sprint, status) in seen.items():
        if sprint is None or sprint >= target:
            continue                      # preamble-only, already rolled, or refused by E
        if status != "done":
            refusals.append((3, "%s canonical holds sprint %s with status '%s' — refusing to roll "
                             "forward to %d over a sprint that is not closed. Remedy: close it "
                             "(`sprint-status.sh close --evidence <text>` after its retro), or set "
                             "`status: done` in %s if it already closed, then re-run roll."
                             % (view, sprint, status, target, VIEWS[view])))
            continue

        slot = frozen_path(view, sprint)
        legacy = legacy_frozen_path(view, sprint)
        relocate = None
        if os.path.lexists(str(slot.parent)) and not slot.parent.is_dir():
            refusals.append((3, "%s: %s exists and is not a directory, so roll cannot freeze "
                             "sprint %d into it. Remedy: move %s aside, then re-run roll."
                             % (view, slot.parent, sprint, slot.parent)))
            continue
        if not_a_file(slot):
            refusals.append((3, "%s: the freeze slot %s exists and is not a regular file (a "
                             "directory, a broken symlink or another non-file), so roll cannot "
                             "freeze sprint %d into it. Remedy: move %s aside, then re-run roll."
                             % (view, slot, sprint, slot)))
            continue
        slot_is_freeze = slot.is_file()
        if slot_is_freeze:
            sb = slot.read_bytes()
            if is_bmad_copy(view_newlines(sb.decode("utf-8", errors="replace"))):
                slot_is_freeze = False
                bmad_target = slot.parent / BMAD_RELOCATED_NAME
                if not_a_file(bmad_target):
                    refusals.append((3, "%s: %s is a BMAD sprint-status copy and its relocation "
                                     "target %s exists and is not a regular file (a directory, a "
                                     "broken symlink or another non-file), so the copy cannot be "
                                     "moved there. Remedy: move %s aside, then re-run roll."
                                     % (view, slot, bmad_target, bmad_target)))
                    continue
                if bmad_target.is_file():
                    if bmad_target.read_bytes() == sb:
                        relocate = ("unlink", slot, bmad_target)
                    else:
                        refusals.append((3, "%s: %s is a BMAD sprint-status copy and its relocation "
                                         "target %s already exists with DIFFERENT bytes. Remedy: "
                                         "compare %s with %s; delete or rename the one that is not "
                                         "the BMAD run you want to keep, then re-run roll."
                                         % (view, slot, bmad_target, slot, bmad_target)))
                        continue
                else:
                    relocate = ("replace", slot, bmad_target)

        # An existing freeze in EITHER spelling is a freeze. Writing the grammar form beside a
        # legacy copy of the same sprint would mint the second archive that idempotency exists to
        # prevent — and on an unmigrated consumer the legacy copy is the only one there is.
        existing = slot if slot_is_freeze else (legacy if legacy.is_file() else None)
        if existing is not None:
            if existing.read_text() != text:
                refusals.append((3, "%s: %s already exists and DIFFERS from the canonical it would "
                                 "freeze. A partial close was completed by hand, or the archive "
                                 "was edited. Refusing to overwrite. Remedy: compare %s with %s; "
                                 "if the canonical is the record of sprint %d, delete %s, "
                                 "otherwise copy %s over %s; then re-run roll."
                                 % (view, existing, existing, VIEWS[view], sprint, existing,
                                    existing, VIEWS[view])))
                continue
            plans.append((view, relocate, None))
        else:
            plans.append((view, relocate, (slot, text)))

    # C: a preamble-only view beside a view that WOULD be written leaves a tree sprint-id refuses.
    # A tree where every existing view is preamble-only (or the rest are already at the target)
    # writes nothing and keeps the no-op below.
    degenerate = sorted(v for v, r in seen.items() if r[1] is None)
    if degenerate and behind:
        refusals.append((1, degenerate_msg(degenerate)))

    if refusals:
        sys.stderr.write("sprint-status: FAIL — roll refused, NOTHING was written (%d refusal%s):\n"
                         % (len(refusals), "" if len(refusals) == 1 else "s"))
        for _, msg in refusals:
            sys.stderr.write("  - %s\n" % msg)
        sys.exit(3 if any(c == 3 for c, _ in refusals) else 1)

    # PHASE 2 — WRITE. Not atomic: an I/O failure here exits 1 with the earlier writes in place.
    for view, relocate, freeze in plans:
        if relocate is not None:
            kind, src, dst = relocate
            try:
                if kind == "replace":
                    os.replace(str(src), str(dst))
                else:
                    src.unlink()
            except OSError as e:
                fail("%s BMAD relocation of %s -> %s failed: %s" % (view, src, dst, e))
            moved.append("%s -> %s" % (src, dst) if kind == "replace" else "%s (removed; identical to %s)" % (src, dst))
        if freeze is not None:
            write_verified(freeze[0], freeze[1], "%s freeze" % view)
            moved.append(str(freeze[0]))
        write_verified(VIEWS[view], new_envelope(target), "%s roll-forward" % view)
        moved.append(str(VIEWS[view]))

    if moved:
        print("sprint-status: rolled forward to sprint %d" % target)
        for m in moved:
            print("  %s" % m)
    else:
        print("sprint-status: already at sprint %d (no-op)" % target)
    return 0

def new_envelope(n):
    name      = os.environ.get("NAME") or ""
    variant   = os.environ.get("VARIANT") or ""
    intensity = os.environ.get("INTENSITY") or ""
    lines = ["sprint: %d" % n]
    if name:
        lines.append('name: "%s"' % name.replace('"', '\\"'))
    if variant:
        lines.append("variant: %s" % variant)
    lines.append("status: in_progress")
    if intensity:
        lines.append("validation_intensity: %s" % intensity)
    lines.append("stories:")
    lines.append("  # populated at stories-test-strategy. A MAPPING keyed by story id")
    lines.append("  # (story-%d-<M>:), never a list — a list form matches no reader." % n)
    return "\n".join(lines) + "\n"

def set_status_done(text):
    """Flip the top-level `status:` to done. First match only — the housekeeping block's indented
    `envelope_status` never matches STATUS_RE's `^status:` anchor, so this cannot touch it."""
    new, count = STATUS_RE.subn("status: done", text, count=1)
    if count == 0:
        fail("canonical has no top-level `status:` line to flip to done (schema-required field "
             "missing) — refusing to guess where the envelope begins.", code=1)
    return new

def upsert_housekeeping(text, n, evidence, closed_at, retro_doc):
    """Insert or replace THIS sprint's `sprint_<n>_housekeeping:` block. Idempotent: a second close
    with identical inputs rebuilds a byte-identical block, so close() then writes nothing."""
    body = ["  envelope_status: done",
            '  closure_evidence: "%s"' % evidence.replace("\\", "\\\\").replace('"', '\\"')]
    if closed_at:
        body.append("  closed_at: %s" % closed_at)
    if retro_doc:
        body.append("  retro_doc: %s" % retro_doc)
    block = ["sprint_%d_housekeeping:" % n] + body

    keypat = re.compile(r"^sprint_%d_housekeeping:[ \t]*(?:#.*)?$" % n)
    lines = text.split("\n")
    out, i, replaced = [], 0, False
    while i < len(lines):
        if keypat.match(lines[i]):
            # drop the existing block: the key line plus its indented/blank continuation lines
            i += 1
            while i < len(lines) and (lines[i] == "" or lines[i][:1] in (" ", "\t")):
                i += 1
            out.extend(block)
            replaced = True
        else:
            out.append(lines[i]); i += 1
    if not replaced:
        while out and out[-1] == "":
            out.pop()
        out.extend(block)
    result = "\n".join(out)
    return result if result.endswith("\n") else result + "\n"

def close():
    """Retro-close: flip status -> done and stamp the housekeeping block Check 3 reads. This is the
    producer the schema names ('written ONLY by sprint-status.sh close') and that never existed."""
    want = os.environ.get("SPRINT")
    want = int(want) if want else None
    evidence   = os.environ["EVIDENCE"]
    closed_at  = os.environ.get("CLOSED_AT") or ""
    retro_doc  = os.environ.get("RETRO_DOC") or ""

    existing = [(v, VIEWS[v]) for v in VIEWS if VIEWS[v].is_file()]
    if not existing:
        fail("no sprint-status.yaml canonical exists to close. A sprint must be rolled before it can "
             "be closed (sprint-status.sh roll).", code=1)

    # THE DEFERRED-AC REFUSAL RUNS OVER EVERY VIEW BEFORE THE WRITE LOOP, NOT INSIDE IT. Inside the
    # loop the implementation view would be stamped `done` before the planning view's owed AC was
    # read, and a refusal that leaves one view closed is the two-view drift route.md rule 5 exists
    # to stop. A malformed value refuses too: read as empty, it would close over the deferral.
    owed = []
    for view, canonical in existing:
        _st, entries = parse_story_entries(canonical.read_text())
        for key, fields, lineno in entries:
            state, ids = deferred_acs_of(fields)
            if state == "malformed":
                owed.append("[%s/%s] `deferred_acs` unreadable (%s, line %d)" % (view, key, ids, lineno))
            elif state == "ok" and ids:
                owed.append("[%s/%s] deferred_acs %s" % (view, key, ", ".join(ids)))
    if owed:
        fail("refusing to close: %d stor%s still owe%s an AC to deploy-validate §4b — %s. An id clears "
             "only on a ground in §4b's clearing list; a malformed value must be rewritten as one "
             "inline list. No view was written." % (len(owed), "y" if len(owed) == 1 else "ies",
                               "s" if len(owed) == 1 else "", "; ".join(owed)), code=3)

    written = []
    for view, canonical in existing:
        text = canonical.read_text()
        sprint, status = parse(text)
        if sprint is None:
            fail("%s canonical carries no `sprint:` key — cannot close a preamble-only envelope."
                 % view, code=1)
        if want is not None and sprint != want:
            fail("%s canonical holds sprint %d, but close was asked for sprint %d. Never guess which "
                 "is authoritative (route.md Step 6 rule 5)." % (view, sprint, want), code=3)
        new_text = upsert_housekeeping(set_status_done(text), sprint, evidence, closed_at, retro_doc)
        if new_text != text:
            write_verified(canonical, new_text, "%s close" % view)
            written.append(str(canonical))

    if written:
        print("sprint-status: closed sprint envelope (status: done + housekeeping)")
        for w in written:
            print("  %s" % w)
    else:
        print("sprint-status: already closed (no-op)")
    return 0

# --- check-stories: the mechanical half of gate-validation.md Check 5 -------------------------
# Everything below reports rather than skips. A story this cannot resolve, cannot read, or cannot
# find a status in is a FINDING; the only silence is a state where there is genuinely nothing to
# compare, and that state has its own exit code (4) so no caller can read it as clean.

def strip_value(v):
    """One YAML scalar, as this file's line parser sees it: quotes off, or inline comment off.
    The quoted branch is first because real `note:` values run to several hundred characters of
    prose containing every delimiter this function would otherwise cut on."""
    v = v.strip()
    if v[:1] in ("'", '"'):
        q = v[0]
        end = v.find(q, 1)
        return v[1:end] if end != -1 else v[1:]
    i = v.find(" #")
    if i != -1:
        v = v[:i]
    return v.strip()


def deferred_acs_of(fields):
    """(state, ids-or-why) for one entry's `deferred_acs`. state is one of:
      absent     — the entry carries no such field. Every legacy envelope, so NEVER a finding.
      ok         — one single-line inline list; `[]` gives no ids.
      malformed  — anything else, with the reason. NEVER folded into empty.

    THE EMPTY VALUE IS MALFORMED, AND THAT IS THE LOAD-BEARING LINE. parse_story_entries hands a
    block list (`deferred_acs:` then `- AC5` lines, deeper or at the field's own indent) to this
    function as the empty string, because a `- ` line is not a field line. Reading '' as "none
    deferred" is how a deferral written in ordinary YAML would close silently. A bare YAML null
    is refused with it: the one spelling of "none" is `[]`, which is also what the reviewer
    writes to say every live-ops AC was verified at the gate."""
    if DEFERRED_MISINDENT in fields:
        return ("malformed", fields[DEFERRED_MISINDENT])
    if "deferred_acs" not in fields:
        return ("absent", [])
    v = fields["deferred_acs"]
    if v == "":
        return ("malformed", "empty value — a block list or a bare null, not one inline `[..]` list")
    if not (v.startswith("[") and v.endswith("]")):
        return ("malformed", "`%s` is not one single-line `[..]` list (an unclosed `[` is a flow "
                             "list wrapped onto a second line)" % v)
    inner = v[1:-1].strip()
    if inner == "":
        return ("ok", [])
    ids = [t.strip() for t in inner.split(",")]
    bad = [t for t in ids if not DEFERRED_ID_RE.match(t)]
    if bad:
        return ("malformed", "`%s` carries a token that is not an AC id: %s"
                             % (v, ", ".join("`%s`" % b for b in bad)))
    return ("ok", ids)


def deferring_acs(path, root):
    """AC ids that carry `defers_to:` in a story file, as the validator's own `--list-defers`
    reports them (one grammar, no copy here). None when the validator is not beside this script.
    A str when it ran and failed: the first line of its stderr (an unclosed fence, a DISARM), which
    J1 prints as its own REPORT, because a failed listing read as "no id" hides the J1 REPORT."""
    import subprocess
    sib = Path(os.environ.get("SELF_DIR", "")) / "validate-ac-falsifiability.sh"
    if not sib.is_file():
        return None
    env = dict(os.environ)
    env["AI_DLC_PROJECT_ROOT"] = str(root)
    try:
        r = subprocess.run(["bash", str(sib), "--list-defers", str(path)],
                           stdout=subprocess.PIPE, stderr=subprocess.PIPE, env=env)
    except OSError as e:
        return "the listing did not start (%s)" % e
    if r.returncode != 0:
        first = r.stderr.decode("utf-8", "replace").strip().splitlines()
        return "exit %d: %s" % (r.returncode, first[0] if first else "no message")
    ids = []
    for ln in r.stdout.decode("utf-8", "replace").splitlines():
        parts = ln.split("\t")
        if len(parts) == 3 and parts[1] not in ids:
            ids.append(parts[1])
    return ids


def layered_owed(path):
    """live_ops + manual_operator from a story file's frontmatter `layered_ac_count`, or None
    when the file carries no such count. Those two layers are the ones stories-test-strategy.md
    defines as verified against production or by an operator — the ACs a gate-3 `done` cannot
    have discharged unless someone recorded that it did. Block and inline-flow forms both read;
    anything unreadable is None, because this feeds a REPORT and must not invent a number."""
    try:
        text = Path(path).read_text(errors="replace")
    except OSError:
        return None
    if not (text.startswith("---\n") or text.startswith("---\r\n")):
        return None
    end = text.find("\n---", 3)
    if end == -1:
        return None
    lines = text[4:end].split("\n")
    for i, ln in enumerate(lines):
        m = re.match(r"^layered_ac_count:[ \t]*(.*?)[ \t]*$", ln)
        if not m:
            continue
        found = {}
        if m.group(1).startswith("{"):
            for k, n in re.findall(r"([A-Za-z_]+)[ \t]*:[ \t]*([0-9]+)", m.group(1)):
                found[k] = int(n)
        else:
            for sub in lines[i + 1:]:
                if sub.strip() == "" or sub.lstrip().startswith("#"):
                    continue
                if sub[:1] not in (" ", "\t"):
                    break
                sm = re.match(r"^[ \t]+([A-Za-z_]+):[ \t]*([0-9]+)[ \t]*(?:#.*)?$", sub)
                if sm:
                    found[sm.group(1)] = int(sm.group(2))
        if "live_ops" not in found and "manual_operator" not in found:
            return None
        return found.get("live_ops", 0) + found.get("manual_operator", 0)
    return None


def parse_story_entries(text):
    """Parse the `stories:` mapping into [(key, {field: value}, lineno)].

    Returns (state, entries). state is one of:
      no-block    — the document carries no `stories:` key. A real state (a sprint before its
                    stories exist), reported, never a finding on its own.
      empty       — a `stories:` key whose block carries nothing but comments. This is exactly
                    what `sprint-status.sh roll` writes, so it is a legitimate freshly-rolled
                    sprint and NOT a finding — it counts toward "compared nothing" instead.
      ok          — a mapping with at least one entry.
      no-entries  — a `stories:` key whose block HAS content and still yields no entry key. THIS
                    IS A FINDING, not an empty result: it is what the LIST form (`- id: x`) and a
                    mis-indented block both look like, and reporting it as zero-stories-so-clean
                    is the vacuous green this check exists to end. The distinction from `empty` is
                    load-bearing and was measured: without it this fires on the output of core's
                    own `roll`.

    Indent is read RELATIVELY: entry keys sit at the indent of the first bare key under
    `stories:`, fields sit at the first deeper indent inside that entry, and anything deeper
    still (block scalars, wrapped prose) is neither."""
    lines = text.split("\n")
    start = None
    for i, ln in enumerate(lines):
        if STORIES_RE.match(ln):
            start = i + 1
            break
    if start is None:
        return ("no-block", [])

    entries = []
    entry_indent = None
    field_indent = None
    cur = None
    content = False
    for off, ln in enumerate(lines[start:]):
        if ln.strip() == "" or ln.lstrip().startswith("#"):
            continue
        indent = len(ln) - len(ln.lstrip())
        if indent == 0:
            break                                  # the `stories:` block ended
        content = True
        km = STORY_KEY_RE.match(ln)
        if entry_indent is None:
            if km is None:
                continue                           # not a bare key — keep looking for one
            entry_indent = indent
        # `deferred_acs` IS NEVER DROPPED FOR ITS INDENT, and this is scoped to that one key. Every
        # other field keeps the relative contract above: a line at a non-field indent is not a
        # field. For this key that contract closed a sprint over an owed AC -- `deferred_acs: [AC5]`
        # six spaces deep under four-space fields, or tab-indented, placed after `status:`, was
        # skipped, and `check-stories` and `close` both exited 0. Inside an entry, a
        # `deferred_acs:` line at any indent other than the entry's field indent is recorded as
        # MISINDENTED, which deferred_acs_of reports as malformed: a FINDING in check-stories, a
        # refusal in close. Two exemptions, both the existing grammar: a bare key at the ENTRY
        # indent is an entry key, and the first field of an entry still DEFINES the field indent.
        # Residue, loud rather than silent: a block-scalar continuation line that begins with
        # `deferred_acs:` is refused too.
        if cur is not None and not (indent == entry_indent and km is not None) \
                and not (field_indent is None and indent > entry_indent):
            dm = STORY_FIELD_RE.match(ln)
            if dm is not None and dm.group(2) == "deferred_acs" and indent != field_indent:
                cur[DEFERRED_MISINDENT] = (
                    "`deferred_acs` on line %d sits at indent %d (%s), not this entry's field "
                    "indent %s — a misindented or tab-indented field is refused, never dropped"
                    % (start + off + 1, indent, "tab" if "\t" in dm.group(1) else "spaces",
                       field_indent if field_indent is not None else "(none yet)"))
                continue
        if indent == entry_indent:
            if km is None:
                continue
            cur = {}
            field_indent = None
            entries.append((km.group(2).strip(), cur, start + off + 1))
        elif cur is not None and indent > entry_indent:
            fm = STORY_FIELD_RE.match(ln)
            if fm is None:
                continue
            if field_indent is None:
                field_indent = indent
            if indent == field_indent:
                cur[fm.group(2)] = strip_value(fm.group(3))
    if entries:
        return ("ok", entries)
    return ("no-entries" if content else "empty", [])


def story_file_status(path):
    """(status, grammar) or (None, why). Frontmatter first; the `**Status:**` body header only for
    a file that carries no frontmatter block at all — both spellings are live in a real corpus and
    a reader that knows only one silently skips most of it."""
    try:
        text = Path(path).read_text(errors="replace")
    except OSError:
        return (None, "cannot read the file")
    return story_text_status(text)


def story_text_status(text):
    """story_file_status on bytes already read, so `story-status --ref` reads a COMMITTED story
    through the same grammar the working-tree readers use. One parse, two sources."""
    fm_text = None
    if text.startswith("---\n") or text.startswith("---\r\n"):
        end = text.find("\n---", 3)
        if end != -1:
            fm_text = text[4:end]
    if fm_text is not None:
        m = FM_STATUS_RE.search(fm_text)
        if m:
            return (strip_value(m.group(1)), "frontmatter")
        return (None, "frontmatter block carries no `status:`")
    m = HDR_STATUS_RE.search(text)
    if m:
        v = m.group(1).strip()
        cut = HDR_CUT_RE.search(v)
        if cut:
            v = v[:cut.start()]
        return (v.strip().strip("`*").strip(), "`**Status:**` header")
    return (None, "no `status:` frontmatter and no `**Status:**` header")


def stories_dir(sprint):
    """The corpus location for ONE sprint, or for every sprint when `sprint` is `*`. The template
    is the schema's; substituting into it is the only way this file names the corpus."""
    return STORIES_DIR_T.replace(SPRINT_SLOT, str(sprint))


def story_key_stem(key, sprint):
    """The entry KEY still spells the sprint (`story-302-1`, and historically `story-S299-1`); the
    FILE no longer does. Strip the DECLARED sprint — never a searched or guessed one — from the
    key's `-` components, and what is left is the story index the filename carries.

    A key that does not name the declared sprint comes back UNCHANGED, so a corpus already keyed
    `story-<M>` resolves without a second rule, and a key naming some OTHER sprint keeps that
    number and simply fails to resolve — which is a FINDING here, and is meant to be. Guessing
    which number in a key was the sprint is exactly the ambiguity this release removed from the
    filename; it must not be reintroduced in the key."""
    parts = key.split("-")
    pat = re.compile(r"[sS]?0*%d" % int(sprint)) if str(sprint).isdigit() else None
    if pat is None:
        return key
    out = [p for p in parts if not pat.fullmatch(p)]
    return "-".join(out) if out else key


def story_key_index_stem(key, sprint):
    """The stem STORY-BIND reads an entry key's index from (`stem-names`): ONLY the component right after
    `story-` is the sprint slot, stripped when it is the declared sprint in a form story_key_stem accepts
    (`3`, `S3`, `03`). Every later component is the index, so `story-3-3` in sprint 3 names index 3 and
    `story-3-1-3` names `1-3`, where story_key_stem, which strips every component equal to the sprint, gives
    `story` and `story-1`. story_key_stem stays the resolver's: resolve_story_file and its findings call it."""
    parts = key.split("-")
    if len(parts) < 2 or parts[0] != "story" or not str(sprint).isdigit():
        return key
    if re.fullmatch(r"[sS]?0*%d" % int(sprint), parts[1]):
        return "-".join([parts[0]] + parts[2:])
    return key


def resolve_story_file(view_path, key, declared, sprint, exists=None, lister=None):
    """First candidate that exists, never a single guessed path. The two canonicals sit in
    DIFFERENT directories and both name the story corpus with the same relative `file:` value, so
    resolving relative to the canonical alone finds the corpus from one view and nothing from the
    other.

    THE SPRINT COMES FROM THE DECLARATION, NOT FROM THE KEY OR THE FILESYSTEM. That is the join
    this release re-derived: the old form globbed the whole key against one flat directory shared
    by 56 sprints, which is why `story-S299-1` and `story-297-1` needed two spellings to be
    findable at all.

    `exists` and `lister` default to the working tree. `story-status --ref` passes predicates over
    the file set tracked AT THE REF, so the committed join runs this same candidate order rather
    than a second matcher."""
    if exists is None:
        exists = lambda p: p.is_file()
    stories = root / stories_dir(sprint)
    cands = []
    if declared:
        d = Path(declared)
        if d.is_absolute():
            cands.append(d)
        else:
            cands.append(view_path.parent / declared)
            cands.append(root / Path(stories_dir(sprint)).parent / declared)
            cands.append(root / declared)
            cands.append(stories / d.name)
    # The key's sprint-stripped stem IS the story id within the sprint. Exact file first, then
    # `<stem>-<slug>.md` — never `<stem>*`, which matches story-10 for story-1.
    stem = story_key_stem(key, sprint)
    cands.append(stories / (stem + ".md"))
    for c in cands:
        if exists(c):
            return c
    if lister is None:
        hits = sorted(stories.glob(stem + "-*.md")) if stories.is_dir() else []
    else:
        hits = lister(stories, stem + "-*.md")
    if len(hits) == 1:
        return hits[0]
    if len(hits) > 1:
        return hits            # ambiguity is a finding, not a pick
    return None


def declared_sprint():
    """The sprint the canonicals SAY they hold. Deliberately not `sprint-id`, which applies route.md
    Step 6 rule 3 (done -> N+1) and so names the sprint about to start, not the one whose stories
    are on disk — running Check 5 against N+1 makes every closed sprint report zero entries. Rule 5
    still applies: copies that disagree are a HARD_BLOCK, never a guess."""
    sprints = {}
    for v in VIEWS:
        r = read_view(v)
        if r is not None and r[0] is not None:
            sprints[v] = r[0]
    if len(set(sprints.values())) > 1:
        detail = ", ".join("%s=%s" % (v, n) for v, n in sorted(sprints.items()))
        fail("the two sprint-status.yaml copies disagree on `sprint:` (%s). Never guess which is "
             "authoritative — surface both and wait (route.md Step 6 rule 5, Rule 11 HARD_BLOCK)."
             % detail, code=3)
    return next(iter(sprints.values())) if sprints else None


STORY_ONLY = os.environ.get("STORY_ONLY", "")


def entry_file_name(view_path, key, fields, sprint):
    """The basenames an entry names: the file it resolves to (every candidate when ambiguous), else the file its
    `file:` declares; empty when it names none."""
    r = resolve_story_file(view_path, key, fields.get("file"), sprint)
    if isinstance(r, list):
        return {x.name for x in r}
    if r is not None:
        return {r.name}
    return {Path(fields["file"]).name} if fields.get("file") else set()


def story_selector_keys(arg, sprint):
    """THE --story RESOLVER, one for every mode that takes --story (check-stories, derive-stories): the set of entry
    keys, over both canonical views, that <arg> names. <arg> is, in this order:
      an entry key verbatim (`story-324-3`): that key, when some view carries it;
      a story file (`<path>/story-1-4-slug.md`, any root): every entry whose story file has that basename;
      a gate index (`1-4` or `1.4`): its story file in the sprint's stories directory, `story-<idx>.md`, or the one
        `story-<idx>-<slug>.md` whose slug does not open with an all-digit component (`story-4-1-903b-w.md` is
        index 4-1, never 4); then every entry naming that file. With no such file, the keys `stem-names` reads as
        `story-<idx>` (story_key_index_stem) among the entries that name no story file.
    The key is never matched literally against an index: `story-324-4` is story 1-4, not story 4. An empty set
    compares nothing (the caller's exit 4 / 3, or 5 by story_absent); an index naming several files is a usage refusal (exit 2)."""
    views = []
    for v in VIEWS:
        vp = VIEWS[v]
        if not vp.is_file():
            continue
        st, ents = parse_story_entries(vp.read_text())
        views.append((vp, ents if st not in ("no-block", "empty", "no-entries") else []))
    keys = {k for _, ents in views for k, _, _ in ents}
    if arg in keys:
        return {arg}
    if arg.endswith(".md"):
        want = Path(arg).name
    else:
        idx = arg.replace(".", "-")
        if not re.fullmatch(r"[A-Za-z0-9]+(-[A-Za-z0-9]+)*", idx):
            fail("--story %r is neither an entry key, a story file nor a gate index" % arg, code=2)
        sd = root / stories_dir(sprint)
        names = sorted(f.name for f in sd.glob("story-*.md")) if sd.is_dir() else []
        hits = []
        for n in names:
            if n == "story-%s.md" % idx:
                hits.append(n)
            elif n.startswith("story-%s-" % idx):
                rest = n[len("story-%s-" % idx):-3]
                if not re.fullmatch(r"[0-9]+", rest.split("-")[0]):
                    hits.append(n)
        if len(hits) > 1:
            fail("--story %s names %d story files (%s) in %s; pass the story file" % (arg, len(hits), ", ".join(hits),
                                                                                       stories_dir(sprint)), code=2)
        if not hits:
            # stem-names, only for an entry that names no story file: one that does is bound by its file alone.
            return {k for vp, ents in views for k, f, _ in ents
                    if story_key_index_stem(k, sprint) == "story-" + idx and not entry_file_name(vp, k, f, sprint)}
        want = hits[0]
    return {k for vp, ents in views for k, f, _ in ents if want in entry_file_name(vp, k, f, sprint)}


LEAD_ROOT = os.environ.get("LEAD_ROOT", "")


def story_absent(mode, sprint):
    """--story selected no entry under --root. With --lead-root naming a checkout whose views DO carry the entry:
    SKIP, exit 5, the declared token `reason=story-absent` (a story added to the sprint after this tree branched).
    Otherwise None: the caller compares nothing and exits 4 / 3, as an empty filter always did."""
    global root, VIEWS
    if not LEAD_ROOT:
        return None
    here, views = root, VIEWS
    root = Path(LEAD_ROOT)
    VIEWS = {v: root / p.relative_to(here) for v, p in views.items()}
    try:
        there = story_selector_keys(STORY_ONLY, sprint)
    finally:
        root, VIEWS = here, views
    if not there:
        print("sprint-status: --story %s selects no entry in %s nor in the lead checkout %s: the entry is absent "
              "from both, which is no SKIP." % (STORY_ONLY, here, LEAD_ROOT))
        return None
    print("sprint-status: %s SKIPPED reason=story-absent (exit 5) — --story %s selects no entry in %s, and %s in "
          "the lead checkout %s: the entry is absent from the story worktree (a story added to the sprint after "
          "this tree branched). Nothing was compared here; the unfiltered run on the lead checkout compares it."
          % (mode, STORY_ONLY, here, ", ".join(sorted(there)), LEAD_ROOT))
    return 5


def check_stories():
    want = os.environ.get("SPRINT")
    target = int(want) if want else declared_sprint()     # exits 3 if the copies disagree
    if target is None:
        print("sprint-status: check-stories EXAMINED NOTHING — COMPARED NOTHING (exit 4) — no canonical on disk "
              "carries a `sprint:` key, so there is no sprint whose stories could be compared.")
        return 4

    findings = []
    compared = 0
    entries_total = 0
    views_present = 0
    per_view = {}
    # `deferred_acs` per key per view, normalised so absent and `[]` compare equal and id order
    # does not. Kept apart from `per_view` because that one is filled only for entries whose story
    # file resolved, and a deferral written into one view only is a finding whether or not it did.
    deferred_view = {}
    deferred_owed = {}     # key -> (status, ids): printed as DEFERRED, a state and not a finding
    writer_forgot = {}     # key -> (count, file name): REPORT only, never moves the exit code
    defer_unlisted = {}    # key -> (AC ids, file name): J1, REPORT only, never moves the exit code
    defer_unread = {}      # key -> (reason, file name): J1's listing failed, REPORT only

    selected = story_selector_keys(STORY_ONLY, target) if STORY_ONLY else None
    print("sprint-status check-stories: sprint %d%s" % (target, ", --story %s only (%s)" % (
        STORY_ONLY, ", ".join(sorted(selected)) or "no entry") if STORY_ONLY else ""))
    if STORY_ONLY and not selected:
        sa = story_absent("check-stories", target)
        if sa is not None:
            return sa

    for view in VIEWS:
        p = VIEWS[view]
        if not p.is_file():
            print("  %-15s no canonical on disk" % (view + ":"))
            continue
        views_present += 1
        text = p.read_text()
        vsprint, _ = parse(text)
        if vsprint is not None and vsprint != target:
            print("  %-15s holds sprint %s, not %d — not compared" % (view + ":", vsprint, target))
            continue

        state, entries = parse_story_entries(text)
        if state == "no-block":
            print("  %-15s no `stories:` key — nothing to compare" % (view + ":"))
            continue
        if state == "empty":
            print("  %-15s `stories:` present but empty (a freshly rolled sprint) — nothing to "
                  "compare" % (view + ":"))
            continue
        if state == "no-entries":
            findings.append("[%s] a `stories:` key whose block yields NO entry: the mapping is "
                            "empty, mis-indented, or written in the `- id:` LIST form. A list "
                            "matches no reader and reports vacuous-green all sprint (schema "
                            "header: a MAPPING keyed by story id, NOT a list)." % view)
            print("  %-15s `stories:` present, 0 entries parsed — FINDING" % (view + ":"))
            continue

        # --story: the filter runs before every per-entry finding, so a sibling entry's state reaches no finding.
        if STORY_ONLY:
            entries = [e for e in entries if e[0] in selected]
        entries_total += len(entries)
        seen = {}
        view_compared = 0
        for key, fields, lineno in entries:
            if key in seen:
                findings.append("[%s/%s] duplicate story key (lines %d and %d). Two entries under "
                                "one id: whichever a reader takes, the other one is unenforced."
                                % (view, key, seen[key], lineno))
                continue
            seen[key] = lineno
            dstate, dids = deferred_acs_of(fields)
            if dstate == "malformed":
                findings.append("[%s/%s] `deferred_acs` is not one single-line inline list: %s "
                                "(line %d). Read as empty it would report the deferral "
                                "discharged; write it as `deferred_acs: [AC5, AC6]`, or `[]`."
                                % (view, key, dids, lineno))
            else:
                deferred_view.setdefault(key, {})[view] = ", ".join(sorted(dids))
                if dids:
                    deferred_owed[key] = (fields.get("status"), sorted(dids))
            ystatus = fields.get("status")
            if ystatus is None:
                findings.append("[%s/%s] entry carries no `status:` field (line %d)."
                                % (view, key, lineno))
                continue
            resolved = resolve_story_file(p, key, fields.get("file"), target)
            if resolved is None:
                _sd = stories_dir(target)
                _stem = story_key_stem(key, target)
                findings.append("[%s/%s] names no readable story file (declared `file: %s`; also "
                                "looked for %s/%s.md and %s/%s-*.md). The story corpus now lives "
                                "under the sprint's OWN directory; a tree still holding it in one "
                                "flat directory shared across sprints has not been migrated — run "
                                "`scripts/ai-dlc/migrate-artifact-paths.sh` (dry run), then "
                                "`--apply`."
                                % (view, key, fields.get("file", "<absent>"),
                                   _sd, _stem, _sd, _stem))
                continue
            if isinstance(resolved, list):
                findings.append("[%s/%s] resolves to %d story files (%s) — ambiguous id."
                                % (view, key, len(resolved),
                                   ", ".join(f.name for f in resolved)))
                continue
            fstatus, how = story_file_status(resolved)
            if fstatus is None:
                findings.append("[%s/%s] %s: %s" % (view, key, resolved.name, how))
                continue
            compared += 1
            view_compared += 1
            per_view.setdefault(key, {})[view] = ystatus
            if fstatus != ystatus:
                findings.append("[%s/%s] STATUS MISMATCH — %s says `%s` (%s), %s says `%s` "
                                "(line %d)." % (view, key, resolved.name, fstatus, how,
                                                p.name, ystatus, lineno))
            if os.environ.get("REQUIRE_DONE") and ystatus != "done":
                if ystatus == "review":
                    findings.append("[%s/%s] NOT DONE — status `%s` (line %d) where --require-done "
                                    "wants `done`. A story past gate 3 has not had its closing "
                                    "writes: dispatch its closing writer (implementation.md section 3, "
                                    "item 4) and re-run." % (view, key, ystatus, lineno))
                else:
                    findings.append("[%s/%s] NOT DONE — status `%s` (line %d) where --require-done "
                                    "wants `done`. Only a `done` story deploys, and this check "
                                    "prescribes no remedy for `%s`: bring the story to `done` under "
                                    "the step or extension that defines `%s`, then re-run."
                                    % (view, key, ystatus, lineno, ystatus, ystatus))
            if ystatus == "done" and dstate == "absent":
                owed_n = layered_owed(resolved)
                if owed_n:
                    writer_forgot[key] = (owed_n, resolved.name)
            if ystatus == "done" and dstate == "ok":
                dacs = deferring_acs(resolved, root)
                if isinstance(dacs, str):
                    defer_unread[key] = (dacs, resolved.name)
                    dacs = None
                missing = [a for a in (dacs or []) if a not in dids]
                if missing:
                    defer_unlisted[key] = (missing, resolved.name)
        print("  %-15s %d entr%s, %d comparison(s)"
              % (view + ":", len(entries), "y" if len(entries) == 1 else "ies", view_compared))

    # The two canonicals are both authoritative for a story entry. Disagreement between them is the
    # same class route.md Step 6 rule 5 HARD_BLOCKs on for `sprint:`, one grain down — reported, not
    # blocked, because unlike `sprint:` the story file resolves it.
    for key in sorted(per_view):
        vals = per_view[key]
        if len(vals) > 1 and len(set(vals.values())) > 1:
            findings.append("[%s] the two canonical copies disagree: %s"
                            % (key, ", ".join("%s=`%s`" % (v, s) for v, s in sorted(vals.items()))))
    # The same join for `deferred_acs`. The reviewer writes it into BOTH views; one view carrying
    # an id the other lacks is a deferral that `close` would see from one side only.
    for key in sorted(deferred_view):
        vals = deferred_view[key]
        if len(set(vals.values())) > 1:
            findings.append("[%s] the two canonical copies disagree on `deferred_acs`: %s"
                            % (key, ", ".join("%s=`[%s]`" % (v, s) for v, s in sorted(vals.items()))))

    print("")
    # A STATE, NOT A FINDING. A story may close `done` at gate-3 with ACs owed to deploy-validate
    # §4b; mid-sprint that is correct. It is printed so the envelope stops reading as fully closed,
    # and `close` is what refuses on it.
    for key in sorted(deferred_owed):
        st, ids = deferred_owed[key]
        print("sprint-status: DEFERRED [%s] status `%s`, %d AC(s) still owed to deploy-validate §4b: %s"
              % (key, st, len(ids), ", ".join(ids)))
    # A REPORT, NEVER A FINDING, because the absence has two honest readings: the reviewer forgot
    # the field, or every live-ops/operator AC was verified at the gate. Only the reviewer knows,
    # and `[]` is how they say the second. Failing here would wedge every envelope written before
    # the field existed.
    for key in sorted(writer_forgot):
        n, fname = writer_forgot[key]
        print("sprint-status: REPORT [%s] `done` with %d live_ops/manual_operator AC(s) in %s and "
              "no `deferred_acs` field — list the ids still owed to §4b, or write `deferred_acs: []`"
              % (key, n, fname))
    # J1, a REPORT in writer_forgot's tier: an AC the story file marks `defers_to:` that the
    # envelope's `deferred_acs` does not list. The AC id is compared exactly, never the CO value.
    for key in sorted(defer_unlisted):
        miss, fname = defer_unlisted[key]
        print("sprint-status: REPORT [%s] `done` with %d AC(s) carrying `defers_to` in %s that "
              "`deferred_acs` does not list: %s — list them if still owed to §4b"
              % (key, len(miss), fname, ", ".join(miss)))
    # J1's own blind spot, same tier: the --list-defers listing failed, so no id was compared.
    for key in sorted(defer_unread):
        why, fname = defer_unread[key]
        print("sprint-status: REPORT [%s] `done` and the `defers_to` listing of %s failed, so J1 "
              "compared nothing: %s" % (key, fname, why))
    if findings:
        for f in findings:
            sys.stderr.write("sprint-status: FINDING %s\n" % f)
        print("sprint-status: check-stories FAIL — %d finding(s), %d comparison(s) over %d entr%s"
              % (len(findings), compared, entries_total, "y" if entries_total == 1 else "ies"))
        return 1
    if compared == 0:
        print("sprint-status: check-stories EXAMINED NOTHING — COMPARED NOTHING (exit 4) — %d canonical cop%s on "
              "disk, %d story entr%s for sprint %d. This is not a pass. Check 5 fails a gate on "
              "it from Phase 4 on; before stories exist it is that check's planning exemption."
              % (views_present, "y" if views_present == 1 else "ies",
                 entries_total, "y" if entries_total == 1 else "ies", target))
        return 4
    print("sprint-status: check-stories PASS — %d comparison(s) over %d entr%s, 0 finding(s)"
          % (compared, entries_total, "y" if entries_total == 1 else "ies"))
    return 0


# --- derive-stories: the WRITE half of the duty check-stories already reads ---------------------
# check-stories JOINS the entry's `status:` to the story file's and reports drift. Nothing in core
# could write the derived value back, so every consumer that wanted that kept its own tool -- and
# the tool that exists derives NINE fields against a schema declaring ONE of them. Hence the split:
# core owns the parse, the two views, the resolution, the frontmatter read and the byte-verbatim
# write; the CONSUMER declares which of its story fields are derivable, because core cannot know
# that this project's stories carry `capital_path`.

FIELD_NAME_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")

def declared_story_fields():
    """(state, [names]). state is one of:
         no-declaration  the contract carries no `consumer_story_fields_file:`, or the file it
                         names is not on disk. A consumer predating this, reported and exit 0.
         none            the literal `none` -- a complete answer, and NOT the same as silence.
         ok              at least one field.
         malformed       a block with content that yields no field. Reported, never treated as
                         empty: that collapse is what every vacuous-green in this file's history
                         is made of.
       `status` is NOT in this set and is never read from it -- see STATUS_FLOOR."""
    p = os.environ.get("STORY_FIELDS_FILE") or ""
    if not p or not Path(p).is_file():
        return ("no-declaration", [])
    try:
        text = Path(p).read_text(errors="replace")
    except OSError:
        return ("no-declaration", [])
    inside = False
    body = []
    for ln in text.split("\n"):
        if ln.startswith("```"):
            inside = not inside
            continue
        if not inside:
            continue
        s = ln.strip()
        if s == "" or s.startswith("#"):
            continue
        body.append(s)
    if not body:
        return ("no-declaration", [])
    if len(body) == 1 and body[0] == "none":
        return ("none", [])
    names, bad = [], []
    for s in body:
        if not s.startswith("field:"):
            bad.append(s)
            continue
        v = s.split(":", 1)[1].strip()
        if not FIELD_NAME_RE.match(v):
            bad.append(s)
            continue
        if v not in names:
            names.append(v)
    if bad or not names:
        return ("malformed", bad)
    return ("ok", names)


# THE FLOOR, AND IT COMES FROM THE SCHEMA RATHER THAN FROM THE DECLARATION. `status` is the one
# field Check 5 reads, core's schema declares it as a story-entry field, and a consumer must not
# be able to declare its way out of it. The declaration ADDS; it cannot subtract.
STATUS_FLOOR = [k for k, v in schema.get("story_entry_fields", {}).items() if v.get("required")]


def story_file_field(path, field):
    """(value, why-not). `status` keeps check-stories' two-grammar read verbatim -- frontmatter
    first, `**Status:**` header only for a file with no frontmatter block -- because both
    spellings are live in a real corpus and the two readers must not disagree about one file.
    Every other field is frontmatter only: there is no second spelling to honour and inventing
    one would be core guessing at the consumer's document shape."""
    if field == "status":
        return story_file_status(path)
    try:
        text = Path(path).read_text(errors="replace")
    except OSError:
        return (None, "cannot read the file")
    if not (text.startswith("---\n") or text.startswith("---\r\n")):
        return (None, "carries no frontmatter block")
    end = text.find("\n---", 3)
    if end == -1:
        return (None, "frontmatter block is unterminated")
    m = re.search(r"^%s:[ \t]*(.*?)[ \t]*$" % re.escape(field), text[4:end], re.M)
    if not m:
        return (None, "frontmatter carries no `%s:`" % field)
    return (strip_value(m.group(1)), "frontmatter")


# YAML INDICATORS. A plain scalar may not START with any of these, and may not CONTAIN `: ` or
# ` #` anywhere -- both re-open the mapping or the comment. This list is the YAML 1.2 c-indicator
# set minus the ones that are only special inside a flow collection, which this envelope never uses.
YAML_LEAD = "-?:,[]{}#&*!|>'\"%@`"


def yaml_scalar(v):
    """The value as a scalar the envelope can be re-read from. Bare when that is safe, otherwise
    double-quoted with the two characters that matter inside double quotes escaped.

    THIS EXISTS BECAUSE v0.237.0 SHIPPED WITHOUT IT AND CORRUPTED THE ARTIFACT IT WRITES. The
    derived value arrives already unquoted -- `strip_value` takes the quotes off on the way in --
    and re-emitting it bare turns a story title like `Fix: the direction-flip guard` into
    `title: Fix: the direction-flip guard`, which is not YAML. Measured on the reference consumer's
    corpus: 29 of 262 titles produce an unparseable line and 1 more is silently mangled, against a
    control of ZERO for all eight other declared fields -- so it is prose-valued fields, not a
    broken writer.

    The empty string is quoted too: a bare empty value is a YAML null, which is a different value
    from the empty string the story file actually carried."""
    if v == "" or v[:1] in YAML_LEAD or ": " in v or " #" in v or v.endswith(":") \
       or v != v.strip():
        return '"' + v.replace("\\", "\\\\").replace('"', '\\"') + '"'
    return v


def rewrite_field_value(line, new):
    """Replace ONLY the value token of `<indent><key>:<sep><value><comment>`, verbatim otherwise.

    The byte-verbatim requirement is not stylistic. This envelope is hand-edited by six actors
    across a sprint; a tool that re-emits it loses their inline comments, their field order and
    their block scalars, and it would be doing that on every derive. Returns the line unchanged
    if it cannot see a value to replace -- there is no branch here that guesses at a shape."""
    m = re.match(r"^([ \t]*[A-Za-z_][A-Za-z0-9_]*:)([ \t]*)(.*)$", line)
    if not m:
        return line
    head, sep, rest = m.group(1), m.group(2), m.group(3)
    # An inline comment is kept WITH THE WHITESPACE RUN THAT PRECEDES IT, not merely kept. A
    # first cut normalised that run to one space and turned `draft          # hand note` into
    # `in_review # hand note` -- the comment survived and the hand-aligned column did not,
    # across every commented line in the file, on every run. Whitespace between the value and
    # the `#` is not part of the value, so it is not this function's to touch.
    tail = ""
    if rest[:1] not in ("'", '"'):
        cm = re.match(r"^(.*?)([ \t]+#.*)$", rest)
        if cm:
            tail = cm.group(2)
    if sep == "":
        sep = " "
    return head + sep + yaml_scalar(new) + tail


def derive_stories():
    dry = bool(os.environ.get("DRY"))
    state, fields = declared_story_fields()
    rel = os.environ.get("STORY_FIELDS_REL") or "<undeclared>"

    if state == "malformed":
        sys.stderr.write(
            "sprint-status: FAIL — %s carries a block this parser cannot read as a field list: "
            "%s. The grammar is one `field: <name>` line per derivable field, or the literal "
            "`none`. A malformed list is not an empty one, and deriving against a partial read "
            "would write some fields and silently skip others.\n" % (rel, "; ".join(fields[:4])))
        return 1
    if state in ("no-declaration", "none"):
        why = ("declares no `consumer_story_fields_file:`, or the file it names is not on disk, "
               "so this project predates the declaration" if state == "no-declaration"
               else "declares the literal `none`, so this project derives nothing beyond the "
                    "schema's own floor")
        print("sprint-status: derive-stories WORKLIST — %s %s. Nothing beyond %s was derived and "
              "nothing is wrong; declare the fields to widen it."
              % (rel, why, ", ".join("`%s`" % f for f in STATUS_FLOOR) or "the floor"))
        # The floor still runs: `status` is the schema's, not the declaration's.
    want = list(STATUS_FLOOR) + [f for f in fields if f not in STATUS_FLOOR]

    target = int(os.environ["SPRINT"]) if os.environ.get("SPRINT") else declared_sprint()
    if target is None:
        print("sprint-status: derive-stories MATCHED NO STORY FILES (exit 3) — no canonical on "
              "disk carries a `sprint:` key, so there is no sprint whose stories could be read.")
        return 3

    selected = story_selector_keys(STORY_ONLY, target) if STORY_ONLY else None
    print("sprint-status derive-stories: sprint %d, fields %s%s%s"
          % (target, ", ".join(want), " (--check: nothing will be written)" if dry else "",
             ", --story %s only (%s)" % (STORY_ONLY, ", ".join(sorted(selected)) or "no entry") if STORY_ONLY else ""))
    if STORY_ONLY and not selected:
        sa = story_absent("derive-stories --check" if dry else "derive-stories", target)
        if sa is not None:
            return sa

    drifted = []
    roundtrip = []
    files_matched = 0
    zero_comparison = []
    wrote = 0
    entries_total = 0
    # THE COUNTS ARE PER-STORY, AND THE PER-VIEW WORK IS PRINTED SEPARATELY. Both canonical views
    # carry the same sprint's `stories:` mapping, so summing per view reports one story as two --
    # measured on the reference consumer, whose sprint 299 declares `story-S299-1` once in each
    # view and read `over 2 stories` from a run that saw one. That number is not cosmetic: the
    # count is this mode's contract, and the one thing a consumer cannot get from core is the
    # denominator for its own corpus scan. `derive-stories` resolves files FROM the entries, so it
    # can never see a story file the envelope omits -- but the ENVELOPE side of that comparison is
    # core's and core already computes it. A consumer comparing its corpus against a per-view sum
    # reads a false mismatch, which is why the number has to name distinct stories.
    seen_entries = set()
    seen_resolved = set()
    per_view = []
    # THE ZERO-ENTRY CLAUSE IS KEYED ON THESE TWO, NOT ON THE ENTRY COUNT. Five distinct states
    # reach the exit-3 branch with zero entries parsed, and only two of them are "this envelope
    # declares no story". Telling the other three to populate the mapping names a repair that is
    # wrong and, for the sprint-mismatch case, contradicts the per-view line printed beside it.
    no_entry_views = 0     # `stories:` present and empty, or absent: the clause's own subject
    other_views = 0        # no canonical, another sprint's canonical, or a mapping in a bad shape

    for view in VIEWS:
        p = VIEWS[view]
        if not p.is_file():
            other_views += 1
            per_view.append((view, "no canonical on disk"))
            continue
        text = p.read_text()
        n, _ = parse(text)
        if n is not None and n != target:
            # a canonical holding a different sprint is not ours
            other_views += 1
            per_view.append((view, "holds sprint %s, not %d — not derived" % (n, target)))
            continue
        st, entries = parse_story_entries(text)
        if st != "ok":
            # `empty` and `no-block` are the clause's subject: the mapping is the placeholder
            # `roll` wrote, or there is no mapping. `no-entries` is NOT — parse_story_entries
            # calls it a FINDING, the mapping IS populated, in a shape no reader accepts — so
            # "populate the mapping first" is the wrong instruction for it.
            if st in ("empty", "no-block"):
                no_entry_views += 1
            else:
                other_views += 1
            per_view.append((view, "no entry to derive (`stories:` %s)" % st))
            continue
        lines = text.split("\n")
        changed = False
        view_entries = 0
        view_resolved = 0
        for key, flds, lineno in entries:
            if STORY_ONLY and key not in selected:
                continue
            entries_total += 1
            view_entries += 1
            seen_entries.add(key)
            sf = resolve_story_file(p, key, flds.get("file"), target)
            if sf is None or isinstance(sf, list):
                # Unresolvable, or ambiguous. check-stories already reports this as a FINDING on
                # the status join; the derive does not double-report it and does not guess.
                continue
            files_matched += 1
            view_resolved += 1
            seen_resolved.add(key)
            comparisons = 0
            for field in want:
                have = flds.get(field)
                if have is None:
                    continue              # the entry does not carry this field: nothing to rewrite
                val, why = story_file_field(sf, field)
                if val is None:
                    continue              # the story file does not carry it: not invented
                comparisons += 1
                if val == have:
                    continue
                drifted.append("[%s] %s.%s: envelope `%s` -> story file `%s` (%s)"
                               % (view, key, field, have, val, sf.name))
                if dry:
                    continue
                # Find the field's own line inside this entry. The entry starts at `lineno`
                # (1-based) and ends at the next line no deeper than the entry's own indent.
                base = lineno - 1
                ei = len(lines[base]) - len(lines[base].lstrip())
                for j in range(base + 1, len(lines)):
                    lj = lines[j]
                    if lj.strip() == "":
                        continue
                    if len(lj) - len(lj.lstrip()) <= ei:
                        break
                    fm = STORY_FIELD_RE.match(lj)
                    if fm and fm.group(2) == field:
                        new = rewrite_field_value(lj, val)
                        # THE ROUND-TRIP GUARD, and it is here because the ABSENCE of it is what
                        # made v0.237.0's corruption silent rather than loud. This reader is a
                        # regex and it is MORE PERMISSIVE THAN YAML: handed the line
                        # `title: Fix: the thing` it returns `Fix: the thing` and compares equal,
                        # so `--check` reported PASS over a file the same tool had just made
                        # unparseable. The value is therefore read back through the envelope's own
                        # grammar before the line is accepted, and a mismatch is a FINDING that
                        # writes nothing rather than a write nobody can see.
                        rb = STORY_FIELD_RE.match(new)
                        if rb is None or strip_value(rb.group(3)) != val:
                            roundtrip.append(
                                "[%s] %s.%s: the value could not be written in a form this "
                                "envelope reads back as itself (wanted `%s`, the line would read "
                                "as `%s`). Nothing was written for this key."
                                % (view, key, field, val,
                                   strip_value(rb.group(3)) if rb else "<unparseable>"))
                            break
                        if new != lj:
                            lines[j] = new
                            changed = True
                            wrote += 1
                        break
            if comparisons == 0:
                zero_comparison.append("[%s] %s (%s)" % (view, key, sf.name))
        per_view.append((view, "%d entr%s, %d resolved"
                               % (view_entries, "y" if view_entries == 1 else "ies",
                                  view_resolved)))
        if changed and not dry:
            p.write_text("\n".join(lines))

    # The breakdown is printed for EVERY view, including the ones that contributed nothing.
    # `check-stories` already does this and `derive-stories` did not: a view skipped in silence
    # reads exactly like a view that agreed, which is this repository's named defect and the
    # reason the summed count above went four releases without anyone noticing it double-counted.
    for view, note in per_view:
        print("  %-15s %s" % (view + ":", note))

    stories_n = len(seen_resolved)
    entries_n = len(seen_entries)

    print("")
    if files_matched == 0:
        # A ZERO-ENTRY ENVELOPE IS A DIFFERENT REMEDY FROM AN UNRESOLVABLE ONE, and the bare
        # headline cannot tell them apart: both read as a resolution near-miss, so a session sent
        # here to repair a stale entry runs this mode, gets exit 3, and concludes the tool is
        # broken. It is not. The loop above walks entries PARSED FROM THE ENVELOPE and rewrites a
        # field the entry already carries, so with no entry there is nothing to write and the run
        # is a no-op by construction. Creation cannot live here either: core resolves files FROM
        # the entries and must not infer which files on disk are stories. The clause is keyed on
        # the per-view classification above, never on the entry count: four other states reach
        # here with zero entries and each has a different repair.
        #
        # IT IS ALSO SHORT ON PURPOSE. This line lands verbatim in a consumer's gate log, and the
        # headline above already carries the count, the sprint and what was not done. The clause
        # owes the reader one fact the headline cannot give: that re-running this mode is not the
        # repair. Everything past that belongs in the step file the reader was sent from.
        # `entries_n == 0` stays a conjunct and is NOT redundant: an `ok` view increments neither
        # counter, so a tree whose one canonical declares an entry and whose other is the
        # placeholder would otherwise satisfy the other two and be told to populate a mapping it
        # has already populated.
        tail = ""
        if entries_n == 0 and no_entry_views > 0 and other_views == 0:
            tail = (" DERIVE-STORIES NEVER CREATES AN ENTRY — add each story key under `stories:` "
                    "by hand from its frontmatter (`status:` required), then --check.")
        print("sprint-status: derive-stories MATCHED NO STORY FILES (exit 3) — %d entr%s parsed "
              "for sprint %d and not one resolved to a story file on disk. This is not a clean "
              "run: it compared nothing.%s"
              % (entries_n, "y" if entries_n == 1 else "ies", target, tail))
        return 3
    if roundtrip:
        for r in roundtrip:
            sys.stderr.write("sprint-status: UNWRITABLE %s\n" % r)
        print("sprint-status: derive-stories FAIL — %d value(s) could not be written in a form "
              "this envelope reads back as itself. NOTHING was written for those keys. This is the "
              "guard v0.237.0 shipped without, and its absence is why a corrupting write reported "
              "PASS." % len(roundtrip))
        return 1
    if zero_comparison:
        print("sprint-status: derive-stories EXAMINED NOTHING — COMPARED NOTHING for %d stor%s (exit 4) — %s. Every "
              "declared field, `status` included, was unreadable for %s. 'Matched files but "
              "verified nothing' is the same failure as 'matched no files' and must not print a "
              "clean line."
              % (len(zero_comparison), "y" if len(zero_comparison) == 1 else "ies",
                 "; ".join(zero_comparison[:5]),
                 "it" if len(zero_comparison) == 1 else "them"))
        return 4
    if dry:
        if drifted:
            for d in drifted:
                sys.stderr.write("sprint-status: DRIFT %s\n" % d)
            print("sprint-status: derive-stories --check FAIL — %d drifted key(s) over %d stor%s, "
                  "%d entr%s declared; NOTHING was written."
                  % (len(drifted), stories_n, "y" if stories_n == 1 else "ies",
                     entries_n, "y" if entries_n == 1 else "ies"))
            return 1
        # THE ENTRY COUNT IS ON THIS LINE BECAUSE `--check` IS THE MODE A CONSUMER'S GATE RUNS,
        # and it was the one summary that printed no entry count at all -- so the number core
        # holds and the consumer needs was emitted only by the write, which a gate must not call.
        print("sprint-status: derive-stories --check PASS — 0 drifted key(s) over %d stor%s, "
              "%d entr%s declared"
              % (stories_n, "y" if stories_n == 1 else "ies",
                 entries_n, "y" if entries_n == 1 else "ies"))
        return 0
    # `wrote` stays a per-view total and is correct as one: the write touches every view that
    # carries the entry, so two writes over one story is what happened. The two NOUNS are what
    # had to become distinct.
    print("sprint-status: derive-stories PASS — %d value(s) written over %d stor%s, %d entr%s "
          "declared"
          % (wrote, stories_n, "y" if stories_n == 1 else "ies",
             entries_n, "y" if entries_n == 1 else "ies"))
    return 0


def story_status_at_ref():
    """`story-status --ref <sha> <story-file>`: ONE story's status and its row's status in the
    PRIMARY (implementation) view, both read from the COMMIT, never the working tree.

    validate-handoff-evidence.sh calls this at gate 1's frozen sha. It is a mode here rather than
    a parse there because this file already owns the envelope grammar, the story-status grammar
    and the entry-to-file join; a second parser in the validator is the drift I48 exists for.

    Only the PRIMARY view is read. The planning view lags: at three APPROVED gate-1 shas on the
    reference consumer (s318 2.1, s317 2.2, s317 1.2) it still read `ready`/`ready-for-dev` while
    the implementation view and the story read `review`, so comparing it refuses correct handoffs.

    Output, stdout, two tab-separated lines; an EMPTY value is an absence and the third field
    says why:
        story<TAB><status><TAB><grammar or reason>
        row<TAB><status><TAB><entry key or reason>
    Exit 0 whenever the ref resolves (an absence is an answer, not an error), 1 when it does not,
    2 on usage. The `story` line is printed and flushed BEFORE the yaml is read, so a failure in
    the row half never takes the story's status with it.

    Bytes are decoded here, never by subprocess: a story or yaml carrying one non-UTF-8 byte (a
    latin-1 comment) is read with U+FFFD in its place, not raised as a Traceback that turns
    every status arm into a SKIP.

    Existence is asked per path (one `cat-file --batch-check` process for every candidate) and a
    directory is listed one level deep, so the cost tracks the candidates the join tries, not the
    size of the whole tree at the ref.

    `list-stories --ref <sha>` runs this same reader and prints every entry of the view at the
    ref as `<key>\\t<status>\\t<declared file:>\\t<resolved file>` ("-" for an absent cell; the
    resolved file is "-" when no candidate or several exist), exit 2 with ONE stderr line when
    the view gives no answer there: absent, no `sprint:`, or a `stories:` block that is not ok."""
    import subprocess
    ref = os.environ.get("REF", "")
    story = os.environ.get("FILE", "")
    listing = mode == "list-stories"

    def no_answer(msg):
        if listing:
            sys.stderr.write("sprint-status: list-stories UNEVALUABLE — %s\n" % msg)
            return 2
        print("row\t\t%s" % msg)
        return 0

    def git(*a):
        r = subprocess.run(["git", "-c", "core.quotePath=off", "-C", str(root)] + list(a),
                           capture_output=True)
        return r.stdout.decode("utf-8", errors="replace") if r.returncode == 0 else None

    full = git("rev-parse", "--verify", "--quiet", ref + "^{commit}")
    if not full:
        fail("story-status: ref does not resolve in %s: %s" % (root, ref), code=1)
    full = full.strip()

    known = {}
    probe = []

    def at(rel_path):
        """Is <rel_path> a blob tracked at the ref. Every candidate is asked of ONE
        `cat-file --batch-check` process: a fork per candidate cost 5x the whole-tree listing it
        replaced on the reference consumer, and the listing costs the size of the tree."""
        if rel_path in known:
            return known[rel_path]
        ok = False
        if (rel_path and not rel_path.startswith("..") and not os.path.isabs(rel_path)
                and "\n" not in rel_path):
            if not probe:
                probe.append(subprocess.Popen(["git", "-C", str(root), "cat-file", "--batch-check"],
                                              stdin=subprocess.PIPE, stdout=subprocess.PIPE))
            p = probe[0]
            p.stdin.write(("%s:%s\n" % (full, rel_path)).encode("utf-8", errors="surrogateescape"))
            p.stdin.flush()
            ans = p.stdout.readline().decode("utf-8", errors="replace").rstrip("\n").split(" ")
            ok = len(ans) == 3 and ans[1] == "blob"
        known[rel_path] = ok
        return ok

    story_rel = os.path.normpath(story)

    if listing:
        pass
    elif not at(story_rel):
        print("story\t\tnot tracked at %s" % full[:12], flush=True)
    else:
        sv, how = story_text_status(git("show", "%s:%s" % (full, story_rel)) or "")
        print("story\t%s\t%s" % (sv or "", how), flush=True)

    view_rel = os.path.relpath(str(VIEWS[PRIMARY]), str(root))
    if not at(view_rel):
        return no_answer("no %s view tracked at %s (%s)" % (PRIMARY, full[:12], view_rel))
    text = view_newlines(git("show", "%s:%s" % (full, view_rel)) or "")
    vsprint, _ = parse(text)
    if vsprint is None:
        return no_answer("%s carries no `sprint:` at %s" % (view_rel, full[:12]))
    state, entries = parse_story_entries(text)
    if state != "ok":
        return no_answer("%s `stories:` is %s at %s" % (view_rel, state, full[:12]))

    def rel(p):
        return os.path.normpath(os.path.relpath(str(p), str(root)))

    def exists_at(p):
        return at(rel(p))

    def list_at(d, pat):
        """The blobs directly inside <d> at the ref whose basename matches <pat>. `-z`, so a
        non-ASCII name arrives as its own bytes rather than as a quoted octal escape."""
        import fnmatch
        dr = rel(d)
        if dr.startswith("..") or os.path.isabs(dr):
            return []
        if dr not in listed:
            out = git("ls-tree", "-z", full, "--", dr + "/")
            names = []
            for rec in (out or "").split("\0"):
                meta, sep, path = rec.partition("\t")
                if sep and meta.split(" ")[1:2] == ["blob"] and os.path.dirname(path) == dr:
                    names.append(path)
            listed[dr] = names
        return sorted(root / p for p in listed[dr] if fnmatch.fnmatchcase(os.path.basename(p), pat))

    listed = {}

    hits = []
    for key, fields, lineno in entries:
        r = resolve_story_file(root / view_rel, key, fields.get("file"), vsprint,
                               exists=exists_at, lister=list_at)
        if listing:
            res = "-" if r is None or isinstance(r, list) else rel(r)
            print("\t".join(("-" if v is None or v == "" else str(v).replace("\t", " "))
                            for v in (key, fields.get("status"), fields.get("file"), res)))
            continue
        if r is None or isinstance(r, list):
            continue
        if rel(r) == story_rel:
            hits.append((key, fields.get("status"), lineno))
    if listing:
        return 0
    if not hits:
        print("row\t\tno entry of %s (sprint %d) names %s at %s"
              % (view_rel, vsprint, story_rel, full[:12]))
    elif len(hits) > 1:
        print("row\t\t%d entries of %s name %s (%s)"
              % (len(hits), view_rel, story_rel, ", ".join(h[0] for h in hits)))
    elif hits[0][1] is None:
        print("row\t\tentry %s carries no `status:` (line %d)" % (hits[0][0], hits[0][2]))
    else:
        print("row\t%s\t%s (%s line %d)" % (hits[0][1], hits[0][0], view_rel, hits[0][2]))
    return 0


def view_history():
    """`view-history --ref <sha> <story-file>`: every declared `file:` value that some commit of
    the PRIMARY (implementation) view ADDED or REMOVED, from the commit reachable from <sha> that
    created the sprint's stories directory (stories_dir of the view's `sprint:` at <sha>), through
    <sha>. The creation is chosen by ANCESTRY, never by date: a commit adding a file under the
    directory whose first parent has none; of several, the one that is an ancestor of all the
    others, else the history is unknown. <story-file> must sit directly in that directory. A
    shallow repository is unknown history (its boundary reads as a root), and so is a --base whose
    view carries a different `sprint:`. Every git call here runs with replace objects and grafts
    off (ss_main's environment).

    Per commit C of that walk (`git rev-list --full-history`, merges included), the `file:` set of
    the view at C is compared with the set at C's first parent, both through parse_story_entries,
    so this file stays the one reader of the `stories:` grammar; a view absent at either side (or
    a root commit) is the empty set. Only the symmetric difference is printed: a value every
    version of the view carried unchanged was never added or removed.

    Output, stdout: `since<TAB><creation sha>` FIRST, then `file<TAB><value>`, one per distinct
    value, sorted; with the opt-in `--with-key`, `file<TAB><entry key><TAB><value>`, one per distinct
    (key, value) pair a commit added or removed (a key renamed over an unchanged value is a pair of its
    own), sorted, under the same roll filter; and, when --base is given, `window<TAB><entry key><TAB><value>` after
    them, one per distinct pair that SOME version of the view from --base through <sha> carries (the view at --base,
    and at every commit reachable from <sha> and not from --base that touched it), sorted. The `since` line is the positive marker a caller keys on, so an exit 0 with an
    empty stdout can never read as "the view named nothing". Exit 2 with ONE stderr line on any
    git error, an unresolvable ref, or no commit that created the directory: the history is then
    unknown, never empty."""
    import subprocess
    ref = os.environ.get("REF", "")
    story = os.path.normpath(os.environ.get("FILE", ""))

    def unknown(msg):
        sys.stderr.write("sprint-status: view-history UNEVALUABLE — %s\n" % msg)
        return 2

    def git(*a):
        r = subprocess.run(["git", "-c", "core.quotePath=off", "-C", str(root)] + list(a),
                           capture_output=True)
        return r.stdout.decode("utf-8", errors="replace") if r.returncode == 0 else None

    # One rev-parse answers both: a shallow boundary reads as a root, so the history is unknown there.
    head = (git("rev-parse", "--is-shallow-repository", "--verify", "--quiet", ref + "^{commit}") or "").split()
    if len(head) != 2:
        return unknown("ref does not resolve in %s: %s" % (root, ref))
    if head[0] != "false":
        return unknown("%s is a shallow repository (--is-shallow-repository: %s); its boundary reads as a root"
                       % (root, head[0]))
    full = head[1]
    view_rel = os.path.relpath(str(VIEWS[PRIMARY]), str(root))
    p = subprocess.Popen(["git", "-C", str(root), "cat-file", "--batch"],
                         stdin=subprocess.PIPE, stdout=subprocess.PIPE)

    def obj(spec):
        """(type, text) of <spec>, or (None, None) when it names nothing."""
        p.stdin.write(("%s\n" % spec).encode("utf-8", errors="surrogateescape"))
        p.stdin.flush()
        hdr = p.stdout.readline().decode("utf-8", errors="replace").rstrip("\n").split(" ")
        if len(hdr) == 3:
            return hdr[1], view_newlines(p.stdout.read(int(hdr[2]) + 1)[:-1].decode("utf-8", errors="replace"))
        if len(hdr) == 2 and hdr[1] == "missing":
            return None, None
        raise OSError("cat-file answered %r for %s" % (" ".join(hdr), spec))

    # --with-key: the history is the set of (entry key, `file:` value) pairs instead of values, so a caller can bind a
    # row by its key (stem-names) as well as by its value's basename. The default output is unchanged.
    keyed = os.environ.get("WITH_KEY", "") == "1"

    def pairs_at(spec):
        t, body = obj(spec)
        if t == "blob":
            state, entries = parse_story_entries(body)
            return {(k, f.get("file")) for k, f, _ in entries if f.get("file")}
        if t is None:
            return set()
        raise OSError("%s is a %s, not a blob" % (spec, t))

    def files_at(spec):
        return {v for _, v in pairs_at(spec)}

    def stop(msg):
        p.kill()
        return unknown(msg)

    want = os.environ.get("SPRINT", "")
    if not want.isdigit():
        return unknown("--sprint <N> (the sprint the review is filed under, docs/reviews/s<N>/) is required, got %r" % want)
    want = int(want)
    try:
        # THE SPRINT IS THE REVIEW'S (--sprint, from its lead-assigned path), never the view's: a seat writes the view.
        sprint = want
        # The view must read that sprint at <sha> and at --base: a range, or a base, whose view moved to another sprint
        # is unknown history, never a different stories directory.
        for at, label in ((full, ""), (os.environ.get("BASE", ""), "the base ")):
            if not at:
                continue
            t, vtext = obj("%s:%s" % (at, view_rel))
            vsprint = parse(vtext)[0] if t == "blob" else None
            if vsprint != sprint:
                return stop("%s reads `sprint: %s` at %s%s, which is not the review's sprint %s (docs/reviews/s%s/); the "
                            "exemption is decided only over a range whose view is the review's sprint at both ends"
                            % (view_rel, vsprint, label, at[:12], want, want))
        # THE SPRINT'S STORIES DIRECTORY, stories_dir of the review's sprint, never --story's own directory.
        sdir = os.path.normpath(stories_dir(sprint))
        if os.path.dirname(story) != sdir:
            return stop("%s is not in sprint %s's stories directory %s" % (story, sprint, sdir))
        # THE CREATION, BY ANCESTRY: a commit adding a file under sdir whose first parent has no sdir. One
        # candidate is the start; several must have one that is an ancestor of all the others; else ambiguous.
        adds = git("log", "--full-history", "--no-renames", "--diff-filter=A", "--format=%H", full, "--", sdir)
        if adds is None:
            return stop("git log over %s failed at %s" % (sdir, full[:12]))
        born = [c for c in adds.split() if obj("%s^1:%s" % (c, sdir))[0] is None]
        if not born:
            return stop("no commit reachable from %s created %s" % (full[:12], sdir))
        if len(born) > 1:
            low = (git("merge-base", "--octopus", *born) or "").split()
            if len(low) != 1 or low[0] not in born:
                return stop("%d commits reachable from %s created %s and none is an ancestor of the others (%s)"
                            % (len(born), full[:12], sdir, ", ".join(c[:12] for c in born)))
            born = low
        born = born[0]
        walk = git("rev-list", "--full-history", full, "--not", born + "^@", "--", view_rel)
        if walk is None:
            return stop("git rev-list over %s failed between %s and %s" % (view_rel, born[:12], full[:12]))
        def prior_sprint(c, vals):
            """The values of <vals> the view at c^1 carried as an EARLIER sprint's stories: c^1's view reads a sprint
            other than the review's and resolve_story_file, over the files tracked at c^1, places the value in that
            sprint's stories directory. Asked only at the creation commit, where the roll retires the earlier sprint's
            rows; at any later commit the view's own sprint is the seat's to write, so nothing is dropped there."""
            t, ptext = obj("%s^1:%s" % (c, view_rel))
            psprint = parse(ptext)[0] if t == "blob" else None
            if psprint is None or psprint == sprint:
                return set()
            pdir = os.path.normpath(stories_dir(psprint))

            def blob_at(p):
                rp = os.path.normpath(os.path.relpath(str(p), str(root)))
                return (not rp.startswith("..") and not os.path.isabs(rp) and "\n" not in rp
                        and obj("%s^1:%s" % (c, rp))[0] == "blob")
            out = set()
            for v in vals:
                r = resolve_story_file(root / view_rel, "-", v, psprint, exists=blob_at, lister=lambda d, pat: [])
                if (r is not None and not isinstance(r, list)
                        and os.path.dirname(os.path.normpath(os.path.relpath(str(r), str(root)))) == pdir):
                    out.add(v)
            return out

        named = set()
        for c in walk.split():
            curp, prevp = pairs_at("%s:%s" % (c, view_rel)), pairs_at("%s^1:%s" % (c, view_rel))
            cur, prev = {v for _, v in curp}, {v for _, v in prevp}
            delta = cur ^ prev
            # THE ROLL: a value the creation commit removed, which its parent's view resolved into an earlier sprint's
            # stories directory, is that sprint's story, retired by the roll, never this sprint's.
            if c == born:
                delta -= prior_sprint(c, prev - cur)
            if keyed:
                # The same roll filter, by value (what the drop removed from the delta); a pair whose key alone changed
                # is a delta of its own.
                dropped = (cur ^ prev) - delta
                named |= {kv for kv in curp ^ prevp if kv[1] not in dropped}
            else:
                named |= delta
        # THE WINDOW (--with-key and --base): the pairs every version of the view from --base through <sha> carries, so
        # a caller can hold a pair to a rule only where the range's own commits could have written it.
        window = set()
        wbase = os.environ.get("BASE", "")
        if keyed and wbase:
            wwalk = git("rev-list", "--full-history", full, "--not", wbase, "--", view_rel)
            if wwalk is None:
                return stop("git rev-list over %s failed between %s and %s" % (view_rel, wbase[:12], full[:12]))
            for c in [wbase] + wwalk.split():
                window |= pairs_at("%s:%s" % (c, view_rel))
    except (OSError, ValueError) as e:
        p.kill()
        return unknown("reading %s up to %s: %s" % (view_rel, full[:12], e))
    p.stdin.close()
    if p.wait() != 0:
        return unknown("git cat-file over %s exited %d" % (view_rel, p.returncode))
    print("since\t%s" % born)
    for v in sorted(named):
        if keyed:
            print("file\t%s\t%s" % (v[0].replace("\t", " "), v[1].replace("\t", " ")))
        else:
            print("file\t%s" % v.replace("\t", " "))
    for v in sorted(window):
        print("window\t%s\t%s" % (v[0].replace("\t", " "), v[1].replace("\t", " ")))
    return 0


def list_stories():
    """`list-stories`: the IMPLEMENTATION view's entries as `<key>\\t<status>\\t<file>`, yaml order.

    A mode here rather than a parse in each caller: this file owns the envelope grammar, and a
    second reader of the `stories:` mapping is the drift I48 exists for. Only the PRIMARY view is
    read — the planning view lags the implementation view (see story_status_at_ref).

    Exit 0 when printed, empty output included: no `stories:` key and roll's empty block are real
    states with nothing to list. Exit 2 with ONE stderr line when the answer cannot be given: no
    canonical on disk, an unreadable one, or a `stories:` block with content and no entry key.
    Never an empty stdout with exit 0 for those — a caller would read it as a sprint with no
    stories."""
    lp = VIEWS[PRIMARY]
    rel = os.path.relpath(str(lp), str(root))
    if not lp.is_file():
        sys.stderr.write("sprint-status: list-stories UNEVALUABLE — no %s canonical at %s\n"
                         % (PRIMARY, rel))
        return 2
    try:
        text = lp.read_text(errors="replace")
    except OSError as e:
        sys.stderr.write("sprint-status: list-stories UNEVALUABLE — cannot read %s: %s\n" % (rel, e))
        return 2
    state, entries = parse_story_entries(text)
    if state == "no-entries":
        sys.stderr.write("sprint-status: list-stories UNEVALUABLE — %s `stories:` block yields no "
                         "entry key (a LIST form, or misindented)\n" % rel)
        return 2

    def cell(v):
        return "-" if v is None or v == "" else v.replace("\t", " ")

    resolved = bool(os.environ.get("RESOLVED"))
    if resolved:
        vsprint, _ = parse(text)
        if vsprint is None:
            sys.stderr.write("sprint-status: list-stories UNEVALUABLE — %s carries no `sprint:`, so "
                             "--resolved has no sprint to resolve under\n" % rel)
            return 2
    for key, fields, _ in entries:
        row = (key, cell(fields.get("status")), cell(fields.get("file")))
        if resolved:
            r = resolve_story_file(lp, key, fields.get("file"), vsprint)
            res = "-" if r is None or isinstance(r, list) else os.path.normpath(os.path.relpath(str(r), str(root)))
            row = row + (cell(res),)
        print("\t".join(row))
    return 0


def story_needs_tip(path):
    """(state, names-or-why) for a story file's frontmatter `needs_tip`. state: absent, ok, malformed.
    ONE single-line inline list of bare words, like `deferred_acs`; a block sequence, a bare value or
    a wrapped flow list is malformed, never read as no edge."""
    try:
        text = Path(path).read_text(errors="replace")
    except OSError:
        return ("absent", [])
    if not (text.startswith("---\n") or text.startswith("---\r\n")):
        return ("absent", [])
    end = text.find("\n---", 3)
    if end == -1:
        return ("absent", [])
    for ln in text[4:end].split("\n"):
        m = re.match(r"^needs_tip:[ \t]*(.*?)[ \t]*$", ln.rstrip("\r"))
        if not m:
            continue
        v = m.group(1)
        if not (v.startswith("[") and v.endswith("]")):
            return ("malformed", "needs_tip in %s is not one single-line `[..]` list (a block sequence "
                                 "is refused, never read as no edge): `%s`" % (Path(path).name, v or "(empty value)"))
        inner = v[1:-1].strip()
        if inner == "":
            return ("ok", [])
        names = [t.strip() for t in inner.split(",")]
        bad = [t for t in names if not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_.-]*", t)]
        if bad:
            return ("malformed", "needs_tip in %s carries a token that is not a bare story name: %s"
                                 % (Path(path).name, ", ".join("`%s`" % b for b in bad)))
        return ("ok", names)
    return ("absent", [])


def list_edges():
    """`list-edges [--holds]`: the declared `needs_tip` edges of the implementation view, one line each
    `<key>\\t<pred key>\\t<pred token>`, yaml order then list order. The token is
    `dev/sprint-<N>/story-<e>-<i>` from the predecessor's FILE basename and `s<N>/stories/` directory,
    never from its yaml key. `--holds` prints per edge the `snapshot-update.sh --open-item` line instead.
    Exit 0 (empty included: no key anywhere); exit 2 with ONE stderr line naming the offence."""
    def die(msg):
        sys.stderr.write("sprint-status: list-edges UNEVALUABLE — %s\n" % msg)
        return 2
    lp = VIEWS[PRIMARY]
    rel = os.path.relpath(str(lp), str(root))
    if not lp.is_file():
        return die("no %s canonical at %s" % (PRIMARY, rel))
    try:
        text = lp.read_text(errors="replace")
    except OSError as e:
        return die("cannot read %s: %s" % (rel, e))
    state, entries = parse_story_entries(text)
    if state == "no-entries":
        return die("%s `stories:` block yields no entry key (a LIST form, or misindented)" % rel)
    vsprint, _ = parse(text)
    now = os.environ.get("AI_DLC_NOW", "")
    if now == "":
        import time
        now = str(int(time.time()))
    if not now.isdigit():
        return die("AI_DLC_NOW '%s' is not integer seconds" % now)
    info = []          # (key, resolved path or None, basename)
    for key, fields, _ in entries:
        r = resolve_story_file(lp, key, fields.get("file"), vsprint) if vsprint is not None else None
        p = None if r is None or isinstance(r, list) else r
        decl = fields.get("file")
        base = (p.name if p is not None else (os.path.basename(decl) if decl and decl != "-" else ""))
        info.append((key, p, base))
    ids = []           # per entry: the names it answers to
    for key, p, base in info:
        s = {key}
        m = re.match(r"^story-([0-9]+)-([0-9]+)", base)
        if m:
            e, i = m.group(1), m.group(2)
            s.update(["%s.%s" % (e, i), "story-%s-%s" % (e, i)])
            if p is not None:
                sm = re.search(r"(?:^|/)s([0-9]+)/stories/", str(p).replace(os.sep, "/"))
                if sm:
                    s.add("s%s-%s-%s" % (sm.group(1), e, i))
        ids.append(s)
    edges = []         # (key index, pred index)
    for ix, (key, p, base) in enumerate(info):
        if p is None:
            continue
        st, val = story_needs_tip(p)
        if st == "malformed":
            return die("%s: %s" % (key, val))
        for name in val:
            hit = [j for j, s in enumerate(ids) if name in s]
            if len(hit) != 1:
                return die("%s: needs_tip names '%s', which resolves to %s story of the sprint"
                           % (key, name, "no" if not hit else "more than one"))
            if hit[0] == ix:
                return die("%s: needs_tip names itself ('%s')" % (key, name))
            if (ix, hit[0]) not in edges:
                edges.append((ix, hit[0]))
    out = []
    for a, b in edges:
        pk, pp, pb = info[b]
        pm = re.match(r"^story-([0-9]+)-([0-9]+)-.*\.md$", pb)
        sm = re.search(r"(?:^|/)s([0-9]+)/stories/[^/]+$", str(pp).replace(os.sep, "/")) if pp is not None else None
        if pm is None or sm is None:
            return die("%s: predecessor %s has no file shaped s<N>/stories/story-<e>-<i>-*.md "
                       "(resolved: %s)" % (info[a][0], pk, pp if pp is not None else "none"))
        out.append((info[a][0], pk, "dev/sprint-%s/story-%s-%s" % (sm.group(1), pm.group(1), pm.group(2))))
    # a cycle among the declared edges
    adj = {}
    for a, b in edges:
        adj.setdefault(a, []).append(b)
    color = {}
    def dfs(u, path):
        color[u] = 1
        for v in adj.get(u, []):
            if color.get(v) == 1:
                return path + [u, v]
            if v not in color:
                c = dfs(v, path + [u])
                if c:
                    return c
        color[u] = 2
        return None
    for u in list(adj):
        if u not in color:
            c = dfs(u, [])
            if c:
                return die("needs_tip edges form a cycle: %s" % " -> ".join(info[x][0] for x in c[c.index(c[-1]):]))
    holds = bool(os.environ.get("HOLDS"))
    for k, pk, tok in out:
        if holds:
            print("bash scripts/ai-dlc/snapshot-update.sh --open-item 'held: %s until %s since %s'" % (k, tok, now))
        else:
            print("%s\t%s\t%s" % (k, pk, tok))
    return 0


if mode == "render":
    print(render_header())
    sys.exit(0)
elif mode == "check":
    sys.exit(check_file(os.environ["FILE"]))
elif mode == "sprint-id":
    print(resolve_sprint_id())
    sys.exit(0)
elif mode == "roll":
    sys.exit(roll())
elif mode == "close":
    sys.exit(close())
elif mode == "check-stories":
    sys.exit(check_stories())
elif mode == "derive-stories":
    sys.exit(derive_stories())
elif mode == "story-status":
    sys.exit(story_status_at_ref())
elif mode == "list-stories":
    sys.exit(story_status_at_ref() if os.environ.get("REF") else list_stories())
elif mode == "list-edges":
    sys.exit(list_edges())
elif mode == "view-history":
    sys.exit(view_history())
elif mode == "stem-names":
    # `stem-names --sprint <N> --keys <newline-separated entry keys> <idx>`: each key whose story_key_index_stem under
    # the REVIEW's sprint <N> is `story-<idx>`, one per line, in input order. A seam for merge-review-shards.sh
    # STORY-BIND, so the key grammar stays this file's alone. Exit 0 printed (empty included), 2 on usage.
    _sp = os.environ.get("SPRINT", "")
    _ix = os.environ.get("FILE", "")
    if not _sp.isdigit() or not _ix:
        fail("stem-names takes --sprint <N> (digits) and an <idx>", code=2)
    for _k in os.environ.get("KEYS", "").split("\n"):
        if _k and story_key_index_stem(_k, _sp) == "story-" + _ix:
            print(_k)
    sys.exit(0)
else:
    fail("unknown mode '%s'" % mode, code=2)
PY
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
ss_main "$@"
