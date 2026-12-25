#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# agent-definition-render/run.sh — prove render-agent-definitions.sh projects `aiDlcRoles` into
# `.claude/agents/<role>.md`, that `--check` discriminates a current projection from a drifted
# one, and that it neither defines a model-less role nor touches a definition it did not write.
#
# WHY THIS EXISTS. `.claude/agents/<role>.md` frontmatter is the ONLY channel that binds a
# subagent's reasoning effort, and it OUTRANKS the session's own resolution rather than filling
# a gap in it. Measured on the reference consumer, every spawn ran at the effort the SESSION
# resolved -- from its launch flag, or from the user's `effortLevel`/`modelSettings` -- and
# never at the role's. The dispatch guard's prompt sentence was read and had no effect, because
# effort is not something a prompt can set.
#
# WHAT THIS FIXTURE CANNOT SEE, STATED SO NOTHING READS IT AS COVERAGE. It cannot observe the
# delivered property -- that a spawn ran at the definition's effort -- because that needs a real
# subagent and a transcript. Every arm here checks a PROJECTION: the file the renderer wrote,
# and what `--check` says about it. The observation of the property itself is the subagent probe
# joined to the spawn ledger at Check 22, on a real consumer run.
#
# EVERY EXPECTATION IS DERIVED FROM THE SEEDED DECLARATION, never restated. An arm that listed
# the role names would pass while the renderer and the declaration drifted together away from
# it -- the hand-written list this whole mechanism replaces, reintroduced one layer down.
#
# Ships to consumers: the subject lands at `scripts/ai-dlc/render-agent-definitions.sh` via
# install.sh's copy loop over core/scripts/, so it is present there. TWO LAYOUTS, BOTH ROOTED
# THREE LEVELS UP FROM THIS FILE, AND NO VERSION-MARKER WALK (I106): an installed consumer has
# no VERSION at its root, so a walk for one resolves to nothing there and this would exit 2 on
# every consumer push.
#
#
# Exit: 0 = every assertion holds (or the subject is not installed yet), 1 = a regression,
#       2 = fixture broken.
set -uo pipefail

# The gate inherits every AI_DLC_* tunable a consumer set in settings.json. A fixture that drives
# a script while inheriting them tests the CONFIG, not the code (I10).
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done


HERE="$(cd "$(dirname "$0")" && pwd)"
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"
[ -n "$ROOT" ] || { echo "FIXTURE ERROR: could not resolve project root three levels above $HERE" >&2; exit 2; }

SUBJECT=""
for cand in "$ROOT/core/scripts/render-agent-definitions.sh" \
            "$ROOT/scripts/ai-dlc/render-agent-definitions.sh"; do
  [ -f "$cand" ] && { SUBJECT="$cand"; break; }
done

echo "agent-definition-render"
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT: it reaches a consumer on one pull and the code it
# guards may land on the next, so an absent subject reports SKIP rather than the green line that
# would read as "checked, and fine".
if [ -z "$SUBJECT" ]; then
  echo "  skip  render-agent-definitions.sh is not in this tree yet"
  echo "  0 failed, 1 skipped"
  fx_skip_exit "$HERE"
fi
if ! command -v jq >/dev/null 2>&1; then
  echo "  FIXTURE BROKEN: jq is absent, so the expected role set cannot be derived from the declaration"
  echo "  0 failed, 1 broken"
  exit 2
fi
# PRINT THE RESOLVED PATH. A mutant applied to the copy the run never loads leaves every arm
# green, which reads exactly like an arm that cannot fire.
echo "  subject: ${SUBJECT#"$ROOT"/}"
echo "HERMETIC-CONSUMED ${SUBJECT#"$ROOT"/}"

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
# A literal-tail path, never `. "$VAR"`: in a fixture opted in by an inproc: row, P1 reads an opaque source as a drive.
[ -f "$HERE/../lib/mutant.sh" ] || { echo "FIXTURE ERROR: lib/mutant.sh not found beside $HERE" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE ERROR: sourcing lib/mutant.sh failed" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/mutant.sh"

# IN PROCESS (BL-878). The subject is SOURCED once into this shell (its guard returns after defining rad_main) and
# every render calls rad_main in a subshell, so the subject's own `exit`, `set -uo pipefail` and variables stay there.
# The source is one fx_inproc pass (the inproc: row).
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. A consumer can receive this file one pull before the wrapped
# render-agent-definitions.sh, and sourcing a pre-wrap subject would run its whole body in this shell. So the shape is
# checked first, on its two halves: neither the `rad_main() {` line nor the column-0 source guard is a subject that
# predates the wrap, which prints SKIP and exits 0 (FIXTURE BROKEN, exit 2, in the distribution) -- never an ok. Exactly one half is a respelled subject this
# fixture can no longer drive, which FAILS. The distribution cannot reach the SKIP unnoticed: C5
# (validate-fixture-inprocess.sh) refuses a cli subject without the guard, and J3 refuses the start count moving.
rad_def=0; rad_guard=0
grep -q '^rad_main() {$' "$SUBJECT"; _gx=$?
[ "$_gx" -le 1 ] || { echo "FIXTURE ERROR: cannot read $SUBJECT (grep exit $_gx) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
[ "$_gx" -ne 0 ] || rad_def=1
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SUBJECT"; _gx=$?
[ "$_gx" -le 1 ] || { echo "FIXTURE ERROR: cannot read $SUBJECT (grep exit $_gx) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
[ "$_gx" -ne 0 ] || rad_guard=1
if [ "$rad_def$rad_guard" = 00 ]; then echo "SKIP: subject predates the in-process wrap"; fx_skip_exit "$HERE"; fi
if [ "$rad_def" = 0 ]; then echo "   FAIL  $SUBJECT carries the column-0 source guard but no \`rad_main() {\` line -- a respelled subject this fixture cannot drive" >&2; echo "agent-definition-render: FAIL (1)" >&2; exit 1; fi
if [ "$rad_guard" = 0 ]; then echo "   FAIL  $SUBJECT defines \`rad_main() {\` but carries no column-0 source guard -- a respelled subject; sourcing it would run rad_main in this shell" >&2; echo "agent-definition-render: FAIL (1)" >&2; exit 1; fi
fx_inproc "$SUBJECT"
. "$SUBJECT" || { echo "FIXTURE BROKEN: sourcing $SUBJECT failed" >&2; exit 2; }
declare -F rad_main > /dev/null || { echo "FIXTURE BROKEN: sourcing $SUBJECT defined no rad_main" >&2; exit 2; }

# fresh -> the PROJECT root of a new scratch world. seed.sh prints the `mktemp` directory it
# created; the project lives one level inside it, and `drop` removes exactly what the seed
# printed. Deriving the thing to delete from the project path instead is how the first cut of
# this fixture came to aim `rm -rf` at the system TMPDIR.
SEED_WORLDS=""
fresh() {
  local w
  w="$(bash "$HERE/seed.sh")" || return 1
  [ -d "$w/project" ] || return 1
  SEED_WORLDS="$SEED_WORLDS$w
"
  printf '%s\n' "$w/project"
}
drop() { # <project-root>
  local p="$1" w="${1%/project}"
  [ "$w" != "$p" ] || return 0            # not the shape the seed produces: refuse to delete
  case "$w" in */tmp|/tmp|/var/folders/*/T|'') return 0 ;; esac
  rm -rf "$w"
}

# clone <project> <tag> -> a copy of a small project tree inside this subject's world, for an arm
# that MUTATES. The expensive part (seed.sh + a render) is paid once per subject; a mutating arm
# copies the result instead of rebuilding it.
clone() {
  local c="$WLD/$2/project"
  mkdir -p "$WLD/$2" && cp -R "$1" "$c" && printf '%s\n' "$c"
}

render() { # <subject> <project> [args...] -- one in-process call of rad_main; the subject argument is the sourced one
  local p="$2"; shift 2
  fx_inproc "$SUBJECT"
  ( rad_main --root "$p" "$@" ) 2>&1
}

# THE SEED MUST BE ABLE TO EXPRESS EVERY DEFECT. Derived from the seeded declaration rather
# than assumed, so a future edit to seed.sh that flattens a distinction fails HERE, loudly,
# instead of quietly making four arms vacuous.
P0="$(fresh)" || { echo "FIXTURE BROKEN: seed.sh failed" >&2; exit 2; }
S0="$P0/.claude/settings.json"
# THE PERSONA WITH A MODEL IS OWNED BY ITS OWN ARM, so arm 1's set excludes the four persona names:
# a mutant that skips personas would otherwise fail arm 1 too, which is entanglement, not two findings.
PERSONA_WITH_MODEL="$(jq -r '.aiDlcRoles | to_entries[] | select(.value.model) | select(.key | test("^(cis|sm|tea|ux)$")) | .key' "$S0" | sed -n 1p)"
WITH_MODEL="$(jq -r '.aiDlcRoles | to_entries[] | select(.value.model) | select(.key | test("^(cis|sm|tea|ux)$") | not) | .key' "$S0")"
NO_MODEL="$(jq -r '.aiDlcRoles | to_entries[] | select(.value.model | not) | .key' "$S0")"
WITH_EFFORT="$(jq -r '.aiDlcRoles | to_entries[] | select(.value.model and (.value.effort // "" | test("^(low|medium|high|xhigh|max)$"))) | .key' "$S0" | sed -n 1p)"
NO_EFFORT="$(jq -r '.aiDlcRoles | to_entries[] | select(.value.model and (.value.effort == null)) | .key' "$S0" | sed -n 1p)"
BAD_EFFORT="$(jq -r '.aiDlcRoles | to_entries[] | select(.value.model and .value.effort and (.value.effort | test("^(low|medium|high|xhigh|max)$") | not)) | .key' "$S0" | sed -n 1p)"
# The omitClaudeMd token sets, derived the same way -- `== true` for the offender because a
# declared `false` is a VALID value that renders nothing (so it belongs to no arm's world), and
# `== null` for the near-miss for exactly that reason. The invalid set carries an explicit
# `!= null` conjunct BECAUSE jq's `tostring` prints null as the STRING "null", which fails the
# true/false test -- without it the key-ABSENT role is scored as the key-INVALID one, and the
# measured first cut did exactly that: the arm failed its role-name conjunct on every mutant,
# every run, because no stderr line could ever name a role nothing had rejected. That is the
# same `//`-eats-`false` family as the loader's null-safe load, approached from the other side.
WITH_OMIT="$(jq -r '.aiDlcRoles | to_entries[] | select(.value.omitClaudeMd == true) | .key' "$S0" | sed -n 1p)"
NO_OMIT="$(jq -r '.aiDlcRoles | to_entries[] | select(.value.model and (.value.omitClaudeMd == null)) | .key' "$S0" | sed -n 1p)"
BAD_OMIT="$(jq -r '.aiDlcRoles | to_entries[] | select(.value.model and (.value.omitClaudeMd != null) and (.value.omitClaudeMd | tostring | test("^(true|false)$") | not)) | .key' "$S0" | sed -n 1p)"
# The disallowedTools token sets. The valid one also carries omitClaudeMd: true, so its line ORDER
# against that line is observable. The boolean one is selected by TYPE, because it is the input a
# loader that stringifies scalars would accept: `true` matches the tool-name grammar.
DT_RE='^[A-Za-z][A-Za-z0-9_*-]*(, [A-Za-z][A-Za-z0-9_*-]*)*$'
DT_OK="$(jq -r --arg re "$DT_RE" '.aiDlcRoles | to_entries[] | select(.value.model and .value.omitClaudeMd == true and (.value.disallowedTools | type) == "string" and (.value.disallowedTools | test($re))) | .key' "$S0" | sed -n 1p)"
DT_EMPTY="$(jq -r '.aiDlcRoles | to_entries[] | select(.value.model and .value.disallowedTools == "") | .key' "$S0" | sed -n 1p)"
DT_BOOL="$(jq -r '.aiDlcRoles | to_entries[] | select(.value.model and (.value.disallowedTools | type) == "boolean") | .key' "$S0" | sed -n 1p)"
DT_MAL="$(jq -r --arg re "$DT_RE" '.aiDlcRoles | to_entries[] | select(.value.model and (.value.disallowedTools | type) == "string" and .value.disallowedTools != "" and (.value.disallowedTools | test($re) | not)) | .key' "$S0" | sed -n 1p)"
N_WITH_MODEL="$(printf '%s\n' "$WITH_MODEL" | grep -c .)"
if [ -z "$WITH_EFFORT" ] || [ -z "$NO_EFFORT" ] || [ -z "$BAD_EFFORT" ] \
   || [ -z "$WITH_OMIT" ] || [ -z "$NO_OMIT" ] || [ -z "$BAD_OMIT" ] \
   || [ -z "$DT_OK" ] || [ -z "$DT_EMPTY" ] || [ -z "$DT_BOOL" ] || [ -z "$DT_MAL" ] \
   || [ -z "${NO_MODEL// /}" ] || [ "$N_WITH_MODEL" -lt 2 ] || [ -z "$PERSONA_WITH_MODEL" ]; then
  echo "FIXTURE BROKEN: the seeded declaration yields with-effort='$WITH_EFFORT' no-effort='$NO_EFFORT' bad-effort='$BAD_EFFORT' with-omit='$WITH_OMIT' no-omit='$NO_OMIT' bad-omit='$BAD_OMIT' dt-ok='$DT_OK' dt-empty='$DT_EMPTY' dt-bool='$DT_BOOL' dt-malformed='$DT_MAL' no-model='$NO_MODEL' with-model=$N_WITH_MODEL persona-with-model='$PERSONA_WITH_MODEL' — the arms below cannot discriminate" >&2
  drop "$P0"
  exit 2
fi
drop "$P0"

# ---------------------------------------------------------------------------------------
# The arms, as functions returning 0 when the property HOLDS. Each is PRESENCE-shaped -- it
# demands a specific file or line APPEAR -- so a subject replaced by `exit 0` fails it by
# construction rather than passing as a clean run. The two ABSENCE-shaped properties
# (`no file for a model-less role`, `no effort line for an invalid level`) each sit in an arm
# whose OTHER conjunct is a presence, so neither can be satisfied by a program that did nothing.
# ---------------------------------------------------------------------------------------

# Arm 1: every role WITH a resolvable model gets a definition naming that model KEY.
arm_renders_model_bearing_roles() {
  local p="$1" subj="$2" r want
  [ "$SH_RC" -eq 0 ] || return 1                     # the ONE shared render of this subject
  while IFS= read -r r; do
    [ -n "$r" ] || continue
    [ -f "$p/.claude/agents/$r.md" ] || return 1
    want="$(jq -r --arg r "$r" '.aiDlcRoles[$r].model' "$p/.claude/settings.json")"
    grep -qxF -- "model: $want" "$p/.claude/agents/$r.md" || return 1
    grep -qxF -- "name: $r" "$p/.claude/agents/$r.md" || return 1
  done <<EOF
$WITH_MODEL
EOF
  return 0
}

# Arm 1c: a PARTY PERSONA that sets a model is defined like any role -- its model key and its
# effort both rendered. The renderer keys on the model key alone, so this holds by construction
# today; the arm and its mutant (M11) exist so a fix that special-cases persona names fails here.
arm_persona_with_model_is_defined() {
  local p="$1" subj="$2" f m e
  [ "$SH_RC" -eq 0 ] || return 1                     # the ONE shared render of this subject
  f="$p/.claude/agents/$PERSONA_WITH_MODEL.md"
  [ -f "$f" ] || return 1
  m="$(jq -r --arg r "$PERSONA_WITH_MODEL" '.aiDlcRoles[$r].model' "$p/.claude/settings.json")"
  e="$(jq -r --arg r "$PERSONA_WITH_MODEL" '.aiDlcRoles[$r].effort' "$p/.claude/settings.json")"
  grep -qxF -- "model: $m" "$f" || return 1
  grep -qxF -- "effort: $e" "$f" || return 1
  return 0
}

# Arm 1b: THE FRONTMATTER IS STILL FRONTMATTER. The harness parses `---` … `---` at the very
# top of the file, and the generated marker is a BODY line: it has to sit AFTER the closing
# fence, or the `model:`/`effort:` lines stop being frontmatter and the definition silently
# binds nothing -- which is this whole mechanism failing while every other arm stays green,
# because they all read the lines and not their POSITION.
#
# ASSERTED AS LINE NUMBERS, NOT AS PRESENCE. `grep -q 'model:'` holds just as well over a file
# whose fences moved, and that is exactly the state this arm exists to refuse.
arm_marker_sits_below_the_frontmatter() {
  local p="$1" subj="$2" f n_open n_close n_model n_effort n_marker
  [ "$SH_RC" -eq 0 ] || return 1                     # the ONE shared render of this subject
  f="$p/.claude/agents/$WITH_EFFORT.md"
  [ -f "$f" ] || return 1
  n_open="$(grep -nxF -- '---' "$f" | sed -n 1p | cut -d: -f1)"
  n_close="$(grep -nxF -- '---' "$f" | sed -n 2p | cut -d: -f1)"
  n_model="$(grep -n '^model:' "$f" | sed -n 1p | cut -d: -f1)"
  n_effort="$(grep -n '^effort:' "$f" | sed -n 1p | cut -d: -f1)"
  n_marker="$(grep -n 'AI/DLC GENERATED' "$f" | sed -n 1p | cut -d: -f1)"
  [ -n "$n_open" ] && [ -n "$n_close" ] && [ -n "$n_model" ] && [ -n "$n_effort" ] && [ -n "$n_marker" ] || return 1
  [ "$n_open" -eq 1 ] || return 1                       # the fence opens the FILE
  [ "$n_model" -gt "$n_open" ] && [ "$n_model" -lt "$n_close" ] || return 1
  [ "$n_effort" -gt "$n_open" ] && [ "$n_effort" -lt "$n_close" ] || return 1
  [ "$n_marker" -gt "$n_close" ] || return 1            # the marker is a BODY line
  return 0
}

# Arm 2: a role with NO model gets NO file, and a role WITH one does. The partition's two
# halves in one arm, so the absence half cannot be satisfied by a subject that wrote nothing.
arm_no_file_for_model_less_role() {
  local p="$1" subj="$2" r
  [ "$SH_RC" -eq 0 ] || return 1                     # the ONE shared render of this subject
  [ -f "$p/.claude/agents/$WITH_EFFORT.md" ] || return 1
  while IFS= read -r r; do
    [ -n "$r" ] || continue
    [ -e "$p/.claude/agents/$r.md" ] && return 1
  done <<EOF
$NO_MODEL
EOF
  return 0
}

# Arm 3: a VALID effort is rendered; a role with NO effort key gets NO effort line. Both
# directions, one property apart, in the same run.
arm_effort_line_tracks_the_declaration() {
  local p="$1" subj="$2" want
  [ "$SH_RC" -eq 0 ] || return 1                     # the ONE shared render of this subject
  want="$(jq -r --arg r "$WITH_EFFORT" '.aiDlcRoles[$r].effort' "$p/.claude/settings.json")"
  grep -qxF -- "effort: $want" "$p/.claude/agents/$WITH_EFFORT.md" || return 1
  [ -f "$p/.claude/agents/$NO_EFFORT.md" ] || return 1
  grep -q '^effort:' "$p/.claude/agents/$NO_EFFORT.md" && return 1
  return 0
}

# Arm 4: an INVALID effort is OMITTED from the file and REPORTED on stderr, while the rest of
# that role's definition is still written. A level the harness does not accept is worse than
# none: the harness's own fallback is silent and the file reads as though it bound something.
arm_invalid_effort_omitted_and_reported() {
  local p="$1" subj="$2" err
  err="$SH_ERR"
  [ -f "$p/.claude/agents/$BAD_EFFORT.md" ] || return 1
  grep -q '^effort:' "$p/.claude/agents/$BAD_EFFORT.md" && return 1
  grep -q 'invalid effort' <<<"$err" || return 1
  grep -qF -- "$BAD_EFFORT" <<<"$err" || return 1
  return 0
}

# Arm 4b: an `omitClaudeMd: true` declaration renders a frontmatter line INSIDE the fences; a
# role without the key gets NO such line; a non-boolean value is OMITTED from the file and
# REPORTED on stderr. Three worlds, both directions, one arm -- the mirror of arms 3 and 4.
# The property itself (a spawn that stops RECEIVING the consumer's CLAUDE.md) is unobservable
# from this tree, exactly like the effort property this fixture's header names: what is asserted
# is the projection the renderer wrote, and the harness consumes that. The line-POSITION check
# is not arm 1b restated -- arm 1b reads the alpha lines' positions, and if alpha grew its
# `omitClaudeMd:` line BELOW the closing fence no arm but this one would notice, while the
# harness would read the definition as though the flag were never declared.
arm_omit_claude_md_tracks_the_declaration() {
  local p="$1" subj="$2" f out n_open n_close n_omit
  [ "$SH_RC" -eq 0 ] || return 1
  out="$SH_OUT$SH_ERR"
  # The offender world: the line APPEARS, between the fences. This is the arm's presence
  # conjunct -- a subject replaced by `exit 0` cannot satisfy it, per the harness rule.
  f="$p/.claude/agents/$WITH_OMIT.md"
  [ -f "$f" ] || return 1
  grep -qxF -- 'omitClaudeMd: true' "$f" || return 1
  n_open="$(grep -nxF -- '---' "$f" | sed -n 1p | cut -d: -f1)"
  n_close="$(grep -nxF -- '---' "$f" | sed -n 2p | cut -d: -f1)"
  n_omit="$(grep -n '^omitClaudeMd:' "$f" | sed -n 1p | cut -d: -f1)"
  [ -n "$n_open" ] && [ -n "$n_close" ] && [ -n "$n_omit" ] || return 1
  [ "$n_omit" -gt "$n_open" ] && [ "$n_omit" -lt "$n_close" ] || return 1
  # The near-miss world: a definition IS written, and carries no omitClaudeMd line.
  f="$p/.claude/agents/$NO_OMIT.md"
  [ -f "$f" ] || return 1
  grep -q '^omitClaudeMd:' "$f" && return 1
  # The invalid world: no line, but the value is named on the report -- a harness-unaccepted
  # value written silently would read as a bound property, the invalid-effort class again.
  f="$p/.claude/agents/$BAD_OMIT.md"
  [ -f "$f" ] || return 1
  grep -q '^omitClaudeMd:' "$f" && return 1
  grep -qi 'omitclaudemd' <<<"$out" || return 1
  grep -qF -- "$BAD_OMIT" <<<"$out" || return 1
  return 0
}

# Arm 4c: a valid `disallowedTools` string renders VERBATIM as a frontmatter line inside the
# fences, after the omitClaudeMd line; a role without the key gets no such line. Presence-shaped.
arm_disallowed_tools_renders() {
  local p="$1" f want n_close n_omit n_dt
  [ "$SH_RC" -eq 0 ] || return 1
  f="$p/.claude/agents/$DT_OK.md"
  [ -f "$f" ] || return 1
  want="$(jq -r --arg r "$DT_OK" '.aiDlcRoles[$r].disallowedTools' "$p/.claude/settings.json")"
  grep -qxF -- "disallowedTools: $want" "$f" || return 1
  [ "$(grep -c '^disallowedTools:' "$f")" -eq 1 ] || return 1
  n_close="$(grep -nxF -- '---' "$f" | sed -n 2p | cut -d: -f1)"
  n_omit="$(grep -n '^omitClaudeMd:' "$f" | sed -n 1p | cut -d: -f1)"
  n_dt="$(grep -n '^disallowedTools:' "$f" | sed -n 1p | cut -d: -f1)"
  [ -n "$n_close" ] && [ -n "$n_omit" ] && [ -n "$n_dt" ] || return 1
  [ "$n_dt" -gt "$n_omit" ] && [ "$n_dt" -lt "$n_close" ] || return 1
  [ -f "$p/.claude/agents/$NO_OMIT.md" ] || return 1
  grep -q '^disallowedTools:' "$p/.claude/agents/$NO_OMIT.md" && return 1
  return 0
}

# Arm 4d: an EMPTY disallowedTools string renders no line and is not reported, while its
# definition is still written.
arm_disallowed_tools_empty_renders_nothing() {
  local p="$1" f
  [ "$SH_RC" -eq 0 ] || return 1
  f="$p/.claude/agents/$DT_EMPTY.md"
  [ -f "$f" ] || return 1
  grep -q '^name: ' "$f" || return 1
  grep -q '^disallowedTools' "$f" && return 1
  grep -qF -- "$DT_EMPTY(" <<<"$SH_ERR" && return 1
  return 0
}

# Arm 4e: a non-string value (a boolean, which stringified would pass the name grammar) and a
# string off the grammar are each OMITTED from their definition and NAMED on stderr.
arm_disallowed_tools_invalid_omitted_and_reported() {
  local p="$1" r
  [ "$SH_RC" -eq 0 ] || return 1
  grep -q 'invalid disallowedTools' <<<"$SH_ERR" || return 1
  for r in "$DT_BOOL" "$DT_MAL"; do
    [ -f "$p/.claude/agents/$r.md" ] || return 1
    grep -q '^disallowedTools' "$p/.claude/agents/$r.md" && return 1
    grep -qF -- " $r(" <<<"$SH_ERR" || return 1
  done
  return 0
}

# Arm 4f: --check sees a disallowedTools change in either direction: the SETTINGS value moved
# (red, naming the role), the rendered LINE deleted by hand (red), and a re-render (green).
arm_disallowed_tools_check_drift() {
  local p subj="$2" f out rc_set rc_hand rc_after
  [ "$SH_RC" -eq 0 ] || return 1
  p="$(clone "$1" a4f)" || return 1
  jq --arg r "$DT_OK" '.aiDlcRoles[$r].disallowedTools = "Agent"' "$p/.claude/settings.json" > "$p/.s.new" || return 1
  mv "$p/.s.new" "$p/.claude/settings.json"
  out="$(render "$subj" "$p" --check)"; rc_set=$?
  grep -q "DRIFTED.*$DT_OK" <<<"$out" || return 1
  render "$subj" "$p" >/dev/null || return 1
  f="$p/.claude/agents/$DT_OK.md"
  grep -qxF 'disallowedTools: Agent' "$f" || return 1
  grep -v '^disallowedTools:' "$f" > "$f.cut" || return 1
  mv "$f.cut" "$f"
  render "$subj" "$p" --check >/dev/null 2>&1; rc_hand=$?
  render "$subj" "$p" >/dev/null || return 1
  render "$subj" "$p" --check >/dev/null 2>&1; rc_after=$?
  [ "$rc_set" -eq 1 ] && [ "$rc_hand" -eq 1 ] && [ "$rc_after" -eq 0 ]
}

# Arm 5: the declaration and its projection are BYTE-JOINED, and `--check` is what holds them
# together. Four worlds in one arm: fresh (green), the SETTINGS entry moved (red), the
# DEFINITION hand-edited (red), and a re-render (green again).
#
# ONE ARM AND NOT TWO, WHICH IS A CORRECTION THIS FIXTURE MADE AGAINST ITSELF. The two drift
# directions were written as separate arms, and the mutant that deletes the comparison killed
# both -- correctly, because there is only one comparison. Two arms failing together cannot say
# which is load-bearing, and `fixture-mutants.md` is explicit that where both findings are true
# the ARMS overlap rather than the mutant being wrong: one of them owns the case and the other
# stands down. Here neither could stand down without dropping a seed, so they are one arm with
# both seeds instead.
#
# THE FINAL WORLD IS NOT DECORATION. An arm that only ever drives `--check` to RED establishes
# that the standard is violable and never that it is SATISFIABLE, and an unsatisfiable gate is
# one an operator switches off.
arm_check_joins_declaration_to_projection() {
  local p f rc_fresh rc_settings rc_handedit rc_moved rc_after
  local subj="$2"
  [ "$SH_RC" -eq 0 ] || return 1
  p="$(clone "$1" a5)" || return 1
  render "$subj" "$p" --check >/dev/null 2>&1; rc_fresh=$?

  jq --arg r "$WITH_EFFORT" '.aiDlcRoles[$r].effort = "low"' "$p/.claude/settings.json" > "$p/.s.new" || return 1
  mv "$p/.s.new" "$p/.claude/settings.json"
  render "$subj" "$p" --check >/dev/null 2>&1; rc_settings=$?

  render "$subj" "$p" >/dev/null || return 1
  printf 'effort: max\n' >> "$p/.claude/agents/$WITH_EFFORT.md"
  render "$subj" "$p" --check >/dev/null 2>&1; rc_handedit=$?

  # FOURTH WORLD: the MARKER LINE hoisted above the opening fence, every frontmatter key left
  # byte-identical. This is the one edit that keeps `model:` and `effort:` present while the
  # harness stops reading them as frontmatter at all -- the definition then binds NOTHING and
  # looks entirely correct to any checker that greps for keys. It is a world and not its own
  # arm because the thing that CATCHES it is the byte comparison this arm already owns: given
  # its own arm, the mutant that deletes that comparison killed both, which is entanglement
  # rather than two findings.
  render "$subj" "$p" >/dev/null || return 1
  f="$p/.claude/agents/$WITH_EFFORT.md"
  { grep -F 'AI/DLC GENERATED' "$f"; grep -vF 'AI/DLC GENERATED' "$f"; } > "$f.moved" || return 1
  mv "$f.moved" "$f"
  grep -q '^model:' "$f" && grep -q '^effort:' "$f" || return 1   # control: the keys are all still there
  render "$subj" "$p" --check >/dev/null 2>&1; rc_moved=$?

  render "$subj" "$p" >/dev/null || return 1
  render "$subj" "$p" --check >/dev/null 2>&1; rc_after=$?

  [ "$rc_fresh" -eq 0 ] && [ "$rc_settings" -eq 1 ] && [ "$rc_handedit" -eq 1 ] \
    && [ "$rc_moved" -eq 1 ] && [ "$rc_after" -eq 0 ]
}

# Arm 7: an UNMARKED foreign definition is neither reported nor deleted, in either mode.
# A consumer may have agents of its own and they are none of this renderer's business.
arm_foreign_definition_untouched() {
  local p="$1" subj="$2" out before
  before="$PRE/.claude/agents/my-own-helper.md"       # the seed's copy, snapshotted BEFORE the shared render
  [ -f "$before" ] || return 1
  [ "$SH_RC" -eq 0 ] || return 1
  cmp -s "$before" "$p/.claude/agents/my-own-helper.md" || return 1
  grep -q 'my-own-helper' <<<"$SH_OUT$SH_ERR" && return 1
  out="$(render "$subj" "$p" --check)" || return 1
  cmp -s "$before" "$p/.claude/agents/my-own-helper.md" || return 1
  grep -q 'my-own-helper' <<<"$out" && return 1
  # The presence conjunct: a definition the renderer DOES own was written in the same run, so
  # this arm cannot be satisfied by a subject that touched nothing at all.
  [ -f "$p/.claude/agents/$WITH_EFFORT.md" ] || return 1
  return 0
}

# Arm 8: a STALE generated projection -- a role that left aiDlcRoles -- is RED under --check and
# REMOVED by a write. The file keeps binding a model and an effort for a role the configuration
# no longer describes, because the harness reads the directory and not the settings.
arm_stale_projection_is_caught_and_cleared() {
  local p subj="$2" out rc
  [ "$SH_RC" -eq 0 ] || return 1
  p="$(clone "$1" a8)" || return 1
  jq --arg r "$NO_EFFORT" 'del(.aiDlcRoles[$r])' "$p/.claude/settings.json" > "$p/.s.new" || return 1
  mv "$p/.s.new" "$p/.claude/settings.json"
  out="$(render "$subj" "$p" --check)"; rc=$?
  [ "$rc" -eq 1 ] || return 1
  grep -q 'no longer in aiDlcRoles' <<<"$out" || return 1
  grep -qF -- "$NO_EFFORT" <<<"$out" || return 1
  render "$subj" "$p" >/dev/null || return 1
  [ -e "$p/.claude/agents/$NO_EFFORT.md" ] && return 1
  # THIS ARM STANDS DOWN ON THE FOREIGN FILE, DELIBERATELY. Asserting here that a hand-written
  # definition survived the sweep entangles this arm with arm 7, which OWNS that property: a
  # mutant widening the sweep past the generated marker then fails both, and two arms failing
  # together cannot say which one is load-bearing. Measured on the first cut of this fixture.
  # The presence conjunct that keeps this arm non-vacuous is the report text above, which a
  # subject emitting nothing cannot produce.
  return 0
}

# Arm 9: --check WRITES NOTHING, over a tree holding BOTH states it could be tempted to repair:
# one definition DRIFTED, and one MISSING ALTOGETHER.
#
# THE MISSING ONE IS WHY THIS ARM IS SEPARABLE FROM THE DRIFT ARMS. A `--check` that repairs a
# DRIFTED file is indistinguishable from one that cannot detect drift -- the same mutant kills
# arms 5, 6 and 10 as well, and four arms failing together cannot say which is load-bearing
# (measured on the first cut of this fixture). A `--check` that writes only the MISSING file
# while still REPORTING it is the wrong fix that changes no verdict anywhere else, and it is
# also the likelier one: "create it if it is not there" reads as helpfulness rather than as a
# gate mutating the tree it is reading. This arm owns that case and nothing else does.
arm_check_never_writes() {
  local p subj="$2" before after
  [ "$SH_RC" -eq 0 ] || return 1
  p="$(clone "$1" a9)" || return 1
  rm -f "$p/.claude/agents/$NO_EFFORT.md"
  jq --arg r "$WITH_EFFORT" '.aiDlcRoles[$r].effort = "low"' "$p/.claude/settings.json" > "$p/.s.new" || return 1
  mv "$p/.s.new" "$p/.claude/settings.json"
  before="$p/.digest.before"
  ( cd "$p/.claude/agents" && shasum -a 256 -- *.md ) > "$before" || return 1
  # PRESENCE CONJUNCT, ASSERTED BEFORE THE COMPARISON, AND KEYED ON A FILE THE RENDERER OWNS.
  # `[ -s "$before" ]` alone was NOT enough and the inert-subject probe proved it: the seed
  # plants a hand-written definition, so the digest is non-empty over a tree where the renderer
  # never wrote anything, and this arm passed against a subject replaced by `exit 0`. The
  # discriminating fact is that a definition the renderer PRODUCED is in the set being compared.
  grep -q " $WITH_EFFORT.md\$" "$before" || return 1
  render "$subj" "$p" --check >/dev/null 2>&1
  after="$p/.digest.after"
  ( cd "$p/.claude/agents" && shasum -a 256 -- *.md ) > "$after" || return 1
  cmp -s "$before" "$after" || return 1
  [ -e "$p/.claude/agents/$NO_EFFORT.md" ] && return 1
  return 0
}

# Arm 10: the three states are DISTINCT exit codes. A project with no aiDlcRoles is NOT
# APPLICABLE (3), a rendered one PASSes (0), a drifted one FAILs (1). Collapsing the first into
# a pass is what makes a gate print the same line for "nothing to look at" and "looked, clean".
arm_three_states_are_distinct() {
  local p subj="$2" rc_na rc_fail rc_pass
  p="$(clone "$PRE" a10)" || return 1                 # the pre-render snapshot: the drifted state needs no definitions
  jq 'del(.aiDlcRoles)' "$p/.claude/settings.json" > "$p/.s.new" || return 1
  cp "$p/.claude/settings.json" "$p/.s.orig" || return 1
  mv "$p/.s.new" "$p/.claude/settings.json"
  render "$subj" "$p" --check >/dev/null 2>&1; rc_na=$?
  cp "$p/.s.orig" "$p/.claude/settings.json" || return 1
  render "$subj" "$p" --check >/dev/null 2>&1; rc_fail=$?
  render "$subj" "$p" >/dev/null || return 1
  render "$subj" "$p" --check >/dev/null 2>&1; rc_pass=$?
  [ "$rc_na" -eq 3 ] && [ "$rc_fail" -eq 1 ] && [ "$rc_pass" -eq 0 ]
}

# Arm 11: idempotent. Four renders leave the SAME SET of files with the SAME BYTES.
#
# ASSERTED AS A SET AND A DIGEST, NEVER AS A COUNT. A count is a property of WHICH roles the
# renderer decided to define, which is arms 1 and 2's subject -- keying idempotence on it makes
# every mutation of the role decision fail this arm too, and the harness reports entanglement it
# is right to report. Measured on the first cut of this fixture: two mutants each moved three
# cells for exactly that reason. What idempotence owns is that running the program again changes
# nothing, and that is expressible without knowing what the first run produced.
arm_idempotent() {
  local p subj="$2" h1 h2 p0="$1"
  [ "$SH_RC" -eq 0 ] || return 1
  h1="$( cd "$p0/.claude/agents" && shasum -a 256 -- *.md )" || return 1   # digest of the shared render
  p="$(clone "$p0" a11)" || return 1
  # PRESENCE CONJUNCT, KEYED ON A FILE THE RENDERER OWNS. `[ -n "$h1" ]` was NOT enough and the
  # inert-subject probe proved it: the seed plants a hand-written definition, so two runs of a
  # subject replaced by `exit 0` produce identical non-empty digests and this arm passed. A
  # generated file must be IN the set whose stability is being asserted.
  grep -q " $WITH_EFFORT.md\$" <<<"$h1" || return 1
  for _ in 1 2 3; do render "$subj" "$p" >/dev/null || return 1; done
  h2="$( cd "$p/.claude/agents" && shasum -a 256 -- *.md )" || return 1
  [ "$h1" = "$h2" ] || return 1
  return 0
}

# Arm 14: the rendered body carries the protected-path line, in a role that has a definition. Presence-shaped:
# a subject that renders nothing has no body to carry it. Keyed on the whole line, -x -F.
arm_body_carries_protected_read_line() {
  local p="$1" subj="$2" f
  [ "$SH_RC" -eq 0 ] || return 1                     # the ONE shared render of this subject
  f="$p/.claude/agents/$WITH_EFFORT.md"
  [ -f "$f" ] || return 1
  grep -qxF -- 'A path `.claude/hooks/ai-dlc-protect.sh` protects (its PROTECTED_PATTERNS) is read with the native Read tool, never with a context-mode tool (ctx_*): the hook denies those calls.' "$f"
}

# Arm 15: the INSTALLED role file is embedded verbatim between the ROLE-CONTRACT markers, below the role-specific
# first line the dispatch guard keys on, and --check names a later role-file edit as the cause. Presence-shaped on
# both halves: the region must equal the role file byte for byte, and the drift line must name the role file. The
# seeded role file carries a `---` line, the shape that would end a region read off a frontmatter fence.
arm_role_contract_embedded_and_named_on_drift() {
  local p subj="$2" f rf out rc
  [ "$SH_RC" -eq 0 ] || return 1
  p="$(clone "$1" a15)" || return 1
  rf="$p/.claude/team-roles/$WITH_EFFORT.md"; f="$p/.claude/agents/$WITH_EFFORT.md"
  mkdir -p "$p/.claude/team-roles" || return 1
  printf '# Role: %s\n\n## Contract\nDo the role.\n\n---\n\n## Escalation\nAsk the lead.\n' "$WITH_EFFORT" > "$rf" || return 1
  render "$subj" "$p" >/dev/null || return 1
  awk 'f && /^<!-- ROLE-CONTRACT END -->$/{exit} f{print} /^<!-- ROLE-CONTRACT BEGIN /{f=1}' "$f" | cmp -s - "$rf" || return 1
  local l1
  l1="$(awk 'NR==1{next} /^---$/{b=1; next} b && /^<!-- AI\/DLC GENERATED:/{next} b{print; exit}' "$f")" || return 1
  [ "$l1" = "Your operating contract is \`.claude/team-roles/$WITH_EFFORT.md\`. Read it and follow it as your" ] || return 1
  out="$(render "$subj" "$p" --check)"; rc=$?
  [ "$rc" -eq 0 ] || return 1
  printf 'Also: report to the lead.\n' >> "$rf"
  out="$(render "$subj" "$p" --check)"; rc=$?
  [ "$rc" -eq 1 ] && grep -q "embeds a stale copy of its role file.*$WITH_EFFORT(.claude/team-roles/$WITH_EFFORT.md)" <<<"$out"
}

# THE BASE CONTRACT OF AN ESCALATED ROLE. A role named `<r>-escalated` whose own file starts a line with the sentence that
# names the base-currency line gets a second region holding its base file; every other file renders one region. esc_world
# builds one project per run_arms from the SHIPPED role files (renders once), plus three seeded roles: `old-escalated` (the
# superseded wording, which names the base path), `oldx` (that file's twin without the suffix) and `sent` (the sentence in
# a role without the suffix). Each arm that edits copies it.
ESC_ROLES="dev pm code-reviewer"
esc_world() {
  local r
  [ -z "${ESC_P:-}" ] || return 0
  ESC_P="$(clone "$PRE" esc)" || return 1
  mkdir -p "$ESC_P/.claude/team-roles" || return 1
  for r in $ESC_ROLES; do cp "$TEAM_ROLES/$r.md" "$TEAM_ROLES/$r-escalated.md" "$ESC_P/.claude/team-roles/" || return 1; done
  printf '# Role\n\nRead `.claude/team-roles/old.md` (native Read) and follow it IN FULL.\n' > "$ESC_P/.claude/team-roles/old-escalated.md"
  cp "$ESC_P/.claude/team-roles/old-escalated.md" "$ESC_P/.claude/team-roles/oldx.md"
  printf '# Role: base of the old wording\n' > "$ESC_P/.claude/team-roles/old.md"
  printf 'Read `.claude/team-roles/old.md` unless your task prompt opens with the line `base-contract-current: old`.\n' > "$ESC_P/.claude/team-roles/sent.md"
  jq '.aiDlcRoles = ({"dev-escalated":1,"pm-escalated":1,"code-reviewer-escalated":1,"old-escalated":1,"oldx":1,"sent":1} | map_values({model:"opus",effort:"high"}))' \
    "$PRE/.claude/settings.json" > "$ESC_P/.claude/settings.json" || return 1
  ESC_OUT="$(render "$SUBJECT" "$ESC_P")" || return 1
}
esc_regions() { # esc_regions <definition> -> the line number of each region's BEGIN line, one per line
  sed -n '/^<!-- ROLE-CONTRACT BEGIN /=' "$1"
}
esc_body() { # esc_body <definition> <role> -> the text of that role's region
  awk -v b="<!-- ROLE-CONTRACT BEGIN .claude/team-roles/$2.md -->" 'f && $0 == "<!-- ROLE-CONTRACT END -->" {exit} f {print} $0 == b {f=1}' "$1"
}
arm_base_embedded_second() {
  local r f o b
  esc_world || return 1
  for r in $ESC_ROLES; do
    f="$ESC_P/.claude/agents/$r-escalated.md"
    [ "$(esc_regions "$f" | grep -c .)" = 2 ] || return 1
    o="$(grep -nxF "<!-- ROLE-CONTRACT BEGIN .claude/team-roles/$r-escalated.md -->" "$f" | cut -d: -f1)"
    b="$(grep -nxF "<!-- ROLE-CONTRACT BEGIN .claude/team-roles/$r.md -->" "$f" | cut -d: -f1)"
    [ -n "$o" ] && [ -n "$b" ] && [ "$o" -lt "$b" ] || return 1
    esc_body "$f" "$r-escalated" | cmp -s - "$TEAM_ROLES/$r-escalated.md" || return 1
    esc_body "$f" "$r" | cmp -s - "$TEAM_ROLES/$r.md" || return 1
  done
  render "$SUBJECT" "$ESC_P" --check >/dev/null
}
arm_base_old_wording_unchanged() {
  esc_world || return 1
  [ "$(esc_regions "$ESC_P/.claude/agents/old-escalated.md" | grep -c .)" = 1 ] || return 1
  sed 's/old-escalated/oldx/g' "$ESC_P/.claude/agents/old-escalated.md" | cmp -s - "$ESC_P/.claude/agents/oldx.md"
}
arm_base_needs_the_suffix() {
  esc_world || return 1
  [ "$(esc_regions "$ESC_P/.claude/agents/sent.md" | grep -c .)" = 1 ] && ! grep -q '^The next region' "$ESC_P/.claude/agents/sent.md"
}
esc_drift() { # esc_drift <tag> <role file edited> -> --check's output for dev-escalated, exit in ESC_RC
  local p
  p="$(clone "$ESC_P" "$1")" || return 1
  printf 'A clause added later.\n' >> "$p/.claude/team-roles/$2.md"
  ESC_CHK="$(render "$SUBJECT" "$p" --check --role dev-escalated)"; ESC_RC=$?
}
arm_base_drift_names_the_base() {
  esc_world && esc_drift escb dev || return 1
  [ "$ESC_RC" = 1 ] && grep -qF 'dev-escalated(.claude/team-roles/dev.md)' <<<"$ESC_CHK" && ! grep -qF '(.claude/team-roles/dev-escalated.md)' <<<"$ESC_CHK"
}
arm_own_drift_names_the_own() {
  esc_world && esc_drift esco dev-escalated || return 1
  [ "$ESC_RC" = 1 ] && grep -qF 'dev-escalated(.claude/team-roles/dev-escalated.md)' <<<"$ESC_CHK" && ! grep -qF '(.claude/team-roles/dev.md)' <<<"$ESC_CHK"
}
arm_base_missing_or_empty_embeds_nothing() {
  local p o k
  esc_world || return 1
  ! grep -q 'base role file' <<<"$ESC_OUT" || return 1
  p="$(clone "$ESC_P" escm)" || return 1
  for k in missing empty; do
    rm -f "$p/.claude/team-roles/dev.md"; [ "$k" = missing ] || : > "$p/.claude/team-roles/dev.md"
    o="$(render "$SUBJECT" "$p" --role dev-escalated)" || return 1
    [ "$(grep -c 'base role file .claude/team-roles/dev.md is missing, unreadable or empty' <<<"$o")" = 1 ] || return 1
    [ "$(esc_regions "$p/.claude/agents/dev-escalated.md" | grep -c .)" = 1 ] || return 1
  done
}

# ONE CAUSE, ONE LINE. --check names a file that is no generated definition, a changed role file, any other difference and
# a declared role with no definition on a line each. Every arm asserts WHICH role is on WHICH line; the arms of one world
# read one --check output. Each role carries one shape, so a wrong line names its role.
L_UNM='is not a generated definition and a render overwrites it'
L_DRI='has DRIFTED from aiDlcRoles'
L_RF='embeds a stale copy of its role file'
L_RF_WHY='a role file it embeds was changed, added or removed, or the embedded copy was edited by hand'
L_GONE='no longer in aiDlcRoles'
L_NODEF='still declared in aiDlcRoles that render no definition'
on_line() { # on_line <output> <phrase> <role> -> 0 when the line holding <phrase> names <role> in its list
  local l
  l="$(grep -F -- "$2" <<<"$1")" || return 1
  l="${l##*:}"
  case "$l " in *" $3 "*|*" $3("*) return 0 ;; esac
  return 1
}
only_on() { # only_on <output> <phrase> <role> -> 0 when that line names <role> and no other line of the five does
  local q
  on_line "$1" "$2" "$3" || return 1
  for q in "$L_UNM" "$L_DRI" "$L_RF" "$L_GONE" "$L_NODEF"; do
    [ "$q" = "$2" ] || ! on_line "$1" "$q" "$3" || return 1
  done
}
hand_edit() { # hand_edit <definition> <awk program> -> the file rewritten; 1 when the edit changed nothing
  awk "$2" "$1" > "$1.new" && ! cmp -s "$1" "$1.new" && mv "$1.new" "$1"
}
rolefile_world() { # a copy of the shared render plus the role india, with a role file per role, rendered once
  local r
  [ -z "${RW_P:-}" ] || return 0
  RW_P="$(clone "$1" rw)" || return 1
  mkdir -p "$RW_P/.claude/team-roles" || return 1
  jq '.aiDlcRoles.india = .aiDlcRoles.golf' "$RW_P/.claude/settings.json" > "$RW_P/s.new" && mv "$RW_P/s.new" "$RW_P/.claude/settings.json" || return 1
  for r in alpha bravo delta sm echo foxtrot golf hotel india; do
    [ "$r" = india ] || [ -f "$RW_P/.claude/agents/$r.md" ] || return 1
    printf '# Role: %s\n\nDo the role.\n' "$r" > "$RW_P/.claude/team-roles/$r.md" || return 1
  done
  RW_OUT="$(render "$SUBJECT" "$RW_P")"
}
causes_world() {
  local a
  [ -z "${CW_OUT:-}" ] || return 0
  rolefile_world "$1" && CW_P="$(clone "$RW_P" cw)" || return 1
  a="$CW_P/.claude/agents"
  printf 'A clause added later.\n' >> "$CW_P/.claude/team-roles/alpha.md" || return 1
  printf 'A clause added later.\n' >> "$CW_P/.claude/team-roles/bravo.md" || return 1
  hand_edit "$a/alpha.md" '/^effort: /{print "effort: max"; next} {print}' || return 1
  hand_edit "$a/delta.md" '/^model: /{print "model: haiku"; next} {print}' || return 1
  hand_edit "$a/sm.md" '/^contract: its text follows below/{print $0 " Edited."; next} {print}' || return 1
  printf 'A clause added later.\n' >> "$CW_P/.claude/team-roles/india.md" && hand_edit "$a/india.md" '!/^contract: its text follows below/' || return 1
  hand_edit "$a/echo.md" '{print} END{print "<!-- ROLE-CONTRACT BEGIN .claude/team-roles/zulu.md -->\nDo zulu.\n<!-- ROLE-CONTRACT END -->"}' || return 1
  printf '%s' "$(cat "$a/foxtrot.md")" > "$a/foxtrot.new" && ! cmp -s "$a/foxtrot.new" "$a/foxtrot.md" && mv "$a/foxtrot.new" "$a/foxtrot.md" || return 1
  printf '\n' >> "$a/golf.md"
  printf -- '---\nname: hotel\nmodel: sonnet\n---\nMy own hotel.\n' > "$a/hotel.md"
  CW_OUT="$(render "$SUBJECT" "$CW_P" --check)"; CW_RC=$?
}
arm_check_names_both_causes() {
  causes_world "$1" && [ "$CW_RC" = 1 ] && on_line "$CW_OUT" "$L_RF" alpha && on_line "$CW_OUT" "$L_DRI" alpha
}
arm_check_deleted_pair_line_beside_role_file_change() {
  causes_world "$1" && on_line "$CW_OUT" "$L_RF" india && on_line "$CW_OUT" "$L_DRI" india
}
arm_check_role_file_change_alone() {
  causes_world "$1" && only_on "$CW_OUT" "$L_RF" bravo && on_line "$CW_OUT" "$L_RF_WHY" bravo && ! on_line "$CW_OUT" "$L_RF_WHY" delta \
    && ! grep -F -- "$L_DRI" <<<"$CW_OUT" | grep -F "embedded copy was edited by hand" >/dev/null
}
arm_check_hand_edit_alone() {
  causes_world "$1" && only_on "$CW_OUT" "$L_DRI" delta && only_on "$CW_OUT" "$L_DRI" sm
}
arm_check_red_always_names_a_definition() {
  local r
  causes_world "$1" || return 1
  for r in echo foxtrot golf; do only_on "$CW_OUT" "$L_DRI" "$r" || return 1; done
}
arm_unmarked_file_named_apart() {
  local o a
  causes_world "$1" && only_on "$CW_OUT" "$L_UNM" hotel || return 1
  ! grep -q my-own-helper <<<"$CW_OUT" || return 1
  grep -q 'definition(s) written' <<<"$RW_OUT" && ! grep -q 'were not generated definitions' <<<"$RW_OUT" || return 1
  a="$(clone "$CW_P" cww)" || return 1
  o="$(render "$SUBJECT" "$a")" || return 1
  on_line "$o" 'were not generated definitions' hotel && ! on_line "$o" 'were not generated definitions' delta || return 1
  ! grep -q my-own-helper <<<"$o" && cmp -s "$PRE/.claude/agents/my-own-helper.md" "$a/.claude/agents/my-own-helper.md" || return 1
  o="$(render "$SUBJECT" "$a" --check)" && grep -q '^OK: agent definitions current' <<<"$o"
}
settings_world() {
  [ -z "${SW_OUT:-}" ] || return 0
  rolefile_world "$1" && SW_P="$(clone "$RW_P" sw)" || return 1
  jq '.aiDlcRoles.alpha.model = "gone" | del(.aiDlcRoles.bravo.model) | del(.aiDlcRoles.delta) | .aiDlcRoles.echo.model = "opus" | .aiDlcRoles.golf2 = .aiDlcRoles.golf' \
    "$SW_P/.claude/settings.json" > "$SW_P/s.new" && mv "$SW_P/s.new" "$SW_P/.claude/settings.json" || return 1
  cp "$SW_P/.claude/agents/golf.md" "$SW_P/.claude/agents/golf2.md" && rm -f "$SW_P/.claude/team-roles/sm.md" || return 1
  SW_OUT="$(render "$SUBJECT" "$SW_P" --check)"; SW_RC=$?
  SW_WR="$(render "$SUBJECT" "$SW_P")"   # exits 1: alpha's key does not resolve
  return 0
}
arm_declared_role_without_definition() {
  local r
  settings_world "$1" && [ "$SW_RC" = 1 ] || return 1
  for r in alpha bravo golf2; do
    only_on "$SW_OUT" "$L_NODEF" "$r" && only_on "$SW_WR" "$L_NODEF" "$r" && [ ! -e "$SW_P/.claude/agents/$r.md" ] || return 1
  done
  grep -qF 'alpha(model key gone does not resolve) bravo(no model)' <<<"$SW_OUT" && grep -qF 'unresolvable model key(s): alpha(gone)' <<<"$SW_OUT"
}
arm_removed_role_named_apart() {
  settings_world "$1" && only_on "$SW_OUT" "$L_GONE" delta && only_on "$SW_WR" "$L_GONE" delta && [ ! -e "$SW_P/.claude/agents/delta.md" ]
}
arm_settings_change_and_role_file_gone() {
  settings_world "$1" && only_on "$SW_OUT" "$L_DRI" echo && only_on "$SW_OUT" "$L_RF" sm
}
# The base-role sentence comes (pm) and goes (dev): the second region appears or vanishes because the ROLE FILE changed.
arm_base_sentence_moves_role_file_line_only() {
  local p t r o
  esc_world && p="$(clone "$ESC_P" escs)" || return 1
  t="$p/.claude/team-roles"
  for r in dev pm; do
    grep -vF "Read \`.claude/team-roles/$r.md\` unless your task prompt opens with" "$TEAM_ROLES/$r-escalated.md" > "$t/$r-escalated.md" || return 1
  done
  render "$SUBJECT" "$p" --role pm-escalated >/dev/null || return 1
  cp "$TEAM_ROLES/pm-escalated.md" "$t/pm-escalated.md" || return 1
  [ "$(esc_regions "$p/.claude/agents/dev-escalated.md" | grep -c .)" = 2 ] && [ "$(esc_regions "$p/.claude/agents/pm-escalated.md" | grep -c .)" = 1 ] || return 1
  o="$(render "$SUBJECT" "$p" --check)" && return 1
  for r in dev pm; do
    only_on "$o" "$L_RF" "$r-escalated" && grep -qF "$r-escalated(.claude/team-roles/$r-escalated.md)" <<<"$o" || return 1
  done
}

# THE CLI CELLS (cells.decl). The subject run as a PROGRAM once per distinct CLI outcome, each compared with the in-process
# call on the same input: stdout, stderr, exit and the definitions left on disk, separately, byte for byte. Both sides get
# a fresh copy of the same seed at the SAME path, because the report names the settings path and a write leaves files. A
# cell also asserts its own outcome (a positive conjunct, so two runs that both did nothing cannot read as equivalent).
eq_digest() { ( cd "$1/.claude/agents" 2>/dev/null && shasum -a 256 -- *.md 2>/dev/null ); return 0; }
eqv() { # eqv <cell-id> <seed project> [args...] -> 0 when the two agree; the program's side is in $WLD/eq/<id>/cl.*
  local id="$1" src="$2" d w
  shift 2
  d="$WLD/eq/$id"; w="$d/project"; mkdir -p "$d" || return 1
  rm -rf "$w"; cp -R "$src" "$w" || return 1
  fx_inproc "$SUBJECT"
  ( rad_main --root "$w" "$@" ) > "$d/ip.out" 2> "$d/ip.err"; echo "$?" > "$d/ip.rc"; eq_digest "$w" > "$d/ip.dig"
  rm -rf "$w"; cp -R "$src" "$w" || return 1
  FXCELL="$id" bash "$SUBJECT" --root "$w" "$@" > "$d/cl.out" 2> "$d/cl.err"; echo "$?" > "$d/cl.rc"; eq_digest "$w" > "$d/cl.dig"
  cmp -s "$d/ip.out" "$d/cl.out" && cmp -s "$d/ip.err" "$d/cl.err" && cmp -s "$d/ip.rc" "$d/cl.rc" && cmp -s "$d/ip.dig" "$d/cl.dig"
}
cl_rc() { cat "$WLD/eq/$1/cl.rc"; }
cl_has() { grep -q -- "$2" "$WLD/eq/$1/cl.out" "$WLD/eq/$1/cl.err"; }
arm_cli_write() {
  eqv cli-write "$PRE" || return 1
  [ "$(cl_rc cli-write)" = 0 ] && cl_has cli-write 'definition(s) written' && grep -q " $WITH_EFFORT.md\$" "$WLD/eq/cli-write/cl.dig"
}
arm_cli_check_current() {
  eqv cli-check-current "$1" --check || return 1
  [ "$(cl_rc cli-check-current)" = 0 ] && cl_has cli-check-current 'OK: agent definitions current'
}
arm_cli_check_drifted() {
  eqv cli-check-drifted "$PRE" --check || return 1
  [ "$(cl_rc cli-check-drifted)" = 1 ] && grep -q . "$WLD/eq/cli-check-drifted/cl.out" "$WLD/eq/cli-check-drifted/cl.err"
}
arm_cli_refuse() {
  local b="$WLD/eq/bad-src"
  mkdir -p "$b" && rm -rf "$b/project" && cp -R "$PRE" "$b/project" || return 1
  printf '{ "aiDlcRoles": \n' > "$b/project/.claude/settings.json"
  eqv cli-refuse "$b/project" || return 1
  [ "$(cl_rc cli-refuse)" = 2 ] && [ ! -s "$WLD/eq/cli-refuse/cl.out" ] && cl_has cli-refuse 'not parseable JSON; refusing to render from it'
}
arm_cli_not_applicable() {
  local n="$WLD/eq/na-src"
  mkdir -p "$n" && rm -rf "$n/project" && cp -R "$PRE" "$n/project" || return 1
  jq 'del(.aiDlcRoles)' "$n/project/.claude/settings.json" > "$n/s.new" || return 1
  mv "$n/s.new" "$n/project/.claude/settings.json" || return 1
  eqv cli-not-applicable "$n/project" || return 1
  [ "$(cl_rc cli-not-applicable)" = 3 ] && cl_has cli-not-applicable '^NOT APPLICABLE: '
}
# The four outcomes that are not a write are four distinct exit codes, so no two cells can read as one.
arm_cli_cells_discriminate() {
  local a b c d
  a="$(cl_rc cli-check-current)"; b="$(cl_rc cli-check-drifted)"; c="$(cl_rc cli-refuse)"; d="$(cl_rc cli-not-applicable)"
  [ "$a $b $c $d" = "0 1 2 3" ]
}

ARMS="renders_model_bearing_roles persona_with_model_is_defined marker_sits_below_the_frontmatter no_file_for_model_less_role effort_line_tracks_the_declaration
invalid_effort_omitted_and_reported omit_claude_md_tracks_the_declaration
disallowed_tools_renders disallowed_tools_empty_renders_nothing disallowed_tools_invalid_omitted_and_reported disallowed_tools_check_drift
check_joins_declaration_to_projection
foreign_definition_untouched stale_projection_is_caught_and_cleared check_never_writes
three_states_are_distinct idempotent body_carries_protected_read_line role_contract_embedded_and_named_on_drift
cli_write cli_check_current cli_check_drifted cli_refuse cli_not_applicable cli_cells_discriminate"
# THE FIXTURE SHIPS AHEAD OF ITS SUBJECT: a consumer can hold these arms before the renderer or the role files they need.
# There they print SKIP; in the distribution every half must be present.
TEAM_ROLES=""; for _c in "$ROOT/core/team-roles" "$ROOT/.claude/team-roles"; do [ -d "$_c" ] && { TEAM_ROLES="$_c"; break; }; done
CAUSE_WHY=""
grep -qxF 'contract_remainder() {' "$SUBJECT" || CAUSE_WHY="the renderer does not compare the lines outside the embedded contracts"
if [ -z "$CAUSE_WHY" ]; then
  ARMS="$ARMS check_names_both_causes check_deleted_pair_line_beside_role_file_change check_role_file_change_alone check_hand_edit_alone check_red_always_names_a_definition unmarked_file_named_apart declared_role_without_definition removed_role_named_apart settings_change_and_role_file_gone"
elif [ -d "$ROOT/core/team-roles" ]; then bad "one-cause-one-line arms -- $CAUSE_WHY (HARD in the distribution)"
else echo "  SKIP  one-cause-one-line arms -- $CAUSE_WHY; they checked NOTHING"; fi
ESC_WHY=""
grep -qxF 'base_role() {' "$SUBJECT" || ESC_WHY=" the renderer embeds no base contract;"
for _r in $ESC_ROLES; do
  [ -r "$TEAM_ROLES/$_r.md" ] && grep -qF "Read \`.claude/team-roles/$_r.md\` unless your task prompt opens with" "$TEAM_ROLES/$_r-escalated.md" 2>/dev/null \
    || ESC_WHY="$ESC_WHY $_r-escalated.md or its base does not carry the base-currency sentence;"
done
if [ -z "$ESC_WHY" ]; then
  [ -n "$CAUSE_WHY" ] || ARMS="$ARMS base_sentence_moves_role_file_line_only"
  ARMS="$ARMS base_embedded_second base_old_wording_unchanged base_needs_the_suffix base_drift_names_the_base own_drift_names_the_own base_missing_or_empty_embeds_nothing"
elif [ -d "$ROOT/core/team-roles" ]; then bad "base contract arms --$ESC_WHY (HARD in the distribution)"
else echo "  SKIP  base contract arms --$ESC_WHY they checked NOTHING"; fi

run_arms() { # <subject> [arms...] -> "<name>:<0|1>" per arm. ONE seed and ONE render per subject.
  local subj="$1" name rc SP ARMS="$ARMS"
  [ $# -lt 2 ] || ARMS="${*:2}"
  WLD="$(bash "$HERE/seed.sh")" || { for name in $ARMS; do printf '%s:1\n' "$name"; done; return; }
  SP="$WLD/project"
  PRE="$WLD/pre/project"                     # snapshot of the seed BEFORE any render
  mkdir -p "$WLD/pre" && cp -R "$SP" "$PRE" || { for name in $ARMS; do printf '%s:1\n' "$name"; done; return; }
  fx_inproc "$SUBJECT"
  ( rad_main --root "$SP" ) >"$WLD/render.out" 2>"$WLD/render.err"; SH_RC=$?
  SH_OUT="$(cat "$WLD/render.out")"; SH_ERR="$(cat "$WLD/render.err")"
  for name in $ARMS; do
    "arm_$name" "$SP" "$subj" >/dev/null 2>&1 && rc=0 || rc=1
    printf '%s:%s\n' "$name" "$rc"
  done
  drop "$SP"
}

LIVE="$(run_arms "$SUBJECT")"
while IFS=: read -r name rc; do
  [ -n "$name" ] || continue
  # This arm compares each embedded region byte for byte with its shipped role file, so its pass is the read of all six.
  [ "$name:$rc" != base_embedded_second:0 ] || for _r in $ESC_ROLES; do printf 'HERMETIC-CONSUMED core/team-roles/%s.md\nHERMETIC-CONSUMED core/team-roles/%s-escalated.md\n' "$_r" "$_r"; done
  case "$name" in
    renders_model_bearing_roles)         msg="every role with a resolvable model gets a definition naming that model KEY ($N_WITH_MODEL role(s))" ;;
    persona_with_model_is_defined)       msg="a party persona ($PERSONA_WITH_MODEL) that SETS a model gets a definition carrying its model key and effort, like any role" ;;
    marker_sits_below_the_frontmatter)   msg="the model:/effort: lines sit INSIDE the frontmatter fences and the generated marker sits below them (asserted as line numbers)" ;;
    no_file_for_model_less_role)         msg="a role with NO model gets NO definition, while one with a model does (the party-persona partition)" ;;
    effort_line_tracks_the_declaration)  msg="a declared effort is rendered and an undeclared one produces no effort line" ;;
    invalid_effort_omitted_and_reported) msg="an invalid effort level is OMITTED from the file and named on stderr" ;;
    omit_claude_md_tracks_the_declaration) msg="omitClaudeMd: true renders inside the fences, an absent key renders no line, a non-boolean value is omitted and named on stderr" ;;
    disallowed_tools_renders)            msg="a valid disallowedTools string renders verbatim inside the fences after the omitClaudeMd line; an absent key renders no line" ;;
    disallowed_tools_empty_renders_nothing) msg="an empty disallowedTools string renders no line and is not reported" ;;
    disallowed_tools_invalid_omitted_and_reported) msg="a boolean disallowedTools and a string off the name grammar are each omitted and named on stderr" ;;
    disallowed_tools_check_drift)        msg="--check is red when the disallowedTools declaration moves and when its rendered line is deleted, green after a re-render" ;;
    check_joins_declaration_to_projection) msg="--check joins the declaration to its projection: green fresh, red when the SETTINGS entry moves, red when the DEFINITION is hand-edited, red when its MARKER is hoisted above the fence with every key intact, green after a re-render" ;;
    foreign_definition_untouched)        msg="an unmarked consumer-written definition is neither reported nor deleted, in either mode" ;;
    stale_projection_is_caught_and_cleared) msg="a generated definition for a role that left aiDlcRoles is reported and removed" ;;
    check_never_writes)                  msg="--check over a DRIFTED tree writes nothing" ;;
    three_states_are_distinct)           msg="NOT APPLICABLE(3), drifted(1) and current(0) are three distinct exit codes" ;;
    body_carries_protected_read_line)    msg="the rendered body carries the line telling a teammate to read a protected path with native Read, never a context-mode tool" ;;
    role_contract_embedded_and_named_on_drift) msg="the installed role file is embedded byte-identical between the ROLE-CONTRACT markers below the role line, --check is green after the render, and a role-file edit is reported naming that role file"
                                         ;;
    base_embedded_second)                msg="each SHIPPED escalated role ($ESC_ROLES) renders its own contract first and its base file, byte for byte, in a second region; --check is green" ;;
    base_old_wording_unchanged)          msg="an escalated file with the superseded wording renders one region, byte-identical to a role without the suffix" ;;
    base_needs_the_suffix)               msg="a role without the -escalated suffix renders one region even when its file carries the sentence" ;;
    base_drift_names_the_base)           msg="a base role-file edit fails --check and the line names the base file, not the own file" ;;
    own_drift_names_the_own)             msg="an own role-file edit fails --check and the line names the own file, not the base file" ;;
    base_missing_or_empty_embeds_nothing) msg="a missing and an empty base file each embed no second region and are named on stderr; a present one is not" ;;
    check_names_both_causes)             msg="a changed role file AND a hand-edited frontmatter line are named on the role-file line and on the DRIFTED line" ;;
    check_deleted_pair_line_beside_role_file_change) msg="a changed role file AND a deleted contract line outside the markers are named on the role-file line and on the DRIFTED line" ;;
    check_role_file_change_alone)        msg="a role-file change alone is named on the role-file line only, and that line gives each cause it can have" ;;
    check_hand_edit_alone)               msg="a hand-edited model line, and a hand-edited contract line outside the markers, are each named on the DRIFTED line only" ;;
    check_red_always_names_a_definition) msg="a region for an unrelated role, a missing final newline and an extra one are each red AND named on the DRIFTED line" ;;
    unmarked_file_named_apart)           msg="an unmarked file at a pinned role's name is named on its own line only and in the write output; a just-rendered file and an unmarked file at a non-role name are not" ;;
    declared_role_without_definition)    msg="a generated file for a declared role with an unresolved model key, no model or a name off the grammar is named as still declared, with its reason, never as gone; a write removes it" ;;
    removed_role_named_apart)            msg="a generated file for a role removed from aiDlcRoles is named as gone only; a write removes it" ;;
    settings_change_and_role_file_gone)  msg="a changed model key reads DRIFTED only; a removed role file is named on the role-file line only" ;;
    base_sentence_moves_role_file_line_only) msg="an escalated role file that gains or loses the base-role sentence is named on the role-file line only" ;;
    idempotent)                          msg="four renders are byte-identical and leave no duplicate" ;;
    cli_write)                           msg="cli-write: the program writes the definitions exactly as the in-process call does (stdout, stderr, exit 0, files)" ;;
    cli_check_current)                   msg="cli-check-current: the program says OK over a current tree exactly as the in-process call does (exit 0)" ;;
    cli_check_drifted)                   msg="cli-check-drifted: the program reports a missing definition exactly as the in-process call does (exit 1, nothing written)" ;;
    cli_refuse)                          msg="cli-refuse: the program refuses unparseable settings exactly as the in-process call does (exit 2)" ;;
    cli_not_applicable)                  msg="cli-not-applicable: the program says NOT APPLICABLE exactly as the in-process call does (exit 3)" ;;
    cli_cells_discriminate)              msg="cli cells discriminate: current, drifted, refused and not-applicable are exits 0, 1, 2 and 3" ;;
    *)                                   msg="$name" ;;
  esac
  if [ "$rc" -eq 0 ]; then
    ok "$msg"
  else
    bad "$msg"
  fi
done <<EOF
$LIVE
EOF


# ---------------------------------------------------------------------------------------
# THE CONSUMER HOOK. `.claude/agents/` is gitignored and derived, so a fresh `git worktree add`
# or clone has none, and the hook's `--check` failed every pinned role on the first push from
# such a tree. The hook now RENDERS when the directory is ABSENT and stays check-only when it is
# PRESENT. These worlds drive the REAL consumer hook in a scratch consumer -- a git repo holding
# the renderer at `scripts/ai-dlc/` and the hook at `.githooks/pre-push`, with no tests/fixtures
# so the suite step is not reached.
#
# FOUR WORLDS, one token each, and each is the one a named wrong fix moves:
#   A  absent directory       -> exit 0, the definitions EXIST, and `--check` agrees afterwards
#   D  drifted definition     -> exit 1, the drifted file's digest UNCHANGED (kills "always render")
#      D also carries the consumer hook's tree-level checks: seven stub validators beside the renderer, each exiting 1,
#      driven with AI_DLC_PRESUITE_SKIP=1. So D's exit 1 has several causes, and the `agent definitions|FAIL|` row of
#      PS_WANT is what pins the drifted definition's own verdict. Five assertions after the battery read that one drive's saved output: the nine check
#      titles in order, each check's own output and verdict, its elapsed line (never the number), the skip switch
#      skipping nothing on a consumer, and the BLOCKED line.
#   C  current definitions    -> exit 0, the OK line PRESENT, digest unchanged, no write-mode line
#   U  unparseable settings   -> non-zero, and `.claude/agents` still does NOT exist (kills
#      "create the directory, then render": a renderer refusing leaves a dir the next push reads
#      as present, so the fresh-worktree case turns into a permanent check-only FAIL)
# ---------------------------------------------------------------------------------------
HOOK=""
if [ -f "$ROOT/core/git-hooks/pre-push" ]; then
  HOOK="$ROOT/core/git-hooks/pre-push"
elif [ "$SUBJECT" = "$ROOT/scripts/ai-dlc/render-agent-definitions.sh" ] && [ -f "$ROOT/.githooks/pre-push" ]; then
  # In the distribution `.githooks/pre-push` is the distribution's OWN runner, not the subject;
  # it is the consumer hook only in the installed layout.
  HOOK="$ROOT/.githooks/pre-push"
fi

# The scratch consumer (seed + git init + renderer) is built ONCE into HT and copied per world;
# only the hook differs per battery, and it is copied over the template's after the clone.
HT=""
hook_template() {
  local p
  p="$(fresh)" || return 1
  git -c init.defaultBranch=main init -q "$p" >/dev/null 2>&1 || return 1
  mkdir -p "$p/scripts/ai-dlc" "$p/.githooks" || return 1
  cp "$SUBJECT" "$p/scripts/ai-dlc/render-agent-definitions.sh" || return 1
  HT="$p"
}
hook_world() { # <hook> -> a scratch consumer project with the renderer and the hook installed
  local h="$1" w p
  [ -n "$HT" ] || hook_template || return 1
  w="$(mktemp -d)" || return 1
  mkdir -p "$w" && cp -R "$HT" "$w/project" || return 1
  p="$w/project"
  cp "$h" "$p/.githooks/pre-push" || return 1
  printf '%s\n' "$p"
}
. "$HERE/../lib/hook-drive.sh" || { echo "FIXTURE BROKEN: cannot source lib/hook-drive.sh" >&2; exit 2; }
# THE HOOK IS ASKED IN PROCESS (BL-878): hook_drive's own scrub, working directory, stdin and output, with its one
# `bash <hook>` answered by pph_main through inproc_run, which sources the world's own copy (the path hook_drive passes) in
# its own subshell and drops the `bash` function first, so the hook's own `bash` calls reach the real program.
# INPROC_LOADED names $HOOK, the declared subject every copy is made from, so the pass is counted there.
# A consumer can hold this fixture beside a hook that predates the wrap: there each world starts its copy as a process.
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
HOOK_INPROC=0
if [ -n "$HOOK" ]; then
  grep -qxF 'pph_main() {' "$HOOK"; _hd=$?
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$HOOK"; _hg=$?
  case "$_hd$_hg" in
    00) HOOK_INPROC=1 ;;
    11) echo "  note  ${HOOK#"$ROOT"/} predates the in-process wrap: each world starts it as a process" ;;
    01) bad "${HOOK#"$ROOT"/} defines \`pph_main() {\` but carries no column-0 source guard -- a respelled hook; sourcing it would run pph_main"; HOOK_INPROC=half ;;
    10) bad "${HOOK#"$ROOT"/} carries the column-0 source guard but no \`pph_main() {\` line -- a respelled hook this fixture cannot drive"; HOOK_INPROC=half ;;
    *) echo "FIXTURE ERROR: cannot read $HOOK (grep exit $_hd/$_hg), so the in-process wrap cannot be judged" >&2; exit 2 ;;
  esac
fi
# The hook starts the renderer, and a `nested` row covers that child only when its logged parent is the hook. hook_mark,
# called inside the pass's own subshell under a counted run, appends one `#inproc` row to the start log (id i<pid>.<cell>,
# unique because each cell is driven once; the previous FXCOUNT_PARENT; the hook's path) and exports that id as
# FXCOUNT_PARENT.
hook_mark() { # <cell>
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$1" "${FXCOUNT_PARENT:-}" "$HOOK" 2>/dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.$1"
}
# hook_drive_inproc runs inside `$( )`, where bash 3.2 undoes the redirections around the pass before the hook's EXIT trap
# runs, so the subshell's own stderr is the out file too.
hook_drive_inproc() { # <cell> <hook_drive arguments...>
  ( hook_mark "$1"; shift
    bash() { local _f="$1"; shift; INPROC_LOADED="$HOOK"; inproc_run "${_f%/*}/pre-push" pph_main "$@"; }
    exec 2>> "$2"; hook_drive "$@" )
}
drive_hook() { # <project> <cell> [NAME=value ...] -> the hook's combined output; exit = the hook's
  local p="$1" c="$2" o rc
  shift 2
  o="$(mktemp)" || return 125
  if [ "$HOOK_INPROC" = 1 ]; then rc="$(hook_drive_inproc "$c" "$p" "$o" "$@")"; else rc="$(hook_drive "$p" "$o" "$@")"; fi
  cat "$o"; rm -f "$o"
  return "$rc"
}
# THE TREE-LEVEL CHECKS WORLD D CARRIES: `<title prefix>|<verdict>|<the stub's own line>`, in the order the hook declares
# them. A stub prints its name and the flags it was given and exits 1, so a step that runs its validator but loses the exit
# status prints PASS and matches no row. The renderer in D is the real one over a drifted definition. D's exit 1 therefore
# has several causes: the `agent definitions|FAIL|` row is what pins that check's own verdict. The syntax check, queued
# after eight reds, still runs and is the one PASS. The hook-registration notice is no queued check.
PS_WANT="layer entries|FAIL|stub validate-layer-entries.sh
compact-window invariant|FAIL|stub validate-compact-window.sh
taught schema|FAIL|stub sync-taught-schema.sh --check
stray party-mode|FAIL|stub validate-provenance-block.sh --strays
rule-file audit|FAIL|stub audit-rule-files.sh --fail-on=local-deterministic
artifact paths|FAIL|stub validate-artifact-paths.sh
write-format steering|FAIL|stub validate-write-format-steering.sh --report
agent definitions|FAIL|
shell syntax|PASS|"
PS_TITLES="$(cut -d'|' -f1 <<<"$PS_WANT")"
ps_stubs() { # <project>: one stub per validator named in PS_WANT
  local t v l n
  while IFS='|' read -r t v l; do
    [ -n "$l" ] || continue
    n="${l#stub }"; n="${n%% *}"
    printf '#!/usr/bin/env bash\necho stub %s "$@"\nexit 1\n' "$n" > "$1/scripts/ai-dlc/$n" || return 1
  done <<<"$PS_WANT"
}
# ps_rows <out>: one `<title prefix>|<verdict>|<stub line>|<elapsed>` row per check section, in print order. The last
# field is 1 when the section carries a `step elapsed` line; its number is never read.
ps_rows() {
  awk -v titles="$(tr '\n' '|' <<<"$PS_TITLES")" '
    function flush() { if (t != "") print t "|" v "|" s "|" e }
    BEGIN { n = split(titles, T, "|") }
    /^── / { flush(); t = v = s = ""; e = 0; h = $0; sub(/^── /, "", h)
             for (i = 1; i <= n; i++) if (T[i] != "" && index(h, T[i]) == 1) t = T[i]; next }
    /^   (PASS|FAIL)$/ { v = v $1 }
    /^stub / { s = s $0 }
    /^   \.\.    step elapsed [0-9]+s$/ { e = 1 }
    END { flush() }' "$1"
}
agents_digest() { ( cd "$1/.claude/agents" 2>/dev/null && shasum -a 256 -- *.md 2>/dev/null ) }

hook_battery() { # <hook> [worlds...] -> "A:<> D:<> C:<> U:<>" (only the named worlds; default all four)
  local h="$1" p out rc t="" b a w
  local worlds="A D C U"
  [ $# -lt 2 ] || worlds="${*:2}"
  for w in $worlds; do
    p="$(hook_world "$h")" || { t="$t $w:broken"; continue; }
    case "$w" in
    A) # absent. The seed's foreign definition is removed so the directory can go with it.
      rm -f "$p/.claude/agents/my-own-helper.md"; rmdir "$p/.claude/agents"
      out="$(drive_hook "$p" "hook-$w")"; rc=$?
      if [ "$rc" -eq 0 ] && [ -f "$p/.claude/agents/$WITH_EFFORT.md" ] \
         && render "$SUBJECT" "$p" --check >/dev/null 2>&1 && grep -q 'definition(s) written' <<<"$out"; then
        t="$t A:rendered"
      elif [ "$rc" -eq 0 ]; then t="$t A:green-unrendered"
      else t="$t A:blocked"; fi ;;
    D) # drifted. Rendered, then hand-edited; the hook must refuse and leave the edit in place.
      render "$SUBJECT" "$p" >/dev/null
      printf 'effort: max\n' >> "$p/.claude/agents/$WITH_EFFORT.md"
      ps_stubs "$p" || { t="$t D:broken"; drop "$p"; continue; }
      b="$(agents_digest "$p")"
      out="$(drive_hook "$p" "hook-$w" AI_DLC_PRESUITE_SKIP=1)"; rc=$?
      printf '%s\n' "$out" > "$D_OUT"; printf '%s\n' "$rc" > "$D_RC"
      a="$(agents_digest "$p")"
      if [ "$rc" -eq 1 ] && [ -n "$b" ] && [ "$b" = "$a" ]; then t="$t D:refused-untouched"
      elif [ "$b" != "$a" ]; then t="$t D:overwritten"
      else t="$t D:rc$rc"; fi ;;
    C) # current. Presence-shaped: the check's own OK line must be THERE.
      render "$SUBJECT" "$p" >/dev/null
      b="$(agents_digest "$p")"
      out="$(drive_hook "$p" "hook-$w")"; rc=$?
      a="$(agents_digest "$p")"
      if [ "$rc" -eq 0 ] && grep -q 'OK: agent definitions current' <<<"$out" && [ "$b" = "$a" ] \
         && ! grep -q 'definition(s) written' <<<"$out"; then t="$t C:checked"
      elif grep -q 'definition(s) written' <<<"$out"; then t="$t C:rewritten"
      else t="$t C:rc$rc"; fi ;;
    U) # unparseable settings over an absent directory.
      rm -f "$p/.claude/agents/my-own-helper.md"; rmdir "$p/.claude/agents"
      printf '{ "aiDlcRoles": \n' > "$p/.claude/settings.json"
      out="$(drive_hook "$p" "hook-$w")"; rc=$?
      if [ "$rc" -ne 0 ] && [ ! -e "$p/.claude/agents" ]; then t="$t U:refused-nothing-written"
      elif [ -e "$p/.claude/agents" ]; then t="$t U:dir-created"
      else t="$t U:rc$rc"; fi ;;
    esac
    drop "$p"
  done
  printf '%s' "${t# }"
}
hook_cell() { # <battery vector> <world> -> that world's token
  local tok
  for tok in $1; do case "$tok" in "$2":*) printf '%s' "$tok"; return ;; esac; done
}
HOOK_EXPECTED="A:rendered D:refused-untouched C:checked U:refused-nothing-written"

if [ -z "$HOOK" ]; then
  echo "  SKIP  consumer pre-push hook not found (looked for core/git-hooks/pre-push, and .githooks/pre-push in the installed layout)"
  fx_dist_layout "$HERE" && fx_skip_exit "$HERE"
elif [ "$HOOK_INPROC" = half ]; then
  echo "HERMETIC-CONSUMED ${HOOK#"$ROOT"/}"
else
  echo "  hook:    ${HOOK#"$ROOT"/}"
  # THE HOOK RAN AT ALL, in a scratch consumer: an unmutated drive over a current world must
  # exit 0 and print the renderer's own OK line. A hook that died before this arm would
  # otherwise make every mutant below read as killed.
  echo "HERMETIC-CONSUMED ${HOOK#"$ROOT"/}"
  HP="$(hook_world "$HOOK")" || { echo "FIXTURE BROKEN: could not build a scratch consumer for the hook" >&2; exit 2; }
  render "$SUBJECT" "$HP" >/dev/null
  HOUT="$(drive_hook "$HP" hook-ran)"; HRC=$?
  drop "$HP"
  if [ "$HRC" -ne 0 ] || ! grep -q 'OK: agent definitions current' <<<"$HOUT"; then
    echo "FIXTURE BROKEN: the unmutated consumer hook did not pass a current scratch consumer (rc=$HRC) -- nothing below would be about the agent-definitions arm" >&2
    printf '%s\n' "$HOUT" | tail -20 >&2
    exit 2
  fi

  # World D's output and exit status outlive the battery's `$( )` and D's own world in these two files. They exist, empty,
  # before the battery: a D that never ran fails every assertion below.
  D_OUT="$(mktemp)" && D_RC="$(mktemp)" || { echo "FIXTURE BROKEN: mktemp failed" >&2; exit 2; }
  HGOT="$(hook_battery "$HOOK")"
  if [ "$HGOT" = "$HOOK_EXPECTED" ]; then
    ok "consumer pre-push: an ABSENT .claude/agents/ is rendered and the push passes; a DRIFTED definition is left byte-identical by a push that exits 1; a CURRENT tree is checked and not written; UNPARSEABLE settings block with no directory created"
  else
    bad "consumer pre-push battery: expected [$HOOK_EXPECTED], got [$HGOT]"
  fi

  # THE TREE-LEVEL CHECKS, read from world D's one drive.
  PS_ROWS="$(ps_rows "$D_OUT")"
  ps_got="$(cut -d'|' -f1 <<<"$PS_ROWS")"
  ps_n="$(grep -c . <<<"$PS_ROWS")" || ps_n=0
  ps_timed="$(grep -c '|1$' <<<"$PS_ROWS")" || ps_timed=0
  ps_skipped="$(grep -cF 'SKIPPED (AI_DLC_PRESUITE_SKIP=1)' "$D_OUT")" || ps_skipped=0
  ps_rc="$(cat "$D_RC")"
  if [ "$ps_got" = "$PS_TITLES" ]; then
    ok "consumer pre-push: the nine tree-level checks print in the hook's order, none missing and none twice"
  else
    bad "consumer pre-push: the tree-level check titles were [$(tr '\n' ',' <<<"$ps_got")], want [$(tr '\n' ',' <<<"$PS_TITLES")]"
  fi
  ps_miss=""
  while IFS= read -r ps_row; do
    case "
$PS_ROWS" in *"
$ps_row|"*) ;; *) ps_miss="$ps_miss [$ps_row]" ;; esac
  done <<<"$PS_WANT"
  if [ -z "$ps_miss" ]; then
    ok "consumer pre-push: each check ran and reports under its own title (seven validators with their flags and their own FAIL, agent definitions FAIL, and shell syntax PASS after those reds)"
  else
    bad "consumer pre-push: no section reads$ps_miss (title|verdict|the validator's own line); the sections were [$(tr '\n' ',' <<<"$PS_ROWS")]"
  fi
  if [ "$ps_n" = 9 ] && [ "$ps_timed" = 9 ]; then
    ok "consumer pre-push: every one of the nine checks prints its step elapsed line"
  else
    bad "consumer pre-push: $ps_timed of $ps_n check sections carry a step elapsed line (want 9 of 9)"
  fi
  if [ "$ps_rc" = 1 ] && [ "$ps_skipped" = 0 ] && [ "$ps_n" = 9 ]; then
    ok "consumer pre-push: AI_DLC_PRESUITE_SKIP=1 skips no check, and the push still exits 1"
  else
    bad "consumer pre-push under AI_DLC_PRESUITE_SKIP=1: exit [$ps_rc], $ps_skipped SKIPPED line(s), $ps_n check sections (want exit 1, 0 and 9)"
  fi
  if grep -q '^pre-push: BLOCKED' "$D_OUT"; then
    ok "consumer pre-push: a push with red checks ends in the BLOCKED line"
  else
    bad "consumer pre-push: no line starts 'pre-push: BLOCKED'; the output ends [$(tail -3 "$D_OUT" | tr '\n' ' ')]"
  fi
  rm -f "$D_OUT" "$D_RC"
fi

[ -z "${HT:-}" ] || drop "$HT"

echo "  $fails failed"
report_end agent-definition-render
