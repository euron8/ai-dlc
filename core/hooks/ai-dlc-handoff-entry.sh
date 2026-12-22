#!/bin/bash
#
# AI/DLC handoff entry marker
#
# PostToolUse on `Read`. When the lead reads steps/handoff.md it is inside the handoff
# procedure, and this records that fact on disk so a compaction landing on any turn of the
# five steps can be routed back to the same file. `ai-dlc-recover.sh` reads the marker
# through ai-dlc-handoff-pending.sh; steps/handoff.md removes it at step 5.
#
# WHY A HOOK AND NOT THE STEP FILE. The step file was the first cut: an instruction to
# `touch` the marker before step 1. It was wrong twice over. schemas/pipeline-state-paths.json
# classifies "every top-level entry the shipped MACHINERY constructs", and its `producer`
# field is explicitly "a shipped file that CONSTRUCTS this path on a non-comment line" -- a
# file that only tells a lead to construct it does not satisfy I95, which failed the push and
# was right to. And the defect this whole change exists for is a lead that did not execute the
# handoff procedure at all, so a marker whose only writer is that same procedure is absent in
# precisely the case that motivated it. The consumer's own filing said so in its One limit:
# the fix needs "a mechanical marker a hook can check, not just prose".
#
# NEVER BLOCKS, AND IS NOT A GATE. PostToolUse runs after the call has returned; the Read has
# already happened. Every path exits 0, including every failure path -- a marker hook that
# could fail a tool call would make the pipeline's ability to read a step file depend on its
# ability to write a file.
#
# AND IT IS NOT EVERY READ OF THAT FILE. A compaction's recovery MANDATES a Read of the step
# file and points that mandate here whenever a handoff is already pending, so arming on the
# path alone wrote the marker from a Read the machinery compelled. The suppression is sited at
# the arming decision below, keyed on the SATISFACTION BREADCRUMB `ai-dlc-recover-gate.sh`
# writes on the call that discharges the second mandate -- not on the in-flight marker, which
# that gate has already deleted by the time this PostToolUse hook runs.
#
# LEAD ONLY. The marker is project-wide, so it is written from the LEAD's Read and never from a
# dispatched teammate's, the same lead-only binding `ai-dlc-recover-gate.sh` carries. The
# discriminator is the payload's `agent_id`; the reasoning is at the exit below.
#
# THE MATCH IS ON THE BASENAME UNDER A steps/ PARENT, not on a whole path. The same file lives
# at .claude/skills/ai-dlc/steps/handoff.md on a consumer and core/skills/ai-dlc/steps/handoff.md
# in the distribution, and a lead may read it through either spelling or through a relative
# path. Anchoring on the two path segments matches every layout without matching a consumer's
# own unrelated `handoff.md` somewhere else in the tree.
#
# WHY NOT ALSO REMOVE IT HERE. The marker means "inside the procedure", and this hook cannot
# see the procedure END -- step 5 is a Bash call, not a Read. steps/handoff.md removes it,
# beside the pause flag, where the procedure knows it has finished. A stale marker with the
# pause flag already gone is inert: ai_dlc_handoff_pending requires the flag first.
#
# IT ALSO CLOSES A GATE THE LEAD WALKED OUT OF. `.gate-checkpoint/OPEN` is removed only by
# `gate-checkpoint.sh close`, a duty carried by the gate file's prose alone, and the marker that
# stands after a lead moves on is resumed by the next compaction and silently overwritten by the
# next `open`. The next step's entry is the one act that marks the leave, and this is the hook that
# already sees step Reads, so it is sited here rather than in a new hook. It CLOSES and never
# refuses: `ai-dlc-recover-gate.sh` forces a whole Read of the snapshot's step after every
# compaction, and a refusing entry would deadlock against that mandate in exactly the case the lead
# compacted -- 3 of 43 compactions measured inside a live gate forced a Read of ANOTHER step, the
# lead returning to the unfinished gate within 5 s to 15 min each time.
#
# The rule, over the step basename `x` under `skills/ai-dlc(-update)?/steps/` (the regex is
# ai-dlc-recover.sh's, byte for byte):
#   - `gate-validation`, `_*`, `route` and `handoff` are EXCLUDED: they never leave a gate and never
#     record a step. `route` is read first on every `/ai-dlc` invocation, resume included, so a
#     close on it would close a live gate because the lead resumed; `handoff` is the pause
#     procedure, taken mid-gate (2 of the 7 measured leaves went to it, and one of those gates was
#     recorded in later in the same session and closed deliberately by a later session).
#   - WHOLE means no `limit` key, and an `offset` that is absent, or 1 unless the response proves it
#     partial (numeric startLine, numLines and totalLines, startLine + numLines < totalLines):
#     recover-gate rewrites a whole Read of these files to `offset: 1`, this hook sees the rewritten
#     input, and a long file can come back in part. A chunk is WHOLE too when it completes this session's read-intent record for the path (the guard above):
#     the record is armed by a whole Read attempt or by the lead's executed chunk of the step starting
#     at line 1 (THE CHUNK ARM below), and only EXECUTED Reads are credited into it,
#     since a denied Read never reaches PostToolUse and a tool_response without numeric
#     startLine/numLines/totalLines (an error) is skipped, and so is a Read that arrives with neither
#     offset nor limit (THE UNREWRITTEN READ below). A teammate's record never counts (LEAD ONLY).
#     Every write of STEP removes the session's lead records of the OTHER step files, so only a
#     record armed since the lead's last recorded position can complete.
#   - With no gate open, a Read of a non-excluded step records `.gate-checkpoint/STEP` =
#     `<x><TAB><session_id>` -- the step entered, and the session that entered it -- but only when
#     `.gate-checkpoint/` already exists: a plain Read never creates pipeline state. So a tree's
#     FIRST gate has no STEP and is not closed here; `open` creates the directory, and every later
#     gate is covered. That is a degrade to the prior behaviour, not a refusal.
#   - With a gate open, a WHOLE Read of STEP's own step rebinds STEP to the reading session, and a
#     WHOLE Read of another non-excluded step BY STEP'S SESSION runs `gate-checkpoint.sh close` at
#     the OPEN nonce. Only after that close succeeds does it write `.gate-checkpoint/LEFT` =
#     `<nonce><TAB><x><TAB><the gate's own step, STEP's>` -- a record of the event, never of intent;
#     the field order is gate-checkpoint.sh's, whose re-open puts STEP back on that third field so the
#     lead's next whole Read of the gate's own step is not read as another leave -- and print ONE
#     additionalContext object saying `record` or `done` at that nonce re-opens the gate.
#   - THE SESSION BINDING IS NOT A CONCURRENCY GUARD. After a handoff mid-gate the next session's
#     first whole Read of the snapshot's next step carries no recovery breadcrumb, because the
#     recovery gate arms only on a compaction; without the binding that Read would close the
#     paused, live gate. It also keeps another lead session on the same tree from closing this
#     session's gate. A session that resumes the gate rebinds it by reading the gate's own step.
#   - A FORCED READ IS NOT AN ENTRY. When the satisfaction breadcrumb names `x`, the Read -- of any
#     shape -- with a gate open only rebinds STEP's session; with none open it records STEP for a
#     non-excluded `x` as any entry does, since it is the lead's position and a STEP left naming an
#     older step would turn the next gate's re-read of its own step into a leave. For a non-handoff
#     `x` it consumes the breadcrumb so
#     a later genuine Read of `x` is a real entry (for handoff.md the block further down stays the
#     one consumer). It also removes this session's read-intent record of `x`:
#     a Resume table can narrow the mandate, so the breadcrumb can fall on a chunk before the end,
#     and the lead's later chunks must not complete that record into a leave. A later whole Read
#     attempt of `x` re-arms it. The breadcrumb is read where its one writer puts it, under the state dir
#     (recover-gate resolves AI_DLC_STATE_DIR as this hook does).
#     A breadcrumb naming another step stays until the next recovery clears it; after a forced
#     exemption a forgotten close stands until the lead's next genuine whole Read of another step.
# Replayed over 160 lead and 6207 subagent transcripts in time order this rule made one close, 3 s
# before that lead's own close, and none inside a window where the gate was still being worked; the
# same replay with the forced-Read exemption removed made five, four of them inside worked windows.
# Anything unreadable -- no session id, no STEP, no OPEN, no checkpoint script -- does nothing.
#
# INSTALL
#   .claude/settings.json:
#     "PostToolUse": [{ "matcher": "Read",
#       "hooks": [{ "type": "command",
#                   "command": "$CLAUDE_PROJECT_DIR/.claude/hooks/ai-dlc-handoff-entry.sh" }] }]

hed_main() {
set -u

PROJECT_DIR="${CLAUDE_PROJECT_DIR:-.}"
STATE_DIR="${PROJECT_DIR}/${AI_DLC_STATE_DIR:-_bmad-output}"

INPUT="$(cat 2>/dev/null || true)"
[ -n "$INPUT" ] || exit 0
command -v jq >/dev/null 2>&1 || exit 0

# One jq for the tool name, the read-intent guard's keys (session, agent) and whether the Read
# arrived with neither offset nor limit.
_hd="$(printf '%s' "$INPUT" | jq -r '(.tool_name // "" | tostring), (.session_id // "" | tostring), (.agent_id // "" | tostring),
  (.tool_input | if type == "object" and .offset == null and .limit == null then "bare" else "ranged" end)' 2>/dev/null)"
TOOL=""; _ri_sid=""; _ri_aid=""; _ri_shape=""
{ IFS= read -r TOOL; IFS= read -r _ri_sid; IFS= read -r _ri_aid; IFS= read -r _ri_shape; } <<<"$_hd"
[ "$TOOL" = "Read" ] || exit 0

FPATH="$(printf '%s' "$INPUT" | jq -r '.tool_input.file_path // empty' 2>/dev/null)"
[ -n "$FPATH" ] || exit 0

# THE READ-INTENT GUARD, PostToolUse half. context-mode denies a native Read with neither offset
# nor limit of a file over its size cap, and that deny cannot be pre-empted (PreToolUse hooks run
# in parallel; deny wins). What it leaves is a reader that retries with ONE bounded chunk and then
# acts on a partial file. The ARM is `ai-dlc-recover-gate.sh`'s (PreToolUse `*`, header: THE
# READ-INTENT ARM): every whole Read of a protected path (ai-dlc-protected-set.sh) writes a
# per-session, per-agent record. Here each Read of a path holding a record merges its line range
# into it, deletes it once lines are covered contiguously from 1 to totalLines-1 (totalLines may
# count one trailing empty line), and otherwise adds one additionalContext line naming the next
# offset. A successful whole Read, which arrives here with offset 1, covers itself and clears its
# own record.
# Records: ${STATE_DIR}/.read-intent/<session>__<agent|lead>__<normalized path, sanitised>.
# Every failure is silent: no library, no session, no record, no tool_response fields.
_ri_sid="${_ri_sid//[^A-Za-z0-9._-]/_}"
_ri_aid="${_ri_aid//[^A-Za-z0-9._-]/_}"
_ri_pfx="${_ri_sid}__${_ri_aid:-lead}__"
_ri_dir="${STATE_DIR}/.read-intent"
_ri_lib() {
  local _l
  _l="${BASH_SOURCE[0]:-$0}"; case "$_l" in */*) _l="${_l%/*}/ai-dlc-protected-set.sh" ;; *) _l=./ai-dlc-protected-set.sh ;; esac
  [ -r "$_l" ] || return 1
  # The layer comes from recover-gate's cached copy when its directory exists, so a Read of an
  # ordinary source file forks no jq for it.
  AI_DLC_PSET_LAZY=1
  . "$_l" 2>/dev/null || return 1
  if [ -d "$_ri_dir" ] && declare -F ps_load_ext_cached >/dev/null; then ps_load_ext_cached "$_ri_dir" 2>/dev/null
  else ps_load_ext 2>/dev/null; fi
  command -v normalize >/dev/null 2>&1
}

# PostToolUse: the hint, computed here and printed with any gate-close note as ONE object below.
_ri_hint=""
# _ri_done: this call's executed chunk completed a read-intent record (the gate-leave block reads it as WHOLE).
_ri_done=0
# THE UNREWRITTEN READ. recover-gate gives every whole Read of an in-scope file `offset: 1`, so one
# that still arrives with neither offset nor limit was not rewritten, and context-mode may have
# replaced its result with a stub. This hook is handed the original response and cannot see which, so
# the Read is not merged as coverage, its record stays, and one line tells the reader to read again.
_ri_bare=0
if [ "$_ri_shape" = bare ] && _ri_lib && declare -F is_whole_read_norm >/dev/null; then
  normalize_to "$FPATH"
  if is_whole_read_norm "$_PS_N" "$FPATH"; then
    _ri_bare=1
    _ri_hint="AI/DLC: this Read of ${FPATH} carried no offset, so its result may be a short context-mode stub and not the file. Read it again with offset=1 before relying on it."
  fi
fi
# THE CHUNK ARM. The lead's executed bounded Read of a non-excluded step file (header: the rule) that
# starts at line 1 arms the same record recover-gate's arm writes, marked `armed=chunk`, so a lead
# that only ever reads a step in chunks completes a record too. A chunk-armed record carries no hint.
# The arm runs before the merge below, so its own range is merged, and before the gate-leave block, so
# a forced Read still removes it. It forks only on such a step chunk. Not armed while a recovery's
# marker names the file: that stage owns its coverage, as at recover-gate's arm.
case "$FPATH" in
  *skills/ai-dlc/steps/*.md|*skills/ai-dlc-update/steps/*.md)
    _ri_x="${FPATH##*/steps/}"; _ri_x="${_ri_x%.md}"
    case "$_ri_x" in
      */*|gate-validation|route|handoff|_*) ;;
      *)
        if [ -n "$_ri_sid" ] && [ -z "$_ri_aid" ] && [ -d "$STATE_DIR" ]; then
          case "$INPUT" in
            *'"offset"'*|*'"limit"'*)
              _ri_s1="$(printf '%s' "$INPUT" | jq -r '(.tool_response.file // .tool_response) as $f
                | if ($f | type) == "object" and ([$f.startLine, $f.numLines, $f.totalLines] | map(type == "number") | all)
                  then ($f.startLine | floor) else "" end' 2>/dev/null)"
              if [ "$_ri_s1" = 1 ] && _ri_lib; then
                _ri_n="$(normalize "$FPATH")"
                _ri_rec="${_ri_dir}/${_ri_pfx}${_ri_n//[^A-Za-z0-9._-]/_}"
                # Not armed while a recovery is in flight for this file: the marker's step_file or
                # snapshot_path names it (recover-gate's READ-INTENT ARM, same comparison).
                _ri_inf=0
                if [ -f "${STATE_DIR}/.recover-fired" ] && declare -F normalize_to >/dev/null; then
                  while IFS= read -r _ri_l; do
                    case "$_ri_l" in
                      snapshot_path=?*|step_file=?*)
                        normalize_to "${_ri_l#*=}"; _ri_v="$_PS_N"
                        case "$_ri_n" in "$_ri_v"|*/"$_ri_v") _ri_inf=1 ;; esac
                        case "$_ri_v" in */"$_ri_n") _ri_inf=1 ;; esac ;;
                    esac
                  done < "${STATE_DIR}/.recover-fired"
                fi
                if [ "$_ri_inf" = 0 ] && [ -n "$_ri_n" ] && [ ! -f "$_ri_rec" ]; then
                  { [ -d "$_ri_dir" ] || mkdir -p "$_ri_dir"; } 2>/dev/null \
                    && printf 'path=%s\narmed=chunk\n' "$_ri_n" > "$_ri_rec" 2>/dev/null
                fi
              fi ;;
          esac
        fi ;;
    esac ;;
esac
if [ "$_ri_bare" = 0 ] && [ -n "$_ri_sid" ] && [ -d "$_ri_dir" ]; then
  for _ri_f in "$_ri_dir/${_ri_pfx}"*; do
    [ -f "$_ri_f" ] || continue
    _ri_lib || break
    _ri_n="$(normalize "$FPATH")"
    _ri_rec="${_ri_dir}/${_ri_pfx}${_ri_n//[^A-Za-z0-9._-]/_}"
    [ -f "$_ri_rec" ] || break
    _ri_rr="$(printf '%s' "$INPUT" | jq -r '(.tool_response.file // .tool_response) as $f
      | if ($f | type) == "object" and ([$f.startLine, $f.numLines, $f.totalLines] | map(type == "number") | all)
        then "\($f.startLine | floor) \($f.numLines | floor) \($f.totalLines | floor)" else "" end' 2>/dev/null)"
    _ri_s=""; _ri_c=""; _ri_t=""
    read -r _ri_s _ri_c _ri_t <<<"$_ri_rr"
    [ -n "$_ri_t" ] || break
    _ri_rg=""; _ri_ck=0
    while IFS=' ' read -r _ri_a _ri_b; do
      [ "$_ri_a" = armed=chunk ] && _ri_ck=1
      case "$_ri_a$_ri_b" in ''|*[!0-9]*) continue ;; esac
      _ri_rg="${_ri_rg} ${_ri_a}-${_ri_b}"
    done < "$_ri_rec"
    [ "$_ri_c" -gt 0 ] && _ri_rg="${_ri_rg} ${_ri_s}-$((_ri_s + _ri_c - 1))"
    # Contiguous coverage from line 1: extend while any range starts at or before cov+1.
    _ri_cov=0; _ri_mv=1
    while [ "$_ri_mv" = 1 ]; do
      _ri_mv=0
      for _ri_x in $_ri_rg; do
        _ri_a="${_ri_x%-*}"; _ri_b="${_ri_x#*-}"
        if [ "$_ri_a" -le $((_ri_cov + 1)) ] && [ "$_ri_b" -gt "$_ri_cov" ]; then _ri_cov="$_ri_b"; _ri_mv=1; fi
      done
    done
    if [ "$_ri_cov" -ge $((_ri_t - 1)) ]; then
      _ri_done=1
      rm -f "$_ri_rec" 2>/dev/null || true
      break
    fi
    { printf 'path=%s\n' "$_ri_n"; [ "$_ri_ck" = 1 ] && printf 'armed=chunk\n'
      for _ri_x in $_ri_rg; do printf '%s %s\n' "${_ri_x%-*}" "${_ri_x#*-}"; done; } \
      > "${_ri_rec}.$$" 2>/dev/null && mv "${_ri_rec}.$$" "$_ri_rec" 2>/dev/null || rm -f "${_ri_rec}.$$" 2>/dev/null || true
    [ "$_ri_ck" = 1 ] && break
    # The limit fits one chunk of the file from the first uncovered line: chunk_of and CHUNK_CAP are
    # recover-gate's CHUNK_OF span, read with builtins (the one fork is chunk_of's awk). Unreadable:
    # the lines left, at most 2000.
    _ri_lim=$((_ri_t - _ri_cov)); [ "$_ri_lim" -le 2000 ] || _ri_lim=2000
    # The gate is a registered hook read here as text, never sourced: its name stays off the
    # directory line, which the library derivations (I13, hook-registration-join) read as a source.
    _ri_g="${BASH_SOURCE[0]:-$0}"; case "$_ri_g" in */*) _ri_g="${_ri_g%/*}" ;; *) _ri_g=. ;; esac
    _ri_g="${_ri_g}/ai-dlc-recover-gate.sh"
    if [ -r "$_ri_g" ] && [ -r "$FPATH" ]; then
      _ri_sp=""; _ri_in=0
      while IFS= read -r _ri_ln || [ -n "$_ri_ln" ]; do
        case "$_ri_ln" in '# CHUNK_OF_BEGIN') _ri_in=1; continue ;; '# CHUNK_OF_END') break ;; esac
        [ "$_ri_in" = 1 ] && _ri_sp="${_ri_sp}${_ri_ln}"$'\n'
      done < "$_ri_g"
      if [ -n "$_ri_sp" ] && eval "$_ri_sp" 2>/dev/null && declare -F chunk_of >/dev/null; then
        _ri_co=""; _ri_cl=""
        read -r _ri_co _ri_cl <<<"$(chunk_of "$FPATH" $((_ri_cov + 1)))"
        case "$_ri_cl" in ''|*[!0-9]*|0) ;; *) _ri_lim="$_ri_cl" ;; esac
      fi
    fi
    _ri_so="${_ri_rg# }"; _ri_so="${_ri_so// /, }"; [ -n "$_ri_so" ] || _ri_so="none"
    _ri_hint="AI/DLC: ${_ri_n} is ${_ri_t} lines; read so far ${_ri_so}. Your whole Read of it did not complete (refused for size, or truncated); continue with Read offset=$((_ri_cov + 1)) limit=${_ri_lim} until the end before relying on it."
    break
  done
fi

# THE PER-CALL BREADCRUMB. `ai-dlc-recover-gate.sh` writes `.recover-satisfied.<tool_use_id>` for every
# recovery-compelled Read of a handoff.md step file, so a chunk that is not the last one still
# suppresses the arming below. This call consumes only its OWN id's file; with no id, or no such
# file, it reads the shared `.recover-satisfied` as before, and failing that it arms.
_RS_TU="$(printf '%s' "$INPUT" | jq -r '.tool_use_id // empty' 2>/dev/null)"
_RS_TU="${_RS_TU//[^A-Za-z0-9_-]/}"
_RS_PC=""
[ -z "$_RS_TU" ] || _RS_PC="${STATE_DIR}/.recover-satisfied.${_RS_TU}"

# THE GATE-LEAVE CLOSE (header: "IT ALSO CLOSES A GATE"). Every path through it falls through to
# the handoff block below unchanged; it never exits.
_m1_msg=""
case "$FPATH" in
  *skills/ai-dlc*/steps/*.md)
    _m1="$(printf '%s' "$INPUT" | jq -r '(.agent_id // "" | tostring), (.session_id // "" | tostring),
      (if (.tool_input | has("limit")) then "S"
       elif (.tool_input | has("offset") | not) then "W"
       elif .tool_input.offset != 1 then "S"
       else (.tool_response | if type == "object" then (.file // .) else null end) as $f
         | if ($f | type) == "object" and ([$f.startLine, $f.numLines, $f.totalLines] | map(type == "number") | all)
              and ($f.startLine + $f.numLines < $f.totalLines) then "S" else "W" end
       end),
      ([(.tool_input.file_path // "") | tostring | capture("skills/ai-dlc(-update)?/steps/(?<s>[A-Za-z0-9_.-]+)\\.md$")][0].s // "")' 2>/dev/null)"
    _m1_aid=""; _m1_sid=""; _m1_shape=""; _m1_x=""
    { IFS= read -r _m1_aid; IFS= read -r _m1_sid; IFS= read -r _m1_shape; IFS= read -r _m1_x; } <<<"$_m1"
    # A chunk that completed this session's read-intent record is a WHOLE Read (header: WHOLE).
    [ "$_ri_done" = 1 ] && _m1_shape=W
    # LEAD ONLY, for the reason the exit further down gives: a teammate's Read is not the lead
    # entering a step, and must not consume the breadcrumb the lead's compelled Read still needs.
    # It empties the step rather than exiting, so for handoff.md the exit further down stays the
    # one that decides -- an exit here would shadow it and leave that exit with no subject.
    [ -z "$_m1_aid" ] || _m1_x=""
    _m1_dir="${STATE_DIR}/.gate-checkpoint"
    _m1_open=""; _m1_st=""; _m1_ss=""
    [ -f "${_m1_dir}/OPEN" ] && read -r _m1_open < "${_m1_dir}/OPEN" 2>/dev/null
    [ -f "${_m1_dir}/STEP" ] && IFS="$(printf '\t')" read -r _m1_st _m1_ss < "${_m1_dir}/STEP" 2>/dev/null
    # Forced Read: the breadcrumb under the state dir names this step.
    _m1_forced=0
    for _m1_rs in "$_RS_PC" "${STATE_DIR}/.recover-satisfied"; do
      [ -n "$_m1_x" ] && [ -n "$_m1_rs" ] && [ -f "$_m1_rs" ] || continue
      _m1_rsf="$(sed -n 's/^step_file=//p' "$_m1_rs" 2>/dev/null | head -1)"
      case "$_m1_rsf" in
        */steps/"$_m1_x".md|steps/"$_m1_x".md)
          _m1_forced=1
          [ "$_m1_x" = "handoff" ] || rm -f "$_m1_rs" 2>/dev/null || true
          break ;;
      esac
    done
    # _m1_w: the step STEP is to name for this session (empty: STEP is not written).
    _m1_close=0; _m1_w=""
    _m1_excl=0
    case "$_m1_x" in
      gate-validation|route|handoff|_*) _m1_excl=1 ;;
    esac
    if [ -z "$_m1_x" ] || [ -z "$_m1_sid" ] || [ ! -d "$_m1_dir" ]; then
      :
    elif [ "$_m1_forced" = 1 ]; then
      # The forced Read drops this path's read-intent record (header: A FORCED READ), so the lead's
      # later chunks of a narrowed mandate complete nothing.
      [ -n "${_ri_rec:-}" ] && [ -f "$_ri_rec" ] && { rm -f "$_ri_rec" 2>/dev/null || true; }
      # With a gate open: rebind only -- keep the step, take the session. With none open the forced
      # Read IS the lead's position, so it records STEP exactly as a genuine entry does (excluded
      # steps record nothing); a stale STEP would make the next gate's re-read of its own step a leave.
      if [ -n "$_m1_open" ]; then
        [ -n "$_m1_st" ] && _m1_w="$_m1_st"
      elif [ "$_m1_excl" = 0 ]; then
        _m1_w="$_m1_x"
      fi
    elif [ "$_m1_excl" = 1 ]; then
      :
    elif [ -z "$_m1_open" ]; then
      _m1_w="$_m1_x"
    elif [ -z "$_m1_st" ] || [ "$_m1_shape" != "W" ]; then
      :
    elif [ "$_m1_x" = "$_m1_st" ]; then
      _m1_w="$_m1_st"
    elif [ "$_m1_ss" = "$_m1_sid" ]; then
      _m1_close=1
    fi
    if [ "$_m1_close" = 1 ]; then
      # Located by the literal pair ai-dlc-recover.sh uses, never walked up (I33). `--root` pins
      # the close to the tree whose OPEN was just read: a close resolved against another root
      # finds no marker, exits 0, and would be reported here as a close that never happened.
      _m1_ckp=""
      for _m1_c in "${PROJECT_DIR}/scripts/ai-dlc/gate-checkpoint.sh" "${PROJECT_DIR}/core/scripts/gate-checkpoint.sh"; do
        if [ -x "$_m1_c" ]; then _m1_ckp="$_m1_c"; break; fi
      done
      if [ -n "$_m1_ckp" ] \
         && bash "$_m1_ckp" --root "$PROJECT_DIR" --nonce "$_m1_open" close >/dev/null 2>&1 \
         && [ ! -f "${_m1_dir}/OPEN" ] \
         && printf '%s\t%s\t%s\n' "$_m1_open" "$_m1_x" "$_m1_st" > "${_m1_dir}/LEFT.$$" 2>/dev/null \
         && mv "${_m1_dir}/LEFT.$$" "${_m1_dir}/LEFT" 2>/dev/null; then
        _m1_w="$_m1_x"
        # Printed with the read-intent hint as ONE object, after this block.
        _m1_msg="Gate \`${_m1_open}\` was closed: this session left it at its whole Read of \`${_m1_x}.md\` without a \`close\`. If it is unfinished, \`gate-checkpoint.sh --nonce ${_m1_open} record|done\` re-opens it."
      else
        rm -f "${_m1_dir}/LEFT.$$" 2>/dev/null || true
      fi
    fi
    # STEP is written only on a record, a rebind, or the step just entered after a close.
    if [ -n "$_m1_w" ]; then
      printf '%s\t%s\n' "$_m1_w" "$_m1_sid" > "${_m1_dir}/STEP.$$" 2>/dev/null \
        && mv "${_m1_dir}/STEP.$$" "${_m1_dir}/STEP" 2>/dev/null || rm -f "${_m1_dir}/STEP.$$" 2>/dev/null || true
      # A step position written drops this session's lead read-intent records of every OTHER step file
      # (header: WHOLE), so a record left from an earlier step never completes into a leave later.
      for _m1_rf in "$_ri_dir/${_ri_sid}__lead__"*steps_*.md; do
        [ -f "$_m1_rf" ] || continue
        case "$_m1_rf" in *steps_"$_m1_x".md) continue ;; esac
        rm -f "$_m1_rf" 2>/dev/null || true
      done
    fi
    # THE STEP-ENTRY LOG (log only, never denies, never prints). A step file whose first action is
    # `snapshot-update.sh --set current_step_file <its basename>` is DECLARED by that text, read from the
    # file just Read. A lead's whole Read of a declared step leaves `.step-entry-pending` = `<x><TAB><session>`;
    # the same session's NEXT whole Read of any non-excluded step finds it, compares the snapshot's
    # current_step_file against `<x>.md`, and on a difference appends one line to
    # `.step-entry-mismatch.log`. One-shot: the pending record is removed as it is read.
    if [ -z "$_m1_aid" ] && [ -n "$_m1_x" ] && [ -n "$_m1_sid" ] && [ "$_m1_shape" = "W" ] && [ "$_m1_excl" = 0 ] && [ -d "$STATE_DIR" ]; then
      _m1_pf="${STATE_DIR}/.step-entry-pending"
      if [ -f "$_m1_pf" ]; then
        _m1_px=""; _m1_ps=""
        IFS="$(printf '\t')" read -r _m1_px _m1_ps < "$_m1_pf" 2>/dev/null
        rm -f "$_m1_pf" 2>/dev/null || true
        if [ -n "$_m1_px" ] && [ "$_m1_ps" = "$_m1_sid" ]; then
          _m1_cur="$(awk '/^## Pipeline Position/{f=1;next} /^## /{f=0} f' "${STATE_DIR}/pipeline-snapshot.md" 2>/dev/null \
            | grep -m1 -iE 'current_step_file' | sed -E 's/^[^:]*://; s/^[-*[:space:]]+//' | sed -E 's/^`([^`]+)`.*/\1/' \
            | awk '{print $1}' | sed 's/[`*,.;:)]*$//; s|^.*/||')"
          if [ "$_m1_cur" != "${_m1_px}.md" ]; then
            _m1_line="$(printf '%s\t%s\tentered=%s.md\tcurrent_step_file=%s\tnext_read=%s.md' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$_m1_sid" "$_m1_px" "${_m1_cur:-<none>}" "$_m1_x")"
            if ! echo "$_m1_line" >> "${STATE_DIR}/.step-entry-mismatch.log" 2>/dev/null; then :; fi
          fi
        fi
      fi
      if grep -qF "set current_step_file ${_m1_x}.md" "$FPATH" 2>/dev/null; then
        if ! echo "${_m1_x}$(printf '\t')${_m1_sid}" > "$_m1_pf" 2>/dev/null; then :; fi
      fi
    fi
    ;;
esac

# THE ONE STDOUT OBJECT: the gate-close note and the read-intent hint, joined, wrapped once.
_ho_ctx="${_m1_msg:-}"
if [ -n "$_ri_hint" ]; then _ho_ctx="${_ho_ctx}${_ho_ctx:+
}${_ri_hint}"; fi
if [ -n "$_ho_ctx" ]; then
  _AI_DLC_PROV="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-context-provenance.sh"
  if [ -r "$_AI_DLC_PROV" ]; then . "$_AI_DLC_PROV"
  else ai_dlc_provenance_wrap() { printf %s "${3:-}"; }; fi
  jq -n --arg context "$(ai_dlc_provenance_wrap ai-dlc-handoff-entry PostToolUse "$_ho_ctx")" '{
    hookSpecificOutput: {
      hookEventName: "PostToolUse",
      additionalContext: $context
    }
  }' 2>/dev/null || true
fi

case "$FPATH" in
  */steps/handoff.md) : ;;
  *) exit 0 ;;
esac

# THE MARKER IS THE LEAD'S, AND A DISPATCHED TEAMMATE'S READ IS NOT THE LEAD ENTERING THE
# PROCEDURE.
#
# `.handoff-in-progress` is project-wide and key 1 of `ai_dlc_handoff_pending`: it arms the Stop
# guard and reroutes the next compaction's mandate for the WHOLE session. A teammate that reads
# steps/handoff.md therefore armed the lead's marker, the shape `ai-dlc-recover-gate.sh` was
# bound against so that its denials apply to the lead only. PostToolUse carries a non-empty
# `agent_id` for a subagent's call and no such key for the lead's. `agent_type` is NOT the
# discriminator: a lead started with `claude --agent` carries `agent_type` and no `agent_id`,
# and it is still the lead.
#
# SITED HERE, BEFORE THE BREADCRUMB BLOCK BELOW, AND NOT AFTER IT. That block DELETES
# `.recover-satisfied` as it reads it. An exit placed after it lets a teammate's Read consume
# the breadcrumb the LEAD's compelled Read still needs, and the lead's Read then arms the
# marker from a recovery-mandated call. Fail open: an unreadable payload yields an empty id and
# falls through to arming, which is this hook's existing behaviour.
AID="$(printf '%s' "$INPUT" | jq -r '.agent_id // empty' 2>/dev/null)"
[ -z "$AID" ] || exit 0

# A RECOVERY-MANDATED READ IS NOT A HANDOFF INITIATION, AND THIS HOOK COULD NOT TELL THEM
# APART.
#
# `ai-dlc-recover.sh` MANDATES `Read <step file>` as the second tool call after EVERY
# compaction (a step file with a Resume table may narrow it to two line ranges; handoff.md carries none),
# and when a handoff is already pending it points that mandate at this very file.
# `ai-dlc-recover-gate.sh` then DENIES any other call until the Read happens. So a session
# that merely compacts while paused is compelled to read handoff.md — and this hook, which
# armed on any Read of that path unconditionally, wrote the entry marker on the strength of a
# Read the machinery itself forced.
#
# The marker means "this session is INSIDE the handoff procedure". Written from a compelled
# Read it means nothing of the kind, and it is key 1 of `ai_dlc_handoff_pending` — the key
# that arms the Stop guard and reroutes the NEXT compaction's mandate. Key 1 is self-clearing
# only in the sense that a COMPLETING handoff deletes it; a session that never began one has
# nothing to run step 5, so the marker persists and the guard blocks a Stop over a procedure
# that was never owed. That is the shape key 2 was given a lifecycle for one release earlier;
# this is the same defect at key 1, and neither file was touched by that change.
#
# THE FIX MUST NOT BREAK THE RECOVERY MANDATE, which is why this is a suppression on ONE
# distinguishable state and not a narrowing of the match. Recovery NEEDS that Read. What it
# does not need is the marker, and the two seeds that separate a correct fix from a broken one
# are: (1) a recovery-mandated Read, where arming is wrong, and (2) a genuine initiation Read
# with no recovery in flight, where arming is required. A fix keyed on anything else is
# byte-identical to a correct one on seed (1) and diverges only on seed (2).
#
# THE DISCRIMINATOR IS THE GATE'S OWN RECORD, read and never written here. `.recover-fired`
# exists from the moment `ai-dlc-recover.sh` injects until the mandated Reads are satisfied
# (the gate removes it) or the next `ai-dlc-postcompact.sh` consumes it. `step_file` inside it
# is the path the gate is DEMANDING. So the suppressed state is exactly: a recovery is in
# flight AND the file being read is the one that recovery named. Every other Read of
# handoff.md — including one taken during a recovery whose mandate pointed at a different
# step file — still arms, because that is a lead opening the procedure of its own accord.
#
# IT IS NOT `.recover-fired`, AND THAT WAS THE FIRST CUT'S DEFECT. Keying on the marker looks
# right and is UNREACHABLE: `ai-dlc-recover-gate.sh` is PreToolUse on every tool, this hook is
# PostToolUse on `Read`, and the gate DELETES the marker on the call that satisfies the second
# mandate. So by the time this hook runs, the file that would have answered is gone one hook
# earlier, the test falls through, and the marker is written from a Read the machinery forced.
# A seed that drives this hook alone with a hand-placed marker cannot see that: it reports
# not-armed, correctly, about a sequence no consumer ever executes.
#
# AND THE MARKER WOULD HAVE BEEN THE WRONG KEY EVEN IF IT SURVIVED. It says "a recovery is in
# flight", never "THIS Read is the one it demanded". A lead that satisfied only the FIRST
# mandated Read and then opened this file of its own accord is a GENUINE INITIATION with the
# marker still present, and keying on the marker suppresses it -- losing the routing, which is
# the worse direction by this hook's own reasoning.
#
# SO THE KEY IS THE GATE'S SATISFACTION BREADCRUMB, written by that gate on the satisfying
# call and ONLY there. It answers the narrow question this hook actually has: was this Read
# the one the recovery demanded. A recovery in flight that has NOT reached its second mandate
# writes no breadcrumb, so a voluntary open during that window still arms.
#
# READ AS KEY=VALUE, NEVER SOURCED. `.` on a file under the project directory would execute
# whatever a consumer's tree happened to put there; `ai-dlc-recover-gate.sh` reads its own
# state the same way and says so for the same reason.
#
# CONSUMED HERE. The breadcrumb describes ONE call, so leaving it on disk would let it answer
# for a later Read of the same file -- a voluntary re-open moments afterwards would be read as
# the mandated one and silently fail to arm. Removing it as it is read makes it one-shot on
# both sides; `ai-dlc-recover.sh` also clears it when a new recovery starts, so it cannot
# outlive the recovery that wrote it.
#
# FAIL OPEN TO ARMING. Every unreadable or ambiguous input falls through and writes the
# marker, which is this hook's existing behaviour. A marker written when it should not have
# been is a Stop guard the lead can clear with `rm`; a marker NOT written when the lead really
# is mid-handoff loses the routing this whole file exists to provide, and a compaction then
# sends the successor to the interrupted step instead of to the procedure.
_RS="${STATE_DIR}/.recover-satisfied"
[ -n "$_RS_PC" ] && [ -f "$_RS_PC" ] && _RS="$_RS_PC"
if [ -f "$_RS" ]; then
  _RS_STEP="$(sed -n 's/^step_file=//p' "$_RS" 2>/dev/null | head -1)"
  rm -f "$_RS" 2>/dev/null || true
  if [ -n "$_RS_STEP" ]; then
    # Compare on the BASENAME UNDER ITS steps/ PARENT, the same grain the `case` above uses
    # and for the same reason: the mandate records a project-relative path while the Read may
    # arrive absolute or relative, and a whole-path compare would fail to suppress in exactly
    # the layouts this hook was written to span.
    case "$_RS_STEP" in
      */steps/handoff.md|steps/handoff.md)
        # The gate just recorded that THIS Read satisfied the second mandate. Not an initiation.
        exit 0 ;;
    esac
  fi
fi

# The output directory may legitimately not exist yet on a tree that has never run the
# pipeline; creating it here would manufacture pipeline state from a plain file read.
[ -d "$STATE_DIR" ] || exit 0
: > "${STATE_DIR}/.handoff-in-progress" 2>/dev/null || true
exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
hed_main "$@"
