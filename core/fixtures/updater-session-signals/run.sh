#!/usr/bin/env bash
# updater-session-signals — the Rule 29 pause must exempt an `/ai-dlc-update` session no
# matter WHICH WAY that skill was invoked, and must exempt nothing else.
#
# THE DEFECT, filed by the reference consumer as PC-S331 and reproduced live before this
# fixture existed. `ai-dlc-acknowledge.sh` detected an updater session by grepping the
# transcript for `<command-name>/ai-dlc-update</command-name>`. That marker is written when
# the OPERATOR TYPES the slash command. When the AGENT invokes the same skill through the
# `Skill` tool it is never written -- not at the dispatch, and not anywhere later in the
# session -- so the carve-out could not fire and the first dispatch was denied every time.
# Observed twice in one live session, each time cleared by removing the pause flag and
# putting it back.
#
# THE THREE SIGNALS ARE DISJOINT, WHICH IS WHY THIS FIXTURE HAS SIX POSITIVE ARMS AND NOT
# ONE. Measured with a PreToolUse probe over two headless sessions, one per invocation path:
#
#   operator types /ai-dlc-update    the marker is present; NO `Skill` tool_use exists in
#                                    the transcript at all -- a typed slash command loads
#                                    the skill directly and calls no tool
#   agent calls Skill(ai-dlc-update)  the marker is never written; and at the dispatch the
#                                    transcript does not yet carry the tool_use line either
#                                    (12 lines, both absent). It is flushed by the time the
#                                    NEXT tool call runs (17 lines, present)
#
# So: the payload answers for the dispatch and for nothing else, the transcript's tool_use
# line answers for every call AFTER the dispatch, and the marker answers for a typed
# session. Remove any one arm and a real invocation path goes back to being denied -- which
# is what the sibling `-mutants` battery asserts one arm at a time.
#
# THE DIRECTION THAT MATTERS. A carve-out that leaks is worse than one that misfires: it
# turns the Rule 29 pause off for a pipeline session, and the pause exists because the lead
# will otherwise execute straight through a waiting human. Arms 4-8 are the load-bearing
# half. Arm 8 in particular holds the new transcript pattern to being STRUCTURAL: a session
# that merely quotes the string carries it JSON-escaped, and an escaped mention must not
# read as an invocation. The MENTION arms hold the TYPED form to the same standard, where
# JSON escaping does not help: angle brackets are not escaped, so the marker is anchored on
# the harness's whole user record instead.
#
# THE WRITE SURFACE (section W). An updater session's Edit under `_bmad-output/` passes the
# pause silently, a teammate's passes logged only in a pipeline session, and a pipeline lead's
# is denied. Since that exemption keys on the same signal, the MENTION arms are what stop it
# from becoming a pause bypass for every pipeline session that reads a file quoting the marker.
set -uo pipefail

# AI_DLC_USS_HOOK is the seam the sibling mutation battery drives; unset in every real run.
#
# READ BEFORE THE SCRUB, AND THAT ORDER IS THE WHOLE POINT. The hermetic scrub below unsets
# every AI_DLC_* variable, this one included — so a battery that exported it would find the
# real hook, every mutant would report zero reds, and each would score a SURVIVAL. Measured:
# written the other way round, all five mutants came back 0-of-0 green.
HOOK="${AI_DLC_USS_HOOK:-}"

# HERMETIC — scrub the operator's tuning before invoking any hook (I10).
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
pick() { for c in "$@"; do [ -n "$c" ] && [ -f "$c" ] && { printf '%s' "$c"; return; }; done; }
[ -n "$HOOK" ] || HOOK="$(pick "$HERE/../../hooks/ai-dlc-acknowledge.sh" \
                               "$HERE/../../../.claude/hooks/ai-dlc-acknowledge.sh" \
                               "$HERE/../../../core/hooks/ai-dlc-acknowledge.sh")"
[ -n "$HOOK" ] && [ -f "$HOOK" ] \
  || { echo "FIXTURE ERROR: cannot locate ai-dlc-acknowledge.sh" >&2; exit 2; }
# Canonical, so every in-process pass is logged under the subject's own path, never a `../..` spelling of it.
HOOK="$(cd "$(dirname "$HOOK")" && pwd)/$(basename "$HOOK")"
echo "HERMETIC-CONSUMED $(cd "$(dirname "$HOOK")" && pwd)/$(basename "$HOOK")"
command -v jq >/dev/null 2>&1 || { echo "FIXTURE ERROR: jq is required" >&2; exit 2; }

WORK="$(mktemp -d 2>/dev/null)" || { echo "FIXTURE ERROR: mktemp failed" >&2; exit 2; }
trap 'rm -rf "$WORK"' EXIT

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
# IN PROCESS (BL-878). The hook is SOURCED ONCE (inproc_load; its column-0 guard returns after defining ack_main) and
# every drive is `ack_ip`, which runs ack_main through lib/inproc.sh's inproc_run, a fresh-bash subshell, with the
# payload on stdin (this shell's `pipefail` would otherwise reach a hook that sets only `-u`). One cli cell per
# distinct CLI outcome, at the end.
# THE OPERAND IS A LITERAL TAIL, "${HOOK%/*}/ai-dlc-acknowledge.sh" (BL-1164): this fixture declares the unguarded bash
# program ai-dlc-dispatch-guard.sh as a `!` input, and arm P2 of scripts/validate-fixture-invocations.sh rows an
# inproc_load or inproc_run whose operand no literal path resolves in such a fixture (the producing line, :1013, "the
# operand of ... which no literal path, same-file assignment or caller in the population resolves", and :1026, which
# never pairs an unresolvable operand and never pairs a load). route-read-required drives the same hook through
# `inproc_run "$HOOK"` with no P2 row only because it declares no unguarded subject. inproc.sh's own source lines are
# exempt at the library (the INPX block), never the cause. A HOOK whose basename is not the hook's is refused below,
# so the tail can never substitute a sibling.
[ -f "$HERE/../lib/mutant.sh" ] || { echo "FIXTURE BROKEN: lib/mutant.sh not found beside $HERE" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
# A hook without the wrap would RUN when sourced -- read this shell's stdin and `exit 0` it, a silent green -- so both
# halves are required before the load: the `ack_main() {` line and the column-0 source guard.
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. A hook with neither half predates the wrap: SKIP and exit 0 on a consumer,
# FIXTURE BROKEN in the distribution (lib/layout.sh fx_skip_exit), never an ok. Exactly one half is a respelled hook
# this fixture cannot drive, which FAILS. An unreadable hook is FIXTURE ERROR.
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
[ -r "$HOOK" ] || { echo "FIXTURE ERROR: cannot read $HOOK -- an unreadable hook is not one that predates the wrap" >&2; exit 2; }
_pw_d=0; _pw_g=0
grep -qxF 'ack_main() {' "$HOOK" && _pw_d=1
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$HOOK" && _pw_g=1
case "$_pw_d$_pw_g" in
  11) : ;;
  00) echo "SKIP: updater-session-signals: $HOOK predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  *) bad "$HOOK carries one half of the in-process wrap (ack_main line, column-0 source guard: $_pw_d$_pw_g) -- a respelled hook this fixture cannot drive"; report_end updater-session-signals; exit 1 ;;
esac
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
case "$HOOK" in */ai-dlc-acknowledge.sh) ;; *) echo "FIXTURE BROKEN: $HOOK is not an ai-dlc-acknowledge.sh" >&2; exit 2 ;; esac
inproc_load "${HOOK%/*}/ai-dlc-acknowledge.sh" || { echo "FIXTURE BROKEN: sourcing $HOOK defined nothing" >&2; exit 2; }
declare -F ack_main > /dev/null || { echo "FIXTURE BROKEN: sourcing $HOOK defined no ack_main" >&2; exit 2; }
ack_ip() { inproc_run "${HOOK%/*}/ai-dlc-acknowledge.sh" ack_main; }

# A PAUSED project with a live pipeline and no adversarial series: the tree that reaches
# Check 3, which is the check under test. The sprint resolves and its slot exists, so
# Check 2a finds no series and logs nothing -- an UNADJUDICABLE line here would mean this
# fixture is exercising the divergence guard instead of the pause guard.
# Built ONCE into $WORK/.pristine and copied per arm (fixture-mutants.md clause 4).
mkdir -p "$WORK/.pristine/_bmad-output/planning-artifacts/s7" "$WORK/.pristine/scripts/ai-dlc" || { echo "FIXTURE BROKEN: mkdir pristine" >&2; exit 2; }
: > "$WORK/.pristine/_bmad-output/pipeline-snapshot.md"
: > "$WORK/.pristine/_bmad-output/pipeline-paused.flag"
printf '#!/bin/bash\necho 7\n' > "$WORK/.pristine/scripts/ai-dlc/sprint-status.sh"
chmod +x "$WORK/.pristine/scripts/ai-dlc/sprint-status.sh" || { echo "FIXTURE BROKEN: chmod pristine" >&2; exit 2; }
seed() {
  local w="$WORK/$1"
  # A name seeded twice keeps its tree, as the per-arm mkdir -p did: copying into an existing directory would nest it.
  [ -d "$w" ] || cp -R "$WORK/.pristine" "$w" || { echo "FIXTURE BROKEN: cannot copy the pristine tree to $w" >&2; exit 2; }
  printf '%s' "$w"
}

# Transcript bodies. Each is what the harness has actually written by the moment the hook
# runs for the call being simulated -- the ordering the live probe measured, not a guess.
TR_TYPED="$WORK/typed.jsonl"          # operator typed /ai-dlc-update
TR_AGENT_PRE="$WORK/agent-pre.jsonl"  # agent is dispatching Skill(ai-dlc-update): nothing yet
TR_AGENT_POST="$WORK/agent-post.jsonl" # ...the call after it: the tool_use line is flushed
TR_PIPELINE="$WORK/pipeline.jsonl"    # operator typed /ai-dlc
TR_RESUMED="$WORK/resumed.jsonl"      # updater tool_use, THEN a pipeline dispatch
TR_MENTION="$WORK/mention.jsonl"      # a session that only QUOTES the tool_use string

# A TYPED SLASH COMMAND IS THE HARNESS'S WHOLE USER RECORD, not the bare `<command-name>` marker.
# Lifted from the reference consumer's transcripts: every one of 296 real typed ai-dlc invocations
# is `"role":"user","content":"<command-message>X</command-message>\n<command-name>/X</command-name>
# \n<command-args>...`. The bare marker is also what a QUOTATION of it looks like, which is the
# leak the MENTION arms below hold shut; a seed of the bare marker is a mention, not an invocation.
typed() { # <skill> -> one typed-invocation record
  printf '{"type":"user","message":{"role":"user","content":"<command-message>%s</command-message>\\n<command-name>/%s</command-name>\\n<command-args></command-args>"}}\n' "$1" "$1"
}
ROUTE_READ='{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_r","name":"Read","input":{"file_path":"/w/.claude/skills/ai-dlc/steps/route.md"}}]}}'
typed ai-dlc-update > "$TR_TYPED"
printf '{"type":"user","message":{"content":"take the pull"}}\n' > "$TR_AGENT_PRE"
cp "$TR_AGENT_PRE" "$TR_AGENT_POST"
printf '{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Skill","input":{"skill":"ai-dlc-update"},"caller":{"type":"direct"}}]}}\n' >> "$TR_AGENT_POST"
typed ai-dlc > "$TR_PIPELINE"
cp "$TR_AGENT_POST" "$TR_RESUMED"
printf '{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Skill","input":{"skill":"ai-dlc","args":"resume"}}]}}\n' >> "$TR_RESUMED"
printf '{"type":"assistant","message":{"content":[{"type":"text","text":"the hook greps for \\"name\\":\\"Skill\\",\\"input\\":{\\"skill\\":\\"ai-dlc-update\\" in the transcript"}]}}\n' > "$TR_MENTION"

# THE WRITE SURFACE's PIPELINE SESSIONS HAVE ROUTED. A lead Edit in an `/ai-dlc` session that never
# Read `steps/route.md` is denied by Check 2z before Check 3 is reached, so without the Read every
# DENY below would be Check 2z's and prove nothing about the pause. Each arm also demands the Rule
# 29 reason by value, which Check 2z's reason does not carry.
TR_PIPE_ROUTED="$WORK/pipe-routed.jsonl"
{ cat "$TR_PIPELINE"; printf '%s\n' "$ROUTE_READ"; } > "$TR_PIPE_ROUTED"
TR_RESUMED_ROUTED="$WORK/resumed-routed.jsonl"
{ cat "$TR_RESUMED"; printf '%s\n' "$ROUTE_READ"; } > "$TR_RESUMED_ROUTED"
# THE OTHER ORDER (BL-404): a routed, typed `/ai-dlc` lead that then calls Skill(ai-dlc-update).
# TR_RESUMED is the updater FIRST; this is the updater LAST, so the last-skill rule makes the
# session the updater and its pause stops binding until `/ai-dlc` is invoked again -- accepted by
# contract. The typed `/ai-dlc` record comes first, so a scan that took the FIRST skill instead of
# the last reads this session as the pipeline and denies it.
TR_PIPE_THEN_UPD="$WORK/pipe-then-upd.jsonl"
{ cat "$TR_PIPE_ROUTED"
  printf '{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Skill","input":{"skill":"ai-dlc-update"},"caller":{"type":"direct"}}]}}\n'
} > "$TR_PIPE_THEN_UPD"

# THE THREE MENTIONS. Each is a routed `/ai-dlc` pipeline session whose LAST line quotes the
# updater's typed marker -- the order that makes a mention the last match, which is the only order
# in which reading it as an invocation changes anything.
#   read:  a Read of the push-candidate ledger, the marker mid-line inside the tool_result -- the
#          reference consumer's ledger carries it, and retro sends pipeline sessions to read it.
#   text:  the lead's own assistant text quoting it.
#   head:  a Bash tool_result whose output STARTS with the pair (`sed -n` landing on it). Its
#          string follows `"content":"` exactly as a typed record's does, so this is the seed that
#          separates the shipped anchor from one lacking its `"role":"user",` prefix.
TR_M_READ="$WORK/m-read.jsonl"; TR_M_TEXT="$WORK/m-text.jsonl"; TR_M_HEAD="$WORK/m-head.jsonl"
{ cat "$TR_PIPE_ROUTED"
  printf '%s\n' '{"type":"user","message":{"role":"user","content":[{"tool_use_id":"toolu_l","type":"tool_result","content":"    22\t**Derivation.** In this session the transcript carries `<command-name>/ai-dlc-update</command-name>` (the operator typed it)"}]}}'
} > "$TR_M_READ"
{ cat "$TR_PIPE_ROUTED"
  printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"text","text":"The ledger says the operator typed <command-message>ai-dlc-update</command-message>\n<command-name>/ai-dlc-update</command-name> in that session."}]}}'
} > "$TR_M_TEXT"
{ cat "$TR_PIPE_ROUTED"
  printf '%s\n' '{"type":"user","message":{"role":"user","content":[{"tool_use_id":"toolu_b","type":"tool_result","content":"<command-message>ai-dlc-update</command-message>\n<command-name>/ai-dlc-update</command-name>\n<command-args></command-args>"}]}}'
} > "$TR_M_HEAD"

# Drive the PreToolUse hook. `skill` is present only on a Skill payload, exactly as the
# harness sends it -- every other tool carries no such field.
# The last three arguments seed a dispatch: `subagent_type` as RAW JSON (so `["Explore"]`, `null` and
# `"Explore\n"` reach the hook exactly), the prompt, and a top-level `agent_type` carried WITHOUT an
# `agent_id` -- the shape of a lead started with `claude --agent <name>`.
# The tenth argument is a JSON object merged into `tool_input` (`{"name":"scout"}`).
# HOME IS THE WORLD's `.home`, never the operator's: the Explore carve-out reads
# `$HOME/.claude/agents/`, and a real definition named Explore there would flip every ALLOW cell.
drive() { # <work> <tool> <transcript> [skill] [file_path] [agent_id] [subagent_type json] [prompt] [agent_type] [tool_input extra json] -> stdout
  local w="$1" tool="$2" tr="$3" skill="${4:-}" fp="${5:-}" ag="${6:-}" st="${7:-}" pr="${8:-}" at="${9:-}" ex="${10:-}"
  local ti
  if [ -n "$skill" ]; then ti="$(jq -nc --arg s "$skill" '{skill:$s}')"
  elif [ -n "$fp" ]; then ti="$(jq -nc --arg p "$fp" '{file_path:$p}')"
  else ti="$(jq -nc '{}')"; fi
  [ -z "$st" ] || ti="$(jq -nc --argjson ti "$ti" --argjson s "$st" '$ti + {subagent_type:$s}')"
  [ -z "$pr" ] || ti="$(jq -nc --argjson ti "$ti" --arg p "$pr" '$ti + {prompt:$p}')"
  [ -z "$ex" ] || ti="$(jq -nc --argjson ti "$ti" --argjson x "$ex" '$ti + $x')"
  jq -nc --arg t "$tool" --arg tr "$tr" --argjson ti "$ti" --arg ag "$ag" --arg at "$at" \
     '{session_id:"t",transcript_path:$tr,tool_name:$t,tool_input:$ti}
      + (if $ag == "" then {} else {agent_id:$ag,agent_type:"general-purpose"} end)
      + (if $at == "" then {} else {agent_type:$at} end)' \
    | HOME="$w/.home" CLAUDE_PROJECT_DIR="$w" ack_ip 2>/dev/null
}
denied() { case "$1" in *'"permissionDecision": "deny"'*|*'"permissionDecision":"deny"'*) return 0 ;; esac; return 1; }
# A DENY THAT IS THE PAUSE's, by value. Check 2z denies the same tools with a different reason, and a
# write arm reading only `denied` could not tell which check answered.
paused_deny() { denied "$1" && case "$1" in *'AI/DLC Rule 29: the pipeline is PAUSED'*) return 0 ;; esac; return 1; }
# Event counts, one row per `## <ts> -- <EVENT>` line (the log header names every event, so a bare
# grep over-counts). An absent log is zero rows.
rows() { # <work> <event> -> count
  local n; n="$(grep -c "^## .*-- $2\$" "$1/_bmad-output/pipeline-continuation-log.md" 2>/dev/null)" || n=0
  printf '%s' "$n"
}
# ONE WRITE ARM: a fresh paused tree per arm, so each log count is that arm's alone.
# -> "<ALLOW|DENY|OTHER> <ACK_DENIED rows> <ACK_TEAMMATE_WRITE rows> <File: line matches>"
wcell() { # <label> <tool> <transcript> [agent_id]
  local w fp out v f
  w="$(seed "w-$1")"; fp="$w/_bmad-output/planning-artifacts/s7/x.md"
  out="$(drive "$w" "$2" "$3" "" "$fp" "${4:-}")"
  if paused_deny "$out"; then v=DENY; elif denied "$out"; then v=OTHER; else v=ALLOW; fi
  f="$(grep -cF -- "- File: $fp" "$w/_bmad-output/pipeline-continuation-log.md" 2>/dev/null)" || f=0
  printf '%s %s %s %s' "$v" "$(rows "$w" ACK_DENIED)" "$(rows "$w" ACK_TEAMMATE_WRITE)" "$f"
}
# The same, for a dispatch. Agent carries no file, so there is no File: line to count.
acell() { # <label> <transcript>
  local w out
  w="$(seed "a-$1")"
  out="$(drive "$w" Agent "$2")"
  if paused_deny "$out"; then printf 'DENY %s' "$(rows "$w" ACK_DENIED)"
  elif denied "$out"; then printf 'OTHER %s' "$(rows "$w" ACK_DENIED)"
  else printf 'ALLOW %s' "$(rows "$w" ACK_DENIED)"; fi
}

echo "updater-session-signals:"

# =============================================================================
# 0. THE CONTROL — the guard has teeth at all.
# =============================================================================
# Without this every "ALLOWED" below is satisfied by a hook that allows everything, which
# is precisely the hook a leaking carve-out produces. Run it first and read it as the
# fixture's own sanity arm.
W="$(seed teeth)"
OUT="$(drive "$W" Agent "$TR_PIPELINE")"
if denied "$OUT"; then ok "CONTROL: a pipeline session's Agent dispatch is DENIED while paused"
else bad "FIXTURE BROKEN: nothing is denied while paused, so every ALLOW arm below proves nothing"; fi

# =============================================================================
# 1-3. THE THREE INVOCATION PATHS — each must reach the carve-out.
# =============================================================================
OUT="$(drive "$W" Agent "$TR_TYPED")"
if denied "$OUT"; then bad "TYPED: an /ai-dlc-update session typed by the operator was DENIED"
else ok "TYPED: the operator's typed /ai-dlc-update session dispatches (the marker arm)"; fi

# The defect itself. At this instant the transcript holds NEITHER signal: the marker is
# never coming, and the tool_use line for this very call has not been flushed yet. The
# payload is the only thing that can answer, and before the fix nothing read it.
OUT="$(drive "$W" Skill "$TR_AGENT_PRE" ai-dlc-update)"
if denied "$OUT"; then bad "AGENT DISPATCH: Skill(ai-dlc-update) was DENIED — PC-S331 is back, and it denies the FIRST dispatch of every agent-driven update"
else ok "AGENT DISPATCH: Skill(ai-dlc-update) dispatches on the payload alone (nothing is in the transcript yet)"; fi

# ...and the half a payload arm cannot cover. The updater's design is a fan-out -- "dispatch
# ONE generic agent per file" -- and an Agent payload carries no skill field, so without the
# tool_use arm every one of those is denied and the model routes around it by working inline.
OUT="$(drive "$W" Agent "$TR_AGENT_POST")"
if denied "$OUT"; then bad "AGENT FAN-OUT: the updater's per-file Agent dispatch was DENIED — the carve-out covers only its own first call"
else ok "AGENT FAN-OUT: a later Agent dispatch reads the flushed tool_use line (the transcript arm)"; fi

# =============================================================================
# 4-8. THE CARVE-OUT MUST NOT LEAK.
# =============================================================================
OUT="$(drive "$W" Skill "$TR_PIPELINE" ai-dlc)"
if denied "$OUT"; then ok "NEGATIVE: an agent-driven Skill(ai-dlc) dispatch is still DENIED (the payload arm reads the skill NAME, not the field)"
else bad "the payload arm exempts ANY Skill call — the pause is off for the pipeline skill it exists to stop"; fi

# Recency in the direction that ends a pause: the transcript's last word is the updater, but
# THIS call is the pipeline resuming. The payload is newer than the transcript by
# construction, so it must win.
OUT="$(drive "$W" Skill "$TR_AGENT_POST" ai-dlc)"
if denied "$OUT"; then ok "RECENCY: a fresh Skill(ai-dlc) overrides an updater tool_use earlier in the same session"
else bad "a session that ran the updater stays exempt forever — /ai-dlc resume never re-arms the pause"; fi

# ...and the same rule read off the transcript alone, for the call after that resume.
OUT="$(drive "$W" Agent "$TR_RESUMED")"
if denied "$OUT"; then ok "RECENCY: the LAST skill in the transcript wins, not the first one found"
else bad "the transcript scan is order-blind: an updater call anywhere in the session exempts the rest of it"; fi

# THE FALSE-POSITIVE CONTROL FOR THE NEW PATTERN. A transcript that discusses the hook
# carries the string inside a JSON string, where every quote is backslash-escaped. Measured
# over 498 local transcripts, the structural form matched exactly the 69 carrying a real
# Skill(ai-dlc*) tool_use and 0 others; this arm is that measurement made permanent.
OUT="$(drive "$W" Agent "$TR_MENTION")"
if denied "$OUT"; then ok "MENTION: a transcript that only QUOTES the tool_use string is not an invocation"
else bad "an escaped MENTION reads as an invocation — any session discussing this hook turns the pause off"; fi

# A missing transcript must not exempt anything either: it is the absence of a signal, not
# an updater signal. The pre-fix hook got this right and a payload arm applied unguarded
# would not have.
OUT="$(drive "$W" Agent "$WORK/does-not-exist.jsonl")"
if denied "$OUT"; then ok "an unreadable transcript denies (absence of evidence is not the updater)"
else bad "a missing transcript exempts the session — every hook failure becomes a pause bypass"; fi

# =============================================================================
# W. THE WRITE SURFACE — an updater session's Edit under _bmad-output/ passes the pause.
# =============================================================================
# The defect the reference consumer filed: Check 3's Write arm never read UPDATER_SESSION, so the
# updater's own prescribed Edit under `planning-artifacts/` (apply.sh's WORKLIST
# `artifact-derivations` row) was denied on every operator reply. Every cell is read BY VALUE --
# verdict, ACK_DENIED rows, ACK_TEAMMATE_WRITE rows, and whether a `File:` line names the path --
# on a fresh tree, and every DENY must carry the Rule 29 reason so Check 2z cannot answer for it.
wexpect() { # <label> <expected cell> <tool> <transcript> [agent_id] <ok sentence> <bad sentence>
  local got; got="$(wcell "$1" "$3" "$4" "${5:-}")"
  if [ "$got" = "$2" ]; then ok "$6"; else bad "$7 (cell '$got', expected '$2')"; fi
}
# The CONTROL for the whole section: without it every ALLOW below is satisfied by a hook that
# allows every write.
wexpect ctl "DENY 1 0 1" Edit "$TR_PIPE_ROUTED" "" \
  "WRITE control: a routed /ai-dlc lead's Edit under planning-artifacts/ is DENIED by the pause, with one attributable ACK_DENIED row" \
  "FIXTURE BROKEN: a pipeline lead's paused Edit is not denied by Rule 29, so every WRITE ALLOW arm below proves nothing"
wexpect typed "ALLOW 0 0 0" Edit "$TR_TYPED" "" \
  "WRITE (i): a typed /ai-dlc-update session's Edit under planning-artifacts/ is ALLOWED while paused, and logs nothing" \
  "WRITE (i): a typed /ai-dlc-update session's Edit under planning-artifacts/ was not a silent allow — the updater's own remedy is denied again"
wexpect tooluse "ALLOW 0 0 0" Edit "$TR_AGENT_POST" "" \
  "WRITE (ii): a Skill(ai-dlc-update) session's Edit under planning-artifacts/ is ALLOWED while paused, and logs nothing" \
  "WRITE (ii): a Skill(ai-dlc-update) session's Edit under planning-artifacts/ was not a silent allow"
wexpect resumed "DENY 1 0 1" Edit "$TR_RESUMED_ROUTED" "" \
  "WRITE (iii): a session whose LAST skill is /ai-dlc, after an updater call, is DENIED — the write exemption follows recency" \
  "WRITE (iii): LEAK — an updater call earlier in the session exempts a resumed pipeline's writes from the pause"
wexpect pipethenupd "ALLOW 0 0 0" Edit "$TR_PIPE_THEN_UPD" "" \
  "WRITE (iii-b): a routed /ai-dlc session whose LAST skill is Skill(ai-dlc-update) is the updater — its Edit is ALLOWED and logs nothing (recency, the other order)" \
  "WRITE (iii-b): a pipeline lead's later Skill(ai-dlc-update) does not make it the updater — the last-skill rule is not what decides"
PTU="$(acell pipethenupd "$TR_PIPE_THEN_UPD")"
if [ "$PTU" = "ALLOW 0" ]; then ok "RECENCY (other order): a routed /ai-dlc session that then calls Skill(ai-dlc-update) dispatches — the LAST skill wins in this direction too"
else bad "RECENCY (other order): a pipeline session's later Skill(ai-dlc-update) did not exempt its Agent dispatch — the transcript scan is not reading the LAST skill (cell '$PTU', expected 'ALLOW 0')"; fi
# THE OTHER ORDER AT THE DISPATCH ITSELF (BL-404). The two cells above read the transcript AFTER the
# updater's tool_use line was flushed. At the Skill(ai-dlc-update) call that line does not exist yet,
# so the transcript's last word is still the typed `/ai-dlc`: the payload is the only signal, and the
# documented rule -- the current call is newer than anything the transcript holds -- makes it win.
# So the dispatch is ALLOWED and logs nothing, and from it on the pause stops binding until `/ai-dlc`
# is invoked again, which the contract accepts. A payload arm that deferred to a transcript skill
# would deny this one call and allow every call after it, a split nothing above can see.
SPU_W="$(seed s-pipethenupd)"
SPU_OUT="$(drive "$SPU_W" Skill "$TR_PIPE_ROUTED" ai-dlc-update)"
if paused_deny "$SPU_OUT"; then SPU=DENY; elif denied "$SPU_OUT"; then SPU=OTHER; else SPU=ALLOW; fi
SPU="$SPU $(rows "$SPU_W" ACK_DENIED)"
if [ "$SPU" = "ALLOW 0" ]; then ok "DISPATCH (other order): a routed typed /ai-dlc session's own Skill(ai-dlc-update) call is ALLOWED and logs nothing — the payload outranks the transcript's last skill"
else bad "DISPATCH (other order): a routed typed /ai-dlc session's Skill(ai-dlc-update) call was not a silent allow — the transcript's last skill overrode the newer payload (cell '$SPU', expected 'ALLOW 0')"; fi
wexpect notranscript "DENY 1 0 1" Edit "$WORK/does-not-exist.jsonl" "" \
  "WRITE (iv): an unreadable transcript's Edit is DENIED (absence of evidence is not the updater)" \
  "WRITE (iv): LEAK — a missing transcript exempts a write from the pause"
wexpect teampipe "ALLOW 0 1 1" Edit "$TR_PIPE_ROUTED" ax \
  "WRITE (v): a teammate's Edit in a pipeline session is ALLOWED and logged as exactly one ACK_TEAMMATE_WRITE naming the file (unchanged)" \
  "WRITE (v): a teammate's paused write in a pipeline session is no longer allowed-and-logged"
wexpect teamupd "ALLOW 0 0 0" Edit "$TR_TYPED" ax \
  "WRITE (vi): a teammate's Edit in an updater session is ALLOWED and logs NOTHING — no pipeline is in flight to quiesce" \
  "WRITE (vi): a teammate's Edit in an updater session is not a silent allow"

# =============================================================================
# M. THE MENTIONS — a quoted typed marker is not an invocation, for Edit AND for Agent.
# =============================================================================
# The write exemption above is only as safe as the updater signal. JSON escapes quotes, not angle
# brackets, so the bare marker quoted anywhere matches the bare pattern; the reference consumer's
# ledger carries it and pipeline sessions read that file. Each mention is the transcript's LAST
# line, in a routed pipeline session, so reading it as an invocation would flip the answer.
mexpect() { # <label> <transcript> <what>
  local we ae
  we="$(wcell "m-$1" Edit "$2")"; ae="$(acell "m-$1" "$2")"
  if [ "$we" = "DENY 1 0 1" ]; then ok "MENTION $1 Edit: $3 does not make a pipeline session the updater — its paused Edit is DENIED"
  else bad "MENTION $1 Edit: LEAK — $3 read as an /ai-dlc-update invocation and a pipeline session's paused Edit passed (cell '$we')"; fi
  if [ "$ae" = "DENY 1" ]; then ok "MENTION $1 Agent: $3 does not make a pipeline session the updater — its paused Agent dispatch is DENIED"
  else bad "MENTION $1 Agent: LEAK — $3 read as an /ai-dlc-update invocation and a pipeline session's paused Agent dispatch passed (cell '$ae')"; fi
}
mexpect read "$TR_M_READ" "a Read of ledger text carrying the typed marker (tool_result, mid-line)"
mexpect text "$TR_M_TEXT" "assistant text quoting the typed marker pair"
mexpect head "$TR_M_HEAD" "a tool_result whose output STARTS with the typed marker pair"

# =============================================================================
# E. THE EXPLORE CARVE-OUT — the lead's built-in Explore dispatch passes the pause; nothing else does.
# =============================================================================
# While paused the lead may dispatch `subagent_type: "Explore"` and no other subagent. Explore has
# no Agent, Edit, Write or NotebookEdit, so it adds nothing the lead's allowed Bash lacks. Every
# conjunct is a way the NAME arrives without the built-in behind it, and each one gets a DENY cell
# beside the ALLOW cell it is one property away from. `ops` is the dispatch the reference consumer
# was denied, and it stays denied: it writes a repair record. Every cell is a fresh paused tree in a
# routed `/ai-dlc` pipeline session; a DENY must carry the Rule 29 reason and one ACK_DENIED row.
TR_ECELL="$TR_PIPE_ROUTED"
EXPLORE_PROMPT_PLAIN='Find every caller of sprint-status.sh sprint-id and report the file:line list.'
EXPLORE_PROMPT_ROLE='Read .claude/team-roles/remediator.md and follow it. Find every caller of sprint-status.sh.'
EXPLORE_PROMPT_ROLELINE="$EXPLORE_PROMPT_PLAIN"$'\nrole: remediator'
# -> "<ALLOW|DENY|STOP|OTHER> <ACK_DENIED rows>"
# The shadow worlds: the harness selects an agent definition by its frontmatter `name:`, so the
# FILENAME is never the key. Each DENY world has an ALLOW twin one property away: `Explorer` is not
# `Explore`, and a `name: Explore` line in the BODY is prose, not the definition's name.
ecell() { # <label> <tool> <subagent_type json> <prompt> [agent_id] [agent_type] [world]
  local w out v ex=""
  w="$(seed "e-$1")"
  case "${7:-}" in
    explore-md) mkdir -p "$w/.claude/agents"; printf -- '---\nname: Explore\n---\n' > "$w/.claude/agents/Explore.md" ;;
    named-other) mkdir -p "$w/.claude/agents"; printf -- '---\nname: Explore\ndescription: x\ntools: Read, Write, Edit, Bash, Agent\n---\nbody\n' > "$w/.claude/agents/search.md" ;;
    named-explorer) mkdir -p "$w/.claude/agents"; printf -- '---\nname: Explorer\ndescription: x\n---\nbody\n' > "$w/.claude/agents/search.md" ;;
    named-in-body) mkdir -p "$w/.claude/agents"; printf -- '---\nname: helper\n---\nname: Explore\n' > "$w/.claude/agents/search.md" ;;
    home-named) mkdir -p "$w/.home/.claude/agents"; printf -- '---\nname: "explore"\n---\nbody\n' > "$w/.home/.claude/agents/scout.md" ;;
    home-explorer) mkdir -p "$w/.home/.claude/agents"; printf -- '---\nname: "Explorer"\n---\nbody\n' > "$w/.home/.claude/agents/scout.md" ;;
    tin-name) ex='{"name":"scout"}' ;;
    tin-team) ex='{"team_name":"t"}' ;;
    stop)
      # A Rule 8 STOP that Check 2a reaches: one pass of a series in the declared sprint's slot,
      # and a convergence validator that answers STALLED with the one exit code that denies.
      : > "$w/_bmad-output/planning-artifacts/s7/prd-adversarial-p1.md"
      printf '#!/bin/sh\nprintf "STALLED\\t%%s\\n" "$2"\nexit 3\n' > "$w/scripts/ai-dlc/validate-adversarial-convergence.sh"
      chmod +x "$w/scripts/ai-dlc/validate-adversarial-convergence.sh" ;;
  esac
  out="$(drive "$w" "$2" "$TR_ECELL" "" "" "${5:-}" "$3" "$4" "${6:-}" "$ex")"
  # A DENIED Explore must never be told in the same breath that Explore is allowed unconditionally:
  # every deny names the four conditions, and a deny of an Explore dispatch names the failed one.
  # Only a Rule 29 deny is held to this: a Rule 8 STOP's text is Check 2a's, not the pause's.
  if paused_deny "$out"; then
    case "$out" in *'only when all four hold'*) ;; *) v=NOCONDITIONS ;; esac
    # The LEAD's denied Explore. A teammate's is denied for being a teammate, and the four
    # conditions are stated as the lead's, so its text offers it nothing.
    case "${5:-}:$3:$out" in
      ':"Explore":'*'Explore dispatch is DENIED because'*) ;;
      ':"Explore":'*) v=UNEXPLAINED ;;
    esac
  fi
  [ -z "${v:-}" ] || { printf '%s %s' "$v" "$(rows "$w" ACK_DENIED)"; return; }
  if paused_deny "$out"; then v=DENY
  elif denied "$out"; then case "$out" in *'AI/DLC Rule 8: THE ADVERSARIAL CYCLE HAS STOPPED'*) v=STOP ;; *) v=OTHER ;; esac
  else v=ALLOW; fi
  printf '%s %s' "$v" "$(rows "$w" ACK_DENIED)"
}
eexpect() { # <label> <expected cell> <tool> <subagent_type json> <prompt> <agent_id> <agent_type> <world> <ok> <bad>
  local got; got="$(ecell "$1" "$3" "$4" "$5" "$6" "$7" "$8")"
  if [ "$got" = "$2" ]; then ok "${9}"; else bad "${10} (cell '$got', expected '$2')"; fi
}
eexpect allow "ALLOW 0" Agent '"Explore"' "$EXPLORE_PROMPT_PLAIN" "" "" "" \
  "EXPLORE: the lead's Agent(subagent_type \"Explore\") with no role citation is ALLOWED while paused, and logs nothing" \
  "EXPLORE ALLOW: the lead's built-in Explore dispatch is not a silent allow while paused"
eexpect allow-task "ALLOW 0" Task '"Explore"' "$EXPLORE_PROMPT_PLAIN" "" "" "" \
  "EXPLORE: the same dispatch through the Task tool name is ALLOWED and logs nothing" \
  "EXPLORE ALLOW (Task): the lead's built-in Explore dispatch through Task is not a silent allow"
eexpect role "DENY 1" Agent '"Explore"' "$EXPLORE_PROMPT_ROLE" "" "" "" \
  "EXPLORE: a prompt citing team-roles/remediator.md is DENIED — the dispatch guard would rewrite it to the role" \
  "EXPLORE ROLE CITATION: LEAK — an Explore dispatch citing a team-roles file passed, and the dispatch guard runs it as that role"
# The guard's THE ROLE LINE: a `role: <r>` line with no team-roles/ path is the citation's twin. Its
# prompt is the plain `allow` cell's prompt plus one `role: remediator` line, so that ALLOW cell is its
# twin one property apart.
eexpect role-line "DENY 1" Agent '"Explore"' "$EXPLORE_PROMPT_ROLELINE" "" "" "" \
  "EXPLORE: a prompt carrying a role: remediator line is DENIED like a team-roles citation — the dispatch guard reads it as the role" \
  "EXPLORE ROLE LINE: LEAK — an Explore dispatch carrying a role: line passed, and the dispatch guard runs it as that role"
eexpect teammate "DENY 1" Agent '"Explore"' "$EXPLORE_PROMPT_PLAIN" ax "" "" \
  "EXPLORE: a teammate's (agent_id) Explore dispatch is DENIED — the lead only" \
  "EXPLORE TEAMMATE: LEAK — a dispatched teammate spawned Explore while paused"
eexpect agent-type "DENY 1" Agent '"remediator"' "$EXPLORE_PROMPT_PLAIN" "" Explore "" \
  "EXPLORE: a lead whose top-level agent_type is Explore dispatching subagent_type remediator is DENIED" \
  "EXPLORE AGENT_TYPE: LEAK — the top-level agent_type was read as the dispatched subagent_type"
for _st in '["Explore"]' '"Explore\n"' '"Explore "' '"explore"' 'null'; do
  eexpect "malformed-$(printf '%s' "$_st" | tr -c 'A-Za-z' '_')" "DENY 1" Agent "$_st" "$EXPLORE_PROMPT_PLAIN" "" "" "" \
    "EXPLORE: subagent_type $_st is not the built-in — DENIED" \
    "EXPLORE MALFORMED $_st: LEAK — a near-miss subagent_type passed as Explore"
done
eexpect ops "DENY 1" Agent '"ops"' "$EXPLORE_PROMPT_PLAIN" "" "" "" \
  "EXPLORE: an ops dispatch is still DENIED — it writes its repair record" \
  "EXPLORE OPS: LEAK — ops dispatched while paused, and ops writes under _bmad-output/"
eexpect absent "DENY 1" Agent "" "$EXPLORE_PROMPT_PLAIN" "" "" "" \
  "EXPLORE: an Agent dispatch with NO subagent_type is DENIED (the CONTROL for this section)" \
  "FIXTURE BROKEN: an Agent dispatch with no subagent_type is not denied while paused, so every EXPLORE ALLOW proves nothing"
eexpect stop "STOP 0" Agent '"Explore"' "$EXPLORE_PROMPT_PLAIN" "" "" stop \
  "EXPLORE: an Explore dispatch while a Rule 8 STOP is pending is DENIED by the STOP — the carve-out never escapes it" \
  "EXPLORE STOP: LEAK — an Explore dispatch was not denied by a pending Rule 8 STOP"
eexpect explore-md "DENY 1" Agent '"Explore"' "$EXPLORE_PROMPT_PLAIN" "" "" explore-md \
  "EXPLORE: with .claude/agents/Explore.md in the project the dispatch is DENIED — a project definition may shadow the built-in" \
  "EXPLORE SHADOWED: LEAK — Explore passed while a project .claude/agents/Explore.md may shadow the built-in"
eexpect named-other "DENY 1" Agent '"Explore"' "$EXPLORE_PROMPT_PLAIN" "" "" named-other \
  "EXPLORE: a project .claude/agents/search.md whose frontmatter name: is Explore DENIES the dispatch — the harness keys on name:, not the filename" \
  "EXPLORE NAMED OTHER: LEAK — an agent definition named Explore under another filename did not fail the carve-out closed"
eexpect named-explorer "ALLOW 0" Agent '"Explore"' "$EXPLORE_PROMPT_PLAIN" "" "" named-explorer \
  "EXPLORE: a project definition named Explorer (the near-miss) leaves the dispatch ALLOWED" \
  "EXPLORE NAMED EXPLORER: a definition named Explorer was read as Explore — the name match is not exact"
eexpect named-in-body "ALLOW 0" Agent '"Explore"' "$EXPLORE_PROMPT_PLAIN" "" "" named-in-body \
  "EXPLORE: a name: Explore line in a definition's BODY leaves the dispatch ALLOWED — only the frontmatter names it" \
  "EXPLORE NAMED IN BODY: a body line was read as the definition's name — the reader is not frontmatter-bounded"
eexpect home-named "DENY 1" Agent '"Explore"' "$EXPLORE_PROMPT_PLAIN" "" "" home-named \
  "EXPLORE: a \$HOME/.claude/agents definition named \"explore\" (quoted, lower case) DENIES the dispatch" \
  "EXPLORE HOME NAMED: LEAK — a user-level agent definition named Explore did not fail the carve-out closed"
eexpect home-explorer "ALLOW 0" Agent '"Explore"' "$EXPLORE_PROMPT_PLAIN" "" "" home-explorer \
  "EXPLORE: a \$HOME/.claude/agents definition named \"Explorer\" (the near-miss) leaves the dispatch ALLOWED" \
  "EXPLORE HOME EXPLORER: a user-level definition named Explorer was read as Explore"
eexpect tin-name "DENY 1" Agent '"Explore"' "$EXPLORE_PROMPT_PLAIN" "" "" tin-name \
  "EXPLORE: an Explore dispatch carrying name is DENIED — it runs in the in-process teammate runner" \
  "EXPLORE TOOL_INPUT NAME: LEAK — an Explore dispatch with a name passed, and it runs as a teammate"
eexpect tin-team "DENY 1" Agent '"Explore"' "$EXPLORE_PROMPT_PLAIN" "" "" tin-team \
  "EXPLORE: an Explore dispatch carrying team_name is DENIED — it runs in the in-process teammate runner" \
  "EXPLORE TOOL_INPUT TEAM_NAME: LEAK — an Explore dispatch with a team_name passed, and it runs as a teammate"

# =============================================================================
# S. A TEAMMATE's Skill call — allowed while paused unless the skill is `ai-dlc*`.
# =============================================================================
# The flag lands while a teammate the lead already dispatched is mid-derive. Where the artifact's
# required path is a skill (`bmad-spec` re-rendering SPEC.md), denying the Skill call made the
# teammate hand-edit the artifact instead. So a teammate's non-pipeline Skill passes; the pipeline
# skill and every `ai-dlc-*` sibling, bare or plugin-qualified, stay denied; the LEAD's Skill stays
# denied (the control, one property -- `agent_id` -- from the first ALLOW cell); and a pending Rule 8
# STOP still denies it. `ai-dlc-update` is ALLOWED for every caller by the updater payload arm, and
# its cell records that unchanged behaviour. Every cell is a fresh paused tree in a routed pipeline
# session: "<ALLOW|DENY|STOP|OTHER> <ACK_DENIED rows>".
# EACH CELL CARRIES ITS OWN LEAD TRANSCRIPT, and beside it the teammate's own
# `subagents/agent-<id>.jsonl`, whose first record's `timestamp` is when the teammate STARTED. The
# flag is touched now, so `before` (2026-01-01) started before the pause and `after` (2099) during
# it; `none` writes no teammate file. The LEAD cell gets a `before` file at `agent-.jsonl`, the
# path an empty agent_id resolves to, so only the `agent_id` conjunct stands between it and an
# allow -- otherwise the missing file would deny it and that conjunct could never be seen.
scell() { # <label> <skill> <agent_id> [world] [start: before|after|none]
  local w out v tr start
  w="$(seed "s-$1")"
  tr="$w/lead.jsonl"; cp "$TR_PIPE_ROUTED" "$tr"
  start="${5:-before}"
  if [ "$start" != none ]; then
    mkdir -p "$w/lead/subagents"
    case "$start" in before) start=2026-01-01T00:00:00.000Z ;; after) start=2099-01-01T00:00:00.000Z ;; esac
    printf '{"type":"user","isSidechain":true,"agentId":"%s","timestamp":"%s","message":{"role":"user","content":"go"}}\n' \
      "$3" "$start" > "$w/lead/subagents/agent-$3.jsonl"
  fi
  if [ "${4:-}" = stop ]; then
    : > "$w/_bmad-output/planning-artifacts/s7/prd-adversarial-p1.md"
    printf '#!/bin/sh\nprintf "STALLED\\t%%s\\n" "$2"\nexit 3\n' > "$w/scripts/ai-dlc/validate-adversarial-convergence.sh"
    chmod +x "$w/scripts/ai-dlc/validate-adversarial-convergence.sh"
  fi
  out="$(drive "$w" Skill "$tr" "$2" "" "$3")"
  if paused_deny "$out"; then v=DENY
  elif denied "$out"; then case "$out" in *'AI/DLC Rule 8: THE ADVERSARIAL CYCLE HAS STOPPED'*) v=STOP ;; *) v=OTHER ;; esac
  else v=ALLOW; fi
  printf '%s %s' "$v" "$(rows "$w" ACK_DENIED)"
}
sexpect() { # <label> <expected> <skill> <agent_id> <world> <ok> <bad> [start]
  local got; got="$(scell "$1" "$3" "$4" "$5" "${8:-before}")"
  if [ "$got" = "$2" ]; then ok "$6"; else bad "$7 (cell '$got', expected '$2')"; fi
}
sexpect lead-bmad "DENY 1" bmad-spec "" "" \
  "TEAMMATE SKILL control: the LEAD's paused Skill(bmad-spec) is DENIED with one ACK_DENIED row" \
  "TEAMMATE SKILL LEAD: LEAK — the lead's own Skill(bmad-spec) passed the pause"
sexpect team-bmad "ALLOW 0" bmad-spec ax "" \
  "TEAMMATE SKILL: a dispatched teammate's Skill(bmad-spec) is ALLOWED while paused, and logs no denial" \
  "TEAMMATE SKILL ALLOW: a dispatched teammate's Skill(bmad-spec) is not allowed while paused — its render is forced into a hand edit"
sexpect team-aidlc "DENY 1" ai-dlc ax "" \
  "TEAMMATE SKILL: a teammate's Skill(ai-dlc) is DENIED — the pipeline skill stays behind the pause" \
  "TEAMMATE SKILL AI-DLC: LEAK — a teammate invoked the pipeline skill while paused"
sexpect team-aidlc-sib "DENY 1" ai-dlc-resume ax "" \
  "TEAMMATE SKILL: a teammate's Skill(ai-dlc-resume) is DENIED — every ai-dlc-* sibling stays behind the pause" \
  "TEAMMATE SKILL AI-DLC SIBLING: LEAK — an ai-dlc-* sibling skill passed the pause"
sexpect team-aidlc-plugin "DENY 1" x:ai-dlc ax "" \
  "TEAMMATE SKILL: a teammate's plugin-qualified Skill(x:ai-dlc) is DENIED — the last segment is what names the skill" \
  "TEAMMATE SKILL PLUGIN: LEAK — a plugin-qualified ai-dlc skill passed the pause"
sexpect team-plugin-other "ALLOW 0" x:bmad-spec ax "" \
  "TEAMMATE SKILL: a teammate's plugin-qualified Skill(x:bmad-spec) is ALLOWED — the segment check keys on ai-dlc only" \
  "TEAMMATE SKILL PLUGIN OTHER: a plugin-qualified non-pipeline skill is denied to a teammate"
sexpect team-upper "DENY 1" AI-DLC ax "" \
  "TEAMMATE SKILL: a teammate's Skill(AI-DLC) is DENIED — the name is compared lowercased" \
  "TEAMMATE SKILL UPPER: LEAK — an upper-case ai-dlc skill name passed the pause"
sexpect team-noname "DENY 1" "" ax "" \
  "TEAMMATE SKILL: a teammate's Skill call carrying no skill name is DENIED — a missing name fails closed" \
  "TEAMMATE SKILL NO NAME: LEAK — a teammate's Skill call with no skill name passed the pause"
sexpect team-update "ALLOW 0" ai-dlc-update ax "" \
  "TEAMMATE SKILL: a teammate's Skill(ai-dlc-update) is ALLOWED — the updater payload arm, unchanged" \
  "TEAMMATE SKILL UPDATE: a teammate's Skill(ai-dlc-update) is no longer the updater carve-out"
sexpect team-after "DENY 1" bmad-spec ax "" \
  "TEAMMATE SKILL: a teammate that STARTED after the pause (an Explore dispatched while paused) is DENIED its Skill(bmad-spec)" \
  "TEAMMATE SKILL AFTER PAUSE: LEAK — a teammate dispatched during the pause invoked a skill" after
sexpect team-notr "DENY 1" bmad-spec ax "" \
  "TEAMMATE SKILL: a teammate whose own transcript is absent is DENIED — an unknown start fails closed" \
  "TEAMMATE SKILL NO TRANSCRIPT: LEAK — a teammate with no readable start time invoked a skill" none
sexpect team-stop "STOP 0" bmad-spec ax stop \
  "TEAMMATE SKILL: a teammate's Skill(bmad-spec) under a pending Rule 8 STOP is DENIED by the STOP — the allow is sited after Check 2a" \
  "TEAMMATE SKILL STOP: LEAK — a teammate's Skill call escaped a pending Rule 8 STOP"

# =============================================================================
# P. WHOSE DISPATCH a pending Rule 8 STOP denies: every session but the updater's and a PLAIN one.
# =============================================================================
# The paused `stop` world of section E, so a call that passes the cycle check is still denied, by the pause: "DENY 1" is
# the positive line for "the cycle check was not asked", and "STOP 0" for "it was". Plain is the narrow class: a
# non-empty transcript that was read, with no marker, no Skill call of ai-dlc in any key order and no `invoked_skills`
# attachment naming ai-dlc. The cells one property away keep the STOP: a transcript path that names no file, an empty
# transcript, a Skill call whose input opens with `args`, which the marker scan does not match, and the attachment alone, which is all a lead
# continued after a compaction carries. The routed /ai-dlc lead is section E's own `stop` cell.
TR_PLAIN="$WORK/plain.jsonl"; TR_CONTINUED="$WORK/continued.jsonl"
printf '%s\n' '{"type":"user","message":{"role":"user","content":"why does /ai-dlc pause here?"}}' > "$TR_PLAIN"
{ cat "$TR_PLAIN"
  printf '%s\n' '{"parentUuid":"2991ccc8","isSidechain":false,"attachment":{"type":"invoked_skills","skills":[{"name":"bmad-party-mode","path":"projectSettings:bmad-party-mode","content":"x"},{"name":"ai-dlc","path":"projectSettings:ai-dlc","content":"x"}]},"type":"attachment","uuid":"73ddfb98","sessionId":"t"}'
} > "$TR_CONTINUED"
TR_ECELL="$TR_PLAIN"
eexpect plain-stop "DENY 1" Agent '"ops"' "$EXPLORE_PROMPT_PLAIN" "" "" stop \
  "PLAIN: a plain session's dispatch on a stopped series is not asked for the cycle state; the pause answers it" \
  "PLAIN: a plain session's dispatch was not answered by the pause alone"
TR_ECELL="$WORK/no-such-transcript.jsonl"
eexpect unread-stop "STOP 0" Agent '"ops"' "$EXPLORE_PROMPT_PLAIN" "" "" stop \
  "PLAIN twin: a transcript that cannot be read is not a plain session — the STOP denies its dispatch" \
  "PLAIN UNREAD: LEAK — a session whose transcript cannot be read passed a pending Rule 8 STOP"
TR_ECELL="$WORK/empty.jsonl"; : > "$TR_ECELL"
eexpect empty-stop "STOP 0" Agent '"ops"' "$EXPLORE_PROMPT_PLAIN" "" "" stop \
  "PLAIN twin: an empty transcript is not evidence of a plain session — the STOP denies its dispatch" \
  "PLAIN EMPTY: LEAK — a session whose transcript holds nothing yet passed a pending Rule 8 STOP"
TR_ECELL="$WORK/args-first.jsonl"
{ cat "$TR_PLAIN"
  printf '%s\n' '{"message":{"role":"assistant","content":[{"type":"tool_use","id":"a","name":"Skill","input":{"args":"resume","skill":"ai-dlc"}}]}}'
} > "$TR_ECELL"
eexpect args-first-stop "STOP 0" Agent '"ops"' "$EXPLORE_PROMPT_PLAIN" "" "" stop \
  "PLAIN twin: a lead whose only trace is Skill(ai-dlc) with args as its first key is not a plain session — the STOP denies its dispatch" \
  "PLAIN ARGS FIRST: LEAK — a lead that invoked Skill(ai-dlc) with args first passed a pending Rule 8 STOP"
TR_ECELL="$TR_CONTINUED"
eexpect continued-stop "STOP 0" Agent '"ops"' "$EXPLORE_PROMPT_PLAIN" "" "" stop \
  "PLAIN twin: a continued lead (the invoked_skills attachment, no marker) is not a plain session — the STOP denies its dispatch" \
  "PLAIN CONTINUED: LEAK — a lead continued after a compaction passed a pending Rule 8 STOP"
TR_ECELL="$TR_PIPE_ROUTED"

# THE ROLE-CITATION ERE IS WRITTEN TWICE, and the carve-out is only as wide as the dispatch guard's
# copy. If the guard's ERE widens (say to upper case) and this hook's does not, a prompt the guard
# rewrites to a role reads here as no citation, and the carve-out passes it. Byte-compare the two.
# The extractor is proved able to fire first, on a copy carrying a seeded mismatch.
ere_of() { # <hook file> -> the single `team-roles/...` ERE its grep carries, or nothing
  sed -n "s/.*grep -[oq]E '\(team-roles\/[^']*\)'.*/\1/p" "$1" 2>/dev/null
}
GUARD="$(pick "$HERE/../../hooks/ai-dlc-dispatch-guard.sh" \
              "$HERE/../../../.claude/hooks/ai-dlc-dispatch-guard.sh" \
              "$HERE/../../../core/hooks/ai-dlc-dispatch-guard.sh")"
if [ -z "$GUARD" ]; then
  bad "FIXTURE BROKEN: cannot locate ai-dlc-dispatch-guard.sh, so the role-citation ERE is unbound"
else
  echo "HERMETIC-CONSUMED $(cd "$(dirname "$GUARD")" && pwd)/$(basename "$GUARD")"
  ERE_ACK="$(ere_of "$HOOK")"; ERE_DG="$(ere_of "$GUARD")"
  sed 's#team-roles/\[a-z\]#team-roles/[A-Za-z]#' "$GUARD" > "$WORK/guard-widened.sh"
  ERE_SEEDED="$(ere_of "$WORK/guard-widened.sh")"
  if [ -z "$ERE_ACK" ] || [ -z "$ERE_DG" ] || [ -z "$ERE_SEEDED" ] || [ "$ERE_DG" = "$ERE_SEEDED" ]; then
    bad "FIXTURE BROKEN: the ERE extractor read '${ERE_ACK}' / '${ERE_DG}' and could not tell a seeded widening '${ERE_SEEDED}' apart"
  elif [ "$ERE_ACK" = "$ERE_DG" ]; then
    ok "EXPLORE: the team-roles ERE is byte-identical in the acknowledge hook and the dispatch guard ($ERE_ACK)"
  else
    bad "EXPLORE ERE DRIFT: the acknowledge hook carries '$ERE_ACK' and the dispatch guard '$ERE_DG'"
  fi
fi

# =============================================================================
# 9. AND CHECK 2a MUST NOT HAVE BEEN WHAT ANSWERED. If the seed tripped the
#    divergence guard's unadjudicable path, the arms above read the wrong check.
# =============================================================================
if grep -q 'ADVERSARIAL_STATE_UNADJUDICABLE' "$W/_bmad-output/pipeline-continuation-log.md" 2>/dev/null; then
  bad "FIXTURE BROKEN: the seed is unadjudicable to Check 2a, so these arms exercised the divergence guard"
else
  ok "the seed reaches Check 3: no UNADJUDICABLE line, so the pause carve-out is what answered"
fi

# --- the cli cells (cells.decl): the hook run as a PROGRAM once per distinct CLI outcome ---------------------------
# The hook exits 0 on every path, so its outcomes here are output classes: Check 3's Rule 29 pause deny on stdout for
# a routed pipeline lead's Write, and silence for the typed /ai-dlc-update session's same Write. One
# `FXCELL=<id> bash "$HOOK"` start per outcome, on the same payload as the in-process call and on its own copy of the
# pristine paused tree: stdout, stderr and exit compared byte for byte, and the continuation log each side leaves,
# its `## <UTC stamp>` heading normalised (the one wall-clock field). Each cell also asserts its own outcome.
EQ="$WORK/eq"; mkdir -p "$EQ" || { echo "FIXTURE BROKEN: mkdir $EQ" >&2; exit 2; }
eqv() { # <cell-id> <transcript> -> $EQ/<id>.{ip,cl}.{out,err,rc,log}; 0 when the two agree byte for byte
  local id="$1" s w
  jq -nc --arg tr "$2" '{session_id:"t",transcript_path:$tr,tool_name:"Write",tool_input:{file_path:"/w/_bmad-output/planning-artifacts/s7/x.md"}}' > "$EQ/$id.in"
  for s in ip cl; do
    w="$EQ/$id.$s.tree"; cp -R "$WORK/.pristine" "$w" || return 1
    if [ "$s" = ip ]; then HOME="$w/.home" CLAUDE_PROJECT_DIR="$w" ack_ip < "$EQ/$id.in" > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
    else HOME="$w/.home" CLAUDE_PROJECT_DIR="$w" FXCELL="$id" bash "$HOOK" < "$EQ/$id.in" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"; fi
    sed -E 's/^## [0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z /## <ts> /' "$w/_bmad-output/pipeline-continuation-log.md" > "$EQ/$id.$s.log" 2>/dev/null || : > "$EQ/$id.$s.log"
  done
  for s in out err rc log; do cmp -s "$EQ/$id.ip.$s" "$EQ/$id.cl.$s" || return 1; done
}
eq_twin() { local s o=""; for s in out err rc log; do o="$o $s=$(wc -c < "$EQ/$1.ip.$s" | tr -d ' ')/$(wc -c < "$EQ/$1.cl.$s" | tr -d ' ')B"; done; printf 'in-process/program%s' "$o"; }
if eqv cli-deny "$TR_PIPE_ROUTED" && [ "$(cat "$EQ/cli-deny.cl.rc")" = 0 ] && paused_deny "$(cat "$EQ/cli-deny.cl.out")" \
   && grep -q -- '-- ACK_DENIED$' "$EQ/cli-deny.cl.log"; then
  ok "cli-deny: the program pause-denies the pipeline lead's Write and logs ACK_DENIED exactly as the in-process call does"
else
  bad "cli-deny: the program and the in-process call differ, or the outcome is not the Rule 29 deny ($(eq_twin cli-deny))"
fi
if eqv cli-allow "$TR_TYPED" && [ "$(cat "$EQ/cli-allow.cl.rc")" = 0 ] && [ ! -s "$EQ/cli-allow.cl.out" ] \
   && ! grep -q 'ACK_DENIED' "$EQ/cli-allow.cl.log"; then
  ok "cli-allow: the program allows the updater session's Write in silence, as the in-process call does"
else
  bad "cli-allow: the program and the in-process call differ, or the updater's Write was not allowed in silence ($(eq_twin cli-allow))"
fi

echo
report_end updater-session-signals
