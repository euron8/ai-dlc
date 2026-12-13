#!/bin/bash
#
# AI/DLC gate-pending markers -- a SOURCED library, never a hook.
#
# `ai-dlc-recover-gate.sh` (touchpoint R) and `ai-dlc-advisor-gate.sh` (the default re-read) each wait
# for the incoming call's own transcript line before they deny. Each waiting call writes a marker here,
# so a waiter can tell the two harness regimes apart (headers: THE RACE in the recover gate, THE NET in
# the advisor gate):
#
#   - SERIAL: the harness runs the hooks of a multi-call message one after another and writes the
#     message's lines only after they return. No other gate call of the session is pending, the line
#     cannot land while this hook waits, and the waiter stands down after W seconds.
#   - CONCURRENT: a later call's hook starts while this one still waits (the BL-630 shape). Its marker
#     is seen, and the waiter keeps the whole net, so the late flush is still judged.
#
# Entry points. Gate-agnostic: the gate name and the ids come in as arguments, and the library reads
# no caller's variables; its own state is the GP_* globals. Reads no stdin, never exits outside its
# own signal traps.
#   pending_mark <gate> <session_id> <tool_use_id> -- write `<state>/.gate-pending/<sid>.<tuid>.<gate>` (`<pid> <epoch>`), trapped for removal.
#   pending_overlap -- 0 when another live marker of the same session and a different tool_use_id is present, or no marker of its own was written; else 1.
#   pending_clear -- remove this call's marker, once.
#   AI_DLC_GP_LOADED=1 -- set on source; a caller that does not see it defines pending_overlap as `return 0` and the other two as no-ops.
#
# The details. <state> is `${CLAUDE_PROJECT_DIR:-$PWD}/${AI_DLC_STATE_DIR:-_bmad-output}`, never
# created. No marker (GP_ON=0) when an argument is empty or outside [A-Za-z0-9_-], when <state> is
# absent or not writable, or when the write fails. A marker is live when its pid answers `kill -0`
# and its epoch is under GP_LIVE (305) seconds old. No fork per marker: "now" is the epoch
# pending_mark read once plus SECONDS since. The traps (EXIT, HUP, INT, TERM) remove the marker, so a
# killed hook leaves none that looks live; pending_mark REPLACES any trap the caller set on those
# four. Two gates of one tool call share its tool_use_id, so a
# co-gate is never an overlap.
#
# Compatible with bash 3.2.

AI_DLC_GP_LOADED=1
GP_LIVE=305
GP_ON=0; GP_FILE=""; GP_DIR=""; GP_SID=""; GP_TUID=""; GP_T0=0; GP_S0=0

pending_clear() {
  [ -n "$GP_FILE" ] || return 0
  rm -f "$GP_FILE" 2>/dev/null
  GP_FILE=""; GP_ON=0
  return 0
}

pending_mark() { # pending_mark <gate> <session_id> <tool_use_id>
  local STATE_DIR _d _f _a
  GP_ON=0
  for _a in "$1" "$2" "$3"; do
    case "$_a" in ''|*[!A-Za-z0-9_-]*) return 0 ;; esac
  done
  STATE_DIR="${CLAUDE_PROJECT_DIR:-$PWD}/${AI_DLC_STATE_DIR:-_bmad-output}"
  [ -d "$STATE_DIR" ] && [ -w "$STATE_DIR" ] || return 0
  _d="${STATE_DIR}/.gate-pending"
  [ -d "$_d" ] || mkdir "$_d" 2>/dev/null || [ -d "$_d" ] || return 0
  GP_T0="$(date +%s 2>/dev/null)" || GP_T0=""
  case "$GP_T0" in ''|*[!0-9]*) GP_T0=0; return 0 ;; esac
  GP_S0=$SECONDS
  _f="${_d}/${2}.${3}.${1}"
  GP_FILE="$_f"; GP_DIR="$_d"; GP_SID="$2"; GP_TUID="$3"
  trap 'pending_clear' EXIT
  trap 'pending_clear; trap - EXIT; exit 129' HUP
  trap 'pending_clear; trap - EXIT; exit 130' INT
  trap 'pending_clear; trap - EXIT; exit 143' TERM
  if { printf '%s %s\n' "$$" "$GP_T0" > "$_f"; } 2>/dev/null; then GP_ON=1; else GP_FILE=""; fi
  return 0
}

pending_overlap() {
  [ "$GP_ON" = 1 ] || return 0
  local _now _m _b _tu _pid _ep _x _nf=0
  _now=$((GP_T0 + SECONDS - GP_S0))
  case $- in *f*) _nf=1; set +f ;; esac
  for _m in "${GP_DIR}/${GP_SID}".*; do
    [ -f "$_m" ] || continue
    _b="${_m##*/}"; _b="${_b#"${GP_SID}".}"; _tu="${_b%%.*}"
    [ "$_tu" != "$GP_TUID" ] || continue
    _pid=""; _ep=""
    { read -r _pid _ep _x < "$_m"; } 2>/dev/null
    case "$_pid" in ''|0*|*[!0-9]*) continue ;; esac
    case "$_ep" in ''|*[!0-9]*) continue ;; esac
    [ $((_now - _ep)) -lt "$GP_LIVE" ] || continue
    kill -0 "$_pid" 2>/dev/null || continue
    [ "$_nf" = 0 ] || set -f
    return 0
  done
  [ "$_nf" = 0 ] || set -f
  return 1
}
