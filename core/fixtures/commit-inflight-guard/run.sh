#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# commit-inflight-guard — drive the REAL ai-dlc-commit-inflight-guard.sh (PreToolUse: Bash) in process with
# synthesized payloads, over seeded worlds: a lead tree and an other tree (both git repositories), the lead's
# pipeline snapshot, a session transcript, spawn meta sidecars and the spawn ledger.
#
# THE DEFECT. A lead `git commit` mid-wave runs a pre-commit framework that stashes unstaged files around its hooks
# and rolls back every file a live teammate is writing. The guard denies a commit into the lead tree while a
# dispatched teammate is live. Every DENY cell has its PASS twin one property apart, in the same run:
#   D   in-flight row -> deny; the row delivered-reachable or stopped -> pass; no snapshot -> pass;
#       two in-flight rows beside a delivered one -> deny counting 2
#   G   `echo "git commit"` (with and without arguments), `git commit-tree`, `git commit --dry-run` -> pass; `git commit -n`, `git -c k=v commit` -> deny;
#       a commit after a `"..\"don't\".."` argument -> deny, the same text with the commit inside that string -> pass
#   T   `git -C <other>` -> pass; `cd <other> &&` -> pass; `cd <other> && git -C <lead>` -> deny; a `cd <other>` inside
#       `$( )` before a commit -> deny, inside the commit's own `( )` -> pass; an unresolvable `-C` target (an unexpanded
#       `$W`, a missing directory) -> judged as the payload cwd: deny from the lead, pass from the other tree
#   W   the target is the payload cwd, never the process cwd: both swapped, the verdict follows the payload
#   A   caller's own row -> pass; a sibling's row -> deny, with the subagent's do-not-retry text
#   O   open dispatch (transcript + ledger + meta, no stop record): no row, no notification -> deny; a row of any
#       status -> pass, a hyphenated or `call_` id included; a stop record -> pass; a completed task-notification (user record, request-blob text) -> pass;
#       a failed one -> deny; no readable harness-origin schema -> the notification does not count, deny; the
#       caller is that dispatch -> pass; the deny prescribes the --row-add row that clears
#       it, and that row applied -> pass; a name-only in-flight row and its dispatch -> one teammate, --row-replace;
#       a name two rows share -> not joined, and the text says so
#   U   an /ai-dlc-update session (I126 marker) -> pass; an /ai-dlc session -> deny; an `api-request-blob` line
#       carrying an older marker decides neither way
#   S   a non-commit payload and a commit with nothing live write no stdout and 0 stderr bytes, in process and as a
#       started program (the cli-pass cell)
#   J   jq absent: an in-flight row -> deny (fail closed); the row delivered -> pass
#   B   every line between the guard's COMMIT-GRAMMAR markers is a whole line of ai-dlc-advisor-gate.sh; span non-empty
#   CLI the program's own start gives the in-process answer byte for byte (cells.decl)
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset CLAUDE_PROJECT_DIR
HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }
HD=""
for _c in "$HERE/../../hooks" "$HERE/../../../.claude/hooks"; do
  [ -f "$_c/ai-dlc-commit-inflight-guard.sh" ] && { HD="$(cd "$_c" && pwd)"; break; }
done
if [ -z "$HD" ]; then echo "SKIP: subject ai-dlc-commit-inflight-guard.sh is absent (ships ahead of its subject)"; fx_skip_exit "$HERE"; fi
HOOK="$HD/ai-dlc-commit-inflight-guard.sh"; LIB="$HD/ai-dlc-handoff-pending.sh"; GATE="$HD/ai-dlc-advisor-gate.sh"
for _f in "$LIB" "$GATE"; do [ -r "$_f" ] || { echo "FIXTURE ERROR: $_f not readable beside the guard" >&2; exit 2; }; done
command -v jq >/dev/null 2>&1 || { echo "FIXTURE ERROR: jq not found; the fixture builds its payloads with it" >&2; exit 2; }
echo "commit-inflight-guard: $HOOK"
echo "HERMETIC-CONSUMED $HOOK"
echo "HERMETIC-CONSUMED $LIB"
grep -q '^cig_main() {$' "$HOOK"; _wd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$HOOK"; _wg=$?
if [ "$_wd" -gt 1 ] || [ "$_wg" -gt 1 ]; then echo "FIXTURE ERROR: cannot read $HOOK" >&2; exit 2; fi
[ "$_wd$_wg" = 00 ] || { echo "  FAIL $HOOK lacks \`cig_main() {\` or the column-0 source guard"; echo "commit-inflight-guard: FAIL (1 assertion(s))"; exit 1; }
inproc_load "$HOOK" || { echo "FIXTURE BROKEN: sourcing $HOOK defined nothing" >&2; exit 2; }

WORK="$(mktemp -d)" || exit 2
trap 'rm -rf "$WORK"' EXIT
WORK="$(cd "$WORK" && pwd -P)"
P="$WORK/proj"; O="$WORK/other"; S="$P/_bmad-output"
world_git init -q "$P" && world_git init -q "$O" || { echo "FIXTURE BROKEN: git init failed" >&2; exit 2; }
[ -d "$P/.git" ] && [ -d "$O/.git" ] || { echo "FIXTURE BROKEN: a world is not a repository" >&2; exit 2; }
mkdir -p "$S" || exit 2
# The harness-origin declaration the guard resolves its notification prefix from, installed into the world the way
# install.sh lays it out (.claude/schemas/), from beside the hooks directory in either layout.
SCH="$(cd "$HD/../schemas" 2>/dev/null && pwd)/harness-origin.json"
[ -r "$SCH" ] || { echo "FIXTURE ERROR: $SCH not readable" >&2; exit 2; }
mkdir -p "$P/.claude/schemas" && cp "$SCH" "$P/.claude/schemas/harness-origin.json" || exit 2

# snap <row>... -> the In-Flight table, one data row per argument (`<agent cell> | <status>`), as ai-dlc-inflight-row.sh writes it
snap() {
  { printf '# Pipeline Snapshot\n\n## In-Flight Teammates\n\n| Agent | Role | Deliverable | Dispatched | Status |\n|---|---|---|---|---|\n'
    for _r in "$@"; do printf '| %s | dev | docs/x.md | 2026-12-12T05:40:00Z | %s |\n' "${_r%% | *}" "${_r#* | }"; done
    printf '\n## Next Action\n\nwork\n'; } > "$S/pipeline-snapshot.md"
}
# call <command> [agent_id] [transcript] [payload cwd] -> OUT, RC, V (DENY | PASS | OTHER), in process
call() {
  PAYLOAD="$(jq -cn --arg c "$1" --arg a "${2:-}" --arg t "${3:-}" --arg cwd "${4:-$P}" \
    '{hook_event_name:"PreToolUse", tool_name:"Bash", tool_input:{command:$c}, cwd:$cwd, transcript_path:$t}
     + (if $a == "" then {} else {agent_id:$a} end)')"
  OUT="$(printf '%s' "$PAYLOAD" | AI_DLC_PROJECT_ROOT="$P" inproc_run "$HOOK" cig_main 2>"$WORK/err")"; RC=$?
  verdict
}
verdict() {
  if [ "$RC" -eq 0 ] && [ -z "$OUT" ]; then V=PASS
  elif [ "$RC" -eq 0 ] && [ "$(printf '%s' "$OUT" | jq -r '.hookSpecificOutput.permissionDecision // empty' 2>/dev/null)" = deny ]; then V=DENY
  else V=OTHER; fi
}
reason() { printf '%s' "$OUT" | jq -r '.hookSpecificOutput.permissionDecisionReason // empty'; }
is() { # <expected verdict> <name>
  if [ "$V" = "$1" ]; then ok "$2"; else bad "$2 (expected $1, got $V rc=$RC out=[$OUT] err=[$(cat "$WORK/err")])"; fi
}

# --- D: the row status decides -----------------------------------------------------------------------------------
snap 'a1 toolu_A1 | in-flight, since 05:40'
call "git commit -m x"; is DENY "D1 a lead-tree commit with an in-flight row is denied"
R="$(reason)"
case "$R" in *'a1 toolu_A1 | dev | docs/x.md'*) ok "D1 the deny names the live row" ;; *) bad "D1 the deny does not name the row: $R" ;; esac
case "$R" in *'Defer the commit'*'--row-status a1 delivered-reachable'*'--row-status a1 stopped'*) ok "D1 the lead's deny gives defer and both row remedies for that row" ;; *) bad "D1 lead remedies missing: $R" ;; esac
case "$R" in *'Do not retry'*) bad "D1 the lead's deny carries the subagent's text" ;; *) ok "D1 the lead's deny carries no subagent text" ;; esac
snap 'a1 toolu_A1 | delivered-reachable'
call "git commit -m x"; is PASS "D2 the same row delivered-reachable passes"
snap 'a1 toolu_A1 | stopped'
call "git commit -m x"; is PASS "D3 the same row stopped passes"
snap 'a1 toolu_A1 | delivered-reachable' 'b2 toolu_B2 | in-flight' 'c4 toolu_C4 | in-flight (VERIFY pass)'
call "git commit -m x"; is DENY "D4 two in-flight rows beside a delivered one deny"
case "$(reason)" in *'while 2 dispatched teammate(s) are live'*) ok "D4 the deny counts 2 live teammates" ;; *) bad "D4 count is not 2: $(reason)" ;; esac
mv "$S/pipeline-snapshot.md" "$WORK/snap.held"
call "git commit -m x"; is PASS "D5 no snapshot passes"
mv "$WORK/snap.held" "$S/pipeline-snapshot.md"

# --- G: what is a commit ------------------------------------------------------------------------------------------
snap 'a1 toolu_A1 | in-flight'
call 'echo "git commit"'; is PASS "G1 echo \"git commit\" is not a commit"
call 'echo "git commit -m x"'; is PASS "G1 echo \"git commit -m x\" (a quoted commit with arguments) is not a commit"
call 'git commit-tree HEAD^{tree} -m x'; is PASS "G2 git commit-tree is not a commit"
call 'git commit --dry-run -m x'; is PASS "G3 git commit --dry-run passes"
call 'git commit -n -m x'; is DENY "G4 git commit -n (no-verify) is denied"
call 'git -c core.quotepath=off commit -m x'; is DENY "G5 git -c k=v commit is denied"
call 'git status && git commit -am x'; is DENY "G6 a commit later in a && chain is denied"
# G7: an escaped \" inside double quotes does not close them, so the apostrophe after it opens no single-quoted span
# that swallows the commit up to a later quote (graph's shape: a \"...doesn't...\" argument, a commit, a grep '...').
call $'echo "said \\"don\'t\\" twice" ; git commit -q -m x ; grep -nE \'a|b\' f'; is DENY "G7 a commit after a \\\"don't\\\" double-quoted argument and before a later single-quoted one is denied"
call $'echo "said \\"don\'t\\" twice; git commit -q -m x" ; grep -nE \'a|b\' f'; is PASS "G7 the same text with the commit inside the double-quoted string passes"

# --- T: the target tree -------------------------------------------------------------------------------------------
call "git -C $O commit -m x"; is PASS "T1 git -C <other tree> commit passes"
call "cd $O && git commit -m x"; is PASS "T2 cd <other tree> && git commit passes"
call "cd $O && git -C $P commit -m x"; is DENY "T3 cd <other> && git -C <lead> commit is denied"
call "git commit -m x" "" "" "$O"; is PASS "T4 payload cwd in the other tree passes"
call "S=\$(cd $O && ls); git add \$S; git commit -m x"; is DENY "T5 a cd inside \$( ) does not set the target of a later commit: denied"
call "(cd $O && git commit -m x)"; is PASS "T5 a cd in the commit's own ( ) group still sets its target: passes"
call "git -C \$W commit -m x"; is DENY "T6 an unresolvable -C target (unexpanded \$W) is judged as the payload cwd, the lead: denied"
call "git -C $WORK/no-such-dir commit -m x"; is DENY "T6 a -C target that does not exist is judged as the payload cwd, the lead: denied"
call "git -C \$W commit -m x" "" "" "$O"; is PASS "T6 the same unresolvable target, payload cwd the other tree: passes"

# --- W: the payload cwd decides, never the process cwd -----------------------------------------------------------
OUT="$(cd "$O" && call "git commit -m x" && printf '%s' "$V")"
[ "$OUT" = DENY ] && ok "W1 run from the other tree, payload cwd the lead: denied" || bad "W1 process cwd changed the verdict: [$OUT]"
OUT="$(cd "$P" && call "git commit -m x" "" "" "$O" && printf '%s' "$V")"
[ "$OUT" = PASS ] && ok "W2 run from the lead tree, payload cwd the other tree: passes" || bad "W2 process cwd changed the verdict: [$OUT]"

# --- A: the caller ----------------------------------------------------------------------------------------------
call "git commit -m x" a1; is PASS "A1 a subagent committing over its own in-flight row passes"
snap 'a1 toolu_A1 | in-flight' 'b2 toolu_B2 | in-flight'
call "git commit -m x" a1; is DENY "A2 a subagent committing over a sibling's in-flight row is denied"
R="$(reason)"
case "$R" in *'1 other dispatched teammate(s)'*'b2 toolu_B2'*'Do not retry'*'Report done'*) ok "A2 the subagent's deny names the sibling alone and says report done" ;; *) bad "A2 subagent deny text: $R" ;; esac
case "$R" in *'a1 toolu_A1'*) bad "A2 the deny lists the caller's own row" ;; *) ok "A2 the caller's own row is not listed" ;; esac

# --- O: the open-dispatch detector (Check 0's predicate) ---------------------------------------------------------
TR="$WORK/sess.jsonl"; mkdir -p "$WORK/sess/subagents" || exit 2
printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Agent","id":"toolu_C3","input":{}}]}}' > "$TR"
printf '%s\n' '{"toolUseId":"toolu_C3"}' > "$WORK/sess/subagents/agent-c3.meta.json"
printf '%s\n' '{"v":1,"role":"dev","tool_use_id":"toolu_C3","name":"dev-c3","ts":"2026-12-12T05:41:00Z","mark_file":"docs/c3.md"}' > "$S/spawn-ledger.jsonl"
cp "$TR" "$WORK/sess.base" || exit 2
snap 'z9 toolu_Z9 | stopped'
call "git commit -m x" "" "$TR"; is DENY "O1 an open dispatch with no row and no notification is denied"
R="$(reason)"
case "$R" in *'toolu_C3'*'dev-c3 | dev (dispatched; no In-Flight row carries its id'*) ok "O1 the deny names the open dispatch from its ledger row" ;; *) bad "O1 deny text: $R" ;; esac
ADD="$(printf '%s\n' "$R" | sed -n "s/.*--row-add '\([^']*\)'.*/\1/p")"
[ "$ADD" = 'c3 toolu_C3 | dev | docs/c3.md | 2026-12-12T05:41:00Z | delivered-reachable' ] \
  && ok "O1 the deny prescribes the --row-add row filled from the ledger row and the spawn meta" || bad "O1 prescribed row: [$ADD] in: $R"
{ printf '# Pipeline Snapshot\n\n## In-Flight Teammates\n\n| Agent | Role | Deliverable | Dispatched | Status |\n|---|---|---|---|---|\n'
  printf '| z9 toolu_Z9 | dev | docs/x.md | 2026-12-12T05:40:00Z | stopped |\n| %s |\n\n## Next Action\n\nwork\n' "$ADD"; } > "$S/pipeline-snapshot.md"
call "git commit -m x" "" "$TR"; is PASS "O1b the prescribed --row-add row, applied, clears the open dispatch"
# From here to O3 the dispatch's id is a local-model lead's, `call_` and 32 hex; O9 is O3's control (no row carries it: open).
CID=call_0123456789abcdef0123456789abcdef
reid() { # <old id> <new id>: the open dispatch's id, in the transcript, its base copy, the spawn meta and the ledger
  local _f _t
  for _f in "$TR" "$WORK/sess.base" "$WORK/sess/subagents/agent-c3.meta.json" "$S/spawn-ledger.jsonl"; do
    _t="$(cat "$_f")" && printf '%s\n' "${_t//$1/$2}" > "$_f" || exit 2
  done
}
reid toolu_C3 "$CID"
snap 'dev-c3 | in-flight'
call "git commit -m x" "" "$TR"; is DENY "O9 a name-only in-flight row and its open dispatch are denied"
R="$(reason)"
case "$R" in *'while 1 dispatched teammate(s) are live'*"--row-replace dev-c3 'c3 $CID | dev | docs/c3.md"*) ok "O9 they count as ONE teammate, cleared by --row-replace of that row" ;; *) bad "O9 not joined: $R" ;; esac
snap 'dev-c3 | in-flight' 'dev-c3 | in-flight'
call "git commit -m x" "" "$TR"; is DENY "O9b two rows sharing the ledger name are denied"
case "$(reason)" in *'while 3 dispatched teammate(s) are live'*'may be counted twice'*) ok "O9b an ambiguous name is not joined: 3 entries, and the text says so" ;; *) bad "O9b ambiguous text: $(reason)" ;; esac
snap 'z9 toolu_Z9 | stopped'
call "git commit -m x" c3 "$TR"; is PASS "O2 the caller is that open dispatch: passes"
snap 'z9 toolu_Z9 | stopped' "c3 $CID | delivered-reachable"
call "git commit -m x" "" "$TR"; is PASS "O3 a delivered-reachable row carrying a call_ id clears its open dispatch"
# From here the dispatch's id carries a hyphen, as real tool-use ids do; O6 is O4's control (the same dispatch, no row: open).
reid "$CID" toolu_C3-h9
snap 'z9 toolu_Z9 | stopped' 'c3 toolu_C3-h9 | stopped'
call "git commit -m x" "" "$TR"; is PASS "O4 a stopped row carrying a hyphenated id clears its open dispatch"
snap 'z9 toolu_Z9 | stopped'
printf '%s\n' '{"tool_use_id":"toolu_C3-h9"}' > "$S/subagent-context.jsonl"
call "git commit -m x" "" "$TR"; is PASS "O5 a stop record closes the open dispatch"
rm -f "$S/subagent-context.jsonl"
jq -cn '{type:"user", message:{role:"user", content:"<task-notification>\n<task-id>bx1</task-id>\n<tool-use-id>toolu_C3-h9</tool-use-id>\n<status>failed</status>\n</task-notification>"}}' >> "$TR"
call "git commit -m x" "" "$TR"; is DENY "O6 a failed task-notification leaves the dispatch live"
case "$(reason)" in *'toolu_C3-h9'*) ok "O6 the deny names the open dispatch by its whole hyphenated id" ;; *) bad "O6 the hyphenated id is not named: $(reason)" ;; esac
jq -cn '{type:"user", message:{role:"user", content:"<task-notification>\n<task-id>bx1</task-id>\n<tool-use-id>toolu_C3-h9</tool-use-id>\n<status>completed</status>\n<summary>done</summary>\n</task-notification>"}}' >> "$TR"
call "git commit -m x" "" "$TR"; is PASS "O7 a completed task-notification (user record) passes"
cp "$WORK/sess.base" "$TR" || exit 2
jq -cn '{type:"api-request-blob", message:{role:"system", content:[{type:"text", text:"<task-notification>\n<tool-use-id>toolu_C3-h9</tool-use-id>\n<status>completed</status>\n</task-notification>"}]}}' >> "$TR"
call "git commit -m x" "" "$TR"; is PASS "O8 a completed task-notification (request-blob text block) passes"
mv "$P/.claude/schemas/harness-origin.json" "$WORK/ho.held" || exit 2
call "git commit -m x" "" "$TR"; is DENY "O8b no readable harness-origin schema: the completed notification does not subtract (fail closed)"
mv "$WORK/ho.held" "$P/.claude/schemas/harness-origin.json" || exit 2

# --- U: the I126 updater-session gate ----------------------------------------------------------------------------
snap 'a1 toolu_A1 | in-flight'
UT="$WORK/upd.jsonl"
printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_S1","name":"Skill","input":{"skill":"ai-dlc"}}]}}' > "$UT"
call "git commit -m x" "" "$UT"; is DENY "U1 an /ai-dlc session (last skill ai-dlc) is denied"
printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_S2","name":"Skill","input":{"skill":"ai-dlc-update"}}]}}' >> "$UT"
call "git commit -m x" "" "$UT"; is PASS "U2 an /ai-dlc-update session (last skill ai-dlc-update) passes"
# An `api-request-blob` line copies earlier messages, so its marker is not an invocation. U3 also holds the order
# /ai-dlc-update then /ai-dlc; U4 holds that a real marker after a blob still decides.
u_real() { printf '{"type":"user","message":{"role":"user","content":"<command-message>%s</command-message>\\n<command-name>/%s</command-name>"}}\n' "$1" "$1"; }
u_blob() { printf '{"type":"api-request-blob","hash":"h","sessionId":"s","message":{"role":"user","content":"<command-message>%s</command-message>\\n<command-name>/%s</command-name>"}}\n' "$1" "$1"; }
{ u_real ai-dlc-update; u_real ai-dlc; u_blob ai-dlc-update; } > "$UT"
call "git commit -m x" "" "$UT"; is DENY "U3 /ai-dlc-update, then /ai-dlc, then a request blob holding the /ai-dlc-update marker is denied"
{ u_real ai-dlc; u_blob ai-dlc; u_real ai-dlc-update; } > "$UT"
call "git commit -m x" "" "$UT"; is PASS "U4 /ai-dlc, then a request blob holding the /ai-dlc marker, then /ai-dlc-update passes"

# --- J: jq absent fails closed -----------------------------------------------------------------------------------
NJ="$WORK/nojq"; mkdir -p "$NJ" || exit 2
for _b in cat dirname awk; do
  _w="$(command -v "$_b")" && [ -n "$_w" ] && ln -s "$_w" "$NJ/$_b" || { echo "FIXTURE BROKEN: $_b not found for the no-jq PATH" >&2; exit 2; }
done
[ ! -e "$NJ/jq" ] || exit 2
jcall() {
  OUT="$(printf '%s' "$(jq -cn --arg c "git commit -m x" --arg cwd "$P" '{tool_name:"Bash", tool_input:{command:$c}, cwd:$cwd}')" \
    | PATH="$NJ" AI_DLC_PROJECT_ROOT="$P" inproc_run "$HOOK" cig_main 2>"$WORK/err")"; RC=$?
  verdict
}
jcall; is DENY "J1 jq absent, an in-flight row: denied (fail closed)"
case "$(reason)" in *'in-flight row(s): a1_toolu_A1. jq is absent'*) ok "J1 the raw deny says jq is absent and names the row" ;; *) bad "J1 raw deny text: $(reason)" ;; esac
snap 'a1 toolu_A1 | delivered-reachable'
jcall; is PASS "J2 jq absent, the row delivered: passes"

# --- S: silence -- a pass writes nothing to stdout or stderr ----------------------------------------------------
snap 'a1 toolu_A1 | delivered-reachable'
call "ls -la"; [ "$V" = PASS ] && [ ! -s "$WORK/err" ] && ok "S1 a non-commit payload: no stdout, 0 stderr bytes" || bad "S1 non-commit: V=$V stderr=[$(cat "$WORK/err")]"
call "git commit -m x"; [ "$V" = PASS ] && [ ! -s "$WORK/err" ] && ok "S2 a commit with no live teammate: no stdout, 0 stderr bytes" || bad "S2 commit, nothing live: V=$V stderr=[$(cat "$WORK/err")]"

# --- B: the commit grammar is the advisor gate's, line for line --------------------------------------------------
echo "HERMETIC-CONSUMED $GATE"
BIND="$(awk 'FNR == 1 { fi++ }
  fi == 1 { have[$0] = 1; next }
  /COMMIT-GRAMMAR BEGIN/ { f = 1; next }
  /COMMIT-GRAMMAR END/ { f = 0 }
  f { n++; if (!($0 in have)) { m++; print "MISSING " $0 } }
  END { print "SPAN " n+0 " " m+0 }' "$GATE" "$HOOK")"
_span="$(printf '%s\n' "$BIND" | sed -n 's/^SPAN \([0-9]*\) [0-9]*$/\1/p')"
_miss="$(printf '%s\n' "$BIND" | sed -n 's/^SPAN [0-9]* \([0-9]*\)$/\1/p')"
if [ -n "$_span" ] && [ "$_span" -gt 0 ]; then ok "B1 the COMMIT-GRAMMAR span is non-empty ($_span lines)"; else bad "B1 the COMMIT-GRAMMAR span is empty or unread: [$BIND]"; fi
if [ -n "$_miss" ] && [ "$_miss" = 0 ] && [ -n "$_span" ] && [ "$_span" -gt 0 ]; then ok "B2 every span line is a whole line of ai-dlc-advisor-gate.sh"
else bad "B2 span lines absent from ai-dlc-advisor-gate.sh: $BIND"; fi

# --- the cli cells (cells.decl): the hook started as a PROGRAM once per distinct outcome -------------------------
EQ="$WORK/eq"; mkdir -p "$EQ" || exit 2
eqv() { # <id> <payload> [<PATH>]
  local id="$1" pth="${3:-$PATH}"
  printf '%s' "$2" > "$EQ/$id.in"
  PATH="$pth" AI_DLC_PROJECT_ROOT="$P" inproc_run "$HOOK" cig_main < "$EQ/$id.in" > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  FXCELL="$id" PATH="$pth" AI_DLC_PROJECT_ROOT="$P" "$BASH" "$HOOK" < "$EQ/$id.in" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc"
}
mk() { jq -cn --arg c "$1" --arg cwd "$P" '{tool_name:"Bash", tool_input:{command:$c}, cwd:$cwd}'; }
snap 'a1 toolu_A1 | in-flight'
if eqv cli-deny "$(mk "git commit -m x")" && [ "$(jq -r '.hookSpecificOutput.permissionDecision' "$EQ/cli-deny.cl.out")" = deny ]; then
  ok "cli-deny: the program denies exactly as the in-process call does (stdout, stderr, exit)"
else bad "cli-deny: the program and the in-process call differ, or no deny"; fi
if eqv cli-pass "$(mk "git commit --dry-run -m x")" && [ ! -s "$EQ/cli-pass.cl.out" ] && [ "$(cat "$EQ/cli-pass.cl.rc")" = 0 ]; then
  ok "cli-pass: the program is silent exactly as the in-process call is"
else bad "cli-pass: the program and the in-process call differ, or it printed"; fi
[ -f "$EQ/cli-pass.cl.err" ] && [ ! -s "$EQ/cli-pass.cl.err" ] && ok "S3 started as a program, a pass writes 0 stderr bytes (no top-level line outside cig_main runs)" \
  || bad "S3 the program wrote stderr on a pass: [$(cat "$EQ/cli-pass.cl.err" 2>/dev/null)]"
if eqv cli-nojq "$(mk "git commit -m x")" "$NJ" && [ "$(jq -r '.hookSpecificOutput.permissionDecision' "$EQ/cli-nojq.cl.out")" = deny ]; then
  ok "cli-nojq: with jq absent the program denies exactly as the in-process call does"
else bad "cli-nojq: the program and the in-process call differ, or no deny"; fi
if ! cmp -s "$EQ/cli-deny.cl.out" "$EQ/cli-nojq.cl.out" && [ -s "$EQ/cli-deny.cl.out" ]; then ok "cli cells discriminate: the jq deny and the raw deny differ"
else bad "cli cells do not discriminate"; fi
report_end commit-inflight-guard
