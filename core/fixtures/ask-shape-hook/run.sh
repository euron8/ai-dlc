#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# ask-shape-hook — drive the REAL ai-dlc-ask-shape.sh hook (PreToolUse: AskUserQuestion) with synthesized payloads.
#
# THE DEFECT. Rule 11 says each question badges exactly one option `(Recommended)` or states `UNBADGED: <reason>`, and
# nothing held a call to it: asks reached the operator carrying neither. The hook DENIES a call with a question that
# carries neither (arm R) and WARNS, without denying, when an allowed question carries no `path:line` (arm P).
#
# EVERY DENY CELL HAS ITS ALLOW TWIN ONE PROPERTY APART, in the same run, and a deny must never wedge a correct ask:
#   R1  badged question                                  -> silent (twin of every deny below)
#   R2  two questions, the second unbadged               -> deny naming question 2 and its header, not question 1
#   R3  `UNBADGED: <reason>` in the question text        -> silent, whatever the labels say (lowercase badge,
#       an option label a program printed, an LR- opening)
#   R4  `UNBADGED:` with no reason, or a space only      -> deny
#   R5  `(recommended)` lowercase                        -> deny
#   R6  `(Recommended)` mid-label                        -> deny
#   R7  EMPTY header: unbadged -> deny, badged -> silent  (an empty field must not shift the tab-split fields)
#   P1  allowed call, no path:line                       -> additionalContext JSON naming the index, no decision
#   P2  allowed call, a path:line present                -> silent
#   P3  the deny reason carries the reminder only when a question lacks a locator
#   F   fail open: jq absent, malformed payload, no questions array, another tool -> exit 0, no output
#   CLI the program's own start gives the in-process answer byte for byte (cells.decl)
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
# The provenance library the hook marks its context with keeps a nonce store under CLAUDE_PROJECT_DIR; point it at a scratch dir.
unset CLAUDE_PROJECT_DIR
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
HOOK=""
if [ -f "$HERE/../../hooks/ai-dlc-ask-shape.sh" ]; then
  HOOK="$HERE/../../hooks/ai-dlc-ask-shape.sh"
elif [ -f "$HERE/../../../.claude/hooks/ai-dlc-ask-shape.sh" ]; then
  HOOK="$HERE/../../../.claude/hooks/ai-dlc-ask-shape.sh"
fi
if [ -z "$HOOK" ]; then echo "SKIP: subject ai-dlc-ask-shape.sh is absent (ships ahead of its subject)"; fx_skip_exit "$HERE"; fi
command -v jq >/dev/null 2>&1 || { echo "FIXTURE ERROR: jq not found; the hook fails open without it, so no arm here could fire" >&2; exit 2; }
echo "HERMETIC-CONSUMED $(cd "$(dirname "$HOOK")" && pwd)/$(basename "$HOOK")"
echo "ask-shape-hook: $HOOK"
grep -q '^ashape_main() {$' "$HOOK"; _wd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$HOOK"; _wg=$?
if [ "$_wd" -gt 1 ] || [ "$_wg" -gt 1 ]; then echo "FIXTURE ERROR: cannot read $HOOK" >&2; exit 2; fi
[ "$_wd$_wg" = 00 ] || { echo "  FAIL $HOOK lacks \`ashape_main() {\` or the column-0 source guard"; echo "ask-shape-hook: FAIL (1 assertion(s))"; exit 1; }
inproc_load "$HOOK" || { echo "FIXTURE BROKEN: sourcing $HOOK defined nothing" >&2; exit 2; }
# The standing-rulings hook (srh_main) is driven in process too. Pre-wrap gate: a consumer can receive this fixture one pull
# before the wrapped hook, and sourcing a pre-wrap one would run its whole body in this shell.
SR=""
for _c in "$HERE/../../hooks/ai-dlc-standing-rulings.sh" "$HERE/../../../.claude/hooks/ai-dlc-standing-rulings.sh"; do
  [ -f "$_c" ] && { SR="$(cd "$(dirname "$_c")" && pwd)/ai-dlc-standing-rulings.sh"; break; }
done
[ -n "$SR" ] || { echo "FIXTURE ERROR: ai-dlc-standing-rulings.sh not found in either layout" >&2; exit 2; }
grep -q '^srh_main() {$' "$SR"; _wd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SR"; _wg=$?
if [ "$_wd" -gt 1 ] || [ "$_wg" -gt 1 ]; then echo "FIXTURE ERROR: cannot read $SR" >&2; exit 2; fi
if [ "$_wd$_wg" != 00 ]; then echo "SKIP: $SR is not yet wrapped (srh_main and the source guard); the fixture ships ahead of its subject"; fx_skip_exit "$HERE"; fi
echo "HERMETIC-CONSUMED $SR"
WORK="$(mktemp -d)" || exit 2
trap 'rm -rf "$WORK"' EXIT
export CLAUDE_PROJECT_DIR="$WORK/proj"; mkdir -p "$CLAUDE_PROJECT_DIR"
echo "HERMETIC-CONSUMED $(cd "$(dirname "$HOOK")" && pwd)/ai-dlc-context-provenance.sh"

# q <header> <question text> <label>... -> one question object
q() { local h="$1" t="$2"; shift 2; printf '%s\n' "$@" | jq -R . | jq -sc --arg h "$h" --arg t "$t" '{header:$h, question:$t, options:(map({label:., description:"d"}))}'; }
# call <question-json>... -> OUT, RC (in process)
call() {
  local qs; qs="$(printf '%s,' "$@")"
  PAYLOAD="$(jq -nc --argjson qs "[${qs%,}]" '{tool_name:"AskUserQuestion", tool_input:{questions:$qs}}')"
  OUT="$(printf '%s' "$PAYLOAD" | inproc_run "$HOOK" ashape_main 2>"$WORK/err")"; RC=$?
}
decision() { printf '%s' "$OUT" | jq -r '.hookSpecificOutput.permissionDecision // empty'; }
reason() { printf '%s' "$OUT" | jq -r '.hookSpecificOutput.permissionDecisionReason // empty'; }
context() { printf '%s' "$OUT" | jq -r '.hookSpecificOutput.additionalContext // empty'; }
# silent <name>: rc 0 and no output (the twin cells), after a positive control that the hook ran is supplied by the deny cells
silent() { if [ "$RC" -eq 0 ] && [ -z "$OUT" ]; then ok "$1"; else bad "$1 (rc=$RC out=[$OUT])"; fi; }
denies() { if [ "$RC" -eq 0 ] && [ "$(decision)" = deny ]; then ok "$1"; else bad "$1 (rc=$RC out=[$OUT])"; fi; }

LOC="see core/a.sh:12"
# R1: badged
call "$(q H1 "keep it? $LOC" 'Keep (Recommended)' 'Drop')"
silent "R1 a badged question with a path:line is silent"
# R2: two questions, second unbadged
call "$(q H1 "keep it? $LOC" 'Keep (Recommended)' 'Drop')" "$(q H2 "which? $LOC" 'A' 'B')"
denies "R2 a call carrying one unbadged question is denied"
R="$(reason)"
case "${R%%$'\n'*}" in 'ask-shape: question 2 "H2": mark one option "(Recommended)" or end the question text with "UNBADGED: <reason>".') ok "R2 the deny's FIRST line alone is the fix, naming question 2 and its header" ;; *) bad "R2 reason does not name question 2/H2: $R" ;; esac
case "$R" in *'question 1 "'*) bad "R2 the deny names the BADGED question 1: $R" ;; *) ok "R2 the deny does not name the badged question 1" ;; esac
case "$R" in *'UNBADGED: <reason>'*'(Recommended)'*|*'(Recommended)'*'UNBADGED: <reason>'*) ok "R2 the reason states both ways to comply" ;; *) bad "R2 reason lacks the two ways: $R" ;; esac
case "$R" in *'never edit an option label a program printed'*|*'Never edit an option label a program printed'*) ok "R2 the reason forbids editing a program-printed label" ;; *) bad "R2 reason lacks the printed-label sentence" ;; esac
case "$R" in *'SR-<n>'*) ok "R2 the reason names the standing-rulings escape combination" ;; *) bad "R2 reason lacks the SR escape note" ;; esac
case "$R" in *'route A'*|*'DP-'*) bad "R2 the reason mentions route A" ;; *) ok "R2 the reason does not mention route A" ;; esac
if printf '%s' "$OUT" | jq -e '.hookSpecificOutput.hookEventName == "PreToolUse" and (.hookSpecificOutput | has("additionalContext") | not)' >/dev/null 2>&1; then
  ok "R2 the deny JSON has the sibling's shape (PreToolUse, permissionDecision, reason)"; else bad "R2 deny JSON shape differs: $OUT"; fi
# P3: the deny carries the reminder only when a question lacks a locator
case "$R" in *'carry none'*) bad "P3 the deny reminds about path:line although every question carries one" ;; *) ok "P3 deny with locators present carries no path:line reminder" ;; esac
call "$(q H2 "which?" 'A' 'B')"
denies "P3 an unbadged question with no locator is denied"
case "$(reason)" in *'(advisory; not required to pass)'*'question(s) 1 carry none'*) ok "P3 the deny reason carries the path:line reminder, marked advisory (one output)" ;; *) bad "P3 deny reason lacks the reminder: $(reason)" ;; esac
# R3: UNBADGED escape clears the deny, whatever the options say
call "$(q H3 "keep it? UNBADGED: locks LR-2 $LOC" 'A' 'B')"
silent "R3 UNBADGED: <reason> clears an unbadged question"
call "$(q H3 "keep it? UNBADGED: locks LR-2 $LOC" 'Keep (recommended)' 'Drop')"
silent "R3 UNBADGED: clears a question whose only badge is lowercase"
call "$(q H3 "UNBADGED: re-approval of the printed set $LOC" 'Approve 3 rows exactly as printed' 'Reject')"
silent "R3 UNBADGED: clears a question whose label a program printed"
call "$(q H3 "LR-S1-2 (lead interpretation): UNBADGED: owner value $LOC not SR-4: other" 'Yes' 'No')"
silent "R3 UNBADGED: after an LR- opening, combined with not SR-<n>:, clears"
# R4: empty reason
call "$(q H4 "keep it? UNBADGED: $LOC" 'A' 'B')"
silent "R4 twin: UNBADGED: then a locator word is a reason"
call "$(q H4 "keep it? UNBADGED:" 'A' 'B')"
denies "R4 UNBADGED: with nothing after it is denied"
call "$(q H4 "keep it? UNBADGED:   " 'A' 'B')"
denies "R4 UNBADGED: followed by spaces only is denied"
# R5, R6
call "$(q H5 "keep it? $LOC" 'Keep (recommended)' 'Drop')"
denies "R5 a lowercase (recommended) is denied"
call "$(q H6 "keep it? $LOC" 'Keep (Recommended) as is' 'Drop')"
denies "R6 (Recommended) mid-label is denied"
# R7: an EMPTY header must not shift the tab-split fields (tab is IFS whitespace): deny twin and allow twin, one property apart
call "$(q '' "keep it? $LOC" 'A' 'B')"
denies "R7 an unbadged question with an EMPTY header and a path:line is denied"
case "$(reason)" in 'ask-shape: question 1 "": mark one option'*) ok "R7 the deny names question 1 with its empty header" ;; *) bad "R7 deny does not name question 1 \"\": $(reason)" ;; esac
call "$(q '' "keep it? $LOC" 'A (Recommended)' 'B')"
silent "R7 twin: a badged question with an EMPTY header and a path:line is silent"
# P1, P2
call "$(q H7 "keep it?" 'Keep (Recommended)' 'Drop')" "$(q H8 "and this? $LOC" 'A (Recommended)' 'B')"
if [ "$RC" -eq 0 ] && [ -z "$(decision)" ] && [[ "$(context)" == *'question(s) 1 carry none'* ]]; then
  ok "P1 an allowed call with a locator-free question 1 yields additionalContext naming index 1 and no decision"
  case "$(context)" in '[AI-DLC-HOOK-PROVENANCE '*) ok "P1 the context opens with the provenance marker line" ;; *) bad "P1 the context is not marked: $(context)" ;; esac
else bad "P1 no reminder / a decision was given: $OUT"; fi
call "$(q H7 "keep it? $LOC" 'Keep (Recommended)' 'Drop')"
silent "P2 every question carrying a path:line gives no output"
call "$(q H7 "kept at T20:36 with ratio 3:1, still keep it?" 'Keep (Recommended)' 'Drop')"
if [ "$RC" -eq 0 ] && [ -z "$(decision)" ] && [[ "$(context)" == *'question(s) 1 carry none'* ]]; then
  ok "P2 near-miss: a timestamp (T20:36) and a ratio (3:1) are not a path:line, so the warning still fires"
else bad "P2 near-miss: a timestamp or ratio was read as a locator: $OUT"; fi
call "$(q H7 "kept in Makefile:7 and src/x:9, still keep it?" 'Keep (Recommended)' 'Drop')"
silent "P2 a slash path and a dotted file each count as a locator"
# F: fail open
OUT="$(printf '%s' '{"tool_name":"AskUserQuestion","tool_input":{"questions":[{"header":"x","questi' | inproc_run "$HOOK" ashape_main 2>/dev/null)"; RC=$?
silent "F1 a malformed payload fails open"
OUT="$(printf '%s' '{"tool_name":"AskUserQuestion","tool_input":{}}' | inproc_run "$HOOK" ashape_main 2>/dev/null)"; RC=$?
silent "F2 no questions array fails open"
OUT="$(printf '%s' '{"tool_name":"Bash","tool_input":{"command":"ls"}}' | inproc_run "$HOOK" ashape_main 2>/dev/null)"; RC=$?
silent "F3 another tool is not judged"
call "$(q H9 "keep it?" 'A' 'B')"
CTRL_PAYLOAD="$PAYLOAD"
[ "$(decision)" = deny ] || bad "F4 CONTROL: the payload that denies did not deny, so the jq-absent silence below proves nothing"
OUT="$(printf '%s' "$CTRL_PAYLOAD" | PATH=/var/empty inproc_run "$HOOK" ashape_main 2>/dev/null)"; RC=$?
silent "F4 jq absent (PATH=/var/empty) on the payload that denies fails open"

# --- the round trip with the standing-rulings hook (e2e cells of cells.decl) ------------------------------------------
# The deny the standing-rulings hook prints prescribes a re-ask carrying `not SR-<n>: <reason>`; that re-ask must then pass BOTH
# hooks. The reader is a stub under a scratch root (the record is not this fixture's subject; the hook still starts it as a
# child); the SR hook is driven in process (srh_main), one in-process pass of it, logged under its own path.
SRROOT="$WORK/srroot"; mkdir -p "$SRROOT/core/scripts"
cat > "$SRROOT/core/scripts/standing-rulings.sh" <<'EOS'
#!/usr/bin/env bash
[ "${1:-}" = lookup ] && [ "${2:-}" = "Delete 3/5" ] || exit 1
printf '### SR-7\n- ruling: delete the stale rows\n- scope: x\n- status: active\n- source: s1\n- match: Delete 3/5\n'
EOS
srcall() { # <cell id> <payload> -> SROUT, SRRC (in process; INPROC_LOADED is empty in the subshell so the copy is sourced there and logged as this hook's pass)
  SROUT="$(printf '%s' "$2" | ( INPROC_LOADED=""; AI_DLC_PROJECT_ROOT="$SRROOT" inproc_run "$SR" srh_main ) 2>/dev/null)"; SRRC=$?
}
mkp() { jq -nc --argjson qs "[$1]" '{tool_name:"AskUserQuestion", tool_input:{questions:$qs}}'; }
srcall sr-deny "$(mkp "$(q 'Delete 3/5' "delete? $LOC" 'Yes (Recommended)' 'No')")"
SRD="$(printf '%s' "$SROUT" | jq -r '.hookSpecificOutput.permissionDecisionReason // empty')"
SRN="$(printf '%s' "$SRD" | grep -o 'not SR-[0-9]*:' | head -n 1)"
if [ "$SRRC" -eq 0 ] && [ -n "$SRD" ] && [ "$SRN" = 'not SR-7:' ]; then ok "RT1 the standing-rulings hook denies a matched header and prescribes the \`not SR-7:\` re-ask"
else bad "RT1 no standing-rulings deny to round-trip from (rc=$SRRC out=[$SROUT])"; fi
case "$SRD" in *'(Recommended)'*'UNBADGED: <reason>'*'ai-dlc-ask-shape.sh'*) ok "RT1 the deny text tells the lead the re-ask also needs a badge or UNBADGED: <reason>" ;; *) bad "RT1 the standing-rulings deny text does not mention the badge/UNBADGED requirement: $SRD" ;; esac
# the re-ask the deny prescribes, plus UNBADGED: -> both hooks allow
RQ="$(q 'Delete 3/5' "delete? $SRN the ruling does not decide this $LOC UNBADGED: owner value" 'Yes' 'No')"
srcall sr-reask-unbadged "$(mkp "$RQ")"
[ "$SRRC" -eq 0 ] && [ -z "$SROUT" ] && SRA=ok || SRA=bad
call "$RQ"
[ "$RC" -eq 0 ] && [ -z "$OUT" ] && ASA=ok || ASA=bad
if [ "$SRA$ASA" = okok ]; then ok "RT2 the prescribed re-ask plus UNBADGED: is allowed by BOTH hooks"; else bad "RT2 re-ask with UNBADGED: refused (SR=$SRA ask-shape=$ASA out=[$SROUT$OUT])"; fi
# ... or plus a badge
RQ="$(q 'Delete 3/5' "delete? $SRN the ruling does not decide this $LOC" 'Yes (Recommended)' 'No')"
srcall sr-reask-badged "$(mkp "$RQ")"
[ "$SRRC" -eq 0 ] && [ -z "$SROUT" ] && SRA=ok || SRA=bad
call "$RQ"
[ "$RC" -eq 0 ] && [ -z "$OUT" ] && ASA=ok || ASA=bad
if [ "$SRA$ASA" = okok ]; then ok "RT3 the prescribed re-ask plus a (Recommended) badge is allowed by BOTH hooks"; else bad "RT3 re-ask with a badge refused (SR=$SRA ask-shape=$ASA out=[$SROUT$OUT])"; fi
# control: the escape alone clears the standing-rulings hook and NOT the ask-shape hook
RQ="$(q 'Delete 3/5' "delete? $SRN the ruling does not decide this $LOC" 'Yes' 'No')"
srcall sr-reask-bare "$(mkp "$RQ")"
[ "$SRRC" -eq 0 ] && [ -z "$SROUT" ] && SRA=ok || SRA=bad
call "$RQ"
if [ "$SRA" = ok ] && [ "$(decision)" = deny ]; then ok "RT4 control: the escape alone clears standing-rulings but ask-shape still denies, so RT2/RT3 needed the badge or UNBADGED:"
else bad "RT4 control: expected SR allow + ask-shape deny (SR=$SRA decision=$(decision))"; fi

# --- the cli cells (cells.decl): the hook started as a PROGRAM once per distinct outcome ---------------------------
EQ="$WORK/eq"; mkdir -p "$EQ"
eqs() { # <id> <payload>: the standing-rulings hook, in process and as a program, on the stub reader
  local id="$1"
  printf '%s' "$2" > "$EQ/$id.in"
  ( INPROC_LOADED=""; AI_DLC_PROJECT_ROOT="$SRROOT" inproc_run "$SR" srh_main ) < "$EQ/$id.in" > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  FXCELL="$id" AI_DLC_PROJECT_ROOT="$SRROOT" bash "$SR" < "$EQ/$id.in" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc"
}
eqv() { # <id> <payload>
  local id="$1"
  printf '%s' "$2" > "$EQ/$id.in"
  inproc_run "$HOOK" ashape_main < "$EQ/$id.in" > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  FXCELL="$id" bash "$HOOK" < "$EQ/$id.in" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc"
}
mk() { jq -nc --argjson qs "[$1]" '{tool_name:"AskUserQuestion", tool_input:{questions:$qs}}'; }
if eqv cli-deny "$(mk "$(q H1 "keep it?" 'A' 'B')")" && [ "$(jq -r '.hookSpecificOutput.permissionDecision' "$EQ/cli-deny.cl.out")" = deny ]; then
  ok "cli-deny: the program denies exactly as the in-process call does (stdout, stderr, exit)"
else bad "cli-deny: the program and the in-process call differ, or no deny"; fi
if eqv cli-warn "$(mk "$(q H1 "keep it?" 'A (Recommended)' 'B')")" && grep -q 'carry none' "$EQ/cli-warn.cl.out"; then
  ok "cli-warn: the program warns exactly as the in-process call does"
else bad "cli-warn: the program and the in-process call differ, or no warning"; fi
if eqv cli-silent "$(mk "$(q H1 "keep it? $LOC" 'A (Recommended)' 'B')")" && [ ! -s "$EQ/cli-silent.cl.out" ] && [ "$(cat "$EQ/cli-silent.cl.rc")" = 0 ]; then
  ok "cli-silent: the program is silent exactly as the in-process call is"
else bad "cli-silent: the program and the in-process call differ, or it printed"; fi
if ! cmp -s "$EQ/cli-deny.cl.out" "$EQ/cli-silent.cl.out" && ! cmp -s "$EQ/cli-warn.cl.out" "$EQ/cli-silent.cl.out"; then
  ok "cli cells discriminate: deny, warn and silent give three different outputs"
else bad "cli cells do not discriminate"; fi
SRQ="$(q 'Delete 3/5' "delete? $LOC" 'Yes (Recommended)' 'No')"
if eqs cli-sr-deny "$(mkp "$SRQ")" && [ "$(jq -r '.hookSpecificOutput.permissionDecision' "$EQ/cli-sr-deny.cl.out")" = deny ]; then
  ok "cli-sr-deny: the standing-rulings program denies exactly as the in-process call does (stdout, stderr, exit)"
else bad "cli-sr-deny: the program and the in-process call differ, or no deny"; fi
SRQ="$(q 'Delete 3/5' "delete? not SR-7: the ruling does not decide this $LOC" 'Yes (Recommended)' 'No')"
if eqs cli-sr-pass "$(mkp "$SRQ")" && [ ! -s "$EQ/cli-sr-pass.cl.out" ] && [ "$(cat "$EQ/cli-sr-pass.cl.rc")" = 0 ]; then
  ok "cli-sr-pass: the standing-rulings program is silent exactly as the in-process call is"
else bad "cli-sr-pass: the program and the in-process call differ, or it printed"; fi
if ! cmp -s "$EQ/cli-sr-deny.cl.out" "$EQ/cli-sr-pass.cl.out"; then ok "cli-sr cells discriminate: a deny and a pass give different outputs"
else bad "cli-sr cells do not discriminate"; fi
report_end ask-shape-hook
