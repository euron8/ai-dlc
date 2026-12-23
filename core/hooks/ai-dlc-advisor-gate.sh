#!/usr/bin/env bash
# ai-dlc-advisor-gate.sh -- PreToolUse: DENY a gated action when the acting agent holds the
# `advisor` tool and its own transcript records no advisor ATTEMPT after its last gated action.
# SKILL.md Rule 32 names the touchpoints; this is the part of Rule 32 a hook can SEE.
#
# DESIGN (BL-459, operator ruling, option A):
#   - Any advisor ATTEMPT (`server_tool_use` named `advisor`) after the last gated action clears
#     the deny, including one that errors. So the deny is always clearable by calling the tool,
#     and its reason says exactly that: call the advisor in a message of its own, read its
#     answer, then retry the same command. The gate does not require a RESULT between the
#     attempt and the action (batch-200 ruling: any attempt clears); the wording names the shape
#     that never races (THE RACE, below).
#   - A call to `mcp__advisor__consult` IS NOT AN ATTEMPT FOR A GRANTED AGENT. The scan recognises
#     the built-in `server_tool_use` named `advisor` and nothing else, on purpose: the operator's
#     instructions prefer the built-in advisor wherever it is held, and the operator-home gate that
#     this one descends from counts the MCP consult ONLY when the transcript carries no grant.
#     Crediting it here would reverse that ruling for exactly
#     the agents it binds. So a granted agent that calls the MCP tool and retries is denied again,
#     and the deny text says why: it names the built-in tool as the one to call and says the MCP
#     consult does not clear.
#   - AN AGENT WITH NO GRANT (none, or withdrawn) IS GATED ON THE MCP CONSULT (BL-1135, operator
#     ruling), as the operator-home ancestor's no-grant arm is: a `tool_use` named
#     `mcp__advisor__consult` after the last gated action (or inside THE WINDOW) is its attempt, and
#     its deny names that tool. It is gated only when the transcript shows it HOLDS the consult: the
#     latest `deferred_tools_delta` attachment naming `mcp__advisor__consult` lists it in
#     `addedNames` (not `removedNames`), or, with no such attachment, a consult call is on disk.
#     An agent holding neither advisor is SILENT, so no deny is ever unclearable. Measured on graph:
#     a 2026-11-15 lead session (no grant, `deepseek41`) lists the consult in three such attachments and
#     made 0 consults across its pushes and a merge; two no-grant sessions from before the advisor
#     MCP server was configured list none. KNOWN GAP: a harness that loads MCP tools without a
#     `deferred_tools_delta` line reads as holding nothing and is silent, as before.
#   - When a GRANTED agent's most recent `advisor_tool_result` carries `error_code: "unavailable"`
#     the harness withdraws the tool, no call can clear a deny, and the gate only WARNS. A later
#     result that is not `unavailable` re-arms the deny. A no-grant agent never reads this.
#   - NO CONFIG KNOB AND NO DEFAULT on whether the gate applies (THE RE-READ's
#     `ADVISOR_GATE_REREADS` and `ADVISOR_GATE_NET` bound the wait for the incoming call's line and
#     never acquit a call whose line is on disk; THE WINDOW's `ADVISOR_GATE_WINDOW` sizes
#     the recency window and never turns the gate off). That is decided PER AGENT from that
#     agent's own transcript: the harness writes an `attachment` line of type `advisor_tool`
#     (`available`, `toolChange`, `model`) when it grants the tool. No such line -> the no-grant
#     arm above. The LATEST such line wins; `available: false` or `toolChange: "remove"` is a
#     withdrawn grant -> the no-grant arm. A lead on a local model and teammates on Anthropic models
#     is normal.
#     WITHDRAWAL, MEASURED (`claude -p` 2.1.291, PreToolUse logging hook): a session on
#     claude-opus-5-5 wrote `{"type":"advisor_tool","available":true,"model":"claude-fable-5-1",
#     "toolChange":"add"}`; `--resume` with `--model qwen38flash-mlx` (a fresh session on it carries
#     no grant line) wrote `{"type":"advisor_tool","available":false,"model":"claude-fable-5-1",
#     "toolChange":"remove","byBase":true}` at line 47, BEFORE its Bash call's PreToolUse fired at 47
#     lines; resuming on claude-opus-5-5 again wrote a new grant with `"abbreviated":true` at line 68.
#     A switch between Anthropic models that both carry the tool (opus-5, sonnet-5, haiku-4-5 each
#     granted fresh) writes no line at all, which is correct: nothing was withdrawn. An in-session
#     `/model` switch to a local model also writes no line, so an assistant line on a non-Anthropic
#     model voids the grant until the next grant line (`adv_model`, BL-1329).
#   - The judged file is one the agent could write, so a write onto a transcript is denied
#     (below) BEFORE and INDEPENDENT of the grant test -- deleting the grant line is the attack.
#   - THE TESTS ABOVE ARE ONE SOURCE, `ai-dlc-advisor-detect.sh` (BL-1136): the grant, the roster,
#     an attempt, a result, a consult and the held test, which `ai-dlc-recover-gate.sh` loads too.
#     A block is credited only on the line type that wrote it: `tool_use`, `server_tool_use` and
#     `advisor_tool_result` on `assistant` lines, `tool_result` on `user` lines. An
#     `api-request-blob` line re-carries earlier blocks and credits nothing (BL-1137).
#
# GATED ACTIONS, DERIVED BY GREP over core/skills/ai-dlc/SKILL.md, steps/*.md and team-roles/*.md
# (line numbers at this release; the touchpoint that precedes each is named after it):
#   THE LEAD (hook input carries no `agent_id`):
#   - any `git push` that is not a branch delete (`--delete`, `-d`, or a `:ref` refspec), however
#     it is wrapped. Measured spellings in the consumer's own commands, each held by the fixture:
#     `nohup git push`, `nohup bash -c 'exec setsid git push ...'`, `exec git push`; and `command`,
#     `time`, `sudo`, `caffeinate -i`, `timeout`/`gtimeout <n>`, `env [-u X]`, `/usr/bin/git`,
#     `if`/`for`/`while`/`{ }` bodies, `git -c "a b" push`, `VAR="a b" git push`, and the string
#     argument of `bash -c`/`sh -c` (one level, re-split). Wrapper words strip in a LOOP, so any
#     stacking of them is one spelling.
#       steps/_gate-procedures.md:1622 auto-handoff push     -- touchpoint I, :1624
#       steps/handoff.md:73 handoff push                     -- touchpoint I, :75
#       steps/retro.md:1337 6b push                          -- touchpoint I, :1267
#   - `gh [-R|--repo <r>] pr merge`, and any MCP tool named `mcp__<server>__merge_pull_request`
#     (the settings template matches the same regex, `mcp__.*__merge_pull_request`):
#       steps/retro.md:1427 7a merge                         -- touchpoint I, :1404
#   - `gate-checkpoint.sh ... close` (NOT `record`: G1, N records, G2, close is the sequence):
#       steps/gate-validation.md:210                         -- touchpoint G2, :211
#   - `gate-run.sh arms ...` (kinded G1, the gate's entry) and `gate-run.sh close ...` (kinded G2: it
#     appends the gate-log entry and runs the checkpoint close). The subcommand is the first word
#     after the script; `gate-run.sh --help` and `--self-probe` are not gated.
#   - the Check 12 append to `gate-log.md`, keyed on the ENTRY, not the path: an Edit/MultiEdit
#     that adds a `## Gate Log:` heading, a Write whose content holds more such headings than the
#     file on disk, or a Bash `>`/`>>`/`tee` onto `gate-log.md` whose command carries one:
#       steps/gate-validation.md:955 (heading grammar :970) -- touchpoint G1, :167
#     The retro 7a-post rotation (`git mv`, then a header-only `# Gate Log`, retro.md:1521-1530)
#     and the in-sprint rotation (gate-validation.md:1065, which REMOVES entries) are not gated.
#   THE UPDATE SKILL, measured against core/skills/ai-dlc-update/SKILL.md (a bootstrapping file:
#   the delivering pull runs its steps 1-2 on the old text and steps 3-8 on the new, after the
#   step-2 re-invoke; hooks are live from step 2's working-tree write -- reasoned from the step-2
#   text, not measured -- so the delivering pull's step-2 merge would meet the gate before its text
#   names the touchpoint). Its PUSH of an update branch
#   lands only on an `ai-dlc-update/*` ref and is excluded below. Its MERGE is GATED (BL-582): a
#   merge lands machinery into the consumer's working branch, which is touchpoint I's case, and the
#   skill names the touchpoint itself at step 2's auto-merge and at step 8's merge.
#   - EXCLUDED: a PUSH while the branch checked out in the hook input's `cwd` is `ai-dlc-update/*`
#     (`git -C <cwd> symbolic-ref --short -q HEAD`) -- step 2's self-update branch and step 6's
#     reconcile branch, each pushed by step 2 or step 8. A detached HEAD, a non-repository or any
#     git failure is NOT excluded, so it stays gated.
#   - GATED from that same cwd: a `merge` kind (`gh … pr merge`, the MCP merge), standalone or
#     chained after a push. A command kinded `push` is excluded only when no segment of it is a
#     `gh … pr merge` (HASMERGE, the same `ghmerge` test `leadkind` uses), because a chained
#     `git push … && gh pr merge N` is kinded `push` (the push test runs first) and would otherwise
#     carry its merge through the push's exclusion. The per-kind scan of recorded calls is NOT
#     re-kinded: only the incoming call's exclusion reads the flag.
#     Step 2's push is `bash reconcile/self-update-push.sh …`, which `gitpush` does not kind at all,
#     so `wrapper && gh pr merge N` is kinded `merge` and gated with or without the flag.
#     NARROWING / FP SET: the callers that merge from an `ai-dlc-update/*` cwd are update step 2
#     (the auto-merge after the wrapper's push), update step 8 (the operator-approved merge of the
#     reconcile branch), and untangle mode's step 8, which cuts `ai-dlc-update/untangle-<ts>` at its
#     step 6 and delivers through step 8 "reused as-is" (push, PR, operator-approved merge). All
#     three ARE the subject, so the false-positive set under this ruling is empty; the cost is one
#     deny per merge on a lead that holds the advisor tool and has not called it, cleared by one
#     call (the MCP consult, for a lead with no grant that holds it). A lead holding neither
#     advisor is silent, as everywhere.
#     Measured on graph's 0.791 -> 0.793 update session: `gh pr merge 1230` and `gh pr merge 1231`
#     ran standalone from the update cwd with 0 advisor attempts, both exempt before this change.
#   - EXCLUDED BY COMMAND TEXT, because PreToolUse sees the cwd branch BEFORE the command runs:
#     a push whose every refspec destination is `ai-dlc-update/*` (`git push -u origin
#     ai-dlc-update/x`, `HEAD:refs/heads/ai-dlc-update/x`), and a push of `HEAD` or of
#     `ai-dlc-update/*` in a command that also cuts `ai-dlc-update/*` with `checkout -b`/`-B` or
#     `switch -c`/`-C`. A `$B`/`${B}` refspec resolves through a `B=...` assignment in the same
#     command. Measured on graph: 4 real pushes ran from another branch with the update branch as
#     the refspec, and 1 cut it as `B=ai-dlc-update/...; git checkout -q -b $B && ... git push -u
#     origin $B`. A push naming any other ref beside an update ref stays gated. These are
#     push-only: they never exclude a merge.
#   - ALLOWED, AND KNOWN: a cwd already on `ai-dlc-update/*` plus `cd <elsewhere> && git push`.
#     The exclusion reads the cwd, not where the command moves to; a session on an update branch
#     that pushes a different checkout in the same command is not gated.
#   - STILL GATED: step 1's AUTO-PUSH, :273 `git push -u origin <branch>` and :281 `git push`.
#     Both run on the consumer's current branch before any `ai-dlc-update/*` branch exists, and
#     no refspec or branch property separates them from a sprint push. RESIDUAL COST: that step
#     reads a failed push as UN-SYNCED and continues, so a lead that does not act on the deny
#     reason (call the advisor, retry) defers step 2 for that invocation. It never wedges.
#   A TEAMMATE (hook input carries `agent_id`): the act that COMPLETES a deliverable, judged on its own
#   transcript. Each role file's advisor paragraph says "call it once, when your work is done and before
#   the act that completes it". Three acts are gated, all kind `verdict`:
#     WRITE-ONCE FILE: any Edit/Write/MultiEdit to it.
#       team-roles/gate-adjudicator.md `<gate_nonce>.verdict.json`, its `.part-<i>of<N>.jsonl`
#       team-roles/remediator.md `gate-adjudication/<nonce>.repair.md`, and `<record>-answer-<n>.md`
#       team-roles/ops.md `ops-repair-p<M>.md`
#       team-roles/qa.md `-qa-validation*.md`, team-roles/code-reviewer.md `-code-review.md`, outside a
#         shard dir (chunked at `<result>.draft`, then landed by one whole-file Write)
#     MARK: a Bash `wait-for-deliverable.sh --mark` or `--mark-repair` on a file grown in place.
#       steps/_gate-procedures.md `<artifact>-adversarial-p<M>.md` and its shards
#       team-roles/remediator.md repair parts, and `<artifact>-repair-p<M>.md`, party and elicitation
#         repair records included
#       team-roles/code-reviewer.md and appendix/qa-shard.md review shards
#       Its path is read through the command's own variables and `cd` segments; a variable assigned two
#       values in one command is not read, so its path resolves to nothing. A teammate mark is gated
#       unless its path resolves to an absolute path, or one under `_bmad-output/` or `docs/`, that
#       matches no gated class. KNOWN, NOT MATCHED: a mark run by `eval`, by `xargs`, from a here-doc fed
#       to a shell, or in a `$( )` that shares its double-quoted string with other text.
#       KNOWN, NO CLASS: an elicitation shard, `shards/<artifact>-elicitation/<n>.md`; its writes and its
#       mark are never asked for a consult.
#     CLOSING WRITE: an Edit/Write/MultiEdit to a file grown in place whose new text carries an
#       `advisor:` line, a `shard-verdict:` or `verdict:` value, or a `seat-complete:` or
#       `repair-complete:` line.
#     Every other write to a file grown in place is not gated and not recorded: the header a brief has a
#     seat Write first, and each finding appended as it is verified. RESIDUAL: a closing line in a
#     file's FIRST write is judged by the plain test, and that write then exempts the file.
#     THE ANCHOR: for a mark or a closing write, an attempt counts only when it is later than this
#     agent's first un-errored Edit/Write/MultiEdit since its last gated action, or inside THE WINDOW. So
#     a consult made before the work began does not clear the act that completes it. With no such edit
#     the plain test decides, as it does for a write-once file.
#     A re-write or re-mark of a file this agent already completed un-denied is NOT a new gated action,
#     so fixes after a refused mark cost no second call. Two paths are one file when they are equal or
#     one is a `/`-suffix of the other that itself holds a `/`. A teammate's `git push` is NOT gated
#     (option A).
#     That exemption ENDS at a re-dispatch: a `user` line carrying TEXT (a string, or a `text`
#     block -- not a `tool_result`) after the earlier write clears every recorded path, so the
#     next write of the same verdict is a new gated action. Measured on graph's granted subagent
#     transcripts: 14 same-path deliverable re-writes had such a line between them, every one a
#     string (a fresh pass prompt, or a coordinator message); without this one advisor call
#     covered a PASS-to-FAIL rewrite of one `verdict.json`. A `user` line carrying
#     `origin.kind: "task-notification"` is a background-task event, not a re-dispatch, and does
#     not clear. Measured on graph: 2 same-path repair-record re-writes had only such lines between
#     them and were wrongly denied; every one of graph's 2476 user lines opening with either
#     background-task text form carries that field, and no line carries it with any other opening.
#     The line number is kept, so the last
#     gated action does not move. RESIDUAL COST: 2 of those 14 lines were the harness's
#     "Your response above was cut off mid-stream" continuation, not a re-dispatch; such a
#     resumed write now costs one more advisor call. It never wedges.
#   UNMEASURED: agent teams. A top-level teammate (not a subagent) carries no `agent_id`, so it is
#   judged as a LEAD on its own `transcript_path`: its pushes are gated and its verdict writes are
#   not. No team transcript was available to measure which file that path names.
#   NOT gated anywhere: the lead's `join-remediator-shards.sh` or any merge script, a branch
#   delete, a teammate's Bash call other than a mark (the pipeline instructs Edit/Write for every record).
#
# THE NO-VERIFY DENY (BL-562). A ref-moving `git push` segment whose last `--verify`/`--no-verify`
# word is `--no-verify` (or its unambiguous abbreviations `--no-veri`, `--no-verif`) is DENIED
# outright, whatever the advisor record says: an advisor call does not license skipping the
# pre-push hook. Measured on graph twice (s319, 01:54Z and 03:05Z, two leads on two models), each
# justified as an `_bmad-output/`-only change, the second right after an advisor call. So it runs
# right after the parse, BEFORE every stand-down: empty KIND, the `ai-dlc-update/*` branch, no
# transcript, an agent holding neither advisor (a local-model lead with no MCP consult), and L3.
#   UPDATER: an /ai-dlc-update session (last ai-dlc marker in the handed transcript, the I126 scan)
#   stands down; no transcript, no marker, or an /ai-dlc marker still DENIES (fail closed).
#   SCOPE: any agent, lead or teammate (graph's subagent transcripts carry 0 such pushes), and
#   ONLY on a layered consumer -- `$CLAUDE_PROJECT_DIR/.claude/.ai-dlc-version` present, the stamp
#   the core and dispatch guards key on. The distribution's operator registers this hook for
#   ai-dlc itself, where hookless durability and release-branch pushes are standing practice
#   (227 ref-moving `--no-verify` pushes in its lead transcripts), and is not a pipeline lead.
#   ALLOWED: a branch delete (`--delete`, `-d`, `:ref`, the `isdelete` test), a quoted or
#   heredoc mention (csegs), `--no-verify --verify`, a dry run (`-n`, `--dry-run`, a short-flag
#   cluster carrying `n`), which moves no ref. Prescribed nowhere: no step, role or skill
#   under core/ or templates/ issues an outer `git push --no-verify`; `self-update-push.sh` does
#   so inside a script, after running the hook itself, which this hook never sees.
#   NOT CAUGHT, known: `git -c core.hooksPath=<x> push`, the abbreviation `--no-v` (git accepts
#   it where `--no-verify` is the only `--no-v*` option; `--no-ve`/`--no-ver` are ambiguous and exit
#   129, so the match starts at `--no-veri`), `GIT_*` environment tricks, a push from a
#   script, and a segment that both deletes and pushes (`git push --no-verify origin :a b`).
#
# THE TEST, PER KIND (operator ruling, batch 201). In the judged transcript, the line of the most
# recent advisor attempt must come AFTER the line of the most recent gated action OF THE SAME
# KIND as the incoming call. The kinds are push, PR merge (`gh pr merge` and the MCP merge), gate
# `close`, gate entry (`gate-run.sh arms` or Check 12 gate-log append), and a teammate's
# verdict/repair-record write or mark. So one call before a release's push also covers that release's
# merge, while the next push owes its own.
# The kind rides on each recorded call in the same single pass; there is no new file, and no knob
# bears on the kinds (the re-read knobs, `ADVISOR_GATE_REREADS` and `ADVISOR_GATE_NET` under THE
# RE-READ, bound only the wait and never acquit a call whose line is on disk). ONE classifier decides the incoming call and every `tool_use` already recorded, so a
# command that merely MENTIONS a push (a grep, an echo) is not one in either place. Two recorded
# calls are not counted:
#   - a gated call that DID NOT SHIP. Operator ruling BL-486 (batch 208), which is later than
#     batch 201's "a re-push after a failed gate owes a new call" and REVERSES it: a gated
#     action that ran and failed does not consume a consult. A gated call whose `tool_result` is
#     `is_error: true` is removed unless its result text shows it shipped (`shipped`, below): for
#     a PUSH, a ref-update line (`<old>..<new> `, `* [new branch]`, `+ ... (forced update)`); for
#     a MERGE, `Squashed and merged`, `Merged pull request` or `successfully merged`. A 404 merge
#     result is `is_error: true` with none of them (measured on this repo's own transcript), so it
#     is removed. A push whose transport dropped after the remote moved (exit 141 with
#     `* [new branch]` in its output) SHIPPED, and stays a gated action; so does a `gh pr merge
#     --delete-branch` (retro.md:1427) that merged and then failed to delete the local branch.
#     Every other kind is removed on `is_error` alone. The text is read from a string or from a
#     `text`-block array. Every PreToolUse deny is one shape of this: the
#     harness persists the denied `tool_use` and an `is_error` result opening
#     `PreToolUse:<Tool> hook error: <hook>: ...` (measured, `claude -p` 2.1.291), whichever hook
#     denied it -- measured on graph, a push the steering-budget hook denied stayed counted under
#     the narrower envelope and spent the consult made for the retry. COST, stated: a re-push
#     after a red suite and a fix rides the consult made before the red push. This reads the
#     push's `is_error` as its exit status. The rule is sound when the recorded push is the bare
#     whole command, which is what the step text now instructs (a `| tail` or a chained `echo`
#     replaces the push's status with its own). A chained push that shipped and then errored,
#     with no ref-update line in its text, is scored as failed: that is the stated cost.
#   - the incoming call itself, by `tool_use_id`, whenever its line IS on disk; counting it
#     would deny every retry forever. The input's `tool_use_id` IS the on-disk `tool_use.id`
#     (measured, `claude -p` 2.1.291: `toolu_01Q3LcULKxuLsrnrvJKrg211` on both). With no
#     `tool_use_id` in the input, a gated call on the transcript's LAST line is taken to be the
#     incoming one; an attachment landing after the call (measured: a `hook_additional_context`
#     line right after a `tool_use`) defeats that fallback, which is why it is only the fallback.
#     With no `tool_use_id` the incoming line can never be SEEN, so at the default knob an owed
#     call is SILENT at once, without waiting out THE RACE's net (BL-630, BL-752): the gate does
#     not deny on a harness that sends no id. Measured above, the harness sends one.
#
# THE RACE, AND THE RE-READ. The current assistant message is usually NOT on disk when
# PreToolUse fires. Measured (`claude -p` 2.1.294, 13 runs): the incoming call's own `tool_use`
# line was absent in 12 of 13, both for a Bash call alone and for an advisor call followed by
# the Bash call in one response; after a 1s re-read every line of the message was present in 13
# of 13, the advisor's `server_tool_use` included. Measured on graph: 6 of 7 pushes issued in
# the same message as their advisor call were denied. So a verdict of DENY or WARN is not final
# on the first read: the hook re-polls until the incoming call's own line lands or a 300s safety
# net passes. An ALLOW is final at once and pays nothing.
# When the incoming call's own line is already on disk, every line of its message before it is
# too, so nothing that could acquit is still in flight and the re-read stops. A re-read that
# cannot be scanned keeps the verdict of the read that could. A DENY needs that line on disk
# (BL-630): the net's expiry with the line still absent is SILENT, never a deny, so load cannot
# turn a correct same-message advisor call into a deny. `ADVISOR_GATE_REREADS` (0 -> no re-read,
# 1 -> a 2s bound, default -> the net) selects how the wait ends: `0` and `1` judge the last scan at
# their bound and deny if owed, never acquitting; they exist so a fixture's deny cells do not each
# pay the net. `ADVISOR_GATE_NET=<n>`, an integer 1..300, can only SHORTEN the default's net;
# anything else is 300. Shortening LOOSENS the default -- more expiries, so more silent
# stand-downs -- which `ADVISOR_GATE_REREADS` never does. It is acceptable because every expiry
# already fails open, so the knob adds no deny path; it exists so fixtures do not pay the full net,
# as `RECOVER_GATE_NET` does in `ai-dlc-recover-gate.sh`. The deny reason says to call the advisor
# in a message of its own, which is the shape that never races.
#
# THE LOOSENINGS (operator ruling, batch 218: "the push hook must loosen its advisor requirement").
# Filed by the consumer after graph's lead was denied a push whose own message carried the advisor
# call, retried, and was denied again. Two root causes, both fixed above: the fixed 2 x 1s re-read
# expired before the advisor line landed (now polled to the ceiling), and a quoted alternation such
# as `grep -E 'x|git push -u origin HEAD|y'` split into a push segment (now `qmask`: a quoted string
# holding a separator is one word, a heredoc body is data, a `-c` body keeps its quotes). Beside them
# the operator ruled two loosenings in, and each ALLOWS where the test above would deny:
#   THE WINDOW. Operator ruling, batch 218: an advisor attempt within the last 10 assistant turns
#       clears the call; the advisor is not owed per push. A turn is one distinct assistant
#       `message.id` (a line with none is its own turn), and the message carrying the incoming call
#       is turn 1, so the window is that message and the 9 before it. It ALLOWS whatever gated calls
#       shipped since that attempt. While the incoming call's line is not on disk its message is
#       counted as a turn of its own after the last one on disk. `ADVISOR_GATE_WINDOW` sets N
#       (default 10; 0 turns the window off, leaving the test above; anything else non-numeric is 10).
#   L3  ALLOW, silent, a push whose outgoing commits touch only `_bmad-output/`. PreToolUse fires
#       before the command, so the change set must not depend on it: only a command whose one push
#       is its only segment that could change the tree (others: echo, printf, tail, head, grep, true,
#       and a `cd` into the hook input's own cwd -- graph prefixes most commands with one),
#       naming no other checkout (`-C`, `--git-dir`, `--work-tree`) and no multi-ref flag, whose every
#       refspec is empty, `HEAD` or the current branch. The set is `git log --name-only` over the
#       commits on HEAD not on the target: `@{u}` when its remote is the push's remote (default
#       `origin`), else `refs/remotes/<remote>/HEAD`. Not derivable, empty, or one path outside
#       `_bmad-output/` -> not exempt, and the test above decides.
#
# A TEAMMATE IS JUDGED ON ITS OWN TRANSCRIPT. Inside a subagent the input's `transcript_path`
# names the PARENT session's file. The teammate's own is
# `<transcript_path minus .jsonl>/subagents/agent-<agent_id>.jsonl`. When that file is absent the
# gate is SILENT; it never falls back to the handed path, which is the lead's.
# M2b, MEASURED (`claude -p` 2.1.291, one subagent whose first action was a Bash call, PreToolUse
# logging what it saw): at that first call the derived file EXISTED, 12 lines, and already held
# its `advisor_tool` grant line; the parent's handed path existed too. Across this repo's
# session, 18 of 18 subagent transcripts carry the grant line before their first `tool_use`.
#
# THE TRANSCRIPT-WRITE DENY. The projects directory is DERIVED from `transcript_path` (two levels
# up), never assumed at `~/.claude/projects`, because CLAUDE_CONFIG_DIR moves it. Denied: an
# Edit/Write/MultiEdit/NotebookEdit onto `<projects>/**/*.jsonl`, and a Bash redirection, `tee`,
# `sed -i`, `mv`, `rm`, `truncate`, or a `cp` DESTINATION onto one (`~`, `$HOME`, `${HOME}`
# expanded). Reading one (`cat <t> > /tmp/x`, `cp <t> /tmp/x`) and writing the memory `.md` files
# beside them are allowed. A relative path, a `cd` into the directory, or a determined bypass
# (`python -c`, `perl`, `dd`, a script) is NOT caught: this deny is against accident, not
# against an adversary.
#
# PROTOCOL. Deny is `permissionDecision: "deny"` with exit 0, never exit 2. The warning is
# `additionalContext` through the provenance wrap. Every state this hook cannot read -- no jq,
# unparseable input, no transcript, no judged file -- is SILENT, with the reason on stderr.
# A deny keyed on a state it cannot read would gate on nothing the agent can change.
#
# Compatible with bash 3.2.

adg_main() {
set -uo pipefail

say() { printf 'ai-dlc-advisor-gate: %s\n' "$1" >&2; }

command -v jq >/dev/null 2>&1 || { say "jq not found; gate skipped"; exit 0; }

IN="$(cat)"

# ONE CLASSIFIER for the incoming call and for every call already in the transcript.
CLASSIFY='
def unq: sub("^[\"\\x27]"; "") | sub("[\"\\x27]$"; "");
def expand($home): if startswith("~/") then $home + .[1:] else gsub("\\$\\{HOME\\}|\\$HOME"; $home) end;
def under($proj): ($proj != "") and startswith($proj + "/") and endswith(".jsonl");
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
def vars: [scan("(?:^|[\\s;&|(])([A-Za-z_][A-Za-z0-9_]*)=(\"[^\"]*\"|\\x27[^\\x27]*\\x27|[^\\s;&|()]+)")]
  | map({key: .[0], value: (.[1] | unq)}) | from_entries;
def xv($v): if test("^\\$\\{?[A-Za-z_][A-Za-z0-9_]*\\}?$") then ($v[sub("^\\$\\{?"; "") | sub("\\}$"; "")] // .) else . end;
def upd: split(":") | last | sub("^\\+"; "") | sub("^refs/heads/"; "") | startswith("ai-dlc-update/");
def redirs: [scan("[0-9&]?>>?\\|?\\s*(\"[^\"]*\"|\\x27[^\\x27]*\\x27|[^\\s;&|<>()]+)") | .[0] | unq];
def heads: [match("(^|\\n)## Gate Log:"; "g")] | length;
def isedit: .name == "Edit" or .name == "Write" or .name == "MultiEdit";
def twrite($proj; $home):
  if (isedit or .name == "NotebookEdit") then
    ((.input.file_path // .input.notebook_path // "") | tostring | expand($home) | under($proj))
  elif .name == "Bash" then
    ((.input.command // "") | tostring) as $c
    | (($c | redirs | map(expand($home) | under($proj)) | any)
       or ($c | segs | map(words as $w
            | if ($w | length) == 0 then false
              elif ($w[0] == "tee" or $w[0] == "mv" or $w[0] == "rm" or $w[0] == "truncate")
                then ($w[1:] | map(select(startswith("-") | not) | expand($home) | under($proj)) | any)
              elif $w[0] == "cp" then ($w[-1] | expand($home) | under($proj))
              elif $w[0] == "sed" and ($w | map(test("^-[A-Za-z]*i")) | any)
                then ($w[1:] | map(expand($home) | under($proj)) | any)
              else false end) | any))
  else false end;
def gitre: "^(\\S*/)?git(\\s+(-C|-c|--git-dir|--work-tree|--namespace)\\s+(\"[^\"]*\"|\\x27[^\\x27]*\\x27|\\S+)|\\s+-\\S+)*\\s+";
def gitpush: test(gitre + "push(\\s|$)");
# BL-562: the segment skips the pre-push hook. git takes the LAST of `--verify` / `--no-verify`, and
# accepts `--no-veri`, `--no-verif` as unambiguous abbreviations (`--no-ve`, `--no-ver` exit 129).
def nvflag: words | map(select(test("^--(no-veri(f(y)?)?|verify)$"))) | (length > 0 and (last | startswith("--no-")));
def isdelete: test("\\s(--delete|-d)(\\s|$)") or test("\\s\\+?:\\S");
# A dry run moves no ref and runs no hook, so skipping the hook skips nothing.
def isdry: words | map(select(test("^(-n|--dry-run|-[A-Za-z]*n[A-Za-z]*)$") and (startswith("--no-") | not))) | length > 0;
def pushrefs($v): sub("^.*?\\spush(\\s+|$)"; "") | gsub("[0-9&]?>>?\\|?\\s*\\S+"; "")
  | words | map(select((startswith("-") or test("^[&;|]*$")) | not)) | .[1:] | map(xv($v));
def pushupd($v; $cut): pushrefs($v) as $r
  | (($r | length) > 0 and ($r | all(upd))) or ($cut and ($r | all(. == "HEAD" or upd)));
def cutupd($v): test(gitre + "(checkout|switch)\\s") and (words as $w
  | [range(0; ($w | length) - 1) as $i | select($w[$i] | test("^-[A-Za-z]*[bBcC]$")) | $w[$i + 1] | xv($v) | upd] | any);
# A `gh [-R|--repo <r>] pr merge` segment. ONE test: leadkind kinds with it, and the incoming pass
# reads it as HASMERGE (a merge chained after a push from an update cwd is not excluded).
def ghmerge: test("^(\\S*/)?gh(\\s+(-R|--repo)(\\s+|=)\\S+)*\\s+pr\\s+merge(\\s|$)");
def leadkind:
  if ((.name // "") | tostring | startswith("mcp__") and endswith("__merge_pull_request")) then "merge"
  elif .name == "Bash" then
    ((.input.command // "") | tostring) as $c | ($c | csegs) as $s
    | (if ($c | test("ai-dlc-update/")) then ($c | vars) else {} end) as $v
    | ($s | map(cutupd($v)) | any) as $cut
    | if ($s | map(gitpush and (isdelete | not) and (pushupd($v; $cut) | not)) | any) then "push"
      elif ($s | map(ghmerge) | any) then "merge"
      elif ($s | map(test("^((bash|sh)\\s+)?\\S*gate-checkpoint\\.sh(\\s.*)?\\sclose(\\s|$)")) | any) then "close"
      elif ($s | map(test("^((bash|sh)\\s+)?\\S*gate-run\\.sh\\s+arms(\\s|$)")) | any) then "gatelog"
      elif ($s | map(test("^((bash|sh)\\s+)?\\S*gate-run\\.sh\\s+close(\\s|$)")) | any) then "close"
      elif ($c | contains("## Gate Log:"))
           and ((($c | redirs) + [$s[] | words | select(length > 0 and .[0] == "tee") | .[1:][]])
                | map(test("(^|/)gate-log\\.md$")) | any) then "gatelog"
      else "" end
  elif isedit and ((.input.file_path // "") | tostring | test("(^|/)gate-log\\.md$")) then
    if .name == "Write" then (if ((.input.content // "") | tostring | heads) > 0 then "gatelogw" else "" end)
    elif .name == "Edit" then
      (if ((.input.new_string // "") | tostring | heads) > ((.input.old_string // "") | tostring | heads)
       then "gatelog" else "" end)
    else
      (if ([.input.edits[]? | ((.new_string // "") | tostring | heads) - ((.old_string // "") | tostring | heads)]
           | add // 0) > 0 then "gatelog" else "" end)
    end
  else "" end;
# THE TEAMMATE CLASSES (header, A TEAMMATE). `wonce`: the file is written once, so its Write completes it.
# `grown`: it is written early and grown in place, so its mark, or a write of a closing line, completes it.
def inshard: test("/shards/[^/]+-p[0-9]+/[^/]+\\.md$")
  or test("/shards/[^/]+-repair/[^/]+\\.md$")
  or test("/docs/reviews/(.+/)?shards/[^/]*(qa-validation|code-review)[^/]*/[^/]+\\.md$");
def wonce: test("/gate-adjudication/[^/]+\\.(verdict\\.json|part-[^/]+\\.jsonl|repair[^/]*\\.md)$")
  or test("/planning-artifacts/(.+/)?ops-repair-p[0-9]+\\.md$")
  or test("/planning-artifacts/(.+/)?[^/]+-repair(-[a-z0-9]+)*-answer-[0-9]+\\.md$")
  or (test("/docs/reviews/(.+/)?[^/]*(qa-validation|code-review)[^/]*\\.md$") and (inshard | not));
def grown: inshard
  or (test("/planning-artifacts/(.+/)?[^/]+-(adversarial-p[0-9]+|repair(-[a-z0-9]+)*)\\.md$") and (wonce | not));
# A closing line: the `advisor:` line, a verdict value, or a completion line. A `<...>` template
# placeholder, or a key with no value, is none of them.
def closing: test("(^|\\n)[ \\t]*([-*+][ \\t]+)?[*_`]*advisor[*_`]*[ \\t]*:[*_` \\t]*[^*_` \\t<\\n]")
  or test("(^|\\n)([-*+][ \\t]+)?[*_`]*shard-verdict[*_`]*:[*_` \\t]*(APPROVED|NEEDS_REWORK|BLOCKED|PASS)")
  or test("(^|\\n)([-*+][ \\t]+)?[*_`]*verdict[*_`]*:[*_` \\t]*(EXIT.CONDITION.(NOT.)?MET|DIVERGENT.HARD.BLOCK)"; "i")
  or test("(^|\\n)([-*+][ \\t]+)?(seat|repair)-complete:[*_` \\t]*[^*_` \\t<\\n]");
def newtext: [.input.content, .input.new_string, (.input.edits[]? | .new_string)] | map((. // "") | tostring) | join("\n");
# A path word of a command: `$F`, `${F}` and `$D/x` read through its own assignments, then `~` and HOME.
def xp($v): reduce range(0; 3) as $i (.; gsub("\\$(\\{(?<b>[A-Za-z_][A-Za-z0-9_]*)\\}|(?<n>[A-Za-z_][A-Za-z0-9_]*))";
    (.b // .n) as $k | ($v[$k] // ("$" + $k)))) | expand($home);
def nrm: split("/") | reduce .[] as $c ([]; if $c == "." or ($c == "" and length > 0) then .
    elif $c == ".." and length > 0 and .[-1] != ".." and .[-1] != "" then .[:-1] else . + [$c] end) | join("/");
# markpaths: the path of every `wait-for-deliverable.sh --mark|--mark-repair` segment, a relative one read
# from the `cd` segments before it, each {p, k}; k is false only for a path under a project root dir (or an
# absolute one) that no class matches. A path that cannot be resolved is k true with p "", so it is never
# taken for an earlier write.
# mvars: `vars` less every name the command gives two values. subq: a double-quoted `$( )` that holds the mark
# loses its quotes, so qmask leaves the command in it readable. unsh: a leading shell word and its options go.
def mvars: [scan("(?:^|[\\s;&|(])([A-Za-z_][A-Za-z0-9_]*)=(\"[^\"]*\"|\\x27[^\\x27]*\\x27|[^\\s;&|()]+)")]
  | group_by(.[0]) | map(select(map(.[1] | unq) | unique | length == 1) | {key: .[0][0], value: (.[0][1] | unq)}) | from_entries;
def subq: gsub("\"\\$\\((?<b>(?:[^()\"]|\"[^\"]*\")*)\\)\""; if .b | contains("--mark") then "$(" + .b + ")" else "\"$(" + .b + ")\"" end);
def unsh: if (.[0] // "") | test("^(\\S*/)?(bash|sh|zsh)$") then .[1:]
  | until((.[0] // "") | test("^[-+]") | not; if .[0] | test("^[-+][A-Za-z]*[oO]$") then .[2:] else .[1:] end) else . end;
def markpaths: ((.input.command // "") | tostring) as $c
  | if .name != "Bash" or ($c | contains("wait-for-deliverable.sh") | not) then [] else
      ($c | gsub("\\\\\\n"; " ")) as $c | ($c | vars) as $e | ($c | mvars) as $v
      | reduce ($c | subq | csegs[] | words) as $w0 ({d: "", o: []};
          ($w0 | unsh) as $w
          | if ($w[0] // "") == "cd" then
              (($w[1:] | map(select(. != "--")) | .[0]) // "~" | if . == "-" then "$OLDPWD" else xp($v) end) as $t
              | .d = (if .d == "" or ($t | test("^[/$]")) then $t else .d + "/" + $t end)
            elif (($w[0] // "") | xp($e) | test("(^|/)wait-for-deliverable\\.sh$")) and (($w[1] // "") | test("^--mark(-repair)?$")) then
              .d as $d | (($w[2] // "") | sub("[<>&].*$"; "") | gsub("[\"\\x27]"; "") | xp($v)
                | if $d != "" and (test("^[/$]") | not) then $d + "/" + . else . end | nrm) as $p
              | (if ($p | test("[$`]")) then {p: "", k: true}
                 elif ("/" + $p | grown or wonce) then {p: $p, k: true}
                 elif ($p | test("^/|(^|/)(_bmad-output|docs)/")) then {p: $p, k: false}
                 else {p: "", k: true} end) as $m
              | .o += [$m]
            else . end) | .o end;
def matekind:
  if isedit then
    ("/" + ((.input.file_path // "") | tostring)) as $p
    | (if ($p | wonce) or (($p | grown) and (newtext | closing)) then "verdict" else "" end)
  elif (markpaths | any(.k)) then "verdict" else "" end;
def kind($role): if $role == "lead" then leadkind else matekind end;
# The path or paths (one per line) a gated call names. An unresolved mark beside a resolved one gives "".
def fpath($role): if $role == "mate" and .name == "Bash" then
    (markpaths | map(select(.k) | .p) | if any(. == "") then "" else join("\n") end)
  else ((.input.file_path // "") | tostring) end;
# One file under two spellings: equal, or one is a `/`-suffix of the other and itself holds a `/`.
def samepath($f): . == $f or (($f | contains("/")) and endswith("/" + $f)) or (. as $r | contains("/") and ($f | endswith("/" + $r)));
# A call whose consult is measured from the first edit of this deliverable: every gated call but a write-once Write.
def anchored: (isedit | not) or ("/" + ((.input.file_path // "") | tostring) | wonce | not);
# A background-task event the harness delivers as a user line is not a re-dispatch. Keyed on the
# `origin.kind` field of the line, never on its text: the text openings are harness-origin prefixes,
# which core/schemas/harness-origin.json declares once and invariant I91 forbids restating.
def notif: ((.origin? | if type == "object" then .kind else null end) // "") == "task-notification";
# A push result that moved a remote ref. `(^|\n)` because jq `^` does not anchor at an embedded newline.
# NOT SEEN, found by the batch-208 tip adversary: `* [new tag]`, `* [new reference]`, `--porcelain`
# output, a `-q` push (no ref lines at all), and an unindented `a..b` line. An errored push carrying
# only those scores as failed. None is a pipeline push form: the step text pushes a branch with
# `git push -u origin HEAD`, which prints `* [new branch]` or an indented `a..b` line.
def refupdate: test("(^|\\n) +[0-9a-f]+\\.\\.\\.?[0-9a-f]+ ") or test("\\* \\[new branch\\]") or test("\\+ .*\\(forced update\\)");
# A merge result that merged (from gh `✓ Squashed and merged pull request` or `✓ Merged pull request`,
# from the MCP tool `successfully merged`), read on an errored result: gh merged, then the local branch
# delete failed. No apostrophe anywhere in this literal: one would close it.
def mergedtext: test("Squashed and merged|Merged pull request|successfully merged");
# shipped(kind): an errored result whose text shows the gated call took effect anyway.
def shipped($k): if $k == "push" then refupdate elif $k == "merge" then mergedtext else false end;
def rtext: if type == "array" then (map(select(type == "object") | .text // "") | join("\n")) else tostring end;
# L3: the one push shape whose change set this hook may read BEFORE the command runs. Exactly one push
# segment, every other segment a word that cannot make a commit, no other checkout named, no
# multi-ref flag. Prints `<remote>|<refspecs>`, or "" for every other shape (never exempted).
def l3safe: test("^(echo|printf|tail|head|grep|true)(\\s|$)");
def l3cd: test("^cd\\s+\\S+\\s*$");
def l3push: csegs as $s
  | ($s | map(select(. != "" and gitpush and (isdelete | not)))) as $p
  | if ($p | length) == 1
       and ($s | all(. == "" or (gitpush and (isdelete | not)) or l3safe or l3cd))
       and ($p[0] | test("\\s(-C|--git-dir|--work-tree|--all|--mirror|--tags|--branches)(\\s|=|$)") | not)
    then ($p[0] | sub("^.*?\\spush(\\s+|$)"; "") | gsub("[0-9&]?>>?\\|?\\s*\\S+"; "") | words
          | map(select((startswith("-") or test("^[&;|]*$")) | not))) as $w
         | (($w[0] // "") + "|" + ($w[1:] | join(" ")) + "|"
            + ([$s[] | select(l3cd) | words | .[1]] | join(" ")))
    else "" end;
'

# The incoming call: one jq pass decides its kind and hands the fields to the shell.
PARSED="$(printf '%s' "$IN" | jq -r --arg home "${HOME:-}" "$CLASSIFY"'
  (.tool_input // {}) as $ti
  | {name: ((.tool_name // "") | tostring), input: $ti} as $call
  | ((.transcript_path // "") | tostring) as $tp
  | ($tp | if test("^.+/[^/]+/[^/]+\\.jsonl$") then sub("/[^/]+/[^/]+$"; "") else "" end) as $proj
  | (if ((.agent_id // "") | tostring) == "" then "lead" else "mate" end) as $role
  | (if ($call | twrite($proj; $home)) then "twrite" else ($call | kind($role)) end) as $k
  | (if $role == "mate" and $k == "verdict" and ($call | anchored) then 1 else 0 end) as $an
  | (if $k == "push" and $call.name == "Bash" then (($ti.command // "") | tostring | l3push) else "" end) as $l3
  | (if $call.name == "Bash" then (($ti.command // "") | tostring | csegs | map(gitpush and nvflag and (isdelete | not) and (isdry | not)) | any) else false end) as $nv
  | (if $call.name == "Bash" and (($ti.command // "") | tostring | csegs | map(ghmerge) | any) then 1 else 0 end) as $hm
  | @sh "TP=\($tp) AID=\((.agent_id // "") | tostring) CWD=\((.cwd // "") | tostring) PROJ=\($proj) ROLE=\($role) KIND=\($k) FP=\($call | fpath($role)) NEWN=\(($ti.content // "") | tostring | heads) TUID=\((.tool_use_id // "") | tostring) SID=\((.session_id // "") | tostring) L3=\($l3) NV=\($nv) HASMERGE=\($hm) ANCH=\($an)"' 2>/dev/null)" \
  || { say "the tool call is not readable JSON; gate skipped"; exit 0; }
TP=""; AID=""; CWD=""; PROJ=""; ROLE=""; KIND=""; FP=""; NEWN=0; TUID=""; SID=""; L3=""; NV=false; HASMERGE=0; ANCH=0
eval "$PARSED"

# BL-562: a ref-moving push that skips the pre-push hook, from ANY agent on a layered consumer. It
# sits before every stand-down below (empty KIND, the update branch, the transcript, the grant, L3).
if [ "$NV" = true ] && [ -f "${CLAUDE_PROJECT_DIR:-.}/.claude/.ai-dlc-version" ]; then
  # THE UPDATER STANDS DOWN. The deny is owed by the PIPELINE LEAD; an /ai-dlc-update session pushes
  # its own bookkeeping with --no-verify under the consumer operator's standing rule (the batch-235
  # tip adversary measured 28 of 140 graph denials in such sessions). The question "is this session
  # the updater" is asked exactly as pause.sh, acknowledge.sh and continue.sh ask it, through the
  # I126-bound scan of the session's LAST ai-dlc marker. A teammate is judged on the handed
  # transcript, which is its lead's, so a teammate of the updater stands down with it.
  # FAIL CLOSED, THE OPPOSITE OF THE STOP HOOK. continue.sh lets an unreadable or marker-less
  # session stop, because a wrong block wedges it; here a wrong ALLOW skips the pre-push hook, so a
  # missing, unreadable or marker-less transcript, or a last marker of /ai-dlc, still DENIES.
  NV_UPDATER=0
  TRANSCRIPT="$TP"
  if [ -n "$TRANSCRIPT" ] && [ -r "$TRANSCRIPT" ]; then
    # >>> I126 SESSION-MARKER SCAN: the next line, byte-identical in every bound hook >>>
    LAST_SKILL=$(grep -av '^{"type":"api-request-blob"' "$TRANSCRIPT" 2>/dev/null | grep -aoE '"role":"user","content":"<command-message>ai-dlc(-update)?</command-message>\\n<command-name>/ai-dlc(-update)?</command-name>|"name":"Skill","input":\{"skill":"ai-dlc(-update)?"')
    case "$LAST_SKILL" in
      *'/ai-dlc-update</command-name>'|*'"skill":"ai-dlc-update"') NV_UPDATER=1 ;;
    esac
  fi
  if [ "$NV_UPDATER" != 1 ]; then
  jq -n --arg m "ai-dlc-advisor-gate: DENIED -- this git push skips the pre-push hook (--no-verify). A pipeline push runs the hook, always: no judgement that a change is artifact-only, and no advisor call, licenses skipping it. Run the prescribed push without the flag (steps/handoff.md step 3: git push -u origin HEAD, the whole command). If that push exits non-zero (pre-push: BLOCKED. included), follow handoff.md step 3: run bash scripts/ai-dlc/handoff-run.sh blocked, which reads the pre-push hook's own refusal record and either pauses the pipeline (report the failing gate to the operator in ONE line and stop there; the operator decides whether the hook is fixed or bypassed), or, for the artifact-path gate alone, applies that gate's own printed remedy and names handoff-run.sh commit and one more push, or refuses and names the remedy." \
    '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: $m}}'
  exit 0
  fi
fi

[ -n "$KIND" ] || exit 0

deny() {
  jq -n --arg m "$1" '{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: $m}}'
  exit 0
}

if [ "$KIND" = twrite ]; then
  deny "ai-dlc-advisor-gate: DENIED -- this call writes a harness transcript (*.jsonl) under ${PROJ}. The advisor gate decides from those files, so an agent must never edit, move, truncate or delete them. Reading one is allowed. Write your output somewhere else."
fi

# Check 12 by Write: gated only when the write ADDS an entry heading to what is on disk.
if [ "$KIND" = gatelogw ]; then
  case "$FP" in /*) _gl="$FP" ;; *) _gl="${CWD:-.}/$FP" ;; esac
  _disk=0
  if [ -r "$_gl" ]; then _disk="$(grep -c '^## Gate Log:' "$_gl")" || _disk=0; fi
  [ "$NEWN" -gt "$_disk" ] 2>/dev/null || exit 0
  KIND=gatelog
fi

# The update skill's own branch: a PUSH from `ai-dlc-update/*` is not gated. A merge from it is,
# standalone (KIND merge) or chained after a push (KIND push, HASMERGE 1) -- BL-582.
if [ "$KIND" = push ] && [ "$HASMERGE" = 0 ]; then
  _br="$(env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE git -C "${CWD:-.}" symbolic-ref --short -q HEAD 2>/dev/null)" || _br=""
  case "$_br" in ai-dlc-update/*) exit 0 ;; esac
fi

[ -n "$TP" ] || { say "no transcript_path in the hook input; gate skipped"; exit 0; }
JUDGED="$TP"
[ -z "$AID" ] || JUDGED="${TP%.jsonl}/subagents/agent-${AID}.jsonl"
[ -r "$JUDGED" ] || { say "no readable transcript for this agent ($JUDGED); gate skipped"; exit 0; }
# THE WINDOW's size in assistant turns: a non-negative integer, else the default 10.
WIN="${ADVISOR_GATE_WINDOW:-10}"
case "$WIN" in ''|*[!0-9]*) WIN=10 ;; esac
WIN=$((10#$WIN))

# THE DETECTION IS ONE SOURCE: the sibling library defines the grant, roster, attempt, result and
# consult tests and the line types a block may be credited on (BL-1136, BL-1137), and
# `ai-dlc-recover-gate.sh` loads the same file. Unreadable -> silent with the reason on stderr.
_AI_DLC_DETECT="${BASH_SOURCE[0]:-$0}"; case "$_AI_DLC_DETECT" in */*) _AI_DLC_DETECT="${_AI_DLC_DETECT%/*}/ai-dlc-advisor-detect.sh" ;; *) _AI_DLC_DETECT=./ai-dlc-advisor-detect.sh ;; esac
ADV_DETECT_JQ=""
{ [ -r "$_AI_DLC_DETECT" ] && . "$_AI_DLC_DETECT"; } 2>/dev/null
# A library older than this gate (no adv_model) is read as an unreadable one: same warning, same exit.
case "$ADV_DETECT_JQ" in *"def adv_model("*) ;; *) ADV_DETECT_JQ="" ;; esac
[ -n "$ADV_DETECT_JQ" ] || { say "WARN: the advisor detection library is unreadable ($_AI_DLC_DETECT); gate skipped"; exit 0; }

# One pass over the judged transcript. Lines that are not JSON are skipped, never fatal. A content
# block is credited only through `adv_blocks` (assistant blocks; `tool_result` on user lines).
#   grant: the latest `advisor_tool` attachment (null = never granted), voided by a later assistant
#          line on a non-Anthropic model (`adv_model`, BL-1329)
#   adv:   line of the last advisor attempt;  res: U (`unavailable`) or R, the last result
#   g:     tool_use id -> [line, path, kind] of every gated call; a call that did not ship is removed.
#          The last gated action is the last one OF THE INCOMING CALL'S KIND.
#   w:     tool_use id -> line of every teammate Edit/Write/MultiEdit that did not error. With `anch`
#          the attempt is measured from the first of these after the last gated action.
#   seen:  1 when the incoming call's own `tool_use` line is on disk, else 0.
#   order/madv/cur: assistant turns in order of first line (key: `message.id`, else the line
#          number), whether each holds an advisor attempt, and the one holding the incoming call.
#   inwin: 1 when an advisor attempt sits in one of the last $win turns, the incoming call's turn 1.
scan() {
jq -n -R -r --arg home "${HOME:-}" --arg proj "$PROJ" --arg role "$ROLE" --arg tuid "$TUID" --arg fp "$FP" --arg kind "$KIND" --argjson anch "$ANCH" --argjson win "$WIN" "$CLASSIFY$ADV_DETECT_JQ"'
  reduce (inputs | (fromjson? // empty) as $l | select(($l | type) == "object") | [input_line_number, $l]) as [$n, $l]
    ({grant: null, adv: 0, res: "-", g: {}, w: {}, last: 0, seen: 0, order: [], madv: {}, cur: null,
      roster: null, mcp: 0, mmadv: {}};
     .last = $n
     | (if $l.type == "assistant" then adv_model($l) else . end)
     | if adv_attach($l) then adv_fold($l)
     else
       (if $l.type == "assistant" then ((($l.message.id? // "") | tostring) | if . == "" then "L\($n)" else . end) else null end) as $mk
       | (if $mk != null and .madv[$mk] == null then (.order += [$mk] | .madv[$mk] = false) else . end)
       | (if ($l.type == "user" and ($l | notif | not) and (($l.message.content? | type) == "string"
             or ([($l.message.content? // []) | .[]? | select(type == "object") | .type] | index("text") != null)))
        then .g |= map_values(.[1] = "") else . end)
       | reduce adv_blocks($l) as $b (.;
         if ($b | adv_attempt) then
           .adv = $n | (if $mk != null then .madv[$mk] = true else . end)
         elif ($b | adv_res) != null then
           .res = ($b | adv_res)
         elif ($b | adv_consult) then
           .mcp = $n | (if $mk != null then .mmadv[$mk] = true else . end)
         elif ($b.type == "tool_use" and (($b.id // "") | tostring) != "" and (($b.id | tostring) != $tuid)) then
           {name: $b.name, input: ($b.input // {})} as $call
           | ($call | kind($role) | sub("^gatelogw$"; "gatelog")) as $k
           | (if $role == "mate" and ($call | isedit) then .w[$b.id | tostring] = $n else . end)
           | if $k != "" then .g[$b.id | tostring] = [$n, ($call | fpath($role)), $k] else . end
         elif ($b.type == "tool_use" and $tuid != "" and (($b.id // "") | tostring) == $tuid) then .seen = 1 | .cur = $mk
         elif ($b.type == "tool_result" and $b.is_error == true) then
           (($b.tool_use_id // "") | tostring) as $r | (.g[$r][2] // "") as $gk
           | .w |= del(.[$r])
           | (if ($b.content | rtext | shipped($gk)) then . else .g |= del(.[$r]) end)
         else . end)
     end)
  | .last as $last
  | (if $tuid == "" then .g |= with_entries(select(.value[0] != $last)) else . end)
  | ([.g[] | select(.[2] == $kind) | .[0]] | max // 0) as $gact
  | ([.w[] | select(. > $gact and ($tuid != "" or . != $last))] | min // 0) as $fe
  | (if $anch == 1 and $fe > 0 then $fe else $gact end) as $act
  | [.g[] | .[1] | select(. != "") | split("\n")[]] as $wrote
  | (if $fp != "" and ($fp | split("\n") | all(. as $f | $wrote | any(samepath($f)))) then 1 else 0 end) as $same
  | .order as $o | ($o | length) as $len | .madv as $ma | .mmadv as $mm | .cur as $cur
  | (if .seen == 1 and $cur != null then (([range(0; $len) | select($o[.] == $cur)] | first) // $len)
     else $len end) as $ci
  | [range([0, $ci - $win + 1] | max; [$ci + 1, $len] | min)] as $wr
  | (if ([$wr[] | $ma[$o[.]] // false] | any) then 1 else 0 end) as $inwin
  | (if ([$wr[] | $mm[$o[.]] // false] | any) then 1 else 0 end) as $minwin
  | (if adv_held then 1 else 0 end) as $held
  | "\(if .grant == null then "none" elif .grant then "on" else "off" end) \(.adv) \($act) \(.res) \($same) \(.seen) \($inwin) \(.mcp) \($minwin) \($held)"' "$JUDGED" 2>/dev/null
}
# judge: sets GRANT LAST_ADV LAST_ACT LAST_RES SAME SEEN INWIN LAST_MCP MINWIN MHELD from STATE, and
# V to allow | owed. An agent whose grant is not `on` is credited for an `mcp__advisor__consult` call.
judge() {
  read -r GRANT LAST_ADV LAST_ACT LAST_RES SAME SEEN INWIN LAST_MCP MINWIN MHELD <<<"$STATE"
  V=owed
  # A teammate re-writing or re-marking a deliverable it already completed un-denied is not a new gated action.
  if [ "$ROLE" = mate ] && [ "${SAME:-0}" -gt 0 ] 2>/dev/null; then V=allow; fi
  if [ "${LAST_ADV:-0}" -gt "${LAST_ACT:-0}" ] 2>/dev/null; then V=allow; fi
  # THE WINDOW: an advisor attempt within the last $WIN assistant turns clears the call.
  if [ "${INWIN:-0}" = 1 ]; then V=allow; fi
  if [ "${GRANT:-none}" != on ]; then
    if [ "${LAST_MCP:-0}" -gt "${LAST_ACT:-0}" ] 2>/dev/null; then V=allow; fi
    if [ "${MINWIN:-0}" = 1 ]; then V=allow; fi
  fi
  return 0
}
# L3: a push whose outgoing commits touch only `_bmad-output/` owes no consult. The change set is
# read from git in the hook input's cwd: the commits on HEAD not on the push's remote-tracking
# target (`@{u}` when its remote is the push's remote, else `refs/remotes/<remote>/HEAD`). Any
# step that cannot be derived, an empty set, or one path outside `_bmad-output/` is NOT exempt.
l3_exempt() (
  set -f
  [ -n "$L3" ] || exit 1
  rem="${L3%%|*}"; rest="${L3#*|}"; refs="${rest%%|*}"; cds="${rest#*|}"
  [ -n "$CWD" ] && [ -d "$CWD" ] || exit 1
  here="$(cd "$CWD" && pwd -P)" || exit 1
  for d in $cds; do
    case "$d" in "~"/*) d="${HOME:-}/${d#\~/}" ;; esac
    [ -d "$d" ] && [ "$(cd "$d" && pwd -P)" = "$here" ] || exit 1
  done
  gg() { env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE git -C "$CWD" "$@"; }
  br="$(gg symbolic-ref --short -q HEAD 2>/dev/null)" || exit 1
  [ -n "$br" ] || exit 1
  for r in $refs; do [ "$r" = HEAD ] || [ "$r" = "$br" ] || exit 1; done
  urem="$(gg config --get "branch.${br}.remote" 2>/dev/null)" || urem=""
  [ -n "$rem" ] || rem="${urem:-origin}"
  tgt=""
  if [ -n "$urem" ] && [ "$urem" = "$rem" ]; then tgt="$(gg rev-parse -q --verify '@{u}' 2>/dev/null)" || tgt=""; fi
  [ -n "$tgt" ] || tgt="$(gg rev-parse -q --verify "refs/remotes/${rem}/HEAD" 2>/dev/null)" || exit 1
  [ -n "$tgt" ] || exit 1
  ch="$(gg log --format= --name-only --no-renames -m "${tgt}..HEAD" 2>/dev/null)" || exit 1
  nb="$(grep -c '^_bmad-output/' <<<"$ch")" || nb=0
  no="$(grep -vc -e '^_bmad-output/' -e '^$' <<<"$ch")" || no=0
  [ "$nb" -gt 0 ] && [ "$no" -eq 0 ]
)
STATE="$(scan)" || { say "the transcript could not be scanned ($JUDGED); gate skipped"; exit 0; }
judge
# The grant line and the tool roster are written at session start, long before any gated call, so the
# first read decides them. No grant: gated only when the agent holds `mcp__advisor__consult` (MHELD).
[ "${GRANT:-none}" = on ] || [ "${MHELD:-0}" = 1 ] || exit 0
# L3 is decided before the re-read, so a `_bmad-output/`-only push never waits on the poll.
if [ "$V" != allow ] && [ "$KIND" = push ] && l3_exempt; then exit 0; fi
# The re-read: an owed verdict (DENY or WARN) on a read that did not yet hold the incoming call's
# own line is re-judged until that line lands (SEEN=1: nothing of its message is still in flight)
# or the safety net passes. A re-read that fails keeps the last good STATE. Measured on graph
# (CC 2.1.295): 3 of 4 same-message pushes were denied under the old fixed 2 x 1s.
# The net is wall clock, not a count: a scan's cost grows with the transcript and the load
# (0.35s solo on a 4432-line graph prefix; graph's 815-line deny took 4.73s for 2 re-reads), so a
# count would stall without bound under load.
# THE DENY IS DECIDED BY SEEN, NEVER BY THE CLOCK (BL-630, operator: "we need to not be so
# sensitive to load"). Until batch 235 the 10s was a CEILING whose expiry denied, so under load --
# fewer re-reads fit, and the write being waited for lands later -- a correct same-message advisor
# call could be denied because time ran out. Now a deny needs SEEN=1: the transcript has advanced
# past the incoming call and the advisor line is absent before it. The net only bounds the stall;
# its expiry with SEEN still 0 is a state this hook cannot read and is SILENT with the reason on
# stderr (PROTOCOL).
# THE NET IS 300s, PORTED FROM `ai-dlc-recover-gate.sh` (BL-730, BL-752), AND A SERIAL MESSAGE
# WAITS 15s (BL-1336). The harness runs a multi-call message's hooks in one of two regimes (header
# THE RACE in `ai-dlc-recover-gate.sh`). CONCURRENT: each call's hook starts as its block finishes
# streaming, overlapping the earlier calls' hooks, and the message's lines land together at the end
# (graph transcript a367e62c, CC 2.1.304: in a 19-Agent-call message streamed about 7s apart, calls
# 1-17 expired the old 10s net and only 18 and 19 saw their own lines); at ~7s per streamed block
# 300s covers a message of about 43 calls. SERIAL: the hooks run one after another and the lines
# are written only after they return, so the waiting call never sees its own line. Each waiting
# call at the default writes a pending marker (`ai-dlc-gate-pending.sh`); a waiter that sees another
# live marker of its session keeps the 300s net, and one that has seen none after `_w` (15s, above
# the 11.1s longest landing on record) is SILENT exactly as at expiry. No marker can be written ->
# the whole net, as before. It stays under the harness ceiling: the settings template sets no
# hook timeout, and a `command` hook on PreToolUse defaults to 600s (code.claude.com hooks docs;
# 30s applies only to UserPromptSubmit, PreModelSwitch and PostModelSwitch), where a timed-out
# PreToolUse hook does not block the call. `ADVISOR_GATE_NET` (an integer 1..300) can only shorten
# it, and `_w` with it.
# AN INPUT WITH NO `tool_use_id` CAN NEVER BE SEEN, so at the default an owed call stands down at
# once rather than after the whole net (recover-gate does the same). `0` and `1` keep their own
# exit below: they judge the last scan, so a call with no id is still denied there.
# `0` AND `1` NEVER FAIL OPEN. `0` (no re-read) and `1` (2s) judge the LAST scan at their bound and
# deny if owed, as before; a fail-open expiry there would make a lower bound allow MORE. Per landing
# time of the incoming call's line: within 2s, both judge the same scan; later or never, `1` denies
# whenever the 2s scan is owed while the default denies only an owed SEEN scan or stands down. So
# `1` denies a superset of what the default denies, at any `ADVISOR_GATE_NET`.
_netcap=300
case "${ADVISOR_GATE_NET:-}" in
  ''|*[!0-9]*) : ;;
  *) if [ "$ADVISOR_GATE_NET" -ge 1 ] 2>/dev/null && [ "$ADVISOR_GATE_NET" -le 300 ] 2>/dev/null; then _netcap=$((10#$ADVISOR_GATE_NET)); fi ;;
esac
case "${ADVISOR_GATE_REREADS:-2}" in 0) _cap=0; _net=0 ;; 1) _cap=2; _net=0 ;; *) _cap=$_netcap; _net=1 ;; esac
if [ "$_net" = 1 ] && [ "$V" != allow ] && [ -z "$TUID" ]; then
  say "the hook input carries no tool_use_id, so the incoming call's own transcript line can never be seen ($JUDGED); its message may still hold an advisor attempt, so the gate is silent"
  exit 0
fi
# A tick is a `grep -F` of the call's id and forks no jq; the full scan re-runs only once the id is
# on disk, and the poll continues while that line is not yet parseable (SEEN still 0). `0` and `1`
# have no id to wait for and re-scan every tick. The net is counted in slept quarter seconds
# (`_rq`), because SECONDS ticks on wall-clock second boundaries and alone can cut the wait up to a
# second short; SECONDS bounds only a box so loaded that the sleeps themselves overrun.
# TEST-ONLY SEAM: AI_DLC_TEST_ADVISOR_GATE_NO_WALL=1 (the literal 1, nothing else) DROPS that SECONDS
# clause, so the wait ends on the slept-tick bound or the verdict alone and a fixture that drives the
# loop through its own `sleep` reaches a fixed tick however loaded the box is. It never widens `_cap`.
# Only fixtures set it; unset, the bounds, output and exit are unchanged.
# THE PENDING MARKER (header above; `ai-dlc-gate-pending.sh`), at the default only: the first tick
# writes this call's marker, every tick asks whether another gate call of this session is pending,
# and one sighting sets `_ovl=1` for good. `_ovl=0` ends the wait at `_w` (15s, clamped to `_cap`);
# `_ovl=1` keeps `_cap`. `0` and `1` never mark and never stand down at `_w`. The library missing:
# `_ovl` is set on the first tick, so the whole net is kept.
_ovl=1; _apm=1
if [ "$_net" = 1 ]; then
  _ovl=0; _apm=0
  _AI_DLC_GP="${BASH_SOURCE[0]:-$0}"; case "$_AI_DLC_GP" in */*) _AI_DLC_GP="${_AI_DLC_GP%/*}/ai-dlc-gate-pending.sh" ;; *) _AI_DLC_GP=./ai-dlc-gate-pending.sh ;; esac
  AI_DLC_GP_LOADED=""
  { [ -r "$_AI_DLC_GP" ] && . "$_AI_DLC_GP"; } 2>/dev/null
  if [ "$AI_DLC_GP_LOADED" != 1 ]; then
    pending_mark() { :; }; pending_clear() { :; }; pending_overlap() { return 0; }
  fi
fi
_w=15; [ "$_w" -le "$_cap" ] || _w="$_cap"
_t0=$SECONDS; _rq=0; _aw=1
case "${AI_DLC_TEST_ADVISOR_GATE_NO_WALL:-}" in 1) _aw=0 ;; esac
while [ "$V" != allow ] && [ "${SEEN:-0}" != 1 ] && [ "$_rq" -lt $((_cap * 4)) ] && { [ "$_ovl" = 1 ] || [ "$_rq" -lt $((_w * 4)) ]; } && { [ "$_aw" = 0 ] || [ $((SECONDS - _t0)) -le "$_cap" ]; }; do
  if [ "$_apm" = 0 ]; then _apm=1; pending_mark advisor "$SID" "$TUID"; fi
  if [ "$_rq" -lt 8 ]; then sleep 0.25; _rq=$((_rq + 1)); else sleep 1; _rq=$((_rq + 4)); fi
  if [ "$_net" = 1 ]; then
    [ "$_ovl" = 1 ] || { pending_overlap && _ovl=1; }
    _rn="$(grep -cF -- "$TUID" "$JUDGED" 2>/dev/null)" || _rn=0
    [ "${_rn:-0}" -gt 0 ] 2>/dev/null || continue
  fi
  STATE2="$(scan)" || STATE2="$STATE"
  STATE="$STATE2"
  judge
done
[ "$_net" = 1 ] && pending_clear
[ "$V" = allow ] && exit 0
if [ "$_net" = 1 ] && [ "${SEEN:-0}" != 1 ]; then
  if [ "$_ovl" = 1 ]; then _bound="${_cap}s safety net"; else _bound="${_w}s safety net (no other gate call of this session was pending)"; fi
  say "the incoming call's own transcript line did not land within the ${_bound} ($JUDGED); its message may still hold an advisor attempt, so the gate is silent"
  exit 0
fi

# warn <text>: the WARNING emission, `additionalContext` with no decision.
warn() {
  # PROVENANCE MARKER -- the library is a SIBLING in both layouts (core/hooks/, .claude/hooks/).
  # Fail-open: a hook that cannot mark its output still emits it.
  _AI_DLC_PROV="$(dirname "${BASH_SOURCE[0]}")/ai-dlc-context-provenance.sh"
  if [ -r "$_AI_DLC_PROV" ]; then . "$_AI_DLC_PROV"
  else ai_dlc_provenance_wrap() { printf %s "${3:-}"; }; fi
  ctx="$(ai_dlc_provenance_wrap ai-dlc-advisor-gate PreToolUse "$1")"
  jq -n --arg ctx "$ctx" '{hookSpecificOutput: {hookEventName: "PreToolUse", additionalContext: $ctx}}'
  exit 0
}

if [ "${GRANT:-none}" = on ] && [ "${LAST_RES:--}" = U ]; then
  warn "ai-dlc-advisor-gate: this ${KIND} is owed an advisor call (SKILL.md Rule 32), and this agent's most recent advisor result is an 'unavailable' error, so the harness has withdrawn the tool and the call is NOT blocked. A later successful advisor result re-arms the gate."
fi
case "$KIND" in
  push) _what="git push" ;; merge) _what="PR merge" ;; close) _what="gate close" ;;
  gatelog) _what="gate entry (gate-run.sh arms or Check 12 gate-log append)" ;; verdict) _what="verdict or repair-record write" ;; *) _what="$KIND" ;;
esac
# The teammate's own closing sentence; a lead's text ends without it.
_mate=""
if [ "$ROLE" = mate ]; then
  _mate=" For a teammate the consult is owed once per deliverable, before the write or --mark call that completes it, and this call is that one."
  [ "$ANCH" = 0 ] || _mate="${_mate} Consult now, put what it changes into the file, then make this call again. A consult made before your first edit since your last completed deliverable does not count."
fi
if [ "${GRANT:-none}" != on ]; then
  deny "ai-dlc-advisor-gate: DENIED -- call mcp__advisor__consult in a message of its own, read its answer, then retry the same command. This ${_what} is a SKILL.md Rule 32 touchpoint, and this agent has no built-in advisor grant but holds mcp__advisor__consult, with no consult since its last ${_what}. Each kind (push, PR merge, gate close, gate entry (gate-run.sh arms or Check 12 gate-log append), verdict or repair-record write) owes its own consult; one consult covers the next action of every kind. Any consult clears this, including one that errors. This is not a push or merge failure: do not record it as one.${_mate}"
fi
deny "ai-dlc-advisor-gate: DENIED -- call the advisor in a message of its own, read its answer, then retry the same command. This ${_what} is a SKILL.md Rule 32 touchpoint, and this agent holds the advisor tool with no advisor attempt since its last ${_what}. Each kind (push, PR merge, gate close, gate entry (gate-run.sh arms or Check 12 gate-log append), verdict or repair-record write) owes its own call; one call covers the next action of every kind. Any attempt clears this, including one that errors; if the advisor answers 'unavailable' the gate drops to a warning. This is not a push or merge failure: do not record it as one. This agent holds the built-in advisor tool, so call the built-in advisor tool itself; a call to mcp__advisor__consult does not clear this gate.${_mate}"
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
adg_main "$@"
