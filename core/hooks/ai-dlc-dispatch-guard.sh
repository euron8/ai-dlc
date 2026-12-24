#!/usr/bin/env bash
#
# AI/DLC Teammate-Dispatch Model Guard  (PreToolUse: Agent | Task)
#
# Binds a teammate's MODEL to its role file at dispatch time. Until now the role
# file's `/model` line was DOCUMENTATION and the `Agent` tool's `model` param was
# the MECHANISM, with nothing connecting them. Three consequences, all measured
# on the graph consumer during the v0.70.0 Sonnet-lead A/B (docs/):
#
#   D1 the lead IMPROVISED the param — `tea.md` carries no pin at all, yet the
#      lead dispatched `tea-s291-test-strategy` with model: 'opus', a value with
#      no source of truth.
#   D2 an EXPLICIT param can contradict the pin, and does. `remediator-s291-disc-p1`
#      and `-prd-p1` both requested `model: 'sonnet'` against remediator.md's
#      `claude-opus-4-8[1m]` pin — undoing v0.56.0, whose whole finding was that
#      repair must leave the saturated context for a fresh, more capable one.
#      This is the strongest defect the A/B found: certain, and it happened twice.
#   D2b a MISSING param is UNDETERMINED — which is worse than a known-wrong one.
#      The Agent tool's contract says an omitted model "uses the agent
#      definition's model, or inherits from the parent"; the tool_result record
#      reports `claude-opus-4-8` for all four no-param S291 spawns, which is
#      neither the lead's model (sonnet) nor anything derived from the role file.
#      The two disagree and no subagent transcript exists to break the tie. So
#      the model a no-param spawn runs on is NOT KNOWABLE FROM THE RECORD. The
#      original teeth DENIED absence on that ground — not "it inherits wrong" but
#      "you cannot know what you got." v0.79.x goes one better: instead of denying
#      an unknowable model, the guard SETS a known one — `model` = the pin's tier,
#      written into the call via `updatedInput` — so the value is both correct AND
#      on the record. A no-param spawn on a resumed session (where Rule 19(a)
#      recall is weakest — the motivating failure) is now corrected, not rejected.
#      (Measured consequence either way: `analyst-s291-architecture` shipped with
#      no param against a sonnet pin and the record shows opus — a real drift.)
#   D3 NOTHING VERIFIES THE ADJUDICATOR'S MODEL. Check 26 validates the verdict's
#      envelope, coverage and PASS/FAIL — it cannot see WHO WROTE IT. An
#      explicit `model: 'sonnet'` on a gate-adjudicator dispatch would produce a
#      well-formed verdict at the right nonce, Check 26 would pass, and the
#      v0.62.0 hybrid would silently collapse to Sonnet-judging-Sonnet with the
#      gate still green. NOTE the honest scope: this did NOT happen in S291 (all
#      six adjudicator spawns requested opus), and a DROPPED param would not
#      cause it either — the record shows no-param resolving to opus. The hole is
#      real and unenforced; the trigger is the D2 shape (an explicit wrong tier),
#      which is proven to occur on remediator. It is not "already firing" on the
#      adjudicator, and this comment previously claimed it was.
#
# WHY AT DISPATCH AND NOT AT THE GATE
# There is no gate-time ground truth to check against: an Agent-spawned teammate
# leaves NO transcript on disk, so nothing downstream can learn what model it
# ran on. Asking the verdict to self-report its own model is worse than nothing
# — it is the trust circularity that keeps H1/H2 with the lead (a self-test is
# never escalated into the mechanism it polices), and models are unreliable at
# naming their own weights. The dispatch param is the ONLY observable ground
# truth, and it is observable BEFORE the work happens. So the teeth go here.
# This hook is the sole enforcement; there is no gate-time backstop to pair with
# it until GATE_METRIC carries a hook-written arm (v0.70.0 D4).
#
# CONTRACT
#   Active ONLY on a LAYERED CONSUMER — `.claude/.ai-dlc-version` stamp AND a
#   `.claude/team-roles/` dir. The distribution repo (no stamp; roles live under
#   core/team-roles/) is a no-op.
#
#   SET when the dispatch binds a role whose config needs applying. TWO INDEPENDENT
#   TRIGGERS: the requested model does not carry the configured key (or no model was
#   requested at all — D2: absence is not neutral, it inherits), and/or a rendered
#   definition is selectable and the call is not already in the shape that selects it.
#   Either fires alone. A CONFIGURED EFFORT IS NOT A THIRD TRIGGER: the definition is the
#   only channel that carries one, so the second trigger already covers it. When
#   neither fires, the hook exits 0 with no decision, so a well-formed dispatch keeps
#   whatever approval posture it would otherwise have — that idempotence is what
#   stops the guard from emitting on every call and quietly changing the posture of
#   dispatches it has nothing to correct.
#   (Through v0.79.0 this path DENIED and made the caller re-dispatch; PreToolUse
#   `updatedInput` lets the guard correct the call instead of rejecting it, which
#   removes the round trip and the dependence on the caller's recall.)
#
#   ONE SOURCE OF TRUTH: `aiDlcRoles.<role>` in the consumer's settings.json,
#   which states both the model and the effort. The ROLE FILE states neither. A
#   project changing what a role runs on is configuration; routing it through a
#   core file made every such change core divergence needing an override, which is
#   the friction this removes.
#
#   `model` is a KEY into `aiDlcModels`, not a string, because the Agent tool's
#   `model` parameter is an ENUM (`opus`/`sonnet`/`haiku`/`fable`) and rejects
#   `claude-opus-5[1m]`. The guard injects the key; the value it maps to is what a
#   teammate would type at `/model`. A Bedrock consumer changes only the value.
#
#   `effort` HAS EXACTLY ONE CHANNEL, AND IT IS NOT THE PROMPT. A
#   `.claude/agents/<role>.md` definition's `effort:` frontmatter key is applied by the
#   harness — measured on CC 2.1.269, twice, on two same-definition spawns whose
#   transcripts read `low` under a parent session at `high`. The Agent tool has no effort
#   parameter, and prompt text is not a channel: nothing reads it back, and
#   `validate-spawn-ledger.sh`'s effort arm resolves the level from the teammate's OWN
#   transcript, never from what was said to it. So the guard delivers effort in one way
#   only — by rewriting `subagent_type` so the harness selects that definition. A dispatch
#   that selects no definition carries NO effort signal, and the guard REPORTS that in
#   `additionalContext` rather than putting a sentence in the prompt and calling it a
#   weaker channel.
#
#   THE DEFINITION IS THE BINDING; THIS GUARD IS THE NET. `.claude/agents/<role>.md` is
#   RENDERED from the same `aiDlcRoles.<role>` entry this guard reads, so the two are
#   projections of one declaration rather than two sources. On a role-bound dispatch whose
#   definition exists AND carries the generated marker, the guard rewrites `subagent_type`
#   to the role, DELETES `name`, and DELETES `model`:
#
#     * `name` routes the spawn to the in-process teammate runner, and THAT RUNNER
#       SPREADS THE DEFINITION'S MODEL AND NOT ITS EFFORT — measured: a named spawn's
#       meta carries `teamName` and no `toolUseId`, and its transcript takes the session
#       effort. A name is exactly what makes the definition's effort stop applying, so a
#       role-bound dispatch passes none.
#     * `model` as an explicit Agent-tool parameter OUTRANKS the definition's `model:`.
#       The definition's `effort:` still applies when the param overrides the model
#       (measured), so this deletion is not a correctness requirement — it is the
#       one-value-one-source rule. Two live sources for a teammate's model is the drift
#       the `aiDlcRoles` block was introduced to remove.
#
#   A STALE DEFINITION IS NEVER SELECTED. Before rewriting, the guard reads the
#   definition's own frontmatter and compares it against settings. Disagreement means the
#   rendered file no longer projects the config, and binding to it would run the teammate
#   on a value nobody declared — so the guard records `definition_stale: true` and falls
#   to the no-definition branch, where today's behaviour (bind `model`, state the effort)
#   still applies. An ABSENT or UNMARKED definition is the same fall-through with
#   `definition_bound: false`; `subagent_type` is never rewritten to a name the harness
#   cannot resolve, because that errors the spawn rather than mis-binding it.
#
#   A MENTION IS NOT A READ ORDER. A prompt that names `team-roles/<role>.md` is cited, via prompt,
#   whatever it says about the path. When it is MENTION-ONLY (`dg_mention_only`: no sentence naming
#   the path, nor the one after it, orders the Read, and the prompt names one role only) over a bound
#   definition that is not a current carrier for this session, the guard also puts the Rule 19(b)
#   line at the head of the prompt, as it does for an uncited one. No ledger field moves and nothing
#   is denied for it. With no bound definition the prompt is left as sent.
#
#   FAIL-OPEN on any ambiguity: no prompt, no role binding, unreadable or unpinned
#   role file, an unreadable/invalid settings.json, a missing `aiDlcModels` block,
#   a key absent from it, unparseable input, or a `tool_input` jq cannot amend.
#   A false correction would silently mis-bind a teammate's model, so fail-open
#   (exit 0, no change) is the safe direction; the teeth are precise and
#   positive-match only. The MODEL/DEFINITION path only ever ADDS or CORRECTS --
#   it never denies. Ten separate arms below DO deny, and only those ten, every one through
#   `dg_deny`: THE GATE-PLAN DENY (an implementation-step gate dispatch whose `gate-plan:` names
#   no plan gate-transition.sh wrote, or one another program's record contradicts), the two
#   deny arms here, THE SHARD DENY under THE SHARD LINE, THE SHARD-DIR DENY (an `adversary`
#   brief naming a shard directory merge-adversarial-shards.sh would refuse), THE COVER DENY
#   (a one-cross brief, `cross/<K> g1/1 <ordinals>`, whose ordinals omit part of 1..K), THE
#   CITATION DENY (a declared aiDlcRoles role the Rule 19(b) line reached by neither carrier),
#   THE MARK LINE (a brief whose `wait-for-deliverable.sh --mark` line the engine would refuse;
#   see `dg_mark_scan`), THE PARTY SEAT DENY (a seat dispatch whose ledger row the party join
#   would refuse), and THE DELIVERABLE-LINE DENY (a lead dispatch, not run in the foreground,
#   whose brief yields neither a `Deliverable:` path nor a `--mark` file for the In-Flight row).
#
#   THE TWO DENY ARMS. Each emits `permissionDecision: "deny"` with a reason naming the
#   remedy, and NEVER `updatedInput`: a denied call is not corrected, it is refused. Both
#   fail OPEN on anything they cannot read (no transcript, no ledger, no pending.md, no
#   sprint, a jq failure), because a deny that fires on a read failure blocks real spawns
#   silently, which is worse than the waste either arm exists to stop.
#
#   CAP RE-SEND (Rule 28's held set). The concurrency-cap rejection (`Concurrent subagent
#   limit reached. ... Do not retry.`) is produced by Claude Code AFTER PreToolUse, as an
#   `is_error` tool_result; PostToolUse does not fire on it. So the only place a re-send
#   can be refused is here, by reading what the transcript already recorded. A LEAD call
#   (no `agent_id`) is denied when its `description` is one whose latest `Agent`/`Task`
#   tool_result was that rejection, and nothing has released it since: no NON-ERROR
#   `Agent`/`Task` tool_result and no agent task-notification after the rejection. An error
#   result (the cap again, or a hook refusing the call) admitted nothing and releases nothing. The
#   rejection is read from TOOL_RESULT records only, never from tool_use input or assistant
#   text, so a brief or a Bash command that QUOTES the cap message rejects nothing. The scan
#   is a bounded transcript tail, entered only when the tail carries the cap text at all.
#
#   ADJUDICATOR WAIVER (Check 22). An IMPLEMENTATION-gate `gate-adjudicator` dispatch (the
#   only gate type whose manifest row carries Check 22) is denied when, for the
#   snapshot's current sprint, `docs/escalations/pending.md` holds an `OVERRIDDEN` entry
#   that dispositions Check 22 and NAMES NO SPAWN of that sprint, or when a
#   `shard: invalid-exception` spawn-ledger row of that sprint is not named by an
#   `OVERRIDDEN` entry that also remediates it as Check 22 clearing arm 4 accepts: a
#   sharded re-dispatch, or one of Rule 28's exceptions (1)-(4). A denied dispatch writes
#   no spawn-ledger row. Check 22 clears
#   exactly the spawns an entry names, so either state fails the gate; refusing the
#   dispatch saves the adjudicator pass the failure would discard. It runs at DISPATCH,
#   not at the escalation write, because the lead writes those entries with a Bash append
#   that no Edit/Write matcher sees.
#
#   PARTY PERSONAS: `cis`, `sm`, `tea`, `ux` are spawned by `/bmad-party-mode`, and
#   a persona's MODEL IS OPTIONAL. Set (the shipped template sets all four), the
#   renderer writes the persona a definition and this guard binds it like any other
#   role, including correcting the model on a `/bmad-party-mode` spawn. Absent,
#   `/bmad-party-mode` controls the model and this guard leaves it alone. A missing
#   model is a normal configured state here, not an error, which is why model and
#   effort resolve independently rather than one gating the other.
#
#   THE RENDERER FOLLOWS THE MODEL KEY, NOT THE PERSONA NAME. `render-agent-definitions.sh`
#   writes a definition only for a role whose `model` key resolves, so a model-less persona
#   gets no `.claude/agents/<role>.md` at all. This is where that decision belongs, because
#   the consequence is here: a model-less definition would still carry an `effort:` key,
#   and the harness would bind it on the very spawns `/bmad-party-mode` controls and this
#   guard is told to leave alone. The renderer cites this paragraph rather than restating
#   the four names — the config decides, read by both.
#
#   THE SHARD LINE -- THE ONE DEFINITION OF ITS GRAMMAR. Rule 28 splits a dispatch into one
#   agent per independent part, and each brief states which part it is, or which of the four
#   serial exceptions it runs under, on ONE line of the prompt:
#
#     shard: <i>/<N> <part-key>      1 <= i <= N, both integers
#     shard: cross/<N> <part-key>    the cross-part agent (Rule 28), N >= 1
#     shard: none (<exception>)      exception 1 | 2 | 3 | 4, or its short name:
#                                    1 data-dependency   2 pass-repair-pass
#                                    3 authoring-chain   4 serial-document
#                                    (`one-file`, the name exception 4 carried before it
#                                    meant a document `partition-document.sh --map` reports
#                                    SERIAL, is still accepted and records the same value)
#
#   <part-key> is the rest of the line, non-empty: a story ordinal, a basename, a gate type, a
#   surface, or the file paths a remediator shard edits, so it may carry `/`, `,` and blanks.
#   A 1/1 part-key is read as its first blank-delimited token; the rest is free text.
#   The KEY may carry leading blanks, a `-`/`*` bullet and emphasis or backticks around
#   `shard:`; the VALUE is strict. Lines inside a ``` or ~~~ fence are not read, so a brief
#   may quote the grammar. Recorded in the spawn ledger as `shard`, canonicalised (blank runs
#   collapsed to one space): `"<i>/<N> <part-key>"`, `"cross/<N> <part-key>"` or
#   `"none (<1-4>)"`. For `none` only the FIRST parenthesised group is the value, and text after
#   it is ignored: `none (serial-document). Files you may edit...` records `none (4)`. ANY other
#   value beginning `none` -- an unknown number, an invented reason, or no parentheses at all --
#   records `"invalid-exception"` plus `shard_raw`, the lead text (blanks collapsed, first 160
#   bytes), and that wins over every other shard line in the brief, so a repeated line cannot
#   launder it. The key and the `none` token match in any case, and a `none` value wrapped in
#   `*`, `_`, backticks or straight double quotes is unwrapped before it is read.
#   Otherwise ZERO matching lines, MORE THAN ONE, or one
#   that does not parse all record `shard: null`. A row with no `shard` KEY at all was written
#   by a guard older than this field, and `validate-spawn-ledger.sh` reads that absence as
#   PENDING, not as an omission.
#
#   THE ROLE LINE -- THE ONE DEFINITION OF ITS GRAMMAR. A brief names its role on ONE line of
#   the RAW prompt, so a role bound by a definition needs no `team-roles/<role>.md` token:
#
#     role: <r>                      <r> matches [a-z][a-z-]*
#
#   The line is the whole line: no leading blanks, bullet or emphasis, exactly one blank after
#   the colon, key in lower case; trailing blanks and a CR are ignored. Lines inside a ``` or
#   ~~~ fence are not read. The FIRST such line is read. It derives ROLE only when the
#   `team-roles/<role>.md` prompt token derives none, and never sets `role_contract_cited`;
#   the `subagent_type` fallback comes after it. A bound definition then carries the contract
#   (`contract_via` definition, or the Rule 19(b) line injected when its snapshot is stale).
#
#   THE SHARD DENY, AND RECORD-THEN-ALLOW FOR EVERYTHING ELSE. A brief whose line records
#   `invalid-exception` on a SHARDABLE role (Check 22 arm S3's population: the validator's
#   SHARD_ROLES plus every party seat) is DENIED before any ledger row is written, because that
#   row could only fail at the gate, where arm S3 FAILS it; the reason quotes the raw text, names
#   the four exceptions and says commentary goes after the closing parenthesis. Every other shard
#   state is record-then-allow: a valid line, an omitted or unparseable one (null, on which arm S1
#   only WARNs), and an invented line on a role S3 does not judge, recorded with its `shard_raw`.
#   Nothing here corrects or annotates a shard line, and nothing judges whether a scope is ONE
#   part or several: that is a judgment about intent, and no act at dispatch separates the two.
#   The adjudicator-waiver arm reads RECORDED rows, never the brief.
#
#   THE COVER DENY. A SHARDABLE dispatch whose line records `cross/<K> g1/1 <ordinals>` -- the
#   ONE cross agent of a dispatch -- with any ordinal of 1..K absent from <ordinals> is DENIED
#   before any ledger row is written, because that row is one Check 22 arm S4 FAILS at the gate;
#   the reason names the missing ordinals and says to re-send covering all K. The "missing
#   ordinals of 1..K" predicate is ONE function, defined byte-identically here and in
#   validate-spawn-ledger.sh and bound by the enforcement map, so the deny and arm S4 cannot
#   disagree. A per-group cross (G>1) and a `cross/<K> cross` line are untouched, and any failure
#   of the predicate fails OPEN (record-then-allow).
#
#   THE CITATION DENY. A dispatch whose role is a declared `aiDlcRoles` key and to which the
#   Rule 19(b) role-file line reached by neither carrier (`role_contract_cited` false) is DENIED
#   before any ledger row is written, because Check 22 fails that row. Scope is the validator's
#   `row_in_scope`, byte-identical here and bound by the enforcement map: an undeclared agent type
#   (general-purpose, fork, and the rest) is never denied. An unreadable settings.json or
#   `aiDlcRoles` fails OPEN.
#
#   THE PARTY SEAT DENY. A dispatch, from the lead or from inside a subagent, is DENIED before any
#   ledger row is written when ALL of these hold, the party join's own test
#   (join-remediator-shards.sh, THE JOIN KEY):
#
#     1. ROLE, as derived above, is non-empty and carries no `-` (a seat segment never does);
#     2. the expanded prompt carries, anywhere, a token
#        `party-mode/s<N>/<step>-<ROLE>-<digits>.md` or `...-<ROLE>-cross[-<n>].md`, the seat
#        segment being the dispatch's OWN role (step names carry hyphens);
#     3. the row would record no `mark_file`;
#     4. the row's `shard` is neither `<i>/<N> <part-key>` nor `cross/<N> <part-key>`.
#
#   That row is one the join refuses after the repair has run. The reason names the remedy: `role:
#   <seat>` plus `Brief: <path>` to a brief carrying the seat's `--mark` line and a `shard:
#   <i>/<K> <part-key>` (or `cross/<K> g1/1 <ordinals>`) line, as `gen-round-briefs.sh --round
#   party` writes it. It fails OPEN when the raw prompt has a `Brief:` line whose expansion added
#   nothing (a brief over 16384 bytes, a symlink, a path outside planning-artifacts), and on any
#   read failure. A prompt with no `party-mode/s` text costs no fork.
#
# INSTALL: wired by templates/settings.json.template (PreToolUse matcher
#   "Agent|Task"); upserted by reconcile/settings-merge.sh on pull.

dg_main() {
set -u

DG_CAP_TEXT='Concurrent subagent limit reached'
# dg_hold_compute <transcript> <description> <any 0|1> <strict 0|1> -- the ONE hold computation, shared by
# the PreToolUse arm below and the `--hold-status` mode. Prints "held" or nothing. Return 2 only when
# <strict> is 1 and the answer cannot be told (unreadable transcript, no temp file, failed tail or jq);
# with strict 0 it always returns 0 and every failure is "no hold" (fail open). <any> 1 holds on ANY
# rejected Agent/Task call whatever its description.
dg_hold_compute() {
  local _dg_transcript="$1" _dg_desc="$2" _dg_any="$3" _dg_strict="$4" _dg_rc=0 _dg_out="" _dg_tail
  if [ ! -r "$_dg_transcript" ]; then
    [ "$_dg_strict" = 1 ] && return 2
    return 0
  fi
  _dg_tail="$(mktemp "${TMPDIR:-/tmp}/ai-dlc-cap-tail.XXXXXX" 2>/dev/null || true)"
  if [ -n "$_dg_tail" ]; then
    # A FAILED TAIL WRITE FAILS OPEN: no hold. A short write can keep the rejection and lose the
    # release that followed it, which would invent a hold -- the one thing this window must not do.
    if tail -c "${AI_DLC_CAP_TAIL_BYTES:-1048576}" "$_dg_transcript" > "$_dg_tail" 2>/dev/null \
       && grep -qF -- "$DG_CAP_TEXT" "$_dg_tail" 2>/dev/null; then
      _dg_out="$(jq -Rrn --arg d "$_dg_desc" --argjson any "$_dg_any" --arg cap "$DG_CAP_TEXT" '
        def txt: if type == "string" then .
                 elif type == "array" then map(if type == "object" then (.text // "") else "" end) | join("\n")
                 else "" end;
        # An AGENT notification, keyed on record FIELDS as ai-dlc-advisor-gate.sh keys on
        # origin.kind (the text opening is a harness-origin prefix I91 forbids restating), and
        # on text summarising an Agent -- a Background command or Monitor notification is no
        # agent exiting. THREE carriers, and the first is the one that matters: the harness
        # writes a `queue-operation` ENQUEUE the moment the agent exits, and the user record
        # and the queued_command attachment only when the notification is delivered to the
        # model, which can be after the lead has already re-sent. Measured on the nine
        # rejecting sessions: keyed on the two delivered carriers alone, 3 of 6 holds were
        # spawns the harness then LAUNCHED; with the enqueue, 3 holds and 0 launched.
        def agentnote: ((.type == "queue-operation" and .operation? == "enqueue")
                        or .origin.kind? == "task-notification"
                        or .attachment.origin.kind? == "task-notification")
          and ([.content?, .message.content?, .attachment.prompt?]
               | any(type == "string" and contains("<summary>Agent \"")));
        # SAME-BATCH RESULTS DO NOT RELEASE. Claude Code writes each tool_use of one assistant
        # message as its OWN record, all carrying that message`s `message.id` (measured on the nine
        # rejecting sessions: 183 message ids shared by more than one Agent record, 1 record holding
        # two Agent blocks). A sibling the cap ADMITTED in the same batch as the rejection is a slot
        # that was already free when the batch was judged, not one that freed afterwards, so a
        # launch answering a tool_use of the held rejection`s own message is ignored. A missing id
        # ("") never matches, so a record without one still releases.
        reduce (inputs | fromjson? | select(type == "object" and .isSidechain != true)) as $r
          ({ids: {}, mid: {}, held: false, hmid: ""};
           ($r.message | if type == "object" then .content else null end) as $c
           | if $r.type == "assistant" and ($c | type) == "array" then
               ($r.message.id // "" | tostring) as $m
               | reduce ($c[] | select(type == "object" and .type == "tool_use"
                                     and (.name == "Agent" or .name == "Task"))) as $u
                 (.; .ids[($u.id // "")] = (if $any == 1 then $d else ($u.input.description // "") end) | .mid[($u.id // "")] = $m)
             elif $r.type == "user" and ($c | type) == "array" then
               reduce ($c[] | select(type == "object" and .type == "tool_result")) as $t (.;
                 if (.ids | has($t.tool_use_id // "")) then
                   if $t.is_error == true and (($t.content | txt) | contains($cap)) then
                     (if .ids[$t.tool_use_id] == $d then .held = true | .hmid = .mid[$t.tool_use_id] else . end)
                   # ANY OTHER ERROR RESULT RELEASES NOTHING: a hook refusal (this guard`s own deny
                   # among them) or a malformed call launched no agent, so no slot moved.
                   elif $t.is_error == true then .
                   elif .held and .hmid != "" and .mid[$t.tool_use_id] == .hmid then .
                   else .held = false end
                 else . end)
             else . end
           | if ($r | agentnote) then .held = false else . end)
        | if .held then "held" else "" end' "$_dg_tail" 2>/dev/null)" || _dg_rc=2
    else
      # --hold-status only: a tail that FAILED is "cannot tell"; a tail that worked and held no cap text is "no hold".
      if [ "$_dg_strict" = 1 ]; then tail -c "${AI_DLC_CAP_TAIL_BYTES:-1048576}" "$_dg_transcript" >/dev/null 2>&1 || _dg_rc=2; fi
    fi
    rm -f "$_dg_tail"
  fi
  [ "$_dg_strict" = 1 ] && [ "$_dg_rc" -ne 0 ] && return "$_dg_rc"
  [ -n "$_dg_out" ] && printf '%s\n' "$_dg_out"
  return 0
}

# --hold-status [<description>] [--transcript <path>]: is a rejected-spawn hold live? Exit 0 none, 1 a
# hold is live (for <description> if given, else any), 2 cannot tell. The transcript is `--transcript
# <path>`, else $AI_DLC_HOLD_TRANSCRIPT. Branches BEFORE stdin is read and before the gates, so the
# PreToolUse path below is untouched.
if [ "${1:-}" = "--hold-status" ]; then
  shift
  _hs_desc=""; _hs_tr="${AI_DLC_HOLD_TRANSCRIPT:-}"
  while [ $# -gt 0 ]; do
    case "$1" in
      --transcript) [ $# -ge 2 ] || exit 2; _hs_tr="$2"; shift 2 ;;
      *) _hs_desc="$1"; shift ;;
    esac
  done
  [ -n "$_hs_tr" ] || exit 2
  _hs_any=0; [ -n "$_hs_desc" ] || _hs_any=1
  _hs_out="$(dg_hold_compute "$_hs_tr" "$_hs_desc" "$_hs_any" 1)"; _hs_rc=$?
  [ "$_hs_rc" -eq 0 ] || exit 2
  [ "$_hs_out" = held ] && exit 1
  exit 0
fi

INPUT="$(cat)"

TOOL_NAME="$(printf '%s' "$INPUT" | jq -r '.tool_name // empty' 2>/dev/null)"

# Only teammate dispatch is in scope.
case "$TOOL_NAME" in
  Agent|Task) ;;
  *) exit 0 ;;
esac

PROJECT_DIR="${CLAUDE_PROJECT_DIR:-.}"
ROLES_DIR="$PROJECT_DIR/.claude/team-roles"

# Activation gate: layered consumer only. Same stamp the core-layer guard uses.
[ -f "$PROJECT_DIR/.claude/.ai-dlc-version" ] || exit 0
[ -d "$ROLES_DIR" ] || exit 0

PROMPT="$(printf '%s' "$INPUT" | jq -r '.tool_input.prompt // empty' 2>/dev/null)"

# BRIEF EXPANSION: a prompt line `Brief: <path>` names a brief file the lead rendered with render-brief.sh. The FIRST such line
# only; the path is canonicalized (dir by `pwd -P`) BEFORE it must sit under <root>/_bmad-output/planning-artifacts/, a
# symlink or a file over 16384 bytes is not read. Prints the prompt, then the file. Its text feeds ONLY the Deliverable, shard,
# remediates and --mark readers, never the role, contract or model scans (the teammate never receives the file's bytes).
# THIS FUNCTION IS BYTE-IDENTICAL in ai-dlc-dispatch-guard.sh and ai-dlc-inflight-row.sh (dispatch-model-guard fixture binds them).
brief_expand() { # brief_expand <project root>; the prompt on stdin
  local p l f d b r
  p="$(cat)"; printf '%s\n' "$p"
  l="$(printf '%s\n' "$p" | grep -m1 '^Brief:')" || return 0
  f="${l#Brief:}"; f="$(printf '%s' "$f" | tr -d '`' | sed -E 's/^[[:blank:]]+//; s/[[:blank:]]+$//')"
  [ -n "$f" ] || return 0
  case "$f" in /*) ;; *) f="$1/$f" ;; esac
  d="$(cd "$(dirname "$f")" 2>/dev/null && pwd -P)" || return 0
  r="$(cd "$1" 2>/dev/null && pwd -P)" || return 0
  b="$d/$(basename "$f")"
  case "$b" in "$r/_bmad-output/planning-artifacts/"*) ;; *) return 0 ;; esac
  [ -f "$b" ] && [ ! -L "$b" ] && [ -r "$b" ] || return 0
  [ "$(wc -c < "$b" | tr -d ' ')" -le 16384 ] || return 0
  cat "$b"
}
PROMPT_X="$(printf '%s\n' "$PROMPT" | brief_expand "$PROJECT_DIR" 2>/dev/null)" || PROMPT_X="$PROMPT"

# Derive the role from the Rule 19 binding the prompt carries. Every one of the
# 42 S291 dispatches named `team-roles/<role>.md` in its prompt, so this is a
# complete derivation surface, not a heuristic. Deliberately NOT the dispatch
# `name` (`gate-adjudicator-s291-story2`): a name is a convention the lead
# chooses, the binding is the contract it must honour.
ROLE="$(printf '%s' "$PROMPT" | grep -oE 'team-roles/[a-z][a-z-]*\.md' \
  | head -1 | sed -E 's#team-roles/##; s#\.md$##')"

# WHAT `role_contract_cited` RECORDS: that the Rule 19(b) line naming the role file
# was DELIVERED to the teammate at dispatch. Two carriers deliver it, and the ledger
# names which one in `contract_via`:
#
#   prompt      the dispatch prompt names `team-roles/<role>.md`. This is the same
#               read that derives ROLE here, recorded rather than discarded.
#   definition  the dispatch is definition-bound (decided further down) and the
#               `.claude/agents/<role>.md` body THIS DISPATCH SELECTS carries the
#               rendered line. That body is the subagent system prompt, so the line
#               reaches the teammate without the lead restating it.
#
# The prompt wins when both apply. Neither carrier present leaves the field false and
# `contract_via` null, and Check 22 fails that row as it always has.
#
# IT IS A RECORD OF DELIVERY-AS-SELECTED, TAKEN AT PreToolUse. It is not proof the
# spawn launched (another hook may still deny it, and a row then exists for a dispatch
# that never ran, which `model_bound` shares), and it is NOT PROOF THE TEAMMATE READ THE
# FILE: either carrier only puts the line in front of it. Rule 19(b) binds on the read.
#
# THE DEFINITION CARRIER MATCHES ONLY THE ROLE-SPECIFIC FIRST LINE, as a whole line,
# below the closing frontmatter fence. `render-agent-definitions.sh` splits the sentence
# across two lines, and the second one is identical in every role body, so matching it
# (or the sentence loosely) would credit a role R definition that names role S. The
# frontmatter agreement test does not read the body, so it cannot stand in for this.
#
# A MENTION-ONLY prompt (`dg_mention_only` below) keeps cited=true and `contract_via` prompt: the
# record is of the path named. What changes for it is the prompt the teammate gets, at THE CITATION
# INJECTION, and only over a bound definition that is not a current carrier for this session.
ROLE_CONTRACT_CITED=false
CONTRACT_VIA=""
if [ -n "$ROLE" ]; then
  ROLE_CONTRACT_CITED=true
  CONTRACT_VIA=prompt
fi

# THE ROLE LINE, per the grammar in the CONTRACT header. Read only when the token above derived
# nothing, and it does not set ROLE_CONTRACT_CITED. No fork for a prompt with no `role: `.
if [ -z "$ROLE" ]; then
  case "$PROMPT" in
    *"role: "*)
      ROLE="$(printf '%s\n' "$PROMPT" | LC_ALL=C awk '
        /^[ \t]*(```|~~~)/ { fence = !fence; next }
        fence { next }
        /^role: [a-z][a-z-]*[ \t\r]*$/ { v = substr($0, 7); sub(/[ \t\r]+$/, "", v); print v; exit }
      ' 2>/dev/null || true)" ;;
  esac
fi

# FALLBACK: the dispatch named a role only via `subagent_type`. Before v0.158.0
# this path was a silent no-op — no binding, no correction, no record — and it is
# the likeliest way a `protected-path-editor` reached sonnet against an opus pin
# on the reference consumer while the guard sat installed and green. A dispatch
# that identifies its role unambiguously must still be bound; the PROMPT carries
# no citation, and whether the selected definition carries one is decided once
# DEFINITION_BOUND is known. Neither is grounds to skip the dispatch; a declared role
# that ends with NEITHER carrier is refused by THE CITATION DENY, before the append.
if [ -z "$ROLE" ]; then
  ROLE="$(printf '%s' "$INPUT" | jq -r '.tool_input.subagent_type // empty' 2>/dev/null \
    | grep -oE '^[a-z][a-z-]*$' || true)"
fi
# A ROLE-LESS DISPATCH FROM THE LEAD is not ours and leaves no row. A role-less dispatch FROM
# INSIDE A SUBAGENT (`agent_id` set: an `Explore`, or no `subagent_type` at all, which the
# pattern above rejects) is still a spawn some teammate made, and a join counting writers needs
# it attributed to that teammate, so it falls through and is RECORDED with `role: ""`. Nothing
# below binds or denies it: the role file and definition resolve to nothing, `pin_key` finds no
# pin, both deny arms key on an empty `agent_id` or a named role, and the readable-file exit
# below the append ends it with no decision. Check 22 counts it out of scope, an empty role
# being no declared one (validate-spawn-ledger.sh `row_in_scope`).
if [ -z "$ROLE" ]; then
  [ -n "$(printf '%s' "$INPUT" | jq -r '.agent_id // empty' 2>/dev/null || true)" ] || exit 0
fi

ROLE_FILE="$ROLES_DIR/$ROLE.md"

# An unreadable role file is still a DISPATCH, and Check 22's fail-closed clause
# is explicit that "a teammate that ran without a resolvable role-file binding is
# a Rule 19 violation, not a pass". Exiting here before the ledger write would
# make that violation indistinguishable from no dispatch at all — silence reading
# as a pass, which is the exact class of defect this release exists to close. So
# the flag is recorded and the fail-OPEN (no correction, never a deny) happens
# after the row is written.
ROLE_FILE_READABLE=true
[ -n "$ROLE" ] && [ -r "$ROLE_FILE" ] || ROLE_FILE_READABLE=false

# The role's model and effort come from `aiDlcRoles.<role>` in the consumer's
# settings.json. The ROLE FILE declares neither: a project changing which model a
# role runs on is configuration, and forcing it through a core file made every such
# change core divergence needing an override. The role file names the role; the
# config says what that role runs as. `pin_key()` below owns the resolution and
# says why it has the shape it does.
SETTINGS="$PROJECT_DIR/.claude/settings.json"

# BOTH FUNCTIONS BELOW ARE SHARED, BYTE-IDENTICALLY, WITH
# core/scripts/validate-spawn-ledger.sh, and I56 binds them.
#
# This guard decides the pin at DISPATCH time and records what it bound in the
# spawn ledger. Check 22 re-asks the same question at the GATE — is the model
# each recorded spawn actually ran on the one its role's config pins — so the
# two must agree on what "the pin" is and on when a value matches it. A copy
# that resolved the pin differently, or that narrowed the match, would clear a
# spawn this guard corrected or fire on one it bound correctly, and either way
# the operator believes whichever ran.
#
# COPIES rather than a sourced helper, for I25's reason: a guard that sources a
# helper stops binding models entirely when a partial install omits it. It fails
# open, silently, and a disabled dispatch guard is far worse than two bound
# copies of eleven lines.
#
# `model` is a KEY into `aiDlcModels`, not a model string. The Agent tool's
# `model` parameter is an enum (`opus`/`sonnet`/`haiku`/`fable`) and rejects a
# full string like `claude-opus-5[1m]`, so the guard injects the KEY; the value
# it maps to is what a teammate would type at `/model`. A key that maps to
# nothing binds nothing, so it is not a pin and this prints nothing for it —
# which is also why resolving here proves the config coherent before anything
# is bound. Never fails: an unreadable or absent settings.json is a consumer
# that pins no models, not an error.
pin_key() {
  pk_k=""; pk_m=""
  [ -r "$1" ] || return 0
  pk_k="$(jq -r --arg r "$2" '.aiDlcRoles[$r].model // empty' "$1" 2>/dev/null || true)"
  [ -n "$pk_k" ] || return 0
  pk_m="$(jq -r --arg k "$pk_k" '.aiDlcModels[$k] // empty' "$1" 2>/dev/null || true)"
  [ -n "$pk_m" ] && printf '%s\n' "$pk_k"
  return 0
}

# A request MATCHES when it is the key itself, or a model string containing it
# (`claude-opus-5[1m]` against key `opus`). The tolerance is bounded by the
# CONFIGURED key rather than a hardcoded tier table, so it cannot drift.
matches_pin() {
  [ -n "$EXPECT" ] || return 1
  case "$1" in
    "$EXPECT")   return 0 ;;
    *"$EXPECT"*) return 0 ;;
    *)           return 1 ;;
  esac
}

# The role's model and effort both come from `aiDlcRoles.<role>`, but only the
# model is shared: the gate has no use for effort. PIN_EFFORT is read here because
# the definition-agreement test below compares against it, and because the
# diagnostics name the configured level a drifted or absent render failed to bind.
# It is never stated to the teammate.
PIN_EFFORT=""
[ -r "$SETTINGS" ] && PIN_EFFORT="$(jq -r --arg r "$ROLE" \
  '.aiDlcRoles[$r].effort // empty' "$SETTINGS" 2>/dev/null || true)"

# Effort is validated against the documented vocabulary rather than passed through.
# A malformed value would be compared against a render as though it were a configured
# level, making a correct render read as stale, and would then be named in the
# diagnostic as the level to re-render to. An unrecognised level is dropped, not
# repaired. This is the OWNER of the level set; I111 binds every other copy to it.
case "$PIN_EFFORT" in
  low|medium|high|xhigh|max) ;;
  *) PIN_EFFORT="" ;;
esac

# EXPECT is the value the guard binds as `model`: the KEY, because that is what
# the Agent tool accepts. `pin_key` already returns it only when it resolved to a
# real string, so an empty EXPECT means "this role pins nothing", exactly as
# before. PIN_MODEL is the string it maps to, carried for the deny text and the
# ledger's `model_pinned`.
EXPECT="$(pin_key "$SETTINGS" "$ROLE")"
PIN_MODEL=""
[ -n "$EXPECT" ] && PIN_MODEL="$(jq -r --arg k "$EXPECT" \
  '.aiDlcModels[$k] // empty' "$SETTINGS" 2>/dev/null || true)"

REQUESTED="$(printf '%s' "$INPUT" | jq -r '.tool_input.model // empty' 2>/dev/null)"

# --- THE RENDERED DEFINITION ---------------------------------------------------
# `.claude/agents/<role>.md`, written by `scripts/ai-dlc/render-agent-definitions.sh`
# from the SAME `aiDlcRoles.<role>` entry resolved above. Three states, and they must
# stay three: BOUND (present, marked, and agreeing with settings), STALE (present and
# marked but disagreeing), ABSENT (missing, or present without the marker).
#
# THE MARKER IS THE OWNERSHIP TEST AND IT IS NOT OPTIONAL. `.claude/agents/` is a
# consumer-writable directory — a consumer may keep its own hand-written agents there,
# and one of them may share a name with an AI/DLC role. Rewriting `subagent_type` to
# select a file this distribution did not render would bind a teammate to a body nobody
# here wrote, so an UNMARKED file is left strictly alone and takes the absent branch.
#
# THE FRONTMATTER IS READ FROM THE FILE, NEVER FROM SETTINGS. `model_bound` records what
# the HARNESS will apply, and on a definition-bound dispatch that is the definition's
# `model:` line. Reading settings for that value and calling it "what the definition
# binds" is a record of INTENT compared against its own input — the tautology
# mechanism-design.md names — and it would report agreement on exactly the stale render
# this block exists to refuse.
DEF_FILE="$PROJECT_DIR/.claude/agents/$ROLE.md"
DEF_MARKER='AI/DLC GENERATED:'
DEFINITION_BOUND=false
DEFINITION_STALE=false
DEF_MODEL=""
DEF_EFFORT=""
[ -n "$ROLE" ] || DEF_FILE=/dev/null/no-role   # a role-less spawn selects no definition
if [ -r "$DEF_FILE" ] && grep -qF "$DEF_MARKER" "$DEF_FILE" 2>/dev/null; then
  # BOUNDED TO THE FRONTMATTER BLOCK, not read file-wide. The body below the closing
  # `---` is prose that names the role and could name a model in a sentence; a file-wide
  # `sed -n 's/^model: //p'` would then read a word out of a paragraph and compare it
  # against the config. `awk` exits at the closing fence so the body cannot be reached.
  DEF_MODEL="$(awk 'NR==1 && $0!="---"{exit} NR==1{next} /^---$/{exit}
                    /^model:[[:space:]]/{sub(/^model:[[:space:]]*/,""); print; exit}' \
                 "$DEF_FILE" 2>/dev/null || true)"
  DEF_EFFORT="$(awk 'NR==1 && $0!="---"{exit} NR==1{next} /^---$/{exit}
                     /^effort:[[:space:]]/{sub(/^effort:[[:space:]]*/,""); print; exit}' \
                  "$DEF_FILE" 2>/dev/null || true)"
  # AGREEMENT IS ON BOTH KEYS AND IT IS EXACT. `matches_pin`'s containment tolerance is
  # right for a REQUEST (a caller may legitimately pass a full model string carrying the
  # key) and wrong here: the renderer writes the KEY, so anything else is a render that
  # did not come from this config. An empty `DEF_EFFORT` agrees with an empty
  # `PIN_EFFORT` — the renderer omits the line for a role with no valid effort — and
  # disagrees with a configured one, which is the drift a re-render fixes.
  if [ "$DEF_MODEL" = "$EXPECT" ] && [ "$DEF_EFFORT" = "$PIN_EFFORT" ]; then
    DEFINITION_BOUND=true
  else
    DEFINITION_STALE=true
  fi
fi
# A definition that resolves NO model binds nothing the harness can select, and the
# renderer never writes one (see the PARTY PERSONAS paragraph in the header). Treating a
# model-less marked file as bindable would rewrite `subagent_type` for exactly the
# model-less party seats `/bmad-party-mode` controls, so it falls to the absent branch here too.
[ -n "$DEF_MODEL" ] || DEFINITION_BOUND=false

# THE DEFINITION CARRIER for the Rule 19(b) citation (see the block at ROLE_CONTRACT_CITED
# above). Only a BOUND definition is selected, so only a bound one can deliver the line;
# a stale or unmarked file is never read here. The body is everything below the closing
# frontmatter fence, and the match is `-x -F` on the role-specific first line, built from
# ROLE with the same format `render-agent-definitions.sh` emits it with.
#
# THE BODY READ IS THE SESSION'S SNAPSHOT, NEVER THE ON-DISK FILE. The harness loads
# `.claude/agents/` once, at process start, so a definition re-rendered mid-session is not the
# body a later spawn of this session receives. `ai-dlc-rules-floor.sh` copies the definitions
# at SessionStart `startup`/`resume` to `<state dir>/.agent-definitions/<session_id>/`; the
# carrier is credited only when that copy carries the role line AND its embedded ROLE-CONTRACT
# region equals the installed role file line for line. One awk reads both files. A missing
# snapshot (a session older than the snapshot step, a `/clear`, a bad session id), a stale
# region or a body without the line credits nothing here, and THE CITATION INJECTION below
# carries the line in the prompt instead: the dispatch is never refused for it. An escalated
# role's snapshot also embeds its BASE role file in a second region, which this awk does not
# judge: THE BASE-CURRENCY LINE below does.
#
# A FOREIGN BODY IS REFUSED, NOT PATCHED. A body (the snapshot, else the on-disk file when no
# snapshot exists) whose Rule 19(b) line or ROLE-CONTRACT BEGIN marker names ANOTHER role file,
# or whose region equals another installed role file line for line, would put role X's contract
# into a role-Y teammate whatever the prompt says. The awk exits 3 for it; no line is injected,
# the dispatch stays uncited, and THE CITATION DENY refuses it with its re-render remedy. The
# other installed role files are read only when the region differs from this role's own.
#
# LINES ARE COMPARED AS BYTES, here and at THE BASE-CURRENCY LINE below: under LC_ALL=C, because a
# UTF-8 locale calls two different lines equal when they collate alike, and with `""` operands where
# both sides were read from a file, because awk compares two numeric-looking lines as numbers.
#
# MENTION-ONLY: dg_mention_only <role>, the prompt on stdin, exits 0 when the prompt names this
# role's path and orders no Read of it. The text is read with every whitespace run collapsed to one
# space, and a sentence ends at `.`, `!` or `?` followed by a space or the end. It is NOT mention-only
# when a sentence containing `team-roles/<role>.md` has the word `read` in any case, or the sentence
# after one starts with `Read it`; nor when the identity is ambiguous: a second `team-roles/<x>.md`
# role, a `Your operating contract is` sentence whose first `.md` path is another file, or a `role: `
# line (THE ROLE LINE grammar) naming another role. The caller adds the `subagent_type` test. The
# standing line itself is recognised in the shell, so the usual cited prompt costs no fork.
dg_mention_only() {
  ( LC_ALL=C awk -v role="$1" '
    /^[ \t]*(```|~~~)/ { fence = !fence }
    !fence && /^role: [a-z][a-z-]*[ \t\r]*$/ { v = substr($0, 7); sub(/[ \t\r]+$/, "", v); if (v != role) no = 1 }
    { s = s " " $0 }
    END {
      if (no) exit 1
      path = "team-roles/" role ".md"; std = "Your operating contract is "
      gsub(/[ \t\r\f\v]+/, " ", s); sub(/^ /, "", s)
      gsub(/[.!?] /, "&\n", s)
      n = split(s, S, "\n")
      for (i = 1; i <= n; i++) {
        if (named && index(S[i], "Read it") == 1) exit 1
        named = 0
        t = S[i]
        while (match(t, /team-roles\/[a-z][a-z-]*\.md/)) {
          if (substr(t, RSTART, RLENGTH) != path) exit 1
          named = 1; t = substr(t, RSTART + RLENGTH)
        }
        if (named) { seen = 1; if ((" " tolower(S[i]) " ") ~ /[^a-z0-9_]read[^a-z0-9_]/) exit 1 }
        t = S[i]
        while ((k = index(t, std)) > 0) {
          t = substr(t, k + length(std))
          if (match(t, /[A-Za-z0-9_.\/-]+\.md/)) {
            f = substr(t, RSTART, RLENGTH)
            if (length(f) < length(path) || substr(f, length(f) - length(path) + 1) != path) exit 1
          }
        }
      }
      exit !seen
    }' ) 2>/dev/null
}
DG_INJECT_TI=""
_dg_base=""   # the base role of an escalated role, else empty
case "$ROLE" in ?*-escalated) _dg_base="${ROLE%-escalated}" ;; esac
_dg_mention=false
if [ "$DEFINITION_BOUND" = true ] && [ "$CONTRACT_VIA" = prompt ] && [ "$ROLE_FILE_READABLE" = true ]; then
  case "$PROMPT" in
    *"Your operating contract is \`.claude/team-roles/${ROLE}.md\`. Read it"*) ;;
    *) if dg_mention_only "$ROLE" <<<"$PROMPT"; then
         _dg_st="$(printf '%s' "$INPUT" | jq -r '.tool_input.subagent_type // empty' 2>/dev/null)" || _dg_st="?"
         case "$_dg_st" in ''|"$ROLE") _dg_mention=true ;; esac
       fi ;;
  esac
fi
_dg_sid=""; _dg_snap=""; _dg_have_snap=false
if [ "$DEFINITION_BOUND" = true ] && { [ "$ROLE_CONTRACT_CITED" = false ] || [ -n "$_dg_base" ] || [ "$_dg_mention" = true ]; }; then
  _dg_sid="$(printf '%s' "$INPUT" | jq -r '.session_id // empty' 2>/dev/null || true)"
  case "$_dg_sid" in ''|*[!A-Za-z0-9_-]*) _dg_sid="" ;; esac
  _dg_snap="${PROJECT_DIR}/_bmad-output/.agent-definitions/${_dg_sid:-/nonexistent}/$ROLE.md"
  if [ -n "$_dg_sid" ] && [ -r "$_dg_snap" ]; then _dg_have_snap=true; fi
fi
if [ "$DEFINITION_BOUND" = true ] && { [ "$ROLE_CONTRACT_CITED" = false ] || [ "$_dg_mention" = true ]; }; then
  _dg_line="$(printf 'Your operating contract is `.claude/team-roles/%s.md`. Read it and follow it as your' "$ROLE")"
  _dg_src="$DEF_FILE"
  [ "$_dg_have_snap" = false ] || _dg_src="$_dg_snap"
  _dg_others=""
  for _dg_o in "$ROLES_DIR"/*.md; do
    [ -f "$_dg_o" ] && [ "$_dg_o" != "$ROLE_FILE" ] && _dg_others="${_dg_others}${_dg_o}
"
  done
  _dg_rc=1
  if [ -r "$ROLE_FILE" ]; then
    DG_OTHERS="$_dg_others" LC_ALL=C awk -v rf="$ROLE_FILE" -v want="$_dg_line" -v role="$ROLE" '
          BEGIN { n = 0; while ((r = (getline l < rf)) > 0) R[++n] = l; if (r < 0) bad = 1
                  pre = "Your operating contract is `.claude/team-roles/"; suf = ".md`. Read it and follow it as your"
                  beg = "<!-- ROLE-CONTRACT BEGIN .claude/team-roles/" }
          NR == 1 { if ($0 != "---") bad = 1; next }
          !body { if ($0 == "---") body = 1; next }
          inr == 1 && $0 == "<!-- ROLE-CONTRACT END -->" { inr = 2; next }
          inr == 1 { m++; G[m] = $0; if (m > n || ($0 "") != (R[m] "")) bad = 1; next }
          $0 == want { cited = 1; next }
          index($0, pre) == 1 && substr($0, length($0) - length(suf) + 1) == suf { foreign = 1 }
          inr == 0 && index($0, beg) == 1 { inr = 1; if ($0 != beg role ".md -->") foreign = 1 }
          END {
            if (foreign) exit 3
            if (inr == 2 && (bad || m != n)) {
              k = split(ENVIRON["DG_OTHERS"], O, "\n")
              for (i = 1; i <= k; i++) {
                if (O[i] == "") continue
                j = 0; same = 1
                while ((r = (getline l < O[i])) > 0) { j++; if (j > m || (l "") != (G[j] "")) { same = 0; break } }
                close(O[i])
                if (r < 0) same = 0
                if (same && j == m) exit 3
              }
            }
            exit (bad || !cited || inr != 2 || m != n) ? 1 : 0
          }' "$_dg_src" 2>/dev/null
    _dg_rc=$?
  fi
  if [ "$_dg_rc" = 0 ] && [ "$_dg_have_snap" = true ]; then
    # A MENTION-ONLY prompt stays cited via the prompt: the current definition carries the order.
    [ "$_dg_mention" = true ] || CONTRACT_VIA=definition
    ROLE_CONTRACT_CITED=true
  elif [ "$_dg_rc" = 3 ]; then
    :   # A FOREIGN BODY: an uncited one stays uncited, so THE CITATION DENY decides.
  elif [ "$ROLE_FILE_READABLE" = true ]; then
    # THE CITATION INJECTION. The selected definition is not a current carrier for this session,
    # so the standing Rule 19(b) line is put at the head of the prompt, where the prompt carrier
    # reads it. Built HERE, before the ledger row, so an uncited dispatch reads cited=true only for
    # a prompt that was amended; a jq failure leaves it uncited and the deny below decides. A
    # MENTION-ONLY prompt was cited already, so a jq failure leaves it as sent.
    DG_INJECT_TI="$(printf '%s' "$INPUT" | jq -c --arg l "Your operating contract is \`.claude/team-roles/${ROLE}.md\`. Read it and follow it as your FIRST action before any other work, reading it with native Read in consecutive \`offset\`/\`limit\` chunks of at most 16 KB covering the whole file, never \`ctx_*\`." \
      '.tool_input | .prompt = ($l + "\n\n" + (.prompt // ""))' 2>/dev/null || true)"
    case "$DG_INJECT_TI" in
      *"
"*) DG_INJECT_TI="" ;;
      '{'*'}') ROLE_CONTRACT_CITED=true; CONTRACT_VIA=prompt ;;
      *) DG_INJECT_TI="" ;;
    esac
  fi
fi

# THE BASE-CURRENCY LINE. An escalated role's file orders a Read of its base role file unless the
# prompt opens with `base-contract-current: <r>`, so the line is written only for a copy PROVEN
# current, and its absence always means Read: this session's snapshot must hold exactly one region
# for the base, equal to the installed base file line for line. It is asked whatever
# ROLE_CONTRACT_CITED says, because a prompt that only mentions the role path is cited too, and never
# of the on-disk definition. The comparison is on BYTES, as above.
#
# ONLY THE GUARD WRITES THE LINE: one the prompt already carries is removed first, for an escalated
# role or `subagent_type`, bound or not. A carried line is one with no ASCII letter or digit before
# the key, so a backticked, quoted (`> `), bold or indented copy goes too, with the blank (or bare `>`)
# line after it; a mention inside a sentence stays.
# LIMIT: a sentence with only non-Latin text before the key counts as decoration and loses its line.
# The line never contains the role-file directory, whose first
# mention in a prompt is read as the role. DG_BASE_TI is the amended tool_input, built on top of
# DG_INJECT_TI, and empty when nothing changed or jq failed.
DG_BASE_TI=""; DG_BASE_CURRENT=false; _dg_strip=false
if [ -n "$_dg_base" ] && [ "$DEFINITION_BOUND" = true ] && [ "$ROLE_FILE_READABLE" = true ] && [ "$_dg_have_snap" = true ]; then
  LC_ALL=C awk -v bf="$ROLES_DIR/$_dg_base.md" -v beg="<!-- ROLE-CONTRACT BEGIN .claude/team-roles/$_dg_base.md -->" -v en="<!-- ROLE-CONTRACT END -->" '
    BEGIN { while ((x = (getline l < bf)) > 0) B[++n] = l; if (x < 0 || n == 0) bad = 1 }
    k && k <= n { if (($0 "") != (B[k] "")) bad = 1; k++; if ($0 == beg) c++; next }
    k { if ($0 == en) ok = 1; else bad = 1; k = 0 }
    $0 == beg { c++; k = 1 }
    END { exit !(ok && !bad && c == 1 && !k) }' "$_dg_snap" 2>/dev/null && DG_BASE_CURRENT=true
fi
case "$PROMPT" in
  *base-contract-current:*)
    _dg_strip=true
    [ -n "$_dg_base" ] || case "$(printf '%s' "$INPUT" | jq -r '.tool_input.subagent_type // empty' 2>/dev/null)" in
      *-escalated) ;; *) _dg_strip=false ;; esac ;;
esac
if [ "$DG_BASE_CURRENT" = true ] || [ "$_dg_strip" = true ]; then
  _dg_tok=""; [ "$DG_BASE_CURRENT" = false ] || _dg_tok="base-contract-current: $_dg_base"
  DG_BASE_TI="$(printf '%s' "${DG_INJECT_TI:-$INPUT}" | jq -c --arg t "$_dg_tok" '
    (if has("tool_input") then .tool_input else . end)
    | (.prompt // "") as $p
    | ($p | split("\n") | reduce .[] as $l ({o: [], d: false};
        if ($l | test("^[^A-Za-z0-9]*base-contract-current:")) then .d = true
        elif .d and ($l | test("^[ \t\r>]*$")) then .d = false
        else .o += [$l] | .d = false end) | .o | join("\n")) as $q
    | (if $t == "" then $q else $t + "\n\n" + $q end) as $n
    | if $n == $p then empty else .prompt = $n end' 2>/dev/null || true)"
  case "$DG_BASE_TI" in
    *"
"*) DG_BASE_TI="" ;;
    '{'*'}') ;;
    *) DG_BASE_TI="" ;;
  esac
  [ -n "$DG_BASE_TI" ] || DG_BASE_CURRENT=false
fi

# TWO THINGS CAN NEED SETTING, and a role may need either, both, or neither.
#
# MODEL is bound as the Agent tool's `model` parameter. Unresolvable config — no
# `aiDlcRoles` entry, no `model` in it, or a key absent from `aiDlcModels` — leaves it
# unbound rather than guessing. A party persona's (cis/sm/tea/ux) model is optional, so a
# missing model is a normal state, not an error; a persona that sets one is bound here.
NEEDS_MODEL=false
if [ -n "$EXPECT" ] && ! matches_pin "$REQUESTED"; then
  NEEDS_MODEL=true
fi

# ON A DEFINITION-BOUND DISPATCH THE MODEL PARAM IS DELETED RATHER THAN SET, so this flag
# is cleared: the two paths are mutually exclusive by construction rather than by the
# order of two `if`s further down. The definition already carries the model — that is
# what agreement with settings was checked for — and an explicit param would OUTRANK it,
# leaving a teammate's model with two live sources again.
NEEDS_TYPE=false
if [ "$DEFINITION_BOUND" = true ]; then
  NEEDS_MODEL=false
  # IDEMPOTENCE, THE SAME DISCIPLINE THE EFFORT DEDUPE BELOW KEEPS. A dispatch that
  # already names the role as its `subagent_type` and carries neither `name` nor `model`
  # needs nothing rewritten, and emitting on it would change the approval posture of a
  # call the guard has nothing to correct. All three conditions are read, not just the
  # type: a correct type beside a surviving `name` is exactly the dispatch that routes to
  # the teammate runner and loses its effort.
  _dg_type="$(printf '%s' "$INPUT" | jq -r '.tool_input.subagent_type // empty' 2>/dev/null || true)"
  _dg_hasname="$(printf '%s' "$INPUT" | jq -r 'if (.tool_input | has("name")) then "y" else "n" end' 2>/dev/null || true)"
  _dg_hasmodel="$(printf '%s' "$INPUT" | jq -r 'if (.tool_input | has("model")) then "y" else "n" end' 2>/dev/null || true)"
  if [ "$_dg_type" != "$ROLE" ] || [ "$_dg_hasname" = y ] || [ "$_dg_hasmodel" = y ]; then
    NEEDS_TYPE=true
  fi
fi

# EFFORT IS NOT A TRIGGER, BECAUSE THE GUARD HAS NOTHING TO SET FOR IT. The rendered
# `.claude/agents/<role>.md` definition's `effort:` key is the only thing that reaches a
# teammate's effort level, and the branch above already fires on it: `NEEDS_TYPE` is what
# selects that definition. A configured effort therefore adds no third trigger. A dispatch
# whose role pins an effort and whose definition is absent or stale needs no correction that
# this guard can make -- the remedy is running the renderer, which the diagnostics below name.
#
# THE PROMPT IS NOT A CHANNEL. A sentence appended here was read by nothing: no parameter
# carries it, no transcript records it as an effort, and `validate-spawn-ledger.sh` resolves
# a teammate's actual level from that teammate's own transcript. Appending one made EVERY
# dispatch with a configured effort a correcting dispatch, including a definition-bound one
# the harness had already bound -- so the guard emitted `allow` on calls it had nothing to
# correct, which is the posture change the idempotence discipline above exists to prevent.

# --- SPAWN LEDGER --------------------------------------------------------------
# PURE INSTRUMENTATION, written at DISPATCH time. Nothing below bounds, denies or
# warns; the decision logic is unchanged and follows.
#
# WHY HERE AND NOT AT COMPLETION. Check 22 verifies that every teammate spawn
# carried a role-matched model and a Rule 19(b) contract citation. It had no
# machine record to read, so it read a table the LEAD hand-wrote about its own
# conduct, and both failure modes duly appeared on the reference consumer at
# S298:
#
#   1. `subagent-context.jsonl` DOES record a role, and it is wrong. That field
#      is `head -1` of every `team-roles/*.md` match in the first 256 KB of the
#      subagent transcript — a window that contains injected core prose naming
#      `team-roles/adversary.md` (SKILL.md:164 among others), so the first match
#      wins and it is rarely the dispatched role. Measured over 997 rows: 478
#      `adversary`, 412 null, 94 `remediator`, 8 `code-reviewer`, 5 `qa`, and
#      ZERO for protected-path-editor, dev, analyst, pm, tea, ux, sm or
#      gate-adjudicator despite documented spawns of all of them.
#   2. A teammate STOPPED mid-flight leaves no record at all, because the probe
#      writes on SubagentStop. `gate-adjudicator-s298-impl-3` ran, was stopped at
#      a handoff, and its absence from the spawn table was itself a Check 22 FAIL.
#
# Writing at dispatch fixes both by construction: the role is the one the guard
# BOUND (not a guess from a transcript), the model is the value that will
# actually be used (not a self-report), and the row exists before the teammate
# can be killed. `model_bound` is the operative field — `model_requested` is kept
# beside it precisely so a corrected dispatch stays visible as a correction.
#
# FAIL-OPEN, ABSOLUTELY. Every failure path is swallowed: an unwritable state dir,
# absent jq, a read-only checkout. A dispatch must never be blocked by
# bookkeeping, and this hook's whole posture is positive-match-only.
SPAWN_STATE_DIR="${PROJECT_DIR}/_bmad-output"
SPAWN_LEDGER="${SPAWN_STATE_DIR}/spawn-ledger.jsonl"
SPAWN_SNAPSHOT="${SPAWN_STATE_DIR}/pipeline-snapshot.md"

# What the dispatch will actually run on: the pin's tier when the guard is about
# to correct it, otherwise whatever was requested. `inherit` names the documented
# no-param case (the Agent tool inherits, and the record cannot say what that
# resolved to) so the field is never silently empty.
#
# ON A DEFINITION-BOUND DISPATCH THE ANSWER COMES FROM THE DEFINITION FILE, because that
# is what the harness reads. The guard deletes the `model` param on that path, so the
# value the tool call carries is not the value that runs; recording `EXPECT` here would
# be recording what the config SAYS rather than what the file the harness selects
# DECLARES, and those diverge on exactly the stale render the branch above refuses.
if [ "$DEFINITION_BOUND" = true ]; then
  SPAWN_BOUND="$DEF_MODEL"
elif [ -n "$EXPECT" ] && ! matches_pin "$REQUESTED"; then
  SPAWN_BOUND="$EXPECT"
elif [ -n "$REQUESTED" ]; then
  SPAWN_BOUND="$REQUESTED"
else
  SPAWN_BOUND="inherit"
fi

# THE EFFORT FIELD MIRRORS `model_bound`: it records what the harness is asked to APPLY,
# never what the config says. Only a DEFINITION-BOUND dispatch binds an effort at all — the
# harness reads `effort:` out of `.claude/agents/<role>.md`, which is the file the rewrite
# above selects — so the value is the DEFINITION's, for `SPAWN_BOUND`'s reason: the config is
# what the render was checked AGAINST, and a record of the input compared against itself is
# the tautology mechanism-design.md names.
#
# ON EVERY OTHER PATH IT IS NULL, AND THAT IS THE FIELD'S WHOLE CONTENT. Nothing reaches such
# a dispatch's effort at all: the Agent tool has no effort parameter, no definition is
# selected, and the teammate runs at the effort its session resolved. Recording the configured
# level there would state that an effort was bound when none was, which is the reading
# `validate-spawn-ledger.sh`'s effort arm now rests on.
SPAWN_EFFORT=""
if [ "$DEFINITION_BOUND" = true ]; then
  SPAWN_EFFORT="$DEF_EFFORT"
fi

SPAWN_NAME="$(printf '%s' "$INPUT" | jq -r '.tool_input.name // .tool_input.subagent_type // empty' 2>/dev/null || true)"

# THE JOIN KEY BETWEEN THIS ROW AND THE TELEMETRY THE PROBE WRITES, and it is the reason
# Check 22's effort arm can exist at all. The probe runs at SubagentStop and sees an
# `agent_id` this hook cannot know at PreToolUse; this hook sees a `name` the probe's
# population is about to stop carrying, because a definition-bound dispatch has its
# `name` deleted below. Every other candidate key is ORDERED and the two events are not:
# the ledger is written in DISPATCH order and SubagentStop fires in COMPLETION order, so
# a join on (role, latest-unmatched-timestamp) mis-pairs two same-role spawns that finish
# out of order — and because they share an expected effort, the arm PASSES on the wrong
# pairing and reports agreement it never established.
#
# MEASURED, CC 2.1.269, two same-definition spawns dispatched in one block, driven both
# ways round: `tool_use_id` here equals `toolUseId` in the harness's own
# `agent-<id>.meta.json`, 4 of 4 pairings correct across a reverse-completion pair and a
# forward-completion pair, verified by CONTENT (the agent whose transcript ran the seeded
# `sleep` joined to the dispatch whose prompt asked for it). The order-keyed join scored
# 2 of 4 on the same two runs — right on one ordering, wrong on the other, which is
# exactly the shape that reads as working.
#
# ITS ABSENCE IS THE NAMED CASE, NOT A GAP, AND THE TWO CLASSES ARE CLEANLY SEPARABLE.
# Censused over the harness's own `agent-*.meta.json` corpus: `toolUseId` is absent from
# every named in-process teammate, which carries `teamName` instead, and present on unnamed
# spawns with a handful of ad-hoc `general-purpose` exceptions that carry neither -- none of
# them a role-bound dispatch. Deleting `name` is therefore what MAKES this key resolvable,
# and the two halves of this release are one change. The census with its exceptions is in
# the 0.557.0 CHANGELOG entry, which dates it; a figure quoted here would decay silently.
SPAWN_TUI="$(printf '%s' "$INPUT" | jq -r '.tool_use_id // empty' 2>/dev/null || true)"

# THE SHARD LINE, parsed per the grammar in the CONTRACT header. The prompt goes in on a PIPE,
# never as an argument: a long brief in argv can fail the one `jq -nc` below and lose the whole
# row, which would cost every other field for the sake of this one. Only the short canonical
# result reaches jq. Any failure here is an empty SPAWN_SHARD, recorded as null, and the
# dispatch proceeds exactly as before.
#
# AN INVENTED EXCEPTION IS RECORDED AS ITSELF, NEVER AS NULL. Any value beginning `none` whose
# FIRST parenthesised group is not one of the four exceptions -- `none (5)`, `none (serial
# cross-file repair: ...)`, `none -- serial because ...` -- records `invalid-exception`, and the
# lead text rides beside it as `shard_raw` (blank runs collapsed, first 160 bytes) so Check 22
# can print what was claimed. One such line wins over every other line in the brief: a second,
# valid line must not launder the first back to null. Text AFTER a valid first group is the
# brief continuing, not part of the value: `none (serial-document). Files you may edit...`
# records `none (4)`. Two lines out: the value, then the raw text when the value is invalid.
# THE KEY AND THE `none` TOKEN ARE CASE-FOLDED, AND A `none` VALUE IS UNWRAPPED FIRST, because
# each of `SHARD:`, `Shard: None (...)` and `shard: **none (...)**` otherwise misses the parse and
# records null -- an invented exception laundered to the omitted-line state. The unwrap strips
# a run of `*`, `_`, backticks and straight double quotes from both ends of the value, and is
# applied only when what remains begins with `none`, so an ordinal part key keeps its text.
#
# THE GATE-PLAN LINE RIDES THIS SAME AWK, so a dispatch that carries none pays no fork for it. A
# line, after leading blanks and an optional `-`/`*` list marker, whose key is `gate-plan:`
# (case-folded, emphasis around the key stripped), outside any fence. Its value is the first
# blank-separated token with `*`, backtick and `"` wrappers and trailing `.,;:)` removed; `_` is
# never stripped, because the plan path itself begins `_bmad-output/`. Exactly one such line
# prints `<US><value>` as the FIRST output line (US is octal 037, which no shard value can carry);
# two or more print a bare `<US>`, read as no line at all. The shell strips that first line by
# parameter expansion before the shard split below, so SPAWN_SHARD_OUT reaches it unchanged.
#
# THE STORY LINE RIDES IT TOO, for the gate-plan subject test below. A line read the same way
# whose key is `story:` and whose value is non-empty sets DG_STORY: the awk prints a bare RS
# (octal 036) as the very first output line, ahead of the gate-plan line, and the shell strips it
# by parameter expansion, so a dispatch that carries no story line pays nothing for it.
SPAWN_SHARD_OUT="$(printf '%s\n' "$PROMPT_X" | LC_ALL=C awk '
  function fold(s) { return tolower(s) }
  /^[ \t]*(```|~~~)/ { fence = !fence; next }
  fence { next }
  {
    gl = $0
    sub(/^[ \t]*([-*][ \t]+)?/, "", gl)
    if (match(fold(gl), /^[*_`]*story[*_`]*:/)) {
      sv = substr(gl, RLENGTH + 1); gsub(/[*_` \t]/, "", sv)
      if (sv != "") story = 1
      next
    }
    if (match(fold(gl), /^[*_`]*gate-plan[*_`]*:/)) {
      gv = substr(gl, RLENGTH + 1)
      sub(/^[*` \t]+/, "", gv); sub(/[ \t].*$/, "", gv)
      sub(/^[*`"]+/, "", gv); sub(/[*`".,;:)]+$/, "", gv)
      gpn++; gp = gv
      next
    }
  }
  END { if (story) printf "\036\n" }
  END { if (gpn == 1 && gp != "") printf "\037%s\n", gp; else if (gpn > 1) printf "\037\n" }
  {
    line = $0
    sub(/^[ \t]*([-*][ \t]+)?/, "", line)
    if (match(fold(line), /^[*_`]*shard[*_`]*:/)) line = "shard:" substr(line, RLENGTH + 1)
    if (line !~ /^[*_`]*shard[*_`]*:/) next
    keys++
    sub(/^[*_`]*shard[*_`]*:[*_`]*[ \t]*/, "", line)
    sub(/[ \t]+$/, "", line)
    val = ""
    gsub(/[ \t]+/, " ", line)
    v = line; sub(/^[*_`"]+/, "", v); sub(/[*_`"]+$/, "", v)
    if (fold(v) ~ /^none/) line = "none" substr(v, 5)
    if (line ~ /^[0-9]+\/[0-9]+ [^ ]/) {
      pos = index(line, " "); k = substr(line, pos + 1); split(substr(line, 1, pos - 1), f, "/")
      i = f[1] + 0; n = f[2] + 0
      if (i >= 1 && n >= 1 && i <= n) val = i "/" n " " k
    } else if (line ~ /^cross\/[0-9]+ [^ ]/) {
      pos = index(line, " "); k = substr(line, pos + 1); n = substr(line, 7, pos - 7) + 0
      if (n >= 1) val = "cross/" n " " k
    } else if (line ~ /^none/) {
      e = ""
      if (match(line, /^none ?\([^)]*\)/)) {
        e = substr(line, RSTART, RLENGTH); sub(/^none ?\( ?/, "", e); sub(/ ?\)$/, "", e)
      }
      if (e == "1" || e == "data-dependency") val = "none (1)"
      else if (e == "2" || e == "pass-repair-pass") val = "none (2)"
      else if (e == "3" || e == "authoring-chain") val = "none (3)"
      else if (e == "4" || e == "serial-document" || e == "one-file") val = "none (4)"
      if (val == "" && bad == 0) { bad = 1; raw = substr(line, 1, 160) }
    }
    if (val != "") { good++; out = val }
  }
  END { if (bad) { print "invalid-exception"; print raw } else if (keys == 1 && good == 1) print out }
' 2>/dev/null || true)"
DG_GP=""
DG_GP_MULTI=false
DG_STORY=false
DG_US=$'\037'
case "$SPAWN_SHARD_OUT" in
  $'\036'*)
    DG_STORY=true
    case "$SPAWN_SHARD_OUT" in
      *$'\n'*) SPAWN_SHARD_OUT="${SPAWN_SHARD_OUT#*$'\n'}" ;;
      *) SPAWN_SHARD_OUT="" ;;
    esac ;;
esac
case "$SPAWN_SHARD_OUT" in
  "$DG_US"*)
    DG_GP="${SPAWN_SHARD_OUT%%$'\n'*}"; DG_GP="${DG_GP#"$DG_US"}"
    [ -n "$DG_GP" ] || DG_GP_MULTI=true
    case "$SPAWN_SHARD_OUT" in
      *$'\n'*) SPAWN_SHARD_OUT="${SPAWN_SHARD_OUT#*$'\n'}" ;;
      *) SPAWN_SHARD_OUT="" ;;
    esac ;;
esac
SPAWN_SHARD="$(printf '%s\n' "$SPAWN_SHARD_OUT" | sed -n 1p)"
SPAWN_SHARD_RAW=""
[ "$SPAWN_SHARD" = "invalid-exception" ] && SPAWN_SHARD_RAW="$(printf '%s\n' "$SPAWN_SHARD_OUT" | sed -n 2p)"

# THE REMEDIATES LINE. A re-dispatch that repairs an earlier Check 22 violation of class (i) or
# (ii) names that row on one brief line, `remediates: <key>`, with <key> the violating row's
# tool_use_id (or its dispatch name when that differs from its role). Read with THE SHARD LINE's
# anchoring: a line, after leading blanks and an optional `-`/`*` list marker, whose key is
# `remediates:` (case-folded, emphasis around the key stripped); a line inside a ``` or ~~~ fence
# is not read, so pasted output cannot name a row. The key is the first blank-separated token of
# the value with `*_`"` wrappers and trailing `.,;:)` removed. Exactly one such line records the
# key as `remediates`; two or more record `remediates_invalid: "multiple"`, because one dispatch
# remediates exactly one row and the validator refuses an R naming two; none records no field.
# This is a record of INTENT written from the brief: validate-spawn-ledger.sh decides whether the
# row is a remedy (it must have RUN, have the named row's role, and be clean on its class).
# Two lines out: `ok <key>`, `multiple`, or nothing. Any failure here is nothing, never a deny.
SPAWN_REM_OUT="$(printf '%s\n' "$PROMPT_X" | LC_ALL=C awk '
  /^[ \t]*(```|~~~)/ { fence = !fence; next }
  fence { next }
  {
    line = $0
    sub(/^[ \t]*([-*][ \t]+)?/, "", line)
    if (!match(tolower(line), /^[*_`]*remediates[*_`]*:/)) next
    n++
    v = substr(line, RLENGTH + 1)
    sub(/^[*_` \t]+/, "", v)
    sub(/[ \t].*$/, "", v)
    sub(/^[*_`"]+/, "", v); sub(/[*_`".,;:)]+$/, "", v)
    key = v
  }
  END { if (n > 1) print "multiple"; else if (n == 1 && key != "") print "ok " key }
' 2>/dev/null || true)"
SPAWN_REMEDIATES=""
SPAWN_REMEDIATES_INVALID=""
case "$SPAWN_REM_OUT" in
  multiple) SPAWN_REMEDIATES_INVALID=multiple ;;
  "ok "?*) SPAWN_REMEDIATES="${SPAWN_REM_OUT#ok }" ;;
esac

# THE DELETED NAME IS RECORDED, NEVER MERELY DROPPED. A lead reading the ledger back sees
# `name` as the dispatch's identity across every sprint of history; a definition-bound row
# whose name simply vanished would read as an unnamed dispatch rather than as a named one
# the guard un-named. It is recorded only when the deletion actually happens, so the field
# is a record of an ACT and not of an intention — a row carrying it is a row where
# `subagent_type` was rewritten.
SPAWN_NAME_STRIPPED=""
if [ "$DEFINITION_BOUND" = true ]; then
  SPAWN_NAME_STRIPPED="$(printf '%s' "$INPUT" | jq -r '.tool_input.name // empty' 2>/dev/null || true)"
fi
# THE DECORATION IS NOT PART OF THE FIELD. This read used to require the field
# name wrapped in emphasis markers; the snapshot's writer emits the plain
# `- sprint_id: N` whenever nothing re-emphasises it, and the two forms alternate
# across sprints with no schema mandating either. The emphasised spelling is
# deliberately not written out anywhere in this file: the consumer-side receipt
# for this defect greps this path for it, so quoting it in a comment would report
# a shipped fix as unshipped.
# A reader that spells one of the two forms resolves EMPTY on
# the other, and an empty resolve is written to the ledger as `"sprint":null` --
# silently, because every arm here is `2>/dev/null || true`. Check 22 then reports
# PRE-LEDGER on a sprint whose rows are all present and correctly named.
# Measured over 2066 real snapshot revisions: the bold-only spelling resolved
# nothing on 195 of them where this one resolves a real sprint, and loses none
# that it found (0 LOST, 0 differing values). `[*]*` matches the decoration run
# rather than enumerating its spellings, so a future drift to any other emphasis
# cannot reproduce this. The digit class stays: `TBD`, `none` and `S270` are the
# schema saying no sprint is assigned, and null is the right answer for those.
# The identical read lives in ai-dlc-subagent-probe.sh and ai-dlc-context-sensor.sh
# and I104 fails the push if the three ever diverge again.
SPAWN_SPRINT="$(sed -n 's/^- *[*]*sprint_id:[*]* *\([0-9][0-9]*\).*/\1/p' "$SPAWN_SNAPSHOT" 2>/dev/null | head -1 || true)"
# `model_pinned` carries the RESOLVED string so the ledger stays as informative
# as it was when the role file held the string itself; `tier_pinned` carries the
# key. Both fields keep their names — Check 22 reads neither, but a renamed field
# would silently orphan any consumer report that does.
SPAWN_PINS="$PIN_MODEL"

# --- THE TWO DENY ARMS (see THE TWO DENY ARMS in the CONTRACT header) ----------
# Placed BEFORE the ledger append, so a REFUSED dispatch leaves NO row. Two readers score a row
# as a dispatch that ran: ai-dlc-gate-remediation-guard.sh binds a verdict stem to any
# `gate-adjudicator` row inside the nonce window (`bound-dispatch`), so a phantom row from a
# refused adjudicator could bind a verdict no adjudicator wrote; and validate-spawn-ledger.sh
# judges every row of the sprint, so a refused re-send would add a Check 22 violation for a
# spawn that never existed. Every variable the arms read (ROLE, ROLES_DIR, SPAWN_LEDGER,
# SPAWN_STATE_DIR, SPAWN_SPRINT, INPUT) is bound above this line. Arm 2 therefore reads the
# ledger WITHOUT this dispatch's own row, which is the right population: the adjudicator being
# dispatched is not a spawn its own gate judges. Placed BEFORE the role-file and no-correction
# exits, because neither arm depends on whether the model needs binding.
#
# `dg_deny` emits `deny` and NO `updatedInput`. If jq cannot build the decision the hook
# prints nothing and exits 0: a deny that cannot be expressed fails open.
dg_deny() {
  jq -n --arg reason "$1" '{
    hookSpecificOutput: {
      hookEventName: "PreToolUse",
      permissionDecision: "deny",
      permissionDecisionReason: $reason
    }
  }' 2>/dev/null
  exit 0
}

# ARM 1 -- CAP RE-SEND. Measured on the reference consumer's nine lead sessions that carry
# the cap rejection (279 rejected `Agent` calls, 233 same-description re-sends, every one of
# them role-bound, so this arm is reachable after the `[ -n "$ROLE" ]` exit above): this
# predicate holds 3 re-sends, all 3 of which the harness rejected AGAIN, and 0 that it
# launched. The previous key, "a beat returned a DELIVERED line", would have held 226 of which
# 142 launched -- a deny set two-thirds wrong. 83 re-sends that were rejected again are NOT
# held, because a launch or an agent notification sat between the two attempts; that is the
# cost of releasing on an observable exit rather than guessing at the cap's occupancy.
#
# THE TAIL. A bounded tail is read, as ai-dlc-context-sensor.sh reads one. The first line of a
# `tail -c` is usually a fragment; `fromjson?` drops it rather than a `sed 1d` that would also
# drop a whole first line when the file is shorter than the window. Measured: the 1 MB window
# and the whole file give identical hold sets on all nine sessions. A tool_use that scrolled
# out of the window while its rejection is still inside it has no description to key on and is
# not held -- the window can only ever RELEASE, never invent a hold. The `grep -F` gate keeps
# the jq pass off every session whose tail carries no cap text at all; once the text is in the
# tail, every lead dispatch pays the jq pass until it scrolls out.
#
# TOOL_RESULT RECORDS ONLY. A rejection is a `tool_result` with `is_error: true` whose text
# carries the cap message, answering a tool_use this window saw as `Agent`/`Task`. A brief that
# quotes the message, a Bash command that greps for it and its output are all invisible here,
# because none of them is a tool_result to an Agent/Task call. The `grep -F` gate is only a
# fast path and decides nothing.
DG_AGENT_ID="$(printf '%s' "$INPUT" | jq -r '.agent_id // empty' 2>/dev/null || true)"
DG_TRANSCRIPT="$(printf '%s' "$INPUT" | jq -r '.transcript_path // empty' 2>/dev/null || true)"
DG_DESC="$(printf '%s' "$INPUT" | jq -r '.tool_input.description // empty' 2>/dev/null || true)"
DG_CAP_TEXT='Concurrent subagent limit reached'
DG_HELD=""
if [ -z "$DG_AGENT_ID" ] && [ -n "$DG_DESC" ] && [ -n "$DG_TRANSCRIPT" ] && [ -r "$DG_TRANSCRIPT" ]; then
  DG_HELD="$(dg_hold_compute "$DG_TRANSCRIPT" "$DG_DESC" 0 0)"
fi
if [ "$DG_HELD" = held ]; then
  dg_deny "AI/DLC dispatch guard: refused a re-send. An \`Agent\` call with description \"${DG_DESC}\" was rejected by the concurrency cap (\"Concurrent subagent limit reached ... Do not retry\"), and no agent of this session has exited since: this transcript holds no agent task-notification and no non-error Agent/Task result after that rejection, so no slot has freed. Rule 28: \"Hold the rejected set, and re-dispatch exactly that set only after an agent of this session has exited since the rejection -- never in the next message.\" Arm one bounded-join beat over the launched agents' paths and re-dispatch this spawn after the next agent task-notification."
fi

# ARM 2 -- ADJUDICATOR WAIVER. Only a `gate-adjudicator` dispatch, only with a resolved sprint
# (the same `SPAWN_SPRINT` the ledger row carries -- I104 binds that reader to one expression,
# so it is reused rather than read a second time), and only with both pending.md and the ledger
# readable. Every other state fails open.
#
# "NAMES A SPAWN" IS A WHOLE-TOKEN JOIN, NEVER A REGEX FOR AN ID SHAPE. The keys are the
# sprint's ledger `tool_use_id`s, the sprint's agent ids from the probe's subagent-context
# rows, and the sprint's dispatch `name`s -- EXCEPT a name that equals its own row's role.
# gate-validation.md's Check 22 clearing arm 1 accepts a dispatch name or an agent id, and 4
# of 9 archived Check-22 OVERRIDDEN entries on the reference consumer carry neither a toolu_ nor
# an agent id, so a shape regex is wrong. The role-name exclusion is the FALSE-POSITIVE
# NARROWING: 1006 of S317's 1018 ledger rows carry `name` equal to `role` (`dev`,
# `code-reviewer`, ...), so an unnarrowed join reads the s317 tier-pin waiver -- "82 dev and 42
# code-reviewer rows", which names no spawn and discarded gate nonce 230257Z -- as naming 124.
#
# "CITES AN EXCEPTION" MEANS A NUMBERED ONE OR ITS SHORT NAME. `exception (3)` and
# `authoring-chain` cite one; "one of Rule 28's four serial exceptions" cites none, and that
# generic sentence is exactly the s317 waiver that discarded nonce 124524Z.
#
# "COVERS AN INVALID-EXCEPTION ROW" IS CHECK 22 CLEARING ARM 4's OWN DISJUNCTION. For that class
# gate-validation.md accepts EITHER "the work was re-dispatched sharded" OR "the exception that
# actually applied (one of Rule 28's four) is named". Arm 4 is adjudicated, so there is no script
# grammar to reuse; the step text is the grammar. An entry covers a row when it names the row AND
# either cites an exception (1)-(4) or states a sharded re-dispatch IN ITS REMEDIATION -- a
# `**Remediation...:**` field (bare or as a `- ` list item), a `### Remediation` subheading, or an
# inline `Remediation:` -- in one sentence that carries `re-dispatch` and `shard` and is not
# negated. Keyed on the Remediation field because the only such sentence on the reference consumer
# is an UNCHOSEN `**Options:**` line ("(b) re-dispatch the nine as sharded spawns") in the s317
# entry whose pass was discarded, and the s317 tier-pin Remediation reads "No spawn is re-dispatched".
#
# THE OPERATOR-FREE REMEDY COVERS A ROW TOO, AND IT NEEDS NO ENTRY. A row is also covered when
# validate-spawn-ledger.sh --remediated-keys lists it with class `shard`: a sharded re-dispatch of
# its role ran, carrying the brief line `remediates: <tool_use_id>` (recorded by THE REMEDIATES LINE
# below). The validator decides it and this arm only CALLS it; any nonzero rc or malformed line is
# an EMPTY remedy set, so the deny fires and says the predicate could not run. The OVERRIDDEN path
# above is unchanged. ARM 2 RUNS ONLY ON THE IMPLEMENTATION GATE-ADJUDICATOR DISPATCH (see ONLY AN
# IMPLEMENTATION GATE below), so the validator call costs nothing on any other dispatch.
#
# THE REMEDIATION IS ASSEMBLED BEFORE IT IS READ. The reference consumer wraps its fields: 62
# continuation lines sit inside OVERRIDDEN entries, so one sentence spans physical lines. The field
# runs from its opening line to a blank line, the next `**Field:**`, a `###` or the next `## `, is
# joined with spaces, split into sentences on `.`/`;`, and judged once, when it closes.
#
# NEGATION IS SCOPED TO THE CLAUSE THAT CARRIES THE CLAIM. A sharded re-dispatch is negated when a
# negator (no, not, never, none, nor, without, cannot, or a word ending in n-apostrophe-t, matched
# literally as \047) is among the last four words of the clause BEFORE the `re-dispatch` token, or
# anywhere between that token and a later `shard`. Text after the claim is not read, so "re-dispatched
# sharded, not serially", "..., so no Rule 28 exception is claimed" and an em-dash "-- none of the
# four exceptions applied" all cover. A clause ends at `.;,:()!?`, a spaced hyphen or an em/en dash.
# A cited exception is negated the same way, plus the first two words after it, so "exception (3)
# does not apply" and "no exception (3) applies" cite nothing. Both tests run per sentence (split on
# `.`/`;` before whitespace or the end), so a negator in an earlier sentence never reaches a claim. Shard names are never read as
# negators: the old `n.t` stand-in for the apostrophe matched `s317-rem-run-t1` and two real
# toolu_ ids, so it is gone.
#
# "CITES CHECK 22" IS A CHECK 22 DISPOSITION, NOT A SUBSTRING. Clause 1 fires on an entry whose
# HEADER carries `Check 22`, `CHECK22`/`CHECK-22` or `Rule 19`, or whose `**Blocker type:**`,
# `**Context:**`, `**Decision...:**` or `**Spawn...:**` field (continuation lines included, up to a
# blank line or the next field) carries `Check 22`. NARROWING, measured by driving THIS awk over
# every OVERRIDDEN entry of the reference consumer's pending-archive.md + pending.md concatenated
# (32 entries): the bare substring matched 19, of which 3 are not Check 22 dispositions -- the two
# S302-5 entries (a Check 11 and a Check 16 disposition, each naming "Check-22 pattern by analogy"
# only in `**Resolution:**`) and S307 Check 929 ("Rule 19-adjacent" only in `**Blocker type:**`).
# The keyed form matches the other 16 and none of those three; `Rule 19` is a key in the HEADER
# only, because in a field it is the adjacent-mention shape.
#
# ENTRIES SPLIT ON `## ` ONLY. A `###` line is a subheading of the open entry (a `### Spawns
# waived` list belongs to its waiver), so it is appended to the body and ends the current field.
# The LAST `**Status:**` line of an entry wins: on the reference consumer 20 entries from S298 on
# carry two or more, every one a later disposition superseding an earlier state (S311
# HARD_BLOCK -> OVERRIDDEN). Three S308 `###` sub-items with their own Status fold into their
# RESOLVED parent and none is OVERRIDDEN.
#
# ONLY AN IMPLEMENTATION GATE. Check 22 is in the implementation manifest row alone
# (gate-validation.md GATE_MANIFEST, "### 22 ... implementation gates only"), so a planning,
# story or sprint-review adjudicator never judges a waiver and is never refused over one. The gate
# type is read from the brief's nonce, case-insensitively: the first nonce AFTER the last
# `gate_nonce` key on its line when the brief has one, else the first nonce anywhere in it. A nonce glued to a hyphenated prefix
# (`gate-adjudicator-implementation-...`) counts. Every one of the reference consumer's 264 lead
# gate-adjudicator briefs carries a nonce, and all three discards below carried `implementation-`.
# A brief whose own gate is sprint-review and which cites an earlier implementation nonce is a
# sprint-review brief; one naming no nonce is not judged.
#
# COVERAGE, measured on the reference consumer's three Check-22 discards: clause 1 (names no
# spawn) catches s317 230257Z; clause 2 (invalid-exception row not covered) catches s317
# 124524Z and s318 011534Z, whose waivers named every spawn and cited no exception.
#
# THE SHARDABLE SET IS CHECK 22 ARM S3's POPULATION, NOT EVERY ROLE. S3 judges only SHARDABLE
# rows: the roles in validate-spawn-ledger.sh's SHARD_ROLES plus every party seat, derived there by
# `party_seats` from the role files' opening sentence. A row of another role recorded
# `invalid-exception` fails nothing at the gate, so refusing a dispatch over it would block a pass
# that would have succeeded -- measured on the reference consumer's S316, where 4 ledger rows carry
# the value and the validator fails 3 (the fourth is `dev-escalated`). The fixed roles below are a
# COPY of SHARD_ROLES, kept literal because a hook reading a missing validator fails open;
# invariant I125 in validate-enforcement-map.sh binds the two byte-for-byte. The seats are derived
# the same way the validator derives them. ONE function, called by arm 2 and by THE SHARD DENY, so
# the two populations cannot drift apart. Sets `_dg_shardable`, framed by one space each side.
dg_shardable_set() {
  _dg_shardable=" adversary remediator gate-adjudicator analyst code-reviewer code-reviewer-escalated qa "
  for _dg_rf in "$ROLES_DIR"/*.md; do
    [ -f "$_dg_rf" ] || continue
    if grep -q '^The lead spawns you as a party-mode persona' "$_dg_rf" 2>/dev/null; then
      _dg_rb="${_dg_rf##*/}"
      _dg_shardable="${_dg_shardable}${_dg_rb%.md} "
    fi
  done
}
DG_IMPL_GATE=false
_dg_lp="$(printf '%s\n' "$PROMPT_X" | tr 'A-Z' 'a-z')"
_dg_nre='(planning|story|implementation|sprint-review|retro)-[0-9]{8}t[0-9]{6}z'
_dg_nl="$(sed -n 's/^.*gate_nonce//p' <<<"$_dg_lp" 2>/dev/null | grep -oE "$_dg_nre" 2>/dev/null | head -1 || true)"
[ -n "$_dg_nl" ] || _dg_nl="$(grep -oE "$_dg_nre" <<<"$_dg_lp" 2>/dev/null | head -1 || true)"
_dg_gt="$(printf '%s' "$_dg_nl" | sed -E 's/-[0-9]{8}t[0-9]{6}z$//')"
[ "$_dg_gt" = implementation ] && DG_IMPL_GATE=true
if [ "$ROLE" = gate-adjudicator ] && [ "$DG_IMPL_GATE" = true ] && [ -n "${SPAWN_SPRINT:-}" ] \
   && [ -r "$PROJECT_DIR/docs/escalations/pending.md" ] && [ -r "$SPAWN_LEDGER" ]; then
  # BUILT UNCONDITIONALLY HERE. This arm judges RECORDED rows of other spawns, and the brief being
  # dispatched carries a valid shard line, so a set built only for an invalid CURRENT line would be
  # empty here and clause 2 would never fire.
  dg_shardable_set
  _dg_keys="$(mktemp "${TMPDIR:-/tmp}/ai-dlc-waiver-keys.XXXXXX" 2>/dev/null || true)"
  if [ -n "$_dg_keys" ]; then
    # A FAILED KEY WRITE FAILS OPEN. Each producer's status is recorded, because a brace group
    # reports only its last command's: a ledger jq that dies mid-stream leaves PARTIAL keys, and a
    # waiver naming a spawn the file lost would read as naming nothing -- a false deny.
    _dg_kok=1
    {
      jq -Rr --argjson s "$SPAWN_SPRINT" --arg sh "$_dg_shardable" '
        fromjson? | select(type == "object" and .sprint == $s)
        | ((.role // "") | tostring) as $role
        | (if (.tool_use_id // "") != "" then "K\t" + .tool_use_id else empty end),
          (if (.name // "") != "" and .name != .role then "K\t" + .name else empty end),
          (if .shard == "invalid-exception" and ($sh | contains(" " + $role + " "))
             then "I\t" + (.tool_use_id // "") + "\t"
                  + (if (.name // "") != (.role // "") then (.name // "") else "" end)
             else empty end)' "$SPAWN_LEDGER" 2>/dev/null || _dg_kok=0
      if [ -r "$SPAWN_STATE_DIR/subagent-context.jsonl" ]; then
        jq -Rr --argjson s "$SPAWN_SPRINT" '
          fromjson? | select(type == "object" and .sprint == $s and (.agent_id // "") != "")
          | "K\t" + .agent_id' "$SPAWN_STATE_DIR/subagent-context.jsonl" 2>/dev/null || _dg_kok=0
      fi
    } > "$_dg_keys" 2>/dev/null || _dg_kok=0
    _dg_waiver="$(LC_ALL=C awk -v sprint="$SPAWN_SPRINT" -v kf="$_dg_keys" -v kok="$_dg_kok" '
      BEGIN {
        nk = 0; ni = 0
        while ((rc = (getline l < kf)) > 0) {
          split(l, f, "\t")
          if (f[1] == "K" && f[2] != "") { key[f[2]] = 1; nk++ }
          else if (f[1] == "I" && (f[2] != "" || f[3] != "")) { ni++; itui[ni] = f[2]; iname[ni] = f[3] }
        }
        # An unopenable key file (-1) or a sprint with no keys at all is a state this arm cannot
        # judge: every waiver would read as naming nothing. So is a key file whose write failed
        # (kok != 1): its keys are partial. Fail open.
        if (rc < 0 || nk == 0 || kok != 1) dead = 1
        AP = "\047"
        NT = "n" AP "t$"
        WSEP = "[^a-z0-9" AP "-]+"
        CSEP = "[,;:()!?]| - | -- "
        EXC = "exception \\([1-4]\\)([^-]|$)|exception [1-4]([^0-9-]|$)|data-dependency|pass-repair-pass|authoring-chain|serial-document"
      }
      # Lower-case, a curly apostrophe to a straight one, an em or en dash to a clause break.
      function norm(t) {
        t = tolower(t)
        gsub(/\342\200\231/, AP, t)
        gsub(/\342\200\224|\342\200\223/, ",", t)
        return t
      }
      function isneg(w) { return (w ~ /^(no|not|never|none|nor|without|cannot)$/ || w ~ NT) }
      function negany(t,   n, W, i) {
        n = split(t, W, WSEP)
        for (i = 1; i <= n; i++) if (isneg(W[i])) return 1
        return 0
      }
      # A negator among the first (k > 0) or last (k < 0) |k| words of t.
      function negwin(t, k,   n, W, i, c) {
        n = split(t, W, WSEP); c = 0
        if (k < 0) { for (i = n; i >= 1 && c < -k; i--) if (W[i] != "") { c++; if (isneg(W[i])) return 1 } }
        else       { for (i = 1; i <= n && c < k; i++)  if (W[i] != "") { c++; if (isneg(W[i])) return 1 } }
        return 0
      }
      function lastclause(t,   n, C) { n = split(t, C, CSEP); return (n ? C[n] : "") }
      function firstclause(t,   n, C) { n = split(t, C, CSEP); return (n ? C[1] : "") }
      # An exception (1)-(4) cited and not negated: no negator in the last four words of its own
      # clause before it, nor in the first two words of its clause after it. Judged per SENTENCE,
      # so a negator in an earlier sentence never reaches a citation in a later one.
      function citesexc(t,   n, i, Q, rest, pre, m) {
        n = split(norm(t), Q, /[.;]([[:space:]]|$)/)
        for (i = 1; i <= n; i++) {
          rest = Q[i]; pre = ""
          while (match(rest, EXC)) {
            pre = pre substr(rest, 1, RSTART - 1); m = substr(rest, RSTART, RLENGTH)
            rest = substr(rest, RSTART + RLENGTH)
            if (!negwin(lastclause(pre), -4) && !negwin(firstclause(rest), 2)) return 1
            pre = pre m
          }
        }
        return 0
      }
      function flush(   b, n, i, t, toks, named, exc) {
        if (dead || hdr == "" || status != "OVERRIDDEN") return
        if (hdr !~ ("[Ss]" sprint "([^0-9]|$)")) return
        b = body
        gsub(/[^A-Za-z0-9_.-]+/, " ", b)
        n = split(b, toks, " ")
        split("", has)
        named = 0
        for (i = 1; i <= n; i++) {
          t = toks[i]; sub(/[.]+$/, "", t)
          has[t] = 1
          if (t in key) named = 1
        }
        if (c22 && !named) print "U\t" hdr
        if (citesexc(body) \
            || sharded) {
          for (i = 1; i <= ni; i++)
            if ((itui[i] != "" && (itui[i] in has)) || (iname[i] != "" && (iname[i] in has))) cov[i] = 1
        }
      }
      # One sentence of an assembled Remediation field states a sharded re-dispatch, not negated:
      # no negator in the last four words of the clause before the `re-dispatch` token, and none
      # between it and a later `shard`. Text after the claim is never read.
      function remsharded(t,   n, i, S, rest, pre, p) {
        n = split(norm(t), S, /[.;]([[:space:]]|$)/)
        for (i = 1; i <= n; i++) {
          if (S[i] !~ /shard/) continue
          rest = S[i]; pre = ""
          while (match(rest, /re-?dispatch/)) {
            pre = pre substr(rest, 1, RSTART - 1); rest = substr(rest, RSTART)
            p = index(rest, "shard")
            if (!negwin(lastclause(pre), -4) && (p > 0 ? !negany(substr(rest, 1, p - 1)) : (pre ~ /shard/))) return 1
            pre = pre substr(rest, 1, RLENGTH); rest = substr(rest, RLENGTH + 1)
          }
        }
        return 0
      }
      # The Remediation field is judged once, whole, when it closes.
      function remclose() { if (inrem && remsharded(rem)) sharded = 1; inrem = 0; rem = "" }
      { op = 0 }
      /^## / { remclose(); flush(); hdr = $0; body = $0; status = ""; field = ""; c22 = ($0 ~ /Check[ -]?22([^0-9]|$)|CHECK[-_ ]?22([^0-9]|$)|Rule 19([^0-9]|$)/); sharded = 0; next }
      /^(- )?\*\*[^*]+:\*\*/ || /^###/ || /^[[:space:]]*$/ { remclose() }
      /^(- )?\*\*Remediation[^*]*:\*\*/ { r = $0; sub(/^(- )?\*\*Remediation[^*]*:\*\*/, "", r); inrem = 1; rem = r; op = 1 }
      /^###[[:space:]]*Remediation/ { inrem = 1; rem = ""; op = 1 }
      !op && !inrem && /(^|[^A-Za-z])Remediation:/ { r = $0; sub(/^.*Remediation:/, "", r); inrem = 1; rem = r; op = 1 }
      !op && inrem { rem = rem " " $0 }
      /^\*\*[Ss]tatus:\*\*/ {
        s = $0; sub(/^\*\*[Ss]tatus:\*\*[[:space:]]*/, "", s)
        if (match(s, /[A-Z_]+/)) status = substr(s, RSTART, RLENGTH)
      }
      /^\*\*[^*]+:\*\*/ { fl = $0; sub(/^\*\*/, "", fl); sub(/:\*\*.*$/, "", fl); field = fl }
      /^###/ || /^[[:space:]]*$/ { field = "" }
      field ~ /^(Blocker type|Context|Decision|Spawn)/ && $0 ~ /Check[ -]?22([^0-9]|$)/ { c22 = 1 }
      { body = body "\n" $0 }
      END {
        remclose(); flush()
        if (!dead) for (i = 1; i <= ni; i++) if (!(i in cov)) print "X\t" (itui[i] != "" ? itui[i] : iname[i])
      }' "$PROJECT_DIR/docs/escalations/pending.md" 2>/dev/null || true)"
    rm -f "$_dg_keys"
    _dg_unnamed="$(printf '%s\n' "$_dg_waiver" | sed -n 's/^U	//p')"
    _dg_uncov="$(printf '%s\n' "$_dg_waiver" | sed -n 's/^X	//p' | tr '\n' ' ' | sed 's/ *$//')"
    # THE OPERATOR-FREE COVERAGE PATH: a row the VALIDATOR reports remediated, class `shard`, is
    # covered. Asked only when a row is still uncovered, and decided by the validator's own
    # `--remediated-keys` predicate, never by a copy of it here. It is located by walking UP from
    # this hook's own directory until a directory holds it in either layout -- the consumer's
    # `scripts/ai-dlc/` or the distribution's `core/scripts/` -- never by counting `..` hops (I33).
    # FAIL CLOSED: a missing validator, ANY nonzero exit, or ANY line not shaped
    # `REMEDIATED<TAB><V><TAB><class><TAB><R>` makes the coverage set EMPTY, so every uncovered row
    # stays uncovered and the deny below fires with one line saying the predicate could not run.
    # A nonzero rc is never read as "skip clause 2".
    _dg_remfail=""
    if [ -n "$_dg_uncov" ]; then
      _dg_vsl=""
      _dg_d="$(cd "$(dirname "${BASH_SOURCE[0]}")" 2>/dev/null && pwd || true)"
      while [ -n "$_dg_d" ] && [ "$_dg_d" != "/" ]; do
        for _dg_c in "$_dg_d/scripts/ai-dlc/validate-spawn-ledger.sh" "$_dg_d/core/scripts/validate-spawn-ledger.sh"; do
          [ -f "$_dg_c" ] && { _dg_vsl="$_dg_c"; break 2; }
        done
        _dg_d="$(dirname "$_dg_d")"
      done
      _dg_rk=""
      _dg_rrc=127
      if [ -n "$_dg_vsl" ]; then
        _dg_rk="$(bash "$_dg_vsl" --remediated-keys --sprint "$SPAWN_SPRINT" --ledger "$SPAWN_LEDGER" \
          --context "$SPAWN_STATE_DIR/subagent-context.jsonl" --settings "$SETTINGS" 2>/dev/null)"
        _dg_rrc=$?
      fi
      _dg_rbad="$(printf '%s\n' "$_dg_rk" | LC_ALL=C awk -F '\t' 'NF && !(NF == 4 && $1 == "REMEDIATED" && $2 != "" && ($3 == "cite" || $3 == "shard" || $3 == "cover") && $4 != "") { n++ } END { print n + 0 }' 2>/dev/null || echo 1)"
      if [ -z "$_dg_vsl" ]; then
        _dg_remfail="no validate-spawn-ledger.sh was found above $(dirname "${BASH_SOURCE[0]}") (rc ${_dg_rrc})"
      elif [ "$_dg_rrc" -ne 0 ]; then
        _dg_remfail="validate-spawn-ledger.sh --remediated-keys exited rc ${_dg_rrc}"
      elif [ "$_dg_rbad" != 0 ]; then
        _dg_remfail="validate-spawn-ledger.sh --remediated-keys exited rc 0 with ${_dg_rbad} malformed line(s), read as partial output"
      else
        # Keyed per uncovered row, on the row key exactly as arm 2 printed it (tool_use_id, else
        # the distinct name), and only on class `shard`: a `cite` pair covers no S3 row.
        _dg_uncov="$( { printf '%s\n' "$_dg_rk" | sed -n 's/^REMEDIATED	\([^	]*\)	shard	.*/S	\1/p'
                        printf '%s\n' "$_dg_waiver" | sed -n 's/^X	/X	/p'; } \
          | LC_ALL=C awk -F '\t' '$1 == "S" { r[$2] = 1; next } $1 == "X" && !($2 in r) { o = o (o == "" ? "" : " ") $2 } END { print o }' 2>/dev/null)" \
          || _dg_uncov="$(printf '%s\n' "$_dg_waiver" | sed -n 's/^X	//p' | tr '\n' ' ' | sed 's/ *$//')"
      fi
    fi
    _dg_msg=""
    if [ -n "$_dg_unnamed" ]; then
      _dg_msg="An OVERRIDDEN entry for sprint ${SPAWN_SPRINT} in docs/escalations/pending.md dispositions Check 22 and names no spawn of that sprint: $(printf '%s' "$_dg_unnamed" | tr '\n' ' ')-- Check 22 clears exactly the spawns an entry names (gate-validation.md, Check 22 clearing arm 1), so this waiver clears nothing and the gate would fail on it. Name each waived spawn verbatim: its spawn-ledger tool_use_id, its agent id, or its dispatch name (a name equal to the role, such as \`dev\`, names no one spawn)."
    fi
    if [ -n "$_dg_uncov" ]; then
      _dg_msg="${_dg_msg:+$_dg_msg }Sprint ${SPAWN_SPRINT} has spawn-ledger rows recorded \`shard: invalid-exception\` that are neither remediated by a sharded re-dispatch nor named and remediated by an OVERRIDDEN entry: ${_dg_uncov}. Check 22 arm S3 fails each one until it is repaired. The operator-free repair: re-dispatch the row's role SHARDED (a real \`shard: <i>/<N> <key>\` or \`shard: cross/<N> <key>\` line; \`none (<n>)\` is not a repair) with one brief line \`remediates: <tool_use_id>\` naming that row, and let it run; validate-spawn-ledger.sh then reports the row REMEDIATED and the gate needs no escalation entry. The alternative is an OVERRIDDEN entry that names the row and remediates it one of the two ways Check 22 clearing arm 4 accepts -- the work was re-dispatched sharded, stated in the entry's Remediation (\`**Remediation:** the work was re-dispatched sharded as <names>\`), or the exception that actually applied is named (\`exception (3)\`, or its short name such as \`authoring-chain\`). A sentence saying none of the four applies, or naming them only as \"the four\", remediates nothing."
      [ -n "$_dg_remfail" ] && _dg_msg="${_dg_msg}
The remediation predicate could not run, so no row was counted remediated: ${_dg_remfail}."
    fi
    [ -n "$_dg_msg" ] && dg_deny "AI/DLC dispatch guard: refused a gate-adjudicator dispatch, because the gate would discard its pass. ${_dg_msg}"
  fi
fi

# THE SHARD DENY (see THE SHARD LINE in the CONTRACT header). A SHARDABLE role dispatched under an invented serial exception is
# refused, because the row it would write is one Check 22 arm S3 FAILS at the gate: the spawn
# would run, cost its tokens, and then cost a gate disposition too. Measured on the reference
# consumer (S316-S319): every shardable `invalid-exception` row S3 fails was a lead `Agent` call,
# none from a hook, skill, teammate or resume, so the deny refuses exactly the population S3 already
# fails. NOT gated on DG_IMPL_GATE: that flag scopes arm 2, which judges an adjudicator dispatch;
# this arm judges the dispatch of the shardable role itself, whatever gate is open. Every other
# shard state -- a valid line, an omitted or unparseable one (null, which S1 only WARNs on), or an
# invented line on a role S3 does not judge -- is recorded and allowed below. Placed BEFORE the
# ledger append, so a refused dispatch writes no row; the raw text is quoted in the reason instead,
# since `shard_raw` no longer reaches the ledger for it.
if [ "${SPAWN_SHARD:-}" = invalid-exception ]; then
  dg_shardable_set
  case "$_dg_shardable" in
    *" $ROLE "*)
      dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` dispatch, because its brief declares a serial exception that is not one of Rule 28's four: \"shard: ${SPAWN_SHARD_RAW}\". \`${ROLE}\` is a shardable role, so the spawn-ledger row this dispatch would write is one Check 22 arm S3 fails at the gate. 'shard: none (<1-4>)' names one of the four exceptions, by number or short name: 1 data-dependency, 2 pass-repair-pass, 3 authoring-chain, 4 serial-document. A single-voice or unsharded dispatch is 'shard: 1/1 <key>', which the grammar accepts (N may be 1). The serial remediator dispatched after join-remediator-shards.sh, appending to its joined record, carries 'shard: none (authoring-chain)'; any other remediator over several files is sharded instead. Only the first parenthesised group is read, so put any commentary AFTER the closing parenthesis, as in 'shard: none (authoring-chain) -- after the join'. A quoted 'shard:' line counts as a shard line, so fence any pasted output (\`\`\` or ~~~). Re-dispatch sharded, or with the exception that actually applies (grammar: ai-dlc-dispatch-guard.sh, THE SHARD LINE)." ;;
  esac
fi

# THE SHARD-DIR DENY (BL-976). An `adversary` brief naming a planning shard directory the merge will
# refuse is denied HERE, before the adversary writes a shard there: found at the merge instead, every
# finished adversary of the pass waits for a lead correction and rewrites its shard (graph s321
# architecture: 8 dispatches named `shards/architecture-adversarial-p1/`, 7 corrected, waits up to
# 58 min). THE GRAMMAR IS THE MERGE'S. This arm selects candidate dirs and asks
# `merge-adversarial-shards.sh --check-shard-dir`, which runs the merge's own placement and name
# lines; it judges no directory itself. SCOPE: role `adversary`, because the merge admits a shard
# only from that role ("only an adversary writes an adversary shard", the role join in the merge).
# THE SELECTOR is any `planning-artifacts/s<digits>/shards/<dir>` text in the brief, not only the
# write target: 363 of 1295 graph adversary briefs carry a `--mark` deliverable, so a write-target
# selector would miss most briefs. FALSE-POSITIVE SET, measured over those 1295 briefs (graph
# transcripts, read only, window end 2026-11-11T10:30Z) through the shipped check mode: 32 distinct
# dirs named; REFUSED only `architecture-adversarial-p1`, the motivating set; every `*-elicitation`
# dir answers SKIP (another merger reads it) and every other `-p<M>` dir OK. LIMITS: a refusal that
# depends on the merge MODE or on shard bytes is the merge's alone; a brief naming the dir without
# the `planning-artifacts/s<N>/` prefix is not selected. FAIL OPEN: no merge found, any exit outside
# 0/1, or a REFUSED line with no text allows the dispatch, because a deny on a read failure blocks
# real spawns. A candidate that is only dots (`shards/...`, an ellipsis) is dropped after the strip,
# so the merge is never asked about the `shards/` parent itself. A dir glued to a character the
# class admits (a unicode ellipsis, `-P1`, `-p1.md`) reads SKIP and is allowed; a brief QUOTING a
# refused dir as a counter-example is denied, which is the any-mention selector's stated cost.
case "$ROLE:$PROMPT_X" in
  adversary:*planning-artifacts/s[0-9]*/shards/*)
    _dg_sd="$(printf '%s\n' "$PROMPT_X" | LC_ALL=C grep -oE "planning-artifacts/s[0-9]+/shards/[^][/[:space:]\`\"'()<>{},;:*?|]+" 2>/dev/null \
      | sed 's/\.*$//' | LC_ALL=C grep -v '/shards/$' | LC_ALL=C sort -u)" || _dg_sd=""
    if [ -n "$_dg_sd" ]; then
      _dg_mrg=""
      _dg_d="$(cd "$(dirname "${BASH_SOURCE[0]}")" 2>/dev/null && pwd || true)"
      while [ -n "$_dg_d" ] && [ "$_dg_d" != "/" ]; do
        for _dg_c in "$_dg_d/scripts/ai-dlc/merge-adversarial-shards.sh" "$_dg_d/core/scripts/merge-adversarial-shards.sh"; do
          [ -f "$_dg_c" ] && { _dg_mrg="$_dg_c"; break 2; }
        done
        _dg_d="$(dirname "$_dg_d")"
      done
      if [ -n "$_dg_mrg" ]; then
        # Word-split on newlines only: a selected dir carries no blank and no glob character
        # (`*`, `?`, `[`, `]` are outside the selector's class), so the unquoted expansion is exact.
        _dg_ifs="$IFS"; IFS=$'\n'
        # shellcheck disable=SC2086
        _dg_sdo="$(bash "$_dg_mrg" --check-shard-dir $_dg_sd 2>/dev/null)"; _dg_sdrc=$?
        IFS="$_dg_ifs"
        _dg_sdr="$(printf '%s\n' "$_dg_sdo" | LC_ALL=C awk -F '\t' '$1 == "REFUSED" && NF >= 3 && $3 != "" { print "`" $2 "`: " $3 }')"
        if [ "$_dg_sdrc" -eq 1 ] && [ -n "$_dg_sdr" ]; then
          dg_deny "AI/DLC dispatch guard: refused an \`adversary\` dispatch, because its brief names a shard directory the merge will refuse, so every shard written there is rewritten after the pass finishes. merge-adversarial-shards.sh --check-shard-dir answered: $(printf '%s' "$_dg_sdr" | tr '\n' ' ')Re-send the brief naming <state>/planning-artifacts/s<N>/shards/<artifact>-p<M>/ (the artifact under review, never its -adversarial series stem), and check a directory with \`merge-adversarial-shards.sh --check-shard-dir <dir>\` before dispatching."
        fi
      fi
    fi ;;
esac

# THE COVER DENY (see THE COVER DENY in the CONTRACT header). The predicate below is the ONE
# definition shared with validate-spawn-ledger.sh arm S4: byte-identical in both files and bound by
# the enforcement map. It takes the canonical shard value and prints the missing ordinals of 1..K
# comma-separated (all of 1..K when the ordinal list is malformed or empty), or nothing when the
# cover is complete or the value is not a G=1 cross. The ordinal list is the longest leading run
# of digits, commas, blanks and tabs after `g1/1 `, so a prose suffix after it is ignored. A
# trailing comma or a digit-led suffix leaves a bad token inside that run and stays refused.
# FAIL-OPEN: a nonzero rc or empty output allows.
dg_cover_missing() {
  printf '%s\n' "$1" | LC_ALL=C awk '
function cover_missing(cv_v,    cv_k, cv_l, cv_n, cv_i, cv_t, cv_s, cv_p, cv_ok, cv_out) {
  if (cv_v !~ /^cross\/[0-9]+ g1\/1 /) return ""
  cv_k = cv_v; sub(/^cross\//, "", cv_k); sub(/ .*/, "", cv_k); cv_k += 0
  cv_l = cv_v; sub(/^cross\/[0-9]+ g1\/1 /, "", cv_l)
  match(cv_l, /^[0-9, \t]*/); cv_l = substr(cv_l, 1, RLENGTH)
  cv_ok = 1; cv_s = ","
  cv_n = split(cv_l, cv_p, ",")
  for (cv_i = 1; cv_i <= cv_n; cv_i++) {
    cv_t = cv_p[cv_i]; gsub(/^[ \t]+|[ \t]+$/, "", cv_t); sub(/^0+/, "", cv_t)
    if (cv_t !~ /^[0-9]+$/) { cv_ok = 0; break }
    cv_s = cv_s cv_t ","
  }
  cv_out = ""
  for (cv_i = 1; cv_i <= cv_k; cv_i++)
    if (!cv_ok || index(cv_s, "," cv_i ",") == 0) cv_out = cv_out (cv_out == "" ? "" : ",") cv_i
  return cv_out
}
{ m = cover_missing($0); if (m != "") print m }'
}

# THE CITATION DENY (see THE CITATION DENY in the CONTRACT header). A dispatch whose role is a
# declared `aiDlcRoles` key and to which the Rule 19(b) line reached by NEITHER carrier
# (ROLE_CONTRACT_CITED false, computed above: the prompt carrier at the ROLE read, the definition
# carrier once DEFINITION_BOUND is known) writes a row Check 22 FAILS. The scope test is the
# validator's own `row_in_scope`, byte-identical in both files, over the same three globals it reads
# there; any other role -- general-purpose, fork, an undeclared agent type -- is never denied.
# FAIL-OPEN: an unreadable settings.json or a jq failure leaves the declared set empty, and an
# empty set puts no uncited role in scope.
row_in_scope() {  # role, role_contract_cited
  [ "$2" = "true" ] && return 0
  # AN EMPTY ROLE IS NOT A DECLARED ONE, and without this line it was — an empty
  # `DECLARED_ROLES` makes `DECLARED_NL` two newlines, which is exactly the pattern an
  # empty role builds, so a role-less row matched the membership test and was judged.
  # Its scope then depended on whether the settings file declared ANY role: measured, the
  # same row answered rc=1 under `aiDlcRoles: {}` and rc=3 under a one-key block.
  [ -n "$1" ] || return 1
  case "$DECLARED_NL" in *"${NL}${1}${NL}"*) return 0 ;; esac
  return 1
}
if [ "$ROLE_CONTRACT_CITED" = false ] && [ -n "$ROLE" ] && [ -r "$SETTINGS" ]; then
  DECLARED_ROLES="$(jq -r '.aiDlcRoles // {} | keys[]' "$SETTINGS" 2>/dev/null)" || DECLARED_ROLES=""
  NL='
'
  DECLARED_NL="${NL}${DECLARED_ROLES}${NL}"
  if [ -n "$DECLARED_ROLES" ] && row_in_scope "$ROLE" "$ROLE_CONTRACT_CITED"; then
    dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` dispatch, because the Rule 19(b) role-contract line reached the teammate by neither carrier: the brief does not name \`.claude/team-roles/${ROLE}.md\`, and no bound \`.claude/agents/${ROLE}.md\` definition carrying that line was selected. \`${ROLE}\` is a declared aiDlcRoles role, so the spawn-ledger row this dispatch would write is one Check 22 fails at the gate (role_contract_cited=false). Re-send it with the brief line \"Your operating contract is \`.claude/team-roles/${ROLE}.md\`. Read it first.\", or select the rendered definition that carries it (re-render with scripts/ai-dlc/render-agent-definitions.sh if it is stale)."
  fi
fi
case "${SPAWN_SHARD:-}" in
  cross/[0-9]*" g1/1 "*)
    dg_shardable_set
    case "$_dg_shardable" in
      *" $ROLE "*)
        _dg_cm="$(dg_cover_missing "$SPAWN_SHARD" 2>/dev/null)" || _dg_cm=""
        if [ -n "$_dg_cm" ]; then
          _dg_ck="${SPAWN_SHARD#cross/}"; _dg_ck="${_dg_ck%% *}"
          dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` dispatch, because its brief declares the ONE cross agent of the dispatch (\"shard: ${SPAWN_SHARD}\") and its ordinal list omits part(s) ${_dg_cm} of 1..${_dg_ck}. One cross agent replaces the per-group crosses only when its brief covers the whole partition, so the spawn-ledger row this dispatch would write is one Check 22 arm S4 fails at the gate. Re-send it covering all K: the ordinal list after \`g1/1\` must name every ordinal 1..K, comma-separated (grammar: ai-dlc-dispatch-guard.sh, THE SHARD LINE and THE COVER DENY)."
        fi ;;
    esac ;;
esac

# THE GATE-PLAN DENY. An implementation-step gate dispatch runs only on a plan that
# scripts/ai-dlc/gate-transition.sh wrote AFTER every check that gate prescribes exited 0, so a
# reviewer, a QA or the gate-3 adjudicator cannot be dispatched over checks the lead skipped.
#
# SUBJECT: `code-reviewer`, `code-reviewer-escalated` or `qa` with a parsed shard line, or a
# `gate-adjudicator` brief whose nonce is an implementation one (DG_IMPL_GATE, read above) or whose
# shard key is `implementation`, and which carries a `story:` line (DG_STORY). Every
# other dispatch skips this block before any fork, and the `gate-plan:` line was read for free by
# THE SHARD LINE awk.
#
# ERA GATE, FIRST. The deny is live only once the reconcile lands the whole-line sentinel in the
# consumer's own implementation.md; `grep -qxF` matches the full line and nothing longer, so a step
# file that only MENTIONS the token, or quotes the sentinel inside other text, stays legacy. A legacy
# tree gets one context line and no deny, because its step file prescribes no plan.
#
# STEP SCOPE, SECOND. `current_step_file` of the snapshot's `## Pipeline Position`, read with the
# grammar I113 binds across this file, ai-dlc-recover.sh, ai-dlc-continue.sh and
# validate-mandatory-rules.sh: the key alternation is never narrowed, and two live bullets naming
# different basenames resolve EMPTY. Only `implementation.md` and `gate-validation.md` arm the deny;
# a resolved other step (a deploy-validate re-review) passes silently. An EMPTY position passes
# with one context line naming it, because silence there reads as a deny that ran and passed.
#
# THE PLAN, read with `read` and no git: `story:`, `gate:`, `pass:`, `sha:`, `worktree:`,
# `manifest:`, `route:`, `nonce:`, then the `--map` lines (`<ordinal><TAB><groups><TAB>...`). The
# path is relative to the project root, or absolute under it, and lies in
# `<state>/implementation-artifacts/s<N>/gate-transition/<idx>-g<gate>-p<M>.plan`. It is NEVER compared with HEAD: a commit in the frozen worktree
# would wedge every re-dispatch. What binds it is a record a DIFFERENT program wrote: the
# partition manifest's `sha<TAB>` line, the gate-checkpoint OPEN marker, or a nonce ledger.
#
# THE DECISION IS READ FROM THE BRIEF, NEVER FROM THE PLAN. A brief `shard: i/N` with N>1 or a
# `cross/` line is a partitioned dispatch, so a plan claiming `manifest: none` for it is refused.
# A `1/1` code-reviewer is either a serial gate-1 reviewer or the closing writer; no brief wording
# separates them and none is read. A g3 or `close` plan makes it the closing writer, which is bound
# to the nonce ledger `.gate-checkpoint/<nonce>.tsv` (and, for `close`, its `26 PASS` row) rather
# than to the OPEN marker, which gate-validation.md's `close` has already removed by then.
#
# FAIL-OPEN on nothing that the plan controls: every refusal names the remedy command.
#
# A SHARDED gate-adjudicator (`shard: <i>/<N> implementation`, _gate-procedures.md) is judged as
# the unsharded one is: its part key is the gate type, not a story, so it binds through the plan's
# gate and nonce. ROLE TO GATE: the adjudicator takes only a `gate: 3` plan; a `3` or `close` plan
# is otherwise accepted only for the `1/1` code-reviewer (the closing writer); every other
# reviewer takes only a `1` plan and QA only a `2` plan, whichever seat is dispatched first: gate 1
# and gate 2 are dispatched together on one frozen sha, each seat citing its own plan, and no seat
# waits on the other's verdict. Any other `gate:` value (a stale `rerun` plan included) authorizes no seat. The gate is always
# read from the plan's `gate:` line, never from its filename.
dg_gp_check() {
  local rem rel abs line k v p_story="" p_gate="" p_sha="" p_man="" p_nonce="" nmap=0 hit=0
  local s_i="" s_n="" s_k="" ord grp g_at="" g_fix="" mabs m_sha="" o="" ok26=0
  rem="Remedy: run \`scripts/ai-dlc/gate-transition.sh <story> <1|2|3|close> [--pass M] -C <worktree> --base <sha> --sprint <N> --story-file <path>\` (gate 3 also takes \`--transcript-dir <dir>\`, and re-opens the checkpoint under a fresh nonce; a story already past gate 3 takes the \`close\` form), then re-send this brief with the \`gate-plan: <path>\` line it prints."
  case "$SPAWN_SHARD" in
    cross/*) s_n="${SPAWN_SHARD#cross/}"; s_n="${s_n%% *}"; s_i=cross; s_k="${SPAWN_SHARD#* }" ;;
    */*" "*) s_i="${SPAWN_SHARD%%/*}"; s_n="${SPAWN_SHARD#*/}"; s_n="${s_n%% *}"; s_k="${SPAWN_SHARD#* }" ;;
    none*) dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` gate dispatch at ${DG_GP_STEP}, because its brief declares \"shard: ${SPAWN_SHARD}\". An implementation gate dispatches a reviewer or QA as \`shard: 1/1 <story-index>\` or \`shard: <i>/<N> <groups>\` (<groups> the plan's map line's groups column, whole) from its plan, never under a serial exception, so no plan can describe this dispatch. Re-send it with the shard line its gate-transition plan names. ${rem}" ;;
  esac
  # (a) no gate-plan line, or more than one.
  [ "$DG_GP_MULTI" = true ] && dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` gate dispatch (\"shard: ${SPAWN_SHARD}\") at ${DG_GP_STEP}, because its brief carries more than one \`gate-plan:\` line, so it names no single plan. Keep exactly one. ${rem}"
  [ -n "$DG_GP" ] || dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` gate dispatch (\"shard: ${SPAWN_SHARD:-none}\") at ${DG_GP_STEP}, because its brief carries no \`gate-plan:\` line. This tree's implementation.md requires every gated reviewer, QA, adjudicator and closing-writer brief to cite the plan gate-transition.sh writes once every check of that gate has exited 0. ${rem}"
  rel="$DG_GP"
  case "$rel" in
    "$PROJECT_DIR"/*) rel="${rel#"$PROJECT_DIR"/}" ;;
    /*) rel="" ;;
  esac
  case "/$rel/" in */../*|*/./*) rel="" ;; esac
  case "$rel" in
    _bmad-output/implementation-artifacts/s[0-9]*/gate-transition/*.plan) abs="$PROJECT_DIR/$rel" ;;
    *) abs="" ;;
  esac
  # (b) the plan file is absent (or the path is not a plan path at all). The directory is the
  # literal one gate-transition.sh writes (its PDIR), never AI_DLC_STATE_DIR: the two must agree.
  [ -n "$abs" ] && [ -f "$abs" ] && [ -r "$abs" ] \
    || dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` gate dispatch, because its \`gate-plan: ${DG_GP}\` names no readable plan at _bmad-output/implementation-artifacts/s<N>/gate-transition/<idx>-g<gate>-p<M>.plan. gate-transition.sh writes the plan only after every check of the gate has exited 0 and removes a stale one before it starts, so an absent plan means the gate's checks have not all passed. ${rem}"
  while IFS= read -r line || [ -n "$line" ]; do
    case "$line" in
      [0-9]*"	"*)
        nmap=$((nmap + 1))
        ord="${line%%	*}"; grp="${line#*	}"; grp="${grp%%	*}"
        while [ "${ord#0}" != "$ord" ] && [ -n "${ord#0}" ]; do ord="${ord#0}"; done
        # The part key is the map line's whole groups column, compared whole at the same ordinal
        # (partition-review-diff.sh, header: THE PART KEY): never split on `,`, never one of its keys.
        if [ "$ord" = "$s_i" ]; then
          g_at="$grp"
          [ "$grp" = "$s_k" ] && hit=1
        fi
        continue ;;
    esac
    case "$line" in *": "*) k="${line%%: *}"; v="${line#*: }" ;; *) continue ;; esac
    case "$k" in
      story) [ -n "$p_story" ] || p_story="$v" ;;
      gate) [ -n "$p_gate" ] || p_gate="$v" ;;
      sha) [ -n "$p_sha" ] || p_sha="$v" ;;
      manifest) [ -n "$p_man" ] || p_man="$v" ;;
      nonce) [ -n "$p_nonce" ] || p_nonce="$v" ;;
    esac
  done < "$abs"
  # ROLE TO GATE.
  case "$ROLE:$p_gate" in
    gate-adjudicator:3) ;;
    gate-adjudicator:*) dg_deny "AI/DLC dispatch guard: refused a gate-adjudicator dispatch, because its plan ${DG_GP} is a \`gate: ${p_gate:-<none>}\` plan and the implementation adjudicator runs only on a gate-3 plan. ${rem}" ;;
    code-reviewer:3|code-reviewer:close)
      [ "$s_i/$s_n" = 1/1 ] || dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` dispatch (\"shard: ${SPAWN_SHARD}\"), because its plan ${DG_GP} is a \`gate: ${p_gate}\` plan, which only the 1/1 closing writer may cite. ${rem}" ;;
    code-reviewer:1|code-reviewer-escalated:1|qa:2) ;;
    *) case "$ROLE" in qa) g_want=2 ;; *) g_want=1 ;; esac
       dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` dispatch, because its plan ${DG_GP} carries \`gate: ${p_gate:-<none>}\`, which is not a gate this role is dispatched at (a ${ROLE} takes only a gate-${g_want} plan). Remedy: run \`scripts/ai-dlc/gate-transition.sh <story> ${g_want}\` for the gate this seat runs at, then cite the plan it prints. ${rem}" ;;
  esac
  # (c) story / part key. A 1/1 key is its first blank-delimited token, the plan's story.
  # N>1 and cross match the whole key against the plan's own --map lines (F5).
  if [ "$ROLE" != gate-adjudicator ]; then
    if [ "$s_i" = cross ]; then
      [ "$nmap" -ge 2 ] && [ "$nmap" = "$s_n" ] \
        || dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` cross dispatch (\"shard: ${SPAWN_SHARD}\"), because its plan ${DG_GP} carries ${nmap} map line(s) where the brief declares ${s_n} parts. ${rem}"
    elif [ "$s_n" = 1 ]; then
      [ "${s_k%% *}" = "$p_story" ] \
        || dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` dispatch (\"shard: ${SPAWN_SHARD}\"), because its plan ${DG_GP} is for story \`${p_story:-<none>}\`, not \`${s_k}\`. ${rem}"
    else
      # The remedy names the exact line the join accepts whenever the plan holds a map line at this
      # ordinal: the plan's own part count and that line's whole groups column, byte for byte (the
      # last such line, the one g_at holds, when the plan repeats the ordinal).
      [ -n "$g_at" ] && g_fix=" Send the line \`shard: ${s_i}/${nmap} ${g_at}\` (part ${s_i} of the plan's ${nmap}, its groups column whole)."
      [ "$hit" = 1 ] && [ "$nmap" = "$s_n" ] \
        || dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` dispatch (\"shard: ${SPAWN_SHARD}\"), because no line of its plan ${DG_GP}'s ${nmap}-part map is part ${s_i} \`${s_k}\` of ${s_n}: a part key is its map line's whole groups column, never one of the keys in it.${g_fix} ${rem}"
    fi
  fi
  # (F1) a partitioned brief is owed a manifest, whatever the plan claims.
  if [ "$ROLE" != gate-adjudicator ] && { [ "$s_i" = cross ] || [ "${s_n:-1}" != 1 ]; } && [ "$p_man" = none ]; then
    dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` dispatch (\"shard: ${SPAWN_SHARD}\"), because the brief is a partitioned dispatch and its plan ${DG_GP} says \`manifest: none\`. A partitioned run always writes the partition manifest, so this plan does not describe this dispatch. ${rem}"
  fi
  # (d) the plan's sha against the manifest partition-review-diff.sh wrote.
  if [ -n "$p_man" ] && [ "$p_man" != none ]; then
    case "$p_man" in /*) mabs="$p_man" ;; *) mabs="$PROJECT_DIR/$p_man" ;; esac
    if [ -r "$mabs" ]; then
      while IFS= read -r line || [ -n "$line" ]; do
        case "$line" in "sha	"*) m_sha="${line#sha	}"; break ;; esac
      done < "$mabs"
    fi
    [ -n "$p_sha" ] && [ "$p_sha" = "$m_sha" ] \
      || dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` dispatch, because its plan ${DG_GP} records \`sha: ${p_sha:-<none>}\` and the partition manifest ${p_man} records \`${m_sha:-<unreadable>}\`. The plan does not describe the frozen tree this partition was cut from. ${rem}"
  fi
  # (e) the gate-3 adjudicator: the live OPEN marker carries the plan's nonce.
  if [ "$ROLE" = gate-adjudicator ]; then
    [ -r "$SPAWN_STATE_DIR/.gate-checkpoint/OPEN" ] && IFS= read -r o < "$SPAWN_STATE_DIR/.gate-checkpoint/OPEN"
    o="${o//[[:space:]]/}"
    [ -n "$p_nonce" ] && [ "$o" = "$p_nonce" ] \
      || dg_deny "AI/DLC dispatch guard: refused a gate-adjudicator dispatch, because no live gate-checkpoint OPEN marker carries its plan's nonce (plan ${DG_GP}: \`${p_nonce:-<none>}\`; OPEN: \`${o:-<none>}\`). The adjudicator runs only inside the gate gate-transition.sh opened. ${rem}"
  fi
  # (F2) the closing writer: its g3 or close plan's nonce ledger exists; a close plan needs 26 PASS.
  if [ "$ROLE" = code-reviewer ] && { [ "$p_gate" = 3 ] || [ "$p_gate" = close ]; }; then
    [ -n "$p_nonce" ] && [ -f "$SPAWN_STATE_DIR/.gate-checkpoint/${p_nonce}.tsv" ] \
      || dg_deny "AI/DLC dispatch guard: refused the closing-writer \`code-reviewer\` dispatch, because its \`gate: ${p_gate}\` plan ${DG_GP} names nonce \`${p_nonce:-<none>}\` and no ledger .gate-checkpoint/${p_nonce:-<none>}.tsv exists. The closing writer runs only after a gate 3 that recorded its checks. ${rem}"
    if [ "$p_gate" = close ]; then
      while IFS= read -r line || [ -n "$line" ]; do
        case "$line" in "26	PASS	"*|"26	PASS") ok26=1; break ;; esac
      done < "$SPAWN_STATE_DIR/.gate-checkpoint/${p_nonce}.tsv"
      [ "$ok26" = 1 ] \
        || dg_deny "AI/DLC dispatch guard: refused the closing-writer \`code-reviewer\` dispatch, because its close plan ${DG_GP} names nonce \`${p_nonce}\` and that ledger has no \`26 PASS\` row, so that gate 3 did not pass. ${rem}"
    fi
  fi
  return 0
}
DG_GP_NOTE=""
DG_GP_SUBJECT=false
case "$ROLE" in
  code-reviewer|code-reviewer-escalated|qa)
    case "${SPAWN_SHARD:-}" in [0-9]*/*|cross/*|none*) DG_GP_SUBJECT=true ;; esac ;;
  gate-adjudicator)
    [ "$DG_IMPL_GATE" = true ] && DG_GP_SUBJECT=true
    case "${SPAWN_SHARD:-}" in [0-9]*/*" implementation") DG_GP_SUBJECT=true ;; esac
    # A STORYLESS ADJUDICATOR IS NO SUBJECT. gate-transition.sh runs one story per call, so a
    # gate dispatched over several stories or over none has no plan to cite, and its brief carries
    # no `story:` line (gate-validation.md "The slug names the one story"); that gate opens through
    # `gate-run.sh arms`, and every implementation gate 3 is one story (implementation.md). Residual, unbounded here and at
    # validate-gate-adjudication.sh (its series-form check treats the slug as optional and counts no
    # stories): a one-story implementation gate-3 adjudicator brief that omits its `story:` line is not
    # judged against a plan, and the gate-3 script arms then rest on the lead.
    [ "$DG_STORY" = true ] || DG_GP_SUBJECT=false ;;
esac
if [ "$DG_GP_SUBJECT" = true ]; then
  DG_GP_SENTINEL='<!-- ai-dlc: gate-transition-plan-required v1 -->'
  if grep -qxF -- "$DG_GP_SENTINEL" "$PROJECT_DIR/.claude/skills/ai-dlc/steps/implementation.md" 2>/dev/null; then
    AI_DLC_POS_SECTION_AWK='/^## Pipeline Position/{f=1;next} /^## /{f=0} f'
    AI_DLC_POS_BULLET_RE='^[[:space:]]*-[^:]*(current_step_file|current[ _]step|current[ _]phase)[^:]*:'
    AI_DLC_POS_LABEL_RE='^[^:]*(prior|superseded|retained history)'
    AI_DLC_POS_BASE_SED='s/[`*,.;:)]*$//; s|^.*/||'
    _dg_pb="$(awk "$AI_DLC_POS_SECTION_AWK" "$SPAWN_SNAPSHOT" 2>/dev/null \
      | grep -iE "$AI_DLC_POS_BULLET_RE" 2>/dev/null \
      | grep -ivE "$AI_DLC_POS_LABEL_RE" 2>/dev/null)"
    # Every live bullet reduced to its basename in ONE awk pass: the value after the first colon,
    # list and emphasis marks and an em-dash comment stripped, then the canonical basename sed.
    _dg_pbase=""
    if [ -n "$_dg_pb" ]; then
      _dg_pbase="$(printf '%s\n' "$_dg_pb" | sed -E 's/^[^:]*://; s/^[-*[:space:]]+//; s/[[:space:]]*$//' \
        | sed -E 's/^`([^`]+)`.*/\1/; s/^([^[:space:]]+)[[:space:]]+—.*/\1/' \
        | sed -E 's/^[`*]+//; s/[`*]+$//' | awk '{print $1}' | sed "$AI_DLC_POS_BASE_SED" \
        | awk 'NF && !seen[$0]++ { n++; b = $0 } END { if (n == 1) print b }')"
    fi
    DG_GP_STEP="$_dg_pbase"
    if [ -z "$DG_GP_STEP" ]; then
      DG_GP_NOTE="bl913 gate-plan deny inactive: Pipeline Position unresolved (EMPTY) -- _bmad-output/pipeline-snapshot.md names no single current_step_file, so this \`${ROLE}\` dispatch is not judged against a gate plan."
    elif [ "$DG_GP_STEP" = implementation.md ] || [ "$DG_GP_STEP" = gate-validation.md ]; then
      dg_gp_check
    fi
  fi
fi

# THE MARK LINE. A seat brief tells the teammate to close its deliverable with
#   <lead engine>/wait-for-deliverable.sh --mark <file> <step> <role> <shard> findings=<n>
# and the engine refuses any other last field ("the last field must be findings=<n>"), AFTER the
# teammate has done the work, so the lead's `--complete` beat then waits on a marker that never
# lands. Measured on the reference consumer: the dispatch prompts and the brief lines invoking
# `--mark` were scanned, and this predicate denies only the s319 deploy-validate briefs ending
# `rows=<n>`, which the QA teammate obeyed and the engine refused. ONE function, the only copy:
# the deny below and the `mark` ledger field both read its output, and the receipt drives it.
#
# THE PREDICATE, per INVOCATION: `wait-for-deliverable.sh` followed by whitespace, `--mark`,
# whitespace (so `--mark-repair` is not one). Every such invocation on a line is scanned, not only
# the first, and an invocation's text ends where the token carrying the next INVOCATION (engine name
# followed by `--mark`) begins, so a refused invocation anywhere on a line is seen, and a token that
# merely names the engine (`wait-for-deliverable.sh.log`) stays a field the engine reads. The text after `--mark` is cut at the first
# backtick, at a period followed by a space and an uppercase letter, or at a trailing period,
# because a brief sentence continues after the invocation. THE SHARD MASK: neither period cut fires
# inside the brief's own shard value (SPAWN_SHARD, canonical, passed as ENVIRON DG_MK) where the
# invocation carries it as its fourth field onward, word for word, so a key such as `8/8 ## 7. Quality
# gates` stays whole; the cut is computed on a copy with that span blanked out except a period ending it
# (a key ending `.` before ` Then` still ends the invocation there), and the original text is cut and split. A review shard's --mark word is its ordinal or `cross[-<n>]` (render-brief.sh MARK WORD),
# which carries no period, so it needs no mask. The cut text is split on blanks; with
# at least two fields (the file and one more), a LAST field shaped `name=...` that is not
# `findings=...` is a line the engine will refuse, and the dispatch is denied. A placeholder
# (`findings=<n>`, `findings=<number of RED verdicts>`) and prose (`... findings=0. Evidence`)
# pass. THE FIELD RULE: a line is WELL FORMED only when the engine's own arity and last-field
# check would ACCEPT it once its placeholders are filled -- at least five fields (the file plus
# <step> <role> <shard> and the last), counted after each `<...>` placeholder is read as one
# field, with the last EXACTLY `findings=<digits>` or `findings=<placeholder>`. So a template
# (`findings=<n>`, `findings=<number of RED verdicts>`) is well formed, and none of these is: a
# findings-less line, a bare `--mark <file>`, an arity-short `--mark <file> <step> findings=0`,
# prose naming the command (`... --mark yourself; the lead does.`), or `findings=0 (the last
# field must be ...)`, whose last field the engine reads as `findings=0)`. Nor is a line whose last
# field became `findings=...` only because a trailing period was cut: a teammate copies the period
# and the engine refuses `findings=0.`. `rendered` is printed only when EVERY triggering invocation
# is well formed, because a lead arming `--complete` on a brief with one refused invocation waits
# for a marker the engine never writes. Measured on the reference consumer's brief lines and
# invocations (some lines carry two), each driven through the engine as written, trailing period
# included, with its placeholders filled: the well-formed invocations seal (exit 0) and every
# other one is refused (exit 64). KNOWN NON-COVERAGE: a line that is not well formed is not DENIED either
# (the deny keys only on a `name=` last field that is not `findings=`); it only withholds the
# field. Prints nothing when no field is owed and none is denied, `rendered` as above, else four
# lines: `deny`, the offending field, the corrected line rendered from the offending one, and the
# offending line (first 400 bytes).
# FAIL-OPEN: an awk failure prints nothing, which is neither a deny nor a ledger field.
dg_mark_scan() {
  DG_MK="${SPAWN_SHARD:-}" LC_ALL=C awk '
function shard_mask(t,   n, kw, p, k, r, e, s) {
  if (MK == "") return t
  n = split(MK, kw, " ")
  match(t, /^[[:space:]]*/); p = RLENGTH + 1
  for (k = 1; k <= 3; k++) { r = substr(t, p); if (!match(r, /^[^[:space:]]+[[:space:]]+/)) return t; p += RLENGTH }
  e = p
  for (k = 1; k <= n; k++) {
    if (k > 1) { r = substr(t, e); if (!match(r, /^[[:space:]]+/)) return t; e += RLENGTH }
    r = substr(t, e); if (!match(r, /^[^[:space:]]+/) || substr(r, 1, RLENGTH) != kw[k]) return t; e += RLENGTH
  }
  if (e <= length(t) && substr(t, e, 1) !~ /[[:space:]]/) return t
  s = substr(t, p, e - p); gsub(/[^[:space:]]/, "_", s)
  if (substr(t, e - 1, 1) == ".") s = substr(s, 1, length(s) - 1) "."
  return substr(t, 1, p - 1) s substr(t, e)
}
function seat_tail(m,   q, t) {
  q = substr(m, 1, 1)
  if (length(m) > 1 && q == substr(m, length(m), 1) && (q == "\"" || q == "\047")) m = substr(m, 2, length(m) - 2)
  if (!match(m, /(^|\/)party-mode\/s[0-9]+\/[^\/]+$/)) return 0
  t = substr(m, RSTART); sub(/^\//, "", t); sub(/^party-mode\/s/, "", t)
  ST_N = t; sub(/\/.*/, "", ST_N); ST_B = t; sub(/^[0-9]+\//, "", ST_B)
  return 1
}
function seat_parse(b,   s) {
  s = b; sub(/[.]md$/, "", s)
  if (match(s, /-cross(-[0-9]+)?$/)) { PO = "cross"; s = substr(s, 1, RSTART - 1) }
  else if (match(s, /-[0-9]+$/)) { PO = substr(s, RSTART + 1) + 0; s = substr(s, 1, RSTART - 1) }
  else return 0
  if (!match(s, /-[^-]+$/) || RSTART == 1) return 0
  PS = substr(s, RSTART + 1); PT = substr(s, 1, RSTART - 1); return 1
}
    BEGIN { W = "wait-for-deliverable.sh"; trig = 0; good = 0; den = 0; MK = ENVIRON["DG_MK"] }
    den { next }
    {
      line = $0; s = line
      # One pass per INVOCATION: s is the text not yet scanned. The body below keeps the
      # indentation it had as a per-line rule, so its lines stay byte-identical.
      while (!den) {
      ps = s
      i = index(s, W)
      if (i == 0) break
      rest = substr(s, i + length(W))
      if (!match(rest, /[[:space:]]--mark[[:space:]]/)) break
      trig++
      t = substr(rest, RSTART + 7)
      s = t
      # An invocation ends where the token carrying the next engine name begins.
      q = (match(t, /wait-for-deliverable\.sh[[:space:]]--mark[[:space:]]/) ? RSTART : 0); if (q > 0) { t = substr(t, 1, q - 1); sub(/[^[:space:]]*$/, "", t) }
      L = length(t)
      c = length(t) + 1
      p = index(t, "`"); if (p > 0 && p < c) c = p
      tm = shard_mask(t)
      if (match(tm, /\. [A-Z]/) && RSTART < c) c = RSTART; if (substr(tm, length(tm)) == "." && length(tm) < c) c = length(tm)
      dot = (c == L && substr(t, L, 1) == ".")
      t = substr(t, 1, c - 1)
      sub(/^[[:space:]]+/, "", t); sub(/[[:space:]]+$/, "", t)
      mt = t
      n = (t == "") ? 0 : split(t, f, /[[:space:]]+/)
      if (n < 2) continue
      last = f[n]
      if (last ~ /^[A-Za-z_]+=/ && substr(last, 1, 9) != "findings=") {
        den = 1
        eng = substr(ps, 1, i - 1 + length(W)); sub(/^.*[[:space:]]/, "", eng); sub(/^[`"(]+/, "", eng)
        r = eng " --mark"
        for (k = 1; k < n; k++) r = r " " f[k]
        print "deny"; print last; print r " findings=<n>"; print substr(line, 1, 400)
      }
      g = t; gsub(/<[^>]*>/, "<x>", g)
      m = split(g, h, /[[:space:]]+/)
      if (m >= 5 && h[m] ~ /^findings=([0-9]+|<x>)$/ && !dot) good++
      }
    }
    END { if (trig == 1) { u = mt; while (match(u, "party-mode/s[0-9]+/[^[:space:]\"\047]+")) { f[1] = substr(u, RSTART, RLENGTH); u = substr(u, RSTART + RLENGTH) } } }
    END { if (!den && good > 0 && good == trig) { if (trig == 1 && f[1] !~ /</) { tl = seat_tail(f[1]); print "rendered\t" f[1]; print "seat\t" (tl ? ST_N : "-") "\t" (tl && seat_parse(ST_B) ? PS : "-") } else print "rendered" } }'
}
# THE SEAT FILE: when exactly ONE invocation triggered and it is well formed, `rendered` carries a
# tab and that invocation's seat file, and the row records it as `mark_file`. Several invocations
# record none: no single file is named, and the reference consumer's multi-mark briefs are all
# non-party. The value is the LAST `party-mode/s<digits>/<non-blank, non-quote>` match in that
# invocation's text (the first END block, which overwrites f[1] with it), else its <file> argument
# f[1] as split. A value containing `<` names no seat and prints bare `rendered`: it is an unfilled
# placeholder, whole (`<file>`) or cut by the split (`--mark <your file> ...` gives `<your`), and with
# no mark_file a lead brief with no `Deliverable:` line meets the Deliverable-line deny below instead
# of an In-Flight row whose deliverable is that placeholder. A `"` or `'` ends the tail: a brief that quotes its path would otherwise record a
# tail ending in the quote with no opening one, which the join cannot strip and which names no seat.
# The regex is a string so the apostrophe can be spelled \047 inside this single-quoted awk program.
# The TAIL IS EXTRACTED so a blank in the consumer's root cannot cut it: split on whitespace,
# `--mark /Users/n8/My Drive/graph/_bmad-output/party-mode/s321/x.md ...` gives f[1] = `/Users/n8/My`,
# which names no seat, and the join reads such a row as field-less. It is copied from the brief and
# is not proof the file exists; the reader (join-remediator-shards.sh seat_row_scan) keys on that
# tail alone. Taken by parameter expansion and one awk match loop, so the field costs no fork.
SPAWN_MARK=""
SPAWN_MARK_FILE=""
DG_SEAT_N=""
DG_SEAT_R=""
DG_MARK_OUT="$(printf '%s\n' "$PROMPT_X" | dg_mark_scan 2>/dev/null || true)"
case "$(printf '%s\n' "$DG_MARK_OUT" | sed -n 1p)" in
  deny)
    dg_deny "AI/DLC dispatch guard: refused a dispatch whose brief tells the teammate to run a \`--mark\` that wait-for-deliverable.sh will refuse after the work is done: the last field must be findings=<n> (got '$(printf '%s\n' "$DG_MARK_OUT" | sed -n 2p)'). The line: $(printf '%s\n' "$DG_MARK_OUT" | sed -n 4p) -- Re-dispatch with the line rendered as: $(printf '%s\n' "$DG_MARK_OUT" | sed -n 3p) -- the grammar is <lead engine>/wait-for-deliverable.sh --mark <file> <step> <role> <shard> findings=<n>, with <n> the number of findings in the file (0 when it carries none). Any other count goes in the deliverable, not on the marker line." ;;
  rendered*) SPAWN_MARK=rendered
    case "$DG_MARK_OUT" in "rendered"$'\t'?*)
      DG_L1="${DG_MARK_OUT%%$'\n'*}"; SPAWN_MARK_FILE="${DG_L1#*$'\t'}"
      DG_L2="${DG_MARK_OUT#*$'\n'}"; DG_L2="${DG_L2#seat$'\t'}"
      DG_SEAT_N="${DG_L2%%$'\t'*}"; DG_SEAT_R="${DG_L2##*$'\t'}" ;; esac ;;
esac

# THE PARTY SEAT DENY (see THE PARTY SEAT DENY in the CONTRACT header). Bash pattern matching only:
# the case prefilter keeps every non-party dispatch off it, and the arm itself forks nothing.
case "$PROMPT_X" in
  *party-mode/s*)
    DG_PS=on
    case "$ROLE" in ""|*-*) DG_PS="" ;; esac
    case "$PROMPT" in "Brief:"*|*$'\n'"Brief:"*) [ "${#PROMPT_X}" -gt "${#PROMPT}" ] || DG_PS="" ;; esac
    DG_PS_RE="party-mode/s[0-9]+/[^/[:space:]\"'\`]+-${ROLE}-([0-9]+|cross(-[0-9]+)?)\\.md"
    if [ -n "$DG_PS" ] && [[ $PROMPT_X =~ $DG_PS_RE ]]; then
      # THE ACCEPTANCE IS THE JOIN'S OWN SPLIT (seat_tail and seat_parse, bound to the join's copies by I56b): a
      # mark_file with a seat tail clears the deny only when it names a seat of THIS role and, when the sprint is
      # known, of this sprint (string compare); a mark_file with no tail clears nothing by itself, and only a valid
      # shard clears it. A valid shard never clears a wrong-role or wrong-sprint tail.
      DG_PS_OK=""
      case "${DG_SEAT_N:--}" in
        -) case "${SPAWN_SHARD:-}" in [0-9]*/[0-9]*" "*|cross/[0-9]*" "*) DG_PS_OK=1 ;; esac ;;
        *) if [ "$DG_SEAT_R" = "$ROLE" ] && { [ -z "${SPAWN_SPRINT:-}" ] || [ "$DG_SEAT_N" = "$SPAWN_SPRINT" ]; }; then DG_PS_OK=1; fi ;;
      esac
      [ -z "$DG_PS_OK" ] || DG_PS=""
    fi
    if [ -n "$DG_PS" ] && [[ $PROMPT_X =~ $DG_PS_RE ]]; then
      dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` dispatch, because its prompt names the party seat file ${BASH_REMATCH[0]} and its spawn-ledger row would carry neither a \`mark_file\` naming a seat of this role and sprint (recorded: ${SPAWN_MARK_FILE:-none}; no well-formed \`wait-for-deliverable.sh --mark\` line) nor a \`shard: <i>/<K>\` or \`shard: cross/<K>\` value (recorded: ${SPAWN_SHARD:-null}). The party join (join-remediator-shards.sh) refuses a seat file whose row carries neither, so this seat would be refused by the party join after the repair runs. Nothing was launched. Re-dispatch the seat with \`role: ${ROLE}\` plus a \`Brief: <path>\` line naming a brief under _bmad-output/planning-artifacts/ that carries its \`<lead engine>/wait-for-deliverable.sh --mark <seat file> <step> ${ROLE} <shard> findings=<n>\` line and a \`shard: <i>/<K> <part-key>\` line (the one cross seat: \`shard: cross/<K> g1/1 <ordinals>\`), as \`gen-round-briefs.sh --round party\` writes them."
    fi ;;
esac

# THE DELIVERABLE-LINE DENY (BL-819). ai-dlc-inflight-row.sh writes the lead's In-Flight row at
# PostToolUse from the brief's `Deliverable: <path>` line, else from the ledger row's mark_file, and
# with neither it writes NO row and exits 2 telling the lead to write the row by hand.
# _gate-procedures.md already requires that line in every brief that owns a row. Measured on graph's
# s322 lead transcripts (2026-11-09T00:00Z to 2026-11-11T10:30Z, all 442 lead Agent calls, every
# prompt replayed through the hook's own deliverable_of): 348 lacked the line, the hook raised 260
# "in-flight row NOT written" errors, and each error cost the lead hand-written --row-add calls (with
# --dispatch-ts lookups, different-cells refusals and --row-replace repairs). A deny here costs one
# re-sent Agent call, which carries the line; nothing launches, so nothing needs a row.
#
# SUBJECT: a LEAD dispatch (no payload agent_id) of a role with a readable team-role file (a
# `general-purpose` helper has none and is no pipeline teammate), whose prompt yields no path to
# deliverable_of and whose brief gives no mark_file (SPAWN_MARK_FILE, the hook's own fallback). So
# the refused set is INSIDE the set the hook answers with "row NOT written", and a dispatch whose
# row the hook can write passes. It is NARROWER than that set by one class: a lead dispatch whose
# role has no readable team-role file still reaches the hook's error. Replayed over the s322 corpus:
# all 260 hook-error dispatches refused, and the 5 other refusals never launched.
# NOT JUDGED, each exactly where the hook writes no row and asks for none: a nested spawn; an
# explicit `run_in_background: false` (a foreground call returns completed, and the hook writes no row
# for a completed dispatch with no deliverable); no snapshot file; the era sentence absent from the
# step file (the hook's ERA GATE); an /ai-dlc-update session (the hook's UPDATER GATE).
# ORDER: placed BEFORE the spawn-ledger append, as every deny in this guard is, so a refused dispatch
# leaves no ledger row for Check 22 or the waiter to read. The cheap tests run first; the transcript
# scan runs only for a dispatch that would otherwise be refused.
# deliverable_of IS SHARED BYTE-IDENTICALLY with ai-dlc-inflight-row.sh, and the dispatch-model-guard
# fixture binds the two copies. A copy, not a sourced helper, for I25's reason.
deliverable_of() {
  LC_ALL=C awk '
    /^Deliverable:/ {
      sub(/^Deliverable:[[:blank:]]*/, "")
      n = split($0, w, /[[:blank:]]+/)
      for (i = 1; i <= n; i++) {
        t = w[i]; gsub(/`/, "", t); sub(/^[(]+/, "", t); sub(/[.,;:)]+$/, "", t)
        if (t == "" || index(t, "|")) continue
        if (t ~ /\// || t ~ /\.[A-Za-z0-9]+$/) { print t; exit }
      }
      exit
    }'
}
DG_DL_ERA='rows are written by the ai-dlc-inflight-row hook'
DG_DL_SNAP="$PROJECT_DIR/_bmad-output/pipeline-snapshot.md"
if [ -z "$DG_AGENT_ID" ] && [ "$ROLE_FILE_READABLE" = true ] && [ -z "$SPAWN_MARK_FILE" ] && [ -f "$DG_DL_SNAP" ] \
   && [ "$(printf '%s' "$INPUT" | jq -r '.tool_input.run_in_background | tostring' 2>/dev/null)" != false ] \
   && grep -qF -- "$DG_DL_ERA" "$PROJECT_DIR/.claude/skills/ai-dlc/steps/_gate-procedures.md" 2>/dev/null \
   && [ -z "$(printf '%s\n' "$PROMPT_X" | deliverable_of 2>/dev/null)" ]; then
  LAST_SKILL=""
  TRANSCRIPT="$DG_TRANSCRIPT"
  if [ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ]; then
    # >>> I126 SESSION-MARKER SCAN: the next line, byte-identical in every bound hook >>>
    LAST_SKILL=$(grep -av '^{"type":"api-request-blob"' "$TRANSCRIPT" 2>/dev/null | grep -aoE '"role":"user","content":"<command-message>ai-dlc(-update)?</command-message>\\n<command-name>/ai-dlc(-update)?</command-name>|"name":"Skill","input":\{"skill":"ai-dlc(-update)?"')
  fi
  case "$LAST_SKILL" in
    *'/ai-dlc-update</command-name>'|*'"skill":"ai-dlc-update"') ;;
    *) dg_deny "AI/DLC dispatch guard: refused a \`${ROLE}\` dispatch, because its brief carries no \`Deliverable: <path>\` line, so ai-dlc-inflight-row.sh could write no In-Flight row for it and you would write that row by hand. Nothing was launched. Re-send the same dispatch with one line at the start of a line in the prompt: \`Deliverable: <the one path this teammate writes>\` (the path the brief already names, never an invented one; a sharded dispatch names its own shard path; several files: the primary one). A \`--mark\` line whose file argument still carries a \`<...>\` placeholder (such as \`<your file>\`) names no file for the row: fill in the real path, or add the \`Deliverable:\` line. The hook then writes the row with its dispatched-at stamp. A dispatch with no file to wait on (a commit, an edit set, a reply) is run in the foreground with \`run_in_background: false\`, which this check does not judge. Grammar: the FIRST line beginning \`Deliverable:\`, its first token carrying a \`/\` or a dotted extension (_gate-procedures.md, Sub-step snapshot update, item 3)." ;;
  esac
fi

mkdir -p "$SPAWN_STATE_DIR" 2>/dev/null || true
jq -nc \
   --arg ts "$(date -u +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || true)" \
   --arg sprint "${SPAWN_SPRINT:-}" \
   --arg name "${SPAWN_NAME:-}" \
   --arg role "$ROLE" \
   --arg pinned "${SPAWN_PINS:-}" \
   --arg tier "${EXPECT:-}" \
   --arg req "${REQUESTED:-}" \
   --arg bound "$SPAWN_BOUND" \
   --arg effort "${SPAWN_EFFORT:-}" \
   --arg tui "${SPAWN_TUI:-}" \
   --arg stripped "${SPAWN_NAME_STRIPPED:-}" \
   --arg via "${CONTRACT_VIA:-}" \
   --arg shard "${SPAWN_SHARD:-}" \
   --arg shardraw "${SPAWN_SHARD_RAW:-}" \
   --arg parent "${DG_AGENT_ID:-}" \
   --arg mark "${SPAWN_MARK:-}" \
   --arg markfile "${SPAWN_MARK_FILE:-}" \
   --arg rem "${SPAWN_REMEDIATES:-}" \
   --arg reminv "${SPAWN_REMEDIATES_INVALID:-}" \
   --argjson cited "$ROLE_CONTRACT_CITED" \
   --argjson readable "$ROLE_FILE_READABLE" \
   --argjson defbound "$DEFINITION_BOUND" \
   --argjson defstale "$DEFINITION_STALE" '{
     v: 1, ts: $ts,
     sprint: (if $sprint == "" then null else ($sprint | tonumber? // null) end),
     name: (if $name == "" then null else $name end),
     role: $role,
     model_pinned: (if $pinned == "" then null else $pinned end),
     tier_pinned: (if $tier == "" then null else $tier end),
     model_requested: (if $req == "" then null else $req end),
     model_bound: $bound,
     # Mirrors `model_bound` above: the DISPATCH, not the config. Non-null only on a
     # definition-bound row, where the harness applies the `effort:` key of the rendered
     # definition; null everywhere else, because no other path binds an effort at all.
     # NO APOSTROPHE IN THIS COMMENT: the whole object is one single-quoted
     # shell argument, so a possessive here CLOSES it and bash reports a syntax error.
     effort_bound: (if $effort == "" then null else $effort end),
     role_contract_cited: $cited,
     # WHICH carrier delivered the Rule 19(b) line: prompt or definition, null when
     # neither did. Delivery at dispatch only, never a read. NO APOSTROPHE HERE either.
     contract_via: (if $via == "" then null else $via end),
     role_file_readable: $readable,
     definition_bound: $defbound,
     definition_stale: $defstale,
     name_stripped: (if $stripped == "" then null else $stripped end),
     tool_use_id: (if $tui == "" then null else $tui end),
     # WHO ISSUED THE CALL: the payload agent_id, which the harness sets only on a call made
     # from inside a subagent, so the EMPTY STRING is the lead and is never null. A join that
     # counts writers attributes a nested spawn to the agent that dispatched it through this
     # key. A row with no such KEY was written by an older guard and says nothing about its
     # issuer. NO APOSTROPHE HERE either.
     parent_agent_id: $parent,
     # The brief shard line, canonicalised; null when absent, repeated or unparseable. The KEY
     # is always written, because its absence is how Check 22 recognises an older guard row.
     shard: (if $shard == "" then null else $shard end),
     # The LEGACY boundary of merge-adversarial-shards.sh: a shard whose invoked_at falls outside
     # its dispatch and its last write is REFUSED only when its dispatch row carries this key, and
     # WARNed otherwise, so a shard dispatched by an older guard merges. Written here, at PreToolUse,
     # where no shard can write it. NO APOSTROPHE HERE either.
     invoked_bound: true
   }
   # The lead text of an invented exception, written ONLY beside that value, so its presence
   # is itself the marker Check 22 arm S3 prints from. NO APOSTROPHE HERE either.
   | if $shard == "invalid-exception" then . + {shard_raw: $shardraw} else . end
   # `mark: "rendered"` ONLY when the brief carries a `--mark` line dg_mark_scan triggered on
   # and did not deny: the lead arms a `--complete` beat only for a row that carries it, and a
   # row without the KEY gets a bare beat. Derived from the brief bytes, never claimed by a hand.
   # NO APOSTROPHE HERE either.
   | if $mark != "" then . + {mark: $mark} else . end
   # `mark_file` ONLY beside `mark` and only for a brief with exactly one invocation: the path
   # argument COPIED FROM THE BRIEF as written, never proof that the file exists. The seat-row
   # join matches a row carrying it to the one seat file its tail names. NO APOSTROPHE HERE either.
   | if $markfile != "" then . + {mark_file: $markfile} else . end
   # `remediates` ONLY when the brief carries exactly one THE REMEDIATES LINE, and
   # `remediates_invalid` ONLY when it carries more than one; a row with neither KEY named
   # nothing. Intent, not a remedy: validate-spawn-ledger.sh decides. NO APOSTROPHE HERE either.
   | if $rem != "" then . + {remediates: $rem} else . end
   | if $reminv != "" then . + {remediates_invalid: $reminv} else . end' >> "$SPAWN_LEDGER" 2>/dev/null || _sl_rc=$?
# A failed append is recorded in _sl_rc and never blocks a dispatch: nothing reads it, and the hook goes on.
# --- end SPAWN LEDGER ---------------------------------------------------------

# THE SERIAL-REPAIR SEAL WARN (BL-541). A remediator brief whose --mark file is a serial repair record seals with
# --mark instead of --mark-repair, so the record never gets repair-complete: serial and a --complete-repair join
# waits. WARN only (context, never a decision, never on a denied dispatch: every dg_deny exits before this line,
# which also sits after the ledger append, so the row is unchanged). It joins DG_GP_NOTE, the one accumulator read by
# dg_gp_note_only (no-correction path, unreadable role file) and by emit() (correcting path). Fail-open; case and
# parameter expansion only, no fork or exec.
# Predicate: ROLE remediator, SPAWN_MARK_FILE set (dg_mark_scan, exactly one well-formed --mark), SPAWN_SHARD null or
# none (...) (invalid-exception excluded): the population of say_seat_seal_on_serial, wait-for-deliverable.sh:2455-2458.
# Path rule COPIED from wait-for-deliverable.sh:2448-2452 (the hook cannot source df_norm_; a relative path gets a
# leading / so a leading shards/ is caught; a .. segment, backslash or < never matches; */shards/* excluded; basename
# *-repair-p<digits>.md). DIVERGENCE: the waiter makes an absolute path root-relative only under the project root
# and drops one outside it; this hook applies NO root test, so an absolute mark_file in a sibling worktree is
# judged. The two copies are not bound byte-for-byte; they may diverge.
# NOT COVERED, not judged: several --mark invocations (no mark_file recorded); a brief with no --mark at all;
# --mark <record> <pass> (the engine refuses it loudly); a wrong-arity --mark-repair; i/n-sharded remediators writing
# outside shards/; nested spawns.
if [ "$ROLE" = remediator ] && [ -n "$SPAWN_MARK_FILE" ]; then
  case "$SPAWN_SHARD" in
    ""|none*)
      dg_sr_p="/$SPAWN_MARK_FILE"
      dg_sr_b="${SPAWN_MARK_FILE##*/}"
      case "$dg_sr_p" in */..|*/../*|*\\*|*"<"*|*/shards/*) dg_sr_b="" ;; esac
      case "$dg_sr_b" in *-repair-p*.md)
        dg_sr_n="${dg_sr_b##*-repair-p}"; dg_sr_n="${dg_sr_n%.md}"
        case "$dg_sr_n" in ""|*[!0-9]*) ;; *)
          DG_GP_NOTE="${DG_GP_NOTE:+$DG_GP_NOTE — }WARN: this remediator brief seals the serial repair record ${SPAWN_MARK_FILE} with --mark, so the record will not carry repair-complete: serial. When this call returns its agentId, message the agent to close with the engine path your brief names, wait-for-deliverable.sh --mark-repair ${SPAWN_MARK_FILE} ${dg_sr_n}, instead of --mark, and join ${SPAWN_MARK_FILE} with --complete-repair --dispatch <agentId> (a plain --complete beat waits for a seat-complete: line that never comes)." ;;
        esac ;;
      esac ;;
  esac
fi

# THE GATE-PLAN NOTE (an EMPTY position) reaches the lead as context only, with no
# decision, on a dispatch the guard does not otherwise correct; a correcting dispatch carries it
# inside emit()'s context instead. A note that cannot be built is dropped: it never blocks.
dg_gp_note_only() {
  local c
  _AI_DLC_PROV="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-context-provenance.sh"
  if [ -r "$_AI_DLC_PROV" ]; then . "$_AI_DLC_PROV"
  else ai_dlc_provenance_wrap() { printf %s "${3:-}"; }; fi
  c="$(ai_dlc_provenance_wrap ai-dlc-dispatch-guard PreToolUse "dispatch-guard: $DG_GP_NOTE")"
  jq -n --arg ctx "$c" '{hookSpecificOutput: {hookEventName: "PreToolUse", additionalContext: $ctx}}' 2>/dev/null
  exit 0
}
# An unreadable role file is recorded above and never corrected blind: the one amendment left is the
# removal of an incoming base-currency line.
[ "$ROLE_FILE_READABLE" = true ] || { NEEDS_MODEL=false; NEEDS_TYPE=false; }
if [ -n "$DG_GP_NOTE" ]; then
  [ "$NEEDS_MODEL" = true ] || [ "$NEEDS_TYPE" = true ] || [ -n "$DG_INJECT_TI" ] || [ -n "$DG_BASE_TI" ] || dg_gp_note_only
fi

# Nothing to set — exit 0 with no decision.
[ "$NEEDS_MODEL" = true ] || [ "$NEEDS_TYPE" = true ] || [ -n "$DG_INJECT_TI" ] || [ -n "$DG_BASE_TI" ] || exit 0

# OTHERWISE the model is ABSENT, a WRONG key, or a value that does not carry the pinned key —
# none of which is what the role file pins. SET it, do not deny it. This is the v0.79.x flip:
# the guard used to DENY here and make the lead re-dispatch, which cost a round trip AND depended on
# the lead recalling Rule 19(a) — and the failure that motivated this was a no-param spawn on a
# RESUMED session, exactly where that recall is weakest. Now the guard binds the model itself, from
# the role file (the single source of truth), so the dispatch is first-time-correct with nothing
# required in the lead's context.
#
# WHY THIS IS SAFE (does not force-approve). PreToolUse merges every matching hook's verdict
# most-restrictive-first — deny > defer > ask > allow (hooks docs). `allow` is the LEAST restrictive,
# so it cannot override another hook's `deny` (the Rule 29 pause hook still blocks a spawn while
# paused) nor a settings `permissions.deny` rule. We emit `allow` ONLY on the correcting path, and
# ONLY to carry `updatedInput`; a dispatch with nothing to amend never reaches here, so its
# approval posture is untouched. An escalated dispatch whose base copy is current is always amended,
# with the base-currency line. If jq cannot build the corrected input, FAIL OPEN (exit 0) rather
# than emit a broken decision.
emit() {
  local note reason ctx updated jqargs
  updated="${DG_BASE_TI:-${DG_INJECT_TI:-$(printf '%s' "$INPUT" | jq -c '.tool_input' 2>/dev/null)}}"
  [ -n "$updated" ] || exit 0

  note=""
  if [ "$NEEDS_MODEL" = true ]; then
    if [ -z "$REQUESTED" ]; then
      note="no \`model\` param was passed"
    else
      note="\`model: \"$REQUESTED\"\` did not carry the configured key \`${EXPECT}\`"
    fi
    updated="$(printf '%s' "$updated" | jq -c --arg m "$EXPECT" '. + {model: $m}' 2>/dev/null)"
    [ -n "$updated" ] || exit 0
  fi

  # THE DEFINITION-BOUND REWRITE. `subagent_type` becomes the role, and `name` and `model`
  # are DELETED — `del()` and not set-to-null, because the harness reads the KEY's presence
  # and a null `name` is still a `name`. One jq for all three so a partial application is
  # not constructible: a rewrite that set the type and left the name would route to the
  # teammate runner under a definition it cannot apply the effort of, which is the exact
  # state this release exists to leave.
  if [ "$NEEDS_TYPE" = true ]; then
    updated="$(printf '%s' "$updated" | jq -c --arg t "$ROLE" \
      '. + {subagent_type: $t} | del(.name) | del(.model)' 2>/dev/null)"
    [ -n "$updated" ] || exit 0
  fi

  reason="AI/DLC dispatch guard: bound \`${ROLE}\` from \`aiDlcRoles.${ROLE}\` in .claude/settings.json."
  [ "$ROLE_FILE_READABLE" = true ] || reason="AI/DLC dispatch guard: the role file of \`${ROLE}\` is not readable, so nothing was bound."
  [ "$NEEDS_MODEL" = true ] && reason="${reason} Set \`model\` to \"${EXPECT}\" (${PIN_MODEL}) — ${note}."
  [ "$NEEDS_TYPE" = true ] && reason="${reason} Set \`subagent_type\` to \"${ROLE}\" and removed \`name\` and \`model\`, so .claude/agents/${ROLE}.md is selected: a definition binds the role's effort, which no tool parameter can, and a \`name\` routes the spawn to the teammate runner that drops it."
  [ -n "$DG_INJECT_TI" ] && reason="${reason} Added the Rule 19(b) role-contract line for \`.claude/team-roles/${ROLE}.md\` to the head of the prompt, because the selected .claude/agents/${ROLE}.md is not a current carrier for this session (no snapshot of it taken at this session's start, or its embedded contract differs from the role file)."
  if [ "$DG_BASE_CURRENT" = true ]; then
    reason="${reason} Opened the prompt with \`base-contract-current: ${_dg_base}\`, because the copy of the base contract this session loaded equals the installed role file."
  elif [ -n "$DG_BASE_TI" ]; then
    reason="${reason} Removed a \`base-contract-current:\` line from the prompt: only this guard writes it, and it did not find the base copy current."
  fi
  reason="${reason} Config is authoritative for both; a call site does not override it. To change either value, edit that config entry."

  ctx="dispatch-guard: ${ROLE} bound from aiDlcRoles.${ROLE}"
  [ "$ROLE_FILE_READABLE" = true ] || ctx="dispatch-guard: ${ROLE} not bound, its role file is not readable"
  [ "$NEEDS_MODEL" = true ] && ctx="${ctx} — model=${EXPECT} (${PIN_MODEL}), requested: ${REQUESTED:-<absent>}"
  [ "$NEEDS_TYPE" = true ] && ctx="${ctx} — subagent_type=${ROLE} (definition .claude/agents/${ROLE}.md: model=${DEF_MODEL}, effort=${DEF_EFFORT:-<none>}); name and model params removed"
  [ -n "$DG_INJECT_TI" ] && ctx="${ctx} — the Rule 19(b) line for .claude/team-roles/${ROLE}.md was added to the prompt: the definition is not a current role-contract carrier for this session"
  if [ "$DG_BASE_CURRENT" = true ]; then ctx="${ctx} — the prompt opens with base-contract-current: ${_dg_base}"
  elif [ -n "$DG_BASE_TI" ]; then ctx="${ctx} — an incoming base-contract-current: line was removed from the prompt"; fi
  # THE MISSING DEFINITION IS REPORTED, NOT SILENTLY TOLERATED, and the remedy is NAMED.
  # On these paths the configured effort reaches the teammate through NOTHING, so a lead
  # reading its own context can see that the binding did not happen and can run the
  # renderer. A STALE render is reported separately: the two have different remedies
  # (render one vs re-render the drifted one) and reading them as one state is how a
  # drifted definition gets left in place.
  #
  # REPORTED ONLY ON A DISPATCH THE GUARD WAS ALREADY CORRECTING, because `additionalContext`
  # rides on an emission and an emission changes a call's approval posture. A dispatch that
  # needs no correction is left alone even though its effort is unbound; `render-agent-
  # definitions.sh` and its own fixture are where an unrendered role is caught for every
  # dispatch rather than for the correcting ones.
  if [ "$DEFINITION_STALE" = true ]; then
    ctx="${ctx} — NOTE: .claude/agents/${ROLE}.md is STALE (it declares model=${DEF_MODEL:-<none>}/effort=${DEF_EFFORT:-<none>} against aiDlcRoles.${ROLE}'s ${EXPECT:-<none>}/${PIN_EFFORT:-<none>}), so it was NOT selected and nothing binds this role's effort. Re-render: scripts/ai-dlc/render-agent-definitions.sh"
  elif [ "$DEFINITION_BOUND" != true ] && [ -n "$PIN_EFFORT" ]; then
    ctx="${ctx} — NOTE: no rendered .claude/agents/${ROLE}.md, so the configured effort (${PIN_EFFORT}) binds nothing and this teammate runs at whatever effort its session resolved. Render it: scripts/ai-dlc/render-agent-definitions.sh"
  fi

  [ -n "$DG_GP_NOTE" ] && ctx="${ctx} — ${DG_GP_NOTE}"

  # PROVENANCE MARKER -- PC-S306-UNSOLICITED-CONTEXT-HAS-NO-PROVENANCE-SIGNAL. The
  # library is a SIBLING in both layouts (core/hooks/, .claude/hooks/), so this is a
  # same-directory read and never a walk up from a resolved path. Fail-open: a hook
  # that cannot mark its output still emits it.
  _AI_DLC_PROV="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-context-provenance.sh"
  if [ -r "$_AI_DLC_PROV" ]; then . "$_AI_DLC_PROV"
  else ai_dlc_provenance_wrap() { printf %s "${3:-}"; }; fi
  ctx="$(ai_dlc_provenance_wrap ai-dlc-dispatch-guard PreToolUse "$ctx")"

  jq -n --arg reason "$reason" --arg ctx "$ctx" --argjson ui "$updated" '{
    hookSpecificOutput: {
      hookEventName: "PreToolUse",
      permissionDecision: "allow",
      permissionDecisionReason: $reason,
      updatedInput: $ui,
      additionalContext: $ctx
    }
  }'
  exit 0
}
emit
}
# Loadable: a source defines dg_main and runs nothing; the harness runs the file, and the guard stands.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
dg_main "$@"
