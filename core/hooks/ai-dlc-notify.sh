#!/usr/bin/env bash
# ai-dlc-notify.sh — Notification hook: a session waiting on the operator is announced.
#
# Rings the terminal bell and, where `osascript` exists, posts one desktop notification with the payload's
# message. The bell goes out as `{"terminalSequence":"<BEL>"}` on stdout: a hook runs without a controlling
# terminal, so it cannot open /dev/tty, and that field is the harness's own way to reach the terminal.
#
# THE IDLE PROMPT OF A LEAD WAITING ON ITS OWN BEAT IS NOT ANNOUNCED. The harness raises `idle_prompt` about a
# minute after every turn end, and a lead that yielded on a live wait-beat (`_bmad-output/.beat-inflight`, a
# future epoch) is waiting on work, not on the operator. It is announced all the same when
# docs/escalations/pending.md holds an open recommendation the operator may still answer.
#
# LIMIT: the harness raises no `idle_prompt` while a background agent of the session is running.
#
# Always exits 0. No network, and nothing is written under the project. A missing jq, a payload that does not
# parse, an absent osascript: silence.
hknotify_main() {
set -u

command -v jq >/dev/null 2>&1 || exit 0
IN="$(cat 2>/dev/null)" || exit 0
TYPE="$(jq -r '.notification_type // "" | strings' <<<"$IN" 2>/dev/null)" || exit 0
MSG="$(jq -r '.message // "" | strings | gsub("[[:cntrl:]]"; " ")' <<<"$IN" 2>/dev/null)" || exit 0
[ -n "$MSG" ] || exit 0

PROJECT_DIR="${CLAUDE_PROJECT_DIR:-.}"
if [ "$TYPE" = "idle_prompt" ]; then
  LEASE=""
  IFS= read -r LEASE 2>/dev/null < "$PROJECT_DIR/_bmad-output/.beat-inflight"
  case "$LEASE" in ''|*[!0-9]*) LEASE=0 ;; esac
  if [ "$LEASE" -gt "$(date +%s)" ] \
     && ! grep -qE '^\*\*Veto window:\*\* open .* DP-[0-9]+-[0-9]+[[:space:]]*$' "$PROJECT_DIR/docs/escalations/pending.md" 2>/dev/null; then
    exit 0
  fi
fi

printf '{"terminalSequence":"\\u0007"}\n'
# The message reaches osascript as an ARGUMENT, never as script text.
if command -v osascript >/dev/null 2>&1; then
  osascript -e 'on run argv' -e 'display notification (item 1 of argv) with title "Claude Code"' -e 'end run' \
    "$MSG" >/dev/null 2>&1 </dev/null
fi
exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
hknotify_main "$@"
