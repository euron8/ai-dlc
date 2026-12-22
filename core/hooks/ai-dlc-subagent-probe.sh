#!/usr/bin/env bash
#
# AI/DLC Subagent Context Probe  (SubagentStop)
#
# PURE INSTRUMENTATION. Records nothing but facts, blocks nothing, and is the
# only thing in the pipeline that can see inside a teammate.
#
# WHY THIS EXISTS
# The lead is heavily netted around compaction: a snapshot, a precompact sidecar,
# a recovery protocol, a context sensor that warns at yellow/red before the
# threshold. A TEAMMATE has none of it. It runs in its own context window, and
# `ai-dlc-context-sensor.sh` deliberately exits on `agent_id` ("a subagent's usage
# describes its own window, not the lead's"), so nothing warns it and nothing
# recovers it. If a teammate compacts, it silently loses the middle of its own
# task -- the gate-adjudicator loses its worklist, the adversary loses half the
# artifacts it was comparing -- and returns a confident, quietly degraded verdict.
#
# That risk has been argued but never measured, and it is the open question under
# `autoCompactWindow`. Raising the ceiling (400000, say) buys teammates headroom
# before an unprotected compaction — but it costs ~19% on a bill whose cache-read
# term scales linearly with resident context (v0.70.0 Sonnet-lead A/B, §6).
# Paying a certain 19% for an unquantified benefit is a guess. THIS HOOK TURNS IT
# INTO A MEASUREMENT: how close do teammates actually get to the threshold, and
# do any of them compact?
#
# It also settles a question no artifact could answer. The premise this comment
# used to carry -- "teammates leave no transcript in ~/.claude/projects, so their
# context was unobservable from disk, and SubagentStop hands us `transcript_path`
# at the one moment the teammate's own transcript is complete" -- was FALSE IN BOTH
# HALVES, and it contradicted itself across those two sentences: a teammate that
# leaves no transcript cannot also be the subject of the path handed to us.
#
# Teammates DO leave a transcript, one level below the session file:
#   <project-slug>/<session-uuid>/subagents/agent-<agent_id>.jsonl
# And `transcript_path` at SubagentStop points at the LEAD's session file, not at
# that one. Believing otherwise is what made every field below the lead's for the
# entire life of this hook. Sampled 400 subagent files: 400 carry
# `"isSidechain":true` and none carries `false`; the 233 session files at the top
# level are the exact complement, 233 false and 0 true.
#
# EMITS  ${AI_DLC_STATE_DIR:-_bmad-output}/subagent-context.jsonl
#   {v, ts, sprint, agent_id, model, role, turns, peak_tokens, compactions, duration_s,
#    effort, definition, tool_use_id, transcript_version}
# One line per teammate completion. Append-only. Read it with:
#   jq -s 'max_by(.peak_tokens)'            <- the closest any teammate came
#   jq -s 'map(select(.compactions>0))'     <- teammates that actually compacted
#   jq -s 'map(select(.duration_s>900))'    <- the long tail
#   jq -s 'map(select(.duration_s>900 and (.turns/(.duration_s/60))<1))'
#                                           <- long AND barely turning: stalled, not working
# ALSO   ${AI_DLC_STATE_DIR:-_bmad-output}/.subagent-final/<agent_id>.txt  (transient)
#   the teammate's `last_assistant_message`, capped -- see THE FINAL MESSAGE below.
# `role` is null when the transcript's opening records do not carry it, and
# `duration_s` is null when no dispatch row matched; a null is "not observed",
# never "zero".
#
# NO SHARE-OF-RUNS FIGURE IS QUOTED HERE, AND THAT IS DELIBERATE. This comment
# used to say the >900s bucket was "10% of runs, ~47% of agent-hours". The
# reference consumer's file said 94.3% of runs and 99.9% of agent-seconds, and
# had said so for every day it holds -- the earliest day in the corpus already
# read 100%. The figure was not stale, it was unreproducible from any point in
# the record, and it read as confirmation for a month while the field beneath it
# emitted session age. A distribution quoted in a comment is a claim about data
# that moves; derive it when you need it and do not carry one here.
#
# READ peak_tokens AGAINST THE THRESHOLD, NOT THE WINDOW: compaction fires at
# `effectiveWindow - 13000` (287000 at the default 300000 setting). A teammate at
# 250K is already inside the blast radius; one at 100K is not, and no ceiling
# change would help it.
#
# NEVER BLOCKS. SubagentStop can block a subagent from stopping; this hook must
# never do that. Every path is `exit 0` with no stdout.
#
# INSTALL: wired by templates/settings.json.template (SubagentStop); upserted by
#   reconcile/settings-merge.sh on pull.

sap_main() {
set -u

command -v jq >/dev/null 2>&1 || exit 0

INPUT="$(cat 2>/dev/null || true)"
[ -n "$INPUT" ] || exit 0

PROJECT_DIR="${CLAUDE_PROJECT_DIR:-.}"
STATE_DIR="${PROJECT_DIR}/${AI_DLC_STATE_DIR:-_bmad-output}"
SNAPSHOT_FILE="${STATE_DIR}/pipeline-snapshot.md"
OUT="${STATE_DIR}/subagent-context.jsonl"

# --- THE FINAL MESSAGE: a per-agent SIBLING file, never a field of the row below ---------
# SubagentStop carries `last_assistant_message`, the teammate's final reply, which is the one
# copy of its return that survives on disk once the notification has been read. It is NOT
# added to the subagent-context.jsonl row: that file is committed and read whole, often, and a
# long field torn across a line breaks every jsonl reader that splits on newlines. One file per
# agent_id instead, under a TRANSIENT directory (pipeline-state-paths.json renders it into the
# consumer .gitignore), so a final message is never committed.
#
# WRITTEN HERE, BEFORE EVERY EARLY EXIT BELOW, because the row needs a readable teammate
# transcript, the usage library and a non-zero peak, and the message needs none of them. The
# one gate it keeps is an EXISTING state directory (`-d $STATE_DIR`, not the snapshot file): it
# never creates the pipeline root, so a project with no AI/DLC tree is left untouched.
#
# WRITE-THEN-RENAME. The temp file sits in the same directory, so the `mv` is a rename and a
# reader sees either the previous file or the whole new one, never a partial write.
#
# CAPPED at 65536 bytes per agent (override: AI_DLC_PROBE_FINAL_CAP_BYTES). The cap bounds disk
# use per agent; a final message is a summary, and one past 64 KiB is a payload a reader would
# not want resident anyway. Over the cap the body is cut at a CODEPOINT boundary (jq slices
# strings by codepoint, so no UTF-8 sequence is split) and a fixed marker line is appended:
#   <cut body> LF "[ai-dlc-subagent-probe: final message truncated at the byte cap]" LF
# The marker is one literal whatever the cap is, so a reader tests one byte sequence.
#
# FAIL-OPEN, AND IT CANNOT MOVE THE HOOK: a subshell with stdout and stderr discarded and its
# status forced by `|| true`. It reads `$INPUT`, never stdin, and assigns nothing the parent
# reads. Only a SubagentStop payload with a non-empty string message writes; anything else
# leaves no file, and an agent_id that is not a safe filename leaves none either.
(
  _fm_cap="${AI_DLC_PROBE_FINAL_CAP_BYTES:-65536}"
  case "$_fm_cap" in ''|*[!0-9]*) _fm_cap=65536 ;; esac
  # Leading zeros are stripped: `--argjson` rejects `007` as invalid JSON and nothing would be
  # written. An empty or zero result is the default, since a zero cap could never hold a message.
  _fm_cap="${_fm_cap#"${_fm_cap%%[!0]*}"}"
  case "$_fm_cap" in ''|0) _fm_cap=65536 ;; esac
  [ -d "$STATE_DIR" ] || exit 0
  _fm_id="$(printf '%s' "$INPUT" | jq -r 'select(.hook_event_name == "SubagentStop") | .agent_id // empty | strings')"
  case "$_fm_id" in ''|.*|*[!A-Za-z0-9_.-]*) exit 0 ;; esac
  _fm_dir="${STATE_DIR}/.subagent-final"
  mkdir -p "$_fm_dir" || exit 0
  _fm_tmp="$(mktemp "${_fm_dir}/.tmp.XXXXXX")" || exit 0
  if printf '%s' "$INPUT" | jq -j --argjson cap "$_fm_cap" '
       select(.hook_event_name == "SubagentStop")
       | (.last_assistant_message | strings | select(length > 0)) as $m
       | if ($m | utf8bytelength) <= $cap then $m
         else
           # Largest codepoint prefix within the cap: lo always fits, hi never does.
           ({lo: 0, hi: ($m | length)}
            | until(.hi - .lo <= 1;
                (((.lo + .hi) / 2) | floor) as $k
                | if ($m[:$k] | utf8bytelength) <= $cap then .lo = $k else .hi = $k end)
            | .lo) as $n
           | $m[:$n] + "\n[ai-dlc-subagent-probe: final message truncated at the byte cap]\n"
         end
     ' > "$_fm_tmp" && [ -s "$_fm_tmp" ]; then
    mv -f "$_fm_tmp" "${_fm_dir}/${_fm_id}.txt" || rm -f "$_fm_tmp"
  else
    rm -f "$_fm_tmp"
  fi
) >/dev/null 2>&1 || true

# Not an AI/DLC pipeline -> stay out of it entirely (same gate as every other hook).
[ -f "$SNAPSHOT_FILE" ] || exit 0

TRANSCRIPT="$(printf '%s' "$INPUT" | jq -r '.transcript_path // empty' 2>/dev/null || true)"
[ -n "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ] || exit 0

AGENT_ID="$(printf '%s' "$INPUT" | jq -r '.agent_id // empty' 2>/dev/null || true)"
[ -n "$AGENT_ID" ] || AGENT_ID="unknown"

# `.transcript_path` AT SubagentStop IS THE LEAD'S TRANSCRIPT, NOT THE TEAMMATE'S,
# AND EVERY FIELD BELOW IS DERIVED FROM IT. This hook read the wrong file from the
# day the fields shipped, so `peak_tokens`, `turns`, `compactions`, `model`,
# `end_ts`, `duration_s` and the `role` fallback were all the LEAD's.
#
# Measured against teammates' own transcripts on the reference consumer, eight
# rows, every field wrong: peak over-reported 25-160% (381571 recorded against a
# true 147024), `compactions` reporting 1 where the truth is 0, `model` wrong on
# seven of eight -- every one an opus teammate recorded as sonnet -- and duration
# inflated 16-40x. Two party seats dispatched in the same wave share a peak of
# 386006 TO THE BYTE, which is the lead's. Corpus-wide the probe's `model` agrees
# with the teammate's true arm on 41.2% of rows, against 89.7% for the dispatch
# guard's `model_bound` -- below chance on a two-class problem where opus is the
# majority.
#
# The damage is not academic. The hook exists to answer "how close do teammates
# get to the threshold, and do any of them compact" -- and it never measured that
# once: its recorded peak maximum EXCEEDS the very threshold it is read against,
# because that is the lead crossing its own ceiling.
#
# DO NOT PUT THE TEAMMATE DISTRIBUTION IN THIS COMMENT. An earlier revision of this
# paragraph asserted that "true teammate peaks sit well below it and true
# `compactions` is zero", generalised from the eight-row sample above. Scanned over
# the reference consumer's whole teammate corpus with the predicates below, 1086
# files: 32 exceed the 287000 threshold and 16 actually compacted, max peak 372633 --
# ABOVE it. Control in the same scan: one teammate reads peak 0, so the scan can
# return a zero, and an independent raw grep finds the boundary token in 18 files.
# Both halves of that sentence were false, in a comment telling the reader the
# `autoCompactWindow` question was settled at zero. It is not settled by a comment.
# Derive it by running that scan, which is why these numbers sit in a warning about
# a retracted claim and not in a claim of their own.
#
# The teammate's own transcript does exist, one level down, named by `agent_id`:
#   <project-slug>/<session-uuid>/subagents/agent-<agent_id>.jsonl
# Sampled 400 of them: 400 carry `"isSidechain":true` and NONE carries `false`,
# the exact complement of the session files at the top level, which are 233 false
# and 0 true.
#
# ABSENT MEANS NO ROW, NEVER THE LEAD'S NUMBERS. At SubagentStop the teammate has
# just finished, so its transcript is present; a retrospective scan resolves fewer
# because these files are reaped. Writing the lead's reading into this file is the
# defect being fixed, and a row of nothing is already recorded elsewhere -- the
# spawn ledger is the dispatch record, this file is the telemetry record.
#
# THE POPULATION, AND WHY IT WIDENED AGAIN AT `v:3`.
#
# Two `agent_id` shapes reach this hook: a NAMED dispatch (`adev-s303-4-<hex>`), which
# the dispatch guard also recorded in the spawn ledger, and a BARE one (`a` + 16 hex)
# from an unnamed spawn. At `v:2` this file recorded NAMED TEAMMATES ONLY, on a
# measurement taken on the reference consumer with reaping controlled for: named resolve
# 557 of 557, bare 40 of 646, and bare rows joined the spawn ledger 0 of 717 against 557
# of 562 for named. That was correct about the world it was measured in, and the
# `definition_bound` release INVERTS it.
#
# A ROLE-BOUND DISPATCH IS NOW A BARE-ID SPAWN BY CONSTRUCTION. The guard deletes `name`
# so the harness selects `.claude/agents/<role>.md` — a NAME routes the spawn to the
# in-process teammate runner, which spreads the definition's model and NOT its effort.
# So the very dispatches Check 22 exists to verify land in exactly the class `v:2`
# dropped, and a release that shipped both halves unchanged would have deleted the key
# its own verification joins on. Both the filter and the join move together or neither
# does.
#
# `v:3`: NO ROW IS DROPPED ON ID SHAPE, AND NONE EVER WAS. The `v:2` paragraph above reads as
# a filter and no line here performed one -- what narrowed the useful population at `v:2` was
# the LEDGER JOIN, which a bare id could never satisfy. From `v:3` every spawn with a readable
# transcript writes a row, and two fields say what kind it was: `definition` is what the meta
# declared (`customAgentType` on a named teammate, `agentType` otherwise -- a role name for a
# role-bound dispatch, `general-purpose`/`Explore`/`fork` for an ad-hoc one), and
# `tool_use_id` is the exact join to the guard's ledger row. Check 22 scores only rows that
# join a `definition_bound` ledger row, so an ad-hoc row is telemetry and never a verdict.
# Censused over the harness's own `agent-*.meta.json` corpus: `toolUseId` is absent from
# every named in-process teammate and present on unnamed spawns with a handful of ad-hoc
# `general-purpose` exceptions carrying neither; the census with its exceptions is in the
# 0.557.0 CHANGELOG entry, which dates it.
#
# A reader comparing row counts across either stamp sees a step, and THIS is it, not a
# regression: down at `v:2`, back up at `v:3` over a different subset.
LEAD_TRANSCRIPT="$TRANSCRIPT"
TRANSCRIPT="${LEAD_TRANSCRIPT%.jsonl}/subagents/agent-${AGENT_ID}.jsonl"
[ -r "$TRANSCRIPT" ] || exit 0

# --- THE META SIDECAR: the definition, and the join key ------------------------
# `agent-<id>.meta.json` sits beside the transcript, 1:1 with it, and is written by the
# harness rather than by anything here — which is what makes it evidence. Three reads:
#
#   DEFINITION. `customAgentType` on a NAMED teammate row, `agentType` on an UNNAMED one.
#   Read definition-first (`customAgentType // agentType`) because on a named row
#   `agentType` carries the generic harness type and `customAgentType` carries the
#   definition; taking `agentType` alone would record `general-purpose` for a spawn that
#   ran on a role definition. On an unnamed row `customAgentType` is absent and
#   `agentType` IS the definition, so one expression covers both.
#
#   toolUseId. THE JOIN KEY, and it is the only one that is not ORDERED. The ledger is
#   written at PreToolUse in DISPATCH order; this hook fires at SubagentStop in
#   COMPLETION order. Two same-role spawns that finish out of order defeat any join keyed
#   on (role, most-recent-unmatched-row) — and because they share a configured effort,
#   Check 22's arm PASSES on the mis-pairing and reports an agreement it never
#   established. Measured on CC 2.1.269 with two same-definition spawns driven both ways
#   round: joining on this id paired 4 of 4 correctly, verified by CONTENT; the
#   order-keyed join paired 2 of 4, right on one ordering and wrong on the other.
#
#   It is ABSENT on named in-process teammates, which carry `teamName` instead, and PRESENT
#   on unnamed spawns -- measured across the whole meta corpus, with a handful of ad-hoc
#   `general-purpose` spawns carrying neither key (recorded in the 0.557.0 CHANGELOG). A role-bound dispatch is unnamed from this release — the guard deletes `name`
#   — so the key resolves exactly where the verification needs it, and its absence marks the
#   class that has no definition to verify.
META="${LEAD_TRANSCRIPT%.jsonl}/subagents/agent-${AGENT_ID}.meta.json"
DEFINITION=""; TOOL_USE_ID=""
if [ -r "$META" ]; then
  DEFINITION="$(jq -r '.customAgentType // .agentType // empty' "$META" 2>/dev/null || true)"
  TOOL_USE_ID="$(jq -r '.toolUseId // empty' "$META" 2>/dev/null || true)"
fi

# Bounded reverse tail-read, same discipline as ai-dlc-context-sensor.sh: a
# teammate transcript can be megabytes and a single tool_result line can be huge,
# so escalate the window rather than handing jq the whole file. Unlike the sensor we
# want the PEAK across the whole run, not the latest reading — a teammate that
# compacted and came back down still spent time at the ceiling, and that peak is
# the number the ceiling decision needs.
#
# EACH TURN'S FIGURE COMES FROM THE SHARED `ctx_tokens` DEF, NOT FROM THE TOP-LEVEL USAGE. An
# advisor turn's top level SUMS its API iterations -- two `message` reads plus the advisor's own
# -- so it reads roughly double the real context, and a MAX over turns takes exactly that turn.
# Measured over real subagent transcripts: 692 of the 699 in this repo that carried an advisor
# turn recorded an inflated peak, 1244 of 1254 on the graph consumer, the worst 873695 against a
# true 441012 -- a teammate reported past its own window. ai-dlc-context-sensor.sh had already
# been fixed for the same shape; this hook kept its own copy of the old sum, which is the drift
# the sibling library ai-dlc-usage-tokens.sh now removes. Both hooks prepend that one def.
#
# NO INLINE FALLBACK: a missing library exits 0 with no row, the way an unreadable transcript
# does above. A row computed by a second copy of the rule is the defect, and I13 fails the
# build on a sourced sibling that names no file. Set EMPTY first because this hook runs `set -u`.
CTX_TOKENS_DEF=""
_AI_DLC_USAGE_LIB="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-usage-tokens.sh"
[ -r "$_AI_DLC_USAGE_LIB" ] && . "$_AI_DLC_USAGE_LIB"
[ -n "$CTX_TOKENS_DEF" ] || exit 0
# `api-request-blob` LINES ARE DROPPED BEFORE THE TAIL. Each is a large copy of earlier messages that
# no reading below selects, so left in they fill the byte window and push real records out of it;
# dropped after the tail, the lost records stay lost. grep streams the whole file, and the window
# still bounds what jq reads, so a run whose real records exceed it is still undercounted. `-a`: one
# NUL byte otherwise makes grep print a "binary file" notice in place of every record.
PEAK=0; TURNS=0; COMPACTIONS=0; MODEL=""; END_TS=""; EFFORT=""; TVERSION=""
for N in ${AI_DLC_PROBE_TAIL_BYTES:-1048576} 4194304 16777216; do
  READ="$(grep -av '^{"type":"api-request-blob"' "$TRANSCRIPT" 2>/dev/null | tail -c "$N" | jq -Rsc "${CTX_TOKENS_DEF}"'
      (split("\n") | map(fromjson?)) as $a
      | {
          peak: ([ $a[]
                   | select(.type == "assistant" and .message.usage != null)
                   | .message.usage | ctx_tokens
                 ] | max // 0),
          turns: ([ $a[] | select(.type == "assistant") ] | length),
          compactions: ([ $a[]
                          | select(.type == "system" and .subtype == "compact_boundary")
                        ] | length),
          model: ([ $a[] | select(.type == "assistant") | .message.model // empty ] | last // ""),
          # NO APOSTROPHE MAY APPEAR IN ANY COMMENT BELOW. This whole program is one
          # single-quoted shell word, so a possessive CLOSES it; the text after it is
          # read by the SHELL, where a leading # comments out the rest of the line
          # including the apostrophe that would reopen the quote. The program then ends
          # early, jq returns nothing, PEAK stays 0 and the hook exits WITHOUT WRITING A
          # ROW -- silently, because every arm here is 2>/dev/null. Measured: it cost
          # every assertion in core/fixtures/subagent-probe at once.
          #
          # THE EFFORT THE API CALL WAS ACTUALLY MADE AT, which is the whole point of
          # this field: everything else about effort in this pipeline is a
          # self-declaration. It is a top-level STRING on an assistant record -- sampled
          # across the transcript corpus it is a string or absent, never an object -- and
          # it is NOT inside .message, and NOT the effort object the hook INPUT carries.
          # That last one describes the LEAD session, which is the same wrong-subject read
          # the header of this file records at length.
          #
          # LAST, not first, for the reason model is last: a run that changed effort
          # mid-flight ran most recently at the later value. A unique would hide a change
          # behind an arbitrary pick, and a first-read would report a value the teammate
          # has stopped using.
          effort: ([ $a[] | select(.type == "assistant") | .effort // empty ] | last // ""),
          # THE BUILD THAT WROTE THE RECORD. CC 2.1.259/2.1.267 fixed the effort field on
          # models whose launch effort is pinned, so a value read off an older record is
          # not evidence about what applied. Recorded rather than judged: this hook
          # decides nothing, and the refusal belongs in the gate-time reader that HAS the
          # pin.
          version: ([ $a[] | .version // empty ] | last // ""),
          end_ts: ([ $a[] | .timestamp // empty ] | last // "")
        }
    ' 2>/dev/null)"
  [ -n "$READ" ] || continue
  # NO `|| echo 0` FALLBACK ON ANY OF THESE FIVE, AND THE OMISSION IS THE POINT.
  # `jq` exits non-zero on malformed input, so a fallback fires on exactly the case
  # it cannot distinguish: a genuine `0` and a read that FAILED become the identical
  # string, and every reader downstream sees a number where there was an absence.
  # This is the same conflation `BL-036` was closed for, and the fix it shipped is
  # the one copied here -- subtractive. An empty value is already handled: the
  # `TURNS` guard three lines down treats it as "window too small, keep looking",
  # and the `PEAK` guard before the emit exits without writing a row at all. A
  # missing record is a gap someone can see; a fabricated zero is a wrong number
  # that sums into every total taken over this file.
  PEAK="$(printf '%s' "$READ" | jq -r '.peak' 2>/dev/null)"
  TURNS="$(printf '%s' "$READ" | jq -r '.turns' 2>/dev/null)"
  COMPACTIONS="$(printf '%s' "$READ" | jq -r '.compactions' 2>/dev/null)"
  MODEL="$(printf '%s' "$READ" | jq -r '.model' 2>/dev/null)"
  END_TS="$(printf '%s' "$READ" | jq -r '.end_ts' 2>/dev/null)"
  EFFORT="$(printf '%s' "$READ" | jq -r '.effort' 2>/dev/null)"
  TVERSION="$(printf '%s' "$READ" | jq -r '.version' 2>/dev/null)"
  # A tail that captured no assistant turn means the window was too small for
  # even one record — escalate. Otherwise this reading stands.
  case "${TURNS:-0}" in ''|0) continue ;; esac
  break
done

# --- DURATION and ROLE: one bounded HEAD read ------------------------------
# Both answers live in the transcript's opening records — the first timestamp,
# and the Rule 19 role binding carried in the dispatch prompt — so one small
# head read settles both. It is a head and not a full scan for the same reason
# the block above is a bounded tail: this hook runs on EVERY teammate
# completion and must not become the thing it measures.
#
# WHY DURATION. peak_tokens answers "did a teammate approach the ceiling". It
# cannot answer "did a teammate STOP MAKING PROGRESS", and those are different
# failures with different remedies. A long run with few turns is stalled; a long
# run with many turns is working. Duration alone does not separate them; duration
# WITH turns does (turns-per-minute), which is why both
# fields are emitted and neither is emitted as a verdict. This records the
# fact. Nothing here bounds, kills, or warns — see the header: PURE
# INSTRUMENTATION. A bound argued from one incident is a guess; this is the
# measurement that would justify one.
START_TS=""; ROLE=""
HEAD_READ="$(head -c "${AI_DLC_PROBE_HEAD_BYTES:-262144}" "$TRANSCRIPT" 2>/dev/null)"
if [ -n "$HEAD_READ" ]; then
  # This IS the teammate's first record now, because `$TRANSCRIPT` was repointed at
  # the teammate's own file above. On the lead's transcript it was the SESSION's
  # first record -- one constant shared by every teammate the session dispatched,
  # which is what made `duration_s` session age.
  START_TS="$(printf '%s' "$HEAD_READ" | jq -Rsc '
      [ (split("\n") | map(fromjson?))[] | .timestamp // empty ] | first // ""
    ' 2>/dev/null | tr -d '"')"
  # Role binding: `.claude/team-roles/<role>.md` as dispatched (Rule 19).
  #
  # SCOPED TO THE DISPATCH PROMPT — the first `type:"user"` record — and NOT to
  # the whole head window. Reading the window and taking `head -1` is what this
  # field used to do, and it did not measure the dispatched role: the window also
  # holds injected core prose naming `team-roles/adversary.md` (SKILL.md:164
  # among others), so the FIRST match was usually that mention rather than the
  # binding. Measured over the reference consumer's 997 rows: 478 `adversary`,
  # 412 null, 94 `remediator`, 8 `code-reviewer`, 5 `qa` — and ZERO
  # protected-path-editor, dev, analyst, pm, tea, ux, sm or gate-adjudicator,
  # despite documented spawns of every one. Row 991 is a `protected-path-editor`
  # spawn recorded as `adversary`; row 581 a `gate-adjudicator`, likewise. The
  # field was measuring our own documentation, and Check 22 had no other machine
  # record to compare a spawn table against.
  #
  # The binding is still read as PROSE (it is prose, inside the prompt), but only
  # from the record the lead authored, so injected context cannot win.
  ROLE="$(printf '%s' "$HEAD_READ" | jq -Rsc '
      [ (split("\n") | map(fromjson?))[]
        | select(.type == "user")
        | (.message.content // .content // empty)
        | if type == "array" then (map(.text? // "") | join(" ")) else tostring end
      ] | first // ""
    ' 2>/dev/null \
            | grep -oE 'team-roles/[a-z0-9-]+\.md' 2>/dev/null \
            | head -1 | sed 's|team-roles/||; s|\.md$||')"
fi

# AUTHORITATIVE OVERRIDE: the dispatch-time row, if the guard wrote one.
#
# Scoping the prose read to the first user record (above) removes the worst of the
# pollution but cannot remove all of it: injected `<system-reminder>` context can
# arrive INSIDE that same record, ahead of the lead's own text, and it carries the
# same core prose. Any transcript-derived answer is a guess about what was
# dispatched. `spawn-ledger.jsonl` is not a guess — `ai-dlc-dispatch-guard.sh`
# writes it at PreToolUse from the actual tool input, before the teammate runs,
# and it is the role the guard BOUND. Prefer it; keep the prose read as the
# fallback for teammates dispatched before the ledger existed.
#
# THE JOIN, IN TWO ARMS, AND THE ORDER BETWEEN THEM IS THE WHOLE DESIGN.
#
# ARM 1 -- `tool_use_id`, EXACT. The guard records the PreToolUse `tool_use_id` on every
# row; the harness writes the same value as `toolUseId` in the meta sidecar read above.
# It is a per-call identity, so it is immune to the thing every other key here is not:
# the ledger is written in DISPATCH order and this hook fires in COMPLETION order, and
# two same-role spawns finishing out of order mis-pair under any order-derived key. That
# mis-pairing is SILENT at the gate, because two spawns of one role share a configured
# effort and the comparison passes on the wrong row. Measured, CC 2.1.269, two
# same-definition spawns driven both ways round and scored by CONTENT: this key paired
# 4/4; the name-and-recency key paired 2/4.
#
# ARM 2 -- the NAME containment read, kept as the fallback and unchanged. The probe sees
# `agent_id` (`appe-hb-s298-1-disposition-db3a97…`), the ledger sees the dispatch `name`
# (`ppe-hb-s298-1-disposition`), and the id embeds the name. Longest match wins so a
# short generic name (`dev`) cannot outrank a specific one. It is the fallback and not
# the primary because a NAMED spawn is one the harness routed to the teammate runner,
# which carries no `toolUseId` at all -- so this arm covers the pre-release rows and the
# named class, and arm 1 covers everything a definition-bound dispatch produces.
#
# ARM 1 IS TRIED FIRST AND ITS MISS DOES NOT FALL THROUGH TO A GUESS: a row matched on an
# exact id is the right row, and a row matched on a name is the best available one.
SPAWN_LEDGER="${STATE_DIR}/spawn-ledger.jsonl"
LEDGER_ROW=""
if [ -r "$SPAWN_LEDGER" ]; then
  if [ -n "${TOOL_USE_ID:-}" ]; then
    LEDGER_ROW="$(jq -rsc --arg t "$TOOL_USE_ID" '
        [ .[]
          | select(type == "object")
          | select((.tool_use_id // "") == $t)
        ] | last // empty
      ' "$SPAWN_LEDGER" 2>/dev/null || true)"
  fi
  if [ -z "${LEDGER_ROW:-}" ] && [ -n "${AGENT_ID:-}" ] && [ "${AGENT_ID}" != "unknown" ]; then
    LEDGER_ROW="$(jq -rsc --arg id "$AGENT_ID" '
        [ .[]
          | select(type == "object")
          | select((.name // "") != "")
          | select(.role != null)
          | select(.name as $n | $id | contains($n))
        ]
        | sort_by(.name | length) | last // empty
      ' "$SPAWN_LEDGER" 2>/dev/null || true)"
  fi
fi
if [ -n "${LEDGER_ROW:-}" ]; then
  LEDGER_ROLE="$(printf '%s' "$LEDGER_ROW" | jq -r '.role // empty' 2>/dev/null || true)"
  [ -n "${LEDGER_ROLE:-}" ] && ROLE="$LEDGER_ROLE"
fi

# Seconds, not milliseconds: the spread being measured runs minutes to hours,
# and sub-second precision on a SubagentStop timestamp would be false precision.
# Fractional seconds are stripped because fromdateiso8601 rejects them.
DURATION=""
if [ -n "$START_TS" ] && [ -n "$END_TS" ]; then
  DURATION="$(jq -nr --arg a "$START_TS" --arg b "$END_TS" '
      def t: sub("\\.[0-9]+Z$"; "Z") | fromdateiso8601;
      (($b | t) - ($a | t)) as $d | if $d >= 0 then $d else empty end
    ' 2>/dev/null || echo "")"
fi
case "${DURATION:-}" in ''|*[!0-9]*) DURATION="" ;; esac

case "${PEAK:-}" in ''|*[!0-9]*) exit 0 ;; esac
[ "$PEAK" -gt 0 ] || exit 0

# Decoration is not part of the field -- see the measurement in
# ai-dlc-dispatch-guard.sh's copy of this read. I104 binds the three.
SPRINT="$(sed -n 's/^- *[*]*sprint_id:[*]* *\([0-9][0-9]*\).*/\1/p' "$SNAPSHOT_FILE" 2>/dev/null | head -1)"

mkdir -p "$STATE_DIR" 2>/dev/null || true
jq -nc --arg ts "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
       --arg s "${SPRINT:-}" \
       --arg a "$AGENT_ID" \
       --arg m "${MODEL:-}" \
       --arg r "${ROLE:-}" \
       --arg d "${DURATION:-}" \
       --arg e "${EFFORT:-}" \
       --arg def "${DEFINITION:-}" \
       --arg tui "${TOOL_USE_ID:-}" \
       --arg tv "${TVERSION:-}" \
       --argjson turns "${TURNS:-0}" \
       --argjson peak "${PEAK:-0}" \
       --argjson comp "${COMPACTIONS:-0}" \
  '{v:3, ts:$ts, sprint:(if $s=="" then null else ($s|tonumber) end),
    agent_id:$a, model:(if $m=="" then null else $m end),
    role:(if $r=="" then null else $r end),
    turns:$turns, peak_tokens:$peak, compactions:$comp,
    duration_s:(if $d=="" then null else ($d|tonumber) end),
    effort:(if $e=="" then null else $e end),
    definition:(if $def=="" then null else $def end),
    tool_use_id:(if $tui=="" then null else $tui end),
    transcript_version:(if $tv=="" then null else $tv end)}' \
  >> "$OUT" 2>/dev/null || true

exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
sap_main "$@"
