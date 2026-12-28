#!/bin/bash
#
# AI/DLC Operator Steering-Budget Validator (Rule 29)
#
# WHY THIS EXISTS
# Claude Code delivers a queued operator message at a TOOL-CALL BOUNDARY -- it
# rides in alongside the next tool result. A long turn is therefore harmless on
# its own; what starves the operator is a long SINGLE tool call. While one is in
# flight there is no boundary, so the message cannot land. The blind window is
# exactly the duration of the in-flight foreground call.
#
# Measured on 278 graph sessions before this rule existed:
#   Agent  n=1650   p50 28s  p90 5.0m  p99 16.5m  max 36.2m   (417 calls > 2m)
#   Bash   n=12130  p50  0s  p90   3s  p99  3.3m  max 10.0m   (181 calls > 2m)
#
# Agent is the ONLY unbounded foreground primitive. Bash and TaskOutput are
# already capped by the harness at 10 minutes (their max timeout is 600000ms),
# and AskUserQuestion's duration is the human's own think-time. (The cap is on
# execution, not on delivery: a call issued beside an AskUserQuestion returns
# only with the answer, so its wall-clock can far exceed 10 minutes. Check A
# charges such a sibling only for what it blocks after the answer; see EXEMPT
# FROM CHECK A below.) That leaves the
# Agent call as the single mechanism by which ai-dlc can hold the operator's
# message hostage -- and ai-dlc used to MANDATE it: implementation.md's old
# "Foreground-dispatch mandate" required gated dev dispatch to be a blocking
# Agent call and forbade run_in_background. Rule 29 replaced it with the
# bounded-join: dispatch in background, then join in <=budget beats. This script
# is the commit-time / gate-time guard that the bounded-join is actually being
# used, because a lead that reverts to a blocking dispatch reintroduces a
# 36-minute window in which the operator cannot be heard.
#
# WHAT IT CHECKS (a session transcript, JSONL)
#   A. STARVATION. Any FOREGROUND tool call whose wall-clock exceeds the budget.
#      A foreground call is one without run_in_background:true.
#   B. STEAMROLL. Any operator message followed by a pipeline-ADVANCING tool call
#      (Agent/Task/Skill/TaskCreate, or a write under _bmad-output/) issued BEFORE
#      the lead clears the pause flag. ai-dlc-pause.sh sets the flag on every
#      operator message and the contract is "do not execute pipeline steps while
#      the flag exists"; the sanctioned exit is
#      `bash scripts/ai-dlc/handoff-run.sh clear-pause` (an `rm ... pipeline-paused.flag`
#      still counts). So an advancing call with no preceding clear is the lead receiving a steer and executing straight through it.
#
#      NOTE: an earlier draft of this check treated ANY assistant text as
#      acknowledgement. That is circular -- the lead almost always emits some
#      narration, so the check passed on a corpus that provably contains the
#      failure. Do not reintroduce it. The flag lifecycle is the invariant, not
#      the presence of prose.
#   D. WRONG JOIN API. A TaskOutput call that failed with "No task found with ID".
#      `Agent` returns an `agent_id` (<name>@session-<id>); `TaskOutput` joins a
#      `task_id`, which only `TaskCreate` produces. TaskOutput CANNOT join an Agent.
#      Rule 29 used to prescribe exactly that, so the lead burned a call, learned
#      nothing, and fell back to a filesystem wait. Corpus: 137 TaskOutput successes
#      (all on real TaskCreate tasks), 18 failures (all agent names).
#      The join for a teammate is the deliverable -- Rule 29's bounded file-wait beat.
#   C. UNBOUNDED WAIT. More than max_wait_beats consecutive FOREGROUND wait-shaped
#      Bash calls with no intervening re-dispatch. This is the hole Check A cannot
#      see: A bounds a single CALL, so a lead that polls the filesystem in
#      110-second slices forever is compliant with A while advancing nothing.
#      Rule 29's bounded file-wait beat bounds the SEQUENCE too -- on exhaustion
#      the deliverable is absent, which Rule 20 already calls non-delivery, so the
#      lead re-dispatches (an advancing call, which resets the run) or HARD_BLOCKs.
#
# EXEMPT FROM CHECK A
#   AskUserQuestion -- its duration is the HUMAN's think-time, not machine
#   starvation. The lead is waiting ON the operator, not blocking them. Counting
#   it would flag every checkpoint as a violation.
#
#   advisor -- a server-side tool that takes no parameters and cannot be
#   backgrounded; Rule 29 names it as the one exception to the steering budget.
#   This validator exempts EVERY advisor call by name, wherever it occurs.
#   Confining the call to Rule 32's touchpoints is Rule 32's text, not this
#   check. Reading server_tool_use records widens the reader for the LEAD only:
#   subagent records (`isSidechain: true`) are dropped at the reader before any
#   tool call is collected, so the widening cannot change a subagent count.
#
#   Yield -- the harness's idle wait, measured to end the moment anything arrives, an
#   operator's queued message included, so it cannot starve steering.
#
#   The bare `git push` -- a Bash call whose command is `git push ...`, optionally behind one
#   `cd <path> &&` and `VAR=x` assignments, with nothing chained or piped after it. The pipeline
#   mandates it in the foreground at `timeout: 600000`, because it runs the pre-push suite.
#   EXEMPT_PUSH reproduces the `pushfirst` and `chained` tests of ai-dlc-foreground-budget.sh,
#   which exempts the same shape; the `foreground-budget-deny` fixture runs both programs over
#   one command list and fails when their verdicts differ. A chained or piped push is counted.
#
#   AskUserQuestion's SIBLINGS are charged only for the time they block AFTER the answer. A tool
#   call issued in the same assistant turn returns only once the human answers, so
#   its raw duration is the same think-time. The join is `message.id`, which every
#   content block of one turn carries even though the harness writes each block as
#   its own record; timestamp proximity is NOT the key, because it would acquit an
#   unrelated call in another turn that merely ends near the answer. A sibling is
#   charged res - max(start, latest answer in its message), so one that keeps
#   blocking past the answer is still starvation. A record carrying no message.id
#   joins nothing and is charged its full duration.
#
#   A call a PreToolUse hook HELD ON ITS OWN SAFETY NET is charged only for what it blocks
#   after the hold. ai-dlc-recover-gate.sh and ai-dlc-advisor-gate.sh wait up to their net
#   for the incoming call's own transcript line, and the harness records that wait as a
#   `hook_success` attachment (hookEvent PreToolUse, stderr "did not land within the <n>s
#   safety net", durationMs, toolUseID). The hook held the whole message, so the toolUseID's
#   message.id is the join and every foreground call of that message is charged from
#   start + the LONGEST hold recorded in it -- never the sum, as both gates can hold one
#   message at once. Beside an AskUserQuestion the start is max(start + hold, answer). A call
#   still blocking past the hold by more than the threshold is starvation. No matching hook
#   record, or no message.id, discounts nothing. The `exempt from check A` line prints the
#   number of discounted calls and the held seconds.
#
# NOT AN OPERATOR MESSAGE (excluded from check B)
#   The auto-compaction resume prompt ("This session is being continued from a
#   previous conversation..."). It is a HARNESS injection, not a human steer, and
#   the lead advancing straight after it is the POST-COMPACT RECOVERY PROTOCOL
#   working as designed. Counting it inverted the check's meaning: 19 of 114
#   "steamrolls" in the reference consumer corpus (16.7%) were this phantom. Same
#   class of error as the circular-acknowledgement draft above -- a machine event
#   read as a human one. Do not reintroduce it.
#
#   A queued message (`type:"attachment"`, attachment `queued_command`) is never a
#   Check B record, whatever its origin. --cite accepts only the origin.kind "human"
#   ones; kinds `peer`, `task-notification` and `coordinator`, and a missing origin, are
#   another session or the harness and are rejected by both. See queuedOperatorText.
#
# A BLOCKED ATTEMPT IS NOT A STEAMROLL (excluded from check B)
#   When ai-dlc-acknowledge.sh DENIES an advancing call, the tool_use still appears
#   in the transcript -- the deny lands on the tool_result (is_error:true, carrying
#   "AI/DLC Rule 29: the pipeline is PAUSED"). A check that reads tool_use and never
#   looks at the result therefore counts the BLOCKED attempt and reports "the lead
#   received the steer and executed straight through it" about a call that never
#   executed. That is the hook WORKING, reported as the failure the hook prevents.
#
#   This was live: the reference consumer's first post-v0.45.0 sessions showed 2
#   "steamrolls", and the flow log showed 3 ACK_DENIED events at the same moments.
#   The hook had stopped every one. Check B now scores OUTCOMES, not attempts.
#
#   Note what this does to the old remedy text, which said "if these violations are
#   recent, the hook is not installed." That advice was exactly backwards: a working
#   hook MANUFACTURED the violations. Do not restore it.
#
# USAGE
#   core/scripts/validate-steering-budget.sh --transcript PATH [--quiet]
#   core/scripts/validate-steering-budget.sh --dir PATH [--since ISO] [--quiet]
#       Scan a corpus. This is the SPRINT-scoped mode: a sprint spans many transcripts
#       whenever it HANDED OFF, because a fresh CLI invocation or a /resume starts a new
#       file. An auto-compact does not do so on Claude Code -- it continues in the same
#       file under one sessionId -- so splitting is a property of the handoff, not of
#       compaction. A single --transcript run audits only the file it names and cannot
#       fail for anything in the sessions it never opened; a sprint that only
#       auto-compacted has one file, and a count of 1 there is complete rather than
#       narrow. --since bounds the corpus by file mtime to the sprint window; without it
#       the scan reaches back across sprint boundaries. The count of transcripts scanned
#       and the count excluded are both printed, so a narrow scan is visible rather than
#       assumed.
#   core/scripts/validate-steering-budget.sh [--count | --since ISO | --cite "SUBSTR"] ...
#       With NEITHER --transcript nor --dir, the corpus is derived from CLAUDE_CODE_SESSION_ID:
#       this session's FILE for the checks and --count, its project DIRECTORY for --cite or
#       --since. Where it cannot be derived to exactly one file, the run refuses exactly as it
#       did before the derivation existed. See DERIVE-SESSION-CORPUS below.
#   core/scripts/validate-steering-budget.sh --transcript PATH --count
#       Print ONLY the total violation count (A+B+C+D) as a bare integer, exit 0.
#       gate-validation.md Check 25 needs an integer to compare against the count
#       the previous gate recorded; it must not have to grep one out of prose.
#   core/scripts/validate-steering-budget.sh (--transcript PATH | --dir PATH) --cite-batch ROWS [--since ISO]
#       The --cite question for many quotes, reading no transcript in full twice. ROWS is newline-separated
#       `<index><TAB><authorized-at><TAB><quote>` rows; each pair is answered as the single form
#       below answers it alone. Exit 0 with framed answers on stdout (see the batch arm of the
#       --cite block), or 1 with nothing answered.
#   core/scripts/validate-steering-budget.sh (--transcript PATH | --dir PATH) --cite "SUBSTR" [--since ISO] [--authorized-at ISO]
#       PROVENANCE-CITATION query mode. Asks a different question from the checks
#       above: not "did the lead mishandle operator messages?" but "did a GENUINE
#       operator message actually contain these words?" Prints MATCH <ts> or NOMATCH
#       and exits 0 (found) / 2 (not found). With neither corpus flag the corpus is this
#       session's project directory, derived (see DERIVE-SESSION-CORPUS below). With --authorized-at
#       over a directory, the transcripts that can hold that moment are read first and a MATCH among
#       them is the answer; every other answer reads the whole corpus. The stderr line of such a MATCH
#       reads `scanned N transcript(s) from <corpus>, of M`. --since bounds the search to messages at
#       or after an ISO-8601 timestamp (the pause window). This exists so a record
#       that CLAIMS operator authorization (an ADVERSARIAL_RESOLUTION operator_
#       authorization citation) can be checked against the harness-owned transcript.
#
#       --authorized-at IS THE CITATION'S OWN TIMESTAMP, and it is the difference
#       between "the operator said these words" and "the operator said these words
#       WHEN THIS RECORD SAYS THEY DID". Without it the corpus is the project's whole
#       session history and any twelve-character phrase the operator ever typed
#       verifies a citation filed today: every caller printed `MATCH <ts>` and sent it
#       to /dev/null, so the one output that could have refuted the claim was the one
#       nobody read. A record verifies only if an accepted operator turn carrying the
#       quote falls within CITE_AUTH_TOLERANCE_S seconds either side of this
#       timestamp. The bound is OPTIONAL and an EMPTY value is how a caller says so:
#       a caller that cannot derive a timestamp from its own record passes `""` and
#       gets today's unbounded answer, because refusing a citation for a field the
#       entry grammar does not require is a check that wedges live work. Every shipped
#       reader passes the flag UNCONDITIONALLY for that reason -- the literal then sits
#       on the invocation line, where invariant I109 joins it to `--cite`, rather than
#       on a conditional assignment a whole-file grep would find in a comment. A
#       NON-EMPTY value that will not parse is REFUSED (exit 1) rather than ignored --
#       a bound silently dropped is an unbounded verify wearing a bound's exit code.
#
#       WHY A WINDOW AND NOT AN EQUALITY, measured over the reference consumer's 26
#       `**Operator authorization:**` rows. These timestamps are HAND-TYPED and
#       routinely rounded (`19:34:00Z`, `22:40:00Z`), so the record they cite is not at
#       the stated instant: taking each row's NEAREST matching accepted record, the gap
#       runs from -1116s to +4283s. An exact compare would NOMATCH 22 of the 24 rows
#       that verify today. CITE_AUTH_TOLERANCE_S is 7200, which admits every one of
#       the 23 timestamped rows that verify, with a 1.68x margin on the worst (+4283s,
#       an entry stated at 22:40:00Z whose operator answer landed at 23:51:22Z) and
#       6.45x on the other side.
#
#       THE TOLERANCE IS A HARD CONSTANT WITH NO ENVIRONMENT AND NO FLAG OVERRIDE, and
#       that is the whole of its security. It was overridable for one revision, and an
#       overridable bound is not a bound: any reader inherits the environment it is run
#       in, and the remediation guard runs in the LEAD'S, so a single exported value of
#       10^9 makes the window wider than the project's history while every receipt,
#       every fixture and every exit code stays exactly as green as before. The same
#       hole shipped once already on a different knob and had to be closed pre-merge.
#       Changing this number is a code change, reviewed against the corpus that set it.
#
#       Its predicate is Check B's, plus AskUserQuestion ANSWERS -- and only the answer
#       side, never the lead-authored question -- plus SLASH-COMMAND ARGUMENTS, and only
#       the <command-args> side, never the harness-written command name -- plus a message
#       the operator typed while the lead was mid-turn, which the harness records as a
#       `type:"attachment"` record whose attachment is `queued_command` with
#       `origin.kind` exactly "human". The same shape under kind `peer`, `task-notification`
#       or `coordinator`, or with no origin, is another session or the harness speaking and
#       stays rejected. Check B deliberately accepts none of the three additions. The two
#       checks ask different questions ("did the lead execute through a steer?" vs "did the
#       operator say these words?"), and the additions are evidence for the second while
#       being false positives for the first: an answer the lead solicited, a /ai-dlc
#       invocation whose whole purpose is to be executed straight through, and a queued
#       instruction the lead then carried out. See the notes on citableOperatorText and
#       queuedOperatorText.
#   core/scripts/validate-steering-budget.sh (--transcript PATH | --dir PATH) --timed-proceed DP-<s>-<n>
#        [--since ISO] [--binds LITERAL]... [--binds-badged LITERAL]... [--acted-path LITERAL]... [--acted-at ISO]
#        [--pending PATH]... [--facts] [--quiet]
#       --facts adds lines after the answer: `BLOCK <T> <ACT or ->` for each time the block was put up, the newest
#       first, with the first act that did not fail before the next one; `FAILED-CALL <T> <T of its result>` per failed act.
#       TIMED-DECISION query mode: did THIS decision proceed on a timer the harness witnessed? It
#       reads the corpus with --cite's reader and --cite's operator predicate, plus the lead's own
#       records: the heading `DECISION PENDING — DP-<s>-<n> — proceeding on (Recommended) at <HH:MMZ>
#       unless you answer`, in a text block, outside a code fence, of a non-sidechain assistant record
#       whose `entrypoint` is present and not `sdk-cli` and whose `message.stop_reason` is `end_turn`,
#       followed only by option lines of which EXACTLY ONE carries `(Recommended)`. T is that record's
#       `timestamp`, STATED the first <HH:MM> UTC minute at or after T (T+29 min to T+60 min), ACT the
#       earlier of --acted-at and the first lead call after T that wrote --acted-path, or now (`date -u`)
#       with neither. A call wrote it when it did not fail (its tool_result is not is_error) and is a
#       Write, Edit, MultiEdit or NotebookEdit whose target path holds the literal, or a Bash command that holds it
#       and is not wholly made of readers: ls cat head tail wc grep stat cmp diff cut tr jq, `sed -n <N>p`,
#       path and hash readers, echo, printf, test, read-only git, and the convergence and steering
#       validators, with no `>` but a dup or /dev/null. A form not on that list counts as a write.
#       The literal matches only before a character that is no letter, digit, `_` or `-`. NOT COVERED: a
#       script that writes the path without its command naming it leaves no act.
#       No flag or variable sets now.
#       Exit 0 and `MATCH <T> <STATED> <ACT>` when now and ACT are at or past STATED, no operator record
#       falls in the quiet window except one naming only other DP ids or a slash command whose whole
#       argument is `resume` or `handoff`, every --binds literal is in the block and
#       every --binds-badged literal on the badged line (both token-bounded), and exactly one --pending
#       entry (default docs/escalations/pending.md and pending-archive.md) whose `**Veto window:**` names
#       the id is DECIDED_AUTONOMOUSLY with no `**Reversed:**`, opens `source: recommendation` and carries `**Proceeds at:**` in
#       STATED's minute. A text block may carry several headings: each decision is judged on its own
#       SEGMENT alone, from the line after the previous heading's last option line (or the block's start)
#       to its own last option line. Every text block of a record is read by itself, never joined.
#       The quiet window runs from the id's FIRST heading, however often the block was put up again, to the observed
#       write of --acted-path, to --acted-at when no write was seen, or to now.
#       A caller that re-checks a decision after acting passes a fixed act (--acted-path naming the one
#       write that records the release, or a stored act time as --acted-at): with neither, ACT is now and
#       the quiet window grows on every re-check. A second line `LATE-OPERATOR-RECORD <ts>` names an operator record after
#       that window.
#       Exit 2 with one token, first that applies: NOMATCH-NO-RECORDS, NOMATCH-TRANSCRIPT-PRUNED,
#       NOMATCH-NO-HEADING (an EMPTY file list included, so a forged future --since denies),
#       NOMATCH-NO-RECOMMENDATION, NOMATCH-UNBOUND <literal>, NOMATCH-EARLY <T>, NOMATCH-ACTED-EARLY <ACT>,
#       NOMATCH-OPERATOR-SPOKE <ts>, NOMATCH-ENTRY. Exit 1: usage, or no corpus.
#       CEILING: a lead that can write files into the transcript directory can forge a record. --cite has
#       the same exposure; this mode is no stronger than --cite.
#
# ENV OVERRIDES
#   AI_DLC_STEERING_BUDGET  max foreground block, seconds   (default 120)
#   AI_DLC_STEERING_GRACE   jitter allowance, seconds       (default 30)
#   AI_DLC_MAX_WAIT_BEATS   max consecutive wait beats      (default 6)
#
# THE --authorized-at WINDOW IS NOT ON THIS LIST AND MUST NOT JOIN IT. It is a provenance
# bound, not a budget: a knob that widens it is a knob that turns the check off, silently and
# from any environment. See CITE_AUTH_TOLERANCE_S in the --cite usage above.
#
# AI_DLC_STEERING_BUDGET IS FOREGROUND-ONLY and must stay 120. It is not the
# backgrounded beat's sleep quantum -- that is AI_DLC_WAIT_BEAT_SECS, read only
# by wait-for-deliverable.sh. The two shared this name until v0.167.0, which is
# why the beat inherited a bound designed for a gag it cannot commit. This file's
# own code already knew: Check A skips `u.bg` and isWaitBeat requires
# `run_in_background !== true`, so neither ever measured a backgrounded beat.
#
# EXIT
#   0  no foreground call exceeded the budget; no steamrolled operator message;
#      no unbounded wait sequence
#   1  a violation was found, or input unreadable
#   3  a flag that takes a value was given last with none
#   4  the check could not run (an uncaught error)

sb_main() {
set -u

BUDGET="${AI_DLC_STEERING_BUDGET:-120}"
GRACE="${AI_DLC_STEERING_GRACE:-30}"
MAX_BEATS="${AI_DLC_MAX_WAIT_BEATS:-6}"
TRANSCRIPT=""
DIR=""
QUIET=0
COUNT=0
CITE=""
# Whether --cite was PASSED, which is not whether its text is empty. Every mode test below keys
# on this: an empty needle keyed on the text fell through to the checks mode and its exit 0.
CITE_SET=0
SINCE=""
AUTH_AT=""
# --accept-captured: ARGV ONLY, initialised here and never read from the environment, and handed
# to node as an explicit assignment on the invocation line so an inherited AI_DLC_ACC is
# overwritten. See the NOMATCH-TRANSCRIPT-PRUNED note in the --cite block for what it accepts.
ACC=0
# --cite-batch ROWS: many --cite pairs, no transcript read in full twice. It sets CITE_SET, so every mode test
# below that keys on --cite (the derived corpus directory, the corpus requirement) applies to it;
# CITE_ONE and AUTH_SEEN say whether --cite or --authorized-at was ALSO passed, which it refuses.
CITE_BATCH=0
CITE_ROWS=""
CITE_ONE=0
AUTH_SEEN=0
# --timed-proceed: sets CITE_SET like --cite-batch does, so the corpus rules below apply to it. The
# repeatable flags are newline-joined; TP_OPT says one of its own flags was passed.
TIMED=""; TIMED_SET=0; TP_OPT=0
TP_BINDS=""; TP_BADGED=""; TP_PATH=""; TP_FACTS=""; TP_AT=""; TP_PEND=""
TP_NL='
'

while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
    --transcript) TRANSCRIPT="${2:-}"; shift 2 ;;
    --dir)        DIR="${2:-}"; shift 2 ;;
    --quiet)      QUIET=1; shift ;;
    --count)      COUNT=1; shift ;;
    --cite)       CITE="${2:-}"; CITE_SET=1; CITE_ONE=1; shift 2 ;;
    --cite-batch) CITE_ROWS="${2:-}"; CITE_SET=1; CITE_BATCH=1; shift 2 ;;
    --since)      SINCE="${2:-}"; shift 2 ;;
    --authorized-at) AUTH_AT="${2:-}"; AUTH_SEEN=1; shift 2 ;;
    --accept-captured) ACC=1; shift ;;
    --timed-proceed) TIMED="${2:-}"; TIMED_SET=1; CITE_SET=1; shift 2 ;;
    --binds)        TP_BINDS="$TP_BINDS${2:-}$TP_NL"; TP_OPT=1; shift 2 ;;
    --binds-badged) TP_BADGED="$TP_BADGED${2:-}$TP_NL"; TP_OPT=1; shift 2 ;;
    --acted-path)   TP_PATH="${TP_PATH:+$TP_PATH$'\n'}${2:-}"; TP_OPT=1; shift 2 ;;
    --facts)        TP_FACTS=1; TP_OPT=1; shift ;;
    --acted-at)     TP_AT="${2:-}"; TP_OPT=1; shift 2 ;;
    --pending)      TP_PEND="$TP_PEND${2:-}$TP_NL"; TP_OPT=1; shift 2 ;;
    *) echo "unknown arg: $1" >&2; exit 1 ;;
  esac; [ "$#" -lt "$_args_left" ] || { echo "$1 needs a value" >&2; exit 3; }
done

# --cite-batch CARRIES EACH PAIR'S OWN BOUND IN ITS ROW, so a run-wide --authorized-at would be a
# second bound on the same pair, and --accept-captured's window needs one. A --cite beside it is a
# second question the batch would not answer. All three are refused, before anything is read.
if [ "$CITE_BATCH" -eq 1 ] && { [ "$CITE_ONE" -eq 1 ] || [ "$AUTH_SEEN" -eq 1 ] || [ "$ACC" -eq 1 ]; }; then
  echo "FAIL: --cite-batch carries each pair's authorized-at in its row, and takes no --cite, --authorized-at or --accept-captured beside it" >&2
  exit 1
fi

# --timed-proceed ANSWERS ONE QUESTION ABOUT ONE DECISION. An id outside the grammar, an empty literal
# (which every record contains) or another mode beside it is a usage error, never an answer.
if [ "$TIMED_SET" -eq 1 ]; then
  if ! [[ "$TIMED" =~ ^DP-[0-9]+-[0-9]+$ ]]; then
    echo "FAIL: --timed-proceed takes a decision id DP-<sprint>-<n>; got \"$TIMED\"" >&2; exit 1
  fi
  if [ "$CITE_ONE" -eq 1 ] || [ "$CITE_BATCH" -eq 1 ] || [ "$AUTH_SEEN" -eq 1 ] || [ "$ACC" -eq 1 ] || [ "$COUNT" -eq 1 ]; then
    echo "FAIL: --timed-proceed takes no --cite, --cite-batch, --authorized-at, --accept-captured or --count beside it" >&2; exit 1
  fi
  while IFS= read -r _tp_l; do
    [ -n "$_tp_l" ] || { echo "FAIL: --binds, --binds-badged and --pending take a non-empty value" >&2; exit 1; }
  done <<< "${TP_BINDS}${TP_BADGED}${TP_PEND}end"
elif [ "$TP_OPT" -eq 1 ]; then
  echo "FAIL: --binds, --binds-badged, --acted-path, --acted-at and --pending qualify --timed-proceed and have no meaning without it" >&2
  exit 1
fi

say(){ [ "$QUIET" -eq 1 ] || printf '%s\n' "$*"; }

# NO CORPUS FLAG: DERIVE THIS SESSION'S CORPUS, OR FALL BACK TO THE REFUSAL UNCHANGED.
#
# Every caller used to construct the corpus path itself, and the gate step did it as a model
# transcription (`ls -t` over a `sed`-slugged working directory) that nothing checked: the slug
# rule diverged from the harness's on any checkout path carrying a `.`, and `ls -t | head -1`
# picks whichever session wrote last. A misderived corpus then read as the step's legitimate
# "no transcript" SKIP. The harness exports CLAUDE_CODE_SESSION_ID into every Bash-tool child,
# and the session's transcript is `$HOME/.claude/projects/<slug>/<id>.jsonl` -- so the glob
# below computes NO slug, sorts nothing, and is invariant to the working directory and to the
# install layout (`core/scripts/` here, `scripts/ai-dlc/` in a consumer).
#
# WHAT IS DERIVED DEPENDS ON THE MODE, and one default for both is wrong in whichever mode it was
# not written for:
#   --cite, or --since     the session's slug DIRECTORY. An authorization outlives the session
#                          that recorded it, and --since is a bound on a directory listing --
#                          with --transcript it filters nothing.
#   anything else          the session FILE -- Check 25 counts THIS session's conduct.
# The derived corpus is the LEAD's: a teammate's Bash child sees the lead's session id, and
# per-teammate transcripts under `<slug>/<id>/subagents/` are outside the non-recursive `.jsonl`
# read, so they are excluded by construction rather than by accident.
#
# EXACTLY ONE MATCH OR NOTHING. No id (CI, a plain terminal, a git hook), an id carrying any
# character outside [A-Za-z0-9-] (it is spliced into a glob), no match, or two matches under two
# project slugs all leave both flags empty, and the two refusals below then fire BYTE-FOR-BYTE as
# they always have. A derivation that failed in a NEW way would fail closed on every consumer not
# running Claude Code. An explicit --transcript or --dir is never overridden. Every delegating
# caller (the remediation guard, the gate-adjudication, convergence and escalation validators)
# passes an explicit flag and returns before calling when it has none, so their fail-open and
# fail-closed "no corpus" branches are untouched by this.
# >>> DERIVE-SESSION-CORPUS >>>
if [ -z "$TRANSCRIPT" ] && [ -z "$DIR" ] && [ -n "${CLAUDE_CODE_SESSION_ID:-}" ] && [ -n "${HOME:-}" ]; then
  case "$CLAUDE_CODE_SESSION_ID" in
    *[!A-Za-z0-9-]*) ;;
    *)
      DERIVED_N=0; DERIVED_F=""
      for _dsc in "$HOME"/.claude/projects/*/"$CLAUDE_CODE_SESSION_ID".jsonl; do
        [ -f "$_dsc" ] && [ -r "$_dsc" ] || continue
        DERIVED_N=$((DERIVED_N + 1)); DERIVED_F="$_dsc"
      done
      if [ "$DERIVED_N" -eq 1 ]; then
        if [ "$CITE_SET" -eq 1 ] || [ -n "$SINCE" ]; then
          DIR="$(dirname "$DERIVED_F")"
        else
          TRANSCRIPT="$DERIVED_F"
        fi
      fi
      ;;
  esac
fi
# <<< DERIVE-SESSION-CORPUS <<<

# --cite TAKES A CORPUS, and withholding that was a live deadlock.
#
# This used to read "--cite is a single-transcript query; it never scans a corpus" and
# reject --dir. But --dir exists for the reason the --dir usage line above states -- a
# sprint spans many transcripts once it has handed off -- and that reason applies to a
# CITATION with more force than to an audit. Cited, not restated: a copy of that sentence
# here would drift from it silently.
#
# A resolution record's operator_authorization is verified by shelling here. The caller
# (ai-dlc-acknowledge.sh) passes the CURRENT session's transcript, which is always the
# session asking permission and never the session in which the operator spoke. So a record
# was verifiable only inside the session that wrote it: cross any boundary that starts a
# NEW TRANSCRIPT FILE -- a handoff, or a /clear that opens a new session, but NOT an
# auto-compact, which continues in the same file -- and the citation reported NOMATCH,
# the record stopped counting, and
# --cycle-state regressed RESOLVED -> STALLED -> rc 3 -> every dispatch denied. The record
# survived on disk; its provenance did not survive the session boundary.
#
# Worse, the failure was INVERTED against honesty: with NO transcript the caller fails OPEN
# and the record counts, but with a READABLE transcript merely lacking the quote it fails
# CLOSED. Supplying ground truth was strictly worse than supplying none, and a genuine
# cross-session record was treated exactly like a forged one.
if [ "$TIMED_SET" -eq 1 ] && [ -z "$TRANSCRIPT" ] && [ -z "$DIR" ]; then
  echo "FAIL: --timed-proceed requires --transcript PATH or --dir PATH" >&2
  exit 1
fi
if [ "$CITE_SET" -eq 1 ] && [ -z "$TRANSCRIPT" ] && [ -z "$DIR" ]; then
  echo "FAIL: --cite requires --transcript PATH or --dir PATH" >&2
  exit 1
fi

# --authorized-at ONLY BOUNDS --cite, and a caller that passes it to a checks run has asked for
# a bound nothing will apply. Refusing beats ignoring: the same silence would report a
# fully-unbounded verify with the exit code of a bounded one, which is the defect this flag
# exists to close, one level up.
if [ -n "$AUTH_AT" ] && [ "$CITE_SET" -ne 1 ]; then
  echo "FAIL: --authorized-at bounds --cite and has no meaning without it" >&2
  exit 1
fi

# --accept-captured ONLY WIDENS --cite's pruned-transcript branch, and it needs a time of day
# to centre its window on. Without --cite it would be a flag nothing reads; with an empty or a
# date-only --authorized-at the window it requires is either unbounded or a whole day wide.
# Minutes are the floor, not seconds: escalations.md allows any ISO-8601 UTC timestamp, and a
# minute-precision line is off by under 60s inside a +/-7200s window.
if [ "$ACC" -eq 1 ]; then
  if [ "$CITE_SET" -ne 1 ]; then
    echo "FAIL: --accept-captured qualifies --cite and has no meaning without it" >&2
    exit 1
  fi
  # Whole-string anchors: [[ =~ ]] compiles without REG_NEWLINE, so a value with an embedded
  # newline cannot pass on one well-formed line the way a line-anchored grep would let it.
  ACC_ISO_RE='^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]+)?)?(Z|[+-][0-9]{2}:[0-9]{2})?$'
  if ! [[ "$AUTH_AT" =~ $ACC_ISO_RE ]]; then
    echo "FAIL: --accept-captured requires --authorized-at with a time of day, YYYY-MM-DDTHH:MM (optional :SS, fraction and zone); got \"$AUTH_AT\"" >&2
    exit 1
  fi
fi

if [ -z "$TRANSCRIPT" ] && [ -z "$DIR" ]; then
  echo "FAIL: pass --transcript PATH or --dir PATH" >&2
  exit 1
fi
if [ -n "$TRANSCRIPT" ] && [ ! -r "$TRANSCRIPT" ]; then
  echo "FAIL: transcript not readable: $TRANSCRIPT" >&2
  exit 1
fi
if [ -n "$DIR" ] && [ ! -d "$DIR" ]; then
  echo "FAIL: dir not readable: $DIR" >&2
  exit 1
fi

command -v node >/dev/null 2>&1 || { echo "FAIL: node is required" >&2; exit 1; }

THRESHOLD=$(( BUDGET + GRACE ))

# --- AI_DLC_ROOT ------------------------------------------------------------
# Read by ONE question only: where the operator answers log lives, which --cite consults to
# tell a pruned transcript from a fabricated citation (the NOMATCH-TRANSCRIPT-PRUNED note in
# the --cite block). Walked up for a marker, never counted in `..` hops, because this script
# runs from <root>/core/scripts, <root>/scripts/ai-dlc and <root>/scripts. The install path
# outranks CLAUDE_PROJECT_DIR (I75): the harness sets that for whatever repo the session
# started in, so reading it first answers about another tree. Unresolved is /nonexistent,
# not an exit: no log is found there, the verdict stays the plain NOMATCH, and the --cite
# block says on stderr that the check was skipped. Inline on purpose; locating a shared lib
# is the same unsolved problem.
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
SB_SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SB_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$SB_ROOT" ] || SB_ROOT="$(ai_dlc_resolve_root "$SB_SCRIPT_DIR" || true)"
[ -n "$SB_ROOT" ] || SB_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$SB_ROOT" ] || SB_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
SB_ROOT="${SB_ROOT:-/nonexistent}"
# --- end AI_DLC_ROOT --------------------------------------------------------

AI_DLC_LOGROOT="$SB_ROOT" AI_DLC_T="$TRANSCRIPT" AI_DLC_D="$DIR" AI_DLC_TH="$THRESHOLD" AI_DLC_B="$BUDGET" AI_DLC_MB="$MAX_BEATS" AI_DLC_Q="$QUIET" AI_DLC_C="$COUNT" AI_DLC_CITE="$CITE" AI_DLC_CITE_SET="$CITE_SET" AI_DLC_SINCE="$SINCE" AI_DLC_AUTH_AT="$AUTH_AT" AI_DLC_ACC="$ACC" AI_DLC_CITE_BATCH="$CITE_BATCH" AI_DLC_CITE_ROWS="$CITE_ROWS" AI_DLC_TP="$TIMED" AI_DLC_TP_BINDS="$TP_BINDS" AI_DLC_TP_BADGED="$TP_BADGED" AI_DLC_TP_FACTS="$TP_FACTS" AI_DLC_TP_PATH="$TP_PATH" AI_DLC_TP_AT="$TP_AT" AI_DLC_TP_PEND="$TP_PEND" node <<'NODE'
const fs = require("fs"), path = require("path");
// LEAVE BY NORMAL TEARDOWN, NEVER BY A SYNCHRONOUS EXIT. After heavy allocation a synchronous exit can
// deadlock node's platform shutdown: the main thread joins a compile worker that waits for a collection
// only the main thread can run. So an exit call here sets the status and throws, and the program ends when
// nothing is left to run. An exit call inside a `try` whose `catch` takes everything would be swallowed and
// execution would continue, so no exit call may sit inside one.
const SB_LEAVE = Symbol("leave");
process.exit = (c) => { process.exitCode = c === undefined ? 0 : c; throw SB_LEAVE; };
process.on("uncaughtException", (e) => { if (e !== SB_LEAVE) { console.error(e && e.stack ? e.stack : e); console.error("FAIL: the check could not run (the uncaught error above). This is not a violation. If a damaged transcript line caused it, that line stays in this session's transcript: hand off to a new session, which starts a clean one."); process.exitCode = 4; } });
const TH = +process.env.AI_DLC_TH, BUDGET = +process.env.AI_DLC_B;
const MAX_BEATS = +process.env.AI_DLC_MB;
const QUIET = process.env.AI_DLC_Q === "1";
const COUNT = process.env.AI_DLC_C === "1";
// WHETHER --cite WAS PASSED, NOT WHAT IT SAID. Keyed on the text, an EMPTY needle skipped the
// citation block and ran the checks mode instead, whose clean exit 0 is the byte a caller reads
// as MATCH. The block must be reached for every needle so the floor below can refuse it.
const CITE = process.env.AI_DLC_CITE_SET === "1";
const CITE_TEXT = process.env.AI_DLC_CITE || "";
// --cite-batch: the rows, and whether the flag was passed. See the batch arm of the --cite block.
const CITE_BATCH = process.env.AI_DLC_CITE_BATCH === "1";
const CITE_ROWS = process.env.AI_DLC_CITE_ROWS || "";
// --timed-proceed: the decision id, set only from argv (the bash side assigns it on the node line).
const TIMED = process.env.AI_DLC_TP || "";
const SINCE = process.env.AI_DLC_SINCE || "";
const AUTH_AT = process.env.AI_DLC_AUTH_AT || "";
// Set only from argv: the bash side assigns AI_DLC_ACC on the node invocation line itself.
const ACC = process.env.AI_DLC_ACC === "1";
// A LITERAL, READ FROM NO ENVIRONMENT AND NO FLAG. Every other tunable in this file is a
// BUDGET -- widen it and the check reports differently about the same facts. This one is a
// PROVENANCE bound: widen it and the check stops asking the question, while its output, its
// exit codes, every fixture and every receipt stay identical. Readers inherit the environment
// they are run in and the remediation guard runs in the lead's, so `export` of a large value
// would be a one-word way to turn off the arm that stands between a lead and lifting its own
// gate deny. 7200 is derived in the --authorized-at note above, from the reference consumer's
// own citation rows; moving it is a code change reviewed against that corpus.
const CITE_AUTH_TOLERANCE_S = 7200;
// THE CITATION FLOOR, measured on the NORMALISED needle and defined only here. Every caller
// compared its own bash `${#quote}` against 12 while this program collapsed whitespace and
// trimmed before matching, so `"          yes"` (13 bytes, 3 normalised) and twelve spaces
// (EMPTY normalised, and `includes("")` is true of every turn) both verified against any
// operator turn in the window. A caller's length check is a courtesy message; this is the
// refusal. Like the tolerance above it is a literal with no environment or flag override.
const CITE_MIN_NORM_CHARS = 12;
const one = process.env.AI_DLC_T, dir = process.env.AI_DLC_D;

// AskUserQuestion measures the human's think-time, not machine starvation.
//
// `advisor` IS EXEMPT BY DECISION, NOT BY OMISSION. It is a server-side tool: it takes no
// parameters, it cannot be backgrounded, and while it runs the operator cannot steer. Rule 29
// names it as the one bounded foreground exception and Rule 32's text names the touchpoints
// (R and P re-arm every outstanding join first). This set exempts EVERY advisor call, at a
// touchpoint or not; the confinement is prose and nothing here checks it. Measured over the
// reference consumer's lead transcripts: 14 completed advisor calls, median 94s, max 176s,
// 4 of 14 past the 150s threshold, 3 more with no result recorded. Charged, each of those
// would be a STARVATION row against a call the rules require; the reader above sees it and
// this line excuses it by name. Every other server tool is still charged.
//
// `Yield` is the harness's idle wait, measured to end the moment anything arrives, an
// operator's queued message included, so it cannot starve steering; it is exempt by name.
const EXEMPT = new Set(["AskUserQuestion", "advisor", "Yield"]);
// EXEMPT_PUSH: the bare `git push` the pipeline mandates in the foreground. It reproduces the
// hook's `pushfirst` and `chained` (ai-dlc-foreground-budget.sh) in behaviour: jq's regexes and
// these differ only where a newline sits in the command, and any newline already makes `chained`
// true on both sides. The `foreground-budget-deny` fixture holds the two verdicts equal.
const PUSH_FIRST = /^[ \t]*(cd[ \t]+[^;&|\n]+(&&[ \t]*|[;\n][ \t\n]*))?([A-Za-z_][A-Za-z0-9_]*=[^ \t;&|\n]*[ \t]+)*git[ \t]+push([ \t]|$)/;
const PUSH_CD = /^[ \t]*cd[ \t]+[^;&|\n]+&&/;
const PUSH_CHAINED = /[;\n|]|&&|(^|[^>&])&($|[^&>])/;
const EXEMPT_PUSH = (c) => {
  const s = c == null ? "" : String(c);
  return PUSH_FIRST.test(s) && !PUSH_CHAINED.test(s.replace(PUSH_CD, ""));
};
const ADVANCING = new Set(["Agent", "Task", "Skill", "TaskCreate"]);

// THE genuine-operator-message predicate: "a real human FREELY TYPED this". Returns the
// cleaned message text, or "" if the record is not a free-text operator turn (tool_result,
// harness/system injection, teammate traffic, or the auto-compact resume prompt). Keep every
// exclusion here in lockstep with the "NOT AN OPERATOR MESSAGE" header notes.
//
// Check B (steamroll) is its ONLY caller. --cite calls citableOperatorText below, which is
// this plus one carefully-bounded addition. The two were deliberately separated; see the note
// on citableOperatorText for why sharing one predicate was wrong in BOTH directions.
const genuineOperatorText = (r) => {
  if (!r || r.type !== "user") return "";
  // THE HARNESS'S OWN FLAG, and the only exclusion here that does not have to be spelled as a
  // prefix. `isMeta:true` is what Claude Code sets on a user-shaped record IT wrote: skill
  // re-load notices, re-invocation notes, usage-limit resets, "please continue" nudges. The
  // prefix list below is a list of the injections somebody happened to see; this is the
  // producer saying so. Measured over the reference consumer's 252 transcripts (205851 records
  // after the sidechain filter, 38572 type:user): 984 records accepted as operator text, 90 of
  // them isMeta -- "Skill /ai-dlc-update is already loaded above; instructions unchanged.",
  // "(Re-invocation of /ai-dlc-update ...)", "Your claude.ai usage limit has reset. Continue the
  // task you were working on". Every one is over twelve characters and would have verified a
  // citation quoting it. All 90 arrived through THIS arm and none through the AskUserQuestion
  // or command-args arms, which is why the test sits here and is not restated in
  // citableOperatorText: a guard there would have no subject today.
  if (r.isMeta === true) return "";
  const c = r.message?.content;
  if (Array.isArray(c) && c.some(b => b.type === "tool_result")) return "";
  const txt = typeof c === "string" ? c
    : Array.isArray(c) ? c.map(b => (b.type === "text" ? b.text : "")).join(" ") : "";
  return operatorPromptText(txt);
};

// The text half of genuineOperatorText, shared with queuedOperatorText so the two cannot drift:
// strip system-reminder blocks, trim, and refuse every harness/teammate injection by its prefix.
function operatorPromptText(raw) {
  const txt = (raw || "").replace(/<system-reminder>[\s\S]*?<\/system-reminder>/g, "").trim();
  if (!txt) return "";
  if (/^(<task-notification|<local-command|<command-|<agent-message|<teammate-message|Caveat:|\[Request interrupted|## Context Usage|Stop hook feedback|Base directory|Another Claude session sent a message)/.test(txt)) return "";
  if (/<teammate-message/.test(txt)) return "";
  if (/^This session is being continued from a previous conversation/.test(txt)) return "";
  return txt;
}

// ---------------------------------------------------------------------------
// A message the operator typed WHILE THE LEAD WAS MID-TURN: citable, but NOT steamroll-relevant.
//
// WHY THIS EXISTS. Claude Code does not write such a message as a type:"user" record. It writes
//
//     {"type":"attachment","attachment":{"type":"queued_command","prompt":"<text>",
//      "origin":{"kind":"human"},"commandMode":"prompt","humanTurn":true,...},"timestamp":...}
//
// so genuineOperatorText's `r.type !== "user"` test rejects it, and --cite read NOMATCH on words
// the operator really typed ("i have no comments for retro. Proceed." on the reference consumer).
//
// THE ORIGIN IS A STRICT ALLOWLIST: `origin.kind === "human"` exactly. The same record shape
// carries machine and teammate traffic under other kinds -- `task-notification` (a background
// task's completion notice), `peer` (another session's SendMessage) and `coordinator` -- and a
// record with no origin at all exists too. None of those is the operator speaking, so a missing
// origin and every other kind return "". The kind test is the ONLY protection against a peer
// record: its prompt opens with a bare `<cross-session-message` tag, which the shared prefix list
// in operatorPromptText does not exclude. `humanTurn` is not tested: it coincides with
// kind "human" on every queued record measured, so a guard on it would have no subject.
//
// Subagent records never reach this arm: the --cite reader drops `isSidechain` records before any
// predicate runs. The record's top-level `timestamp` is what --cite windows on, as for every arm.
//
// WHY --cite ONLY. Check B keeps genuineOperatorText alone: measured on the reference consumer,
// adding this arm there moved Check B's candidates 555 -> 702 and its rows 3 -> 4, and the one new
// row was a false positive (a queued "handoff" the lead then carried out as asked).
const queuedOperatorText = (r) => {
  if (!r || r.type !== "attachment") return "";
  const a = r.attachment;
  if (!a || a.type !== "queued_command") return "";
  if (!a.origin || typeof a.origin !== "object" || a.origin.kind !== "human") return "";
  if (typeof a.prompt !== "string") return "";
  return operatorPromptText(a.prompt);
};

// ---------------------------------------------------------------------------
// AskUserQuestion answers: citable, but NOT steamroll-relevant.
//
// WHY THIS EXISTS. genuineOperatorText rejects any record carrying a tool_result (:189).
// An AskUserQuestion answer arrives in the transcript as EXACTLY that shape -- a type:"user"
// record whose content array holds a tool_result replying to the AskUserQuestion tool_use. So
// --cite structurally could not accept ANY AskUserQuestion-sourced answer as a citable
// operator message. Not one bad citation: a closed class.
//
// That is the MIRROR of the failure Check 2a exists to catch. Rule 11(a) names AskUserQuestion
// as the sanctioned mechanism for exactly this kind of operator decision, and the reference
// consumer dispositioned a HARD_BLOCK through it. Citing that answer in Check 2a's own format
// failed with the identical message the S290 fabrication case produced ("appears in NO genuine
// operator message in the transcript") -- a genuine, mechanism-sanctioned citation rejected,
// rather than a fabricated one accepted.
//
// WHY THE PREDICATE IS SPLIT RATHER THAN WIDENED. Sharing one predicate was wrong in both
// directions, and widening genuineOperatorText would have broken Check B:
//
//   Check B asks "did an operator message land that the lead then executed straight
//   through?" The lead SOLICITS an AskUserQuestion answer. No pause flag is set, because the
//   answer is a tool result rather than a UserPromptSubmit, and no acknowledgement is owed --
//   the lead already stopped and asked. Every AskUserQuestion -> advance sequence would score
//   as a steamroll, in the one check whose design notes twice warn against reading a machine
//   event as a human one.
//
//   --cite asks a different question: "did the operator actually say these words?" For that,
//   a deliberate timestamped selection is evidence of the same kind as typed prose.
//
// WHY ONLY THE ANSWER SIDE. The tool_result text is
//
//     Your questions have been answered: "<question>"="<answer>", "<question>"="<answer>". ...
//
// and the QUESTIONS are text the LEAD authored. Accepting the whole string would let a lead
// cite words it wrote itself and pass the provenance check -- reintroducing the S290
// fabrication through the fix for its mirror image. Only the answer side of each pair is
// returned. The extraction stops at the first unescaped quote, so an answer containing a
// literal `"` is truncated rather than over-read: a citation may fail to match, which is the
// safe direction for a provenance check.
//
// The answers stay a LIST here: --cite compares a disposition-shaped quote against each single
// answer (see carriesQuote), and the joined string below serves every other use.
const askUserQuestionAnswerList = (r, askIds) => {
  if (!r || r.type !== "user") return [];
  const c = r.message?.content;
  if (!Array.isArray(c)) return [];
  const out = [];
  for (const b of c) {
    if (b.type !== "tool_result" || !askIds.has(b.tool_use_id)) continue;
    const raw = typeof b.content === "string" ? b.content
      : Array.isArray(b.content) ? b.content.map(x => (x.type === "text" ? x.text : "")).join(" ")
      : "";
    for (const m of raw.matchAll(/"\s*=\s*"([^"]*)"/g)) out.push(m[1]);
  }
  return out;
};
const askUserQuestionAnswers = (r, askIds) => askUserQuestionAnswerList(r, askIds).join(" ").trim();

// ---------------------------------------------------------------------------
// Slash-command arguments: citable, but NOT steamroll-relevant.
//
// WHY THIS EXISTS. genuineOperatorText rejects any record whose text opens with `<command-`.
// A slash-command turn reaches the transcript as that envelope, with what the operator
// actually typed inside <command-args>:
//
//     <command-message>ai-dlc</command-message>
//     <command-name>/ai-dlc</command-name>
//     <command-args>Sprint 300: take the ETH-REWARDS ... through to production</command-args>
//
// So --cite could not accept ANY text an operator supplied to a slash command. That is not an
// edge case: /ai-dlc IS the sprint kickoff, which makes the SPRINT'S OWN SCOPE the single
// largest class of operator prose the requirement chain rests on, and it was structurally
// uncitable. Measured on the reference consumer: 5508 operator text records, 643 rejected by
// the `<command-` arm, 304 of them carrying non-empty args, 148 of those /ai-dlc invocations.
//
// The failure that surfaced it: a lead recorded `user_request_verbatim` as a POINTER to the
// previous sprint's locked block, planned three stories sharing not one identifier with what
// the operator asked for, and passed four consecutive gates. Nothing could contradict the
// pointer, because the operator's actual words were invisible to the only verifier that could
// have refuted it.
//
// WHY THE PREDICATE IS SPLIT RATHER THAN WIDENED -- and this time it is measured. Check B asks
// "did an operator message land that the lead then executed straight through?" A /ai-dlc
// invocation is followed by pipeline-ADVANCING calls BY DESIGN; dispatching is what the
// operator invoked it to do. On the reference consumer, 305 of the 643 command-envelope
// records are followed by an advancing call before the next genuine operator turn, against
// 183 for the free-typed records that are Check B's real subject. Widening genuineOperatorText
// would therefore have nearly TRIPLED Check B's candidate set with sprint starts -- every one
// a false positive, in the one check whose design notes twice warn against reading a
// solicited event as an unsolicited one.
//
// WHY ONLY THE ARGS SIDE. <command-name> is scaffolding the HARNESS wrote, and
// <command-message> is its echo. Accepting the whole envelope would let a lead cite the string
// `/ai-dlc` -- a token no operator composed -- and pass a provenance check. Only <command-args>
// is returned, by a regex that structurally cannot reach a sibling <local-command-stdout>:
// command OUTPUT is not operator input. An invocation with empty args (`/ai-dlc`) yields "" and
// stays uncitable, which is correct -- nothing was said. `/ai-dlc resume` yields `resume`: citable, and
// no answer to a decision, which is why --timed-proceed drops it (ROUTING, below).
const commandArgsText = (r) => {
  if (!r || r.type !== "user") return "";
  const c = r.message?.content;
  if (Array.isArray(c) && c.some(b => b.type === "tool_result")) return "";
  let txt = typeof c === "string" ? c
    : Array.isArray(c) ? c.map(b => (b.type === "text" ? b.text : "")).join(" ") : "";
  txt = (txt || "").replace(/<system-reminder>[\s\S]*?<\/system-reminder>/g, "").trim();
  // Only a command envelope. This arm widens nothing else that genuineOperatorText rejects.
  if (!/^<command-/.test(txt)) return "";
  const out = [];
  for (const m of txt.matchAll(/<command-args>([\s\S]*?)<\/command-args>/g)) out.push(m[1]);
  return out.join(" ").trim();
};

// The --cite predicate. genuineOperatorText, plus an AskUserQuestion answer, plus the
// arguments an operator typed to a slash command, plus a human-origin queued message
// (queuedOperatorText: `queued_command` attachments of origin.kind "human" only; peer,
// task-notification and coordinator kinds, and a missing origin, stay rejected). Every OTHER
// tool_result shape stays rejected -- a Bash result, a file read, a subagent return is not an
// operator message however operator-sounding its bytes are.
const citableOperatorText = (r, askIds) =>
  genuineOperatorText(r) || askUserQuestionAnswers(r, askIds) || commandArgsText(r)
    || queuedOperatorText(r);

// A WRITE THE PAUSE HOOK ALLOWS IS NOT A STEAMROLL. Check B asks "did the lead execute straight
// through an operator message?", and core/hooks/ai-dlc-acknowledge.sh is what decides that live:
// its Write|Edit|MultiEdit|NotebookEdit arm allows, while paused, the empty-bodied `) ;;` arms
// that precede its generic `*/_bmad-output/*` arm -- the updater's scratch space, the resolution
// record, the pipeline snapshot and its history file. The hook's comments beside each arm carry
// the reason; this file does not restate them. Scoring one of those writes says the lead
// steamrolled with a call the hook itself sanctions. Measured on the reference consumer over
// --since 2026-10-15T18:49:36Z: 3 of Check B's 5 rows were `pipeline-snapshot.md` Edits.
//
// THE LIST IS THE HOOK'S CASE PATTERNS, VERBATIM, and vem I128 byte-compares it against the arms
// it derives from the hook, in both directions -- so it cannot drift. Each is converted with
// bash-`case` semantics: `|` separates alternatives, `*` matches any run INCLUDING `/`, every
// other byte is literal, and the match is anchored over the whole path. That is why a nested
// `planning-artifacts/s292/x-resolution-p2.md` is exempt and `pipeline-snapshot.archive.x.md`
// is not (the history arm is literal on purpose; see the hook).
// >>> I128 PAUSE-WRITE ALLOW ARMS: the hook's case patterns, verbatim >>>
const PAUSE_WRITE_ALLOW = [
  "*/_bmad-output/ai-dlc-update/*|_bmad-output/ai-dlc-update/*",
  "*/_bmad-output/planning-artifacts/*-resolution-p*.md|_bmad-output/planning-artifacts/*-resolution-p*.md",
  "*/_bmad-output/pipeline-snapshot.md|_bmad-output/pipeline-snapshot.md",
  "*/_bmad-output/pipeline-snapshot-history.md|_bmad-output/pipeline-snapshot-history.md",
];
// <<< I128 PAUSE-WRITE ALLOW ARMS <<<
const caseGlobRe = (alt) =>
  new RegExp("^" + alt.split("*").map(s => s.replace(/[.+?^${}()|[\]\\\/]/g, "\\$&")).join(".*") + "$");
const PAUSE_WRITE_ALLOW_RE = PAUSE_WRITE_ALLOW.flatMap(p => p.split("|")).map(caseGlobRe);
const isPipelineArtifact = (fp) =>
  /(^|\/)_bmad-output\//.test(fp) && !PAUSE_WRITE_ALLOW_RE.some(re => re.test(fp));

const isAdvancing = (b) => ADVANCING.has(b.name) ||
  (/^(Write|Edit|MultiEdit|NotebookEdit)$/.test(b.name) &&
   isPipelineArtifact(b.input?.file_path || ""));

// AN UPDATER SESSION ADVANCES NOTHING, as the hook decides it. The hook scans the session's own
// transcript with the ERE below and the LAST match decides (acknowledge.sh's I126 scan): a typed
// `/ai-dlc-update` or `Skill(ai-dlc-update)` makes it an updater session, a typed `/ai-dlc` or
// `Skill(ai-dlc)` makes it a pipeline session. The current call's own `skill` payload overrides
// that. In an updater session the hook allows every Agent/Task/Skill/TaskCreate and every
// `_bmad-output/` write, so none of them is a steamroll here either. Check B replays that PER
// CALL, IN TRANSCRIPT ORDER: a record's markers apply from that record on, so `/ai-dlc-update`
// followed by `/ai-dlc` is a pipeline session again. The ERE is the hook's, byte for byte, and
// vem I128 binds it to the line after acknowledge.sh's I126 opener. It is a String.raw so the
// source bytes ARE the value, and run as a JS RegExp over every raw transcript line that is not an
// `api-request-blob` line it means what grep -E means (`\\n` is the JSON-escaped newline, `\{` a literal brace). Measured on the
// reference consumer: the other 2 of Check B's 5 rows were `Skill(ai-dlc-update)` calls, each
// the operator's own typed `/ai-dlc-update`.
// >>> I128 UPDATER MARKER ERE: acknowledge.sh's I126 scan pattern, verbatim >>>
const UPDATER_MARKER_ERE = String.raw`"role":"user","content":"<command-message>ai-dlc(-update)?</command-message>\\n<command-name>/ai-dlc(-update)?</command-name>|"name":"Skill","input":\{"skill":"ai-dlc(-update)?"`;
// <<< I128 UPDATER MARKER ERE <<<
const UPDATER_MARKER_RE = new RegExp(UPDATER_MARKER_ERE, "g");

// A LEAD'S BUILT-IN Explore DISPATCH IS ALLOWED WHILE PAUSED, as the hook decides it
// (acknowledge.sh's Explore allowance, the `Agent|Task)` arm after Check 2a), so it is not a
// steamroll either -- and the hook's own deny text offers that dispatch to a paused lead. The
// hook allows it when every conjunct holds; each is mirrored here, compared the way the hook does:
//   - the tool is Agent or Task;
//   - `subagent_type` is exactly "Explore" (the hook compares inside jq, so "explore",
//     "Explore " and ["Explore"] are something else -- `===` refuses all three);
//   - neither a `name` nor a `team_name` KEY is present. jq's `has()` is true for `"name": null`,
//     so this tests the key with `in`, never the value's truthiness;
//   - the prompt does not match the hook's team-roles ERE below. An absent prompt reads as "",
//     as the hook's `// empty` does, and is allowed.
// NOT RE-CHECKED: the empty agent_id -- Check B reads only non-sidechain records (the
// `!r.isSidechain` filter where the transcript is read), which are the lead's own calls.
// NOT MODELLED: `explore_shadowed`. When an agent definition named Explore exists the hook DENIES
// the call, and a denied call is already acquitted by `denied`, so modelling it here would
// change no count. Measured on graph: 0 agent definitions named Explore.
// The ERE is the hook's, byte for byte, and vem I128 binds it to the `grep -qE '...' <<<
// "$EXPLORE_PROMPT"` line of acknowledge.sh. A String.raw so the source bytes ARE the value; the
// hook greps line by line and the pattern cannot cross a newline, so one test over the whole
// prompt means what grep -qE means.
// The TESTED STRING is the one the hook builds: `jq -r '.tool_input.prompt // empty'` gives ""
// for null, false or a missing key, a string raw, and anything else as JSON text, containers
// pretty-printed at two spaces -- so an object prompt citing a role is denied there and must
// count here. Measured against jq -r for 1, 0, true, false, null, arrays, objects and nested
// containers: identical, except a number's spelling (1.50, 1E+3), which carries no letter and
// cannot match the role ERE on either side. vem I128 binds the RegExp construction line below
// the terminator, so the ERE bytes it compares are the ERE actually tested.
// >>> I128 EXPLORE ROLE ERE: acknowledge.sh's Explore-prompt pattern, verbatim >>>
const EXPLORE_ROLE_ERE = String.raw`team-roles/[a-z][a-z-]*\.md`;
// <<< I128 EXPLORE ROLE ERE <<<
const EXPLORE_ROLE_RE = new RegExp(EXPLORE_ROLE_ERE);
// A prompt carrying THE ROLE LINE (ai-dlc-dispatch-guard.sh CONTRACT header) is treated as a citation, as the hook's
// awk does: the first unfenced `role: <r>` line, trailing blanks and CR ignored, lines inside a ``` or ~~~ fence skipped.
const hasRoleLine = (s) => {
  let fence = false;
  for (const ln of s.split("\n")) {
    if (/^[ \t]*(\x60{3}|~~~)/.test(ln)) { fence = !fence; continue; }
    if (!fence && /^role: [a-z][a-z-]*[ \t\r]*$/.test(ln)) return true;
  }
  return false;
};
const isPausedExploreAllowed = (b) => {
  const input = b.input;
  if (!(b.name === "Agent" || b.name === "Task")) return false;
  if (!input || typeof input !== "object") return false;
  if (input.subagent_type !== "Explore") return false;
  if ("name" in input || "team_name" in input) return false;
  const p = input.prompt;
  const t = p == null || p === false ? "" : typeof p === "string" ? p : JSON.stringify(p, null, 2);
  return !EXPLORE_ROLE_RE.test(t) && !hasRoleLine(t);
};
// The verdict of the LAST marker on one raw line, keyed as the hook's `case` keys it, by suffix:
// 1 updater, 0 pipeline, null no marker. The hook drops `api-request-blob` lines, which copy earlier
// messages, and scans every other line, sidechain records included; so a blob is null here, and
// this runs before the sidechain filter.
const lineUpdaterVerdict = (l) => {
  if (l.startsWith('{"type":"api-request-blob"')) return null;
  let v = null;
  for (const m of l.matchAll(UPDATER_MARKER_RE)) {
    const s = m[0];
    if (s.endsWith("/ai-dlc-update</command-name>") || s.endsWith('"skill":"ai-dlc-update"')) v = 1;
    else if (s.endsWith("/ai-dlc</command-name>") || s.endsWith('"skill":"ai-dlc"')) v = 0;
  }
  return v;
};
// The call's own payload (acknowledge.sh :219-222), else the verdict of every line BEFORE the
// call's record -- what the hook's scan could see when the call arrived.
const updBefore = new WeakMap();
const inUpdaterSession = (b, upd) =>
  b.name === "Skill" && b.input?.skill === "ai-dlc-update" ? true
  : b.name === "Skill" && b.input?.skill === "ai-dlc" ? false
  : upd === 1;

// A wait BEAT is a foreground Bash call that sleeps AND file-tests a
// _bmad-output/ path. All three clauses are load-bearing, and each was added
// because the looser version misfired on the reference corpus (405 foreground
// wait calls):
//
//   sleeps                -- the signal that it is WAITING. We do not enumerate
//                            spellings (until / while / for+seq); that would just
//                            be a list of the ones we happened to have seen.
//   names _bmad-output/   -- scopes this to PIPELINE deliverables. Rule 29's
//                            file-wait beat exists because an absent deliverable
//                            is Rule 20 NON-DELIVERY, whose remedy is re-dispatch.
//                            A lead polling a deploy, a `gh pr` merge state, or an
//                            ECS task is in no such situation -- there is nothing
//                            to re-dispatch and 10 beats is the wrong ceiling for a
//                            rollout. 323 of the 405 are these; bounding them would
//                            be the validator inventing a rule ai-dlc never made.
//   file-existence test   -- distinguishes waiting ON a deliverable from merely
//                            TEE-ING a log into _bmad-output/ while polling
//                            something else. Without it, 51 of 78 remaining hits
//                            were `gh pr create`, flag removal, and log tails.
const isWaitBeat = (b) => b.name === "Bash" &&
  b.input?.run_in_background !== true &&
  /\bsleep\s+\d/.test(b.input?.command || "") &&
  /_bmad-output\//.test(b.input?.command || "") &&
  /(\[\s*-[sfe]\s|test\s+-[sfe]\s)/.test(b.input?.command || "");

// The auto-compact resume prompt is a harness injection, not an operator steer.
// See "NOT AN OPERATOR MESSAGE" in the header before touching this.
const isCompactResume = (t) =>
  /^This session is being continued from a previous conversation/.test(t);

// A call the ai-dlc-acknowledge.sh PreToolUse hook DENIED. It surfaces as a
// tool_result with is_error:true carrying the hook's reason. The lead attempted to
// advance and was STOPPED -- that is the mechanism working, not a steamroll. See
// "A BLOCKED ATTEMPT IS NOT A STEAMROLL" in the header.
const DENY_MARK = /AI\/DLC Rule 29: the pipeline is PAUSED/;
const isDenied = (b) => {
  if (!b || b.is_error !== true) return false;
  const raw = typeof b.content === "string" ? b.content : JSON.stringify(b.content || "");
  return DENY_MARK.test(raw);
};

// A call ANY PreToolUse hook refused ran none of its parts. A pause-flag clear folded into a
// compound Bash call is lost when another hook denies the call for its OTHER part, and the
// harness records that refusal with this prefix. A non-zero `Exit code` result is NOT one: the
// command ran, and an `rm -f` before a failing command still cleared the flag.
const HOOK_DENY_MARK = /^PreToolUse:\w+ hook error:/;
const isHookDenied = (b) => {
  if (!b || b.is_error !== true) return false;
  const raw = typeof b.content === "string" ? b.content : JSON.stringify(b.content || "");
  return DENY_MARK.test(raw) || HOOK_DENY_MARK.test(raw);
};

// The pause-flag clear as one script call, anchored at the command's start: an optional `cd <dir> &&`, an optional
// path before scripts/ai-dlc/, an optional `2>&1`, then the end of the command, or `&&` and a rest of the line that
// holds no `;`, `|` or newline. After one of those the call's status can be another command's, so such a call does not
// match, nor does a mention of the command inside another one.
const CLEAR_SCRIPT = /^\s*(?:cd\s+(?:"[^"\n]*"|'[^'\n]*'|[^\s;|&<>]+)\s*&&\s*)?bash\s+(?:[^\s;|&<>]*\/)?scripts\/ai-dlc\/handoff-run\.sh\s+clear-pause(?:\s+2>&1)?\s*(?:$|&&[^;|\n]*$)/;

// A sprint that HANDED OFF does not run in one transcript: a fresh CLI invocation or a
// /resume starts a new file. An AUTO-COMPACT does not, on Claude Code -- the compaction
// boundary record sits mid-file, with conversation on both sides of it and one unchanging
// sessionId spanning both -- so a compacted session is still one transcript, and a scan of 1
// on a sprint that never handed off is complete rather than narrow. Where a handoff DID
// occur, a single --transcript scan covers only the file it names -- in a long sprint, a
// minority of it. Checks A and B therefore cannot fail for anything in the sessions it never
// opened, and the retro cites a PASS produced by a scope that excluded the region where its
// failures live. Measured on the reference consumer: run as retro.md then directed
// (one transcript) the audit returned PASS; run across that sprint's three transcripts,
// Check B returned FAIL (B -- STEAMROLL): 2 -- both in a session the directed invocation
// never opened, and one of them a violation the sprint had already recorded by hand.
//
// --dir is the sprint-scoped mode, and --since bounds it. Without the bound it scans the
// project's whole session history, which over-reports across sprint boundaries and makes the
// count meaningless against Check 25's previous-gate baseline. The filter is on file mtime:
// a transcript last written before the sprint opened cannot hold an event inside it. Files
// excluded are REPORTED, never silently dropped -- a narrow scan must be visible, which is
// the whole defect being fixed here.
// SAME DEFECT, THE OTHER OUTPUT PATH. `--cite` is THE genuine-operator predicate --
// the convergence validator, the escalation gate and the remediation guard all delegate
// their \"a real human said this\" question to it -- and it reported only a COUNT, so a
// citation verified against the wrong corpus was byte-identical to one verified against
// the right one. The corpus SOURCE rather than every member: --cite runs on every gate
// call and the discriminator is which corpus was consulted, not which files it held.
const CORPUS_ID = path.resolve(one || dir);
let skippedBySince = 0;
const files = one ? [one]
  : fs.readdirSync(dir).filter(f => f.endsWith(".jsonl")).map(f => path.join(dir, f))
      .filter(f => {
        if (!SINCE) return true;
        const cut = Date.parse(SINCE);
        if (Number.isNaN(cut)) return true;
        let mt;
        try { mt = fs.statSync(f).mtimeMs; } catch { return true; }
        if (mt >= cut) return true;
        skippedBySince++;
        return false;
      });

// ---- --cite: provenance-citation query (single transcript) ------------------
// Answer one mechanical question: is CITE a verbatim (whitespace-normalized,
// case-insensitive) substring of a GENUINE operator message at or after --since,
// and -- when the caller can say when its record claims the authorization happened --
// within the --authorized-at window rather than anywhere in the project's history?
// It deliberately does NOT judge whether those words AUTHORIZE anything -- that is
// an LLM judgment, itself forgeable, and the caller (a resolution record's operator_
// authorization field) surfaces the words verbatim for the human to own the meaning.
// The machine notarizes provenance; the human owns meaning.
if (CITE) {
  const norm = (s) => (s || "").replace(/\s+/g, " ").trim().toLowerCase();
  // THE CORPUS, READ PER FILE, AND ONLY WHEN A PAIR NEEDS IT. `files` is already [one] for
  // --transcript and the since-bounded directory listing for --dir, so this needs no second
  // assembly. A needle refused before any record is read (NOMATCH-SHORT, an unparseable
  // --authorized-at) never triggers a read. What one member yields is kept in citeFiles, so one
  // process reads a member in full at most once, whatever its pairs ask. askIds is built over EVERY
  // record of the set being answered over before any record's citable text is taken; `cands` keeps the
  // records with citable text, in corpus order. Nothing kept depends on a pair's needle or bound.
  //
  // THE WINDOW SET FIRST. A --dir pair with an --authorized-at is answered over the members that can
  // hold the cited moment (citeWindow) before the rest is read in full. Only a MATCH is an answer there; any
  // other outcome reads the remaining members and decides over the whole of `files`, so every NOMATCH,
  // its token and its note are facts about the whole corpus. A bound on those would change a verdict.
  //
  // STREAMED, NEVER HELD. Each member is read synchronously in fixed chunks and split on the
  // newline BYTE; a complete line is decoded alone (a newline byte never sits inside a UTF-8
  // sequence, so this decodes exactly as the whole file did) and its record is dropped once the
  // line is done. What survives a line is only what citePair reads: the record count, the
  // AskUserQuestion tool_use ids, and per citable record a compact tuple. A record whose text
  // can come only from an AskUserQuestion answer keeps its answer blocks unresolved, because
  // the tool_use naming them may sit in a later member; citeResolve resolves every tuple against
  // the askIds of the whole set it is given. A member that fails to open, or fails
  // part-way, contributes nothing, as an unreadable one always has; one whose record threw is kept
  // as that error and throws it again at every later use. Synchronous on purpose:
  // citePair and --cite-batch answer in line and leave by the throwing process.exit defined at the top.
  // onLeadRecord: --timed-proceed's view of each parsed non-sidechain record, handed over in corpus
  // order by the one reader below. null in every --cite form, which then does nothing extra.
  let onLeadRecord = null;
  let citeMemo = null;
  const CITE_CHUNK = 1 << 20;
  const citeLines = (f, onLine) => {
    const fd = fs.openSync(f, "r");
    try {
      const buf = Buffer.allocUnsafe(CITE_CHUNK);
      let parts = [];
      for (;;) {
        const n = fs.readSync(fd, buf, 0, CITE_CHUNK, null);
        if (n <= 0) break;
        let at = 0;
        for (;;) {
          const nl = buf.indexOf(10, at);
          if (nl < 0 || nl >= n) break;
          parts.push(buf.subarray(at, nl));
          onLine(parts.length === 1 ? parts[0].toString("utf8") : Buffer.concat(parts).toString("utf8"));
          parts = [];
          at = nl + 1;
        }
        if (at < n) parts.push(Buffer.from(buf.subarray(at, n)));
      }
      if (parts.length) onLine(Buffer.concat(parts).toString("utf8"));
    } finally { fs.closeSync(fd); }
  };
  // ONE MEMBER, READ IN FULL AT MOST ONCE: { count, ask, pend }, null for an unreadable one, or a
  // thrown { e } kept so that a later pair meets the same error instead of a partial member.
  const citeFiles = new Map();
  const citeFile = (f) => {
    if (!citeFiles.has(f)) {
      // Which tool_use ids are AskUserQuestion calls. Resolved by PAIRING, never by sniffing the
      // result text: any subagent can emit a string that looks like an answer block, and only the
      // tool_use it replies to says what actually asked the operator.
      const ask = [], pend = [];
      let count = 0, perr = null, kept = null;
      try {
        citeLines(f, (l) => {
          if (!l) return;
          let r;
          try { r = JSON.parse(l); } catch { return; }
          if (!r || r.isSidechain) return;
          try {
            count++;
            if (onLeadRecord) onLeadRecord(r);
            const c = r.message?.content;
            if (Array.isArray(c)) for (const b of c) if (b.type === "tool_use" && b.name === "AskUserQuestion") ask.push(b.id);
            // citableOperatorText's arms, with the AskUserQuestion arm left unresolved: its
            // answers per tool_result block, kept only when a block yields one.
            const g = genuineOperatorText(r);
            const args = commandArgsText(r);
            const rest = args || queuedOperatorText(r);
            const blocks = [];
            if (r.type === "user" && Array.isArray(c)) {
              for (const b of c) {
                if (b.type !== "tool_result") continue;
                // A block whose extraction throws keeps the error: it is re-thrown in citeResolve
                // only where citableOperatorText would have reached it (a block replying to an
                // AskUserQuestion tool_use), and nowhere else.
                let one;
                try { one = askUserQuestionAnswerList({ type: "user", message: { content: [b] } }, { has: () => true }); }
                catch (err) { blocks.push([b.tool_use_id, null, err]); continue; }
                if (one.length) blocks.push([b.tool_use_id, one]);
              }
            }
            if (g || rest || blocks.length) pend.push({ ts: r.timestamp, g, rest, blocks, cmd: args !== "" });
          } catch (e) { perr = { e }; throw e; }
        });
        kept = { count, ask, pend };
      } catch { /* an unreadable member is not a verdict; a record that threw is kept as its error */ }
      citeFiles.set(f, perr || kept);
    }
    const got = citeFiles.get(f);
    if (got && "e" in got) throw got.e;
    return got;
  };
  // THE TUPLES OF ONE SET OF MEMBERS, resolved against that set's askIds, in the set's order. `txt` is
  // citableOperatorText's answer for the record; `answers` is askUserQuestionAnswerList's.
  // `partial` says members were left out: a record with an answer block whose tool_use is not in the
  // set would then get a text the whole corpus does not give it, so it yields no tuple.
  const citeResolve = (set, partial) => {
    let count = 0;
    const askIds = new Set(), got = [];
    for (const f of set) {
      const m = citeFile(f);
      if (!m) continue;
      count += m.count;
      for (const id of m.ask) askIds.add(id);
      got.push(m.pend);
    }
    const cands = [];
    for (const pend of got) for (const p of pend) {
      if (partial && p.blocks.some(([id]) => !askIds.has(id))) continue;
      const answers = [];
      for (const [id, one, err] of p.blocks) {
        if (!askIds.has(id)) continue;
        if (err) throw err;
        for (const a of one) answers.push(a);
      }
      const txt = p.g || answers.join(" ").trim() || p.rest;
      if (txt) cands.push({ timestamp: p.ts, ms: Date.parse(p.ts), txt: norm(txt), answers, cmd: p.cmd && txt === p.rest });
    }
    return { count, askIds, cands };
  };
  const citeCorpus = () => citeMemo || (citeMemo = citeResolve(files, false));
  // THE MEMBERS THAT CAN HOLD A RECORD OF [lo, hi]: written at or after lo, and opening at or before hi
  // by the first `timestamp` among the complete records of the file's first CITE_HEAD bytes. The first
  // record and not the file's birth, which a resumed session's file has hours later. A failed stat, a
  // failed read and a head with no such timestamp all keep the member. The `try`s hold the stat and the
  // head read ONLY: an exit is a throw here, and one inside them would be swallowed.
  const CITE_HEAD = 1 << 18;
  const citeHeads = new Map();
  const citeHeadMs = (f) => {
    if (citeHeads.has(f)) return citeHeads.get(f);
    let ms = null;
    try {
      const fd = fs.openSync(f, "r");
      try {
        const buf = Buffer.allocUnsafe(CITE_HEAD);
        const n = fs.readSync(fd, buf, 0, CITE_HEAD, 0);
        const ls = buf.toString("utf8", 0, n).split("\n");
        if (n === CITE_HEAD) ls.pop();
        for (const l of ls) {
          let t = null;
          try { t = JSON.parse(l).timestamp; } catch { continue; }
          const v = typeof t === "string" ? Date.parse(t) : NaN;
          if (!Number.isNaN(v)) { ms = v; break; }
        }
      } finally { fs.closeSync(fd); }
    } catch { ms = null; }
    citeHeads.set(f, ms);
    return ms;
  };
  const citeWindow = (lo, hi) => files.filter((f) => {
    let mt = null;
    try { mt = fs.statSync(f).mtimeMs; } catch { mt = null; }
    if (mt !== null && mt < lo) return false;
    const first = citeHeadMs(f);
    return first === null || first <= hi;
  });
  // ONE PAIR'S ANSWER. `console` and `process` are PARAMETERS: the single form passes the real
  // ones, so every verdict below is printed and every exit taken exactly as before; --cite-batch
  // passes a sink that buffers this pair's stdout and stderr and an `exit` that ends only this
  // pair. The verdict literals stay on these lines, which is where I117 reads the set from.
  // SESSIONS WHOSE TRANSCRIPT IS GONE: the `- Session:` ids of the history entries `carries` accepts
  // that name no `<id>.jsonl` on disk beside the corpus. The NOMATCH-TRANSCRIPT-PRUNED note says why
  // it reads the disk and never `files`.
  const TDIR = dir || path.dirname(one);
  const prunedSessions = (log, carries) => {
    const pruned = new Set();
    for (const e of (log || "").split(/^## /m)) {
      const sid = (e.match(/^- Session: ([A-Za-z0-9-]+)$/m) || [])[1];
      if (!sid || !carries(e)) continue;
      if (!fs.existsSync(path.join(TDIR, sid + ".jsonl"))) pruned.add(sid);
    }
    return pruned;
  };
  const citePair = (CITE_TEXT, AUTH_AT, console, process) => {
  const needle = norm(CITE_TEXT);
  // NOMATCH-SHORT: A PROPERTY OF THE NEEDLE, SO IT IS DECIDED BEFORE ANY RECORD IS READ. It
  // pre-empts NOMATCH-NO-RECORDS and the pruned-transcript diagnosis, both of which are facts
  // about a corpus this needle could not have been verified against whatever it held. Exit 2
  // keeps every reader's contract -- 0 MATCH, 2 NOMATCH, anything else a tooling failure -- and
  // all of them deny on it; `NOMATCH` stays the prefix so a `case NOMATCH*` reader is unmoved.
  if (needle.length < CITE_MIN_NORM_CHARS) {
    console.error(`NOMATCH-SHORT: the cited quote is ${needle.length} character(s) after whitespace is collapsed and trimmed, under the floor of ${CITE_MIN_NORM_CHARS}; a needle that short is carried by too many operator turns to be evidence of any one`);
    console.log("NOMATCH-SHORT"); process.exit(2);
  }
  const sinceMs = SINCE ? Date.parse(SINCE) : -Infinity;
  // THE AUTHORIZATION WINDOW. The header carries the measurement that set the tolerance.
  // A value that will not parse is a REFUSAL and not an unbounded scan: every caller reads
  // rc 0 as MATCH and rc 2 as the verifier's own NOMATCH, treating anything else as a tooling
  // failure that covers nothing, so exit 1 is the only answer here that cannot be read as a
  // verdict. Silently dropping an unparseable bound would hand back a fully unbounded verify
  // wearing a bounded one's exit code -- the defect this flag exists to close, one level up.
  let authMs = null;
  const authTolMs = CITE_AUTH_TOLERANCE_S * 1000;
  if (AUTH_AT) {
    // A ZONE-LESS VALUE IS UTC HERE, NOT LOCAL. escalations.md prescribes UTC and all 26 of the
    // reference consumer's authorization rows carry `Z`, but Date.parse reads a zone-less
    // ISO string in the RUNNER's local time -- which would move the window by the machine's
    // offset and make the verdict a property of where the gate ran rather than of the citation.
    // Under --accept-captured a zone-less MINUTE value is UTC too; unflagged, the full-second
    // form alone is, as before, so the unflagged verdict is unchanged.
    const zl = ACC ? /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}(:\d{2}(\.\d+)?)?$/ : /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?$/;
    const v = zl.test(AUTH_AT) ? AUTH_AT + "Z" : AUTH_AT;
    authMs = Date.parse(v);
    if (Number.isNaN(authMs)) {
      // The status stays 1, so the token is what lets a caller tell this input refusal from a run that failed.
      console.log("NOMATCH-UNPARSEABLE-AT");
      console.error(`FAIL: --authorized-at "${AUTH_AT}" is not an ISO-8601 timestamp, so the citation window cannot be computed. Refusing rather than verifying unbounded.`);
      process.exit(1);
    }
    // NO GUARD ON THE TOLERANCE, and its absence is the point: it is a literal above, so
    // "not a non-negative number of seconds" is a state this program cannot reach. The guard
    // that used to sit here validated a value read from the environment, and a condition that
    // can no longer change an outcome is a loaded gun -- it would go on reading as though the
    // knob still existed and invite the next author to restore it.
  }
  // A DISPOSITION-SHAPED QUOTE VERIFIES ONLY AS ONE WHOLE AskUserQuestion ANSWER. A quote like
  // `Strike LR-S7-2` names an operator choice among options the LEAD wrote, so the substring test
  // below let it verify against the answer `Strike LR-S7-2 but keep the index`, against
  // `Strike LR-S7-20`, against the joined text of several answers, and against typed prose that
  // merely mentions the option. For such a needle a record verifies only when SOME SINGLE answer
  // of an AskUserQuestion result, normalised, equals it; typed prose and slash-command args never
  // do. A trailing ` (recommended)` -- the badge the harness appends to a recommended option -- is
  // stripped from the needle and from each answer first, so the badge is neither required nor
  // refused. Every other needle keeps the substring test on the citable text.
  const unbadge = (s) => s.replace(/ \(recommended\)$/, "");
  const dispNeedle = unbadge(needle);
  const DISPOSITION = /^(strike|reword|confirm) lr-s[0-9]+-[0-9]+$/.test(dispNeedle);
  // A tuple's `txt` is already normalised and its `answers` already resolved (citeResolve).
  const carriesQuote = (t) => DISPOSITION
    ? t.answers.some(a => unbadge(norm(a)) === dispNeedle)
    : t.txt.includes(needle);
  // ONE LOOP FOR BOTH PASSES: the first tuple in the window that carries the quote, and how many
  // carried it OUTSIDE the window. The two NOMATCHes are different
  // findings and a caller cannot act on them alike: nothing carried these words at all is the
  // S290 fabrication, while the operator said them a fortnight from the stated authorization is
  // a citation pointed at the wrong turn. Counted so the diagnostic can say which.
  const firstCarrier = (cands) => {
    let outside = 0;
    for (const t of cands) {
      const ts = t.ms;
      if (!(ts >= sinceMs)) continue;
      const carries = carriesQuote(t);
      if (authMs !== null && Math.abs(ts - authMs) > authTolMs) {
        if (carries) outside++;
        continue;
      }
      if (carries) return { hit: t, outside };
    }
    return { hit: null, outside };
  };
  // THE WINDOW SET, then the corpus. `scanned` is the set this answer was taken over, never what
  // earlier pairs of the process had read, so a batch frame is the single form's bytes.
  let hit = null, outsideWindow = 0, scanned = "", nrecs = 0;
  if (authMs !== null && !one) {
    const set = citeWindow(authMs - authTolMs, authMs + authTolMs);
    hit = firstCarrier(citeResolve(set, true).cands).hit;
    scanned = `${set.length} transcript(s) from ${CORPUS_ID}, of ${files.length}`;
  }
  if (!hit) {
    const all = citeCorpus();
    nrecs = all.count;
    ({ hit, outside: outsideWindow } = firstCarrier(all.cands));
    scanned = `${files.length} transcript(s) from ${CORPUS_ID}`;
  }
  if (hit) {
    console.error(`cite: scanned ${scanned}`);
    console.log(`MATCH ${hit.timestamp}`); process.exit(0);
  }
  // THE TWO NOMATCHES CARRY DIFFERENT STDOUT TOKENS AND THE SAME EXIT CODE, and the split is
  // load-bearing exactly once -- on the convergence gate's --cycle-state path.
  //
  //   the token            FILES WERE OPENED and yielded zero parseable non-sidechain
  //                        records. Nothing in the corpus could have verified anything,
  //                        whatever it said: a present-but-empty `.jsonl`, a corpus wholly
  //                        sidechain. Reading zero here is a fact about the CORPUS.
  //   the branch below     records WERE read and none of them carried the quote. That is the
  //                        S290 fabrication: the ground truth exists and REFUTES the citation.
  //                        An assistant-only corpus lands THERE, not here -- the records
  //                        parsed, the human simply did not speak, and denying is the posture.
  //
  // `files.length > 0` IS A SECURITY CONJUNCT, NOT A TIDINESS ONE, and without it this token
  // is a fail-open on a field the LEAD writes. `--since` is the convergence caller's
  // `invoked_at` from the resolution's own pass file, bounded only by monotonicity against the
  // pass before it, and the filter above drops whole FILES by mtime. A forged FUTURE
  // `invoked_at` therefore excludes every transcript, `files` is empty, and zero records is
  // then a fact about the BOUND rather than about the corpus -- over a corpus that holds the
  // genuine operator message and would have refuted nothing. Measured on the seeded
  // `stalled-resolved` series with p4's `invoked_at` rewritten to 2099: the shipped validator
  // denies (STALLED/3) and a token emitted without this conjunct acquits it (RESOLVED/0,
  // UNVERIFIABLE). An empty file LIST keeps the plain `NOMATCH` and keeps denying.
  //
  // EXIT 2 IS UNCHANGED ON BOTH, deliberately. Three of the four readers
  // (`validate-escalation-resolution.sh`, `validate-gate-adjudication.sh`,
  // `core/hooks/ai-dlc-gate-remediation-guard.sh`) key on the status alone and send this
  // stdout to /dev/null, so a new exit tier would change four programs' behaviour to give one
  // of them a distinction. The token is additive: a reader that does not look for it cannot
  // see it, and `NOMATCH` stays the prefix so a `case NOMATCH*` reader is unmoved.
  if (!nrecs) {
    console.error(`NOMATCH (0 records across ${files.length} transcript(s) from ${CORPUS_ID})`);
    console.log(files.length ? "NOMATCH-NO-RECORDS" : "NOMATCH"); process.exit(2);
  }
  const windowNote = authMs === null ? ""
    : outsideWindow
      ? `, though ${outsideWindow} operator turn(s) carried it outside the +/-${CITE_AUTH_TOLERANCE_S}s window around the cited authorization time ${AUTH_AT} -- the words were said, but not when this record says they were`
      : ` within +/-${CITE_AUTH_TOLERANCE_S}s of the cited authorization time ${AUTH_AT}`;
  console.error(`cite: scanned ${files.length} transcript(s) from ${CORPUS_ID}, no genuine operator message carried it${windowNote}`);
  // NOMATCH-TRANSCRIPT-PRUNED: THE WORDS WERE CAPTURED, AND THE TRANSCRIPT THAT WOULD PROVE THEM
  // IS GONE. Claude Code deletes a session's `.jsonl` after `cleanupPeriodDays` (30 when unset),
  // and a citation of an answer from that session then read NOMATCH -- the verdict a fabricated
  // authorization gets. Measured on the reference consumer: two closed-sprint records cite
  // answers from a session whose transcript no longer exists.
  //
  // Emitted only when BOTH hold, and each conjunct is what stops a different false token:
  //   (1) an entry of `_bmad-output/operator-answers-history.md` (ai-dlc-answer-capture.sh) has
  //       a fenced body that CONTAINS the needle, normalised as the needle is. A match anywhere
  //       in the log would give the token to a quote the LEAD authored as a question.
  //   (2) that entry's `- Session: <id>` names no `<id>.jsonl` ON DISK in the corpus directory.
  //       Disk, never `files`: `files` is the --since-filtered list, and a session merely older
  //       than the bound is present and REFUTES the quote -- that must stay plain NOMATCH. For
  //       --transcript the corpus directory is the named file's own directory.
  //
  // WITHOUT --accept-captured IT ACQUITS NOTHING. Exit 2 is unchanged, three readers key on the
  // status alone, and validate-adversarial-convergence.sh exact-compares `NOMATCH-NO-RECORDS`, so
  // this token falls through to its deny. The answers log is a file the lead can write, so the
  // token is a DIAGNOSIS for the operator, never evidence; `NOMATCH` stays the prefix.
  //
  // THE ONE EXCEPTION is `--accept-captured`, which only gate-validation.md Check 9's retro
  // acceptance passes, under operator ruling A4, which accepted the lead-writable-log risk named
  // above. Under it a pruned citation answers `MATCH <entry ts>`, exit 0, with the acceptance
  // named on stderr. The narrowing that keeps it from acquitting more than that one case: argv
  // only, never the environment; an --authorized-at with a time of day (minutes at least) is required; and ONE entry must
  // itself carry every guard -- a `## <ISO>Z -- AskUserQuestion` header and a `- Tool-use:
  // toolu_` line, a body whose normalised text EQUALS the needle (not contains it), a session
  // with no transcript on disk, a header ts inside +/-CITE_AUTH_TOLERANCE_S of --authorized-at
  // and not earlier than the entry before it, and a `- SHA256:` equal to the hash of its fenced
  // body. Any exact, in-window entry whose transcript IS on disk refuses outright: that
  // transcript was scanned above and lacked the quote, so the log is contradicted.
  const LOGROOT = process.env.AI_DLC_LOGROOT || "/nonexistent";
  if (LOGROOT === "/nonexistent") {
    console.error("cite: pruned-transcript check skipped -- no project root resolved, so _bmad-output/operator-answers-history.md could not be located (set AI_DLC_PROJECT_ROOT)");
  } else {
    let log = null;
    try { log = fs.readFileSync(path.join(LOGROOT, "_bmad-output", "operator-answers-history.md"), "utf8"); }
    catch { /* no capture hook installed, or no answer yet: nothing to diagnose */ }
    const tdir = TDIR;
    const pruned = prunedSessions(log, (e) => {
      const body = (e.match(/^```text\n([\s\S]*?)\n```$/m) || [])[1];
      return body !== undefined && norm(body).includes(needle);
    });
    if (pruned.size && ACC) {
      // --accept-captured: ONE entry must carry every guard itself; guards met by different
      // entries accept nothing. The header ts is the hook's own `date -u` second, and the hash
      // is the hook's `printf '%s' "$ANSWER" | shasum -a 256` over the bytes it then fenced.
      const crypto = require("crypto");
      const HDR = /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z) -- AskUserQuestion$/;
      let prevMs = -Infinity, accepted = null, contradicted = false;
      for (const e of (log || "").split(/^## /m).slice(1)) {
        const fenceAt = e.indexOf("\n```text\n");
        const meta = fenceAt < 0 ? e : e.slice(0, fenceAt);
        const hm = (e.split("\n", 1)[0] || "").match(HDR);
        const hMs = hm ? Date.parse(hm[1]) : NaN;
        const ordered = !Number.isNaN(hMs) && hMs >= prevMs;
        if (!Number.isNaN(hMs)) prevMs = hMs;
        const sid = (meta.match(/^- Session: ([A-Za-z0-9-]+)$/m) || [])[1];
        const sha = (meta.match(/^- SHA256: ([0-9a-f]{64})$/m) || [])[1];
        const tool = /^- Tool-use: toolu_[A-Za-z0-9_-]+$/m.test(meta);
        const body = (e.match(/^```text\n([\s\S]*?)\n```$/m) || [])[1];
        if (body === undefined || norm(body) !== needle || Number.isNaN(hMs)) continue;
        if (Math.abs(hMs - authMs) > authTolMs) continue;
        const onDisk = !!sid && fs.existsSync(path.join(tdir, sid + ".jsonl"));
        if (onDisk) { contradicted = true; continue; }
        if (accepted || !sid || !tool || !ordered || !sha) continue;
        if (crypto.createHash("sha256").update(body, "utf8").digest("hex") !== sha) continue;
        accepted = { ts: hm[1], sid };
      }
      if (accepted && !contradicted) {
        console.error(`cite: accepted under --accept-captured: captured in ${LOGROOT}/_bmad-output/operator-answers-history.md at ${accepted.ts} in session ${accepted.sid}, whose transcript is not on disk in ${tdir}`);
        console.log(`MATCH ${accepted.ts}`); process.exit(0);
      }
    }
    if (pruned.size) {
      console.error(`cite: ${LOGROOT}/_bmad-output/operator-answers-history.md captured it in session(s) ${[...pruned].join(", ")}, whose transcript is not on disk in ${tdir} -- pruned, so the words cannot be verified either way`);
      console.log("NOMATCH-TRANSCRIPT-PRUNED"); process.exit(2);
    }
  }
  console.log("NOMATCH"); process.exit(2);
  };
  // --timed-proceed: the header states the question, the conditions and the precedence. It is answered
  // here, inside the block whose console.log literals are the one verdict set (I117).
  const timedProceed = () => {
    const DP = TIMED;
    const list = (v) => (v || "").split("\n").filter(x => x !== "");
    const BINDS = list(process.env.AI_DLC_TP_BINDS), BADGED = list(process.env.AI_DLC_TP_BADGED);
    const ACTED_PATH = list(process.env.AI_DLC_TP_PATH).map(p => new RegExp(p.replace(/[.*+?^${}()|[\]\\\/-]/g, "\\$&") + "(?![A-Za-z0-9_-])"));
    const ACTED_AT = process.env.AI_DLC_TP_AT || "";
    const LOGROOT = process.env.AI_DLC_LOGROOT || "/nonexistent";
    const PEND = list(process.env.AI_DLC_TP_PEND);
    if (!PEND.length) for (const f of ["pending.md", "pending-archive.md"]) PEND.push(path.join(LOGROOT, "docs", "escalations", f));
    const MIN = 60000, now = Date.now();
    const iso = (ms) => new Date(ms).toISOString().replace(".000Z", "Z");
    const esc = (s) => s.replace(/[.*+?^${}()|[\]\\\/-]/g, "\\$&");
    const bounded = (text, lit) => new RegExp("(^|[^A-Za-z0-9_.-])" + esc(lit) + "(?![A-Za-z0-9_-]|\\.[A-Za-z0-9])", "m").test(text);
    // AN UNREADABLE LOWER BOUND DENIES. --since is a field the lead writes, and dropping it would
    // answer an unbounded question with a bounded one's exit code.
    const sinceMs = SINCE ? Date.parse(SINCE) : -Infinity;
    if (Number.isNaN(sinceMs)) {
      console.error(`timed: --since "${SINCE}" is not a timestamp, so no heading can be shown to follow it`);
      console.log("NOMATCH-NO-HEADING"); process.exit(2);
    }
    const HEAD = /^\s*DECISION PENDING \u2014 (DP-[0-9]+-[0-9]+) \u2014 proceeding on \(Recommended\) at ([0-9]{2}):([0-9]{2})Z unless you answer\s*$/;
    const ANYHEAD = /^\s*DECISION PENDING \u2014 DP-[0-9]+-[0-9]+ /;
    // THE LIST-SHAPE TEST OF THE STOP HOOK'S DECISION PENDING JOIN (ai-dlc-continue.sh, PQ_DP_PROG).
    const OPTION = /^\s*([-*\u2022]|[0-9]+[.)]|[A-Za-z][.)])\s+\S/;
    const heads = [];            // { T, hh, mm, text, badge } in corpus order
    let firstT = Infinity;       // the FIRST turn that put this id up, whatever its options
    let unbadged = false;        // a record that failed only the option-line test
    const acts = [];             // { id, T } of lead tool calls that may have written ACTED_PATH
    const failed = new Map();    // the time of the result, by tool_use ids whose result is an error: a denied or failed call wrote nothing
    // DID THIS BASH COMMAND ONLY READ? An allowlist, so a form it does not know counts as a write. Quoted text
    // is dropped first (a `;` or `>` in a pattern is no operator); a substitution in double quotes stays.
    // Then no `>` may remain beyond a dup or /dev/null, and every simple command must open with a reader.
    const READER = /^(?:(?:ls|cat|head|tail|wc|grep|egrep|fgrep|stat|cmp|diff|cut|tr|jq|basename|dirname|realpath|readlink|pwd|cd|echo|printf|test|\[|\[\[|true|false|shasum|sha256sum|md5|date)(?:\s|$)|git\s+(?:log|diff|show|status|ls-files|grep|blame)(?:\s|$)(?!.*--output)|(?:bash\s+)?(?:\S*\/)?validate-(?:adversarial-convergence|steering-budget)\.sh(?:\s|$)|[A-Za-z_][A-Za-z0-9_]*=\S*$)/;
    // Quotes are read left to right in ONE pass, so an apostrophe inside double quotes or a comment opens
    // nothing. Where that pass cannot be trusted (a substitution in double quotes beside an apostrophe or
    // holding double quotes of its own, a here-document), the command counts as a write.
    const onlyReads = (cmd) => {
      let blind = false;
      const c = cmd.replace(/\\\n/g, " ").replace(/\bsed[ \t]+-n[ \t]+(['"]?)[0-9,$]+p\1(?=[ \t\n;|&)]|$)/g, "head")
        .replace(/(^|[\s;&|(])#[^\n]*|\$'(?:[^'\\]|\\[^])*'|\\[^]|'[^']*'|"(?:[^"\\]|\\[^])*"/g, (m, pre) => {
          if (m[0] === "\\") return "_";
          if (pre !== undefined) return pre;
          if (m[0] !== '"' || !/\$\(|\x60/.test(m)) return "Q";
          if (cmd.includes("'") || m.split("(").length !== m.split(")").length || m.split("\x60").length % 2 === 0) blind = true;
          return m.slice(1, -1);
        })
        .replace(/[0-9]*>&[0-9-]/g, " ").replace(/(?:[0-9]*|&)>>?\s*\/dev\/null(?=[\s;|&)]|$)/g, " ");
      if (blind || c.includes(">") || /(^|[^<])<<([^<]|$)/.test(c)) return false;
      return c.split(/\|\||&&|\$\(|[|;&\n(){}\x60]/).map(x => x.trim().replace(/^(?:(?:if|then|else|elif|while|do|!)\s+)+/, ""))
        .every(x => x === "" || x === "fi" || x === "done" || READER.test(x));
    };
    // The literal must END where the text does or before a character no id carries: DP-1-1 is not DP-1-12.
    const namesActed = (t) => ACTED_PATH.some(p => p.test(String(t ?? "")));
    const wrote = (b) => {
      const i = b.input || {};
      if (b.name === "Bash") return namesActed(i.command) && !onlyReads(String(i.command));
      if (b.name === "NotebookEdit") return namesActed(i.notebook_path);
      return /^(Write|Edit|MultiEdit)$/.test(b.name) && namesActed(i.file_path);
    };
    onLeadRecord = (r) => {
      if (ACTED_PATH.length && r.type === "user" && Array.isArray(r.message?.content)) {
        for (const b of r.message.content) if (b && b.type === "tool_result" && b.is_error === true) failed.set(b.tool_use_id, Date.parse(r.timestamp));
      }
      if (r.type !== "assistant" || !r.entrypoint || r.entrypoint === "sdk-cli") return;
      const c = r.message?.content;
      if (!Array.isArray(c)) return;
      const T = Date.parse(r.timestamp);
      if (Number.isNaN(T)) return;
      if (ACTED_PATH.length) for (const b of c) {
        if (b && b.type === "tool_use" && wrote(b)) acts.push({ id: b.id, T });
      }
      if (r.message.stop_reason !== "end_turn" || !(T >= sinceMs)) return;
      for (const b of c) {
        if (!b || b.type !== "text" || typeof b.text !== "string" || !b.text.includes(DP)) continue;
        const L = b.text.split("\n");
        // A BLOCK MAY CARRY SEVERAL DECISIONS. Each is judged on its own SEGMENT: from the line after the
        // previous heading's last option line (or the block's start) through this heading and its options,
        // up to the next heading. Text between one decision's options and the next heading is the next's.
        let fence = false, at = -1, m = null;
        const hs = [];
        for (let i = 0; i < L.length; i++) {
          if (/^\s*(\x60{3}|~~~)/.test(L[i])) { fence = !fence; continue; }
          if (fence) continue;
          if (ANYHEAD.test(L[i])) hs.push(i);
          const x = L[i].match(HEAD);
          if (x && x[1] === DP) { at = i; m = x; }
        }
        if (at < 0) continue;
        firstT = Math.min(firstT, T);
        const lastOption = (from, to) => { let j = to; while (j > from && !OPTION.test(L[j])) j--; return j; };
        const k = hs.indexOf(at);
        const from = k > 0 ? lastOption(hs[k - 1], at - 1) + 1 : 0;
        const to = k < hs.length - 1 ? lastOption(at, hs[k + 1] - 1) + 1 : L.length;
        const rest = L.slice(at + 1, to).filter(x => /\S/.test(x));
        const badge = rest.filter(x => x.includes("(Recommended)"));
        if (!rest.length || !rest.every(x => OPTION.test(x)) || badge.length !== 1) { unbadged = true; continue; }
        heads.push({ T, hh: +m[2], mm: +m[3], text: L.slice(from, to).join("\n"), badge: badge[0] });
      }
    };
    const { count: nrecs, cands } = citeCorpus();
    console.error(`timed: scanned ${files.length} transcript(s) from ${CORPUS_ID}`);
    // `files.length` IS THE SAME SECURITY CONJUNCT --cite's NO-RECORDS test carries: an empty LIST is
    // a fact about the --since bound, so it denies as NO-HEADING and never as an unreadable corpus.
    if (files.length && !nrecs) { console.log("NOMATCH-NO-RECORDS"); process.exit(2); }
    if (!heads.length && !unbadged) {
      // THE PRUNED DIAGNOSIS, as --cite makes it: a history entry names this decision and its session's
      // transcript is gone. It acquits nothing.
      if (files.length) {
        const cites = (e) => bounded(e, DP);
        const gone = new Set();
        for (const f of ["operator-answers-history.md", "operator-requests-history.md"]) {
          let log = "";
          try { log = fs.readFileSync(path.join(LOGROOT, "_bmad-output", f), "utf8"); } catch { /* no history yet */ }
          for (const sid of prunedSessions(log, cites)) gone.add(sid);
        }
        if (gone.size) {
          console.error(`timed: ${DP} is named by session(s) ${[...gone].join(", ")}, whose transcript is not on disk in ${TDIR}`);
          console.log("NOMATCH-TRANSCRIPT-PRUNED"); process.exit(2);
        }
      }
      console.log("NOMATCH-NO-HEADING"); process.exit(2);
    }
    if (!heads.length) { console.log("NOMATCH-NO-RECOMMENDATION"); process.exit(2); }
    heads.sort((a, b) => a.T - b.T); acts.sort((a, b) => a.T - b.T);
    const facts = () => {
      if (!process.env.AI_DLC_TP_FACTS) return;
      for (let i = heads.length - 1; i >= 0; i--) {
        const a = acts.find(x => x.T > heads[i].T && !failed.has(x.id) && (i === heads.length - 1 || x.T <= heads[i + 1].T));
        console.log(`BLOCK ${iso(heads[i].T)} ${a ? iso(a.T) : "-"}`);
      }
      for (const a of acts) if (failed.has(a.id) && !Number.isNaN(failed.get(a.id))) console.log(`FAILED-CALL ${iso(a.T)} ${iso(failed.get(a.id))}`);
    };
    // The operator records that can answer THIS decision: one naming only other DP ids is about those.
    // ROUTING: a slash command whose whole argument is `resume` or `handoff` starts or ends a session and
    // answers nothing; one carrying any other word counts. A queued one is stored as the raw typed text.
    const idsOf = (t) => t.txt.match(/(?<![a-z0-9_.-])dp-[0-9]+-[0-9]+(?![0-9])/g);
    const spoke = cands.filter(t => {
      if (t.cmd ? /^(resume|handoff)$/.test(t.txt) : /^\/ai-dlc( (resume|handoff))?$/.test(t.txt)) return false;
      const ids = idsOf(t);
      return !ids || ids.includes(DP.toLowerCase());
    }).filter(t => !Number.isNaN(t.ms)).sort((a, b) => a.ms - b.ms);
    // THE PENDING ENTRY, reduced to its proceed minute: undefined unless exactly one entry names the id
    // in its Veto window line and carries all three other lines.
    const entries = [];
    for (const f of PEND) {
      let t = "";
      try { t = fs.readFileSync(f, "utf8"); } catch { continue; }
      for (const e of t.split(/^## /m)) {
        const L = e.split("\n").map(x => x.replace(/\s+$/, ""));
        if (!L.some(x => x.startsWith("**Veto window:**") && bounded(x, DP))) continue;
        const p = L.find(x => x.startsWith("**Proceeds at:** "));
        // A REVERSED DECISION RELEASES NOTHING, for good: the operator answered it.
        entries.push(L.includes("**Status:** DECIDED_AUTONOMOUSLY") && !L.some(x => x.startsWith("**Reversed:**"))
          && L.some(x => x.startsWith("**Decision/Question:** source: recommendation")) && p
          ? Date.parse(/T[0-9:.]+$/.test(p) ? p.slice(17) + "Z" : p.slice(17)) : NaN);
      }
    }
    const entryMin = entries.length === 1 && !Number.isNaN(entries[0]) ? Math.floor(entries[0] / MIN) : null;
    // EACH HEADING IS JUDGED ALONE, in the precedence order; the earliest that passes wins. With none,
    // the failure printed is the first in that order over all of them.
    const FAILS = ["unbound", "early", "acted", "spoke", "entry"];
    let worst = null;
    const fail = (kind, val) => { if (!worst || FAILS.indexOf(kind) < FAILS.indexOf(worst.kind)) worst = { kind, val }; };
    for (const h of heads) {
      const miss = BINDS.find(x => !bounded(h.text, x)) ?? BADGED.find(x => !bounded(h.badge, x));
      if (miss !== undefined) { fail("unbound", miss); continue; }
      const d = new Date(h.T);
      let S = h.hh < 24 && h.mm < 60 ? Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate(), h.hh, h.mm) : NaN;
      if (S < h.T) S += 24 * 60 * MIN;
      if (!(S >= h.T + 29 * MIN && S <= h.T + 60 * MIN) || now < S) { fail("early", iso(h.T)); continue; }
      const first = acts.find(a => a.T > h.T && !failed.has(a.id))?.T;
      const given = ACTED_AT ? Date.parse(ACTED_AT) : Infinity;
      // An --acted-at that will not parse shows no wait, so it denies like one before the stated time.
      if (Number.isNaN(given)) { fail("acted", ACTED_AT); continue; }
      const ACT = first === undefined && given === Infinity ? now : Math.min(first ?? Infinity, given);
      if (ACT < S) { fail("acted", iso(ACT)); continue; }
      // The quiet window ends at the OBSERVED act; --acted-at ends it only when none was seen. It
      // starts at the id's first heading: putting the block up again erases no reply, whatever the reply names.
      const END = first ?? (given === Infinity ? now : given);
      const op = spoke.find(t => t.ms <= END && t.ms > firstT);
      if (op) { fail("spoke", op.timestamp); continue; }
      if (entryMin === null || entryMin !== S / MIN) { fail("entry", ""); continue; }
      const after = spoke.find(t => t.ms > END);
      const late = after ? "\nLATE-OPERATOR-RECORD " + after.timestamp : "";
      console.log(`MATCH ${iso(h.T)} ${iso(S)} ${iso(ACT)}` + late); facts(); process.exit(0);
    }
    if (worst.kind === "unbound") console.log(`NOMATCH-UNBOUND ${worst.val}`);
    else if (worst.kind === "early") console.log(`NOMATCH-EARLY ${worst.val}`);
    else if (worst.kind === "acted") console.log(`NOMATCH-ACTED-EARLY ${worst.val}`);
    else if (worst.kind === "spoke") console.log(`NOMATCH-OPERATOR-SPOKE ${worst.val}`);
    else console.log("NOMATCH-ENTRY");
    facts();
    process.exit(2);
  };
  if (TIMED) {
    timedProceed();
  } else if (!CITE_BATCH) {
    citePair(CITE_TEXT, AUTH_AT, console, process);
  } else {
    // --cite-batch: N pairs, no member read in full twice. Each row is `<index><TAB><authorized-at><TAB><quote>`,
    // the timestamp BEFORE the quote because a quote may itself hold a tab; an empty timestamp is
    // "no bound", exactly as an empty --authorized-at is, and a row with no timestamp COLUMN is
    // refused with the whole batch (exit 1, nothing answered), as is a repeated or non-decimal
    // index. Every pair runs citePair with its own needle and bound, so one pair's refusal or
    // verdict never touches another's and no pair stops the others.
    //
    // THE FRAMING, on stdout, one frame per row in row order and then the line `END`:
    //   `<index><TAB><rc><TAB><o><TAB><e>` then <o> lines of that pair's stdout and <e> lines of
    //   its stderr, byte for byte what the single form prints for that quote alone (each console
    //   write ends in a newline, so a count of newlines is a count of lines).
    // rc is 0 MATCH, 2 NOMATCH, 1 a refusal or a crash of that pair. It is the single form's exit except for a crash,
    // where the single form exits 4.
    const util = require("util");
    const pairs = [];
    const seen = new Set();
    const rows = CITE_ROWS.split("\n");
    if (rows.length && rows[rows.length - 1] === "") rows.pop();
    for (const row of rows) {
      const t1 = row.indexOf("\t");
      const t2 = t1 < 0 ? -1 : row.indexOf("\t", t1 + 1);
      const idx = t1 < 0 ? "" : row.slice(0, t1);
      if (t2 < 0 || !/^[0-9]+$/.test(idx) || seen.has(idx)) {
        console.error(`FAIL: --cite-batch row ${rows.indexOf(row) + 1} is not <index><TAB><authorized-at><TAB><quote> under a fresh decimal index; refusing the whole batch rather than answering a pair it cannot name`);
        process.exit(1);
      }
      seen.add(idx);
      pairs.push([idx, row.slice(t1 + 1, t2), row.slice(t2 + 1)]);
    }
    const PAIR_EXIT = Symbol("pair-exit");
    const lines = (s) => s.split("\n").length - 1;
    let frames = "";
    for (const [idx, at, quote] of pairs) {
      let out = "", err = "", rc = 1;
      const sink = {
        log: (...a) => { out += util.format(...a) + "\n"; },
        error: (...a) => { err += util.format(...a) + "\n"; },
      };
      const pairProcess = { env: process.env, exit: (c) => { throw { [PAIR_EXIT]: c }; } };
      try {
        citePair(quote, at, sink, pairProcess);
      } catch (e) {
        if (e && Object.prototype.hasOwnProperty.call(e, PAIR_EXIT)) rc = e[PAIR_EXIT];
        else err += `${(e && e.stack) || e}\n`;
      }
      frames += `${idx}\t${rc}\t${lines(out)}\t${lines(err)}\n` + out + err;
    }
    frames += "END\n";
    // fd 1 directly, retried on EAGAIN, so a frame larger than the pipe buffer is never cut
    // short by the exit below.
    const buf = Buffer.from(frames, "utf8");
    for (let o = 0; o < buf.length;) {
      try { o += fs.writeSync(1, buf, o, buf.length - o); }
      catch (e) { if (e.code !== "EAGAIN") throw e; }
    }
    process.exit(0);
  }
}

const starv = [], steam = [], unbounded = [], wrongjoin = [];
// Check A's hook safety-net discount: the hold is the hook's own stderr line, and the totals
// are printed on the `exempt from check A` line.
const HOOK_NET = /did not land within the [0-9]+s safety net/;
let netCalls = 0, netHeldMs = 0;

// A TaskOutput handed an agent_id. The harness says so in the error, verbatim.
const NO_TASK = /No task found with ID:\s*([^<\n"]+)/;

for (const f of files) {
  let recs;
  try {
    recs = [];
    let upd = null;
    for (const l of fs.readFileSync(f, "utf8").split("\n").filter(Boolean)) {
      let r = null;
      try { r = JSON.parse(l); } catch { r = null; }
      if (r && typeof r === "object" && !r.isSidechain) { updBefore.set(r, upd); recs.push(r); }
      const v = lineUpdaterVerdict(l);
      if (v !== null) upd = v;
    }
  } catch { continue; }

  // ---- Check A: foreground calls that exceed the budget -------------------
  // A SERVER-SIDE TOOL IS A FOREGROUND CALL TOO, AND IT IS WRITTEN IN A DIFFERENT SHAPE. The
  // harness records a server tool (`advisor`, `tool_search_tool_regex`) as a `server_tool_use`
  // block and its answer as a `<kind>_tool_result` block, BOTH inside ASSISTANT records sharing
  // one message.id -- never as a tool_use / user-record tool_result pair. A reader keyed on
  // `tool_use` alone never saw one, so a server call of any length charged nothing. Measured on
  // the reference consumer: 272 `advisor_tool_result` and 180 `tool_search_tool_result` blocks,
  // each in the same message.id as its use. isUse/isRes are the one place the shape is named.
  // A server tool cannot be backgrounded, so it carries no run_in_background input.
  const isUse = (b) => /^(server_)?tool_use$/.test(b.type || "");
  const isRes = (b) => /^([a-z_]+_)?tool_result$/.test(b.type || "");
  const use = {}, res = {}, denied = new Set(), hookDenied = new Set(), errored = new Set();
  // ONE RECORD PER ID: the first carrying a finite timestamp. The harness can write a block twice
  // under one id (an `api-request-blob` copy with no timestamp, and sometimes no `input`); a later
  // copy that overwrote the first set `t` to NaN, and a NaN start is never charged.
  for (const r of recs) {
    const c = r.message?.content;
    if (!Array.isArray(c)) continue;
    const ts = Date.parse(r.timestamp);
    for (const b of c) {
      if (isUse(b) && (!use[b.id] || (!Number.isFinite(use[b.id].t) && Number.isFinite(ts))))
        use[b.id] = { n: b.name, t: ts, bg: b.input?.run_in_background === true,
                      mid: r.message?.id || "", cmd: b.input?.command };
      if (isRes(b)) {
        if (!Number.isFinite(res[b.tool_use_id])) res[b.tool_use_id] = ts;
        if (isDenied(b)) denied.add(b.tool_use_id);   // the hook stopped this one
        if (isHookDenied(b)) hookDenied.add(b.tool_use_id);   // some hook stopped this one
        if (b.is_error === true) errored.add(b.tool_use_id);   // refused, or it exited non-zero
        // ---- Check D: TaskOutput handed an agent_id ------------------------
        if (use[b.tool_use_id]?.n === "TaskOutput") {
          const raw = typeof b.content === "string" ? b.content : JSON.stringify(b.content || "");
          const m = NO_TASK.exec(raw);
          if (m) wrongjoin.push({ f: path.basename(f), id: m[1].trim().slice(0, 48) });
        }
      }
    }
  }
  // A SIBLING OF AN AskUserQuestion IS CHARGED ONLY FOR WHAT IT BLOCKS AFTER THE ANSWER. Calls
  // issued in one assistant turn return together, so a Bash sent beside an AskUserQuestion
  // gets its result only once the human answers, and its raw duration is think-time. The
  // harness writes ONE record per content block, so the siblings sit in SEPARATE records and
  // the join key is `message.id`, which every block of one turn carries -- never the record,
  // and never timestamp proximity, which acquits an unrelated call in another turn that merely
  // ends near the answer. The charge is res[sib] - max(use[sib].t, latest answer in that
  // message): a sibling that keeps blocking past the answer is still starvation. A record with
  // no message.id joins nothing and is charged in full, as before.
  const answeredAt = {};
  for (const [id, u] of Object.entries(use)) {
    if (u.n !== "AskUserQuestion" || !u.mid || !res[id]) continue;
    if (!(answeredAt[u.mid] >= res[id])) answeredAt[u.mid] = res[id];
  }
  // A CALL A PreToolUse HOOK HELD ON ITS OWN SAFETY NET IS CHARGED ONLY AFTER THE HOLD. The
  // hook's `hook_success` attachment names the held call's toolUseID and its durationMs; the
  // join to the message is that call's message.id, so every foreground call of the message is
  // charged from start + the LONGEST hold recorded in it (both gates can hold one message; the
  // holds overlap, so never their sum). Beside an AskUserQuestion the start is the later of
  // that and the answer. No matching hook record, or a held call with no message.id, joins
  // nothing and is charged as before.
  const heldMs = {};
  for (const r of recs) {
    const a = r.type === "attachment" ? r.attachment : null;
    if (!a || a.type !== "hook_success" || a.hookEvent !== "PreToolUse") continue;
    if (typeof a.stderr !== "string" || !HOOK_NET.test(a.stderr)) continue;
    if (typeof a.durationMs !== "number" || !(a.durationMs > 0)) continue;
    const mid = use[a.toolUseID]?.mid;
    if (!mid) continue;
    if (!(heldMs[mid] >= a.durationMs)) heldMs[mid] = a.durationMs;
  }
  const heldUsed = new Set();
  for (const [id, u] of Object.entries(use)) {
    if (u.bg || EXEMPT.has(u.n) || (u.n === "Bash" && EXEMPT_PUSH(u.cmd)) || !res[id]) continue;
    const ans = u.mid ? answeredAt[u.mid] : undefined;
    const held = u.mid ? heldMs[u.mid] : undefined;
    const t0 = held === undefined ? u.t : u.t + held;
    if (held !== undefined) { netCalls++; heldUsed.add(u.mid); }
    const s = (res[id] - (ans === undefined ? t0 : Math.max(t0, ans))) / 1000;
    if (s > TH) starv.push({ f: path.basename(f), n: u.n, s });
  }
  for (const mid of heldUsed) netHeldMs += heldMs[mid];

  // ---- Check B: operator message steamrolled by a pipeline-advancing call --
  for (let i = 0; i < recs.length; i++) {
    const r = recs[i];
    // The genuine-operator predicate -- shared with --cite so the two cannot drift.
    // Excludes tool_results, harness/system injections, teammate traffic, and the
    // auto-compact resume prompt (see genuineOperatorText and the header notes).
    const txt = genuineOperatorText(r);
    if (!txt) continue;

    // Walk forward: does the lead ADVANCE the pipeline before it clears the
    // pause flag? The flag -- not the presence of narration -- is the contract.
    for (let j = i + 1; j < recs.length; j++) {
      const rr = recs[j];
      if (rr.type === "user") {
        const cc = rr.message?.content;
        if (!(Array.isArray(cc) && cc.some(b => b.type === "tool_result"))) break; // next human msg
        continue;
      }
      if (rr.type !== "assistant") continue;
      const cc = rr.message?.content;
      if (!Array.isArray(cc)) continue;
      const uses = cc.filter(b => b.type === "tool_use");
      // The sanctioned resume: a clear of the pause flag, by handoff-run.sh clear-pause or by an rm, in a
      // call no hook DENIED. A denied call ran none of its parts, so it cleared nothing.
      // The script form counts only when the call is that command (CLEAR_SCRIPT) and its result is not an
      // error: the script exits 0 only when the flag is absent.
      const cleared = uses.some(b => b.name === "Bash" && !hookDenied.has(b.id) &&
        (/rm\b[^\n]*pipeline-paused\.flag/.test(b.input?.command || "") ||
         (CLEAR_SCRIPT.test(b.input?.command || "") && b.id in res && !errored.has(b.id))));
      // A DENIED advancing call is not a steamroll -- the lead tried and the hook
      // stopped it. Counting the attempt inverts the check's meaning: it reports
      // "executed straight through it" about a call that never executed.
      // AND A CALL THE HOOK ALLOWS BECAUSE THIS IS AN UPDATER SESSION is not one either, nor a
      // lead Explore dispatch the hook allows while paused. That acquittal sits HERE, never in
      // isAdvancing: Check C uses isAdvancing to reset a wait run, which is a different question.
      const adv = uses.filter(isAdvancing)
        .find(b => !denied.has(b.id) && !inUpdaterSession(b, updBefore.get(rr)) &&
                   !isPausedExploreAllowed(b));
      if (adv && !cleared) {
        steam.push({ f: path.basename(f), tool: adv.name, msg: txt.slice(0, 60).replace(/\n/g, " ") });
        break;
      }
      if (cleared) break; // flag released before advancing -- correct
    }
  }

  // ---- Check C: an unbounded run of wait beats ------------------------------
  // Rule 29 bounds the sequence, not only the call. A re-dispatch (any advancing
  // call) is the sanctioned exit from a wait, so it resets the run.
  let run = 0, firstCmd = "";
  for (const r of recs) {
    if (r.type !== "assistant") continue;
    const c = r.message?.content;
    if (!Array.isArray(c)) continue;
    for (const b of c) {
      if (b.type !== "tool_use") continue;
      if (isWaitBeat(b)) {
        if (run === 0) firstCmd = (b.input.command || "").replace(/\s+/g, " ").slice(0, 64);
        run++;
        if (run === MAX_BEATS + 1)
          unbounded.push({ f: path.basename(f), beats: run, cmd: firstCmd });
        else if (run > MAX_BEATS + 1)
          unbounded[unbounded.length - 1].beats = run;   // same run, still growing
      } else if (isAdvancing(b)) {
        run = 0;  // re-dispatched (or moved on) -- the wait ended legitimately
      }
    }
  }
}

// --count: emit ONLY the total violation count, as a bare integer, and exit 0.
// gate-validation.md Check 25 compares this number against the one the previous
// gate recorded. It needs an INTEGER, and the alternative -- having a markdown
// step file grep a count out of an English sentence on stderr -- is the
// hand-rolled pipe that verdict.sh exists to kill (`cmd | grep` takes grep's exit
// status, so a validator that prints FAIL and exits 1 reads as a pass). The gate
// asks a different question from the validator's own PASS/FAIL ("how many?" vs
// "any?"), so it needs its own answer, not a parse of someone else's.
if (COUNT) {
  console.log(starv.length + steam.length + unbounded.length + wrongjoin.length);
  process.exit(0);
}

const log = (...a) => { if (!QUIET) console.log(...a); };
log(`steering budget     : ${BUDGET}s (foreground calls may not block longer)`);
log(`transcripts scanned : ${files.length}${SINCE && !one ? ` (${skippedBySince} excluded: mtime before ${SINCE})` : ""}`);
// A COUNT IS NOT PROVENANCE, AND THE EMPTY CASE IS THE ONE THAT MATTERS. The corpus is
// named on its OWN line rather than only through the members read, because a run that found
// nothing — or a `--since` window that excluded everything, which is the invocation shape
// `steps/retro.md` itself prescribes — would otherwise name no source at all, and a
// wrong-corpus run that comes back empty is precisely the case a reader cannot tell from a
// right one. Caught by this validator's own fixture, red against a first fix that printed
// only the members it read.
// `--transcript` and `--dir` are both free caller-supplied paths
// bound to nothing, so two runs over two DIFFERENT corpora holding identical content produced
// byte-identical output and a wrong-session run was indistinguishable from a correct one. The
// count answers "how many", which is not the question a reader of this gate has. Resolved, so
// a relative path and the absolute path it names cannot read as two different corpora; one
// per line under a hanging indent, because `--dir` over an unbounded project directory is
// hundreds of files and a joined line would be unreadable. The line ABOVE is read by label
// (`steps/retro.md`), so this goes after it and changes none of its bytes.
log(`corpus              : ${CORPUS_ID}`);
log(`transcripts read    : ${files.length ? files.map(f => path.resolve(f)).join("\n                      ") : "(none)"}`);
log(`exempt from check A : AskUserQuestion (human think-time, not starvation); a call sharing its message.id is charged only after the answer; advisor (Rule 29's named exception, every call); Yield (the harness's idle wait, ends on any arrival); the bare git push (the pipeline's mandated foreground push); a call whose message a PreToolUse hook held on its own safety net is charged only after the longest hold (${netCalls} call(s) discounted, ${(netHeldMs / 1000).toFixed(1)}s held)`);
log("");

let bad = false;

if (starv.length) {
  bad = true;
  const byTool = {};
  for (const v of starv) (byTool[v.n] ??= []).push(v.s);
  console.error(`FAIL (A -- STARVATION): ${starv.length} foreground tool call(s) blocked longer than the ${BUDGET}s steering budget.`);
  console.error(`      While each was in flight there was no tool boundary, so a queued operator`);
  console.error(`      message could not be delivered. The operator was unheard for that long.`);
  for (const [n, arr] of Object.entries(byTool).sort((a, b) => b[1].length - a[1].length)) {
    arr.sort((a, b) => b - a);
    console.error(`        ${n}: ${arr.length} call(s), worst ${(arr[0] / 60).toFixed(1)} min`);
  }
  // The remedy depends on the SHAPE of the thing being waited on. Telling a
  // filesystem poll to "use TaskOutput(task_id)" is useless advice -- neither a
  // Skill spawn nor an Agent spawn has a task_id, which is precisely why the
  // lead wrote the poll. Only TaskCreate produces one.
  console.error(`      Fix (Agent spawn -- teammates: dev, qa, code-reviewer, adversary, analyst):`);
  console.error(`      Agent returns an agent_id, NOT a task_id, and TaskOutput cannot join it.`);
  console.error(`      Dispatch run_in_background:true, then join on the DELIVERABLE with Rule 29's`);
  console.error(`      bounded file-wait beat. Every teammate delivers by file (Rule 20), so the`);
  console.error(`      file is the handle.`);
  console.error(`      Fix (TaskCreate -- the only shape that yields a task_id):`);
  console.error(`      TaskOutput(task_id, block:true, timeout:${BUDGET * 1000}).`);
  if (byTool.Bash) {
    console.error(`      Fix (Bash waiting on any file-delivered deliverable -- no task_id exists):`);
    console.error(`      Rule 29's bounded file-wait beat. Each beat is ONE Bash call that returns`);
    console.error(`      within ${BUDGET}s and may poll inside itself; bound the SEQUENCE at`);
    console.error(`      max_wait_beats, then re-dispatch. Never one open-ended poll.`);
  }
} else {
  log(`PASS  (A) no foreground call exceeded the budget.`);
}

if (steam.length) {
  bad = true;
  console.error(`FAIL (B -- STEAMROLL): ${steam.length} operator message(s) were followed by a`);
  console.error(`      pipeline-advancing call issued BEFORE the pause flag was cleared. The lead`);
  console.error(`      received the steer and executed straight through it.`);
  for (const v of steam.slice(0, 8)) console.error(`        [${v.tool}] "${v.msg}"`);
  if (steam.length > 8) console.error(`        ... and ${steam.length - 8} more`);
  console.error(`      Fix: answer the operator, then release the pause flag before advancing:`);
  console.error(`      run bash scripts/ai-dlc/handoff-run.sh clear-pause as its own Bash call,`);
  console.error(`      with nothing chained before or after it; it must exit 0 before anything`);
  console.error(`      advances. A denied call runs none of its parts, and a clear in a denied call`);
  console.error(`      is not counted as a clear.`);
  console.error(`      These are calls that SUCCEEDED. Attempts the ai-dlc-acknowledge.sh hook`);
  console.error(`      denied are excluded -- a blocked attempt is the hook working, not a`);
  console.error(`      steamroll. So if these are recent, the hook did NOT stop them: check it`);
  console.error(`      is registered on PreToolUse with a matcher covering`);
  console.error(`      Agent|Task|Skill|TaskCreate|Write|Edit|MultiEdit|NotebookEdit.`);
} else {
  log(`PASS  (B) every operator message was acknowledged before the pipeline advanced.`);
}

if (unbounded.length) {
  bad = true;
  console.error(`FAIL (C -- UNBOUNDED WAIT): ${unbounded.length} wait sequence(s) ran past the`);
  console.error(`      ${MAX_BEATS}-beat ceiling with no re-dispatch. Each beat may be under the budget`);
  console.error(`      (so check A is silent), but the lead is polling forever and advancing nothing.`);
  for (const v of unbounded.sort((a, b) => b.beats - a.beats).slice(0, 8))
    console.error(`        ${v.beats} beats  ${v.f}  "${v.cmd}"`);
  if (unbounded.length > 8) console.error(`        ... and ${unbounded.length - 8} more`);
  console.error(`      Fix: an exhausted wait means the deliverable is ABSENT, which Rule 20 already`);
  console.error(`      calls non-delivery -- re-dispatch, then HARD_BLOCK. Rule 29 bounded file-wait beat.`);
} else {
  log(`PASS  (C) no wait sequence exceeded ${MAX_BEATS} beats without a re-dispatch.`);
}

if (wrongjoin.length) {
  bad = true;
  console.error(`FAIL (D -- WRONG JOIN API): ${wrongjoin.length} TaskOutput call(s) failed with`);
  console.error(`      "No task found with ID". TaskOutput joins a task_id, which only TaskCreate`);
  console.error(`      produces. An Agent returns an agent_id (<name>@session-<id>) and TaskOutput`);
  console.error(`      will NOT take it -- the call fails and the lead learns nothing.`);
  for (const v of wrongjoin.slice(0, 8)) console.error(`        ${v.f}  ${v.id}`);
  if (wrongjoin.length > 8) console.error(`        ... and ${wrongjoin.length - 8} more`);
  console.error(`      Fix: join a TEAMMATE on its DELIVERABLE -- every ai-dlc teammate delivers by`);
  console.error(`      file (Rule 20), so use Rule 29's bounded file-wait beat. TaskOutput is correct`);
  console.error(`      only for a task you created with TaskCreate and hold a real task_id for.`);
} else {
  log(`PASS  (D) no TaskOutput call was handed an agent_id.`);
}

process.exit(bad ? 1 : 0);
NODE
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
sb_main "$@"
