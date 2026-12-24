#!/bin/bash
#
# AI/DLC Pipeline Pause Hook
#
# PURPOSE
# Pauses the AI/DLC pipeline whenever the user sends a message.
# Creates a flag file that the Stop hook (ai-dlc-continue.sh) reads
# to honor the pause. The lead interprets the user's intent and
# deletes the flag when appropriate (e.g., user wants to resume).
#
# DESIGN CONTRACT
# - Pipeline runs autonomously when no pause flag exists
# - Any user message CARRYING PROSE creates the pause flag. The harness raises
#   UserPromptSubmit identically when a backgrounded task completes as when a
#   human types, so an event whose prompt is empty once <system-reminder> blocks
#   are stripped is not an operator turn and is logged PAUSE_SKIPPED instead.
#   See the predicate below for why it stops there and must not be broadened by
#   copying another script's list of harness prefixes.
# - Prose typed in a session that is not an /ai-dlc session -- its own transcript
#   is readable and its last ai-dlc skill marker is absent or ai-dlc-update -- is
#   captured but does not pause; it is logged PAUSE_SKIPPED with its reason. A
#   missing or unreadable transcript pauses, as before.
# - The lead deletes the flag to resume autonomous execution
# - Flag deletion is the lead's responsibility, not this hook's
#
# GATING
# Only creates the flag when a pipeline snapshot exists. This prevents
# cluttering non-AI/DLC sessions with flag files. If the user invokes
# /ai-dlc for the first time (no snapshot yet), this hook skips and
# the pipeline starts normally. By the time Claude writes the first
# snapshot, the pipeline is in autonomous mode.
#
# OUTPUT
# - Creates: _bmad-output/pipeline-paused.flag (empty file, acts as
#   signal)
# - Appends to: _bmad-output/pipeline-continuation-log.md
# - stdout: JSON with additionalContext telling the lead what to do
#
# INSTALL
# 1. Place at .claude/hooks/ai-dlc-pause.sh
# 2. chmod +x .claude/hooks/ai-dlc-pause.sh
# 3. Add to .claude/settings.json hooks:
#      "UserPromptSubmit": [
#        {
#          "hooks": [{
#            "type": "command",
#            "command": "$CLAUDE_PROJECT_DIR/.claude/hooks/ai-dlc-pause.sh"
#          }]
#        }
#      ]
# 4. Restart Claude Code
# 5. Verify with /hooks

hkpause_main() {
set -u

# -----------------------------------------------------------------------------
# Configuration
# -----------------------------------------------------------------------------
PROJECT_DIR="${CLAUDE_PROJECT_DIR:-.}"
SNAPSHOT_FILE="${PROJECT_DIR}/_bmad-output/pipeline-snapshot.md"
LOG_DIR="${PROJECT_DIR}/_bmad-output"
LOG_FILE="${LOG_DIR}/pipeline-continuation-log.md"
PAUSE_FLAG="${LOG_DIR}/pipeline-paused.flag"

# -----------------------------------------------------------------------------
# Read hook input
# -----------------------------------------------------------------------------
INPUT=$(cat)
SESSION_ID=$(echo "$INPUT" | jq -r '.session_id // empty')
TRANSCRIPT=$(echo "$INPUT" | jq -r '.transcript_path // empty')
PROMPT_RAW=$(echo "$INPUT" | jq -r '.prompt // empty')
PROMPT_PREVIEW=$(printf '%s' "$PROMPT_RAW" | head -c 120 | tr '\n' ' ')
TIMESTAMP=$(date -u +"%Y-%m-%dT%H:%M:%SZ")

# -----------------------------------------------------------------------------
# Does this event carry operator prose?
# -----------------------------------------------------------------------------
# Computed BEFORE the snapshot gate below, because two things need it and they are
# gated differently: the pause flag (active pipeline only) and the operator-request
# capture (always, including the very first /ai-dlc of a project, when no snapshot
# exists yet by definition).
# -----------------------------------------------------------------------------
# The harness raises UserPromptSubmit identically when a backgrounded task completes as
# when a human types. This hook inspected neither the prompt nor its origin, so it created
# a pause flag for events carrying no operator prose at all, and the lead then blocked on a
# pause no human initiated. Root-caused on the reference consumer after five occurrences
# across two sprints left it undiagnosed -- the flag looks the same whoever created it.
#
# THE PREDICATE IS DELIBERATELY NARROW: the prompt is empty, or whitespace once
# <system-reminder> blocks are stripped. A false NON-pause is the dangerous direction --
# it means the lead executes straight through a real operator steer, which is the failure
# Rule 29 and the whole steering-budget check exist to prevent. This arm cannot swallow a
# prompt carrying operator prose, because it fires only when there is none.
#
# DO NOT "COMPLETE" THIS by mirroring validate-steering-budget.sh's genuineOperatorText
# prefix list. That list is a
# hand-maintained enumeration of harness spellings, and re-homing it here in bash makes it
# two lists in two languages that drift apart -- the exact duplication class this codebase
# keeps paying for. It also trades the safe failure direction for the unsafe one: a
# mis-scoped prefix silently discards a real steer. If a broader predicate is ever needed,
# single-source it, do not copy it.
#
# The evidence for the wider arms is not clean and is not being acted on here. The
# consumer's own RCA retracted one arm after a live negative control falsified it, and
# recorded two later background-completion events that did NOT create the flag, contradicting
# its own rate. The empty-prompt arm is the part that survived.
#
# v0.265.0 -- THE BROADER PREDICATE IS NOW NEEDED, AND IT IS SINGLE-SOURCED, AS THE
# PARAGRAPH ABOVE REQUIRED. The empty-prompt arm caught only the empty case, and a
# background-completion event is not empty. Measured on the reference consumer live:
# 4 of its 5 USER_PAUSE events carried a background-completion preview and ONE carried
# operator prose, so four fifths of the pauses that sprint were raised by a background
# command completing. That is the same failure this header says was root-caused, still
# firing through the arm the narrow predicate does not cover.
#
# The prefixes are NOT written here. They are resolved from core/schemas/harness-origin.json,
# which is also what validate-steering-budget.sh's genuineOperatorText is bound to by
# invariant -- so there is one declaration and three readers, not three lists in three
# languages. Matching is ANCHORED, after <system-reminder> stripping, for a reason that is
# the difference between this and a mis-scoped filter: a prompt that MENTIONS a notification
# is operator prose ABOUT a notification, and discarding it would be the false NON-pause this
# header calls the dangerous direction.
HARNESS_ORIGIN_SCHEMA=""
for _hos in "${PROJECT_DIR}/.claude/schemas/harness-origin.json" \
            "${PROJECT_DIR}/core/schemas/harness-origin.json"; do
  [ -f "$_hos" ] && { HARNESS_ORIGIN_SCHEMA="$_hos"; break; }
done

# -----------------------------------------------------------------------------
# The pause branch text is NOT written here either
# -----------------------------------------------------------------------------
# The three-way branch this hook injects as additionalContext used to be a string literal
# at the bottom of this file, and it was the only routing a handoff request had. Then one
# arrived as an AskUserQuestion ANSWER, which raises no UserPromptSubmit, so this hook could
# not see it and the lead improvised the procedure. Routing the answer channel made
# ai-dlc-answer-capture.sh a second emitter of the same branch, and a second copy of it is
# the drift this file's own header rules against. It is declared once in
# schemas/pause-routing.json and both hooks resolve it.
#
# SELF-RELATIVE FIRST, and that ONE relative path covers BOTH layouts: a hook sits at
# core/hooks/ upstream and .claude/hooks/ in a consumer, and `../schemas/` from either is
# the schema directory that shipped in the same package. The PROJECT_DIR candidates below
# it are the fallback for a hook invoked through a copy. The env override is for fixtures,
# which drive a mutated copy from a temp directory where neither path resolves.
_prs_self="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PAUSE_ROUTING_SCHEMA=""
for _prs in "${AI_DLC_PAUSE_ROUTING_SCHEMA:-}" \
            "${_prs_self}/../schemas/pause-routing.json" \
            "${PROJECT_DIR}/.claude/schemas/pause-routing.json" \
            "${PROJECT_DIR}/core/schemas/pause-routing.json"; do
  [ -n "$_prs" ] && [ -f "$_prs" ] && { PAUSE_ROUTING_SCHEMA="$_prs"; break; }
done

# is_harness_origin <text> -> 0 when the text starts with a declared harness prefix.
#
# THE UNRESOLVED CASE ANSWERS "NO", AND THAT DIRECTION IS DELIBERATE. If the declaration
# cannot be read, every prompt is treated as operator prose: the pause still fires and the
# request is still captured. The alternative fails silent in the direction this whole hook
# exists to prevent -- a real steer dropped because a JSON file was missing. The condition is
# not hidden either; the caller logs HARNESS_ORIGIN_UNRESOLVED so a run that lost the
# declaration does not read as a run with nothing to skip.
is_harness_origin() {
  [ -n "$HARNESS_ORIGIN_SCHEMA" ] || return 1
  printf '%s' "$1" | jq -Rs --slurpfile s "$HARNESS_ORIGIN_SCHEMA" -e '
    . as $t | ($s[0].prefixes // []) | any(. as $p | ($t | startswith($p)))
  ' >/dev/null 2>&1
}

# Each reminder block on a line goes by itself, so operator text between two blocks survives. sed has no non-greedy
# match: every closing tag becomes a newline, which no input line can hold; newline and `|` trade places for the match,
# because BSD sed reads `[^\n]` as neither backslash nor n; then both go back, an unmatched closing tag included.
REMINDER_STRIP='s/<\/system-reminder>/\
/g
y/\n|/|\n/
s/<system-reminder>[^|]*|//g
y/\n|/|\n/
s/\n/<\/system-reminder>/g'
PROMPT_NO_REMINDERS=$(printf '%s' "$PROMPT_RAW" \
  | sed -e "$REMINDER_STRIP" \
  | sed -e 's/^[[:space:]]*//')
PROMPT_STRIPPED=$(printf '%s' "$PROMPT_NO_REMINDERS" | tr -d '[:space:]')
if [ -n "$PROMPT_STRIPPED" ] && is_harness_origin "$PROMPT_NO_REMINDERS"; then
  PROMPT_STRIPPED=""
  HARNESS_ORIGIN=1
else
  HARNESS_ORIGIN=0
fi

# -----------------------------------------------------------------------------
# Capture the operator's request -- a HARNESS artifact, not a lead artifact
# -----------------------------------------------------------------------------
# WHY THIS EXISTS. `user_request_verbatim` in the pipeline snapshot is prose the LEAD
# writes about what the operator asked for. Nothing produced it but the lead, and nothing
# could contradict it. On the reference consumer a lead recorded that field as a POINTER to
# the PREVIOUS sprint's locked block, planned three stories sharing not one identifier with
# the actual ask, and passed four consecutive gates green. The operator's words existed --
# 1359 bytes of them, timestamped -- and no artifact in the pipeline held them.
#
# This hook is the only place in the system that sees an operator's message before any agent
# interprets it. So it writes them down.
#
# WHY ABOVE THE SNAPSHOT GATE. The gate below exits when no snapshot exists, and its own
# comment names the case it is skipping: "the /ai-dlc invocation case: first message, no
# snapshot yet". That is precisely the message worth keeping -- the sprint kickoff. Capturing
# below the gate would miss the first request of every project, which is the one request no
# later artifact can reconstruct.
#
# WHY THE COMMAND TOKEN IS SPLIT OFF. The harness hands this hook the RAW typed text
# (`/ai-dlc Sprint 300: ...`), while the transcript stores the same message as an envelope
# whose <command-args> holds only the argument body. Recording the raw form verbatim would
# produce a record that cannot be cited against the transcript it came from -- the leading
# `/ai-dlc ` appears in one and not the other. The body is what the operator composed; the
# command token is how they addressed it. They are stored in different fields.
#
# APPEND-ONLY, and structurally so. The filename ends in `-history.md`, which is what
# validate-artifact-budget.sh's is_archive() reads: no budget row, no rotation, no trim. A
# provenance record that can be evicted to fit a budget is not a provenance record -- and
# eviction-with-no-durable-home is the failure this same sprint suffered five times.
REQUESTS_FILE="${LOG_DIR}/operator-requests-history.md"
if [ -n "$PROMPT_STRIPPED" ]; then
  case "$PROMPT_RAW" in
    /*) REQ_COMMAND=$(printf '%s' "$PROMPT_RAW" | sed -e '1!d' -e 's/[[:space:]].*$//' -e 's/^\(.\{1,64\}\).*/\1/')
        REQ_BODY=$(printf '%s' "$PROMPT_RAW" | sed -e '1s/^[^[:space:]]*[[:space:]]*//') ;;
    *)  REQ_COMMAND="(typed)"
        REQ_BODY="$PROMPT_RAW" ;;
  esac
  # Strip system-reminder blocks from the stored body for the same reason the predicate
  # above strips them: they are harness injection, not operator prose. Everything else --
  # newlines, punctuation, casing -- is preserved byte-for-byte, because the whole value of
  # this record is that it was not paraphrased.
  REQ_BODY=$(printf '%s' "$REQ_BODY" | sed -e "$REMINDER_STRIP")
  if [ -n "$(printf '%s' "$REQ_BODY" | tr -d '[:space:]')" ]; then
    mkdir -p "$LOG_DIR"
    # Of two hooks that find no file, the one that creates it writes the header, and it appends: a truncating write here
    # could take the other hook's entry with it.
    if [ ! -e "$REQUESTS_FILE" ] && ( set -C; : > "$REQUESTS_FILE" ) 2>/dev/null; then
      cat >> "$REQUESTS_FILE" <<'EOF'
# Operator Requests

Every message an operator sent, recorded by the UserPromptSubmit hook BEFORE any agent read
it. Append-only. Written by `ai-dlc-pause.sh`; no agent may edit or reorder it.

This file exists because `user_request_verbatim` in the pipeline snapshot is the LEAD's
account of what was asked, and a lead that misremembers the ask produces a snapshot nothing
can contradict. This is the record that can.

`body` is what the operator composed, with any leading slash-command token moved to
`command`. That split is what makes an entry CITABLE: the harness hands the hook the raw
typed text, while the session transcript stores the same message as an envelope holding only
the argument body. Verify any entry with:

    validate-steering-budget.sh --dir <transcript-dir> --cite "<a phrase from body>"

Rotation: none, ever. The filename ends `-history.md` so the artifact-budget validator
treats it as an archive (Rule 25(a)): growth is free, and nothing may trim it.

---

EOF
    fi
    REQ_SHA=$(printf '%s' "$REQ_BODY" | { shasum -a 256 2>/dev/null || sha256sum; } | cut -d' ' -f1)
    # PENDING DECISION (route A). Exactly one open DECIDED_AUTONOMOUSLY recommendation entry in
    # docs/escalations/pending.md names a DP token: the reply is the answer to it, and the entry
    # below records which one. A message that NAMES open DP ids answers those, however many are open and in
    # either letter case: one line each. Naming none, only entries with no `**Proceeded:**` line count, and several record nothing: a
    # decision the lead already proceeded on takes a reply that names it, never an unrelated one. The pause flag
    # is untouched.
    # An entry QUOTED in the message names its ids in someone else's words: when the operator's own lines name an open id,
    # only those are recorded. `timed-decision.sh own-words` alone says which lines are quoted; it is started only for a
    # body that holds an entry's hash line, and without a whole answer from it the entire body is matched.
    REQ_DP=""
    if [ -r "${PROJECT_DIR}/docs/escalations/pending.md" ]; then
      _dp_ws=$' \t\r'; _dp_re='^DP-[0-9]+-[0-9]+$'; _dp_win=$'**Veto window:** open \342\200\224 '
      _dp_tok=""; _dp_st=0; _dp_src=0; _dp_n=0; _dp_last=""; _dp_end=0; _dp_named=""; _dp_pr=0
      _dp_own=""; _dp_mine=""
      case $'\n'"$REQ_BODY" in *$'\n- SHA256: '*)
        for _dp_l in "${PROJECT_DIR}/scripts/ai-dlc/timed-decision.sh" "${PROJECT_DIR}/core/scripts/timed-decision.sh"; do
          [ -f "$_dp_l" ] || continue
          _dp_v="$(bash "$_dp_l" own-words "$REQUESTS_FILE" "${LOG_DIR}/operator-answers-history.md" 2>/dev/null <<<"$REQ_BODY")" || _dp_v=""
          case "$_dp_v" in *$'\nZ')
            while IFS= read -r _dp_l; do case "$_dp_l" in 'B '*) _dp_own="${_dp_own}${_dp_l#B }"$'\n' ;; esac; done <<<"$_dp_v" ;;
          esac
          break
        done ;;
      esac
      while :; do
        IFS= read -r _dp_l || { [ -n "$_dp_l" ] || _dp_end=1; }
        if [ "$_dp_end" = 1 ] || [[ $_dp_l == '## '* ]]; then
          if [ -n "$_dp_tok" ] && [ "$_dp_st" = 1 ] && [ "$_dp_src" = 1 ]; then
            [ "$_dp_pr" = 1 ] || { _dp_n=$((_dp_n + 1)); _dp_last="$_dp_tok"; }
            shopt -s nocasematch
            if [[ $REQ_BODY =~ (^|[^A-Za-z0-9_.-])${_dp_tok}($|[^0-9]) ]]; then _dp_named="${_dp_named}- Pending decision: ${_dp_tok}"$'\n'; fi
            if [[ $_dp_own =~ (^|[^A-Za-z0-9_.-])${_dp_tok}($|[^0-9]) ]]; then _dp_mine="${_dp_mine}- Pending decision: ${_dp_tok}"$'\n'; fi
            shopt -u nocasematch
          fi
          _dp_tok=""; _dp_st=0; _dp_src=0; _dp_pr=0
          [ "$_dp_end" = 1 ] && break
          continue
        fi
        _dp_v="${_dp_l%"${_dp_l##*[!$_dp_ws]}"}"
        [ "$_dp_v" = '**Status:** DECIDED_AUTONOMOUSLY' ] && _dp_st=1
        [[ $_dp_v == '**Proceeded:**'* ]] && _dp_pr=1
        [[ $_dp_v == '**Decision/Question:** source: recommendation'* ]] && _dp_src=1
        if [[ $_dp_v == "${_dp_win}DP-"* ]]; then
          _dp_t="${_dp_v:${#_dp_win}}"
          [[ $_dp_t =~ $_dp_re ]] && _dp_tok="$_dp_t"
        fi
      done < "${PROJECT_DIR}/docs/escalations/pending.md" 2>/dev/null
      # `/ai-dlc resume` and `/ai-dlc handoff` start or end a session: they answer no decision.
      case "${REQ_COMMAND}:$(printf '%s' "$REQ_BODY" | tr -d '[:space:]' | tr '[:upper:]' '[:lower:]')" in /*:resume|/*:handoff) _dp_n=0 ;; esac
      if [ -n "$_dp_mine" ]; then REQ_DP="$_dp_mine"
      elif [ -n "$_dp_named" ]; then REQ_DP="$_dp_named"
      elif [ "$_dp_n" = 1 ]; then REQ_DP="- Pending decision: ${_dp_last}"$'\n'; fi
    fi
    # ONE APPEND PER ENTRY: two hooks running at once would interleave the lines of an entry written piece by piece. `cat`
    # hands the kernel what it has read in one write; bash's own printf splits a string past about 1 KB.
    REQ_ENTRY="## ${TIMESTAMP} -- ${REQ_COMMAND}
- Session: ${SESSION_ID}
- Bytes: $(printf '%s' "$REQ_BODY" | wc -c | tr -d '[:space:]')
- SHA256: ${REQ_SHA}
${REQ_DP}
\`\`\`text
${REQ_BODY}
\`\`\`
"
    cat >> "$REQUESTS_FILE" <<<"$REQ_ENTRY"
  fi
fi

# -----------------------------------------------------------------------------
# Skip if no active pipeline
# -----------------------------------------------------------------------------
if [ ! -f "$SNAPSHOT_FILE" ]; then
  # No snapshot means no active pipeline. Don't create flag.
  # This covers the /ai-dlc invocation case: first message, no snapshot
  # yet, skip. Claude starts the pipeline. By the time snapshot exists,
  # we're in autonomous mode. The capture above has already run -- it is
  # deliberately NOT gated on the pipeline being live.
  exit 0
fi
# Seed the log header if this is the first write. Both the skip path and the pause path
# call this: whichever event lands first, the legend that explains it must already be there.
seed_log_header() {
  mkdir -p "$LOG_DIR"
  # Only the hook that creates the log writes the header, and it appends: a truncating write here took another hook's row.
  { [ ! -e "$LOG_FILE" ] && ( set -C; : > "$LOG_FILE" ) 2>/dev/null; } || return 0
  cat >> "$LOG_FILE" <<'EOF'
# Pipeline Flow Log

Records pipeline-level events: user pauses, Rule 3 enforcement, operator
acknowledgement denials, and rapid-fire stall detection. Generated by AI/DLC
hook scripts. Rotated per sprint at retro close (Rule 25(c)).

Event types:

- `USER_PAUSE`: the operator steered and the pipeline paused via flag file. TWO
  channels raise it and the entry's `Channel:` line names which: a typed message
  (UserPromptSubmit), or an AskUserQuestion answer carrying handoff intent. The
  second raises no UserPromptSubmit at all, so before it was routed a handoff
  asked for that way produced no USER_PAUSE, no flag, and no record that the
  operator had spoken
- `PAUSE_SKIPPED`: a UserPromptSubmit carried no operator prose, so no pause
  flag was created. The harness raises the event identically for a completed
  background task and for a human typing; this records the ones that were not
  a human (or a human typing in a session that is not the lead: a non-ai-dlc
  session, or a brand-new session whose transcript is not written yet), so a
  pause that never happened is distinguishable from one the lead already
  cleared
- `BLOCKED`: Stop event blocked; Rule 3 enforcement forced continue
- `ALLOWED_BY_PAUSE`: Stop event allowed because pause flag exists
- `PAUSE_QUESTION_IN_PROSE`: the pause flag was UP, the last line of the lead's
  reply was a question, and the turn carried no `AskUserQuestion`. The stop was
  allowed either way; the operator got one pointer line. A Rule 11(a) ambiguity
  question belongs in the tool, so a nonzero count is decisions the operator was
  asked for in prose and may never have seen — but the Production Validation
  Checkpoint is asked in prose by design and lands here too. Read each one before counting it as a miss.
  The same predicate on the flag-DOWN side does NOT raise its own event: the
  verdict there is `BLOCKED`, and those rows carry `- Question in prose: yes`
- `ACK_DENIED`: a pipeline-advancing tool call was DENIED because an operator
  message was outstanding and unacknowledged (Rule 29). A nonzero count means
  the lead tried to execute straight through a waiting human and the hook --
  not the lead's judgment -- is what stopped it. Investigate each one.
- `ACK_TEAMMATE_WRITE`: the pause flag was up and a DISPATCHED TEAMMATE's
  write under _bmad-output/ was let through, so an in-flight artifact is not
  left half-amended. Its dispatches are still denied. The row names the agent
  and the file; it is not a denial and is not counted as one
- `BACKOFF`: rapid-fire stop attempts detected; stall confirmed. A block
  continues the stall run when NO tool call came between it and the previous
  block, at any spacing, or when it came within 30s of it; only a tool call
  AND 30s start a new run. The hook releases once the run passes 3 blocks, or
  CLAUDE_CODE_STOP_HOOK_BLOCK_CAP when that is lower, so it lets go before
  the harness's own block cap ends the turn
- `ESCALATION_UNDELIVERED`: a SendMessage returned `success:false`, so an
  operator-bound message was never delivered. The harness does NOT mark these
  as tool errors, which is why they fell through silently; a nonzero count
  means an escalation the lead believed it had sent did not arrive. Read the
  recorded target -- a failure to reach `parent` is subagent routing, not an
  operator escalation. A failure to reach `lead` is a teammate using a role
  name as an address; a teammate reaches the lead with `to: "main"`

Retro reviews this log to assess pipeline flow:

- High USER_PAUSE counts mean the user intervened often (normal for
  interactive sprints, concerning if unexpected)
- High PAUSE_SKIPPED counts are normal in a sprint with heavy background
  dispatch; a SUDDEN change in the USER_PAUSE:PAUSE_SKIPPED ratio is the
  signal worth reading
- High BLOCKED counts mean Rule 3 enforcement is doing work; without
  the hook the pipeline would have stalled
- BACKOFF entries indicate the pipeline actually got stuck and the
  hook exhausted its retry budget. Investigate the transcript around
  each BACKOFF to find the upstream cause.

Counting entries: one event is one `## <timestamp> -- <EVENT>` line. Count with
`grep -c '^## .*-- <EVENT>'`. A bare `grep -c <EVENT>` also matches this header,
which mentions every event name, so it over-reports — and the inflated number is
plausible enough that nothing about the result signals it counted documentation.

---

EOF
}

if [ -z "$PROMPT_STRIPPED" ]; then
  # A SILENT skip is the same defect one layer down: a pause that never happened reads
  # exactly like a pause the lead already cleared, and nothing would record which.
  seed_log_header
  # THE TWO SKIP REASONS ARE NAMED SEPARATELY, because they have different remedies and
  # a reader counting PAUSE_SKIPPED cannot otherwise tell "quiet sprint" from "the
  # harness-origin declaration went missing and every prompt is being treated as prose".
  # Every row of this log is built whole and appended by one `cat`, as the operator record's entries are.
  LOG_ROW="## ${TIMESTAMP} -- PAUSE_SKIPPED
- Session: ${SESSION_ID}
"
  if [ "${HARNESS_ORIGIN:-0}" = "1" ]; then
    LOG_ROW="${LOG_ROW}- Reason: prompt was raised by the harness, not the operator (matched a prefix in schemas/harness-origin.json)
- Preview: ${PROMPT_PREVIEW}
"
  else
    LOG_ROW="${LOG_ROW}- Reason: UserPromptSubmit carried no operator prose (empty after stripping system-reminders)
"
  fi
  if [ -z "$HARNESS_ORIGIN_SCHEMA" ]; then
    LOG_ROW="${LOG_ROW}- HARNESS_ORIGIN_UNRESOLVED: schemas/harness-origin.json was not found, so no prompt could be
  classified as harness-raised this run. Every prompt was treated as operator prose, which is the
  safe direction and the wrong answer. Reinstall ai-dlc.
"
  fi
  cat >> "$LOG_FILE" <<<"$LOG_ROW"
  exit 0
fi

# -----------------------------------------------------------------------------
# A prompt typed in a session that is NOT an /ai-dlc session does not pause the lead
# -----------------------------------------------------------------------------
# WHY. The flag is project-wide, and this hook raised it for operator prose typed in ANY
# session of the project once a snapshot existed. A message typed into a second window paused
# the lead, whose next six dispatches Rule 29 then denied although nobody had steered it. The
# typing session's id was logged and compared with nothing.
#
# STATELESS, ON PURPOSE. The question is asked of the TYPING session's own transcript: did it
# invoke /ai-dlc? A recorded "lead id" was built first and rejected -- it missed the lead that
# activated through a `Skill(ai-dlc)` tool_use rather than a typed command, and a stale id
# silently stopped a NEW lead from pausing. A test that stores nothing cannot go stale, and a
# `/clear` + `/ai-dlc resume` in a new session carries its own marker.
#
# THE MARKER IS ai-dlc-acknowledge.sh's (its LAST_SKILL scan): the harness's typed-command user
# record, or a structural Skill tool_use, never a mention. Last marker wins. A session whose
# last marker is `ai-dlc-update` is the UPDATER, not a lead, and does not pause the pipeline
# either -- acknowledge.sh already treats it as outside Rule 29. The CURRENT prompt is newer
# than anything the transcript holds, so a typed `/ai-dlc` or `/ai-dlc-update` decides by
# itself, exactly as acknowledge.sh lets the current Skill payload override its scan.
#
# WITH NO MARKER, THE HARNESS'S `invoked_skills` ATTACHMENT DECIDES: a lead continued after a
# compaction in a new transcript carries the ai-dlc skill there, anywhere in the list, and no
# marker. ai-dlc-continue.sh carries the same INVOKED line (I126 holds its four copies equal) and
# blocks that lead's Stop, so a session it reads as a lead and this hook does not could not be paused by its operator.
#
# ONE ABSENT-FILE CASE SKIPS: a transcript_path naming a file that does not exist yet, in a
# directory that does. The harness writes a new session's transcript AFTER its first
# UserPromptSubmit, so that first prompt can carry no marker and is not a lead's steer
# (a typed /ai-dlc is decided above, from the prompt itself). Logged with its own Reason.
#
# THE DEFAULT PAUSES, and that is the safe direction: no transcript_path, a transcript
# directory that is absent, or a transcript that cannot be read, keeps today's behaviour, so a
# lost signal never lets the lead's own operator through unpaused. The request is already captured above in full whatever session typed it --
# Check 33 and user_request_cite depend on that record being complete; only the flag changes.
# Logged as PAUSE_SKIPPED with its own Reason line, so no USER_PAUSE reader
# (ai-dlc-handoff-pending.sh keys on that heading) sees it.
SESSION_SKILL=""
case "$PROMPT_RAW" in
  /ai-dlc-update|/ai-dlc-update[[:space:]]*) SESSION_SKILL="ai-dlc-update" ;;
  /ai-dlc|/ai-dlc[[:space:]]*)               SESSION_SKILL="ai-dlc" ;;
esac
if [ -z "$SESSION_SKILL" ]; then
  if [ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ]; then
    # >>> I126 SESSION-MARKER SCAN: the next line, byte-identical in every bound hook >>>
    LAST_SKILL=$(grep -av '^{"type":"api-request-blob"' "$TRANSCRIPT" 2>/dev/null | grep -aoE '"role":"user","content":"<command-message>ai-dlc(-update)?</command-message>\\n<command-name>/ai-dlc(-update)?</command-name>|"name":"Skill","input":\{"skill":"ai-dlc(-update)?"')
    case "$LAST_SKILL" in
      *'/ai-dlc-update</command-name>'|*'"skill":"ai-dlc-update"') SESSION_SKILL="ai-dlc-update" ;;
      *'/ai-dlc</command-name>'|*'"skill":"ai-dlc"')               SESSION_SKILL="ai-dlc" ;;
      *)
        SESSION_SKILL="none"
        INVOKED=$(grep -av '^{"type":"api-request-blob"' "$TRANSCRIPT" 2>/dev/null | grep -acE '"type":"invoked_skills".*\{"name":"ai-dlc","path":"') || INVOKED=0
        if [ "$INVOKED" -gt 0 ]; then SESSION_SKILL="ai-dlc"; fi ;;
    esac
  elif [ -n "$TRANSCRIPT" ] && [ ! -e "$TRANSCRIPT" ] && [ -d "$(dirname "$TRANSCRIPT")" ]; then
    SESSION_SKILL="new-session"
  else
    SESSION_SKILL="unknown"
  fi
fi
case "$SESSION_SKILL" in
  new-session)
    seed_log_header
    LOG_ROW="## ${TIMESTAMP} -- PAUSE_SKIPPED
- Session: ${SESSION_ID}
- Reason: operator prose typed in a new session whose transcript is not written yet (the harness writes it after the first prompt, so no /ai-dlc marker can exist); captured in operator-requests-history.md, no pause
- Preview: ${PROMPT_PREVIEW}
"
    cat >> "$LOG_FILE" <<<"$LOG_ROW"
    exit 0 ;;
esac
case "$SESSION_SKILL" in
  none|ai-dlc-update)
    seed_log_header
    LOG_ROW="## ${TIMESTAMP} -- PAUSE_SKIPPED
- Session: ${SESSION_ID}
- Reason: operator prose typed in a session that is not an /ai-dlc session (its transcript's last ai-dlc marker: ${SESSION_SKILL}); captured in operator-requests-history.md, no pause
- Preview: ${PROMPT_PREVIEW}
"
    cat >> "$LOG_FILE" <<<"$LOG_ROW"
    exit 0 ;;
esac

# -----------------------------------------------------------------------------
# Pipeline is active. Create pause flag.
# -----------------------------------------------------------------------------
mkdir -p "$LOG_DIR"
touch "$PAUSE_FLAG"

# -----------------------------------------------------------------------------
# Log the pause event
# -----------------------------------------------------------------------------
seed_log_header

# NAMED, not implied by which hook wrote it. USER_PAUSE now has two producers and the
# log is read by retro.md long after both are out of context; "which channel" is the
# first question a nonzero count raises and the entry is the only thing that can answer.
LOG_ROW="## ${TIMESTAMP} -- USER_PAUSE
- Session: ${SESSION_ID}
- Channel: UserPromptSubmit (typed message)
- Prompt (first 120 chars): ${PROMPT_PREVIEW}
"
# Emitted on THIS path too, not only on the skip path. A missing declaration produces
# pauses, not skips -- so a note that appeared only where nothing was skipped would be
# absent from every run where the condition actually cost something.
if [ -z "$HARNESS_ORIGIN_SCHEMA" ]; then
  LOG_ROW="${LOG_ROW}- HARNESS_ORIGIN_UNRESOLVED: schemas/harness-origin.json was not found, so this pause may have been
  raised by the harness rather than the operator and nothing could tell. Reinstall ai-dlc.
"
fi
# Same shape, same reason: a note INSIDE an existing event rather than a new event type,
# because a new type would have to be added to the legend every log-seeding hook carries.
if [ -z "$PAUSE_ROUTING_SCHEMA" ]; then
  LOG_ROW="${LOG_ROW}- PAUSE_ROUTING_UNRESOLVED: schemas/pause-routing.json was not found, so this pause was recorded
  but the lead was given NO branch instruction with it. Reinstall ai-dlc.
"
fi
cat >> "$LOG_FILE" <<<"$LOG_ROW"

# -----------------------------------------------------------------------------
# Inject context so the lead knows about the pause
# -----------------------------------------------------------------------------
# This fires on every user message during an active pipeline. Keep it
# concise -- the lead sees this as additionalContext before processing
# the user's message.
#
# Assembled from the declaration, never written here: this hook's own preamble plus the
# branch text it shares with ai-dlc-answer-capture.sh. An unresolved declaration emits
# nothing rather than a partial instruction -- the pause itself already happened, the
# PAUSE_ROUTING_UNRESOLVED note is already in the log, and half a branch list is worse
# than none.
[ -n "$PAUSE_ROUTING_SCHEMA" ] || exit 0
CONTEXT="$(jq -rj '(.prompt_pause_preamble // "") + (.pause_branch_text // "")' "$PAUSE_ROUTING_SCHEMA" 2>/dev/null)"
[ -n "$CONTEXT" ] || exit 0

# PROVENANCE MARKER -- PC-S306-UNSOLICITED-CONTEXT-HAS-NO-PROVENANCE-SIGNAL. The
# library is a SIBLING in both layouts (core/hooks/, .claude/hooks/), so this is a
# same-directory read and never a walk up from a resolved path. Fail-open: a hook
# that cannot mark its output still emits it.
_AI_DLC_PROV="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-context-provenance.sh"
if [ -r "$_AI_DLC_PROV" ]; then . "$_AI_DLC_PROV"
else ai_dlc_provenance_wrap() { printf %s "${3:-}"; }; fi
CONTEXT="$(ai_dlc_provenance_wrap ai-dlc-pause UserPromptSubmit "$CONTEXT")"

jq -n \
  --arg context "$CONTEXT" \
  '{
    hookSpecificOutput: {
      hookEventName: "UserPromptSubmit",
      additionalContext: $context
    }
  }'

exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
hkpause_main "$@"
