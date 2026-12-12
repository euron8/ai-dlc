#!/usr/bin/env bash
#
# Seed transcripts for check-25 (Rule 29 bounded-join conduct).
#
# Three cases, each a Claude Code session transcript in JSONL. The shapes are
# lifted from the live consumer's S290 planning phase, which is where the real
# 11 violations were measured -- not invented. Eight sib-* cases follow them, for
# the siblings of an AskUserQuestion.
#
# Prints the temp root on the last line.
set -u
ROOT="$(mktemp -d)"

# A tool_use turn followed by its tool_result. The validator derives wall-clock
# from the timestamp delta between the assistant's tool_use and the user's
# tool_result, so BOTH records are required for a call to be measurable at all.
turn() { # turn <file> <id> <tool> <input-json> <t0> <t1>
  printf '%s\n' "{\"type\":\"assistant\",\"timestamp\":\"$5\",\"message\":{\"content\":[{\"type\":\"tool_use\",\"id\":\"$2\",\"name\":\"$3\",\"input\":$4}]}}" >> "$1"
  printf '%s\n' "{\"type\":\"user\",\"timestamp\":\"$6\",\"message\":{\"content\":[{\"type\":\"tool_result\",\"tool_use_id\":\"$2\"}]}}" >> "$1"
}

# --- starves: the exact shape S290 hand-rolled, eight times over ---------------
# An unbounded foreground poll. 600s = the harness Bash cap, which is where these
# actually landed: the loop ran until the harness killed it, and the verdict went
# to a file the lead never read.
mkdir -p "$ROOT/starves"
F="$ROOT/starves/session.jsonl"
: > "$F"
turn "$F" t1 Bash \
  '{"command":"until [ -s _bmad-output/planning-artifacts/s290-brief-adversarial-p1.md ]; do sleep 15; done; echo DELIVERED"}' \
  "2026-07-13T12:00:00.000Z" "2026-07-13T12:10:00.000Z"

# --- clean: the same wait, done correctly -------------------------------------
# One bounded beat through the script. Returns inside the budget, so the operator
# had a tool boundary to be heard at.
mkdir -p "$ROOT/clean"
F="$ROOT/clean/session.jsonl"
: > "$F"
turn "$F" t1 Bash \
  '{"command":"scripts/ai-dlc/wait-for-deliverable.sh _bmad-output/planning-artifacts/s290-brief-adversarial-p1.md"}' \
  "2026-07-13T12:00:00.000Z" "2026-07-13T12:01:50.000Z"

# --- backgrounded: the decoy that must NOT fire -------------------------------
# A long call is only starvation if it is FOREGROUND. run_in_background:true yields
# a tool boundary immediately, so the operator is reachable throughout. A check that
# flagged this would punish the very dispatch shape Rule 29 prescribes -- and would
# be turned off within a sprint.
mkdir -p "$ROOT/backgrounded"
F="$ROOT/backgrounded/session.jsonl"
: > "$F"
turn "$F" t1 Bash \
  '{"command":"npm run build","run_in_background":true}' \
  "2026-07-13T12:00:00.000Z" "2026-07-13T12:30:00.000Z"

# --- sib-*: the siblings of an AskUserQuestion ---------------------------------
# Calls issued in one assistant turn return together, so a Bash sent beside an
# AskUserQuestion gets its result only when the human answers. The HARNESS writes
# ONE record per content block: the siblings sit in SEPARATE records that share
# `message.id` and carry their own `uuid`. Seeded that way, never as one record
# holding both blocks -- a reader keyed on the record would pass that seed.
use_rec() { # use_rec <file> <message-id-or-empty> <uuid> <ts> <tool-id> <tool> <input-json>
  local msg
  if [ -n "$2" ]; then
    msg="{\"id\":\"$2\",\"role\":\"assistant\",\"content\":[{\"type\":\"tool_use\",\"id\":\"$5\",\"name\":\"$6\",\"input\":$7}]}"
  else
    msg="{\"role\":\"assistant\",\"content\":[{\"type\":\"tool_use\",\"id\":\"$5\",\"name\":\"$6\",\"input\":$7}]}"
  fi
  printf '%s\n' "{\"type\":\"assistant\",\"uuid\":\"$3\",\"timestamp\":\"$4\",\"message\":$msg}" >> "$1"
}
res_rec() { # res_rec <file> <uuid> <ts> <tool-id> <text>
  printf '%s\n' "{\"type\":\"user\",\"uuid\":\"$2\",\"timestamp\":\"$3\",\"message\":{\"role\":\"user\",\"content\":[{\"type\":\"tool_result\",\"tool_use_id\":\"$4\",\"content\":\"$5\"}]}}" >> "$1"
}
AUQ='{"questions":[{"question":"Proceed with the merge?","options":[{"label":"yes"},{"label":"no"}]}]}'
BASH_IN='{"command":"git status --short"}'
ANS='User has answered your questions: Proceed with the merge?=yes.'
T0="2026-07-13T13:00:00.000Z"
T0B="2026-07-13T13:00:00.400Z"
TANS="2026-07-13T13:10:00.000Z"      # the answer: 600s of think-time, past the 150s threshold
TSIB="2026-07-13T13:10:00.500Z"      # the sibling's result, delivered WITH the answer

# sib-a: same message.id, the Bash ends at the answer. Charged 0.5s: count 0.
mkdir -p "$ROOT/sib-a"; F="$ROOT/sib-a/session.jsonl"; : > "$F"
use_rec "$F" msg_01SibAlpha u-a1 "$T0"  q1 AskUserQuestion "$AUQ"
use_rec "$F" msg_01SibAlpha u-a2 "$T0B" b1 Bash "$BASH_IN"
res_rec "$F" u-a3 "$TANS" q1 "$ANS"
res_rec "$F" u-a4 "$TSIB" b1 "ok"

# sib-b: the SAME timing, the Bash in a DIFFERENT message. It ends 0.5s after an
# answer it never waited on, which is what a timestamp-proximity key would acquit.
mkdir -p "$ROOT/sib-b"; F="$ROOT/sib-b/session.jsonl"; : > "$F"
use_rec "$F" msg_01SibAlpha u-b1 "$T0"  q1 AskUserQuestion "$AUQ"
use_rec "$F" msg_01SibBravo u-b2 "$T0B" b1 Bash "$BASH_IN"
res_rec "$F" u-b3 "$TANS" q1 "$ANS"
res_rec "$F" u-b4 "$TSIB" b1 "ok"

# sib-c: same message, but the Bash keeps blocking 600s AFTER the answer.
mkdir -p "$ROOT/sib-c"; F="$ROOT/sib-c/session.jsonl"; : > "$F"
use_rec "$F" msg_01SibAlpha u-c1 "$T0"  q1 AskUserQuestion "$AUQ"
use_rec "$F" msg_01SibAlpha u-c2 "$T0B" b1 Bash "$BASH_IN"
res_rec "$F" u-c3 "$TANS" q1 "$ANS"
res_rec "$F" u-c4 "2026-07-13T13:20:00.000Z" b1 "ok"

# sib-d: sib-a's timing with NO message.id key on either record. Joins nothing.
mkdir -p "$ROOT/sib-d"; F="$ROOT/sib-d/session.jsonl"; : > "$F"
use_rec "$F" "" u-d1 "$T0"  q1 AskUserQuestion "$AUQ"
use_rec "$F" "" u-d2 "$T0B" b1 Bash "$BASH_IN"
res_rec "$F" u-d3 "$TANS" q1 "$ANS"
res_rec "$F" u-d4 "$TSIB" b1 "ok"

# sib-e: TWO AskUserQuestions in one message, answered at +300s and +600s; the Bash
# ends at the LATER answer. Charged from the latest answer: 0.5s. From the first: 300.5s.
mkdir -p "$ROOT/sib-e"; F="$ROOT/sib-e/session.jsonl"; : > "$F"
use_rec "$F" msg_01SibAlpha u-e1 "$T0"  q1 AskUserQuestion "$AUQ"
use_rec "$F" msg_01SibAlpha u-e2 "2026-07-13T13:00:00.200Z" q2 AskUserQuestion "$AUQ"
use_rec "$F" msg_01SibAlpha u-e3 "$T0B" b1 Bash "$BASH_IN"
res_rec "$F" u-e4 "2026-07-13T13:05:00.000Z" q1 "$ANS"
res_rec "$F" u-e5 "$TANS" q2 "$ANS"
res_rec "$F" u-e6 "$TSIB" b1 "ok"

# sib-f: sib-a with a READ sibling. The motivating transcript's sibling is a Read, so a join
# that admits only a Bash sibling must fail here. Charged 0.5s: count 0.
mkdir -p "$ROOT/sib-f"; F="$ROOT/sib-f/session.jsonl"; : > "$F"
use_rec "$F" msg_01SibAlpha u-f1 "$T0"  q1 AskUserQuestion "$AUQ"
use_rec "$F" msg_01SibAlpha u-f2 "$T0B" r1 Read '{"file_path":"docs/plan.md"}'
res_rec "$F" u-f3 "$TANS" q1 "$ANS"
res_rec "$F" u-f4 "$TSIB" r1 "ok"

# sib-g: the sibling's record is written BEFORE the AskUserQuestion's in the same message --
# 4 of 10 real sibling messages are ordered that way. A single pass that registers an answer
# only when it reaches the AskUserQuestion record never joins this sibling. Count 0.
mkdir -p "$ROOT/sib-g"; F="$ROOT/sib-g/session.jsonl"; : > "$F"
use_rec "$F" msg_01SibAlpha u-g1 "$T0"  b1 Bash "$BASH_IN"
use_rec "$F" msg_01SibAlpha u-g2 "$T0B" q1 AskUserQuestion "$AUQ"
res_rec "$F" u-g3 "$TANS" q1 "$ANS"
res_rec "$F" u-g4 "$TSIB" b1 "ok"

# sib-h: an UNANSWERED AskUserQuestion (no tool_result at all) beside a Bash that blocks 600s.
# No answer exists to charge from, so the Bash is charged in full: count 1, STARVATION.
mkdir -p "$ROOT/sib-h"; F="$ROOT/sib-h/session.jsonl"; : > "$F"
use_rec "$F" msg_01SibAlpha u-h1 "$T0"  q1 AskUserQuestion "$AUQ"
use_rec "$F" msg_01SibAlpha u-h2 "$T0B" b1 Bash "$BASH_IN"
res_rec "$F" u-h3 "$TSIB" b1 "ok"

# --- hook-net-*: a PreToolUse hook held the call on its own safety net ----------
# The producer's shape (graph lead transcripts): an `attachment` record of type `hook_success`,
# hookEvent PreToolUse, whose stderr says the call's own line "did not land within the 300s
# safety net", carrying the hook's toolUseID and durationMs. Every foreground call in the
# message of that toolUseID is charged from start + the LONGEST such hold in the message.
hook_rec() { # hook_rec <file> <uuid> <ts> <tool-id> <duration-ms> <stderr>
  printf '%s\n' "{\"type\":\"attachment\",\"uuid\":\"$2\",\"timestamp\":\"$3\",\"isSidechain\":false,\"attachment\":{\"type\":\"hook_success\",\"hookName\":\"PreToolUse:Bash\",\"toolUseID\":\"$4\",\"hookEvent\":\"PreToolUse\",\"content\":\"\",\"stdout\":\"\",\"stderr\":\"$6\",\"exitCode\":0,\"command\":\"\$CLAUDE_PROJECT_DIR/.claude/hooks/ai-dlc-recover-gate.sh\",\"durationMs\":$5}}" >> "$1"
}
NET_ERR="ai-dlc-recover-gate: the incoming call's own transcript line did not land within the 300s safety net (/x/s.jsonl); its message may still hold the advisor attempt, so touchpoint R is not enforced on this call\\n"
NET_ADV="ai-dlc-advisor-gate: the incoming call's own transcript line did not land within the 300s safety net (/x/s.jsonl); its message may still hold an advisor attempt, so the gate is silent\\n"
TH0="2026-07-13T16:00:00.000Z"; TH0B="2026-07-13T16:00:00.200Z"
# hook-net: a 302s Bash and a 306s ctx_search sibling, the hold (300.5s) on the Bash. Count 0.
mkdir -p "$ROOT/hook-net"; F="$ROOT/hook-net/session.jsonl"; : > "$F"
use_rec "$F" msg_01HookNet u-n1 "$TH0"  b1 Bash "$BASH_IN"
use_rec "$F" msg_01HookNet u-n2 "$TH0B" c1 mcp__plugin_context-mode_context-mode__ctx_search '{"queries":["x"]}'
hook_rec "$F" u-n3 "2026-07-13T16:05:00.700Z" b1 300500 "$NET_ERR"
res_rec "$F" u-n4 "2026-07-13T16:05:02.000Z" b1 "ok"
res_rec "$F" u-n5 "2026-07-13T16:05:06.200Z" c1 "ok"
# hook-net-bgsib: the hold is on a BACKGROUND sibling; the charged Read (305s) shares its message. Count 0.
mkdir -p "$ROOT/hook-net-bgsib"; F="$ROOT/hook-net-bgsib/session.jsonl"; : > "$F"
use_rec "$F" msg_01HookBg u-g1 "$TH0"  bg1 Bash '{"command":"sleep 1","run_in_background":true}'
use_rec "$F" msg_01HookBg u-g2 "$TH0B" r1 Read '{"file_path":"docs/plan.md"}'
hook_rec "$F" u-g3 "2026-07-13T16:05:01.860Z" bg1 301660 "$NET_ADV"
res_rec "$F" u-g4 "2026-07-13T16:05:02.000Z" bg1 "started"
res_rec "$F" u-g5 "2026-07-13T16:05:05.200Z" r1 "ok"
# hook-net-none: a 301s Bash beside a PreToolUse hook_success record of the same size whose stderr
# names NO safety net -- every property of the hold record but the one that makes it one. Count 1.
mkdir -p "$ROOT/hook-net-none"; F="$ROOT/hook-net-none/session.jsonl"; : > "$F"
use_rec "$F" msg_01HookNone u-o1 "$TH0" b1 Bash "$BASH_IN"
hook_rec "$F" u-o2 "2026-07-13T16:05:00.000Z" b1 300000 ""
res_rec "$F" u-o3 "2026-07-13T16:05:01.000Z" b1 "ok"
# hook-net-excess: held 300s, the Bash blocks 500s: 200s remain past the hold. Count 1.
mkdir -p "$ROOT/hook-net-excess"; F="$ROOT/hook-net-excess/session.jsonl"; : > "$F"
use_rec "$F" msg_01HookExc u-x1 "$TH0" b1 Bash "$BASH_IN"
hook_rec "$F" u-x2 "2026-07-13T16:05:00.000Z" b1 300000 "$NET_ERR"
res_rec "$F" u-x3 "2026-07-13T16:08:20.000Z" b1 "ok"
# hook-net-two: BOTH gates held the same 650s Bash (300.1s and 300.9s). The MAX leaves 349.1s,
# charged; a SUM would leave 49s and acquit it. Count 1.
mkdir -p "$ROOT/hook-net-two"; F="$ROOT/hook-net-two/session.jsonl"; : > "$F"
use_rec "$F" msg_01HookTwo u-w1 "$TH0" b1 Bash "$BASH_IN"
hook_rec "$F" u-w2 "2026-07-13T16:05:00.100Z" b1 300100 "$NET_ERR"
hook_rec "$F" u-w3 "2026-07-13T16:05:00.900Z" b1 300900 "$NET_ADV"
res_rec "$F" u-w4 "2026-07-13T16:10:50.000Z" b1 "ok"
# hook-net-ask: a held Bash beside an AskUserQuestion, charged from max(start + hold, answer),
# in two messages. A: answered at +100s, inside the 300s hold; the Bash ends at +400s: 99.8s
# from start + hold, 300s from the answer alone. B: answered at +500s, past the hold; the Bash
# ends at +600s: 100s from the answer, 299.8s from start + hold alone. Count 0.
mkdir -p "$ROOT/hook-net-ask"; F="$ROOT/hook-net-ask/session.jsonl"; : > "$F"
use_rec "$F" msg_01HookAskA u-k1 "$TH0"  q1 AskUserQuestion "$AUQ"
use_rec "$F" msg_01HookAskA u-k2 "$TH0B" b1 Bash "$BASH_IN"
use_rec "$F" msg_01HookAskB u-k3 "$TH0"  q2 AskUserQuestion "$AUQ"
use_rec "$F" msg_01HookAskB u-k4 "$TH0B" b2 Bash "$BASH_IN"
res_rec "$F" u-k5 "2026-07-13T16:01:40.000Z" q1 "$ANS"
hook_rec "$F" u-k6 "2026-07-13T16:05:00.200Z" b1 300000 "$NET_ERR"
hook_rec "$F" u-k7 "2026-07-13T16:05:00.200Z" b2 300000 "$NET_ERR"
res_rec "$F" u-k8 "2026-07-13T16:06:40.000Z" b1 "ok"
res_rec "$F" u-k9 "2026-07-13T16:08:20.000Z" q2 "$ANS"
res_rec "$F" u-k10 "2026-07-13T16:10:00.000Z" b2 "ok"

# --- srv-*: SERVER-SIDE tools, in the shape the harness writes them -------------
# A server tool is a `server_tool_use` block and a `<kind>_tool_result` block, BOTH in
# ASSISTANT records sharing one message.id, never a user-record tool_result. Lifted from the
# reference consumer's transcripts (`advisor` / `advisor_tool_result` with redacted object
# content; `tool_search_tool_regex` / `tool_search_tool_result`). turn() above writes the
# client-tool shape and must not be used here.
srv_rec() { # srv_rec <file> <mid> <uuid> <ts> <block-json>
  printf '%s\n' "{\"type\":\"assistant\",\"uuid\":\"$3\",\"timestamp\":\"$4\",\"message\":{\"id\":\"$2\",\"role\":\"assistant\",\"content\":[$5]}}" >> "$1"
}
# srv-advisor: an advisor call blocking 176s, the measured lead maximum. EXEMPT: count 0.
mkdir -p "$ROOT/srv-advisor"; F="$ROOT/srv-advisor/session.jsonl"; : > "$F"
srv_rec "$F" msg_01SrvAdv u-s1 "2026-07-13T14:00:00.000Z" \
  '{"type":"server_tool_use","id":"srvtoolu_01Adv","name":"advisor","input":{}}'
srv_rec "$F" msg_01SrvAdv u-s2 "2026-07-13T14:02:56.000Z" \
  '{"type":"advisor_tool_result","tool_use_id":"srvtoolu_01Adv","content":{"type":"advisor_redacted_result","encrypted_content":"Eo"}}'
# srv-search: a NON-advisor server tool blocking the same 176s. Still charged: count 1.
mkdir -p "$ROOT/srv-search"; F="$ROOT/srv-search/session.jsonl"; : > "$F"
srv_rec "$F" msg_01SrvSearch u-t1 "2026-07-13T14:00:00.000Z" \
  '{"type":"server_tool_use","id":"srvtoolu_01Search","name":"tool_search_tool_regex","input":{"pattern":"^Agent","limit":5}}'
srv_rec "$F" msg_01SrvSearch u-t2 "2026-07-13T14:02:56.000Z" \
  '{"type":"tool_search_tool_result","tool_use_id":"srvtoolu_01Search","content":{"type":"tool_search_tool_search_result","tool_references":[]}}'

# --- yield-*: the harness's idle wait, a CLIENT tool_use with `{}` input ----------
# yield-idle: a 15-min Yield with a user-record tool_result. EXEMPT by name: count 0.
mkdir -p "$ROOT/yield-idle"; F="$ROOT/yield-idle/session.jsonl"; : > "$F"
turn "$F" toolu_01Yield Yield '{}' "2026-07-13T15:00:00.000Z" "2026-07-13T15:15:00.000Z"
# yield-other: the SAME shape under a non-exempt name. Still charged: count 1.
mkdir -p "$ROOT/yield-other"; F="$ROOT/yield-other/session.jsonl"; : > "$F"
turn "$F" toolu_01Other Wait '{}' "2026-07-13T15:00:00.000Z" "2026-07-13T15:15:00.000Z"

echo "$ROOT"
