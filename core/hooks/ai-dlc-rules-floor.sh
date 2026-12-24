#!/usr/bin/env bash
# ai-dlc-rules-floor.sh — SessionStart hook. Makes an INERT rule file LOUD.
#
# `.claude/rules/` is read by Claude Code's own loader and did not exist before
# **2.0.64**. Below that floor a rule file sits in the tree and NOTHING READS IT: the
# consumer's own audit scans it and reports CLEAN, `.ai-dlc-version` says the tree is
# current, and Rule 23's `**Carrier:**` names a carrier that is not carrying. That is
# a check that cannot fire reading exactly like one that passed -- this project's named
# recurring defect, exported to a consumer.
#
# WHY A HOOK AND NOT THE INSTALLER. The floor first shipped as a gate inside
# `install.sh`, which was wrong in a way MEASURED on a copy of the reference consumer:
# `install.sh` is the path a NEW consumer takes, and an existing one arrives through
# `ai-dlc-update`, whose `apply.sh` copies core files by a derived mapping and knows
# nothing about versions. The real pull, run 0.347.0 -> 0.349.0 against that copy with
# a shimmed 1.9.0, reported `RESOLVED pure-apply rules/ai-dlc-resident-discipline.md`,
# wrote the file, and re-stamped the tree as current. Two copy paths, one gate. Adding
# a second gate inside `apply.sh` would still miss the third case -- a consumer who
# installs on a current build and later DOWNGRADES -- and would put a per-path special
# case inside a deliberately derive-never-list copier.
#
# So the floor is not enforced at copy time at all. The file always ships; this hook is
# the single detector, and it runs every session regardless of how the file arrived.
#
# IT ALSO SNAPSHOTS `.claude/agents/` per session (THE AGENT-DEFINITION SNAPSHOT below), because it is
# the one SessionStart hook registered for every source, AND FOR THE SAME REASON IT CHECKS THE INSTALLED
# context-mode plugin once per build (THE PLUGIN CANARY below).
#
# FAIL-OPEN, ALWAYS. A detector that blocks a session is worse than the defect it
# reports. Every path exits 0.

# The whole program is arf_main, so a fixture can SOURCE this file and call it in process; nothing above
# the guard at the end runs in the sourcing shell except that definition.
arf_main() {
set -u
hook_in="$(cat 2>/dev/null || true)"   # SessionStart input; `source` and `session_id` are read

PROJECT_DIR="${CLAUDE_PROJECT_DIR:-.}"
RULES_DIR="$PROJECT_DIR/.claude/rules"
FLOOR_MAJOR=2; FLOOR_MINOR=0; FLOOR_PATCH=64

jstr() { printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g; s/$/\\n/' | tr -d '\n' | sed 's/^/"/; s/$/"/'; }

# CONTEXT-MODE USER-SCOPE PRESENCE. WARN only (a user-facing systemMessage, never additionalContext), on
# source `startup` only. It sits BEFORE the no-rule-file exit below because a consumer with no shipped rule
# file still needs context-mode installed at user scope. Silent whenever the oracle cannot be read.
# The same read of the oracle names the ACTIVE install for THE PLUGIN CANARY below: the first entry, in
# the file's own order, that is user- or managed-scope or whose projectPath is this project. That is
# the entry Claude Code loads; neither scope nor version number decides it, and an entry for another
# project is skipped.
sysmsg=""; cm_active=0; cm_path=""; cm_ver=""; cm_optout=""
cm_id="context-mode@context-mode"
cm_cfg="${CLAUDE_CONFIG_DIR:-${HOME:-/nonexistent}/.claude}"
cm_f="$cm_cfg/plugins/installed_plugins.json"
# cm_off: true when a settings file turns the plugin off. One jq per settings file present, so it is asked
# only before a check or a message, and once.
cm_off() {
  local _s
  if [ -z "$cm_optout" ]; then
    cm_optout=0
    for _s in "${CLAUDE_PROJECT_DIR:-.}/.claude/settings.json" "${CLAUDE_PROJECT_DIR:-.}/.claude/settings.local.json" "$cm_cfg/settings.json"; do
      [ -r "$_s" ] || continue
      [ "$(jq -r --arg id "$cm_id" '.enabledPlugins[$id] | if . == false then "off" else "" end' "$_s" 2>/dev/null)" = "off" ] && cm_optout=1
    done
  fi
  [ "$cm_optout" = 1 ]
}
if command -v jq >/dev/null 2>&1 && [ -r "$cm_f" ]; then
  cm_src="$(printf '%s' "$hook_in" | jq -r '.source // ""' 2>/dev/null)"
  case "$cm_src" in
    startup|resume|compact)
      cm_pp="$(cd "$PROJECT_DIR" 2>/dev/null && pwd -P)"
      cm_kv="$(jq -r --arg id "$cm_id" --arg p "$PROJECT_DIR" --arg pp "$cm_pp" '
        if (.version == 2 and (.plugins | type) == "object") then
          [.plugins[$id][]?] as $all
          | [$all[] | select(.scope == "user" or .scope == "managed")] as $u
          | ([$all[] | select(.scope == "user" or .scope == "managed"
                              or (.projectPath != null and (.projectPath == $p or .projectPath == $pp)))][0]) as $e
          | ($u | length | tostring), (if $e == null then "0" else "1" end), ($e.installPath // "" | tostring), ($e.version // "" | tostring)
        else "unknown", "0", "", "" end' "$cm_f" 2>/dev/null)"
      cm_users=""
      { IFS= read -r cm_users; IFS= read -r cm_active; IFS= read -r cm_path; IFS= read -r cm_ver; } <<<"$cm_kv"
      if [ "$cm_src" = "startup" ] && [ "$cm_users" = "0" ] && ! cm_off; then
        sysmsg="AI/DLC: context-mode has no user-scope install on this machine. Install it once, for every project:
  claude plugin marketplace add mksglu/context-mode
  claude plugin install context-mode@context-mode --scope user"
      fi ;;
  esac
fi

# THE AGENT-DEFINITION SNAPSHOT. The harness loads `.claude/agents/*.md` once, when the process
# starts, so the bodies a session's spawns receive are the ones on disk at `startup` or `resume`.
# They are copied to `<state dir>/.agent-definitions/<session_id>/`, and the dispatch guard
# credits a definition as the role-contract carrier only from this copy. NEVER on `compact` or
# `clear`: the process keeps its start-up definitions through both, so a copy taken then would
# record a body re-rendered mid-session that the process does not hold. Copies older than seven
# days are pruned first; a session that outlives that falls back to the prompt carrier.
if command -v jq >/dev/null 2>&1; then
  snap_kv="$(printf '%s' "$hook_in" | jq -r '"\(.source // "") \(.session_id // "")"' 2>/dev/null || true)"
  snap_src="${snap_kv%% *}"; snap_sid="${snap_kv#* }"
  case "$snap_sid" in ''|*[!A-Za-z0-9_-]*) snap_sid="" ;; esac
  STATE_DIR="${PROJECT_DIR}/_bmad-output"
  SNAP_ROOT="${STATE_DIR}/.agent-definitions"
  case "$snap_src" in
    startup|resume)
      if [ -n "$snap_sid" ] && [ -d "$PROJECT_DIR/.claude/agents" ]; then
        [ -d "$SNAP_ROOT" ] && find "$SNAP_ROOT" -mindepth 1 -maxdepth 1 -type d -mtime +7 -exec rm -rf {} + 2>/dev/null
        # The ( ) stay: bash 3.2 can read a failed plain command as 0 when it gets the last child's old pid.
        ( mkdir -p "$SNAP_ROOT/$snap_sid" 2>/dev/null ) \
          && cp -p "$PROJECT_DIR/.claude/agents/"*.md "$SNAP_ROOT/$snap_sid/" 2>/dev/null
      fi ;;
  esac
fi

# THE PLUGIN CANARY. context-mode replaces the result of a Read that carries neither offset nor limit
# with a stub, and ai-dlc-recover-gate.sh avoids that by giving whole Reads of AI/DLC files
# `offset: 1`. That holds only while the installed plugin leaves such a Read alone, so the active
# plugin's own hook is asked, on synthetic 100,000-byte results (about the most one Read returns), each
# run with a throwaway HOME and data directory: a Read with offset 1, then the same Read bare, then,
# only when neither was cut and neither failed, a Bash result the plugin is known to cut.
#   clean       ranged whole, bare cut. Silent.
#   cut         ranged cut. Alarm at every start.
#   nocut       neither Read cut, Bash cut: the plugin works and leaves whole Reads alone. One notice.
#   unresolved  a non-zero exit or any stderr, or nothing cut at all. Warning at every start.
# The verdict is recorded once per plugin build in `.context-mode-canary`, as `<version> <cksum-size of
# hook.mjs> <verdict>`, and a record hit starts no node. A missing, malformed or other-build record
# means the check runs. When the check itself could not be run (no node, no hook.mjs, no temporary
# directory, no answer in time) the warning is given and nothing is recorded. The record is read before
# the opt-out settings, so a silent hit costs no jq for them. Runs on `compact` too: a running session
# can take a plugin update.
CM_PROVEN="2.2.24"
# Seconds one run of the plugin may take. A plugin that never answers would otherwise hold the session
# start; the first run that reaches it ends the check.
CM_LIMIT="${AI_DLC_CANARY_LIMIT:-15}"; case "$CM_LIMIT" in ''|*[!0-9]*|0) CM_LIMIT=15 ;; esac
# cm_stop: the hook is being stopped mid-run. Take the plugin's process and the directory with it.
cm_d=""; cm_pid=""
cm_stop() { [ -z "$cm_pid" ] || kill -KILL "$cm_pid" 2>/dev/null; [ -z "$cm_d" ] || rm -rf "$cm_d" 2>/dev/null; exit 143; }
# cm_ask <hook.mjs> <tool_name> <tool_input JSON> <tool_response JSON> -> sets cm_ans to cut, whole or
# error, and cm_why with the reason for an error; `none` when it could not be run or did not answer
cm_ask() {
  local _d _rc="" _o=""
  trap cm_stop INT TERM
  cm_d="$(mktemp -d "${TMPDIR:-/tmp}/ai-dlc-canary.XXXXXX" 2>/dev/null)" || cm_d=""; _d="$cm_d"
  [ -n "$_d" ] && [ -d "$_d" ] || { trap - INT TERM; cm_ans=none; cm_why="no temporary directory could be made"; return 0; }
  printf '{"session_id":"ai-dlc-canary","transcript_path":"/ai-dlc-canary/t.jsonl","cwd":"/ai-dlc-canary","hook_event_name":"PostToolUse","tool_name":"%s","tool_input":%s,"tool_response":%s,"tool_use_id":"toolu_canary"}' "$2" "$3" "$4" > "$_d/in" 2>/dev/null
  # The substitution prints node's pid, then its exit status. A status that does not come in time is
  # the expiry: that pid is killed, and the second read returns once it has been reaped.
  {
    read -r cm_pid
    read -r -t "$CM_LIMIT" _rc || { _rc=""; kill -KILL "$cm_pid"; read -r -t 5 _o; }
  } 2>/dev/null < <(
    HOME="$_d" CONTEXT_MODE_DATA_DIR="$_d/data" CLAUDE_CONFIG_DIR="$_d/.claude" CLAUDE_PROJECT_DIR="$_d" node "$1" --agent claude-code < "$_d/in" > "$_d/out" 2> "$_d/err" &
    echo "$!"; wait "$!"; echo "$?" )
  cm_pid=""; _o=""
  [ -z "$_rc" ] || IFS= read -r -d '' _o < "$_d/out" 2>/dev/null
  if [ -z "$_rc" ]; then cm_ans=none; cm_why="its hook did not answer in $CM_LIMIT s"
  elif [ "$_rc" -ne 0 ]; then cm_ans=error; cm_why="its hook exited $_rc"
  elif [ -s "$_d/err" ]; then cm_ans=error; cm_why="its hook wrote to stderr"
  else case "$_o" in *'"updatedToolOutput"'*) cm_ans=cut ;; *) cm_ans=whole ;; esac; fi
  rm -rf "$_d" 2>/dev/null; cm_d=""
  trap - INT TERM
  return 0
}
# cm_check <hook.mjs> -> sets cm_verdict, or leaves it empty with cm_why when the check could not be run
cm_check() {
  local _t _i _k _file _in _ranged _bare
  _t="canary line -----------------------------------------------------------------------------------\n"
  for _k in 1 2 3; do _i="$_t"; _t="$_i$_i$_i$_i$_i$_i$_i$_i$_i$_i"; done
  _file='{"type":"text","file":{"filePath":"/ai-dlc-canary/canary.md","content":"'"$_t"'","numLines":1001,"startLine":1,"totalLines":1001}}'
  _in='{"file_path":"/ai-dlc-canary/canary.md"'
  cm_ask "$1" Read "$_in,\"offset\":1}" "$_file"; _ranged="$cm_ans"
  [ "$_ranged" != none ] || return 0
  # A ranged Read seen cut is the alarm whatever the bare one does.
  cm_ask "$1" Read "$_in}" "$_file"; _bare="$cm_ans"
  [ "$_bare" != none ] || return 0
  case "$_ranged/$_bare" in
    cut/*) cm_verdict=cut ;;
    error/*|*/error) cm_verdict=unresolved ;;
    whole/cut) cm_verdict=clean ;;
    *) cm_ask "$1" Bash '{"command":"cat canary.md"}' '{"stdout":"'"$_t"'","stderr":"","interrupted":false,"isImage":false}'
       case "$cm_ans" in none) ;; cut) cm_verdict=nocut ;; *) cm_verdict=unresolved ;; esac ;;
  esac
}
cm_ctx=""
if [ "$cm_active" = "1" ]; then
  case "$cm_ver" in ''|*[!A-Za-z0-9._+-]*) cm_ver="unknown" ;; esac
  cm_rec="${STATE_DIR}/.context-mode-canary"
  cm_verdict=""; cm_why=""; cm_build=""; cm_hit=0
  if [ ! -r "$cm_path/hook.mjs" ]; then
    cm_why="its hook.mjs is missing"
  else
    read -r cm_h1 cm_h2 _ <<<"$(cksum < "$cm_path/hook.mjs" 2>/dev/null)"
    [ -n "$cm_h1" ] && [ -n "$cm_h2" ] && cm_build="${cm_ver} ${cm_h1}-${cm_h2}"
    if [ -n "$cm_build" ] && [ -f "$cm_rec" ] && [ -r "$cm_rec" ]; then
      cm_l1=""; cm_l2=""
      { IFS= read -r cm_l1; IFS= read -r cm_l2; } < "$cm_rec" 2>/dev/null
      if [ -z "$cm_l2" ]; then
        case "$cm_l1" in
          "$cm_build clean"|"$cm_build cut"|"$cm_build nocut"|"$cm_build unresolved") cm_verdict="${cm_l1##* }"; cm_hit=1 ;;
        esac
      fi
    fi
    if [ "$cm_hit" = 0 ] && ! cm_off; then
      if ! command -v node >/dev/null 2>&1; then
        cm_why="node is not on PATH"
      else
        cm_check "$cm_path/hook.mjs"
        if [ -n "$cm_verdict" ] && [ -n "$cm_build" ] && [ -d "$STATE_DIR" ]; then
          if ! { printf '%s %s\n' "$cm_build" "$cm_verdict" > "$cm_rec"; } 2>/dev/null; then :; fi
        fi
      fi
    fi
  fi
  case "$cm_verdict/$cm_hit" in
    cut/*) cm_ctx="AI/DLC CONTEXT-MODE CANARY -- AI/DLC files may arrive as stubs. context-mode ${cm_ver} cuts a native Read result even when the Read carries offset 1, which AI/DLC relies on to get whole files (last proven on ${CM_PROVEN}). Before relying on a Read of an AI/DLC file, check that it returned the file's lines and not a short pointer." ;;
    nocut/0) cm_ctx="AI/DLC CONTEXT-MODE CANARY -- context-mode ${cm_ver} no longer cuts the whole native Read this check sends, though it still cuts a Bash result. AI/DLC files arrive whole. Either the offset 1 rewrite may no longer be needed, or the test Read no longer matches what the plugin reads. This is said once per plugin build." ;;
    unresolved/*) cm_ctx="AI/DLC CONTEXT-MODE CANARY -- UNRESOLVED. The check of context-mode ${cm_ver} got no clear answer: it failed${cm_why:+ (${cm_why})}, or the plugin did not cut a result it is known to cut. So it is NOT known whether AI/DLC files arrive whole (last proven on ${CM_PROVEN}). Delete ${cm_rec} to run the check again at the next session start." ;;
    /*) cm_ctx="AI/DLC CONTEXT-MODE CANARY -- UNRESOLVED. The check of context-mode ${cm_ver} could not run because ${cm_why}, so it is NOT known whether AI/DLC files arrive whole (last proven on ${CM_PROVEN}). The next session start tries again." ;;
  esac
  if [ -n "$cm_ctx" ] && cm_off; then cm_ctx=""; fi
  if [ -n "$cm_ctx" ]; then
    sysmsg="${sysmsg}${sysmsg:+
}${cm_ctx}"
  fi
fi

# Nothing shipped here -> nothing to be inert -> say nothing. This is also what keeps
# the hook silent on a consumer that has never pulled a release carrying a rule file.
shopt -s nullglob 2>/dev/null || true
shipped=("$RULES_DIR"/ai-dlc-*.md)
if [ "${#shipped[@]}" -eq 0 ] && [ -z "$cm_ctx" ]; then
  [ -z "$sysmsg" ] || printf '{"systemMessage":%s}\n' "$(jstr "$sysmsg")"
  exit 0
fi

# PROVENANCE MARKER -- PC-S306-UNSOLICITED-CONTEXT-HAS-NO-PROVENANCE-SIGNAL. The
# library is a SIBLING in both layouts (core/hooks/, .claude/hooks/), so this is a
# same-directory read and never a walk up from a resolved path. Fail-open: a hook
# that cannot mark its output still emits it.
_AI_DLC_PROV="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-context-provenance.sh"
if [ -r "$_AI_DLC_PROV" ]; then . "$_AI_DLC_PROV"
else ai_dlc_provenance_wrap() { printf %s "${3:-}"; }; fi

# `emit` takes RAW text and does its own escaping, so the marker is prepended in ONE
# place rather than at each call site. Every call site below passes raw text.
#
# THIS HOOK CARRIES THE PROVENANCE CONTRACT FOR THE WHOLE FLEET -- the 4th argument -- and the
# siting is a BUDGET decision, not a topical one. The paragraph has to recur after a compaction,
# which means a SessionStart hook; attaching it to EVERY SessionStart emission put
# ai-dlc-recover.sh's recovery block at 10482 characters against a 9500 bound and a 10000 cliff
# past which the harness discards the whole block. This hook is SessionStart, runs every session,
# and carries almost no payload of its own, so it has the room. I98 binds the count to exactly
# one: two carriers would double the cost, and zero would leave a marker the lead never learns
# to check.
# The canary's text, when there is one, leads the block.
emit() {
  local _body="$1"
  if [ -n "$cm_ctx" ]; then _body="${cm_ctx}${1:+

}${1}"; fi
  printf '{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":%s}%s}\n' \
    "$(jstr "$(ai_dlc_provenance_wrap ai-dlc-rules-floor SessionStart "$_body" contract)")" \
    "${sysmsg:+,\"systemMessage\":$(jstr "$sysmsg")}"
}

# No rule file, but the canary has something to say: that is the whole block.
if [ "${#shipped[@]}" -eq 0 ]; then emit ""; exit 0; fi

# Resolve the running Claude Code version.
#
# `AI_AGENT` is set in the hook's own environment (measured: `claude-code_2-1-226_agent`)
# and costs nothing. `claude --version` is the fallback and costs ~40ms, which is why it
# is not the first choice. If NEITHER resolves we report that rather than assuming the
# floor is met -- an unresolvable version is the same epistemic state as a version below
# the floor, and silently treating it as "fine" is the exact failure this hook exists for.
ver=""
case "${AI_AGENT:-}" in
  claude-code_*_agent)
    ver="${AI_AGENT#claude-code_}"; ver="${ver%_agent}"; ver="${ver//-/.}" ;;
esac
if [ -z "$ver" ]; then
  ver="$(claude --version 2>/dev/null | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -1 || true)"
fi

names="$(for p in "${shipped[@]}"; do basename "$p"; done | paste -sd', ' -)"

if [ -z "$ver" ]; then
  emit "AI/DLC RULES FLOOR -- UNRESOLVED. Could not determine the Claude Code version from AI_AGENT or \`claude --version\`, so it is NOT known whether $names under .claude/rules/ is being read. Those files require Claude Code >= ${FLOOR_MAJOR}.${FLOOR_MINOR}.${FLOOR_PATCH}. Treat Rule 23 as carried by SKILL.md alone until this resolves."
  exit 0
fi

IFS=. read -r a b c <<EOF
$ver
EOF
a=${a:-0}; b=${b:-0}; c=${c:-0}
below=0
if   [ "$a" -lt "$FLOOR_MAJOR" ]; then below=1
elif [ "$a" -eq "$FLOOR_MAJOR" ] && [ "$b" -lt "$FLOOR_MINOR" ]; then below=1
elif [ "$a" -eq "$FLOOR_MAJOR" ] && [ "$b" -eq "$FLOOR_MINOR" ] && [ "$c" -lt "$FLOOR_PATCH" ]; then below=1
fi

if [ "$below" = "1" ]; then
  emit "AI/DLC RULES FLOOR NOT MET -- an installed rule file is INERT. Claude Code $ver is below ${FLOOR_MAJOR}.${FLOOR_MINOR}.${FLOOR_PATCH}, the release that added the .claude/rules/ loader. These file(s) are present and are NOT being read: $names. Rule 23 (resident-context discipline) is therefore carried by .claude/skills/ai-dlc/SKILL.md ALONE, and its Carrier declaration overstates what is in force -- do not rely on it surviving a compaction. Upgrade Claude Code, or treat SKILL.md as the only source. Nothing else in this tree reports this: the audit scans the file and passes, and .ai-dlc-version says the tree is current."
else
  # FLOOR MET. Before this release that was a silent exit, and it still says nothing about the
  # floor -- the empty body is deliberate. What it does carry is the provenance contract, which
  # is why this branch exists at all: the contract must reach the lead on EVERY session, not
  # only on the sessions where an unrelated check happens to fire.
  emit ""
fi

exit 0
}
# Executed, it runs; sourced, it has defined arf_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
arf_main "$@"
