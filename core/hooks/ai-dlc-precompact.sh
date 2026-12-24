#!/bin/bash
#
# AI/DLC PreCompact Hook
#
# Runs immediately before Claude Code compacts the conversation, on both the
# `auto` and `manual` triggers. It does two things and blocks nothing.
#
# 1. STEERS THE SUMMARIZER. This hook's stdout becomes the compaction's
#    custom instructions. Claude Code REPLACES the instruction field with the
#    joined stdout of all succeeding PreCompact hooks -- so the incoming
#    `custom_instructions` must be echoed back, or a user's
#    `/compact <instructions>` is silently discarded.
#
# 2. FLUSHES A MECHANICAL SIDECAR. The pipeline snapshot is refreshed at gate
#    passages and sub-step boundaries, so at compaction time it can be up to one
#    sub-step stale. A shell script cannot make the lead write prose, but it can
#    capture the facts that moved: branch, commit, working tree, sprint status,
#    and the tail of the gate log. `ai-dlc-recover.sh` names both files. After the
#    steering text it appends the newest fan-out round's state and the list of open
#    escalations (part 3).
#
# WHY IT MUST NOT BLOCK. PreCompact supports blocking. Blocking a compaction
# that fired because the context is nearly full leaves the next stop at Claude
# Code's hard block (effectiveWindow - 3000), which is an unrecoverable API
# failure rather than a degraded turn. Steering only.
#
# INSTALL
#   .claude/settings.json:
#     "PreCompact": [{ "matcher": "auto|manual",
#       "hooks": [{ "type": "command",
#                   "command": "$CLAUDE_PROJECT_DIR/.claude/hooks/ai-dlc-precompact.sh" }] }]

# The whole program is pcx_main, so a fixture can source this file; executed, it runs at the end.
pcx_main() {
set -u

PROJECT_DIR="${CLAUDE_PROJECT_DIR:-.}"
STATE_DIR="${PROJECT_DIR}/_bmad-output"
SNAPSHOT="${STATE_DIR}/pipeline-snapshot.md"
SIDECAR="${STATE_DIR}/pipeline-snapshot.precompact.md"
GATE_LOG="${STATE_DIR}/implementation-artifacts/gate-log.md"
SPRINT_STATUS="${STATE_DIR}/implementation-artifacts/sprint-status.yaml"

INPUT="$(cat 2>/dev/null || true)"

# Arm only for an active pipeline. Same convention as ai-dlc-pause.sh and
# ai-dlc-continue.sh: no snapshot means no pipeline, so stay out of the way.
[ -f "$SNAPSHOT" ] || exit 0

# THE LEAD ONLY. A teammate runs in the same project dir, so it sees the same
# snapshot and the same settings.json -- the gate above does NOT exclude it. This
# hook TRUNCATES the lead's precompact sidecar (`>"$SIDECAR"`), so a teammate
# compacting would overwrite the lead's recovery net with its own delta: the lead
# would come back from ITS compaction reading a subagent's context as its own.
#
# Whether a teammate's compaction reaches PreCompact at all is not established --
# ai-dlc-subagent-probe.sh (SubagentStop) exists to measure exactly that. The
# gate is correct either way: a no-op if teammates never fire it, and the
# difference between a clean and a corrupted recovery if they do. ai-dlc-recover.sh
# and ai-dlc-context-sensor.sh already guard this way; precompact and postcompact
# did not, and nothing decided that asymmetry -- it was an omission.
if command -v jq >/dev/null 2>&1; then
  _AGENT_ID="$(printf '%s' "$INPUT" | jq -r '.agent_id // empty' 2>/dev/null || true)"
  [ -z "$_AGENT_ID" ] || exit 0
fi

field() {
  if command -v jq >/dev/null 2>&1; then
    printf '%s' "$INPUT" | jq -r "$1 // empty" 2>/dev/null
  fi
}

TRIGGER="$(field '.trigger')"
CUSTOM="$(field '.custom_instructions')"
[ -n "$TRIGGER" ] || TRIGGER="unknown"

# -----------------------------------------------------------------------------
# 1. Mechanical sidecar. Overwritten each compaction, so it never accretes and
#    needs no Rule 25 rotation.
# -----------------------------------------------------------------------------
{
  printf '# Pre-Compact Sidecar\n\n'
  printf 'Mechanical state captured by `.claude/hooks/ai-dlc-precompact.sh`\n'
  printf 'immediately before compaction. Covers the delta since the snapshot'\''s\n'
  printf 'last sub-step write. Overwritten on every compaction.\n\n'
  printf -- '- captured_at: %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  printf -- '- trigger: %s\n' "$TRIGGER"
  printf -- '- branch: %s\n' "$(git -C "$PROJECT_DIR" branch --show-current 2>/dev/null || echo '(not a git repo)')"
  printf -- '- last_commit: %s\n' "$(git -C "$PROJECT_DIR" log -1 --oneline 2>/dev/null || echo '(none)')"
  printf '\n## Working tree (first 20 entries)\n\n```\n'
  git -C "$PROJECT_DIR" status --short 2>/dev/null | head -20
  printf '```\n'

  if [ -f "$SPRINT_STATUS" ]; then
    printf '\n## sprint-status.yaml\n\n```yaml\n'
    cat "$SPRINT_STATUS"
    printf '```\n'
  fi

  if [ -f "$GATE_LOG" ]; then
    printf '\n## gate-log.md (tail, 40 lines)\n\n```\n'
    tail -40 "$GATE_LOG"
    printf '```\n'
  fi
} >"$SIDECAR" 2>/dev/null

# -----------------------------------------------------------------------------
# 2. Summarizer steering. stdout -> compaction custom instructions.
#    Echo the user's instructions first; ours append, never replace.
# -----------------------------------------------------------------------------
if [ -n "$CUSTOM" ]; then
  printf '%s\n\n' "$CUSTOM"
fi

cat <<'EOF'
An AI/DLC pipeline is mid-sprint. The authoritative state lives on disk at
_bmad-output/pipeline-snapshot.md and is re-injected after compaction; do not
attempt to reconstruct it from the conversation. When summarizing, preserve
verbatim rather than paraphrasing:

- Every LOCKED_REQUIREMENTS entry and any Rule 11 user directive, exactly as worded.
- The current step file, the last gate passed, and any in-flight sub-step.
- Open adversarial findings and unresolved escalations, with their identifiers.
- Any decision the user accepted or rejected, and the stated reason.
- Exact error strings, failing test names, and file paths under discussion.

Discard freely: tool output already written to disk, file contents that can be
re-read, and narration of completed steps.
EOF

# -----------------------------------------------------------------------------
# 3. Round state and open escalations, appended to the sidecar. LAST: part 1 is
#    already written whole, and the block is built in temp files and appended only
#    when look.sh finished inside its bound, exited 0 and printed the row of the
#    directory it was asked for (an exit 0 alone is not an answer: look.sh exits 0
#    with nothing but ABSENT rows). In every other case the sidecar stays exactly
#    as part 1 wrote it. Nothing here reaches stdout, which is the summarizer's
#    instructions.
#
#    THE DIRECTORY is the newest by mtime under s<N>/shards/, <N> what
#    `sprint-status.sh sprint-id` answers. A directory's mtime moves when a file is created, renamed or
#    removed in it, so of two rounds in flight it is the one a seat last delivered
#    into. The block's first line names it, how many it was chosen from and the
#    second newest.
#
#    THE BOUND. 10 s for the sprint id, 30 s for look.sh and 20 s for the listing:
#    together within the minute a hook may be given, and several times what each
#    took on the largest records measured. The child runs in its own process group
#    (`set -m`), so the kill takes its children with it and touches nothing else.
#    It is sent only while this hook lives: after that the group's number may be a stranger's.
# -----------------------------------------------------------------------------
bounded() { # bounded <seconds> <out file> <command...> -> the command's status, 137 when it was killed
  local s="$1" o="$2" p w rc; shift 2
  set -m
  "$@" >"$o" 2>/dev/null </dev/null &
  p=$!
  { sleep "$s"; kill -0 "$$" 2>/dev/null && kill -KILL -- "-$p"; } >/dev/null 2>&1 </dev/null &
  w=$!
  set +m
  wait "$p"; rc=$?
  case $'\n'"$(jobs -pr)"$'\n' in *$'\n'"$w"$'\n'*) kill -KILL -- "-$w" ;; esac   # a lost timer's number may be a stranger's
  wait "$w"
  return "$rc"
}
listing() { # listing <scripts dir> <pending.md> <entries file>: --open's report on stdout, --open-entries' rows in the file
  local rc=0
  bash "$1/validate-escalation-status-vocabulary.sh" --open "$2" || rc=$?
  [ "$rc" -le 1 ] || return "$rc"
  # The ( ) stay: bash 3.2 can read a failed plain command as 0 when it gets the last child's old pid.
  ( bash "$1/validate-escalation-status-vocabulary.sh" --open-entries "$2" >"$3" ) || rc=$?
  return "$rc"
}
# The block's rows are cut by byte (awk substr, cut, head -c, here and in look.sh), which can end inside a UTF-8 character:
# drop each sequence that is shorter than its first byte says. An awk that counts characters never made such a cut.
whole_chars() { # whole_chars <file> -> its lines on stdout
  LC_ALL=C awk 'BEGIN { chars = (length("\303\251") == 1) }
    chars || !/[\300-\367]/ { print; next }
    { s = $0; o = ""
      while (match(s, /[\300-\367][\200-\277]*/)) {
        c = substr(s, RSTART, 1); w = (c ~ /[\300-\337]/) ? 2 : (c ~ /[\340-\357]/) ? 3 : 4
        o = o substr(s, 1, RSTART - 1) (RLENGTH >= w ? substr(s, RSTART, RLENGTH) : ""); s = substr(s, RSTART + RLENGTH) }
      print o s }' "$1"
}
round_block() {
  local scripts="" c t
  cd "$PROJECT_DIR" || return 0
  for c in scripts/ai-dlc core/scripts; do [ -f "$c/look.sh" ] && { scripts="$c"; break; }; done
  [ -n "$scripts" ] || return 0
  t="$(mktemp -d "${TMPDIR:-/tmp}/ai-dlc-precompact.XXXXXX")" || return 0
  round_body
  rm -rf "$t"
}
round_body() { # with round_block's $scripts and $t
  local sprint slot dirs dir next n beat f rc pending=docs/escalations/pending.md
  bounded 10 "$t/sprint" bash "$scripts/sprint-status.sh" sprint-id --root "$PWD" || return 0
  sprint="$(cat "$t/sprint")"
  case "$sprint" in ''|*[!0-9]*) return 0 ;; esac
  slot="_bmad-output/planning-artifacts/s$sprint"
  dirs="$(ls -td "$slot"/shards/*/)" && [ -n "$dirs" ] || return 0
  n="$(grep -c . <<<"$dirs")"
  dir="$(sed -n 1p <<<"$dirs")"; dir="${dir%/}"
  next="$(sed -n 2p <<<"$dirs")"; next="${next%/}"
  export AI_DLC_PROJECT_ROOT="$PWD"
  bounded 30 "$t/look" bash "$scripts/look.sh" round --dir "$dir" && ( grep -qF -- "$dir/ seats=" "$t/look" ) || return 0
  {
    printf '\n## Round state\n\n'
    echo "shard dir $dir (newest by mtime of $n under $slot/shards/${next:+; next ${next##*/}})"
    cat "$t/look"
    find "$slot" -name join.cmd -exec grep -lF -- "shards/${dir##*/}/" {} + | LC_ALL=C sort >"$t/beats"
    beat=""; n=0
    while IFS= read -r f; do n=$((n + 1)); if [ -z "$beat" ] || [ "$f" -nt "$beat" ]; then beat="$f"; fi; done <"$t/beats"
    if [ -n "$beat" ]; then echo "beat command, from $beat (newest by mtime of $n naming the directory):"; head -c 4000 "$beat"
    else echo "ABSENT join.cmd naming $dir/"; fi
    printf '\n## Open escalations (%s)\n\n' "$pending"
    # Its exit is a verdict on the file, not on the listing; above 1 there is no complete listing.
    rc=0
    [ ! -f "$pending" ] || bounded 20 "$t/open" listing "$scripts" "$pending" "$t/entries" || rc=$?
    if [ "$rc" -gt 128 ]; then echo "ABSENT listing of $pending (not finished within 20 s)"
    elif [ "$rc" -gt 1 ] || [ ! -s "$t/open" ]; then echo "ABSENT listing of $pending"
    else
      grep -E '^(OPEN-UNACTED [A-Z_]+ [0-9]+|OPEN [0-9]+ of [0-9]+)$' "$t/open"
      # Blocking and operator-owned statuses first, then the rest; newest first in each. An inline entry prints one row
      # per occurrence, so only its last is kept, and it is counted once.
      [ ! -s "$t/entries" ] || awk -F'\t' -v cap=30 -v more="$scripts/validate-escalation-status-vocabulary.sh --open-entries $pending" '
        $1 == "ENTRY" && $4 == "unclassified" { if ($5 !~ /^\*\*\[/ || !($5 in us)) u++; us[$5] = 1 }
        $1 == "ENTRY" && $4 == "open" { n++; st[n] = $3; hd[n] = $5; row[n] = "L" $2 " " $3 " " $5
          rk[n] = ($3 == "HARD_BLOCK") ? 1 : ($3 == "OPERATOR_DECISION") ? 2 : ($3 == "DEFERRAL_REQUEST") ? 3 : 4 }
        END {
          for (r = 1; r <= 4; r++) for (i = n; i >= 1; i--) if (rk[i] == r) {
            if (hd[i] ~ /^\*\*\[/) { if (hd[i] in seen) continue; seen[hd[i]] = 1 }
            if (++k <= cap) print substr(row[i], 1, 200) }
          if (u) print u " entry(ies) with no status, or one outside the vocabulary (every entry: " more ")"
          if (k > cap) print k - cap " more open entries (every entry: " more ")" }' "$t/entries"
    fi
  } >"$t/block"
  f=block; whole_chars "$t/block" >"$t/whole" && [ -s "$t/whole" ] && f=whole
  cat "$t/$f" >>"$SIDECAR"
}
case "$SIDECAR" in /*) ;; *) SIDECAR="$PWD/$SIDECAR" ;; esac
( round_block ) >/dev/null 2>&1 </dev/null

exit 0
}
# Executed, it runs; sourced, it has defined pcx_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
pcx_main "$@"
