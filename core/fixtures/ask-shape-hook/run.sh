#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# ask-shape-hook — drive the REAL ai-dlc-ask-shape.sh hook (PreToolUse: AskUserQuestion) with synthesized payloads.
#
# THE DEFECT. Rule 11 says every question badges one option `(Recommended)` and cites each premise it states as fact, and
# nothing held a call to it: asks reached the operator carrying neither. The hook DENIES a call with a question that has no
# badged option (arm R, no escape) or no premise locator and no closing `No premise: <reason>` (arm P), in one reason.
#
# EVERY DENY CELL HAS ITS ALLOW TWIN ONE PROPERTY APART, in the same run, and a deny must never wedge a correct ask:
#   R1  badged question with a path:line                 -> silent (twin of every deny below)
#   R2  two questions, the second unbadged               -> deny naming question 2 and its header, not question 1
#   R3  `UNBADGED: <reason>` in the question text        -> deny: it is no escape (twin: the same question badged, silent;
#       a program-printed label badged by appending ` (Recommended)`, silent)
#   R5  `(recommended)` lowercase                        -> deny
#   R6  `(Recommended)` mid-label                        -> deny
#   R7  EMPTY header: unbadged -> deny, badged -> silent  (an empty field must not shift the tab-split fields)
#   P1  badged, no locator                               -> deny on arm P alone, no additionalContext
#   P2  a path:line / dotted file present -> silent; a timestamp or ratio is no locator -> deny
#   P3  unbadged and no locator                          -> ONE deny carrying both arms for the question
#   P4  `No premise: <reason>` ending the text -> silent; blank reason, or the escape mid-text -> deny; it never clears R
#   P5  widened grammar: `<file> ~N`, `<file> ... lines N` -> silent; `<file> ... ~03:00Z` (a time), `~30 min` and
#       `~5%` after a file, `CI/CD ~30min` and `e.g. ~20 min` (no file), `line N` with no file, and a file with its
#       `line N` on the next line -> deny
#   P6  a locator in an option DESCRIPTION -> silent; a locator in an option LABEL only -> deny
#   F   fail open: jq absent, malformed payload, no questions array, another tool -> exit 0, no output
#   CLI the program's own start gives the in-process answer byte for byte (cells.decl)
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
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

# q <header> <question text> <label>... -> one question object (every description "d")
q() { local h="$1" t="$2"; shift 2; printf '%s\n' "$@" | jq -R . | jq -sc --arg h "$h" --arg t "$t" '{header:$h, question:$t, options:(map({label:., description:"d"}))}'; }
# qd <header> <question text> <label> <description> [<label> <description>]... -> one question object
qd() { local h="$1" t="$2"; shift 2; printf '%s\n' "$@" | jq -R . | jq -sc --arg h "$h" --arg t "$t" '{header:$h, question:$t, options:([range(0; length; 2) as $i | {label: .[$i], description: .[$i+1]}])}'; }
# call <question-json>... -> OUT, RC (in process)
call() {
  local qs; qs="$(printf '%s,' "$@")"
  PAYLOAD="$(jq -nc --argjson qs "[${qs%,}]" '{tool_name:"AskUserQuestion", tool_input:{questions:$qs}}')"
  OUT="$(printf '%s' "$PAYLOAD" | inproc_run "$HOOK" ashape_main 2>"$WORK/err")"; RC=$?
}
decision() { printf '%s' "$OUT" | jq -r '.hookSpecificOutput.permissionDecision // empty'; }
reason() { printf '%s' "$OUT" | jq -r '.hookSpecificOutput.permissionDecisionReason // empty'; }
# silent <name>: rc 0 and no output (the twin cells), after a positive control that the hook ran is supplied by the deny cells
silent() { if [ "$RC" -eq 0 ] && [ -z "$OUT" ]; then ok "$1"; else bad "$1 (rc=$RC out=[$OUT])"; fi; }
denies() { if [ "$RC" -eq 0 ] && [ "$(decision)" = deny ]; then ok "$1"; else bad "$1 (rc=$RC out=[$OUT])"; fi; }
# arms <idx>: which arms the reason names for question <idx> -> "R", "P", "RP" or ""
arms() { local r a=""; r="$(reason)"
  case "$r" in *"question $1 \""*'": no option label ends in exactly "(Recommended)"'*) a="R" ;; esac
  case "$r" in *"question $1 \""*'": no premise locator'*) a="${a}P" ;; esac
  printf '%s' "$a"; }
# denies_on <idx> <arms> <name>: a deny whose reason names exactly those arms for question <idx>
denies_on() { local got; got="$(arms "$1")"
  if [ "$RC" -eq 0 ] && [ "$(decision)" = deny ] && [ "$got" = "$2" ]; then ok "$3"; else bad "$3 (want arms=$2 got=$got rc=$RC out=[$OUT])"; fi; }

LOC="see core/a.sh:12"
R_LINE='": no option label ends in exactly "(Recommended)" -- badge the option you recommend.'
# R1: badged
call "$(q H1 "keep it? $LOC" 'Keep (Recommended)' 'Drop')"
silent "R1 a badged question with a path:line is silent"
# R2: two questions, second unbadged
call "$(q H1 "keep it? $LOC" 'Keep (Recommended)' 'Drop')" "$(q H2 "which? $LOC" 'A' 'B')"
denies_on 2 R "R2 a call carrying one unbadged question is denied on arm R for question 2"
R="$(reason)"
case "${R%%$'\n'*}" in "ask-shape: question 2 \"H2${R_LINE}") ok "R2 the deny's FIRST line alone is the fix, naming question 2 and its header" ;; *) bad "R2 reason does not name question 2/H2: $R" ;; esac
case "$R" in *'question 1 "'*) bad "R2 the deny names the BADGED question 1: $R" ;; *) ok "R2 the deny does not name the badged question 1" ;; esac
case "$R" in *'(Recommended)'*'No premise: <reason>'*) ok "R2 the reason states how to comply with both arms" ;; *) bad "R2 reason lacks the two arms' remedies: $R" ;; esac
case "$R" in *UNBADGED*|*'ever edit an option label'*) bad "R2 the reason still offers UNBADGED or forbids badging a printed label: $R" ;; *'appending ` (Recommended)`'*) ok "R2 the reason badges a printed label by appending, and offers no UNBADGED escape" ;; *) bad "R2 reason lacks the printed-label badge sentence: $R" ;; esac
case "$R" in *'SR-<n>'*) ok "R2 the reason names the standing-rulings escape combination" ;; *) bad "R2 reason lacks the SR escape note" ;; esac
case "$R" in *'route A'*|*'DP-'*) bad "R2 the reason mentions route A" ;; *) ok "R2 the reason does not mention route A" ;; esac
if printf '%s' "$OUT" | jq -e '.hookSpecificOutput.hookEventName == "PreToolUse" and (.hookSpecificOutput | has("additionalContext") | not)' >/dev/null 2>&1; then
  ok "R2 the deny JSON has the sibling's shape (PreToolUse, permissionDecision, reason)"; else bad "R2 deny JSON shape differs: $OUT"; fi
# R3: UNBADGED is no escape; its badged twin passes; a program-printed label passes once badged
call "$(q H3 "keep it? UNBADGED: locks LR-2 $LOC" 'A' 'B')"
denies_on 1 R "R3 UNBADGED: <reason> no longer clears an unbadged question"
call "$(q H3 "keep it? UNBADGED: locks LR-2 $LOC" 'A (Recommended)' 'B')"
silent "R3 twin: the same question with a badge is silent"
call "$(q H3 "keep it? UNBADGED: locks LR-2 $LOC" 'Keep (recommended)' 'Drop')"
denies_on 1 R "R3 UNBADGED: beside a lowercase badge is denied"
call "$(q H3 "LR-S1-2 (lead interpretation): owner value $LOC not SR-4: other" 'Re-approve 0123456789ab, run apply (Recommended)' 'No')"
silent "R3 a program-printed label badged by appending, after an LR- opening and a not SR-<n>:, is silent"
# R4: exactly one badge per question. The twin is R2's shape: two questions with one badge each
call "$(q H4 "keep it? $LOC" 'Keep (Recommended)' 'Drop (Recommended)' 'Later')"
case "$(decision)|$(reason)" in 'deny|ask-shape: question 1 "H4": 2 option labels end in "(Recommended)" -- badge exactly one'*) ok "R4 two badges on one question are denied, counted and named" ;;
  *) bad "R4 two badges on one question passed or were not named: $OUT" ;; esac
call "$(q H4 "keep it? $LOC" 'Keep (Recommended)' 'Drop')" "$(q H4b "and? $LOC" 'A' 'B (Recommended)')"
silent "R4 twin: two questions with one badge each are silent"
# R5, R6
call "$(q H5 "keep it? $LOC" 'Keep (recommended)' 'Drop')"
denies_on 1 R "R5 a lowercase (recommended) is denied"
call "$(q H6 "keep it? $LOC" 'Keep (Recommended) as is' 'Drop')"
denies_on 1 R "R6 (Recommended) mid-label is denied"
# R7: an EMPTY header must not shift the tab-split fields (tab is IFS whitespace): deny twin and allow twin, one property apart
call "$(q '' "keep it? $LOC" 'A' 'B')"
denies_on 1 R "R7 an unbadged question with an EMPTY header and a path:line is denied on arm R only"
case "$(reason)" in "ask-shape: question 1 \"${R_LINE}"*) ok "R7 the deny names question 1 with its empty header" ;; *) bad "R7 deny does not name question 1 \"\": $(reason)" ;; esac
call "$(q '' "keep it? $LOC" 'A (Recommended)' 'B')"
silent "R7 twin: a badged question with an EMPTY header and a path:line is silent"
# P1: badged, no locator -> deny on P alone; the twin R1 carries the locator
call "$(q H7 "keep it?" 'Keep (Recommended)' 'Drop')" "$(q H8 "and this? $LOC" 'A (Recommended)' 'B')"
denies_on 1 P "P1 a badged question with no locator is denied on arm P alone"
case "$(reason)" in *'question 2 "'*) bad "P1 the deny names question 2, which carries a locator: $(reason)" ;; *) ok "P1 the deny does not name the located question 2" ;; esac
if printf '%s' "$OUT" | jq -e '.hookSpecificOutput | has("additionalContext") | not' >/dev/null 2>&1; then ok "P1 the P deny carries no additionalContext (the advisory path is gone)"; else bad "P1 additionalContext present: $OUT"; fi
# P2
call "$(q H7 "kept at T20:36 with ratio 3:1, still keep it?" 'Keep (Recommended)' 'Drop')"
denies_on 1 P "P2 near-miss: a timestamp (T20:36) and a ratio (3:1) are not a path:line, so arm P denies"
call "$(q H7 "kept in Makefile:7 and src/x:9, still keep it?" 'Keep (Recommended)' 'Drop')"
silent "P2 a slash path and a dotted file each count as a locator"
# P3: both arms in one reason
call "$(q H2 "which?" 'A' 'B')"
denies_on 1 RP "P3 an unbadged question with no locator is denied with both arms in one reason"
# P4: No premise:
call "$(q H4 "keep the default? No premise: a preference, no fact is stated" 'Keep (Recommended)' 'Change')"
silent "P4 No premise: <reason> ending the question text clears arm P"
call "$(q H4 "keep the default? No premise:   " 'Keep (Recommended)' 'Change')"
denies_on 1 P "P4 No premise: with a blank reason is denied"
call "$(q H4 "No premise: a preference
keep the default?" 'Keep (Recommended)' 'Change')"
denies_on 1 P "P4 No premise: on the first line with the question after it does not end the text: denied"
call "$(q H4 "keep the default? No premise: a preference" 'Keep' 'Change')"
denies_on 1 R "P4 No premise: never clears arm R: unbadged is denied on R alone"
# P5: the widened grammar
call "$(q H5 "the loop in execution.py ~3958 retries, keep it?" 'Keep (Recommended)' 'Drop')"
silent "P5 <file> ~N is a locator"
call "$(q H5 "rule-11.md ~120 says so, keep it?" 'Keep (Recommended)' 'Drop')"
silent "P5 a second <file> ~N is a locator"
for _sz in '~231,224 B' '~231 KB' '~900 bytes' '~4k'; do
  call "$(q H5 "gate-validation.md is $_sz, keep it?" 'Keep (Recommended)' 'Drop')"
  denies_on 1 P "P5 near-miss: <file> ... $_sz is a size, not a line: denied"
done
call "$(q H5 "strategy-rows.sh writes it at lines 110 and 112, keep it?" 'Keep (Recommended)' 'Drop')"
silent "P5 <file> ... lines N is a locator"
call "$(q H5 "deploy.yml runs at ~03:00Z, keep it?" 'Keep (Recommended)' 'Drop')"
denies_on 1 P "P5 near-miss: <file> ... ~03:00Z is a time, not a line: denied"
call "$(q H5 "CI/CD takes ~30min, keep it?" 'Keep (Recommended)' 'Drop')"
denies_on 1 P "P5 near-miss: CI/CD ~30min, a slash word with no file extension, is denied"
call "$(q H5 "the check is quick, e.g. ~20 min, keep it?" 'Keep (Recommended)' 'Drop')"
denies_on 1 P "P5 near-miss: e.g. ~20 min, an abbreviation, is no file name: denied"
call "$(q H5 "CI/CD stage ~3 fails, keep it?" 'Keep (Recommended)' 'Drop')"
denies_on 1 P "P5 near-miss: CI/CD ~3 with no unit: a slash word with no extension is no file name, denied"
call "$(q H5 "the check is quick, e.g. ~20 of them, keep it?" 'Keep (Recommended)' 'Drop')"
denies_on 1 P "P5 near-miss: e.g. ~20 with no unit: an abbreviation is no file name, denied"
call "$(q H5 "deploy.yml takes ~30 min to run, keep it?" 'Keep (Recommended)' 'Drop')"
denies_on 1 P "P5 near-miss: <file> ... ~30 min is a duration, not a line: denied"
call "$(q H5 "deploy.yml fails ~5% of runs, keep it?" 'Keep (Recommended)' 'Drop')"
denies_on 1 P "P5 near-miss: <file> ... ~5% is a ratio, not a line: denied"
call "$(q H5 "the snapshot line 36 says so, keep it?" 'Keep (Recommended)' 'Drop')"
denies_on 1 P "P5 near-miss: line N with no file name is denied"
call "$(q H5 "strategy-rows.sh says so
at line 40, keep it?" 'Keep (Recommended)' 'Drop')"
denies_on 1 P "P5 near-miss: the file name and its line N on different lines is denied"
# P6: option descriptions
call "$(qd H6 "keep it?" 'Keep (Recommended)' "the guard at core/a.sh:12 stays" 'Drop' 'd')"
silent "P6 a locator in an option description clears arm P"
call "$(qd H6 "keep it?" 'Keep core/a.sh:12 (Recommended)' 'd' 'Drop' 'd')"
denies_on 1 P "P6 near-miss: a locator in an option label only is denied"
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
case "$SRD" in *UNBADGED*) bad "RT1 the standing-rulings deny text still offers UNBADGED: $SRD" ;; *'(Recommended)'*'No premise: <reason>'*'ai-dlc-ask-shape.sh'*) ok "RT1 the deny text tells the lead the re-ask also needs a badge and a locator or No premise: <reason>" ;; *) bad "RT1 the standing-rulings deny text does not mention the badge and locator requirement: $SRD" ;; esac
# the re-ask the deny prescribes, badged, stating no premise -> both hooks allow
RQ="$(q 'Delete 3/5' "delete? $SRN the ruling does not decide this. No premise: a preference" 'Yes (Recommended)' 'No')"
srcall sr-reask-nopremise "$(mkp "$RQ")"
[ "$SRRC" -eq 0 ] && [ -z "$SROUT" ] && SRA=ok || SRA=bad
call "$RQ"
[ "$RC" -eq 0 ] && [ -z "$OUT" ] && ASA=ok || ASA=bad
if [ "$SRA$ASA" = okok ]; then ok "RT2 the prescribed re-ask, badged and ending on No premise:, is allowed by BOTH hooks"; else bad "RT2 re-ask with No premise: refused (SR=$SRA ask-shape=$ASA out=[$SROUT$OUT])"; fi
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
if [ "$SRA" = ok ] && [ "$(decision)" = deny ]; then ok "RT4 control: the escape alone clears standing-rulings but ask-shape still denies, so RT2/RT3 needed the badge"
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
if eqv cli-deny "$(mk "$(q H1 "keep it? $LOC" 'A' 'B')")" && [ "$(jq -r '.hookSpecificOutput.permissionDecision' "$EQ/cli-deny.cl.out")" = deny ]; then
  ok "cli-deny: the program denies exactly as the in-process call does (stdout, stderr, exit)"
else bad "cli-deny: the program and the in-process call differ, or no deny"; fi
if eqv cli-deny-p "$(mk "$(q H1 "keep it?" 'A (Recommended)' 'B')")" && [ "$(jq -r '.hookSpecificOutput.permissionDecision' "$EQ/cli-deny-p.cl.out")" = deny ] && grep -q 'no premise locator' "$EQ/cli-deny-p.cl.out"; then
  ok "cli-deny-p: the program denies on arm P exactly as the in-process call does"
else bad "cli-deny-p: the program and the in-process call differ, or no arm-P deny"; fi
if eqv cli-silent "$(mk "$(q H1 "keep it? $LOC" 'A (Recommended)' 'B')")" && [ ! -s "$EQ/cli-silent.cl.out" ] && [ "$(cat "$EQ/cli-silent.cl.rc")" = 0 ]; then
  ok "cli-silent: the program is silent exactly as the in-process call is"
else bad "cli-silent: the program and the in-process call differ, or it printed"; fi
if ! cmp -s "$EQ/cli-deny.cl.out" "$EQ/cli-silent.cl.out" && ! cmp -s "$EQ/cli-deny-p.cl.out" "$EQ/cli-silent.cl.out" && ! cmp -s "$EQ/cli-deny.cl.out" "$EQ/cli-deny-p.cl.out"; then
  ok "cli cells discriminate: an R deny, a P deny and silence give three different outputs"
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
