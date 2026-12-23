#!/usr/bin/env bash
#
# AI/DLC Ask Shape  (PreToolUse: AskUserQuestion)
#
# Rule 11 "one shape": every question an AskUserQuestion call puts to the operator badges one option
# `(Recommended)` and carries a locator for each premise it states as fact. The hook counts the badged
# options of each question: none and two or more are both refused. It decides nothing about an option's content.
#
# CONTRACT
#
#   ARM R (DENY). Question i is refused unless EXACTLY ONE option label ends with exactly `(Recommended)`
#   (case sensitive, at the end of the label). No text in the question clears it: every ask carries a
#   recommendation, an operator-owned value included (the lead recommends, the operator decides).
#
#   ARM P (DENY). Question i is refused when neither its question text nor any of its option
#   descriptions carries a premise locator, and its question text does not END with `No premise: <reason>`
#   (a non-blank reason running to the end of the text, its last line). A locator is `<path>:<N>` or `<name>.<ext>:<N>`, or a file name (a path holding a
#   `/`, or `<name>.<ext>`) followed on the same line, within 160 characters, by `~<N>` or `line <N>` /
#   `lines <N>`. `~<N>` followed by a digit or `:` is a time or an estimate, not a line; a byte count
#   (`~231 KB`, `~900 bytes`, `~4k`) or a number holding a thousands comma (`~231,224`) is a size. `No premise:`
#   clears ARM P only, never ARM R.
#
#   ONE DENY. Any refused question denies the WHOLE call. The one reason names each refused question by
#   index and header, says which arm refused it and how to comply, and the lead re-asks the call. An
#   allowed call is silent.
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

# One jq read: per question a line `<index>\t<badged>\t<locator>\t<nopremise>\t<header>`: a count, then flags 0 or 1. The
# header is the LAST field: tab is IFS whitespace, so an empty field before the end would shift every field
# after it. Tabs and newlines inside a header become spaces. The locator is tested on the question text and
# on each option description separately, so a file name in one text never pairs with a line in another.
QS="$(jq -r 'def loc: test("[A-Za-z0-9_.-]*/[A-Za-z0-9_./-]*:[0-9]+|[A-Za-z0-9_-]+\\.[A-Za-z][A-Za-z0-9]*:[0-9]+|[A-Za-z0-9_./-]*[A-Za-z0-9_-]\\.[A-Za-z][A-Za-z0-9]+[^\n]{0,160}?(?:~[0-9]+(?![0-9:]|,[0-9]{3}|\\s?(?:(?:[bB]|[kKmMgG]i?[bB]|[bB]ytes?|[kK]|ms|s|secs?|seconds?|m|mins?|minutes?|h|hrs?|hours?|d|days?)\\b|%))|\\blines? [0-9]+)");
  if .tool_name == "AskUserQuestion" and ((.tool_input.questions // null) | type) == "array" then
    .tool_input.questions | to_entries[] | .key as $i | .value as $q |
    ((($i + 1) | tostring) + "\t" +
     ([($q.options // [])[] | (.label // "" | tostring) | select(test("\\(Recommended\\)$"))] | length | tostring) + "\t" +
     (if ([(($q.question // "") | tostring), (($q.options // [])[] | (.description // "") | tostring)] | map(loc) | any) then "1" else "0" end) + "\t" +
     (if (($q.question // "") | tostring | test("No premise:[ \t]*[^ \t\n][^\n]*\\s*$")) then "1" else "0" end) + "\t" +
     (($q.header // "") | tostring | gsub("[\t\n\r]"; " ")))
  else empty end' <<<"$INPUT" 2>/dev/null)" || exit 0
[ -n "$QS" ] || exit 0

REFUSED=""
while IFS=$'\t' read -r idx badged loc noprem hdr; do
  [ -n "$idx" ] || continue
  if [ "$badged" -gt 1 ] 2>/dev/null; then
    REFUSED="${REFUSED}ask-shape: question ${idx} \"${hdr}\": ${badged} option labels end in \"(Recommended)\" -- badge exactly one, the option you recommend."$'\n'
  elif [ "$badged" != "1" ]; then
    REFUSED="${REFUSED}ask-shape: question ${idx} \"${hdr}\": no option label ends in exactly \"(Recommended)\" -- badge the option you recommend."$'\n'
  fi
  if [ "$loc" != "1" ] && [ "$noprem" != "1" ]; then
    REFUSED="${REFUSED}ask-shape: question ${idx} \"${hdr}\": no premise locator -- cite each premise stated as fact as path:line (or <file> ~N, or <file> ... line N) in the question or an option description, or end the question text with \"No premise: <reason>\"."$'\n'
  fi
done <<<"$QS"

if [ -n "$REFUSED" ]; then
  REASON="${REFUSED}Nothing was asked: AI/DLC ask shape (Rule 11, one shape) holds every question to a recommendation and a premise locator. Re-ask the call. ARM R: exactly one option label ends in \`(Recommended)\`, on every question, an operator-owned value included: state each option's effect, including the value it leaves in force, recommend one, and the operator decides; a program-printed option label is badged by appending \` (Recommended)\`, and its reader accepts the badged label. ARM P: each premise the question states as fact carries a locator to the file, record or command output that shows it; a question that states no premise ends its question text with \`No premise: <reason>\`, which clears ARM P only.
Both combine with the standing-rulings hook's \`not SR-<n>: <reason>\`. An \`LR-S<N>-<m> (lead interpretation): \` question keeps that opening, names no other LR id, and badges the option you recommend."
  jq -nc --arg r "$REASON" '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: $r}}' 2>/dev/null || exit 0
fi
exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
ashape_main "$@"
