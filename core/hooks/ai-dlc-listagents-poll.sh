#!/usr/bin/env bash
#
# AI/DLC ListAgents Poll Guard  (PreToolUse ListAgents)
#
# PURPOSE
# Denies a ListAgents call whose previous tool call in the same transcript was ListAgents with
# nothing arriving between them. A second roster read with no event in between returns the same
# roster; the lead is woken by a task notification or by its armed beat, so it ends the turn.
#
# THE TEST. The judged file is the hook input's `transcript_path`; when the input carries
# `agent_id` it is `<transcript_path minus .jsonl>/subagents/agent-<agent_id>.jsonl` (a teammate is
# judged on its own transcript, as ai-dlc-advisor-gate.sh does), and when that file is absent the
# call is allowed. The incoming call is found by the input's `tool_use_id`, which is the on-disk
# `tool_use.id`. The previous call is the nearest `tool_use` before it in file order: a sibling
# in the incoming call's own message counts, with or without a result. A call whose `tool_result`
# is `is_error` with text opening `PreToolUse:` (a hook denial; any hook) is skipped, so a retry
# after a deny is denied again. Deny when that previous call is ListAgents and no BOUNDARY lies
# between the two:
#   - a `user` record whose content is a string (a typed prompt, a task notification),
#   - a `user` record whose content is a list carrying no `tool_result` block (a prompt with an
#     image, a task notification written as text blocks),
#   - a `queued_command` or `task_status` attachment.
# No previous call, a non-ListAgents previous call, or a boundary first: allow.
#
# FAIL OPEN, ALWAYS. This hook never denies on a state it could not read: no jq, an unparseable
# payload, no `tool_use_id`, no transcript, no subagent file, and the incoming call's own line not
# on disk within the wait (lap_wait_own_line) each ALLOW silently.
#
# JUDGE FIRST, THEN WAIT. A multi-call message's lines reach the transcript only after its
# PreToolUse hooks return, so waiting for them buys nothing. When the own line is not on disk at the
# first look, everything on disk is judged: a verdict other than DENY allows at once, without
# sleeping; only a DENY waits for the own line, and is judged again once it lands.
# ACCEPTED LIMIT: when the EARLIER ListAgents line, or the denial result of a hook-denied call after it,
# is not on disk as the hook judges, the call is allowed.
#
# KNOB. `AI_DLC_LISTAGENTS_WAIT`: seconds to wait for the incoming call's own line once what is on
# disk judges DENY, an integer 0..10, default 1; anything else is 1. 0 never sleeps. The default
# rests on GATENET's measured own-line latency: p90 0.8 s over n=2311 single-call owed denies.
#
# PROTOCOL. Deny is `permissionDecision: "deny"` with exit 0. Allow is exit 0 with no output.
#
# Installation: registered by templates/settings.json.template on PreToolUse `ListAgents`;
# install.sh copies core/hooks/*.sh by glob.

# lap_wait_own_line <file> <tool_use_id> -> 0 when the incoming call's own `tool_use` line is on
# disk within AI_DLC_LISTAGENTS_WAIT seconds (polled every 0.2 s), 1 when the bound expires.
# The caller treats 1 as ALLOW. This is the one wait in the hook. It stays separate from the shared
# marker-wait library, which lengthens its wait on a sibling's marker and has no way to skip one.
lap_wait_own_line() {
  local f="$1" id="$2" w="${AI_DLC_LISTAGENTS_WAIT:-1}" ticks=0
  case "$w" in ''|*[!0-9]*) w=1 ;; esac
  [ "$w" -le 10 ] || w=1
  while :; do
    # The ( ) stay: bash 3.2 can read a failed plain command as 0 when it gets the last child's old pid.
    ( grep -qF "\"id\":\"$id\"" "$f" 2>/dev/null ) && return 0
    [ "$ticks" -lt $((w * 5)) ] || return 1
    sleep 0.2
    ticks=$((ticks + 1))
  done
}

# lap_rows <file> <own line no> <tool_use_id> -> the walk, NEWEST FIRST: `B` for a boundary,
# `U<TAB><id><TAB><name>` for a tool_use; on the incoming call's own line only the calls before it.
# Own line no 0 walks the whole file (the own line is not on disk).
lap_rows() {
  awk -v n="$2" '{ a[NR] = $0 } n > 0 && NR >= n { exit } END { for (i = NR; i > 0; i--) print a[i] }' "$1" 2>/dev/null |
    jq -R -r --arg id "$3" '
      (fromjson? // empty) as $r
      | if ($r | type) != "object" then empty
        elif $r.type == "attachment" then
          (if (($r.attachment.type? // "") | IN("queued_command", "task_status")) then "B" else empty end)
        elif $r.type == "user" then
          ($r.message.content? // null) as $c
          | if ($c | type) == "string" then "B"
            elif ($c | type) == "array" and ([$c[] | objects | select(.type == "tool_result")] | length) == 0 then "B"
            else empty end
        elif $r.type == "assistant" then
          ([$r.message.content[]? | objects | select(.type == "tool_use")]) as $u
          | ([$u[] | .id] | index($id)) as $k
          | (if $k == null then $u else $u[:$k] end) | reverse[] | "U\t\(.id)\t\(.name)"
        else empty end' 2>/dev/null
}

# lap_hook_denied <file> <id> -> 0 when that call's tool_result is an is_error opening `PreToolUse:`
lap_hook_denied() {
  local hits
  hits="$(grep -F "\"tool_use_id\":\"$2\"" "$1" 2>/dev/null)" || return 1
  [ -n "$(jq -R -r --arg id "$2" '
    (fromjson? // empty) | .message.content[]? | objects
    | select(.type == "tool_result" and .tool_use_id == $id and .is_error == true)
    | (.content | if type == "string" then . elif type == "array" then (map(select(type == "object" and .type == "text") | .text) | join("\n")) else "" end)
    | select(startswith("PreToolUse:")) | "D"' <<< "$hits" 2>/dev/null)" ]
}

# lap_judge <file> <tool_use_id> < lap_rows output -> DENY or ALLOW (or nothing: allow) on stdout.
# Skips the incoming call's own id and every hook-denied call; the first boundary or other call decides.
lap_judge() {
  local row uid uname tab=$'\t'
  while IFS= read -r row; do
    if [ "$row" = B ]; then echo ALLOW; return 0; fi
    [ "${row%%"$tab"*}" = U ] || continue
    uid="${row#U"$tab"}"; uname="${uid#*"$tab"}"; uid="${uid%%"$tab"*}"
    [ "$uid" != "$2" ] || continue
    lap_hook_denied "$1" "$uid" && continue
    if [ "$uname" = ListAgents ]; then echo DENY; else echo ALLOW; fi
    return 0
  done
}

lap_main() {
  local in name id tp ag f n row v
  in="$(cat)"
  command -v jq >/dev/null 2>&1 || { echo "ai-dlc-listagents-poll: jq not found; allowing" >&2; exit 0; }
  row="$(jq -r '[.tool_name, .tool_use_id, .transcript_path, .agent_id] | map(. // "" | tostring) | join("\u001f")' <<< "$in" 2>/dev/null)" || exit 0
  IFS=$'\037' read -r name id tp ag <<< "$row"
  [ "$name" = ListAgents ] || exit 0
  [ -n "$id" ] && [ -n "$tp" ] || exit 0
  f="$tp"
  [ -z "$ag" ] || f="${tp%.jsonl}/subagents/agent-$ag.jsonl"
  [ -r "$f" ] || exit 0
  if ! grep -qF "\"id\":\"$id\"" "$f" 2>/dev/null; then
    [ "$(lap_rows "$f" 0 "$id" | lap_judge "$f" "$id")" = DENY ] || exit 0
    lap_wait_own_line "$f" "$id" || exit 0
  fi
  n="$(grep -nF "\"id\":\"$id\"" "$f" 2>/dev/null | head -n 1)"
  n="${n%%:*}"
  case "$n" in ''|*[!0-9]*) exit 0 ;; esac
  v="$(lap_rows "$f" "$n" "$id" | lap_judge "$f" "$id")"
  [ "$v" = DENY ] || exit 0
  jq -cn --arg reason "AI/DLC: back-to-back ListAgents. Your previous tool call was ListAgents and nothing has arrived since (no user message, task notification, queued command or task status), so the roster cannot have changed. End the turn (a teammate: stop polling and wait for the notification); a task notification or the armed beat re-invokes you." \
    '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: $reason}}'
  exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
lap_main "$@"
