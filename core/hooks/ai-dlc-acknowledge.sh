#!/bin/bash
#
# AI/DLC Operator-Acknowledgement Hook (Rule 29)
#
# PURPOSE
# Gives the pause flag teeth. `ai-dlc-pause.sh` (UserPromptSubmit) creates
# _bmad-output/pipeline-paused.flag on every operator message and instructs
# the lead not to execute pipeline steps while it exists. Until now NOTHING
# enforced that: the flag was read only by the Stop hook (ai-dlc-continue.sh)
# and the driver signal. The lead -- simultaneously under Rule 3 ("Keep
# working. Do not ask if you should continue.") and the Stop hook's forced-
# continuation reason -- routinely steamrolled the operator's message, which
# arrives mid-turn alongside a tool result and is easy to ignore.
#
# This hook denies PIPELINE-ADVANCING tool calls while the flag exists. The
# lead must deal with the operator before it can advance.
#
# DECISION ORDER (first match wins)
# 1. no snapshot            -> allow (no active pipeline; same gating as pause.sh)
# 2. no pause flag          -> allow (autonomous mode; the common path)
# 3. tool is pipeline-      -> DENY with a reason telling the lead to answer
#    advancing                 the operator, then clear the flag to resume
# 4. default                -> allow (read-only work + the flag-clearing rm)
#
# THE ENFORCEMENT SURFACE (deliberately narrow -- Rule 26 minimum mechanism)
# Denied:  Agent, Skill, TaskCreate, and Write/Edit under _bmad-output/.
#          Per Rule 28 delegation is the default, so the lead cannot advance
#          the pipeline without one of these. This is the whole surface.
#          Four exceptions, all in Check 3: a dispatched teammate's (agent_id)
#          Write/Edit under _bmad-output/ is allowed and logged; its `Skill`
#          call is allowed (not logged) unless the skill is `ai-dlc*`; in an
#          /ai-dlc-update session the whole surface is allowed and NOT logged --
#          its dispatches and its writes alike, since the updater advances no sprint;
#          and the LEAD's own Agent/Task dispatch of the built-in `Explore` subagent
#          (exact `subagent_type: "Explore"`, no `name` or `team_name` in the call,
#          no `team-roles/<role>.md` citation in its prompt, and no agent definition
#          whose frontmatter `name:` is Explore under `.claude/agents/` or
#          `$HOME/.claude/agents/`) is allowed and NOT logged. Explore carries no
#          Agent, Edit, Write or NotebookEdit, so it adds nothing the lead's own
#          allowed Bash lacks. Its own Skill calls follow the teammate rule
#          (denied when `ai-dlc*`, except `ai-dlc-update`). Every other dispatch,
#          `ops` included, is denied. A Rule 8 STOP (Check 2a) denies Explore too.
# Allowed: Read, Grep, Glob, Bash, and everything else -- so the lead can
#          investigate the operator's question, AND so it can always run
#          `handoff-run.sh clear-pause` to resume. Allowing Bash
#          is what makes deadlock impossible.
#
# WHY NOT DENY EVERYTHING
# A hook that denied Bash too would trap the lead: the sanctioned resume path
# (SKILL.md INITIALIZATION) is one script call via Bash. Denying it would wedge the
# pipeline permanently. The escape hatch must stay open.
#
# OUTPUT
# - Appends to: _bmad-output/pipeline-continuation-log.md (event: ACK_DENIED)
# - JSON to stdout on deny: permissionDecision + reason
# - Exit 0 in all cases (the deny is in the JSON body)
#
# INSTALL
# 1. Place at .claude/hooks/ai-dlc-acknowledge.sh
# 2. chmod +x .claude/hooks/ai-dlc-acknowledge.sh
# 3. Add to .claude/settings.json hooks under "PreToolUse" with
#    "matcher": "Agent|Task|Skill|TaskCreate|Write|Edit|MultiEdit|NotebookEdit"
# 4. Restart Claude Code; verify with /hooks

ack_main() {
set -u

PROJECT_DIR="${CLAUDE_PROJECT_DIR:-.}"
SNAPSHOT_FILE="${PROJECT_DIR}/_bmad-output/pipeline-snapshot.md"
LOG_DIR="${PROJECT_DIR}/_bmad-output"
LOG_FILE="${LOG_DIR}/pipeline-continuation-log.md"
PAUSE_FLAG="${LOG_DIR}/pipeline-paused.flag"

INPUT=$(cat)
SESSION_ID=$(echo "$INPUT" | jq -r '.session_id // empty')
TOOL_NAME=$(echo "$INPUT" | jq -r '.tool_name // empty')
TRANSCRIPT=$(echo "$INPUT" | jq -r '.transcript_path // empty')
# THE ACTOR. The harness sets this only on a tool call made INSIDE a dispatched teammate (an
# `Agent` child); the lead's own calls carry none. `ai-dlc-gate-remediation-guard.sh:744` and
# `ai-dlc-context-sensor.sh:182` read the same field for the same question. Read here, beside
# the transcript path, because the two are a PAIR on a teammate's call: the path is the LEAD's
# session file, never the teammate's own -- see Check 2z below.
AGENT_ID=$(echo "$INPUT" | jq -r '.agent_id // empty')
TIMESTAMP=$(date -u +"%Y-%m-%dT%H:%M:%SZ")

# -----------------------------------------------------------------------------
# Which skill is this session running?
#
# `/ai-dlc-update` is NOT `/ai-dlc`. It advances no sprint, passes no gate, and
# runs precisely when the pipeline is parked -- which is exactly when the pause
# flag is set. Denying its dispatches because "the pipeline is PAUSED" blocks a
# skill that has no pipeline to pause, and the flag it trips over is usually the
# one a HANDOFF left behind.
#
# This was already understood for the updater's file WRITES (see the
# _bmad-output/ai-dlc-update/ carve-out below) and never extended to its
# DISPATCHES -- while the updater's whole design is a fan-out ("dispatch ONE
# generic agent per file", ai-dlc-update/SKILL.md). So it was denied, and the
# model routed around the denial by doing the work INLINE in the lead, which
# defeats the offload the dispatch existed for and inflates the very context the
# updater is meant to protect. A guardrail that is trivially routed around is not
# a guardrail; it is a tax on the honest path.
#
# Detected from the transcript rather than a marker file. A marker would need a
# lifecycle -- create, delete, and a story for the crash in between -- and a
# stale-flag-with-a-lifecycle is the bug being fixed here, not a tool to fix it
# with. The transcript is self-healing: whichever skill was invoked LAST is the
# one in play. A session that runs /ai-dlc-update and then /ai-dlc resume is a
# pipeline session again, and the pause gate applies to it in full.
#
# THREE SIGNALS, AND THEY ARE DISJOINT -- NONE OF THEM COVERS BOTH INVOCATION
# PATHS. This is the whole of the defect the reference consumer filed as
# PC-S331: the carve-out never fired on a run where the AGENT invoked the skill
# rather than the operator typing it, so the first dispatch was denied every
# time. Measured live, one headless session per arm, probe on PreToolUse:
#
#   the operator types /ai-dlc-update   marker PRESENT, no Skill tool_use exists
#                                       at all -- a typed slash command loads the
#                                       skill directly and calls no tool
#   the agent calls Skill(ai-dlc-update)  marker NEVER written, not at the
#                                       dispatch and not anywhere later in the
#                                       session; and at the dispatch itself the
#                                       transcript does not yet carry the
#                                       tool_use line either (12 lines, both
#                                       absent) -- it is flushed by the time the
#                                       NEXT tool call runs (17 lines, present)
#
# So the transcript cannot answer for the agent-driven dispatch (nothing is
# there yet) and the payload cannot answer for anything that is not a Skill call
# (Agent/Task/Write carry no `.tool_input.skill`) -- and the updater's own design
# is a fan-out of Agent calls, "dispatch ONE generic agent per file". Both are
# required, and the marker arm stays because it is the ONLY signal a typed
# invocation produces.
#
# THE PAYLOAD IS APPLIED AFTER THE SCAN, AND THE ORDER IS LOAD-BEARING. The
# transcript is one tool call stale by construction, so on the dispatch that
# switches skills it still names the PREVIOUS one. The payload is the current
# call; the recency rule above means it wins.
# -----------------------------------------------------------------------------
# -----------------------------------------------------------------------------
# Check 1: no active pipeline -> allow
# -----------------------------------------------------------------------------
# ORDERING IS LOAD-BEARING. This guard precedes the transcript scan below because
# the scan is the expensive part of this hook and the guard is free. The hook
# fires on Agent|Task|Skill|TaskCreate|Write|Edit|MultiEdit|NotebookEdit -- 10271
# such calls over 30 days on the reference consumer, against transcripts that run
# p90 4.3MB and reach 27.7MB. Scanning before knowing whether there is a pipeline
# at all charged every non-pipeline session in the project for a question only a
# pipeline session asks. `ai-dlc-context-sensor.sh` already bails on no-snapshot
# before it reads a byte of transcript, and names the hazard at its own read site:
# a full scan "often is real hot-path latency". Same discipline, same reason.
[ -f "$SNAPSHOT_FILE" ] || exit 0

UPDATER_SESSION=0
# A SEPARATE, POSITIVE SIGNAL, AND IT IS NOT THE COMPLEMENT OF THE ONE ABOVE.
# `UPDATER_SESSION=0` means "not the updater", which a session that invoked NO ai-dlc skill
# at all also satisfies -- it is the initial value. Check 2z's whole justification is that
# `SKILL.md` INITIALIZATION binds a session that LOADED SKILL.md, so it must ask whether one
# did, not whether one is something else. Measured on the reference consumer's 171
# transcripts while this arm was being written: gating on `UPDATER_SESSION=0` fires on 46
# sessions that never invoked `/ai-dlc`, 12 of which issued a Write or Edit and would have
# been denied -- ordinary non-pipeline sessions, in a repo where the snapshot exists and the
# hook is installed, told to read a router they have no reason to read.
AIDLC_SESSION=0
if [ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ]; then
  # ONE PASS OVER THE FILE, FOUR FORMS. The first grep drops `api-request-blob` lines: the
  # harness writes them as copies of EARLIER messages, so a marker in one is not a new
  # invocation. The second prints every marker left, one per line, in file order. The
  # question is "whichever skill was invoked LAST", and every `case` pattern below is
  # `*<suffix>`, so the last marker in the value decides. `-a` on both: without it a NUL
  # byte in the transcript makes grep treat the file as binary and hide a real marker.
  #
  # The closing tag is part of both command-name patterns and the closing QUOTE
  # is part of both tool_use patterns, so `/ai-dlc` cannot match an
  # `/ai-dlc-update` line in either family.
  #
  # THE TOOL_USE FORM IS STRUCTURAL, NOT A MENTION. `"name":"Skill","input":{` is
  # the serialization of a real tool_use block; a transcript that merely QUOTES
  # the string carries it inside a JSON string, where every quote is
  # backslash-escaped and this pattern cannot match. Measured over 498 local
  # transcripts: 69 carry a real Skill(ai-dlc*) tool_use, the pattern matches
  # exactly those 69 and 0 others -- and the control is that the session which
  # wrote this comment mentions the string four times and matches zero.
  #
  # THE TYPED FORM IS ANCHORED ON THE HARNESS'S OWN USER RECORD, AND THE BARE MARKER WAS
  # NOT STRUCTURAL. JSON escapes quotes, not `<` or `>`, so `<command-name>/ai-dlc-update
  # </command-name>` quoted inside a tool_result, an assistant text block, a thinking block
  # or a compaction summary serialises byte-identically to the real one. The reference
  # consumer wrote that literal into its push-candidate ledger, which retro sends pipeline
  # sessions to READ: one Read of the ledger turned a `/ai-dlc` session into an "updater"
  # and switched its pause off. A typed slash command is written as a user record whose
  # message is `"role":"user","content":"<command-message>X</command-message>\n<command-name>
  # /X</command-name>...` -- measured over the reference consumer's 1182 transcripts
  # (top-level and subagent): 296 real typed ai-dlc invocations, the anchored form matches
  # all 296 and nothing else; the bare marker matches 315 lines, the other 19 all mentions
  # (10 compaction summaries, 4 tool_results, 3 thinking, 2 tool_use inputs). Across every
  # local project, 302 of 302 real typed commands of any name carry the same shape.
  # `"role":"user",` IS PART OF THE ANCHOR ON PURPOSE. Without it the pattern is satisfied
  # by a tool_result whose output STARTS with the pair -- a Bash `sed -n`/`grep -A` of the
  # ledger landing on that line -- because a tool_result's string is also `"content":"...`.
  # Measured on a seeded record of exactly that shape: `"content":` anchor 1, this anchor 0.
  # The two agree on every real line of both corpora, so the corpus cannot choose between
  # them and the seed does.
  # WHAT THIS ACQUITS: a session whose only `/ai-dlc` trace is a MENTION now reads as no
  # skill at all, so Check 2z below does not gate it. Measured on the population this hook
  # actually scans -- top-level session files, since `transcript_path` is the LEAD's file even
  # on a teammate's call (Check 2z) -- 0 of 225 marker-carrying reference-consumer transcripts
  # change class. The only 2 that do are both `subagents/` files, which this hook never reads.
  # >>> I126 SESSION-MARKER SCAN: the next line, byte-identical in every bound hook >>>
  LAST_SKILL=$(grep -av '^{"type":"api-request-blob"' "$TRANSCRIPT" 2>/dev/null | grep -aoE '"role":"user","content":"<command-message>ai-dlc(-update)?</command-message>\\n<command-name>/ai-dlc(-update)?</command-name>|"name":"Skill","input":\{"skill":"ai-dlc(-update)?"')
  case "$LAST_SKILL" in
    *'/ai-dlc-update</command-name>') UPDATER_SESSION=1 ;;
    *'"skill":"ai-dlc-update"')       UPDATER_SESSION=1 ;;
    *'/ai-dlc</command-name>')        AIDLC_SESSION=1 ;;
    *'"skill":"ai-dlc"')              AIDLC_SESSION=1 ;;
  esac
fi

# THE CURRENT CALL, which is newer than anything the transcript can hold. Only a
# `Skill` payload carries this field; for every other tool it is empty and the
# transcript verdict above stands unchanged.
case "$(echo "$INPUT" | jq -r '.tool_input.skill // empty')" in
  ai-dlc-update) UPDATER_SESSION=1 ;;
  ai-dlc)        UPDATER_SESSION=0; AIDLC_SESSION=1 ;;
esac

# -----------------------------------------------------------------------------
# Check 2z: `/ai-dlc` was invoked and the ROUTER WAS NEVER READ -- THE TEETH FOR
# SKILL.md's INITIALIZATION
# -----------------------------------------------------------------------------
# Minimum mechanism (Rule 26(c)).
#   Failure caught: a session is invoked with `/ai-dlc`, treats the task description as an
#     ad hoc engineering request, and never reads `steps/route.md` at all -- so no variant
#     detection, no Step 1a budget gate, no `sprint_id`, no envelope roll, no Rule 3(d)
#     scope pause, no story files, and no gate ever runs. Every gate-time check is
#     unreachable by construction, because reaching a gate is the thing that did not happen.
#   Measured, on the reference consumer, over 171 local transcripts: 69 carry a real
#     `Skill(ai-dlc)` tool_use, and only 38 ever Read `steps/route.md`. The other 28 wrote
#     files anyway. `STEP_LOADED_TOKEN: route` agrees with the read count at exactly 38 --
#     two independently derived values -- and NOTHING reads that token: `grep -rn` over
#     hooks, scripts, session-driver and fixtures returns 0, against a control of 25 files
#     that mention `route.md` at all. The evidence existed; no program consumed it.
#   False-positive cost: NONE BY CONSTRUCTION, and this is the whole reason the check is a
#     deny rather than a warning. `SKILL.md`'s INITIALIZATION says "Load the router step to
#     determine the pipeline variant and begin execution: READ AND FOLLOW ... steps/route.md"
#     with no condition on it -- not "if resuming", not "if a new sprint". A `/ai-dlc`
#     session that has not read the router has skipped a mandatory step, so firing on one is
#     a detection, never a false positive.
#   AND A FIRE IS NOT A BLOCK. Denying one Write returns a routing instruction; the session
#     reads the router and continues. Re-entry is safe by construction for a session that
#     had already routed in an earlier turn: `sprint-status.sh` prints "already at sprint N
#     (no-op)" (`:432`) and route.md's own Step 6 calls the roll "idempotent ... always safe
#     to run". The cost of firing on a session that did route earlier is one Read.
#
# WHY THE SURFACE EXCLUDES Skill AND Agent, and this is the arm's own could-not-fire trap.
# The remedy is to READ the router, and the lead reaches it through Skill/Agent dispatch. A
# deny covering those would forbid the very act it demands and wedge the pipeline at its
# first step. Only Write|Edit|MultiEdit are denied here: the session can always route, read,
# investigate and run Bash. `MENTIONING` route.md is not reading it -- the incident's own
# transcript mentions it once and Reads it zero times, which is why the pattern below keys
# on the Read tool's `file_path` and not on the string.
# NO `UPDATER_SESSION` CONJUNCT HERE, AND ITS ABSENCE IS DELIBERATE. It looks like it belongs
# and it decided nothing on any reachable input: both flags are set from ONE first-match-wins
# `case` over a single `LAST_SKILL` value, decided by its last marker, whose `/ai-dlc` and
# `/ai-dlc-update` patterns are mutually exclusive, so `AIDLC_SESSION=1` already implies the session is not the updater. The
# payload arm is the only site that can set them independently, and `.tool_input.skill` is
# populated only on a `Skill` call, which this surface never sees. Measured: removing the
# conjunct moved no cell of the battery's probe table (seven cells when measured), against the control that removing the
# `AIDLC_SESSION` conjunct DOES move one -- so the probe could see a removal and saw nothing.
# `mechanism-design.md` says fix by subtraction, because a condition that changes no outcome
# today changes one when the surrounding schema moves and nobody is looking.
#
# THE ONE THING THAT WOULD MAKE IT REACHABLE AGAIN: widening the surface below to include
# `Skill`. Do not do that without re-deriving this -- and the arm's own reason for excluding
# `Skill` is that the remedy travels through it.
#
# `NotebookEdit` IS in the surface because it is on the hook's registered matcher and writes a
# file like the rest. Leaving it out would have left a bypassing session one unwatched way to
# write, which is an affordance to remove rather than a hole to document.
#
# A DISPATCHED TEAMMATE IS OUTSIDE THIS CHECK, AND `agent_id` IS THE CONJUNCT THAT SAYS SO.
# The justification above binds a session that LOADED `SKILL.md` -- the lead. A teammate loaded
# a role file; the router is not its step to read. The check fired on teammates anyway from the
# day it shipped, by an accident of the harness: on a teammate's tool call `transcript_path` is
# the LEAD's session file, not the teammate's own (`<session>/subagents/agent-<id>.jsonl`, see
# `ai-dlc-subagent-probe.sh:190-194` and `:236`), so `AIDLC_SESSION` is read off the lead's `/ai-dlc`
# marker while the router Read the teammate DID make sits in a file this scan never opens.
# Measured on the reference consumer (`PC-S308-AI-DLC-ACKNOWLEDGE-ROUTE-DENIED-SUBAGENT-CANNOT-
# CLEAR`): a teammate read `steps/route.md`, was denied twice in the two minutes after, and the
# lead did not read it for another half hour -- so the remedy this deny hands out is unreachable
# by the actor it is handed to, and "the cost of firing is one Read" is false for every Rule 19
# dispatch. The denied teammate then wrote through a Bash redirect, which this matcher never sees.
#
# EXEMPT, NOT "ALSO SCAN THE TEAMMATE'S FILE". Both were built and scored on one probe table.
# Scanning the teammate's transcript clears exactly the teammate that has already read the
# router and still tells every other one to READ AND FOLLOW a step that rolls the envelope from
# inside a dispatched review -- a remedy wrong for the actor even where it is reachable.
#
# WHAT THIS ACQUITS, stated: a lead that never routed can dispatch a teammate to write a file and
# this check will not stop that write. Before this conjunct it DID -- by the accident of the
# transcript pair above, not by design, and the denied teammate wrote via Bash regardless. What
# was never stopped is the DISPATCH: `Agent` is on the allowed surface by design (above). So a
# delegated write path that was covered by accident is now uncovered on purpose, and the lead's
# OWN next write is still denied, so the incident this check exists for is unchanged. THE CONJUNCT SITS
# BEFORE THE LOG WRITE ON PURPOSE: a teammate's allowed write records no `ROUTE_DENIED` row,
# because that row is a record of a DENIAL and the shipped fixture holds a nonzero count of them
# to mean real denials -- a row written for a write that was allowed would make the count
# meaningless in exactly the way its allow-path arm exists to refuse. Check 3's pause deny
# below makes its OWN, narrower teammate decision -- a teammate's WRITE is let through, its
# DISPATCH is not -- and it is written there rather than inherited from this blanket form.
if [ -z "$AGENT_ID" ] && [ "$AIDLC_SESSION" = "1" ] && [ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ]; then
  case "$TOOL_NAME" in
    Write|Edit|MultiEdit|NotebookEdit)
      if ! grep -q '"file_path":"[^"]*steps/route\.md"' "$TRANSCRIPT" 2>/dev/null; then
        ROUTE_REASON="AI/DLC: this session was invoked with /ai-dlc and has not read the router.

SKILL.md INITIALIZATION is unconditional: \"Load the router step to determine the pipeline
variant and begin execution: READ AND FOLLOW .claude/skills/ai-dlc/steps/route.md (native Read, in consecutive \`offset\`/\`limit\` chunks of at most 16 KB covering the whole file, never \`ctx_*\`)\".
Nothing below it runs until that happens -- variant detection, the Step 1a artifact-budget
gate, sprint_id, the envelope roll, the Rule 3(d) sprint-scope pause, story files and every
gate all live behind it.

This is not a judgement about the task being small. Rule 4: \"This is simple\" is never a
valid reason to bypass a step. Rule 5: follow the routing, not your own read of the work.

READ .claude/skills/ai-dlc/steps/route.md (native Read, in consecutive \`offset\`/\`limit\` chunks of at most 16 KB covering the whole file, never \`ctx_*\`) now and follow it. If you had already routed in an
earlier turn, reading it again is cheap and the envelope roll is a documented no-op. Reads,
Bash, Skill and Agent are all still allowed -- only this write is denied."
        {
          echo "## ${TIMESTAMP} -- ROUTE_DENIED"
          echo "- Session: ${SESSION_ID}"
          echo "- Tool denied: ${TOOL_NAME}"
          echo "- /ai-dlc invoked; steps/route.md never read in this transcript"
          echo ""
        } >> "$LOG_FILE"
        jq -n --arg reason "$ROUTE_REASON" \
          '{hookSpecificOutput: {hookEventName: "PreToolUse",
                                 permissionDecision: "deny",
                                 permissionDecisionReason: $reason}}'
        exit 0
      fi
      ;;
  esac
fi

# -----------------------------------------------------------------------------
# Check 2a: the adversarial cycle has STOPPED (Rule 8) -- THE TEETH
# -----------------------------------------------------------------------------
# Minimum mechanism (Rule 26(c)).
#   Failure caught: an adversarial cycle DIVERGES (the repair is injecting defects into text
#     already cleared) or STALLS (a blocking MAJOR count above MAJOR_EXIT_CEILING, at no
#     more than CRITICAL_EXIT_CEILING CRITICAL, not reduced across more than STALL_THRESHOLD
#     consecutive passes),
#     and the lead dispatches another pass. Rule 8 says stop. Nothing could deny the dispatch.
#   Measured: a live cycle hard-blocked at p15, ran p16, hard-blocked again at p17 -- and
#     earlier held 0C/1M across p11-p14 with nothing firing. Seventeen passes, ~14 hours.
#   False-positive cost: one operator adjudication on a cycle that was going to need one.
#   Removal condition: retire when two consecutive sprints record zero STOP states.
#
# WHY HERE AND NOT IN THE Stop HOOK. v0.57.0 put this in `ai-dlc-continue.sh`, which fires on
# `Stop` -- and `Stop` fires only when the lead YIELDS. Rule 3 and the continue hook exist
# precisely to make the lead never yield. A lead that dispatches pass N+1 in the same turn as
# pass N's join never emits a Stop event, and the check never runs. It fired on the reference
# consumer because the lead happened to stop and present results, not because anything
# enforced it. PreToolUse is the only place a dispatch can actually be denied, so this is the
# only place the hard block can have teeth.
#
# THIS RUNS BEFORE THE PAUSE-FLAG EARLY EXIT, ON PURPOSE. A STOP must survive the flag being
# cleared. Otherwise the resume path (`handoff-run.sh clear-pause`, which Bash allows and must
# keep allowing) doubles as a way to walk straight past the hard block -- and then the flag is
# not an escape hatch, it is a bypass.
#
# NO ADJUDICATION HERE (Rule 26; v0.54.3's "one predicate, two implementations, and the tool
# wins"). This hook picks the SERIES by mtime -- "which cycle is live" is a RECENCY question,
# and mtime is the right signal for it. It does NOT pick the pass: "which pass is last" is an
# ORDERING question, mtime is the WRONG signal for that, and using it there was order_key()'s
# original bug. The validator owns ordering, and it answers the only question this hook asks:
# may I dispatch? Exit 3 means no.
ADVANCING_TOOL=0
UNADJ_CTX=""   # set when the live series could not be adjudicated; emitted only at Check 2b's allow
case "$TOOL_NAME" in Agent|Task|Skill|TaskCreate) ADVANCING_TOOL=1 ;; esac

# A PLAIN SESSION HAS NO PASS TO RUN PAST A STOP, so this check is not asked for it. PLAIN_SESSION is set only on
# positive evidence: a NON-EMPTY transcript that was read and holds no ai-dlc marker, no `Skill` call of ai-dlc in any
# key order or plugin-qualified (SKILLED: the marker scan needs `skill` to be the input's first key), and no
# `invoked_skills` attachment naming ai-dlc, which is all a lead continued after a compaction in a new transcript
# carries; and a current call that is not `Skill ai-dlc`, plugin-qualified included. Matching too much only runs the
# check. AIDLC_SESSION=0 IS NOT THAT EVIDENCE: it is also the value for a transcript that is unset, missing, empty or
# unreadable, and for every form the marker scan does not match; each of those still runs the check.
# The INVOKED line is the one ai-dlc-continue.sh, ai-dlc-pause.sh and ai-dlc-gate-remediation-guard.sh carry (I126). Its answer stays in PLAIN_SESSION and never
# sets AIDLC_SESSION: Check 2z reads that flag and would deny the continued lead's writes until it read the router again.
PLAIN_SESSION=0
if [ "$ADVANCING_TOOL" -eq 1 ]; then
  if [ "$UPDATER_SESSION" -eq 0 ] && [ "$AIDLC_SESSION" -eq 0 ]; then
    if [ -n "$TRANSCRIPT" ] && [ -f "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ] && [ -s "$TRANSCRIPT" ]; then
      INVOKED=$(grep -av '^{"type":"api-request-blob"' "$TRANSCRIPT" 2>/dev/null | grep -acE '"type":"invoked_skills".*\{"name":"ai-dlc","path":"') || INVOKED=0
      SKILLED=$(grep -av '^{"type":"api-request-blob"' "$TRANSCRIPT" 2>/dev/null | grep -acE '"name":"Skill","input":\{.*"skill":"([^":]*:)?ai-dlc"') || SKILLED=0
      if [ "$INVOKED" -eq 0 ] && [ "$SKILLED" -eq 0 ]; then PLAIN_SESSION=1; fi
      case "$(echo "$INPUT" | jq -r '.tool_input.skill // empty')" in *:ai-dlc) PLAIN_SESSION=0 ;; esac
    fi
  fi
fi

if [ "$ADVANCING_TOOL" -eq 1 ] && [ "$UPDATER_SESSION" -eq 0 ] && [ "$PLAIN_SESSION" -eq 0 ]; then
  ART_DIR="${LOG_DIR}/planning-artifacts"
  CONVERGENCE_VALIDATOR="${PROJECT_DIR}/scripts/ai-dlc/validate-adversarial-convergence.sh"
  # --- LIVE-SERIES DERIVATION -- ONE definition; I81 asserts both hooks carry it verbatim ---
  # TWO HALVES. The first is the SCOPE, and it is what this hook could not have before
  # `artifact-path-grammar.md`: the sprint is DECLARED (`sprint-status.sh sprint-id`, the one
  # home for that answer) and the glob runs inside that sprint's own directory, so "which cycle
  # is live" is asked of one sprint's candidate set. It used to be asked of every series the
  # project had ever written -- measured on the reference consumer at 135 files spanning 56
  # series (s288..s301) in one never-pruned directory, where any touch on a long-converged
  # series redirected the guard. The reason it stood for so long is that there was no
  # naming-safe filter to add: series took the sprint as a filename SUFFIX
  # (`architecture-adversarial-s288-`) as often as a prefix, so an `s<N>-` filter would have
  # silently EXCLUDED real series -- a worse failure than the one it fixed. The directory slot
  # is what makes the scope expressible.
  #
  # NO CROSS-SPRINT FALLBACK, deliberately. When the sprint does not resolve, the glob is
  # pointed at a name that cannot exist and the caller logs the state as unadjudicable. A
  # fallback to the unscoped glob would restore the exact defect this replaces, and would do it
  # precisely when the pipeline's declared state is already broken.
  #
  # The second half is the FILTER. `sed -n 's/.../p'` PRINTS ONLY WHERE THE SUBSTITUTION
  # SUCCEEDED. The previous form picked the newest glob match FIRST and stripped it SECOND, so a
  # filename the strip could not match produced a SERIES that was the entire filename. `--series
  # <whole-filename>` then resolved exactly ONE file, and a one-pass series can never be STALLED
  # or DIVERGENT -- so the stall guard adjudicated nothing, reported a clean state, and allowed
  # the dispatch. Measured on the reference consumer: 6 of 135 files matching this glob defeat
  # the strip (`s289-adversarial-pass1-discovery.md`, `prd-adversarial-sprint-150.md` and four
  # siblings), each one a live opportunity for that silent pass. Filtering INSIDE the pick makes
  # the state unrepresentable -- a non-conforming name is never a candidate and the newest
  # CONFORMING series wins -- rather than detecting it afterwards, which is a second thing to
  # keep in sync. The last stage prints the newest name and quits; closing the pipe early is safe here: no
  # hook sets `pipefail`. IT SKIPS A NAME CARRYING `-resolution-` OR `-repair-` AFTER `adversarial`: that is a
  # record beside the passes, not a series, and its prefix resolves no pass. An ARTIFACT name may carry either
  # word, before `adversarial`, and stays a candidate. `[^/]*$` keeps the test on the file NAME, so a project
  # directory carrying either word does not empty the pick.
  # >>> I81 LIVE-SERIES BLOCK >>>
  SPRINT_N="$("${PROJECT_DIR}/scripts/ai-dlc/sprint-status.sh" sprint-id --root "${PROJECT_DIR}" 2>/dev/null | head -1)"
  case "$SPRINT_N" in ''|*[!0-9]*) SPRINT_N="" ;; esac
  SPRINT_DIR="${ART_DIR}/s${SPRINT_N:-.no-sprint-resolved}"
  SERIES_UNSCOPED=0
  [ -d "$SPRINT_DIR" ] || for _d in "${ART_DIR}"/s[0-9]*/; do [ -d "$_d" ] && SERIES_UNSCOPED=1; done
  SPRINT_PENDING=0
  _later=0
  if [ "$SERIES_UNSCOPED" -eq 1 ] && [ -n "$SPRINT_N" ]; then
  for _d in "${ART_DIR}"/s[0-9]*/; do _k="${_d%/}"; _k="${_k##*/s}"; case "$_k" in ''|*[!0-9]*) continue ;; esac; [ "$((10#$_k))" -gt "$((10#$SPRINT_N))" ] && _later=1; done
  [ "$((10#$SPRINT_N))" -gt 1 ] && [ -d "${ART_DIR}/s$((10#$SPRINT_N - 1))" ] && [ "$_later" -eq 0 ] && SPRINT_PENDING=1
  fi
  SERIES="$(ls -t "${SPRINT_DIR}"/*adversarial*p*.md 2>/dev/null | sed -E -n 's/(pass|p)[0-9]+\.md$//p' | sed -E -n '/adversarial[^/]*-(resolution|repair)-[^/]*$/!{p;q;}')"
  # <<< I81 LIVE-SERIES BLOCK <<<
  # PENDING vs MIS-DECLARED (BL-571): `ai-dlc-continue.sh` Check 0b states the rule and its
  # measurement beside the same block. SPRINT_PENDING=1 is a new sprint before its first artifact,
  # with no pass to adjudicate; every other absent-directory state keeps the loud form below.
  if [ -z "$SPRINT_N" ] || [ "$SERIES_UNSCOPED" -eq 1 ]; then
    # LOUD, not silent. This hook owns the DENY, so an unscoped state it cannot adjudicate is
    # exactly what must not pass unremarked.
    mkdir -p "$LOG_DIR"
    if [ "$SPRINT_PENDING" -eq 1 ]; then
    {
      echo "## ${TIMESTAMP} -- ADVERSARIAL_STATE_UNADJUDICABLE"
      echo "- Session: ${SESSION_ID}"
      echo "- Sprint ${SPRINT_N} has no artifact directory yet: ${SPRINT_DIR} is not yet created,"
      echo "  and the previous sprint's s$((10#$SPRINT_N - 1))/ exists with no later sprint directory."
      echo "  The declared sprint is consistent; this is the state before its first artifact."
      echo "  The Rule 8 divergence/stall DENY is unarmed until that directory exists --"
      echo "  there is no adversarial pass in this sprint to adjudicate. No action is owed."
      echo ""
    } >> "$LOG_FILE"
    else
    {
      echo "## ${TIMESTAMP} -- ADVERSARIAL_STATE_UNADJUDICABLE"
      echo "- Session: ${SESSION_ID}"
      echo "- The live adversarial series could not be scoped to a sprint directory."
      echo "  sprint-id resolved: '${SPRINT_N:-<none>}'"
      echo "  scope directory:    ${SPRINT_DIR} (absent, while other s<N>/ directories exist)"
      echo "  The Rule 8 divergence/stall DENY is NOT armed for this dispatch."
      echo "  sprint-id resolves to 1 with no envelope on disk (greenfield, route.md Step 6"
      echo "  rule 2), and REFUSES (empty here) when a canonical exists with no \`sprint:\`"
      echo "  key -- the current-state record is gone; run it for the message naming the file."
      echo "  Fix the declared sprint; there is deliberately no fallback to"
      echo "  an unscoped glob, which is the mtime-across-every-sprint defect this replaced."
      echo ""
    } >> "$LOG_FILE"
    fi
  fi

  if [ -n "$SERIES" ] && [ -f "$CONVERGENCE_VALIDATOR" ]; then
    # Feed the validator the harness-owned transcript so arm F6 (operator-citation) can verify
    # a resolution record's operator_authorization against ground truth -- the S290 fix: a lead
    # cannot release an operator-gated HARD_BLOCK by quoting an operator who never spoke. If the
    # transcript is unreadable the validator fails OPEN here (Check 24, the gate, is the
    # fail-closed backstop) and says so on stderr, which we surface to the flow log below.
    CYCLE_ARGS=(--series "$SERIES" --cycle-state)
    [ -n "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ] && CYCLE_ARGS+=(--transcript "$TRANSCRIPT")
    # AND THE DIRECTORY IT LIVES IN. `transcript_path` is always THIS session -- the one
    # asking permission -- never the session in which the operator spoke. A resolution
    # record outlives its session; its citation must too, or every record goes
    # unverifiable across a handoff or /clear and the stall re-deadlocks.
    [ -n "$TRANSCRIPT" ] && [ -d "$(dirname "$TRANSCRIPT")" ] && \
      CYCLE_ARGS+=(--transcript-dir "$(dirname "$TRANSCRIPT")")
    CYCLE_ERRF="$(mktemp 2>/dev/null || echo "${LOG_DIR}/.cycle-err.$$")"
    CYCLE_OUT="$(bash "$CONVERGENCE_VALIDATOR" "${CYCLE_ARGS[@]}" 2>"$CYCLE_ERRF")"
    CYCLE_RC=$?
    CYCLE_STATE="$(printf '%s' "$CYCLE_OUT" | cut -f1)"
    CYCLE_PASS="$(printf '%s' "$CYCLE_OUT" | cut -f2)"
    # Fail-open trace: a resolution cited an operator but it could not be verified (no
    # transcript). A silent fail-open is indistinguishable from a verified pass -- the exact
    # defect class this change is about -- so leave a mark in the log.
    if grep -q 'ADVERSARIAL_CITATION_UNVERIFIABLE' "$CYCLE_ERRF" 2>/dev/null; then
      mkdir -p "$LOG_DIR"
      {
        echo "## ${TIMESTAMP} -- ADVERSARIAL_CITATION_UNVERIFIABLE"
        echo "- Session: ${SESSION_ID}"
        echo "- a resolution record cites operator_authorization, but no readable transcript was"
        echo "  available to verify it. Failed OPEN; Check 24 (gate) is the fail-closed backstop."
        echo ""
      } >> "$LOG_FILE"
    fi
    # AN UN-ADJUDICABLE SERIES IS ALLOWED AND SAID. Any code but 0 and 3 means the validator gave no
    # answer, so nothing below denies: the log names the series, the code and the first FAIL line (else
    # the first line it printed; else no file in the series was a pass), and the lead is told on the
    # allow. The entry is skipped when the last one of its kind, from either hook, carries the same line.
    if [ "$CYCLE_RC" -ne 0 ] && [ "$CYCLE_RC" -ne 3 ]; then
      CYCLE_WHY=""; CYCLE_LINE1=""
      while IFS= read -r _l; do
        case "$_l" in "FAIL ("*) CYCLE_WHY="$_l"; break ;; esac
        [ -n "$CYCLE_LINE1" ] || CYCLE_LINE1="$_l"
      done < "$CYCLE_ERRF"
      CYCLE_WHY="${CYCLE_WHY:-${CYCLE_LINE1:-no file in the series was a pass}}"
      UNADJ_ID="- Series: ${SERIES} | validator rc: ${CYCLE_RC} | ${CYCLE_WHY}"
      if ! U="$UNADJ_ID" LC_ALL=C awk '/^## / { on = ($0 ~ / -- ADVERSARIAL_STATE_UNADJUDICABLE$/); if (on) hit = 0; next }
          on && $0 == ENVIRON["U"] { hit = 1 } END { exit !hit }' "$LOG_FILE" 2>/dev/null; then
        mkdir -p "$LOG_DIR"
        {
          echo "## ${TIMESTAMP} -- ADVERSARIAL_STATE_UNADJUDICABLE"
          echo "- Session: ${SESSION_ID}"
          echo "$UNADJ_ID"
          echo "- The convergence validator could not adjudicate this series, so the Rule 8 DENY is NOT armed for it."
          echo ""
        } >> "$LOG_FILE"
      fi
      while [ "$CYCLE_WHY" != "${CYCLE_WHY%.}" ]; do CYCLE_WHY="${CYCLE_WHY%.}"; done   # the sentence adds its own
      UNADJ_CTX="AI/DLC Rule 8: the adversarial series \`${SERIES}\` could not be adjudicated, so the divergence/stall DENY is NOT armed and this \`${TOOL_NAME}\` was allowed without that check. The convergence validator exited ${CYCLE_RC}: ${CYCLE_WHY}. Repair the file it names, then confirm with \`scripts/ai-dlc/validate-adversarial-convergence.sh --series ${SERIES} --cycle-state\` before dispatching another adversarial pass."
    fi
    rm -f "$CYCLE_ERRF" 2>/dev/null

    # FAIL OPEN on anything but an explicit STOP. A hook that fails CLOSED on its own bug
    # wedges the pipeline, and a wedged pipeline gets the hook switched off -- after which
    # nothing is watching at all. Exit 3 is the only code that denies; the gate (Check 24,
    # fail-closed) remains the backstop for everything else.
    #
    # Exit 0 covers CONTINUE, CONVERGED and RESOLVED. RESOLVED is the whole point: it means
    # a valid resolution record exists for the stopped pass, so the VERIFICATION pass is
    # exactly what should be dispatched now. The validator decides that; this hook does not
    # know what a resolution record is.
    if [ "$CYCLE_RC" -eq 3 ]; then
      STOP_LOG="no resolution record present"
      # ONE BRANCH PER STATE THE VALIDATOR CAN EMIT AT rc=3. This was a two-way `if`
      # whose `else` assumed STALLED, so a new exit-3 state arrived describing itself
      # as a plateau -- a wrong remedy delivered with a confident verdict, which is
      # worse than no message. Any future state added there must land here too.
      # UNFILLED has its own whole reason, below: its remedy is not the STOP/ADJUDICATE sequence.
      case "$CYCLE_STATE" in
        DIVERGENT)
          STOP_WHAT="\`$(basename "$CYCLE_PASS")\` stamps \`verdict: DIVERGENT_HARD_BLOCK\` -- it found CRITICALs in scope a previous pass had ALREADY cleared. Those are defects the REPAIR injected. The next pass finds the next wave." ;;
        REOPENED)
          STOP_WHAT="This series had ALREADY stamped \`EXIT_CONDITION_MET\`, and \`$(basename "$CYCLE_PASS")\` ran after it and found CRITICAL/MAJOR work. The same bytes reviewed under the same contract yield the same residue, so a non-zero residue after MET is proof the artifact MOVED after it was signed off. That is a RE-OPEN, not a continuation: it costs a fresh sub-cycle nobody scheduled. The cycle is ORDERED -- Party Mode, then Advanced Elicitation, then Adversarial Review -- and elicitation editing an artifact its series already notarised is the measured cause." ;;
        STALLED)
          STOP_WHAT="The cycle has held a blocking MAJOR count above \`MAJOR_EXIT_CEILING\`, at no more than \`CRITICAL_EXIT_CEILING\` CRITICAL, without reducing it across more than \`STALL_THRESHOLD\` consecutive passes (through \`$(basename "$CYCLE_PASS")\`). It is neither converging nor diverging -- it is STALLED. Each repair rewrites the prose around a claim nobody verified; the next pass falsifies the rewrite with one more counterexample." ;;
        CEILING)
          STOP_WHAT="This series has taken the sanctioned resolution exit more times than \`RESOLUTION_CEILING\` allows without converging (through \`$(basename "$CYCLE_PASS")\`), and its newest record declares an UNANCHORED kind -- \`CHANGE_APPROACH\` or \`RESTART_CYCLE\`, which no byte-level predicate can check. The cycle is not being stopped too late; it is being RELEASED too cheaply. Another record of either unanchored kind does NOT lift this: re-adjudicate to \`CUT_SCOPE\` (the artifact shrinks, or scope_delta quotes a removed span of reviewed bytes this checkout still holds) or \`REVERT_REPAIR\` (\`artifact_sha_after\` must match bytes an earlier pass notarized)." ;;
        CAPPED)
          STOP_WHAT="The series is CAPPED at p3: \`$(basename "$CYCLE_PASS")\` is pass 3 or later and does not stamp \`EXIT_CONDITION_MET\` (or a later pass ran past such a pass without a valid record). A series is bounded at p3; another repair-and-review pass is not the remedy. Adjudicate on a timed DECISION PENDING block (step 2 below), write \`s<N>/<artifact>-resolution-p<M>.md\` resolving the capped pass (\`CUT_SCOPE\`, \`REVERT_REPAIR\`, or \`CHANGE_APPROACH\` for a ruled repair-once-more, which \`RESOLUTION_CEILING\` counts), and have the next pass declare it in \`resolves_divergence:\`." ;;
        *)
          STOP_WHAT="The convergence validator reported stop state \`${CYCLE_STATE}\` at \`$(basename "$CYCLE_PASS")\`, and this hook carries no description of that state. Do not guess its remedy from the list below: run \`scripts/ai-dlc/validate-adversarial-convergence.sh\` on this series and read the arm it names." ;;
      esac

      STOP_REASON="AI/DLC Rule 8: THE ADVERSARIAL CYCLE HAS STOPPED (${CYCLE_STATE}). \`${TOOL_NAME}\` would dispatch another pass, so it is DENIED.

${STOP_WHAT}

ANOTHER PASS IS NOT THE REMEDY. Running one is what produced this state.

THE EXIT:  STOP -> ADJUDICATE -> RESOLVE -> VERIFY

1. STOP. You are here. Nothing further runs on the artifact as it stands.
2. ADJUDICATE. Put this as a TIMED decision (rule-bodies/rule-11.md, the timed route): file it as
   DP-<sprint>-<n> with its \`**Proceeds at:**\` and its beat, and end the turn on its DECISION
   PENDING block, naming \`$(basename "$CYCLE_PASS")\` above the heading. With no answer by the
   stated time, proceed on your recommendation and record it as \`timed_decision:\`; an answer is
   quoted in \`operator_authorization:\` instead. Present the finding, the repair that caused it,
   whether that repair weakened something LOAD-BEARING (an AC, a predicate, a guard, a
   LOCKED_REQUIREMENTS entry -- test: after the edit, can the check still FAIL?), and your
   recommended resolution KIND, badged \`(Recommended)\` on exactly one option line, which opens
   with that kind, an option that
   touches a LOCKED_REQUIREMENTS entry included: state each option's effect on that entry,
   including the value it leaves in force, badge the one you recommend, and record it as
   recommended_option: <that option>.
3. RESOLVE. A repair edits the artifact to close findings on UNCHANGED scope. That is what
   diverged; doing it again is not a resolution. A resolution changes WHAT IS UNDER REVIEW:
     REVERT_REPAIR    put the artifact back to a state an earlier pass actually reviewed
     CUT_SCOPE        remove the contested scope; the artifact gets SMALLER, or scope_delta quotes
                      20 or more removed bytes (this checkout must still hold the reviewed
                      text: the pass's snapshot, or a commit)
     CHANGE_APPROACH  a different approach entirely, on the operator's authority
     RESTART_CYCLE    abandon the series, archive it, start over
   Write the record: ${ART_DIR}/<sprint>-<artifact>-resolution-p<N>.md
   That write is ALLOWED right now, paused or not. It is the one write this pause is
   waiting for, and it is what lifts this denial.
   Once the record is written, and before dispatching the repair, clear the pause flag, as its
   own Bash call that must exit 0:
   bash scripts/ai-dlc/handoff-run.sh clear-pause
   For CHANGE_APPROACH and CUT_SCOPE, artifact_sha_after and artifact_bytes_after may read
   the literal PENDING while the repair runs. Fill both from disk BEFORE dispatching the
   verification pass; no other kind accepts PENDING.
   (FREEZE is deliberately NOT on the list. A hard block means CRITICALs rose in text that
   is ALREADY frozen -- freezing it again removes nothing, and no gate can pass over it.)
4. VERIFY. Dispatch ONE pass on the resolved artifact, as the NEXT PASS NUMBER IN THIS SAME
   SERIES, declaring \`resolves_divergence: <the record>\`. That is the terminal clean pass
   Check 24 requires. Do not open a new series: the glob spans both, the pass numbers
   collide, and the gate then fails on a cycle that did nothing wrong.

Clearing the pause flag does NOT lift this. It is not a stall and Rule 3 does not override it."

      if [ "$CYCLE_STATE" = UNFILLED ]; then
        STOP_LOG="the resolution record's after-state is not filled"
        STOP_REASON="AI/DLC Rule 8: A RESOLUTION RECORD IS NOT FILLED IN (UNFILLED). \`${TOOL_NAME}\` is DENIED until it is.

${CYCLE_OUT##*	}

The record's after-state is the only thing wrong with it. NO OPERATOR
DECISION IS OWED: do not escalate this and do not write a second record. Make the fix above
(editing the record is allowed, paused or not), confirm that
\`scripts/ai-dlc/validate-adversarial-convergence.sh --series ${SERIES} --cycle-state\` no longer
answers UNFILLED, and retry.

Clearing the pause flag does NOT lift this."
      fi

      mkdir -p "$LOG_DIR"
      {
        echo "## ${TIMESTAMP} -- ADVERSARIAL_STOP_DENIED"
        echo "- Session: ${SESSION_ID}"
        echo "- Tool denied: ${TOOL_NAME}"
        echo "- ${CYCLE_STATE} at $(basename "$CYCLE_PASS"); ${STOP_LOG}"
        echo ""
      } >> "$LOG_FILE"

      jq -n --arg reason "$STOP_REASON" \
        '{
          hookSpecificOutput: {
            hookEventName: "PreToolUse",
            permissionDecision: "deny",
            permissionDecisionReason: $reason
          }
        }'
      exit 0
    fi
  elif [ -n "$SERIES" ]; then
    # A partial install must not SILENTLY disable the hard block -- that is the
    # `core/git-hooks/`-at-a-dead-path failure, an enforcer at a path nothing reads with
    # nothing saying so. Leave a trace in the log, and fail open.
    mkdir -p "$LOG_DIR"
    {
      echo "## ${TIMESTAMP} -- ADVERSARIAL_STATE_UNADJUDICABLE"
      echo "- Session: ${SESSION_ID}"
      echo "- scripts/ai-dlc/validate-adversarial-convergence.sh is MISSING; the Rule 8 stop state"
      echo "  cannot be adjudicated and the divergence/stall hard block is NOT armed."
      echo ""
    } >> "$LOG_FILE"
  fi
fi

# -----------------------------------------------------------------------------
# Check 2b: not paused -> allow (the common path; keep it cheap)
# -----------------------------------------------------------------------------
if [ -n "$UNADJ_CTX" ] && [ ! -f "$PAUSE_FLAG" ]; then
  # Emitted HERE and nowhere above: past this line a paused call may be denied, and one call never puts
  # two JSON objects on stdout.
  # PROVENANCE MARKER -- the library is a SIBLING in both layouts (core/hooks/, .claude/hooks/).
  # Fail-open: a hook that cannot mark its output still emits it.
  _AI_DLC_PROV="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-context-provenance.sh"
  if [ -r "$_AI_DLC_PROV" ]; then . "$_AI_DLC_PROV"
  else ai_dlc_provenance_wrap() { printf %s "${3:-}"; }; fi
  UNADJ_CTX="$(ai_dlc_provenance_wrap ai-dlc-acknowledge PreToolUse "$UNADJ_CTX")"
  jq -n --arg ctx "$UNADJ_CTX" '{hookSpecificOutput: {hookEventName: "PreToolUse", additionalContext: $ctx}}'
  exit 0
fi
[ -f "$PAUSE_FLAG" ] || exit 0

# -----------------------------------------------------------------------------
# Check 3: is this tool pipeline-advancing?
# -----------------------------------------------------------------------------
#
# A DISPATCHED TEAMMATE'S IN-FLIGHT WRITE IS LET THROUGH; ITS DISPATCH IS NOT. The flag is raised
# on an operator message to the LEAD, and it lands while teammates the lead already dispatched are
# mid-derive. Denying a teammate's next Write leaves a multi-section artifact half-amended -- the
# sections already rewritten beside the sections their rewrite contradicts -- which is less
# consistent than either endpoint. So a Write/Edit/MultiEdit/NotebookEdit carrying an `agent_id`
# (set by the harness only on a call made inside a dispatched teammate; see Check 2z) is allowed
# and LOGGED as `ACK_TEAMMATE_WRITE`. Agent/Task/TaskCreate stay denied for a teammate too: a
# teammate may not spawn more work or advance the pipeline while the operator is waiting. Its
# `Skill` call is allowed unless the skill is `ai-dlc*` (the arm below says why).
#
# THIS IS AN APPROXIMATION OF QUIESCE, NOT QUIESCE. True quiesce would let only the writes that
# were IN FLIGHT when the flag was raised complete. This hook has no record of what was in flight,
# so a teammate dispatched before the pause may keep writing under `_bmad-output/` for as long as
# it runs. What bounds it is the Agent deny above: no NEW teammate can be dispatched while paused,
# except a built-in `Explore` by the lead (below), which cannot Write or Edit at all.
#
# `agent_id`, NEVER `agent_type`. A lead started with `claude --agent <name>` carries `agent_type`
# and no `agent_id`, and that lead is exactly what this check exists to stop.
#
# NotebookEdit names its path `notebook_path`, not `file_path`. Reading only `file_path` left a
# notebook under `_bmad-output/` outside this check for every actor, the lead included.
ADVANCING=0
TEAMMATE_WRITE=0
FP=""
EXPLORE_WHY=""

# 0 when any agent definition in the project or under $HOME has frontmatter `name: Explore`,
# compared case-insensitively with optional quotes; 0 as well when one cannot be read. The harness
# picks a definition by that `name:`, so a file of any name can shadow the built-in. Bounded to the
# frontmatter block like the dispatch guard's reader: a body sentence naming Explore is not a name.
# `/dev/null` keeps the argument list non-empty without an empty "$@" under `set -u`.
explore_shadowed() {
  local d f
  set -- /dev/null
  for d in "${PROJECT_DIR}/.claude/agents" "${HOME:+${HOME}/.claude/agents}"; do
    [ -n "$d" ] && [ -d "$d" ] || continue
    for f in "$d"/*.md; do [ -f "$f" ] && set -- "$@" "$f"; done
  done
  [ "$#" -gt 1 ] || return 1
  awk '{ sub(/\r$/, "") }
       FNR==1 { fm = ($0 == "---"); next }
       !fm { next }
       /^---$/ { fm = 0; next }
       /^name:/ {
         v = $0; sub(/^name:[[:blank:]]*/, "", v); sub(/[[:blank:]\r]*$/, "", v)
         q = substr(v, 1, 1)
         if ((q == "\"" || q == "\047") && length(v) >= 2 && substr(v, length(v), 1) == q)
           v = substr(v, 2, length(v) - 2)
         if (tolower(v) == "explore") found = 1
       }
       END { exit (found ? 0 : 1) }' "$@" 2>/dev/null
  [ "$?" -ne 1 ]
}

case "$TOOL_NAME" in
  Agent|Task|Skill|TaskCreate)
    # In an /ai-dlc-update session these advance nothing: the updater fans out
    # over its own reconcile, it does not run a sprint. Denying here is what
    # pushed the work inline. In a pipeline session they advance the pipeline
    # and the deny stands -- for a teammate too; the teammate exception is on
    # the Write arm below, beside the updater's.
    [ "$UPDATER_SESSION" -eq 1 ] || ADVANCING=1

    # A DISPATCHED TEAMMATE MAY INVOKE A NON-PIPELINE `Skill` WHILE PAUSED. The flag lands while a
    # teammate the lead already dispatched is mid-derive, and for an artifact whose required path
    # IS a skill (`bmad-spec` re-rendering SPEC.md from `.memlog.md`, `requirements.md`) denying
    # the Skill call does not stop the work: the teammate hand-edits the artifact instead, and the
    # pause has turned a rendered artifact into a hand-edited one. A Skill call spawns no agent
    # and writes nothing itself; every write it leads to reaches the Write arm below and is
    # logged as `ACK_TEAMMATE_WRITE`, so this call is not logged on its own.
    # CONJUNCTS: the tool is `Skill`; `agent_id` is set (the LEAD's Skill stays denied); the skill
    # name is non-empty (a missing name fails closed); and its lowercased last `:`-segment does
    # not start with `ai-dlc` -- the pipeline skill and every `ai-dlc-*` sibling, bare or
    # plugin-qualified (`x:ai-dlc`; plugin skills arrive as `<plugin>:<skill>`, and a bare name
    # is its own last segment), stay denied. `Skill(ai-dlc-update)` never reaches this arm
    # denied: the payload arm above makes that session an updater session.
    # WHAT THIS ACQUITS, stated: a skill declaring `context: fork` runs in a forked subagent, so a
    # teammate invoking one spawns work while paused. Its frontmatter cannot be read here without
    # resolving the skill's home, so it is not detected; that child's own calls carry an
    # `agent_id` and meet this same gate. Agent/Task/TaskCreate stay denied for a teammate.
    # IN FLIGHT MEANS DISPATCHED BEFORE THE PAUSE. Any `agent_id` would also cover an Explore the
    # lead dispatched DURING the pause (allowed below), whose own Skill call that Explore paragraph
    # says stays denied. `agent_type` cannot separate them -- it names the subagent's type, which is
    # the same before and after the flag. The teammate's own transcript can:
    # `<lead transcript minus .jsonl>/subagents/agent-<agent_id>.jsonl`, whose FIRST record carries
    # the ISO UTC `timestamp` of its start (measured: 5024 of 5025 local teammate transcripts; the
    # one without is a `fork-context-ref` record). The flag is re-touched on every operator message
    # (`ai-dlc-pause.sh`), so its mtime is the latest pause. Allowed only when the teammate STARTED
    # STRICTLY BEFORE that second; a same-second start, an absent or unreadable transcript, or a
    # first record with no timestamp all fail closed (denied, as before this arm).
    if [ "$ADVANCING" -eq 1 ] && [ "$TOOL_NAME" = Skill ] && [ -n "$AGENT_ID" ]; then
      TEAM_SKILL="$(jq -r '.tool_input["skill"] // empty' <<< "$INPUT" 2>/dev/null | tr '[:upper:]' '[:lower:]')"
      TEAM_TR="${TRANSCRIPT%.jsonl}/subagents/agent-${AGENT_ID}.jsonl"
      TEAM_START=""
      [ -n "$TRANSCRIPT" ] && [ -f "$TEAM_TR" ] \
        && TEAM_START="$(head -1 "$TEAM_TR" 2>/dev/null | jq -r '.timestamp // empty' 2>/dev/null | cut -c1-19)"
      PAUSED_AT="$(date -u -r "$PAUSE_FLAG" +%Y-%m-%dT%H:%M:%S 2>/dev/null)"
      case "$TEAM_START" in
        20[0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]) ;;
        *) TEAM_START="" ;;
      esac
      if [ -n "$TEAM_START" ] && [ -n "$PAUSED_AT" ] && [[ "$TEAM_START" < "$PAUSED_AT" ]]; then
        case "${TEAM_SKILL##*:}" in
          '') ;;
          ai-dlc*) ;;
          *) ADVANCING=0 ;;
        esac
      fi
    fi

    # THE LEAD MAY DISPATCH THE BUILT-IN `Explore` SUBAGENT WHILE PAUSED, AND NOTHING ELSE.
    # Answering the operator usually needs a search, and a search is exactly what this deny
    # pushed inline into the lead's own context. Explore's tool set is Bash, Skill, TaskCreate,
    # MCP and the read tools -- it has NO Agent, Edit, Write or NotebookEdit. It is NOT
    # read-only: its Bash can write anything. But the lead's own Bash is allowed while paused
    # (it is the escape hatch, above), so an Explore dispatch adds no capability the lead lacks.
    # Its own Skill and TaskCreate calls carry an `agent_id`: its TaskCreate stays denied, and its
    # Skill call is held to the teammate Skill rule above (allowed unless `ai-dlc*`), while
    # `Skill(ai-dlc-update)` is allowed for every caller: the payload arm makes that session an
    # updater session, and the whole surface is then allowed.
    #
    # EVERY CONJUNCT IS A WAY THE NAME "Explore" CAN ARRIVE WITHOUT THE BUILT-IN BEHIND IT:
    #   - `agent_id` empty: the lead only. A teammate may not spawn work while paused.
    #   - the comparison is INSIDE jq, exact: `["Explore"]`, `"Explore\n"`, `"Explore "`,
    #     `"explore"` and null are all something else. A shell compare of `jq -r` output would
    #     strip the trailing newline and pass one of them.
    #   - no `name` and no `team_name` key in `tool_input`: either one routes the dispatch to the
    #     in-process teammate runner instead of the built-in subagent.
    #   - no `team-roles/<role>.md` in the prompt: `ai-dlc-dispatch-guard.sh` derives a role from
    #     that citation with this same ERE and REWRITES `subagent_type` to it (`updatedInput`).
    #     Whether this hook sees the payload before or after that rewrite is not established, so
    #     a call reading "Explore" here may run as the role. Fail closed on any citation. The
    #     fixture `updater-session-signals` byte-compares the two copies of the ERE.
    #   - no role line: `ai-dlc-dispatch-guard.sh` THE ROLE LINE (CONTRACT header) derives a role the same way
    #     when no `team-roles/` token does; the awk below MIRRORS that implementation (no shared helper:
    #     the hook and the guard are separate installed files), and is treated exactly like a citation.
    #   - no agent definition NAMED Explore: the harness selects a definition by its frontmatter
    #     `name:`, not by its filename, so `explore_shadowed` reads every `.claude/agents/*.md`
    #     in the project and under `$HOME`, and fails closed on one it cannot read.
    # `ops` STAYS DENIED. It writes its repair record under `_bmad-output/planning-artifacts/`
    # (`team-roles/ops.md`, step 4) -- it advances the pipeline, which is what this check stops.
    # NOT LOGGED, like the Read/Grep/Bash it substitutes for: ACK_DENIED counts real denials.
    # SITED AFTER Check 2a's Rule 8 STOP exit, so a stopped adversarial cycle denies it as well.
    # EXPLORE_WHY names the failed conjunct, so the deny text never offers Explore to a lead
    # whose Explore dispatch it has just refused. Every fork below is on the Explore path only.
    case "$TOOL_NAME" in
      Agent|Task)
        if [ -z "$AGENT_ID" ] \
          && jq -e '.tool_input.subagent_type == "Explore"' <<< "$INPUT" >/dev/null 2>&1; then
          if ! jq -e '.tool_input | (has("name") or has("team_name")) | not' <<< "$INPUT" >/dev/null 2>&1; then
            EXPLORE_WHY="it carries \`name\` or \`team_name\`, which routes it to the in-process teammate runner instead of the built-in"
          elif ! EXPLORE_PROMPT="$(jq -r '.tool_input.prompt // empty' <<< "$INPUT" 2>/dev/null)"; then
            EXPLORE_WHY="its prompt could not be read"
          elif grep -qE 'team-roles/[a-z][a-z-]*\.md' <<< "$EXPLORE_PROMPT"; then
            EXPLORE_WHY="its prompt cites a \`team-roles/<role>.md\` file, and the dispatch guard rewrites \`subagent_type\` to that role"
          elif case "$EXPLORE_PROMPT" in
                 *"role: "*) [ -n "$(printf '%s\n' "$EXPLORE_PROMPT" | LC_ALL=C awk '
                   /^[ \t]*(```|~~~)/ { fence = !fence; next }
                   fence { next }
                   /^role: [a-z][a-z-]*[ \t\r]*$/ { print "r"; exit }
                 ' 2>/dev/null || true)" ] ;;
                 *) false ;;
               esac; then
            EXPLORE_WHY="its prompt carries a \`role: <role>\` line, which the dispatch guard reads as a role (THE ROLE LINE) and rewrites \`subagent_type\` to"
          elif explore_shadowed; then
            EXPLORE_WHY="an agent definition whose frontmatter \`name:\` is Explore exists under \`.claude/agents/\` or \`\$HOME/.claude/agents/\`, and the harness may run it instead of the built-in"
          else
            ADVANCING=0
          fi
        fi ;;
    esac
    ;;
  Write|Edit|MultiEdit|NotebookEdit)
    # Only artifact production under _bmad-output/ counts. Escalations
    # (docs/escalations/) and source edits are NOT denied -- the lead may
    # legitimately need to write an escalation while paused. Two exceptions sit
    # in the last arm below: an /ai-dlc-update session (neither denied nor
    # logged) and a dispatched teammate (allowed and logged).
    FP=$(echo "$INPUT" | jq -r '.tool_input.file_path // .tool_input.notebook_path // empty')
    case "$FP" in
      # _bmad-output/ai-dlc-update/** is the UPDATER's scratch space (reconcile
      # report, push-candidate ledger) -- NOT pipeline output. /ai-dlc-update is a
      # different skill from /ai-dlc: it advances no sprint, and it runs precisely
      # when the pipeline is not running. Denying its report write because "the
      # pipeline is paused" blocks a skill that has no pipeline to pause. Observed
      # live: the updater was denied mid-reconcile on its own ledger.
      # This case must precede the _bmad-output match below -- first match wins.
      */_bmad-output/ai-dlc-update/*|_bmad-output/ai-dlc-update/*) ;;

      # THE RESOLUTION RECORD IS THE ADJUDICATION ARTIFACT, NOT PIPELINE OUTPUT.
      # It is written when the pipeline is STOPPED, by definition -- a divergence or a
      # stall raised the pause flag, and this file is what the operator's adjudication
      # writes down. It advances nothing: it does not pass a gate, does not add scope,
      # and cannot be produced by any other tool (Bash cannot author it; Write can).
      #
      # DENYING IT WOULD DENY THE EXIT. Check 2a above refuses every dispatch until this
      # record exists; if the pause flag then refuses the record, the two checks lock the
      # pipeline against itself and the only way out is to disable a hook. That is the
      # deadlock this release exists to remove, rebuilt out of its own parts.
      # Same shape and same reasoning as the ai-dlc-update carve-out directly above.
      */_bmad-output/planning-artifacts/*-resolution-p*.md|_bmad-output/planning-artifacts/*-resolution-p*.md) ;;

      # THE PIPELINE SNAPSHOT IS A STATE RECORD, NOT A DELIVERABLE. It mirrors state that has
      # ALREADY happened -- a gate that passed, a teammate that delivered, a resolved block --
      # and it is what a resume or handoff reads to pick the pipeline back up. It advances
      # nothing by itself: advancing is DISPATCH (Agent/Task/Skill/TaskCreate, still denied
      # above), and recording the checkpoint starts no work. Denying it is the resolution-record
      # deadlock a THIRD time: the handoff path itself raises this flag
      # (`ai-dlc-continue.sh` tells the lead to `touch pipeline-paused.flag` when it has no next
      # action -- a handoff), and Rule 2(c) then requires finalizing this very file before the
      # handoff. So the flag the handoff sets would deny the snapshot the handoff must write, and
      # a stale snapshot is a broken resume. Same shape and reasoning as the two carve-outs above.
      # Bash is allowed while paused, and the snapshot is written through snapshot-update.sh ops
      # run from Bash; this arm stays because a raw Edit or Write of it must not deadlock a handoff.
      */_bmad-output/pipeline-snapshot.md|_bmad-output/pipeline-snapshot.md) ;;

      # THE ARCHIVE HALF OF THE FILE DIRECTLY ABOVE, and it is one arm rather than a wildcard
      # on purpose. Rule 25(a) and Check 14's `trim` remedy both say the same thing about an
      # over-budget snapshot: MOVE the superseded prose to this file, never delete it. So the
      # rulebook mandates a write in the same breath the arm above sanctions its other half,
      # and a move whose destination is denied is not a move -- the lead compresses in place
      # instead, which is a compliant fallback and is not what the rule prescribes. Measured
      # live on the reference consumer at a handoff seam, which is exactly where a trim comes
      # due: the `Edit` on `pipeline-snapshot.md` succeeded and the identical `Edit` on this
      # file was denied.
      #
      # It is the same deadlock the three carve-outs above each describe, one file short:
      # denying the state-recording half of an already-sanctioned action. Allowing the live
      # file and denying its archive does not narrow the carve-out, it only makes the
      # sanctioned action impossible to perform correctly.
      #
      # LITERAL, NOT `pipeline-snapshot*.md`. The glob would also admit the
      # `.archive.<ISO>.md` form and anything later named to match, none of which has been
      # reviewed here; the archive form is produced by a MOVE at fresh start, and Bash is
      # deliberately never denied while paused, so no denial was ever measured against it.
      */_bmad-output/pipeline-snapshot-history.md|_bmad-output/pipeline-snapshot-history.md) ;;

      # AN /ai-dlc-update SESSION WRITES HERE UNDENIED AND UNLOGGED -- the exemption the
      # dispatch arm above already makes, extended to the write surface it was never extended
      # to. The updater advances no sprint, and its own remedies land here: apply.sh's WORKLIST
      # `artifact-derivations` rows name Edits under `_bmad-output/planning-artifacts/`. The
      # pause flag is raised by `ai-dlc-pause.sh` on EVERY operator message while a snapshot
      # exists, so every operator reply in an updater session re-armed it and the updater's
      # prescribed Edit was denied -- filed by the reference consumer against the line this
      # replaced. Not logged either: `ACK_TEAMMATE_WRITE` records a quiesce approximation for a
      # PIPELINE, and an updater session has no pipeline in flight to approximate, so a
      # teammate's write in one is silent exactly as the lead's is.
      #
      # WHAT THIS ACQUITS, stated: a session whose LAST invoked skill was ai-dlc-update and which
      # then writes pipeline artifacts without re-invoking /ai-dlc is let through -- the same
      # acquittal the dispatch arm grants. A typed `/ai-dlc`, or a `Skill(ai-dlc)` tool_use or
      # payload, resets it (the recency rule at the scan). A MENTION of the typed marker does not
      # set it: the scan's anchor is structural, and that anchor ships with this arm because a
      # quoted marker would otherwise turn this arm into a pause bypass for any pipeline session
      # that Reads a file carrying one.
      */_bmad-output/*|_bmad-output/*)
        if [ "$UPDATER_SESSION" -eq 1 ]; then :
        elif [ -n "$AGENT_ID" ]; then TEAMMATE_WRITE=1
        else ADVANCING=1; fi ;;
    esac
    ;;
esac

[ "$ADVANCING" -eq 1 ] || [ "$TEAMMATE_WRITE" -eq 1 ] || exit 0

# -----------------------------------------------------------------------------
# DENY. The operator is waiting.
# -----------------------------------------------------------------------------
# THE EXPLORE PARAGRAPH IS CONDITIONAL, AND IT STATES ALL FOUR CONDITIONS. Stated without them it
# would offer Explore to a lead in a world where the hook denies it. A denied Explore dispatch is
# told which condition it failed.
EXPLORE_TEXT="To search on the operator's behalf, the LEAD (not a teammate) may dispatch the built-in Explore subagent, and only when all four hold: \`subagent_type: \"Explore\"\` exactly; no \`name\` or \`team_name\` in the call; no \`team-roles/<role>.md\` in its prompt; and no agent definition whose frontmatter \`name:\` is Explore under \`.claude/agents/\` or \`\$HOME/.claude/agents/\`. Explore has no Agent, Edit, Write or NotebookEdit, so it adds nothing your own Bash lacks. Every other dispatch is denied, \`ops\` included -- ops writes its repair record."
[ -z "$EXPLORE_WHY" ] || EXPLORE_TEXT="This Explore dispatch is DENIED because ${EXPLORE_WHY}. Do not retry it unchanged.

${EXPLORE_TEXT}"
REASON="AI/DLC Rule 29: the pipeline is PAUSED -- an operator message is outstanding and has not been acknowledged. \`${TOOL_NAME}\` advances the pipeline, so it is denied until you deal with the operator.

Do this now, in order:
1. READ the operator's message. It arrived mid-turn, most likely alongside a tool result, and is easy to scroll past. Find it.
2. RESPOND to it in text. Answer the question, accept the correction, or state what you will do differently. Do not silently continue.
3. THEN classify intent, per the pause contract:
   (a) Resume intent (including /ai-dlc resume, handoff resume, or natural resume language) -> run \`bash scripts/ai-dlc/handoff-run.sh clear-pause\` as its own Bash call, with nothing chained before or after it; it must exit 0 before anything advances. A denied call runs none of its parts. Then run \`bash scripts/ai-dlc/step-resume-ranges.sh '<sub_step>' <step file path> --headings\` on the snapshot's sub_step, Read the line ranges it prints, or the whole current step file when it prints none or the snapshot has no sub_step, enumerate the remaining numbered sections in output (Rule 22), and continue.
   (b) Question / correction / clarification -> answer it, leave the flag in place, and wait. The operator is steering.
   (c) Handoff request -> follow the Rule 2 handoff protocol; leave the flag in place.

Read, Grep and Glob are read-only and still ALLOWED -- use them to investigate the operator's question. Bash is also allowed, but it is NOT read-only; use it to investigate and to clear the flag when you resume. Only pipeline-advancing calls are blocked.

${EXPLORE_TEXT}

This is not a stall and Rule 3 does not override it. Rule 3 forbids stalling when NO ONE is waiting on you. Here a human IS waiting on you. Answer them."

# Seed the log header if this is the first write of the sprint. Retro rotates
# the live log away at close (Rule 25(c)), so any of the three hooks may find
# the file absent and must be able to open a fresh one.
mkdir -p "$LOG_DIR"
# Only the hook that creates the log writes the header, and it appends: a truncating write here took another hook's row.
if [ ! -e "$LOG_FILE" ] && ( set -C; : > "$LOG_FILE" ) 2>/dev/null; then
  cat >> "$LOG_FILE" <<'EOF'
# Pipeline Flow Log

Records pipeline-level events: user pauses, Rule 3 enforcement, operator
acknowledgement denials, and rapid-fire stall detection. Generated by AI/DLC
hook scripts. Rotated per sprint at retro close (Rule 25(c)).

Event types:

- `USER_PAUSE`: the operator steered and the pipeline paused via flag file. TWO
  channels raise it and the entry's `Channel:` line names which: a typed message
  (UserPromptSubmit), or an AskUserQuestion answer carrying handoff intent. The
  second raises no UserPromptSubmit at all, so before it was routed a handoff
  asked for that way produced no USER_PAUSE, no flag, and no record that the
  operator had spoken
- `PAUSE_SKIPPED`: a UserPromptSubmit carried no operator prose, so no pause
  flag was created. The harness raises the event identically for a completed
  background task and for a human typing; this records the ones that were not
  a human (or a human typing in a session that is not the lead: a non-ai-dlc
  session, or a brand-new session whose transcript is not written yet), so a
  pause that never happened is distinguishable from one the lead already
  cleared
- `BLOCKED`: Stop event blocked; Rule 3 enforcement forced continue
- `ALLOWED_BY_PAUSE`: Stop event allowed because pause flag exists
- `PAUSE_QUESTION_IN_PROSE`: the pause flag was UP, the last line of the lead's
  reply was a question, and the turn carried no `AskUserQuestion`. The stop was
  allowed either way; the operator got one pointer line. A Rule 11(a) ambiguity
  question belongs in the tool, so a nonzero count is decisions the operator was
  asked for in prose and may never have seen — but the Production Validation
  Checkpoint is asked in prose by design and lands here too. Read each one before counting it as a miss.
  The same predicate on the flag-DOWN side does NOT raise its own event: the
  verdict there is `BLOCKED`, and those rows carry `- Question in prose: yes`
- `ACK_DENIED`: a pipeline-advancing tool call was DENIED because an operator
  message was outstanding and unacknowledged (Rule 29). A nonzero count means
  the lead tried to execute straight through a waiting human and the hook --
  not the lead's judgment -- is what stopped it. Investigate each one.
- `ACK_TEAMMATE_WRITE`: the pause flag was up and a DISPATCHED TEAMMATE's
  write under _bmad-output/ was let through, so an in-flight artifact is not
  left half-amended. Its dispatches are still denied. The row names the agent
  and the file; it is not a denial and is not counted as one
- `BACKOFF`: rapid-fire stop attempts detected; stall confirmed. A block
  continues the stall run when NO tool call came between it and the previous
  block, at any spacing, or when it came within 30s of it; only a tool call
  AND 30s start a new run. The hook releases once the run passes 3 blocks, or
  CLAUDE_CODE_STOP_HOOK_BLOCK_CAP when that is lower, so it lets go before
  the harness's own block cap ends the turn
- `ESCALATION_UNDELIVERED`: a SendMessage returned `success:false`, so an
  operator-bound message was never delivered. The harness does NOT mark these
  as tool errors, which is why they fell through silently; a nonzero count
  means an escalation the lead believed it had sent did not arrive. Read the
  recorded target -- a failure to reach `parent` is subagent routing, not an
  operator escalation. A failure to reach `lead` is a teammate using a role
  name as an address; a teammate reaches the lead with `to: "main"`

Retro reviews this log to assess pipeline flow:

- High USER_PAUSE counts mean the user intervened often (normal for
  interactive sprints, concerning if unexpected)
- High PAUSE_SKIPPED counts are normal in a sprint with heavy background
  dispatch; a SUDDEN change in the USER_PAUSE:PAUSE_SKIPPED ratio is the
  signal worth reading
- High BLOCKED counts mean Rule 3 enforcement is doing work; without
  the hook the pipeline would have stalled
- BACKOFF entries indicate the pipeline actually got stuck and the
  hook exhausted its retry budget. Investigate the transcript around
  each BACKOFF to find the upstream cause.

Counting entries: one event is one `## <timestamp> -- <EVENT>` line. Count with
`grep -c '^## .*-- <EVENT>'`. A bare `grep -c <EVENT>` also matches this header,
which mentions every event name, so it over-reports — and the inflated number is
plausible enough that nothing about the result signals it counted documentation.

---

EOF
fi

# THE TEAMMATE'S WRITE IS RECORDED, NOT DENIED. A pause that let a write through with no trace
# would make the approximation above unauditable, and it gets its own event rather than an
# ACK_DENIED row: that count means real denials, and a row for an allowed write would inflate it.
if [ "$TEAMMATE_WRITE" -eq 1 ]; then
  {
    echo "## ${TIMESTAMP} -- ACK_TEAMMATE_WRITE"
    echo "- Session: ${SESSION_ID}"
    echo "- Agent: ${AGENT_ID}"
    echo "- Tool allowed: ${TOOL_NAME}"
    echo "- File: ${FP}"
    echo "- Pause flag present; a dispatched teammate's write was let through (quiesce approximation)"
    echo ""
  } >> "$LOG_FILE"
  exit 0
fi

# `Agent:` and `File:` make a denial ATTRIBUTABLE. Without them a row cannot say whether the lead or
# a teammate was stopped, or on what -- and a deny nobody can attribute is one nobody can adjudicate.
{
  echo "## ${TIMESTAMP} -- ACK_DENIED"
  echo "- Session: ${SESSION_ID}"
  echo "- Agent: ${AGENT_ID:-<lead>}"
  echo "- Tool denied: ${TOOL_NAME}"
  echo "- File: ${FP:-<none>}"
  echo "- Pause flag present; operator message not yet acknowledged"
  echo ""
} >> "$LOG_FILE"

jq -n \
  --arg reason "$REASON" \
  '{
    hookSpecificOutput: {
      hookEventName: "PreToolUse",
      permissionDecision: "deny",
      permissionDecisionReason: $reason
    }
  }'

exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
ack_main "$@"
