#!/bin/bash
#
# AI/DLC Post-Compaction Recovery Hook
#
# Runs as a SessionStart hook with source `compact`, which Claude Code fires on
# every compaction path -- full, partial, and reactive -- for both the `auto`
# and `manual` triggers. Its `additionalContext` is injected into the rebuilt
# conversation as a `hook_additional_context` message.
#
# THE 10,000-CHARACTER CLIFF (v0.35.3). Claude Code persists any hook
# `additionalContext` of >= 10,000 characters to a file and replaces it in
# context with a 2,000-character preview stub reading "Output too large". This
# is not configurable. v0.35.0 shipped a hook that inlined the whole snapshot --
# 31,881 characters against the live consumer -- so the snapshot was NEVER
# injected on any of the three observed compactions. Only the first 2,000
# characters (the directive) survived, and that by luck of ordering.
#
# So this hook does NOT inline the snapshot. It emits a small directive whose
# FIRST instruction is to `Read` the snapshot. That is the better design anyway:
# the snapshot is a verbatim-load file (`ai-dlc-protect.sh` exists to stop it
# being consolidated), and a `Read` tool call is the Rule 21 attention interrupt
# that defeats run-from-memory. The one lead that recovered fully from a v0.35.0
# compaction did exactly this on its own.
#
# The block is assembled, measured, and trimmed to stay under the cliff. It
# records its own emitted size so `ai-dlc-postcompact.sh` can report whether the
# context actually landed instead of assuming it did.
#
# AN UPDATE SESSION IS NOT A PIPELINE SESSION, AND THIS HOOK USED TO ASK NEITHER WAY. It fired
# for any session in the tree that compacted, so a consumer-pull session (`/ai-dlc-update`) was
# handed the lead's recovery mandate and gated on it by ai-dlc-recover-gate.sh. Measured on the
# reference consumer's 179 transcripts: of 78 whose last ai-dlc marker is the updater, 2 were
# denied "your FIRST tool call must be `Read _bmad-output/pipeline-snapshot.md`" -- one after
# real auto-compactions, one with NO compact_boundary at all, denied 11 seconds after the
# command, because another session's compaction had left the marker on disk. So when the
# session's own transcript says its last marker is the updater, this hook exits before it writes
# or emits anything. The question is the I126 scan, one line shared with the hooks that already
# ask it (scripts/validate-enforcement-map.sh binds the copies). It fails TOWARD recovery: no
# transcript, an unreadable one, or no marker leaves today's behaviour untouched.
#
# A step file with a `## Resume` table narrows the second mandate to two line ranges when the snapshot's
# `- sub_step` matches (see THE STEP FILE'S RESUME RANGES below); the marker then carries `step_ranges` and
# `step_ranges_id` for the gate, and every other state keeps the whole-file mandate.
#
# The marker also records `session_id`, so the gate can tell a recovery owed to ITS session from
# one another session left behind.
#
# INSTALL
#   .claude/settings.json:
#     "SessionStart": [{ "matcher": "compact",
#       "hooks": [{ "type": "command",
#                   "command": "$CLAUDE_PROJECT_DIR/.claude/hooks/ai-dlc-recover.sh" }] }]

hrec_main() {
set -u

PROJECT_DIR="${CLAUDE_PROJECT_DIR:-.}"
STATE_DIR="${PROJECT_DIR}/_bmad-output"
SNAPSHOT="${STATE_DIR}/pipeline-snapshot.md"
SIDECAR="${STATE_DIR}/pipeline-snapshot.precompact.md"
MARKER="${STATE_DIR}/.recover-fired"

# Claude Code's hard limit. At or above this, additionalContext is persisted to
# disk and stubbed, and the limit applies to the string the hook EMITS -- the
# provenance-wrapped block, not the directive inside it. Every budget below is
# therefore reckoned on the wrapped length; the directive is worthless if the
# harness replaces it with a file path.
CONTEXT_LIMIT="${AI_DLC_HOOK_CONTEXT_LIMIT:-10000}"
POSITION_MAX_BYTES="${AI_DLC_RECOVER_POSITION_MAX_BYTES:-1200}"

INPUT="$(cat 2>/dev/null || true)"

[ -f "$SNAPSHOT" ] || exit 0
command -v jq >/dev/null 2>&1 || exit 0

# Defensive: the settings matcher should already scope us to `compact`, but a
# mis-merged settings.json could route startup/resume/clear here, and injecting
# a recovery directive into a fresh session would be actively harmful.
SOURCE="$(printf '%s' "$INPUT" | jq -r '.source // empty' 2>/dev/null)"
[ "$SOURCE" = "compact" ] || exit 0

# The session this compaction belongs to, and its transcript. Both come from the one input the
# harness handed this hook; an absent field leaves the variable empty and the checks below inert.
REC_SID=""; REC_TP=""
REC_P="$(printf '%s' "$INPUT" | jq -r '@sh "REC_SID=\((.session_id // "") | tostring) REC_TP=\((.transcript_path // "") | tostring)"' 2>/dev/null)" && eval "$REC_P"

# THE UPDATER STANDS DOWN (header: AN UPDATE SESSION IS NOT A PIPELINE SESSION). Nothing is
# written and nothing is emitted, so the sensor state below is not touched either: it describes
# the lead's window, not this session's.
if [ -n "$REC_TP" ] && [ -r "$REC_TP" ]; then
  TRANSCRIPT="$REC_TP"
  # >>> I126 SESSION-MARKER SCAN: the next line, byte-identical in every bound hook >>>
  LAST_SKILL=$(grep -av '^{"type":"api-request-blob"' "$TRANSCRIPT" 2>/dev/null | grep -aoE '"role":"user","content":"<command-message>ai-dlc(-update)?</command-message>\\n<command-name>/ai-dlc(-update)?</command-name>|"name":"Skill","input":\{"skill":"ai-dlc(-update)?"')
  case "$LAST_SKILL" in
    *'/ai-dlc-update</command-name>'|*'"skill":"ai-dlc-update"') exit 0 ;;
  esac
fi

# Compaction reset the context-window token count, so the context sensor's fire
# state now describes a window that no longer exists. The sensor self-heals on
# the next turn (it resets when the reading drops), but clearing it here means
# the very first post-compact turn starts from a clean slate. Nothing else of the
# sensor's is on disk: its ceiling is declared per model family in settings and
# re-derived on every fire, never cached.
rm -f "${STATE_DIR}/.context-sensor-state" 2>/dev/null || true

# Snapshots in the wild spell this two ways: the schema's `current_step_file:`
# and a prose `- **Current step file:** \`x.md\``. Match `ai-dlc-continue.sh`'s
# pattern rather than the schema alone.
#
# AND THE FIELD IS SINGLE-VALUED, WHICH THIS READER USED TO DECIDE BY TAKING WHICHEVER MATCH
# CAME FIRST. `grep -m1` over the whole file is an answer whatever the snapshot says: on a
# Pipeline Position carrying a stale bullet above a live one it mandates the stale file, and
# the excerpt built at the bottom of this hook is section-scoped and prints BOTH -- so one
# block tells the lead to Read one step file while displaying another. First-match-wins is not
# a reading of an ambiguous field, it is a coin toss the lead cannot see. Where the section
# names two different step files this hook now REFUSES: no mandate, `step_file_resolved=0`,
# and a disclosure that says how many it found, because "names two" and "names none" are
# different states and the block below used to describe only the second.
#
# THE COUNT GRAMMAR IS THREE CLAUSES AND IT IS BYTE-IDENTICAL IN THREE FILES --
# core/hooks/ai-dlc-recover.sh, core/hooks/ai-dlc-continue.sh and
# core/scripts/validate-mandatory-rules.sh. Invariant I113 in scripts/validate-enforcement-map.sh
# binds the three copies and refuses a fourth. It is copies rather than a sourced helper for
# I33's reason: install.sh lands core/hooks/ at .claude/hooks/ and core/scripts/ at
# scripts/ai-dlc/, walking between them is a build failure, and a hook that sources a missing
# helper fails OPEN.
#
# THE KEY ALTERNATION IS NOT NARROWED, and that is the clause with a measurement behind it. A
# strict `current_step_file:`-only key was scored against all 2218 revisions of the reference
# consumer's `_bmad-output/pipeline-snapshot.md`: it un-resolves 94 revisions this hook resolves
# today, because the consumer's dominant spellings are `- **Current step file:**` and the
# backticked `- **\`current_step_file\`:**`. So the alternation below is the one this hook has
# always carried, and the count is layered OVER it rather than replacing it.
#
# WHAT EACH CLAUSE EXCLUDES, measured on the same corpus:
#   - the SECTION scope keeps Recent Activity and Open Items out of the count; 46 revisions
#     carry no key inside the section at all and fall through to the unchanged reader below.
#   - the BULLET-KEY position (a dash bullet whose key precedes the first colon) excludes the
#     prose line that quotes the key name mid-sentence -- 1 revision, `c2ddf755`, where the
#     second "match" is a paragraph about the block below it and not a position at all.
#   - the LABEL exclusion is a DECLARED list. A superseded position is recorded under a
#     labelled key and is not a second live value. `(LIVE)` is an inverse label and stays one.
AI_DLC_POS_SECTION_AWK='/^## Pipeline Position/{f=1;next} /^## /{f=0} f'
AI_DLC_POS_BULLET_RE='^[[:space:]]*-[^:]*(current_step_file|current[ _]step|current[ _]phase)[^:]*:'
AI_DLC_POS_LABEL_RE='^[^:]*(prior|superseded|retained history)'
AI_DLC_POS_BASE_SED='s/[`*,.;:)]*$//; s|^.*/||'

# The live position bullets, one per line. `grep -c` prints its zero AND exits 1, so the count
# is taken only on non-empty input and defaulted on failure.
POSITION_BULLETS="$(awk "$AI_DLC_POS_SECTION_AWK" "$SNAPSHOT" 2>/dev/null \
  | grep -iE "$AI_DLC_POS_BULLET_RE" 2>/dev/null \
  | grep -ivE "$AI_DLC_POS_LABEL_RE" 2>/dev/null)"
POSITION_COUNT=0
if [ -n "$POSITION_BULLETS" ]; then
  POSITION_COUNT="$(printf '%s\n' "$POSITION_BULLETS" | grep -c .)" || POSITION_COUNT=0
fi

# The value a position bullet names, and its basename. The strip sequence is the one this hook
# has always published; `pos_base` is Check 8's own reduction, and it is what makes AGREEMENT
# distinguishable from a duplicate -- two bullets naming one file are the common stale-plus-live
# state and refusing on them would un-gate a recovery for nothing.
pos_value() { # pos_value <line> -> the step file that line names
  printf '%s\n' "$1" | sed -E 's/^[^:]*://; s/^[-*[:space:]]+//; s/[[:space:]]*$//' \
    | sed -E 's/^`([^`]+)`.*/\1/; s/^([^[:space:]]+)[[:space:]]+—.*/\1/' \
    | sed -E 's/^[`*]+//; s/[`*]+$//'
}
pos_base() { # pos_base <value> -> its basename, trailing markdown punctuation removed
  printf '%s\n' "$1" | awk '{print $1}' | sed "$AI_DLC_POS_BASE_SED"
}

POSITION_AMBIGUOUS=0
POSITION_NAMES=""
if [ "$POSITION_COUNT" -ge 2 ]; then
  _pos_bases=""
  _pos_distinct=0
  while IFS= read -r _pos_line; do
    [ -n "$_pos_line" ] || continue
    _pos_b="$(pos_base "$(pos_value "$_pos_line")")"
    [ -n "$_pos_b" ] || continue
    case " $_pos_bases " in
      *" $_pos_b "*) ;;
      *) _pos_bases="$_pos_bases $_pos_b"; _pos_distinct=$((_pos_distinct + 1)) ;;
    esac
  done <<EOF
$POSITION_BULLETS
EOF
  if [ "$_pos_distinct" -ge 2 ]; then
    POSITION_AMBIGUOUS="$_pos_distinct"
    # What the block prints is bounded, whatever the snapshot holds: at most three names of 40 characters.
    _pos_n=0
    read -ra _pos_a <<<"$_pos_bases"
    for _pos_b in "${_pos_a[@]}"; do
      _pos_n=$((_pos_n + 1)); [ "$_pos_n" -le 3 ] || break
      POSITION_NAMES="${POSITION_NAMES:+$POSITION_NAMES }${_pos_b:0:40}"
    done
    [ "$_pos_distinct" -le 3 ] || POSITION_NAMES="$POSITION_NAMES and $((_pos_distinct - 3)) more"
  fi
fi

if [ "$POSITION_AMBIGUOUS" -ge 2 ]; then
  # REFUSED. Resolving empty is what routes every branch below to the disclosure path, and what
  # keeps `ai-dlc-recover-gate.sh` stood down: a gate armed on one of two candidate files would
  # deny the lead's way to the other.
  #
  # THIS ASSIGNMENT IS DELIBERATELY NOT SPELLED THE WAY THE UNRESOLVABLE-FALLBACK ONE BELOW IS.
  # postcompact-rulebook-recovery builds its old-fallback mutant by rewriting the line
  # `  STEP_FILE=""` and then asserts the rewrite was TOTAL by COUNTING that substring, so a
  # second assignment spelled identically leaves the mutant reporting three layers where it has
  # two and the fixture says FIXTURE STALE. Measured -- the same class the `_hcand` loop comment
  # further down records, and for the same reason: the assertion is a substring count.
  STEP_FILE=''
elif [ "$POSITION_COUNT" -ge 1 ]; then
  STEP_FILE="$(pos_value "$(printf '%s\n' "$POSITION_BULLETS" | sed -n '1p')")"
else
  # NOTHING THE COUNT CAN SPELL, so the reader is the one that shipped -- unchanged, whole-file,
  # first match. This is the arm the 47 revisions above take, and narrowing it is the regression
  # the strict-key draft would have shipped.
  STEP_FILE="$(grep -m1 -iE '(current_step_file|current[ _]step|current[ _]phase)' "$SNAPSHOT" 2>/dev/null \
    | sed -E 's/^[^:]*://; s/^[-*[:space:]]+//; s/[[:space:]]*$//')"
  STEP_FILE="$(printf '%s' "$STEP_FILE" | sed -E 's/^`([^`]+)`.*/\1/; s/^([^[:space:]]+)[[:space:]]+—.*/\1/' | sed -E 's/^[`*]+//; s/[`*]+$//')"
fi
# A MANDATE MUST NAME SOMETHING THE LEAD CAN ACTUALLY READ, and this branch did not.
# When the grep found nothing, STEP_FILE became the prose string below and the second mandate
# rendered as: Your SECOND tool call MUST be `Read (named in Pipeline Position -- read the
# snapshot)` in full. That is not an instruction, it is an unexecutable one -- and a lead that
# cannot comply learns that the MUSTs in this block are negotiable, which is the standing this
# whole section depends on. Filed alongside
# PC-S303-POSTCOMPACT-RECOVERY-MANDATE-HAS-NO-STATED-EXCEPTION, though nobody filed this half.
#
# The flag is also what `ai-dlc-recover-gate.sh` reads to decide whether it may arm: a gate that
# enforced a mandate naming no path would deny every call the lead could make.
#
# AND WHAT THE SNAPSHOT CARRIES IS A BARE BASENAME BY CONTRACT, which is the half that made the
# gate inert on the layout it was written for. `route.md:46-47` resolves `current_step_file` as
# `{project-root}/.claude/skills/ai-dlc/steps/{current_step_file}`, so a reference consumer
# records `discovery.md`, not a path. Recorded raw it made the mandate name a file that does not
# exist at the project root, and made the gate resolve `${PROJECT_DIR}/discovery.md`, find
# nothing, and take its stand-down branch -- deleting its own marker on the FIRST post-compact
# tool call, whatever that call was. Measured end to end: a non-mandated first `Edit` was ALLOWED
# and the marker was gone, against a control differing only in the spelling of this one value,
# which DENIED. Resolve it here, against the two candidate roots the validators already probe.
STEP_FILE_RESOLVED=1
if [ -z "$STEP_FILE" ]; then
  STEP_FILE=""
  STEP_FILE_RESOLVED=0
else
  case "$STEP_FILE" in
    */*) : ;;  # already carries a directory; trust the spelling and let the test below rule
    *)
      for _cand in ".claude/skills/ai-dlc/steps" "core/skills/ai-dlc/steps"; do
        if [ -r "${PROJECT_DIR}/${_cand}/${STEP_FILE}" ]; then
          STEP_FILE="${_cand}/${STEP_FILE}"
          break
        fi
      done
      ;;
  esac
  # THE FLAG NOW MEANS "THE LEAD CAN READ THIS", not "a grep matched something". An unreadable
  # path is the case the gate disarms on anyway, so deciding it here changes no enforcement --
  # what it changes is that the block below stops claiming an arming that never happened, and
  # routes the lead to the disclosure line instead.
  case "$STEP_FILE" in
    /*) _step_abs="$STEP_FILE" ;;
    *)  _step_abs="${PROJECT_DIR}/${STEP_FILE}" ;;
  esac
  [ -r "$_step_abs" ] || STEP_FILE_RESOLVED=0
fi

# A HANDOFF IS THE ONE SEAM WHERE `current_step_file` IS WRONG BY CONSTRUCTION. It records the
# step in progress when the handoff was REQUESTED, and steps/handoff.md finalizes the snapshot at
# its own step 3 -- so between the request and that step the field names the step the handoff is
# interrupting. Every check downstream passes: the named file exists, is readable, and genuinely
# was the step in progress, so the gate arms and the mandate reads as correct while sending the
# recovering lead into the wrong procedure. Measured on the reference consumer: the session
# recovered into implementation.md, answered gate questions correctly, and never executed
# handoff step 3 (commit + push) or step 4 (resume line), leaving the branch 11 commits ahead of
# origin with no resume line emitted. A third-party manual cross-check found it; nothing
# mechanical did.
#
# THE PREDICATE IS SHARED WITH ai-dlc-continue.sh's Check 0 and is not spelled here -- see
# ai-dlc-handoff-pending.sh for the three keys, why key 3 is bounded to the session, and the
# measurement that rejected "the most recent log row". Fail-open: an unreadable library leaves
# the snapshot's own resolution standing.
_AI_DLC_HP="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-handoff-pending.sh"
if [ -r "$_AI_DLC_HP" ]; then
  . "$_AI_DLC_HP"
  _hp_schema=""
  for _prs in "${AI_DLC_PAUSE_ROUTING_SCHEMA:-}" \
              "$(dirname "${BASH_SOURCE[0]}")/../schemas/pause-routing.json" \
              "${PROJECT_DIR}/.claude/schemas/pause-routing.json" \
              "${PROJECT_DIR}/core/schemas/pause-routing.json"; do
    [ -n "$_prs" ] && [ -f "$_prs" ] && { _hp_schema="$_prs"; break; }
  done
  _hp_sess="$(printf '%s' "$INPUT" | jq -r '.session_id // empty' 2>/dev/null)"
  if ai_dlc_handoff_pending "$STATE_DIR" "$_hp_sess" "$_hp_schema"; then
    # THE OVERRIDE ONLY FIRES WHERE IT CAN NAME A READABLE FILE, which is the same rule the
    # block above enforces for `current_step_file`: replacing a working mandate with one naming
    # a file the lead cannot open teaches it that these MUSTs are negotiable.
    # THIS LOOP VARIABLE IS DELIBERATELY NOT THE ONE THE CANDIDATE-ROOT LOOP ABOVE USES.
    # postcompact-rulebook-recovery builds a pre-fix mutant by cutting that loop out and then
    # asserts the cut was TOTAL by counting that identifier, so a second loop sharing its name
    # leaves residual occurrences the mutant cannot reach and the fixture reports FIXTURE STALE.
    # Measured twice on two drafts -- and a third time when this very comment NAMED the
    # identifier, because the assertion is a substring count and prose counts as an occurrence.
    for _hcand in ".claude/skills/ai-dlc/steps" "core/skills/ai-dlc/steps"; do
      if [ -r "${PROJECT_DIR}/${_hcand}/handoff.md" ]; then
        STEP_FILE="${_hcand}/handoff.md"
        STEP_FILE_RESOLVED=1
        break
      fi
    done
  fi
fi

# THE STEP FILE'S RESUME RANGES. A step file with an unfenced `## Resume` table lets the snapshot's
# `- sub_step: <step-file>.md#<value>` name the one section a compacted lead needs, so the mandate
# names two ranges instead of the whole file. step-resume-ranges.sh owns what the two ranges are; it is
# EXECUTED, never sourced (I33), at the two paths the checkpoint script is looked for below, and it is
# handed the sub_step value because this hook is the one that reads the snapshot. Used only when exactly
# ONE sub_step line sits inside Pipeline Position. A script that is absent, refuses (the value names
# another file) or prints no range leaves the whole-file mandate. The gate reads the result from the
# marker (`step_ranges`, `step_ranges_id`) and never reads the snapshot (I113).
STEP_RANGES=""; STEP_RANGES_ID=""; _rg_v=""
if [ "$STEP_FILE_RESOLVED" -eq 1 ] && [ "$POSITION_COUNT" -ge 1 ] && [ "$POSITION_AMBIGUOUS" -lt 2 ]; then
  _rg_ss="$(awk "$AI_DLC_POS_SECTION_AWK" "$SNAPSHOT" 2>/dev/null \
    | grep -E '^[[:space:]]*- sub_step: [A-Za-z0-9._-]+\.md#[A-Za-z0-9._-]+[[:space:]]*$' 2>/dev/null)"
  if [ -n "$_rg_ss" ] && [ "$(printf '%s\n' "$_rg_ss" | grep -c .)" = 1 ]; then
    _rg_val="$(printf '%s\n' "$_rg_ss" | sed -E 's/^[[:space:]]*- sub_step: //; s/[[:space:]]*$//')"
    case "$STEP_FILE" in /*) _rg_abs="$STEP_FILE" ;; *) _rg_abs="${PROJECT_DIR}/${STEP_FILE}" ;; esac
    _rg_out=""
    for _rg_sh in "${PROJECT_DIR}/scripts/ai-dlc/step-resume-ranges.sh" "${PROJECT_DIR}/core/scripts/step-resume-ranges.sh"; do
      if [ -r "$_rg_sh" ]; then
        _rg_out="$(bash "$_rg_sh" "$_rg_val" "$_rg_abs" 2>/dev/null)" || _rg_out=""
        break
      fi
    done
    if [ -n "$_rg_out" ]; then
      _rg_sz="$(wc -c < "$_rg_abs" 2>/dev/null)" || _rg_sz=""; _rg_sz="${_rg_sz//[[:space:]]/}"
      _rg_mt="$(stat -c %Y "$_rg_abs" 2>/dev/null || stat -f %m "$_rg_abs" 2>/dev/null)" || _rg_mt=""
      if [ -n "$_rg_sz" ] && [ -n "$_rg_mt" ]; then
        STEP_RANGES="$_rg_out"; STEP_RANGES_ID="${_rg_sz}-${_rg_mt}"; _rg_v="${_rg_val#*#}"
      fi
    fi
  fi
fi

# THE SECOND MANDATE IS BUILT, NOT INTERPOLATED, because its two branches are different
# instructions rather than one sentence with a hole in it. When the step file resolved, the
# lead is told which file to Read. When it did not, it is told to resolve it FROM the snapshot
# it has just been made to Read -- an action it can actually take -- and the ordinal moves to
# that resolution. The old text put a prose apology where a path belonged and called it a MUST.
_MANDATE_WHY="Compaction cleared
the harness's record of every file previously read, so nothing you read before
this point is still loaded. Rule 21 makes this Read the FIRST call after any
READ AND FOLLOW and it is not optional here either -- measured across 265 real
compactions, the snapshot Read above lands 66% of the time and this one only 41%.
Do NOT re-Read completed step
files or already-produced planning artifacts; Rule 23(a) still applies."

#
# AND "NAMES TWO" IS NOT "NAMES NONE". Both resolve to no mandate, and the text below used to
# describe only the second -- so a lead recovering from an ambiguous snapshot was told the
# snapshot named no step file, which is false, and would have reported that state to an
# operator. The ambiguous branch names the count and the candidates and tells the lead to
# decide and record the decision, because it is the one party that can.
if [ "$STEP_FILE_RESOLVED" -eq 1 ] && [ -n "$STEP_RANGES" ]; then
  _rg_b1="${STEP_RANGES%% *}"; _rg_b1="${_rg_b1#*-}"; _rg_r2="${STEP_RANGES#* }"
  SECOND_MANDATE="**Your SECOND tool call MUST be \`Read ${STEP_FILE} offset=1 limit=${_rg_b1}\`, then lines ${_rg_r2} (section \`${_rg_v}\`), native Read in chunks of at most 16 KB, never \`ctx_*\`.** ${_MANDATE_WHY}"
elif [ "$STEP_FILE_RESOLVED" -eq 1 ]; then
  SECOND_MANDATE="**Your SECOND tool call MUST be \`Read ${STEP_FILE}\` in full, with native Read in consecutive \`offset\`/\`limit\` chunks of at most 16 KB, never \`ctx_*\`.** ${_MANDATE_WHY}"
elif [ "$POSITION_AMBIGUOUS" -ge 2 ]; then
  # The three ambiguity texts (this mandate, the assurance and the note below) each say their part once: with a
  # gate in flight they share the block with the resume section, and nothing in them can be dropped.
  SECOND_MANDATE="**This snapshot's Pipeline Position names ${POSITION_AMBIGUOUS} DIFFERENT step
files -- ${POSITION_NAMES} -- so this hook refuses to pick one.** Read that section, decide which
file the pipeline is at, say WHICH and WHY in your verification turn, and your
SECOND tool call MUST be \`Read <that path>\` in full, with native Read in
consecutive \`offset\`/\`limit\` chunks of at most 16 KB, never \`ctx_*\`. Then repair the snapshot to
ONE live position bullet; a superseded one goes under a labelled key (\`(prior)\`,
\`superseded\`, \`retained history\`). ${_MANDATE_WHY}"
else
  SECOND_MANDATE="**This snapshot does not name a current step file in a form this hook could
resolve, so the second mandate names an action instead of a path.** Take the step
file's path from the Pipeline Position section of the snapshot you have just been
told to Read, and your SECOND tool call MUST be \`Read <that path>\` in full, native Read in \`offset\`/\`limit\` chunks of <=16 KB, never \`ctx_*\`. If
the snapshot names none, say so in your verification turn rather than proceeding
as though it did. ${_MANDATE_WHY}"
fi

# THE ASSURANCE IS A CLAIM ABOUT THE GATE, so it may only be made where the gate can arm. Emitted
# unconditionally it told the lead "a skip is denied rather than noticed afterwards" in precisely
# the sessions where nothing was watching. That is worse than saying nothing: the honest-
# disclosure paragraph further down is the only thing binding those sessions, and a lead that
# believes it is being gated mechanically has no reason to reach it.
if [ "$STEP_FILE_RESOLVED" -eq 1 ] && [ -n "$STEP_RANGES" ]; then
  GATE_ASSURANCE="\`ai-dlc-recover-gate.sh\` refuses any other first tool call, so a skip is denied
rather than noticed afterwards. Both files were confirmed readable before it
armed, and only those two ranges of the step file are owed: complying is always
available to you, which is why there is nothing to weigh."
elif [ "$STEP_FILE_RESOLVED" -eq 1 ]; then
  GATE_ASSURANCE="\`ai-dlc-recover-gate.sh\` refuses any other first tool call, so a skip is denied
rather than noticed afterwards. Both files were confirmed readable before it
armed, and a bounded Read -- \`limit\` or a late \`offset\` -- is refused the same
way a wrong file is: complying is always available to you, which is why there is
nothing to weigh."
elif [ "$POSITION_AMBIGUOUS" -ge 2 ]; then
  GATE_ASSURANCE="\`ai-dlc-recover-gate.sh\` CANNOT ARM for this recovery: a gate armed on one of
the ${POSITION_AMBIGUOUS} step files would refuse your way to the other. Your honesty alone carries
these two calls."
else
  GATE_ASSURANCE="\`ai-dlc-recover-gate.sh\` CANNOT ARM for this recovery, for the reason in the
disclosure paragraph below. Nothing mechanical is watching these two calls, so
they are carried by your honesty alone -- which makes them stricter here, not
weaker."
fi

# THE DISCLOSURE PARAGRAPH NAMES THE STATE, and the state has two shapes. Without this the
# block says the gate stands down "when the snapshot names no resolvable step file" in a
# recovery where the snapshot named two -- the lead reads that sentence, believes the field is
# empty, and reports the wrong state in the verification turn the block asks it for.
AMBIGUOUS_NOTE=""
if [ "$POSITION_AMBIGUOUS" -ge 2 ]; then
  AMBIGUOUS_NOTE="This snapshot names ${POSITION_AMBIGUOUS} live ones, a snapshot defect and not an
absent field: do not report it as \"the snapshot names no step file\"."
fi

# A small, bounded excerpt so the lead can orient before its Read returns. This
# is a convenience, never the source of truth; the Read is.
POSITION="$(awk '/^## Pipeline Position/{f=1;next} /^## /{f=0} f' "$SNAPSHOT" 2>/dev/null \
  | head -c "$POSITION_MAX_BYTES" | sed -E 's/[[:space:]]+$//')"

# DROPPABLE, like the excerpt: the sidecar repeats what the records on disk hold (its round state is
# what `look.sh round` prints), so it saves look-ups and is never the payload. The budget section
# below drops it first when the wrapped block would otherwise reach the cliff.
SIDECAR_NOTE=""
[ -f "$SIDECAR" ] && SIDECAR_NOTE="Mechanical state captured immediately before this compaction (git state,
sprint status, gate log, round state, open-escalation list) is at
\`${SIDECAR#"$PROJECT_DIR"/}\`. Read it before any round look-up."

# A gate in flight leaves a per-check ledger under .gate-checkpoint/; its newest file names
# the live nonce. Resolved HERE so the injected block can say which nonce to resume rather
# than telling the lead to go and look -- a lead that has to look reconstructs instead.
# The checkpoint script is a sibling in scripts/ai-dlc/ on a consumer and core/scripts/
# here; both are named, neither is derived from the other (I33).
GATE_NONCE=""; GATE_CKP=""
for _ckp in "${PROJECT_DIR}/scripts/ai-dlc/gate-checkpoint.sh" "${PROJECT_DIR}/core/scripts/gate-checkpoint.sh"; do
  if [ -x "$_ckp" ]; then
    GATE_NONCE="$(CLAUDE_PROJECT_DIR="$PROJECT_DIR" bash "$_ckp" current 2>/dev/null || true)"
    GATE_CKP="$_ckp"
    break
  fi
done
#
# A MARKER THE LEAD LEFT BEHIND IS CLOSED, NOT RESUMED. `gate-validation.md` orders the close after
# Check 15 and nothing else enforces it, so a lead that moves to the next step without it leaves
# `.gate-checkpoint/OPEN` standing, and the resume block below would send a compacted lead back into
# a finished gate. Read from THIS session's transcript, in order, with this hook's own command grammar:
# a command is split at `||`, `&&`, `|`, `;`, `&` and newlines, leading `bash`, `sh`, `env` and `VAR=x`
# words are dropped, the script's basename is taken in command position, and the verb is an exact word.
# A gate opens on `gate-checkpoint.sh … open`, `gate-transition.sh <story> 3` or `gate-run.sh arms`,
# and closes on `gate-checkpoint.sh … close` or `gate-run.sh close`. For `gate-run.sh` the verb is its
# first argument and nothing else, so `gate-run.sh --help arms` is neither. While one is open, a Read with no offset and no limit of a step file
# that is not `gate-validation`, not a `_` procedure file and not the step entered before the open
# LEAVES it. Any later `gate-checkpoint.sh` verb (`record`, `done`, `list`) or Read of
# `gate-validation` RETURNS to it: on the reference consumer a lead recorded checks after reading the
# next step whole, and the gate was live. The step entered is the last step file read whole, or read
# in slices before any whole read of it. The marker is closed only when the gate is LEFT at the cut,
# a step was entered before its open, and the marker's nonce was minted within 120 s of that open's
# tool call, either side: a marker minted outside that window names a gate this transcript never
# opened, such as another session's live gate behind a `gate-transition.sh … 3` that refused before
# its own open. The binding holds for `gate-run.sh arms` because its nonce carries the call's start
# time (gate_run.py:386, :514), not the time the open runs. A transcript close counts even if the
# close was refused, and the resume block then stands.
# Anything unreadable leaves the resume block as it was.
#
# A GATE ALREADY CLOSED AT A STEP ENTRY IS REPORTED ONCE, FROM ITS RECORD. ai-dlc-handoff-entry.sh
# closes the marker when the lead whole-reads another step and writes `.gate-checkpoint/LEFT` =
# `<nonce><TAB><step left to><TAB><the gate's own step>` after that close (the field order is
# gate-checkpoint.sh's; its re-open restores STEP from the third). With no OPEN marker and LEFT
# readable, the section below names that nonce and step and nothing is closed here. A compaction is
# where the lead loses the note the entry hook printed, so the section carries the way back across
# it -- but only once: LEFT is then rewritten with a fourth field `noted`, and a LEFT carrying it emits nothing, since the
# measured leaves either returned within minutes or never (7 of 9 leaves were followed by a return)
# and a note repeated at every later compaction is a standing instruction about a finished gate.
# LEFT itself stays, for gate-checkpoint.sh's re-open.
GATE_LEFT=""; GATE_LEFT_REC=""; GATE_LEFT_STEP=""
if [ -z "$GATE_NONCE" ] && [ -n "$GATE_CKP" ] && [ -r "${STATE_DIR}/.gate-checkpoint/LEFT" ]; then
  IFS="$(printf '\t')" read -r _lf_n _lf_x _lf_g _lf_noted < "${STATE_DIR}/.gate-checkpoint/LEFT" 2>/dev/null || true
  if [ -n "${_lf_n:-}" ] && [ -n "${_lf_x:-}" ] && [ "${_lf_noted:-}" != noted ]; then
    GATE_NONCE="$_lf_n"; GATE_LEFT="$_lf_x"; GATE_LEFT_REC=1
  fi
fi
GATE_JQ='def ev: [splits("\\|\\||&&|[|;&\\n]")
      | [splits("[[:space:]]+") | select(length > 0) | gsub("^[\"\u0027]+|[\"\u0027]+$"; "")]
      | until(length == 0 or (.[0] | test("^(bash|sh|env)$|^[A-Za-z_][A-Za-z0-9_]*=") | not); .[1:])
      | select(length > 0) | (.[0] | sub(".*/"; "")) as $b | .[1:] as $a
      | if $b == "gate-checkpoint.sh" then
          (if any($a[]; . == "close") then "C" elif any($a[]; . == "open") then "O"
           elif any($a[]; . == "record" or . == "done" or . == "list") then "V" else empty end)
        elif $b == "gate-run.sh" then
          (if ($a | length) > 0 and $a[0] == "arms" then "O" elif ($a | length) > 0 and $a[0] == "close" then "C" else empty end)
        elif $b == "gate-transition.sh" then
          ([$a[] | select(startswith("-") | not)] as $p | if ($p | length) > 1 and $p[1] == "3" then "O" else empty end)
        else empty end];
  fromjson? | select(.type == "assistant") | (.timestamp // "") as $t | .message.content[]?
  | select(type == "object" and .type == "tool_use") |
  if .name == "Bash" then
    ((.input.command // "") | tostring | ev) as $e |
    ([$e[] | select(. == "O" or . == "C")] | last) as $oc |
    if $oc != null then $oc + " " + $t elif ($e | index("V")) != null then "V" else empty end
  elif .name == "Read" then
    ([(.input.file_path // "") | tostring | capture("skills/ai-dlc(-update)?/steps/(?<s>[A-Za-z0-9_.-]+)\\.md$")][0].s) as $s |
    if $s == null then empty
    elif ((.input | has("offset")) or (.input | has("limit"))) then "R S " + $s
    else "R W " + $s end
  else empty end'
# `route` and `handoff` never leave a gate, the same excluded set as ai-dlc-handoff-entry.sh's close:
# route.md is read first on every `/ai-dlc` invocation, resume included, and handoff.md is the pause
# procedure, taken mid-gate. A whole Read of either after the open is a live gate being resumed or
# paused, and closing it here would tell the lead "do not resume it" about a gate it is still working.
# The awk prints `<step left to> <open timestamp> <the gate's own step>`; the third goes into LEFT.
if [ -z "$GATE_LEFT_REC" ] && [ -n "$GATE_NONCE" ] && [ -n "$GATE_CKP" ] && [ -n "$REC_TP" ] && [ -r "$REC_TP" ]; then
  _gl="$(grep -E '"tool_use"' "$REC_TP" 2>/dev/null \
    | grep -E 'gate-checkpoint\.sh|gate-run\.sh|gate-transition\.sh|/steps/[A-Za-z0-9_.-]+\.md' \
    | jq -rR "$GATE_JQ" 2>/dev/null \
    | awk '
        $1 == "O" { gate = 1; m = main; ot = $2; left = ""; next }
        $1 == "C" { gate = 0; left = ""; next }
        $1 == "V" { left = ""; next }
        $1 == "R" {
          s = $3
          if (s == "gate-validation") { left = ""; next }
          if (substr(s, 1, 1) == "_") next
          if (s == "route" || s == "handoff") next
          if ($2 == "W" && gate && m != "" && s != m) left = s
          if ($2 == "W" || !(s in whole)) main = s
          if ($2 == "W") whole[s] = 1
        }
        END { if (gate && left != "") print left " " ot " " m }')"
  # The binding: the nonce ends in its mint time, `<type>-YYYYmmddTHHMMSSZ` (gate-checkpoint.sh
  # refuses any other `open`), and the open's tool call carries its own timestamp.
  _gl_r="${_gl#* }"; _gl_t="${_gl_r%% *}"; GATE_LEFT_STEP="${_gl_r#* }"
  if [ -n "$_gl" ] && [ "$(jq -nr --arg n "$GATE_NONCE" --arg t "$_gl_t" '
        ($n | capture("-(?<d>[0-9]{8}T[0-9]{6}Z)$").d | strptime("%Y%m%dT%H%M%SZ") | mktime) as $m
        | ($t | sub("\\.[0-9]+Z$"; "Z") | fromdateiso8601) as $o
        | if $m >= $o - 120 and $m <= $o + 120 then "bound" else "other" end' 2>/dev/null)" = bound ]; then
    GATE_LEFT="${_gl%% *}"
  fi
fi
if [ -n "$GATE_LEFT" ] && [ -z "$GATE_LEFT_REC" ]; then
  # The ( ) stay: bash 3.2 can read a failed plain command as 0 when it gets the last child's old pid.
  ( CLAUDE_PROJECT_DIR="$PROJECT_DIR" bash "$GATE_CKP" --nonce "$GATE_NONCE" close >/dev/null 2>&1 ) || GATE_LEFT=""
  # The section below tells the lead `record|done` re-opens the gate, and gate-checkpoint.sh re-opens
  # only at the nonce LEFT names. So this close writes LEFT too, after the close and only once the
  # marker is gone, already `noted`: the section is emitted by this very recovery. Without it a
  # `record` after this close writes the ledger with no marker open, and the next compaction resumes
  # nothing.
  _lf="${STATE_DIR}/.gate-checkpoint/LEFT"
  if [ -n "$GATE_LEFT" ] && [ ! -f "${STATE_DIR}/.gate-checkpoint/OPEN" ]; then
    printf '%s\t%s\t%s\tnoted\n' "$GATE_NONCE" "$GATE_LEFT" "${GATE_LEFT_STEP:--}" > "${_lf}.$$" 2>/dev/null \
      && ( mv "${_lf}.$$" "$_lf" 2>/dev/null ) || rm -f "${_lf}.$$" 2>/dev/null || true
  fi
fi
#
# THE SECTION CARRIES THE NONCE AND THE ONE COMMAND THAT USES IT, AND NOTHING THE GATE FILE
# ALREADY SAYS. Three sentences were cut to keep a gate-in-flight block under the cliff, each
# because the recovering lead reads it anyway at the gate-validation.md Read this section sends
# it to -- and inside the PREAMBLE interval, which gate-slice.sh plans as the first read for
# every gate type (offset 1), so no slice can omit it:
#   - "issue one native Read per emitted row"      -> gate-validation.md's Loader contract;
#   - the `record <id> <verdict>` command form      -> its gate-entry "Record every verdict" paragraph;
#   - "mint a fresh nonce only on a re-dispatch"    -> the same paragraph ("On a re-dispatch, mint
#     the fresh nonce and `open` it").
# The nonce is also named twice rather than four times: it is the one part of this section whose
# length the hook does not choose, so every repetition multiplies the overrun a long one causes.
if [ -n "$GATE_LEFT" ]; then
  # Shorter than the resume block it replaces, so the byte budget below still holds.
  GATE_RESUME="## A gate left open was closed -- do not resume it

Gate \`${GATE_NONCE}\` was left at a whole Read of \`${GATE_LEFT}.md\` without a
\`close\`, and closed. If it is unfinished,
\`gate-checkpoint.sh --nonce ${GATE_NONCE} record|done\` re-opens it."
elif [ -n "$GATE_NONCE" ]; then
  GATE_RESUME="## The cut landed inside a gate -- RESUME it, do not restart it

Its \`gate_nonce\` is \`${GATE_NONCE}\` (\`.gate-checkpoint/OPEN\`). At that gate's
\`gate-validation.md\` Read, skip the checks already settled at it:

\`scripts/ai-dlc/gate-slice.sh --type <gate type> --done \"\$(scripts/ai-dlc/gate-checkpoint.sh --nonce ${GATE_NONCE} done)\"\`

Keep recording at this nonce. Per-row Reads, recording and re-dispatch: that
file's Loader contract and gate-entry paragraph."
else
  # No ledger, no gate in flight: the section is omitted whole. Rule 21 already carries the
  # slicing instruction for the next gate the lead reaches, and the block is at its byte
  # ceiling on the no-step-file branch -- a sentence here about a gate that does not exist
  # costs the directive above it.
  GATE_RESUME=""
fi

# THE OPEN TIMED DECISIONS (BL-972). rule-11.md tells a resumed lead to read every one of them, and a
# compacted lead no longer holds that rule, so the block names them. THE PREDICATE IS dp_due_read's
# (ai-dlc-continue.sh, Check 0g) WITHOUT ITS TIME TEST, so every entry that hook would block a Stop on is
# one this block printed: entries split on `## `, the same status, source and window lines, closed by
# `**Proceeded:**`, `**Act check:**` or `**Not taken:**` and by nothing else (`**Reversed:**` alone does not
# close one there, so it does not here). It differs on one shape: a `**Proceeds at:**` that does not parse
# is printed, because rule-11.md gives the lead a duty on it. handoff-completion-assertion drives both
# hooks over one pending.md and holds them to that relation. No pending.md, or none open: no section.
TIMED_LIST=""; TIMED_N=0; TIMED_NOTE=""
if [ -f "${PROJECT_DIR}/docs/escalations/pending.md" ] && [ -r "${PROJECT_DIR}/docs/escalations/pending.md" ]; then
  TIMED_LIST="$(LC_ALL=C awk '
    function flush() { if (id != "" && st && src && at != "" && !done) print "- " id " " at
                       id = ""; st = 0; src = 0; at = ""; done = 0 }
    /^## / { flush(); next }
    { v = $0; sub(/[ \t\r]+$/, "", v) }
    v ~ /^\*\*Veto window:\*\* open \342\200\224 DP-[0-9]+-[0-9]+$/ { id = v; sub(/^.* /, "", id) }
    v == "**Status:** DECIDED_AUTONOMOUSLY" { st = 1 }
    index(v, "**Decision/Question:** source: recommendation") == 1 { src = 1 }
    index(v, "**Proceeds at:**") == 1 { at = v }
    index(v, "**Proceeded:**") == 1 || index(v, "**Act check:**") == 1 || index(v, "**Not taken:**") == 1 { done = 1 }
    END { flush() }' "${PROJECT_DIR}/docs/escalations/pending.md" 2>/dev/null)" || TIMED_LIST=""
  if [ -n "$TIMED_LIST" ]; then
    TIMED_N="$(printf '%s\n' "$TIMED_LIST" | grep -c .)" || TIMED_N=0
  fi
fi
# At most TIMED_MAX entries are listed; past it, and whenever the budget below cannot hold the list, the
# one count line stands in for the whole list, so a list the lead sees is always the complete one.
# TIMED_MAX is the count that fits the tightest state (gate open, step file unresolved, sidecar note kept).
TIMED_MAX=2
timed_note() { # timed_note <list|count> -> TIMED_NOTE, opening with the blank line that separates it
  if [ "$1" = list ]; then
    TIMED_NOTE="

Open timed decisions (rule-11.md, \"A resumed lead reads every open timed pending decision\"):
${TIMED_LIST}"
  else
    TIMED_NOTE="

${TIMED_N} open timed decisions: read docs/escalations/pending.md"
  fi
}
if [ "$TIMED_N" -gt "$TIMED_MAX" ]; then timed_note count
elif [ "$TIMED_N" -ge 1 ]; then timed_note list; fi

# THE WORST GATE-IN-FLIGHT BLOCK IS HELD A STATED MARGIN UNDER THE CLIFF, NOT MERELY UNDER IT
# (BL-735). The sidecar note is dropped below once the wrapped bare directive reaches
# CONTEXT_LIMIT, and the emission then FALLS by the note's length -- so a length bound alone
# never sees the drop. gate-resume's WC arm asserts the note present AND the emission under
# 10000 - WC_MARGIN. Three sentences were cut to buy that margin, each a restatement of text
# the lead still receives:
#   - "which is the gap this sentence exists to close" -> the 66%/41% figure it follows;
#   - "This is not a suggestion recovered from memory ..." -> the Rule 23 section's own
#     "you no longer hold it" heading and its opening paragraph;
#   - the parenthetical attributing the memory-aid caveat to context-mode's
#     `session_continuity` block -> the caveat stands on this block's authority; the
#     attribution is in the CHANGELOG.
# Measured on gate-resume's WC world: 9976 emitted before the cut, with 24 bytes to the drop.
build() { # build <include_position:yes|no>
cat <<EOF
# AI/DLC POST-COMPACT RECOVERY (injected by .claude/hooks/ai-dlc-recover.sh)

This conversation was just compacted. The summary above is lossy and is NOT the
authoritative pipeline state. The snapshot on disk is.

**Your FIRST tool call MUST be \`Read _bmad-output/pipeline-snapshot.md\` in full, in \`offset\`/\`limit\` chunks of <=16 KB.**
It is not reproduced here: it is a verbatim-load file, and the Read is the
attention interrupt (Rule 21) that defeats reconstructing state from the summary.
Never route it through any \`ctx_*\` tool -- \`ai-dlc-protect.sh\` hard-blocks that
path because consolidation drops directives (Rule 23(c) limit 2).

${SECOND_MANDATE}

## The two MUSTs have NO exception you may grant yourself

${GATE_ASSURANCE} "I read it recently" (compaction cleared that record), "the summary covers
it" (the summary is lossy, which is why this block exists) and "finishing is
duplicative" (a judgment made from inside the state the Read replaces) are not
reasons; they are the three shapes the skip has actually taken.

WHERE THE GATE CANNOT REACH, DISCLOSE. It does not arm when the snapshot names no
resolvable step file, or when a mandated path is missing -- enforcing a Read of
something absent would deny every call you could make. ${AMBIGUOUS_NOTE} In that case the MUSTs
still bind and only your honesty carries them, so if you proceed without one, open
your next output with:

\`RECOVERY-SKIP: <file> -- <why it was not readable>\`

A mandate that substitutes for your own possibly-wrong belief about your state
cannot leave the skip decision to that same belief. The disclosure is what makes a
real exception and a rationalized one different to an operator reading the
transcript rather than identical.

${GATE_RESUME}${TIMED_NOTE}

## Most of your rulebook is not in your context

Then \`Read .claude/skills/ai-dlc/postcompact-digest.md\` in full, in \`offset\`/\`limit\` chunks of <=16 KB. The harness re-attaches
only the first ~5,000 tokens of an invoked skill, under
a QUARTER of SKILL.md. The back three quarters is gone: most of the numbered rules,
the handoff triggers, and the snapshot schema. The digest is that missing part.

You cannot find the cut by introspection. Nothing marks it, and the rules that govern re-reading are themselves
past it -- so the instruction to recover them cannot come from a rule you still
hold. It comes from here. A lead that skips this runs the rest of the sprint on
the quarter of the rulebook that happened to survive, and reports no problem,
because a rule it never saw is indistinguishable from a rule that does not exist.

It is an INDEX: it shows that a rule EXISTS and what it governs, not enough
to APPLY one. Before acting on a rule you meet there, \`Read
.claude/skills/ai-dlc/SKILL.md\` in \`offset\`/\`limit\` chunks of at most 16 KB. Reading an entry and proceeding
as though you had read the rule is the one real failure. Do
not reconstruct a rule, and do not ask the operator to re-invoke \`/ai-dlc\`.

Before acting, emit a verification turn naming: the current step file, the last
gate passed with its timestamp, any in-flight sub-step, the In-Flight Teammates
state below, \`held:\`, and the current git branch and last commit. Then proceed to the next
pipeline action in the same response. Do not pause for user confirmation. Holds: route.md Step 0 path 2.

## Your teammates did NOT die -- you lost their handles

Compaction summarized away the tool results carrying your \`agent_id\` handles, so
you may be unable to address a teammate you dispatched. **That is handle-loss, not
death.** Do NOT conclude a teammate is dead because you cannot reach it, and do NOT
re-dispatch on that basis -- you will duplicate work that is still running or
already delivered.

Be especially careful with one failure that LOOKS like death and is not:
\`TaskOutput\` joins a \`task_id\`, which only \`TaskCreate\` produces. An \`Agent\`
returns an \`agent_id\`. **\`TaskOutput(<agent name>)\` returns \`No task found with
ID\` every time, compaction or no compaction** -- it is a wrong-API error, not a
dead teammate. Reading it as death is how the reference consumer re-dispatched 13
of 39 teammates in one phase.

The handle that defeats both already exists, on disk. Rule 29: every teammate
delivers by file (Rule 20), so **the deliverable file IS the handle** -- it needs
no \`agent_id\`, takes no \`task_id\`, and outlives a compaction. For each row of the
snapshot's \`In-Flight Teammates\` section:

- **Status \`stopped\`** -> SKIP the row. Take this arm FIRST: it also satisfies
  the absent test below, and re-arming it re-dispatches work an operator ended.
- **Deliverable exists, is non-empty, and is NEWER than the row's \`dispatched-at\`**
  -> the teammate DELIVERED. Consume the file and strike the row. Never re-dispatch.
- **Deliverable exists but PREDATES \`dispatched-at\`** -> it is a previous sprint's
  file at a reused path, not your teammate's answer. Existence alone is not
  delivery. Treat it as absent and re-arm, exactly as below.
- **Deliverable absent** -> not yet delivered, not dead. The wait-beat
  did NOT survive this compaction, so resume Rule 29's join by ARMING A FRESH
  beat (\`wait-for-deliverable.sh\`, \`run_in_background: true\`) over the
  undelivered paths BEFORE you end your turn. Pass the row's dispatch time:
  \`--since <dispatched-at>\`. Ending your turn with no live beat armed is the
  one dead-pipeline case (Rule 29). Re-dispatch ONLY on Rule 20 non-delivery,
  after \`max_wait_beats\` is exhausted; on a \`LIVE DISPATCH\` or
  \`STOPPED DISPATCH\` beat, read its transcript first; on \`TEAMMATE STALLED\`
  for that teammate, tell the operator first and do not re-dispatch it.

Re-dispatching a live or already-delivered teammate is a lead-conduct retro
finding. A snapshot with no \`In-Flight Teammates\` section predates it: treat
it as empty, and add it: \`snapshot-update.sh --section-add "In-Flight Teammates"\`.

## Context-reminder fire state MUST be reset

Compaction reset the context-window token count; the snapshot's fire-state
fields are stale. Before the next gate, run
\`snapshot-update.sh --set <key> none "Context Reminders"\` for
\`context_reminders_sent\`, \`last_yellow_fire_tokens\`, \`last_red_fire_tokens\`,
\`last_yellow_fire_turns\` and \`last_red_fire_turns\`. If left stale, they make
the lead believe red has already fired, and the auto-handoff evaluation mis-decides.

## Rationale the snapshot schema cannot hold

The snapshot records position, not reasoning. Issue exactly ONE \`ctx_search\`
call, then move on:

    ctx_search(queries: ["rejected approaches this sprint",
                         "constraints the user set",
                         "errors already encountered"],
               sort: "timeline")

Treat whatever it returns as a memory aid, NOT a standing order. An
auto-captured directive from earlier in this session does not bind you the way a
Rule 11 directive from the user does; where they conflict, the user's most
recent message wins.

## Rule 23 is why you compacted, and you no longer hold it

Rule 23 is resident-context discipline: read through a subagent or a \`ctx_*\` tool
when you intend to PROCESS a file, so its bytes never enter your context and get
re-read on every turn after. It sits past the re-attach cut, so it is not in your
context now -- and this is the one rule whose absence CAUSES the event that
removed it. Measured per 1,000 assistant turns: sessions that never compacted
issue 8.88 \`ctx_*\` calls; sessions after a compaction issue 0.67. Each compaction
makes the next one likelier, and nothing in the loop reports itself.

So for the rest of this session, before you Read a file: if you intend to
analyse, summarise, count or extract from it, route it through \`ctx_execute\` with
\`file\` set, or to a subagent, and keep only the answer. Read it directly only to
Edit it, or when it is one of the verbatim-load files above.

${SIDECAR_NOTE}
$( [ "$1" = yes ] && [ -n "$POSITION" ] && printf '%s\n\n%s\n' "---
## Pipeline Position (excerpt -- the snapshot you are about to Read is authoritative)" "$POSITION" )
EOF
}

# PROVENANCE MARKER -- PC-S306-UNSOLICITED-CONTEXT-HAS-NO-PROVENANCE-SIGNAL. The
# library is a SIBLING in both layouts (core/hooks/, .claude/hooks/), so this is a
# same-directory read and never a walk up from a resolved path. Fail-open: a hook
# that cannot mark its output still emits it.
#
# SOURCED BEFORE THE BUDGET, because the wrap is part of what the harness measures.
_AI_DLC_PROV="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-context-provenance.sh"
if [ -r "$_AI_DLC_PROV" ]; then . "$_AI_DLC_PROV"
else ai_dlc_provenance_wrap() { printf %s "${3:-}"; }; fi

# THE WRAP IS MEASURED BY WRAPPING, ONCE, AND THAT ONE WRAP IS THE ONE EMITTED. The budget
# used to be reckoned on the unwrapped block, so a block the wrap pushed to 10000-10128
# characters was stubbed by the harness while `.recover-fired` recorded `degraded=no` (BL-457).
# A hand-typed overhead would drift with the marker's format; a second wrap call would mint a
# second nonce on this SessionStart and rotate the store under the block being marked. So the
# wrap runs once over a sentinel, the result is split around it, and the emitted string is
# head + block + tail. The sentinel is non-empty because command substitution strips trailing
# newlines, and an empty body would hide the newline the wrap puts before it. The fail-open
# no-op above yields an empty head and tail, which is its true overhead.
_PROV_SENTINEL='@@AI-DLC-RECOVER-PAYLOAD@@'
_PROV_WRAPPED="$(ai_dlc_provenance_wrap ai-dlc-recover SessionStart "$_PROV_SENTINEL")"
case "$_PROV_WRAPPED" in
  *"$_PROV_SENTINEL"*)
    _PROV_HEAD="${_PROV_WRAPPED%%"$_PROV_SENTINEL"*}"
    _PROV_TAIL="${_PROV_WRAPPED#*"$_PROV_SENTINEL"}" ;;
  # UNREACHABLE with the shipped library, which always places the body last. Reaching it would
  # emit the block UNMARKED, the same fail-open as a missing library, with an overhead of 0.
  *) _PROV_HEAD=""; _PROV_TAIL="" ;;
esac
WRAP_OVERHEAD=$(( ${#_PROV_HEAD} + ${#_PROV_TAIL} ))

# Trim before emitting, never after. An over-limit block is not truncated by the
# harness -- it is replaced wholesale by a file path, so a directive that does
# not fit is a directive that never runs. Two parts are droppable: the Pipeline
# Position excerpt, which is fitted to whatever room is left, and the sidecar note.
# The directive is the payload, the timed-decision section included: it shortens, it is never dropped.
# THE ORDER, first to give way first: the excerpt; the timed list, to its count line; the sidecar note.
#
# THE SIDECAR NOTE GOES ONLY WHEN THE WRAPPED BARE DIRECTIVE WOULD REACH THE CLIFF. It is kept
# whenever it fits, ahead of the excerpt, because it is the one pointer to the pre-compaction
# branch and gate-log tail, where the excerpt repeats a section the mandated Read returns whole.
BARE="$(build no)"
if [ "$TIMED_N" -ge 1 ] && [ "$TIMED_N" -le "$TIMED_MAX" ] && [ $(( ${#BARE} + WRAP_OVERHEAD )) -ge "$CONTEXT_LIMIT" ]; then
  timed_note count
  BARE="$(build no)"
fi
if [ -n "$SIDECAR_NOTE" ] && [ $(( ${#BARE} + WRAP_OVERHEAD )) -ge "$CONTEXT_LIMIT" ]; then
  SIDECAR_NOTE=""
  BARE="$(build no)"
fi
#
# THE EXCERPT IS FITTED TO THE REMAINING BUDGET, NOT INCLUDED WHOLE OR DROPPED WHOLE.
# All-or-nothing was the earlier shape and it made the `build yes` path very nearly dead:
# measured, a snapshot whose Pipeline Position ran to the 1,200-byte cap lost the excerpt
# entirely, so the branch fired only for a Position under ~230 bytes. Sizing the excerpt to
# what is actually left keeps it in the cases it was written for and, where nothing is left,
# emits the bare directive by the same rule rather than by a branch nobody can reach.
#
# The excerpt carries its own separator and heading, which are part of what it costs.
EXCERPT_OVERHEAD=120
# THE EXCERPT STOPS SHORT OF THE CLIFF BY A RESERVE. It is droppable and bounded by this
# arithmetic, so it may run up to CONTEXT_LIMIT - EXCERPT_RESERVE of EMITTED length and no
# further -- the wrap's overhead is subtracted here and in the fallback below, so that bound
# holds for the string the harness measures, not for the block inside it.
EXCERPT_RESERVE="${AI_DLC_HOOK_EXCERPT_RESERVE:-500}"
ROOM=$(( CONTEXT_LIMIT - EXCERPT_RESERVE - ${#BARE} - EXCERPT_OVERHEAD - WRAP_OVERHEAD ))
if [ -n "$POSITION" ] && [ "$ROOM" -gt 200 ]; then
  [ "$ROOM" -lt "${#POSITION}" ] && POSITION="$(printf '%s' "$POSITION" | head -c "$ROOM")"
  CONTEXT="$(build yes)"
else
  CONTEXT="$BARE"
fi
# Belt and braces. If the assembled, wrapped block still reaches the excerpt's own bound -- a
# path length this arithmetic did not anticipate -- fall back to the directive alone. The
# directive is the payload and the excerpt is the convenience; that order never inverts, and
# this is the assertion rather than the assumption.
if [ $(( ${#CONTEXT} + WRAP_OVERHEAD )) -ge $(( CONTEXT_LIMIT - EXCERPT_RESERVE )) ]; then
  CONTEXT="$BARE"
fi

# `degraded` reports what the HARNESS will do, so it is decided on the string the hook
# EMITS -- wrap included -- against the real cliff. The excerpt's reserve only governs when
# we trim; a block between that bound and the cliff still lands in context intact.
EMITTED="${_PROV_HEAD}${CONTEXT}${_PROV_TAIL}"
DEGRADED=no
[ "${#EMITTED}" -ge "$CONTEXT_LIMIT" ] && DEGRADED=yes

mkdir -p "$STATE_DIR" 2>/dev/null || true
{
  printf 'fired_at=%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  # The EMITTED length, wrap included -- the figure `ai-dlc-postcompact.sh` reports and the one
  # the harness compares against the cliff.
  printf 'injected_bytes=%s\n' "${#EMITTED}"
  printf 'context_limit=%s\n' "$CONTEXT_LIMIT"
  printf 'degraded=%s\n' "$DEGRADED"
  # WHAT THE GATE ARMS ON. `ai-dlc-recover-gate.sh` refuses the first post-compact tool call
  # unless it is one of the mandated Reads -- but only where those Reads are actually takeable.
  # It reads these three, and arms only when both paths are named and resolve. A mandate the
  # snapshot could not supply a path for is not enforceable, and enforcing it anyway would deny
  # every call the lead is able to make.
  printf 'snapshot_path=%s\n' "${SNAPSHOT#"$PROJECT_DIR"/}"
  printf 'step_file=%s\n' "$STEP_FILE"
  printf 'step_file_resolved=%s\n' "$STEP_FILE_RESOLVED"
  # The Resume ranges the mandate named (absent unless a sub_step matched); the gate validates both.
  [ -n "$STEP_RANGES" ] && printf 'step_ranges=%s\nstep_ranges_id=%s\n' "$STEP_RANGES" "$STEP_RANGES_ID"
  # WHOSE RECOVERY THIS IS. The gate stands down for a call from any other session, because a
  # marker with no owner gated every session in the tree. Empty when the harness sent none, which
  # reads to the gate exactly like a marker from before this key existed.
  printf 'session_id=%s\n' "$REC_SID"
} >"$MARKER" 2>/dev/null || true

# A NEW RECOVERY INVALIDATES THE PREVIOUS ONE'S SATISFACTION BREADCRUMB.
# `ai-dlc-recover-gate.sh` writes `.recover-satisfied` on the call that satisfies the second
# mandate, and `ai-dlc-handoff-entry.sh` consumes it to tell a recovery-mandated Read of
# handoff.md from a voluntary one. Its consumer deletes it, so the normal path leaves nothing
# behind -- but a session that ends mid-recovery, or a consumer whose entry hook is not
# registered, would leave one on disk where the NEXT recovery's first voluntary open would
# read it and fail to arm. Clearing it here bounds its lifetime to the recovery that wrote it,
# which is the same guarantee `$MARKER` gets from being rewritten above.
rm -f "${STATE_DIR}/.recover-satisfied" "${STATE_DIR}"/.recover-satisfied.* 2>/dev/null || true
# The gate's advisor stage (touchpoint R) is per recovery for the same reason: a window left
# open by a session that ended inside it must not hold the next recovery's calls. The `.<pid>`
# leftovers are temp files from an owed-file write killed before its rename.
rm -f "${STATE_DIR}/.recover-advisor-owed" 2>/dev/null || true
rm -f "${STATE_DIR}"/.recover-advisor-owed.* 2>/dev/null || true
# The gate's read stage is per recovery too (BL-684): a `step` left by a session that ended
# between the two mandated Reads would start this recovery past the snapshot mandate. The
# `.<pid>` leftovers are temp files from a stage write killed before its rename.
rm -f "${STATE_DIR}/.recover-gate-progress" "${STATE_DIR}"/.recover-gate-progress.* 2>/dev/null || true
# The gate's per-file Read credits (`.recover-credit.<role>.*`, and the `.recover-credit-tmp.*` leftovers
# of a write killed before its rename) are per recovery too: a record left by a session that ended
# mid-recovery must not count toward the next recovery's coverage.
rm -f "${STATE_DIR}"/.recover-credit* 2>/dev/null || true

# THE SNAPSHOT SLICE (coverage credit only). A snapshot over one Read chunk (16384 bytes) takes
# two Reads; the snapshot without its `## Recent Activity` section is written beside the marker
# with the snapshot's own size-mtime identity and the slice's size. `ai-dlc-recover-gate.sh`
# credits a Read of the slice toward SNAPSHOT coverage when both still match, and falls back to
# the full-read mandate when either moved or a file is missing. Satisfaction never comes from
# here: only a Read of the step file satisfies. A snapshot that fits one chunk, or a slice that
# does not, leaves no slice (and removes a stale one).
SLICE="${STATE_DIR}/.recover-snapshot-slice.md"; SLICE_ID="${STATE_DIR}/.recover-snapshot-slice.id"
rm -f "$SLICE" "$SLICE_ID" 2>/dev/null || true
_sl_sz="$(wc -c < "$SNAPSHOT" 2>/dev/null)" || _sl_sz=""; _sl_sz="${_sl_sz//[[:space:]]/}"
_sl_mt="$(stat -c %Y "$SNAPSHOT" 2>/dev/null || stat -f %m "$SNAPSHOT" 2>/dev/null)" || _sl_mt=""
if [ -n "$_sl_sz" ] && [ -n "$_sl_mt" ] && [ "$_sl_sz" -gt 16384 ] 2>/dev/null; then
  # A failed slice write means no slice: _sl_n stays empty and the guard below writes nothing.
  if awk '/^## /{skip = ($0 == "## Recent Activity")} !skip{print}' "$SNAPSHOT" > "${SLICE}.tmp.$$" 2>/dev/null; then
    _sl_n="$(wc -c < "${SLICE}.tmp.$$" 2>/dev/null)" || _sl_n=""; _sl_n="${_sl_n//[[:space:]]/}"
  else
    _sl_n=""
  fi
  if [ -n "$_sl_n" ] && [ "$_sl_n" -gt 0 ] && [ "$_sl_n" -le 16384 ] 2>/dev/null \
     && printf '%s-%s %s\n' "$_sl_sz" "$_sl_mt" "$_sl_n" > "${SLICE_ID}.tmp.$$" 2>/dev/null; then
    mv -f "${SLICE}.tmp.$$" "$SLICE" 2>/dev/null && mv -f "${SLICE_ID}.tmp.$$" "$SLICE_ID" 2>/dev/null \
      || rm -f "$SLICE" "$SLICE_ID" 2>/dev/null || true
  fi
  rm -f "${SLICE}.tmp.$$" "${SLICE_ID}.tmp.$$" 2>/dev/null || true
fi

# The string measured above is the string emitted: the provenance wrap ran once, before the
# budget, and EMITTED is its head and tail around the trimmed block.
jq -n --arg ctx "$EMITTED" \
  '{hookSpecificOutput: {hookEventName: "SessionStart", additionalContext: $ctx}}'

# The left gate's section was emitted from LEFT once; mark it so no later recovery repeats it.
if [ -n "$GATE_LEFT_REC" ] && [ -f "${STATE_DIR}/.gate-checkpoint/LEFT" ] && [ ! -f "${STATE_DIR}/.gate-checkpoint/OPEN" ]; then
  printf '%s\t%s\t%s\tnoted\n' "$GATE_NONCE" "$GATE_LEFT" "${_lf_g:--}" > "${STATE_DIR}/.gate-checkpoint/LEFT.$$" 2>/dev/null \
    && mv "${STATE_DIR}/.gate-checkpoint/LEFT.$$" "${STATE_DIR}/.gate-checkpoint/LEFT" 2>/dev/null \
    || rm -f "${STATE_DIR}/.gate-checkpoint/LEFT.$$" 2>/dev/null || true
fi

exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
hrec_main "$@"
