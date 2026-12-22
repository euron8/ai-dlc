#!/usr/bin/env bash
#
# AI/DLC Commit In-Flight Guard  (PreToolUse Bash)
#
# PURPOSE
# Refuses a `git commit` into the lead tree while a dispatched teammate is still live. A commit
# runs the project's pre-commit framework, and a framework that stashes unstaged files around its
# hooks rolls back every file a live teammate is writing, journals included. Committing between
# waves loses nothing; committing mid-wave can.
#
# THE LIVE SET IS CHECK 0's, NEVER A SECOND GRAMMAR. `ai_dlc_inflight_table` and
# `ai_dlc_live_dispatches` in ai-dlc-handoff-pending.sh are the predicate ai-dlc-continue.sh's
# handoff guard reads. Live = every `## In-Flight Teammates` row whose status leads with
# `in-flight`, UNION every Agent|Task dispatch of the session transcript that has a spawn-ledger
# row and a spawn meta sidecar and no `subagent-context.jsonl` stop record (nested one level).
#
# A ROW IS AUTHORITATIVE WHERE ONE EXISTS. The open set is used the way Check 0 uses it, as a
# detector of dispatches NO row names: an open id that any In-Flight row carries, whatever that
# row's status, is judged by the row alone, so `--row-status <agent> delivered-reachable` clears
# it. An open id the session transcript holds a completed task notification for (the harness-
# origin prefix resolved from core/schemas/harness-origin.json, never spelled here, I91; its
# `<tool-use-id>` that id and its `<status>completed</status>`) has returned and drops too. The
# notification is read from every record's `.message.content` (a string or text blocks),
# whatever the record type: the harness writes a completed agent's notification into a `user`
# record or only into an `api-request-blob` record. A clean return can leave no stop record, and
# without these two subtractions it would hold every lead-tree commit for the rest of the
# session. NO READABLE SCHEMA (neither `.claude/schemas/` nor `core/schemas/` under the root):
# no notification subtracts, so such a dispatch stays live and the commit is denied until a row
# carries its id or a stop record lands.
#
# THE CALLER IS EXCLUDED FROM ITS OWN LIVE SET. A subagent's payload `transcript_path` is the
# PARENT's transcript, so the open set holds the caller too. Its payload `agent_id` drops the row
# whose agent cell's first word is that id, and maps through
# `<transcript_path minus .jsonl>/subagents/agent-<agent_id>.meta.json` `.toolUseId` to the
# dispatch id dropped from the open set and from any row carrying it.
#
# THE TARGET IS THE TREE THE COMMIT WRITES. Every caller is guarded, lead and subagent, but only
# for a commit whose target toplevel is the lead tree's (`git rev-parse --show-toplevel`, both
# sides through `pwd -P`). The lead tree is the root this hook resolves by walking up for a
# marker. The target is the commit segment's `-C <dir>` options (folded in order), else the last
# `cd <dir>` segment chained before it whose group is still open at the commit (a `cd` inside
# `$( )` or `( )` never sets the target of a commit outside that group), else the payload
# `cwd`. A target that does not resolve (an unexpanded `$W`, a missing directory) is judged as
# the payload `cwd`, never skipped. A commit into any other tree, an agent worktree included,
# passes.
#
# THE COMMIT GRAMMAR IS ai-dlc-advisor-gate.sh's. The jq defs between the two grammar markers
# below are byte-identical lines of that hook's CLASSIFY program (`unq`, `wrapre` through
# `words`, and `gitre`), so a segment that gate reads as `git ... push` this hook reads as
# `git ... commit` the same way: wrappers and env prefixes stripped, a quoted separator kept as
# one word, a heredoc body masked, `-C`/`-c`/`--git-dir`/`--work-tree` before the subcommand.
# `commit-tree` is not a commit. NOT SEEN: `eval`, a `$GIT` variable, `xargs`, an alias,
# revert/merge/cherry-pick/am, `git stash`, and a script that commits in its own process.
#
# EXIT SEMANTICS
# Always exit 0. A deny is `permissionDecision: "deny"` on stdout, the house form; a pass prints
# nothing. The reason names each live teammate. A lead caller is told to defer the commit, keep
# working and commit between waves, with the snapshot-update.sh op that clears each teammate, for
# one that delivered or (after TaskStop) one stopped. An in-flight row takes `--row-status <agent>`.
# An open dispatch takes the row that carries its id, filled from its ledger row and spawn meta:
# `--row-add '<agentId> <toolu_id> | <role> | <deliverable> | <dispatched-at> | <status>'`, or
# `--row-replace <name> '<that row>'` when exactly one row names it by its ledger name only (an
# in-flight one is then the same teammate, counted once; a name two rows or two dispatches share
# is not joined, and the text says the count may hold it twice). A subagent caller is told not to retry
# and not to wait: report done naming the uncommitted files, and the lead commits them after the
# wave.
#
# FAIL CLOSED WHERE BUILDABLE. jq absent, or a payload jq cannot parse: the raw payload naming
# `git` and `commit` (and not `--dry-run`) is checked with the awk table reader alone, and any
# `in-flight` row denies. No target, caller or transcript is read on that path, so it denies a
# subagent's own row and an updater session too. install.sh requires jq, so the path is a broken
# install's.
#
# SKIPS, each exit 0 with no output:
#   - a payload without the text `commit`, before any parse (one process per Bash call)
#   - no `git commit` segment, or every such segment is `--dry-run`
#   - no snapshot file
#   - the shared library ai-dlc-handoff-pending.sh unreadable (stderr line); it ships by the
#     same core/hooks/*.sh glob as this hook, so this is a broken install, not a state
#   - an /ai-dlc-update session (the I126 marker scan below)
#   - every commit segment targets another tree, or a target that does not resolve
#   - an empty live set
#
# Installation: registered by templates/settings.json.template on PreToolUse `Bash`; install.sh
# copies core/hooks/*.sh by glob.
cig_main() {
set -u

IN="$(cat)"
case "$IN" in *commit*) ;; *) exit 0 ;; esac

say() { printf 'ai-dlc-commit-inflight-guard: %s\n' "$1" >&2; }

# --- AI_DLC_ROOT ------------------------------------------------------------
# Resolve the project root by walking UP for a marker, never by a fixed number of `..` hops:
# this runs from <root>/core/hooks/ and from a consumer's <root>/.claude/hooks/.
ai_dlc_resolve_root() {
  local d="$1"
  while [ -n "$d" ] && [ "$d" != "/" ] && [ "$d" != "." ]; do
    if [ -e "$d/.git" ] || [ -d "$d/.claude" ] || [ -d "$d/core/skills/ai-dlc" ]; then
      printf '%s\n' "$d"; return 0
    fi
    d="$(dirname "$d")"
  done
  return 1
}
AI_DLC_SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AI_DLC_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$AI_DLC_SELF_DIR" || true)"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
[ -n "$AI_DLC_ROOT" ] || exit 0
# --- end AI_DLC_ROOT --------------------------------------------------------
ROOT="$AI_DLC_ROOT"

case "${AI_DLC_STATE_DIR:-}" in
  /*) STATE_DIR="$AI_DLC_STATE_DIR" ;;
  *)  STATE_DIR="${ROOT}/${AI_DLC_STATE_DIR:-_bmad-output}" ;;
esac
SNAP="$STATE_DIR/pipeline-snapshot.md"
[ -f "$SNAP" ] || exit 0

CIG_LIB="${AI_DLC_SELF_DIR}/ai-dlc-handoff-pending.sh"
[ -r "$CIG_LIB" ] || { say "cannot read $CIG_LIB; commit not checked"; exit 0; }
. "$CIG_LIB"

SU_SHOW="scripts/ai-dlc/snapshot-update.sh"
[ -f "$ROOT/$SU_SHOW" ] || { [ -f "$ROOT/core/scripts/snapshot-update.sh" ] && SU_SHOW="core/scripts/snapshot-update.sh"; }
WHY="A commit runs the pre-commit framework, and one that stashes unstaged files around its hooks rolls back the files a live teammate is writing, journals included."

# THE RAW PATH: no jq, or a payload jq cannot parse. Table only, any in-flight row denies.
cig_raw() {
  case "$IN" in *--dry-run*) exit 0 ;; *git*commit*) ;; *) exit 0 ;; esac
  local t l a names=""
  t="$(ai_dlc_inflight_table "$SNAP" list 2>/dev/null)" || t=""
  [ "${t%%$'\n'*}" = 0 ] || exit 0
  while IFS= read -r l; do
    case "$l" in R$'\t'*) ;; *) continue ;; esac
    a="${l#R$'\t'}"; a="${a%%$'\t'*}"; a="${a//[^A-Za-z0-9_.:-]/_}"
    names="${names} ${a}"
  done <<< "$t"
  printf '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"ai-dlc-commit-inflight-guard: DENIED -- a git commit while the In-Flight Teammates table holds in-flight row(s):%s. jq is absent or the payload did not parse, so the target tree and the caller were not read. %s Defer the commit and keep working; commit between waves. A subagent does not retry or wait: report done naming the uncommitted files."}}\n' "$names" "$WHY"
  exit 0
}
command -v jq >/dev/null 2>&1 || cig_raw

CIG_JQ='
# >>> COMMIT-GRAMMAR BEGIN: each line below is a line of ai-dlc-advisor-gate.sh CLASSIFY, byte-identical >>>
def unq: sub("^[\"\\x27]"; "") | sub("[\"\\x27]$"; "");
def wrapre: "^((nohup|exec|command|time|sudo|setsid|caffeinate|then|do|else|if|while|until|!|\\{)(\\s+-[A-Za-z]+)*|g?timeout(\\s+-\\S+)*\\s+[0-9.]+[smhd]?|env(\\s+(-u|--unset)\\s+\\S+|\\s+-\\S+)*)\\s+";
def envre: "^[A-Za-z_][A-Za-z0-9_]*=(\"[^\"]*\"|\\x27[^\\x27]*\\x27|\\S*)\\s+";
def bashc: "^(\\S*/)?(bash|sh|zsh)(\\s+-[A-Za-z]+)*\\s+-[A-Za-z]*c\\s+[\"\\x27]?";
def strip: (sub(wrapre; "") | sub(envre; "")) as $n
  | if $n != . then ($n | strip) elif test(bashc) then (sub(bashc; "") | strip) else . end;
def segs: [splits("&&|\\|\\||[;|\\n()]")] | map(sub("^\\s+"; "") | strip);
# The closing quote of a bash -c body is shed ONLY when the command holds such a body: a quoted
# alternation handed to pgrep -fl must not become a push (measured, 4 graph rows).
# A quoted string holding a separator is ONE shell word, never a command boundary, so a grep or ps
# alternation `x|git push -u origin HEAD|y` must not split into a push segment (measured, 4 graph
# rows). A heredoc body is data too. A `-c` body keeps its quotes and is re-split by strip.
def qmask: gsub("<<-?\\s*[\"\\x27]?(?<t>[A-Za-z_][A-Za-z0-9_]*)[\"\\x27]?(?<r>[^\\n]*)\\n(?:[^\\n]*\\n)*?\\s*\\k<t>(?=\\n|$)"; "<<H" + .r)
  | gsub("(?<p>-[A-Za-z]*c\\s+)?(?<q>\\x27[^\\x27]*\\x27|\"(?:[^\"\\\\]|\\\\[\\s\\S])*\")";
    if .p != null then .p + .q elif (.q | test("[;&|()\\n]")) then "Q" else .q end);
def csegs: (qmask | segs) as $s | if test("(^|[\\s;&|(])(\\S*/)?(bash|sh|zsh)(\\s+-[A-Za-z]+)*\\s+-[A-Za-z]*c\\s")
  then $s | map(sub("[\"\\x27]\\s*&?\\s*$"; "")) else $s end;
def words: [splits("\\s+")] | map(select(. != "") | unq);
def gitre: "^(\\S*/)?git(\\s+(-C|-c|--git-dir|--work-tree|--namespace)\\s+(\"[^\"]*\"|\\x27[^\\x27]*\\x27|\\S+)|\\s+-\\S+)*\\s+";
# <<< COMMIT-GRAMMAR END <<<
def gitcommit: test(gitre + "commit(\\s|$)");
def dryrun: words | map(select(. == "--dry-run")) | length > 0;
def precmd: words as $w | ([range(0; $w | length) | select($w[.] == "commit")] | first) as $k | $w[0:$k];
def cdirs: precmd as $p | [range(0; ($p | length) - 1) as $i | select($p[$i] == "-C") | $p[$i + 1]];
([(.cwd // ""), (.transcript_path // ""), (.agent_id // "")] | map(tostring) | join("\u001f")),
# $D is each segment group depth: the separators segs splits on, read in the same order, and
# every ( opens a group and every ) closes one. A cd sets the target of a later commit only
# while its own group is still open at that commit: a cd inside $( ) or ( ) never leaks out.
(((.tool_input.command // "") | tostring) as $c
 | ($c | csegs) as $s
 | ($c | qmask | [match("&&|\\|\\||[;|\\n()]"; "g") | .string]) as $d
 | [foreach range(0; $s | length) as $k (0;
     if $k == 0 then 0 elif $d[$k - 1] == "(" then . + 1 elif $d[$k - 1] == ")" then . - 1 else . end)] as $D
 | range(0; $s | length) as $i
 | select($s[$i] | gitcommit and (dryrun | not))
 | ([range(0; $i) as $j
     | select(($s[$j] | words | length >= 2 and .[0] == "cd") and ($D[$j:$i + 1] | min) >= $D[$j])
     | $s[$j] | words | .[1]] | last // "") as $cd
 | (["C", $cd] + ($s[$i] | cdirs)) | join("\u001f"))'
PARSED="$(jq -r "$CIG_JQ" <<< "$IN" 2>/dev/null)" || cig_raw
[ -n "$PARSED" ] || cig_raw

CWD=""; TRANSCRIPT=""; AGENT_ID=""; SEGS=""
{ IFS=$'\x1f' read -r CWD TRANSCRIPT AGENT_ID; SEGS="$(cat)"; } <<< "$PARSED"
[ -n "$SEGS" ] || exit 0

# THE UPDATER GATE. An /ai-dlc-update session commits the pull while a paused sprint's snapshot
# can still hold rows; its commits are not a wave's. The marker is the transcript's last /ai-dlc
# or /ai-dlc-update invocation (I126).
if [ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ]; then
  # >>> I126 SESSION-MARKER SCAN: the next line, byte-identical in every bound hook >>>
  LAST_SKILL=$(grep -oE '"role":"user","content":"<command-message>ai-dlc(-update)?</command-message>\\n<command-name>/ai-dlc(-update)?</command-name>|"name":"Skill","input":\{"skill":"ai-dlc(-update)?"' "$TRANSCRIPT" 2>/dev/null | tail -1)
  case "$LAST_SKILL" in
    *'/ai-dlc-update</command-name>'|*'"skill":"ai-dlc-update"') exit 0 ;;
  esac
fi

# THE TARGET TEST. One verdict per commit segment; any segment into the lead tree is guarded.
cig_abs() { # cig_abs <base> <dir>
  case "$2" in
    /*) printf '%s' "$2" ;;
    "~") printf '%s' "${HOME:-}" ;;
    "~/"*) printf '%s/%s' "${HOME:-}" "${2#\~/}" ;;
    *) printf '%s/%s' "$1" "$2" ;;
  esac
}
cig_top() { # cig_top <dir> -> the physical toplevel, or exit 1
  local t
  t="$(git -C "$1" rev-parse --show-toplevel 2>/dev/null)" && [ -n "$t" ] || return 1
  (cd "$t" 2>/dev/null && pwd -P)
}
LEAD_TOP="$(cig_top "$ROOT")" || exit 0
HIT=0
while IFS= read -r seg; do
  [ -n "$seg" ] || continue
  rest="${seg#C$'\x1f'}"
  cd_dir="${rest%%$'\x1f'*}"
  t="$CWD"
  [ -n "$cd_dir" ] && t="$(cig_abs "$t" "$cd_dir")"
  case "$rest" in
    *$'\x1f'*)
      cdirs="${rest#*$'\x1f'}"
      while [ -n "$cdirs" ]; do
        t="$(cig_abs "$t" "${cdirs%%$'\x1f'*}")"
        case "$cdirs" in *$'\x1f'*) cdirs="${cdirs#*$'\x1f'}" ;; *) cdirs="" ;; esac
      done ;;
  esac
  # AN UNRESOLVABLE TARGET IS JUDGED AS THE CALLER'S OWN TREE, never skipped: an unexpanded
  # `$W`, a directory that does not exist. With no resolvable cwd either, it is the lead tree.
  top="$(cig_top "$t")" || top="$(cig_top "$CWD")" || { HIT=1; break; }
  [ "$top" = "$LEAD_TOP" ] && { HIT=1; break; }
done <<< "$SEGS"
[ "$HIT" = 1 ] || exit 0

# THE LIVE SET, minus the caller.
OWN_TU=""
if [ -n "$AGENT_ID" ] && [ -n "$TRANSCRIPT" ]; then
  OWN_TU="$(jq -r '.toolUseId // empty' "${TRANSCRIPT%.jsonl}/subagents/agent-${AGENT_ID}.meta.json" 2>/dev/null)" || OWN_TU=""
fi
TABLE="$(ai_dlc_inflight_table "$SNAP" list 2>/dev/null)" || TABLE=""
OPEN_IDS=""; OPEN_N=0
ai_dlc_live_dispatches "$TRANSCRIPT" "$STATE_DIR"

# THE OPEN SET IS A NO-ROW DETECTOR, as Check 0 uses it (header: A ROW IS AUTHORITATIVE).
ALLROW=" $(awk '/^##[[:space:]]+In-Flight Teammates/ { inb=1; next } inb && /^##[[:space:]]/ { inb=0 }
  inb { s = $0; while (match(s, /(toolu|call)_[A-Za-z0-9_-]+/)) { printf "%s ", substr(s, RSTART, RLENGTH); s = substr(s, RSTART + RLENGTH) } }' "$SNAP" 2>/dev/null) "
OPEN_REST=""
while IFS= read -r oid; do
  [ -n "$oid" ] || continue
  [ "$oid" = "$OWN_TU" ] && continue
  case "$ALLROW" in *" $oid "*) continue ;; esac
  OPEN_REST="${OPEN_REST}${oid}"$'\n'
done <<< "$OPEN_IDS"
if [ -n "$OPEN_REST" ] && [ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ]; then
  # The notification prefix is resolved from the harness-origin declaration (I91), the way
  # ai-dlc-continue.sh's agent_bg_read resolves it; no readable schema = no notification subtracts.
  HO=""
  for _hc in "${ROOT}/.claude/schemas/harness-origin.json" "${ROOT}/core/schemas/harness-origin.json"; do
    [ -f "$_hc" ] && { HO="$_hc"; break; }
  done
  DONE=" $(jq -r --slurpfile ho "${HO:-/dev/null}" '([$ho[0].prefixes? // [] | .[] | select(type == "string" and ltrimstr("<") == "task-notification")] | first // null) as $tn
      | select($tn != null and type == "object") | (.message.content? // empty)
      | if type == "string" then . elif type == "array" then (.[] | select(type == "object" and .type == "text") | .text // empty) else empty end
      | select(contains($tn + ">"))
      | scan($tn + ">[\\s\\S]*?</" + ($tn | ltrimstr("<")) + ">")
      | select(test("<status>completed</status>"))
      | capture("<tool-use-id>(?<t>[^<]*)</tool-use-id>").t' "$TRANSCRIPT" 2>/dev/null | tr '\n' ' ') "
  _rest="$OPEN_REST"; OPEN_REST=""
  while IFS= read -r oid; do
    [ -n "$oid" ] || continue
    case "$DONE" in *" $oid "*) continue ;; esac
    OPEN_REST="${OPEN_REST}${oid}"$'\n'
  done <<< "$_rest"
fi

# THE IN-FLIGHT ROWS, minus the caller's own. Kept as `<first word><US><cells joined by | >` lines.
ROWS=""
while IFS= read -r l; do
  case "$l" in R$'\t'*) ;; *) continue ;; esac
  cells="${l#R$'\t'}"
  cell1="${cells%%$'\t'*}"
  words1=" ${cell1//\`/} "
  first="${words1# }"; first="${first%% *}"
  if [ -n "$AGENT_ID" ] && [ "$first" = "$AGENT_ID" ]; then continue; fi
  if [ -n "$OWN_TU" ]; then case "$words1" in *" $OWN_TU "*) continue ;; esac; fi
  ROWS="${ROWS}${first}"$'\x1f'"${cells//$'\t'/ | }"$'\n'
done <<< "$TABLE"

# THE OPEN DISPATCHES, each with what the guard knows to fill the row that clears it: the ledger row's
# name, role, ts and mark_file, and the agent id of the spawn meta sidecar whose toolUseId it is.
# `<toolu><US><name><US><role><US><ts><US><deliverable><US><agent id>` per open id.
OPEN_INFO=""
if [ -n "$OPEN_REST" ]; then
  _aid="$(jq -rn 'inputs | select(type == "object") | select((.toolUseId // "") != "")
      | .toolUseId + "\u001f" + (input_filename | split("/") | last | sub("^agent-"; "") | sub("\\.meta\\.json$"; ""))' \
      "${TRANSCRIPT%.jsonl}/subagents"/agent-*.meta.json 2>/dev/null </dev/null)" || _aid=""
  OPEN_INFO="$(jq -rs --arg ids "$OPEN_REST" --arg aid "$_aid" '($ids | split("\n") | map(select(. != ""))) as $I
      | ($aid | split("\n") | map(select(. != "") | split("\u001f") | {key: .[0], value: .[1]}) | from_entries) as $A
      | ([ .[] | select(type == "object") | select((.tool_use_id // "") as $t | any($I[]; . == $t)) ]
         | group_by(.tool_use_id) | map(last) | map({key: .tool_use_id, value: .}) | from_entries) as $M
      | $I[] | . as $t | ($M[$t] // {}) as $r
      | [$t, ($r.name // ""), ($r.role // ""), ($r.ts // ""), ($r.mark_file // ""), ($A[$t] // "")]
      | map(tostring | gsub("[\u001f\n|]"; " ")) | join("\u001f")' \
      "$STATE_DIR/spawn-ledger.jsonl" 2>/dev/null)" || OPEN_INFO=""
  # A ledger that could not be read still names every open id.
  if [ -z "$OPEN_INFO" ]; then
    while IFS= read -r oid; do
      [ -n "$oid" ] && OPEN_INFO="${OPEN_INFO}${oid}"$'\x1f\x1f\x1f\x1f\x1f'$'\n'
    done <<< "$OPEN_REST"
  fi
fi

# ONE AGENT IS COUNTED ONCE. A name-only In-Flight row (no id in its agent cell) and an open dispatch
# are the same teammate when the row's first word equals the dispatch's ledger name and exactly one
# row and exactly one open dispatch carry that name; that pair is one entry. A name two rows or two
# dispatches share is not joined: both entries stay, and the text says the pairing is unknown.
cnt() { # cnt <field number> <value> <lines>: how many lines carry <value> in that US-separated field
  local n=0 x f1 f2
  while IFS= read -r x; do
    [ -n "$x" ] || continue
    IFS=$'\x1f' read -r f1 f2 _ <<< "$x"
    if [ "$1" = 1 ]; then [ "$f1" = "$2" ] && n=$((n + 1)); else [ "$f2" = "$2" ] && n=$((n + 1)); fi
  done <<< "$3"
  printf '%s' "$n"
}
# The first word of EVERY row's agent cell, any status: a name-only row that is not in-flight cannot
# be joined for the count, but the remedy for its dispatch rewrites that row rather than adding one.
ROWFIRST=" $(awk '/^##[[:space:]]+In-Flight Teammates/ { inb=1; next } inb && /^##[[:space:]]/ { inb=0 }
  inb && /\|/ { r = $0; sub(/^[[:space:]]*\|/, "", r); split(r, c, "|"); x = c[1]; gsub(/`/, "", x)
    sub(/^[[:space:]]+/, "", x); sub(/[[:space:]].*$/, "", x); if (x != "" && x !~ /^-+$/ && tolower(x) != "agent") printf "%s ", x }' "$SNAP" 2>/dev/null) "
LIVE=""; N=0; FIX=""; JOINED=" "; AMBIG=0
while IFS= read -r e; do
  [ -n "$e" ] || continue
  IFS=$'\x1f' read -r t nm rl ts dl ag <<< "$e"
  cell="${ag:+$ag }$t"
  row="'${cell} | ${rl:-<role>} | ${dl:-<deliverable>} | ${ts:-<dispatched-at>} | delivered-reachable'"
  if [ -n "$nm" ] && [ "$(cnt 1 "$nm" "$ROWS")" = 1 ] && [ "$(cnt 2 "$nm" "$OPEN_INFO")" = 1 ]; then
    JOINED="${JOINED}${nm} "
    LIVE="${LIVE}
  - \`${t}\` -- ${nm} | ${rl:-<no role>}: its In-Flight row \`${nm}\` reads in-flight and names it by name only"
    FIX="${FIX}
  - \`${t}\`: \`${SU_SHOW} --row-replace ${nm} ${row}\` once it has delivered; to stop it, TaskStop, then the same with \`stopped\`."
  elif [ -n "$nm" ] && [ "$(cnt 2 "$nm" "$OPEN_INFO")" = 1 ] && [ "$(printf '%s' "$ROWFIRST" | tr ' ' '\n' | grep -cxF -- "$nm")" = 1 ] \
       && [ "$(cnt 1 "$nm" "$ROWS")" = 0 ]; then
    LIVE="${LIVE}
  - \`${t}\` -- ${nm} | ${rl:-<no role>} (dispatched; its In-Flight row \`${nm}\` names it by name only, so that row does not clear it; no stop record, no completed notification)"
    FIX="${FIX}
  - \`${t}\`: \`${SU_SHOW} --row-replace ${nm} ${row}\` once it has delivered; to stop it, TaskStop, then the same with \`stopped\`."
  else
    [ -n "$nm" ] && [ "$(cnt 1 "$nm" "$ROWS")" -gt 0 ] && AMBIG=1
    LIVE="${LIVE}
  - \`${t}\` -- ${nm:-<no ledger row>} | ${rl:-<no role>} (dispatched; no In-Flight row carries its id, no stop record, no completed notification)"
    FIX="${FIX}
  - \`${t}\`: \`${SU_SHOW} --row-add ${row}\` once it has delivered; to stop it, TaskStop, then the same row with \`stopped\`."
  fi
  N=$((N + 1))
done <<< "$OPEN_INFO"
while IFS= read -r r; do
  [ -n "$r" ] || continue
  first="${r%%$'\x1f'*}"
  case "$JOINED" in *" $first "*) continue ;; esac
  LIVE="${LIVE}
  - ${r#*$'\x1f'} (In-Flight row reads in-flight)"
  FIX="${FIX}
  - \`${first}\`: \`${SU_SHOW} --row-status ${first} delivered-reachable\` once it has delivered; to stop it, TaskStop, then \`${SU_SHOW} --row-status ${first} stopped\`."
  N=$((N + 1))
done <<< "$ROWS"
[ "$N" -gt 0 ] || exit 0
NOTE=""
[ "$AMBIG" = 0 ] || NOTE="
A dispatch above shares its ledger name with more than one In-Flight row or dispatch, so it is not paired with a row and may be counted twice."

if [ -n "$AGENT_ID" ]; then
  REASON="ai-dlc-commit-inflight-guard: DENIED -- this git commit targets the lead tree while ${N} other dispatched teammate(s) are live:${LIVE}${NOTE}
${WHY} Do not retry this commit and do not wait for them. Report done, and name every file you left uncommitted in that report; the lead commits them after the wave drains."
else
  REASON="ai-dlc-commit-inflight-guard: DENIED -- this git commit targets the lead tree while ${N} dispatched teammate(s) are live:${LIVE}${NOTE}
${WHY} Defer the commit and keep working; commit between waves, once every teammate has delivered. What clears each one:${FIX}
\`git commit --dry-run\` is not refused."
fi
jq -n --arg r "$REASON" '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: $r}}'
exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
cig_main "$@"
