#!/usr/bin/env bash
#
# AI/DLC Ask Shape  (PreToolUse: AskUserQuestion)
#
# Rule 11 "one shape": every question an AskUserQuestion call puts to the operator badges one
# option `(Recommended)` or says why it badges none with `UNBADGED: <reason>` in the question text. The hook tests for AT LEAST ONE badged option and never counts them: two or more pass.
# This hook holds the call to that shape; it decides nothing about the content of an option.
#
# CONTRACT
#
#   ARM R (DENY). Question i is refused when NO option label ends with exactly `(Recommended)` (case
#   sensitive, at the end of the label) AND its question text carries no `UNBADGED:` followed by a
#   non-space reason. ANY refused question denies the WHOLE call; the reason names each refused
#   question by index and header, states the two ways to comply, and the lead re-asks the call.
#
#   ARM P (WARN, never deny). On an ALLOWED call, when some question text carries no `path:line`
#   locator, one `additionalContext` line reminds the lead that each premise a question states as fact
#   carries one `path:line`. When arm R denies, the reminder rides inside the deny reason (one output).
#
#   FAIL OPEN. Nothing is denied or said when jq is absent, the payload does not parse, the tool is not
#   AskUserQuestion, or the call carries no questions array.
#
# PROTOCOL. A deny is `permissionDecision: "deny"` on stdout, never exit code 2. Silence is exit 0.
# This hook always exits 0. Compatible with bash 3.2. Sourceable: the entry function runs only when
# executed (column-0 guard on the last line).

ashape_main() {
set -uo pipefail

command -v jq >/dev/null 2>&1 || exit 0

INPUT="$(cat)"

# One jq read: per question a line `<index>\t<badged>\t<unbadged>\t<locator>\t<header>`, each flag 0 or 1. The header
# is the LAST field: tab is IFS whitespace, so an empty field before the end would shift every field after it.
# Tabs and newlines inside a header become spaces.
QS="$(jq -r 'if .tool_name == "AskUserQuestion" and ((.tool_input.questions // null) | type) == "array" then
    .tool_input.questions | to_entries[] | .key as $i | .value as $q |
    ((($i + 1) | tostring) + "\t" +
     (if ([($q.options // [])[] | (.label // "" | tostring) | test("\\(Recommended\\)$")] | any) then "1" else "0" end) + "\t" +
     (if (($q.question // "") | tostring | test("UNBADGED:[ \t\n]*[^ \t\n]")) then "1" else "0" end) + "\t" +
     (if (($q.question // "") | tostring | test("[A-Za-z0-9_.-]*/[A-Za-z0-9_./-]*:[0-9]+|[A-Za-z0-9_-]+\\.[A-Za-z][A-Za-z0-9]*:[0-9]+")) then "1" else "0" end) + "\t" +
     (($q.header // "") | tostring | gsub("[\t\n\r]"; " ")))
  else empty end' <<<"$INPUT" 2>/dev/null)" || exit 0
[ -n "$QS" ] || exit 0

REFUSED=""; NOLOC=""
while IFS=$'\t' read -r idx badged unbadged loc hdr; do
  [ -n "$idx" ] || continue
  if [ "$badged" != "1" ] && [ "$unbadged" != "1" ]; then
    REFUSED="${REFUSED}ask-shape: question ${idx} \"${hdr}\": mark one option \"(Recommended)\" or end the question text with \"UNBADGED: <reason>\"."$'\n'
  fi
  if [ "$loc" != "1" ]; then NOLOC="${NOLOC}${idx}, "; fi
done <<<"$QS"

REMIND=""
if [ -n "$NOLOC" ]; then
  REMIND="Rule 11 (advisory; not required to pass): each premise a question states as fact carries one path:line; question(s) ${NOLOC%, } carry none."
fi

if [ -n "$REFUSED" ]; then
  REASON="${REFUSED}Nothing was asked: AI/DLC ask shape (Rule 11, one shape) holds each question to a badge or a stated reason. Re-ask the call; the badge is on an option whose label ends in exactly \`(Recommended)\`, and \`UNBADGED: <reason>\` in the question text clears any question whatever its options say. Never edit an option label a program printed: end the question text with \`UNBADGED: <reason>\`.
The two escapes combine with the standing-rulings hook's \`not SR-<n>: <reason>\`. For an \`LR-S<N>-<m> (lead interpretation): \` question, put \`UNBADGED:\` after that opening and name no other LR id."
  [ -z "$REMIND" ] || REASON="${REASON}
${REMIND}"
  jq -nc --arg r "$REASON" '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: $r}}' 2>/dev/null || exit 0
  exit 0
fi

if [ -n "$REMIND" ]; then
  # PROVENANCE MARKER -- the library is a SIBLING in both layouts (core/hooks/, .claude/hooks/).
  # Fail-open: a hook that cannot mark its output still emits it.
  _AI_DLC_PROV="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-context-provenance.sh"
  if [ -r "$_AI_DLC_PROV" ]; then . "$_AI_DLC_PROV"
  else ai_dlc_provenance_wrap() { printf %s "${3:-}"; }; fi
  ctx="$(ai_dlc_provenance_wrap ai-dlc-ask-shape PreToolUse "$REMIND")"
  jq -nc --arg r "$ctx" '{hookSpecificOutput: {hookEventName: "PreToolUse", additionalContext: $r}}' 2>/dev/null || exit 0
fi
exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
ashape_main "$@"
