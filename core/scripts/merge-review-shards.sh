#!/usr/bin/env bash
# merge-review-shards.sh -- join a sharded gate-1 code review, or a sharded gate-2 QA
# validation, into the ONE review file Check 1 reads.
#
# USAGE
#   merge-review-shards.sh <shard-dir> --gate code-review|qa --out <review-file>
#   merge-review-shards.sh <shard-dir> --gate code-review|qa --check-shard <file>.md [--findings <n>]
#   merge-review-shards.sh --read-verdict <file> --gate code-review|qa
#   merge-review-shards.sh --sprint-dispatched <N>
#
#   --sprint-dispatched <N> exits 0 when any lead record `s<N>-*` carries a `dispatch:` key (read through
#   lead_record_get, so a record holding only partition-*, qa-era, run-era or run.* keys does not count), 1 when
#   none does, 2 on a usage or path error. Run from the lead checkout; dispatch-story.sh calls it to find a sprint's first dispatch.
#
#   --check-shard runs the merge's OWN per-shard check (one function, `check_shard`, which the
#   merge calls for every shard) over ONE shard, after the same manifest/map re-derivation and
#   cross-group read, so its ordinal range, CROSS_FIRST and part/cross role are the merge's. It
#   skips the shard-set staging: the key comes from the target's basename alone, and a target
#   outside <shard-dir> (`--mark`'s pre-write snapshot) is keyed the same way. It covers every
#   per-shard rule in SHARD GRAMMAR, VERDICT BACKING, the marker's count, (d)'s key check and the LEGACY rule
#   (SEAT-COMPLETE), and the content seal for a target inside <shard-dir> checked without
#   --findings (with --findings, the caller is --mark, which runs the seal itself). The owner-duplicate
#   check reads the owner's sibling only when that sibling ends in a marker whose `sha=` reads
#   sealed; otherwise it is skipped and the full merge is the backstop. NOT covered: set
#   completeness, the hand-over join, conservation and the Check 1 read-back.
#   `--findings <n>` holds the shard to n as its marker count (in place of any marker it carries,
#   and with (d) and the LEGACY rule not applied): the count `--mark` is about to write.
#   Where the full merge's first refusal is a per-shard refusal of that shard, --check-shard's
#   REFUSED line is byte-equal to it on the same input; a set-level refusal has no counterpart.
#   Owner-duplicate refusals are COLLECTED (OWNER TAILS): --check-shard prints every one its target
#   carries, then any later per-shard refusal of it, and exits 2 before SHARD-OK, so `--mark` (which
#   keys on the exit) never seals a shard carrying a duplicate.
#
#   Per gate:                 code-review                      qa
#     role file               code-reviewer.md                 qa.md
#     <shard-dir> basename    <idx>-code-review-<sha12>[-p<M>] <idx>-qa-validation-<sha12>[-p<M>]
#     <review-file> basename  <idx>-code-review[-p<M>].md      <idx>-qa-validation[-p<M>].md
#     worst-of order          BLOCKED > NEEDS_REWORK > APPROVED  NEEDS_REWORK > PASS
#     merged title            # Code Review: <idx> (merged...)   # QA Validation: <idx> (merged...)
#   Any other --gate is REFUSED.
#
#   <shard-dir> lives under `docs/reviews/s<N>/shards/`, written in the frozen dev worktree:
#   `.manifest` (by `partition-review-diff.sh --map ... --shard-dir`), one `<ordinal>.md` per
#   part, and the CROSS SHARDS (below). <sha12> is the first 12 characters of the manifest's
#   frozen sha.
#
# THE CROSS SHARDS. Two shapes, both accepted at ANY K, never mixed. The DISPATCHED shape is ONE
#   cross reviewer reading every part, writing `cross.md`. The GROUPED shape (the dispatch before
#   that, still merged) is one shard per row of `partition-document.sh --cross-groups <K>` (K =
#   the part count of the re-derived map), named `cross-<g>.md`, and `cross.md` iff that table has
#   exactly one row (G=1, i.e. K=2). The table is read from that one speller, never restated here.
#   A grouped set must be complete; a partial `cross-<g>` set, a `cross-<g>` the table does not
#   print, `cross.md` beside any `cross-<g>.md`, and `cross-<g>.md` when G=1 are each REFUSED.
#   Every reader below takes the DELIVERED shape (`cross_shape`): a lone `cross.md` is the one
#   cross key, its execution owner and the owner of every cross finding, and the title counts it
#   as one shard.
#   THE OWNER RULE. The groups overlap, so each cross finding citing two or more parts has one
#   owner, the shard `partition-document.sh --cross-owner <K> <cited ordinals>` names (`cross`
#   when the set delivered one cross shard). A cross reviewer reads the WHOLE diff and may cite
#   any part, so a finding outside
#   its owner's shard is accepted, and REFUSED only when the owner's shard carries a finding
#   citing the IDENTICAL set -- the one case the two are the same finding.
#   THE FIRST CROSS SHARD (`cross` when one was delivered, else `cross-1`) is the EXECUTION owner: it alone
#   runs in the frozen worktree, which nothing else may mutate -- the one canonical suite run and
#   every handed-over replay -- and under --gate qa it alone carries the per-AC table and the
#   deferred record. Every other cross shard executes nothing and reports interaction findings
#   only. The mutation-RED replays are NOT the execution owner's: under BOTH gates each part
#   shard replays the ones anchored in its part, in its own detached worktree at the frozen sha,
#   and hands over (HAND-OVERS below) only an AC that worktree cannot bring to a GREEN baseline.
#   A hand-over is defined by that failure, so a per-group copy of the worktree would only repeat
#   it; the execution owner runs it in the frozen worktree, and that residue stays on one agent.
#   SEAT-COMPLETE. A shard dispatched under the early-write brief ends, as its LAST NON-BLANK
#   line, in `seat-complete: <step> <seat> <shard> key=<k> sha=<hex> findings=<n>`, written once
#   as its final write by `wait-for-deliverable.sh --mark`. <shard> and <k> are the shard's own KEY,
#   its basename without `.md` (`03`, `cross`, `cross-2`). A marker carrying `key=` is held to it:
#   exactly one `key=`, and both <k> and <shard> equal the file's key under ordinal normalisation,
#   else REFUSED ("re-dispatch the reviewer for that shard"). THE LEGACY RULE: a marker WITHOUT
#   `key=` is accepted only when the frozen tree predates the key= engine -- the manifest's sha,
#   read in the manifest's worktree (`git --no-replace-objects`, `rev-parse --verify` first) at
#   `scripts/ai-dlc/wait-for-deliverable.sh` then `core/scripts/wait-for-deliverable.sh`, is present
#   and does NOT carry the line `# MARK-KEY-WRITER v1`. Then stdout carries
#       LEGACY: <file> accepted without key= only because reviewed sha <full sha> predates the key= engine
#   The sentinel present, the commit unreadable, or the file in neither layout is REFUSED, never
#   acquitted. A shard ending in no marker at all is not held to (d) or the legacy rule, but the
#   engine at the frozen sha is still read for it: the sentinel present takes the NON-legacy seal
#   below (a row required), so stripping every marker from a set does not reopen the legacy window.
#   THE CONTENT SEAL. Every shard is passed to the sibling `content-seal.sh --review-shard <file>`,
#   with `--legacy` unless its marker carries `key=`. Exit 0 is accepted; exit 3 (no seal row) is
#   accepted only under `--legacy`; exit 1 is REFUSED with its text; exit 4 (`SEAL-UNAVAILABLE`: jq
#   absent, the shard not placeable in a git worktree, a ledger that does not parse) is REFUSED
#   `[owner: lead]` naming the environment, never a re-dispatch; any other exit is REFUSED.
#   So a key= shard with no seal row is refused, and a legacy or unmarked shard is still compared
#   wherever a row exists. Its limit: a legacy shard, or an unmarked one whose frozen sha's engine
#   lacks the sentinel or cannot be read, with NO row is merged unsealed.
#   If ANY shard in the directory ends in that line, every shard must,
#   and one that does not is REFUSED as unfinished; a marker whose `findings=<n>` differs from
#   the findings parsed in its shard is REFUSED as truncated. Keyed on the
#   marker's presence in the directory, as merge-adversarial-shards.sh keys it: a directory whose
#   shards predate the brief carries no marker anywhere and merges as before. Its limit: a set in
#   which NO shard has finished carries no marker either, so this is the belt and
#   `wait-for-deliverable.sh --complete` at the join is the braces. The marker line is dropped
#   from the merged body. The seal reader --check-shard uses (has_marker, content_hash, seal_body,
#   seal_of) is a COPY of wait-for-deliverable.sh's, which executes on load and cannot be sourced;
#   the copies are byte-identical to it today, and that duplication is owed a fixture byte-compare.
#
# VERDICT BACKING. A shard's verdict must be backed by its OWN findings, read off the merge's own
#   --gate (never inferred from the path). It is a per-shard rule inside check_shard(), so the merge,
#   --check-shard and `--mark` (through --check-shard --findings) all apply it:
#     THE SEVERITY BOUNDARY (qa). The judging rule is lifted from the CURRENT qa.md, but WHETHER a
#       shard is held to it is read off a record the shard did not write: qa.md as installed at the
#       manifest's frozen sha, read in the manifest's worktree (`git --no-replace-objects show
#       <sha>:.claude/team-roles/qa.md`, then `core/team-roles/qa.md`), run through the same
#       container lift. No container there: the shard is held to COUNT-ONLY, stdout carries
#           LEGACY: <shard> held to the count-only QA rule only because the frozen sha <sha>'s <path> declares no severity containers
#       and the merge goes on (exit 0 when nothing else refuses). Any container there, or that qa.md
#       UNREADABLE (no commit, or the file in neither layout): the severity rule applies -- an
#       unreadable record never acquits, as the key= rule's unreadable engine never does. The merge
#       and --check-shard (and so --mark) re-derive the manifest and apply it; --check-serial reads
#       no manifest and applies no severity rule.
#     SEVERITY MODE (code-review always; qa when qa.md's template declares the three containers)
#       NEEDS_REWORK, and under code-review BLOCKED, needs at least one `#### ` finding under the
#       Critical or Important container; APPROVED or PASS carries NO finding under Critical
#       (Important under it is allowed). A `#### ` under `## Findings` with no `### ` container
#       above it in that section is REFUSED, under both gates, as unclassed.
#     COUNT-ONLY MODE (qa, when qa.md's template declares NO container: the qa.md a consumer has
#       installed until the reconcile merge delivers the template)
#       NEEDS_REWORK needs at least one `#### ` finding under `## Findings`, in any container or
#       none; PASS has no condition. stdout carries, once, before any other line,
#           LEGACY: <qa.md path> declares no severity containers; QA verdict backing is count-only
#   The container names are LIFTED, by ONE function for both gates, from the role file's `## Findings`
#   template after its first `## Verdict` -- the first word of each `### ` heading, matched
#   case-insensitively by prefix -- never retyped. code-reviewer.md must declare exactly three; qa.md
#   exactly three or none; any other count is REFUSED. A NEEDS_REWORK/BLOCKED refusal names both
#   exits, owner first: set the gate's best verdict and let the owning shard carry the finding,
#   otherwise file the finding here with a parts set this shard may own; in severity mode it also
#   names the one-edit remedy, moving a finding the shard already carries under Critical or Important.
#   An APPROVED/PASS-with-Critical refusal names both: downgrade the finding with evidence, or set
#   NEEDS_REWORK. Each takes `[owner: <key>]`, the shard's own.
#
# FAIL ROWS (--gate qa, set-level, in the merge; --check-shard has no set to read, and --check-serial
#   applies them to its one file). The per-AC
#   table is the first cross shard's Acceptance Criteria section (a `## ` or `### ` heading whose
#   text begins with "Acceptance Criteria", case-insensitively -- the grammar the section count above
#   uses -- to the next `## ` or `### ` heading), read outside fences. Its result column is
#   the one whose header cell reads `Result` or `Verdict` (case-insensitive, trimmed, `*` stripped),
#   its AC column the one headed `AC`, else the first; a table with no such result column is not
#   read. A data row FAILS when its result cell, trimmed with `*` and backticks stripped, begins with
#   `FAIL` or `FAILED` (case-insensitive) followed by a non-letter or nothing: `FAIL`, `**FAIL**`,
#   `FAILED` and `FAIL (no RED)` do, a FAIL in any other column does not. The row's AC id is the
#   leading token (`[A-Za-z0-9][A-Za-z0-9._-]*`) of its AC cell, `*` and backticks stripped.
#   A finding NAMES the AC when the id appears with no letter, digit or `.` beside it (`AC-4.1` does
#   not name `AC-4`), on any line of the finding but its `parts:`, `handover:` and `handover-run:`
#   lines.
#   For each FAIL row, two refusals, each `[owner: <the first cross shard>]` and each naming the
#   correct-the-row exit beside its own:
#     the merged verdict (after any forced NEEDS_REWORK) is not NEEDS_REWORK -> REFUSED: set
#       NEEDS_REWORK with a backing finding naming the AC;
#     no `#### ` finding of ANY shard names the AC id as a whole token, in its heading or its body
#       (`AC1` is not named by `AC10`), outside fences -> REFUSED as an orphan FAIL row. Its remedy is
#       satisfiable under the owner rule: the finding goes in the shard that owns its cause -- a part
#       shard under its own ordinal, a cross shard under a set it owns, or the owning group's shard
#       names the AC in the finding it already carries.
#
# CHECK-SERIAL. `merge-review-shards.sh --check-serial <file> --gate code-review|qa` runs, over ONE
#   serial review or validation file, the merge's own Check 1 read-back (check1_read: the derived
#   pattern, the value read the Check 1 way) under gate 3's count policy, no stricter: at least one
#   match, every match reading the SAME value (two matches reading one value are one verdict), and
#   that value a member of the gate's lifted verdict set. So `Verdict: PASS (all ACs)` and `PASS.`
#   under `## Verdict` pass; `PASS-pending`, no match, and two different values are refused. Under
#   --gate qa it then applies the FAIL ROWS rules to the file's own table, verdict and findings. It
#   does NOT apply VERDICT BACKING (a per-shard rule). stdout `SERIAL-OK: <file> verdict=<v>`, exit
#   0; else one `REFUSED: ... [owner: serial]` line, exit 2 -- the serial seat's own file, fixed and
#   checked again. It reads no shard directory and no manifest. The MERGE keeps its stricter count:
#   the assembled file carries exactly one match.
#
# READ-VERDICT. `merge-review-shards.sh --read-verdict <file> --gate code-review|qa` is a READ, not a seat
#   check: the same check1_read and the same lifted verdict set as --check-serial, over ONE review file,
#   serial or merged, and nothing else. At least one match of Check 1's pattern, every match reading the
#   SAME value, and that value a member of the gate's lifted set: stdout `VERDICT: <file> verdict=<v>`,
#   exit 0. Otherwise one `REFUSED: ... [owner: serial]` line, exit 2. It applies NO advisor line, FAIL
#   ROWS, canonical-run, Class or backing rule (those bind the seat's own file, and a merged review
#   carries one advisor line per shard, which --check-serial refuses), and it writes nothing. Its caller
#   is gate-transition.sh's gate-2 Rule A, reading the latest gate-1 re-review's verdict.
# NEXT-GATE3. `merge-review-shards.sh --next-gate3 <N>` prints, for every story of sprint <N> whose gates 1 and 2 have
#   both passed, the gate-3 command the lead runs next, derived from the plan and review files only (no stored state):
#       next: scripts/ai-dlc/gate-transition.sh <idx> 3 [--pass <K+1>] -C <worktree> --base <base> --sprint <N> --story-file <path> --transcript-dir <transcript dir>
#   A story is one `<idx>-g2-p<M>.plan` under `<root>/_bmad-output/implementation-artifacts/s<N>/gate-transition/`. The
#   QA file of its newest gate-2 plan (the highest M, as a number), `docs/reviews/s<N>/<idx>-qa-validation[-p<M>].md` (the
#   plan's worktree first, else the root), reads PASS by Check 1's read (check1_read: at least one match, one distinct
#   value). A GATE2-SKIP pass (`gate: skip`) dispatched no seat and has no QA file, so it names nothing here: its plan
#   carries its own next: gate-3 line.
#   Its newest gate-1 plan, under exactly one of gate-transition.sh g1_scan's index forms, is a `gate: skip` plan
#   (GATE1-SKIP), or reads `gate: 1` with its review file `<form>-code-review[-p<P>].md` read APPROVED the same way.
#   A newest g3 plan (pass K) whose sha both those plans' shas are ancestors of (or equal to), in the root's git,
#   means gate 3 already ran there: nothing. An older one adds `--pass <K+1>`. Every unreadable value (a missing file,
#   line or sha, an ancestry git cannot answer) prints nothing for that story. The same lines follow the `MERGED:`
#   and `SERIAL-OK:` success lines, for the sprint the review path files under, and gate-transition.sh close prints
#   them after a successful close; a failure there never changes the caller's exit or its other output. It asks no freeze:
#   gate 3 asks it (FREEZE-STORY) and may refuse a printed line.
# PERSIST-START. The merge (`<shard-dir> --gate ... --out <file>`), `--check-serial` and `--next-gate3 <N>` accept
#   `--transcript-dir <dir>`; only the lead's call carries it, and without it every line and exit above is unchanged. After
#   MERGED:, UNCHANGED: or SERIAL-OK: it reads the story's newest gate-1 and gate-2 plans (the NEXT-GATE3 index forms),
#   each a `gate: skip` plan or a review file present (the gate-2 plan's `worktree:` first, else the root):
#     PERSIST-DEFERRED: <idx> waiting for <gate>   one gate's record is absent: no commit, no start.
#     PERSIST-REFUSED: <reason>                    a review file only under the root, a change in the worktree that is
#                                                  no record under docs/reviews/s<N>/ (a *.draft or merge temp is not
#                                                  counted), a directory (a nested repository), a symlink or collectable
#                                                  file, an index.lock, or a failed
#                                                  commit (the consumer's commit hooks run; the index is restored). The
#                                                  `next:` lines print and gate 3 does not start.
#     PERSIST-DEFERRED: <idx> waiting for qa (gate-1 pass <K> reviewed <sha1>, past the gate-2 pin <pin> with a change
#                       outside the sprint records: re-pin gate 2 at <sha1>, gate-transition.sh <idx> 2 --pass <K2+1> ...)
#                                                  also when the newest gate-1 plan's sha strictly descends from the
#                                                  gate-2 plan's sha and pin..<sha1> changes a path outside fz_accepted's
#                                                  records (a records-only gate-1 re-run does not defer): QA re-runs at
#                                                  that sha first, through the gate-2 re-pin the line names.
#     PERSIST-REFUSED: FREEZE-VOID: <reason> (the gate-2 plan <plan> pins <sha>)
#                                                  after every reason above, committing or not: the frozen worktree's
#                                                  HEAD is not the gate-2 plan's `sha:` and not a chain past it whose
#                                                  one diff changes only fz_accepted's records and the plan's
#                                                  `story-file:` outside its Acceptance Criteria section and
#                                                  `deferred_acs` (fz_story) and the paths gate 3's Check 7 reads (the
#                                                  FREEZE-CHECK reasons) and comment-only edits (COMMENT-ONLY), or the QA record carries a column-0
#                                                  `reviewed-sha:` whose first value is neither that sha nor a full sha
#                                                  descending from it, in HEAD's history, past it only by fz_accepted's
#                                                  records and comment-only edits (ps_qa_sha). Nothing is committed, gate 3
#                                                  does not start, and this story's own `next:` line is not printed: the
#                                                  cure is a gate-2 re-pin at the next pass (implementation.md).
#     PERSISTED: <idx> sha=<new> parent=<HEAD before the commit> paths=<n>
#                                                  `git add` and `git commit --only` of the record paths in the frozen worktree.
#   Before that commit it reads gate-checkpoint.sh `busy`: a marker whose nonce one of this story's g3 plans carries
#   prints GATE3-QUEUED: <idx> (gate <nonce> in flight, OPEN|LEFT), and an unreadable ledger (or `OPEN unknown`)
#   GATE3-QUEUED: <idx> (the gate ledger is unreadable); either commits nothing, starts nothing, and the `next:` lines follow.
#   Nothing to commit continues. Then, when this story has a NEXT-GATE3 line and gate-checkpoint.sh `busy` names no OPEN
#   or LEFT marker, it takes the lock file `gate3-start.lock` in the ledger directory (`ledger-dir`), runs the line
#   from the root with `--transcript-dir` and prints GATE3-STARTED: <idx> or GATE3-REFUSED: <idx> rc=<n>, then the
#   gate-transition.sh output. Its argv is next_gate3's own values, never the printed line re-split, so a path holding a
#   space stays one argument. GATE3-QUEUED: <idx> (...) names a gate in flight (OPEN or LEFT, with its nonce) or a start
#   in progress. Every other story's `next:` line follows, and this story's own line too unless it started or its freeze is
#   void. A gate-3 run
#   begun by hand is not covered by the lock. Every line is output
#   only: exits are unchanged. `--next-gate3 <N> --transcript-dir <dir>` starts the first line the same way (gate-transition.sh close).
# FREEZE-CHECK. `--freeze-check <worktree> <pinned sha>`: exit 0 `FREEZE-HELD` when the worktree's HEAD is the pinned sha (decided
#   before the project root is resolved, so no root is needed), or
#   `FREEZE-HELD records-only <HEAD>` when the pinned sha is an ancestor of HEAD and ONE `git diff --raw` pinned..HEAD
#   (any number of commits) changes only fz_accepted's records of the story's sprint <N> (regular, non-collectable files
#   under docs/reviews/s<N>/, test-results/s<N>/ or test-results/s<N>-<name>/, a flat test-results/s<N>-<name>, a
#   sprint-status.yaml, the dev deliverable dev-<idx>.md, a gate repair record <artifact>-repair-p<K>.md, the root
#   dev-report.md; fz_accepted lists them), plus, read from the gate-2 plans that name this worktree at the pinned sha
#   when they all agree, their `story-file:` outside its Acceptance Criteria section and `deferred_acs` (fz_story) and
#   their story's flat dev-s<N>-<idx>.md and every path gate 3's Check 7 reads at HEAD (a regular file or deletion, never
#   carry-over-backlog.md; the list is `validate-gate3-tables.sh 7-reads`, check 7's own code), and comment-only edits
#   (COMMENT-ONLY), the persist's set: <N> is the one s<N> whose
#   gate-transition plans' `worktree:` (resolved from the root) is this worktree, none or two is FREEZE-VOID. Otherwise exit 1
#   `FREEZE-VOID: <reason>`, naming the first path outside the set or the failed condition. Usage errors exit 2.
# COMMENT-ONLY. For every reader of the freeze, a changed path nothing else admits holds when it is modified, a regular file of
#   unchanged mode, and only its comments differ (fz_comment):
#     .py          `python3 -I` tokenize finds each side's comments; with their characters cut out, the rest is byte-equal
#                  (nothing is stripped, so a blank added before a new comment is a change). A tokenize error or no python3 is VOID.
#     .sh, .bash   each side passes `bash -n` with nothing on stderr; the line counts are equal and each differing line is equal
#                  before its first word-starting `#`; each side wrapped as the body of a function passes `bash -n` the same way;
#                  then a bare bash defines that function, never calls it, and the two `declare -f` texts are equal and non-empty.
#     any other    VOID.
#   A changed comment that carries a directive on either side is VOID (FZ_DIRECTIVES: `#!`, a coding line, noqa, type:, pragma,
#   pylint, mypy, pyright, ty: ignore, pyre-, pyrefly, ruff, yapf, autopep8, fmt:, isort, cython:, nosec, nosemgrep,
#   shellcheck), and so is any change inside a `# ///` block.
#   RESIDUAL: a program that reads comment text, its own (a help printer or a list over "$0") or another file's, can behave
#   differently after an edit admitted here.
# FREEZE-STORY. `--freeze-story <N> <story-index> <worktree>` is the question gate 3 asks before its first arm (gate-transition.sh):
#   the persist's own freeze (ps_freeze over mrs_story_plans), read-only. It commits, writes and starts nothing. The gate-2 plan is
#   the highest pass across the story's index forms; on a tie the plan whose sha descends from the other's, else the form
#   <story-index> spells. The QA file is that plan's pass, under the plan's own form (the worktree, then the root), then the other
#   forms (the same order). First line and exit:
#     FREEZE-HELD: <idx> (...)                                   0
#     FREEZE-VOID: <reason> (the gate-2 plan <plan> pins <sha>)  1  also when <worktree> is not that plan's (compared physically)
#     FREEZE-DEFERRED: <reason>                                  1  the PERSIST-START gate-1 reason, or <idx> waiting for qa: the plan is
#                                                                   no `gate: skip` plan and its QA file is under no form in either tree
#     FREEZE-UNPINNED: no gate-2 plan for <idx> in sprint <N>    3
#     REFUSED: ...                                               2  usage, or it could not run
#   On 1 the second line is the remedy: `repin: gate-transition.sh <idx> 2 --pass <K+1> ...`, opened by `first copy <found file> to
#   <path>, then` when gate 2 would not find that QA file (it reads the plan's own form alone, in its -C worktree or the root); or,
#   waiting for qa, `remedy: ...` naming the QA dispatch and the copy of a record filed under another name. Gate-1 plans under more than one index form skip the
#   gate-1 question alone, with a `note:` line; the persist refuses them.
#   THE LEAD'S RE-RUN. `--check-serial <file> --gate qa [--story <f>] --lead-range <seat base> <go-signal>` is the
#   same check run by the lead on its own inputs (implementation.md, "The lead re-runs a serial QA's check"), so a
#   seat's SERIAL-OK binds nothing it chose. The base is the `dispatch:` line of the story's LEAD RECORD,
#   `<git common dir>/ai-dlc/stories/s<N>-<story-index>` (<story-index> by rec_idx_ok: any index the lead dispatches
#   under, letters and slugs included, never `/`, `.` or a leading `-`; one file per story, plain `key: value` lines; path and format live in
#   lead_record_path / lead_record_put / lead_record_get, dispatch-story.sh appends worktree:/deliverable: lines and
#   validate-held-stories.sh reads the files directly), named from the review's own verified
#   slot and index and written once at dev dispatch by `--record-dispatch s<N>-<story-index> <sha>` (a second call
#   keeps the first value, `RECORD-KEPT:`). With a record, <seat base> is never read. With none (a story dispatched
#   before the record existed, or a missed write), stdout carries exactly one
#       LEGACY-UNRECORDED: s<N>-<idx> has no dispatch record at <path>; checked over the seat base <b> as 0.994.0 did ...
#   and the check runs over <seat base> as the seat's own --range run does, STORY-BIND included. REFUSED, [owner:
#   serial]: a go-signal sha that does not descend from the record's dispatch sha, a review path whose PHYSICAL directory is not exactly
#   <its repository>/docs/reviews/s<N>/ with <N> read from the directory as spelled (a relative `./<file>` spells no
#   slot, and a symlink spelling another sprint's slot differs from its target). THE REVIEWED SHA: when qa.md AT
#   THE BASE prescribes the serial line (RSHA_SENTINEL), the file carries exactly one column-0 `reviewed-sha:` outside
#   fences (parse_shard's reader) whose whole value is the go-signal sha; otherwise stdout carries
#       LEGACY: reviewed-sha not checked: <qa.md read> prescribes no column-0 `reviewed-sha: <full go-signal sha>` line
#   Under --range and --lead-range alike, qa.md is read at the BASE (tracked, `.claude/team-roles/` then
#   `core/team-roles/`, else on disk), never at the frozen sha and never off the working tree when the base tracks it,
#   so a commit inside the range cannot move the rule the review is held to.
#
# CANONICAL RUN (--gate qa only; the merge over CROSS_FIRST's file, the execution owner's, and
#   --check-serial over its one file). Read only when the verdict (merged after any forced
#   NEEDS_REWORK, or the serial file's) is PASS: a NEEDS_REWORK with no counts is a legitimate early
#   REJECT, decided before any canonical run. Labels are record-only-diff.sh's LABEL grammar
#   (column 0 or after one `- `/`* ` bullet, outside fences, the first one read):
#       Canonical run: <invocation and working directory>
#       Canonical result: <the run's summary line, with counts>
#   REFUSED, [owner: <CROSS_FIRST>] in the merge and [owner: serial] in --check-serial: a PASS with no
#   `Canonical run:` line; a run whose invocation narrows the collection (record-only-diff.sh
#   RUN-FILTER: `-k` in every spelling, `--deselect`, `-t`, `-run`, `--ignore`, `--lf`, `-x --ff`, a
#   file, node-id or test-file-suffix argument to any runner, an argument after `--`, and a `-m`
#   marker or path argument the project's `docs/coding-conventions.md` does not declare canonical;
#   with no conventions file `-m` is accepted and a path refused); no `Canonical result:` line; a
#   result carrying no `<n> passed|failed|collected|error(s)` count, or reading `not finished`, `in
#   progress` or `still running`. Counts on any other line (a RED replay, a part's targeted run) are
#   not read.
#   THE DECLARED WRAPPER. A wrapper the conventions declare (record-only-diff.sh DECLARED WRAPPER: a
#   backticked `<program> <options> -- <pytest args>` span) is a run when the run passes it only declared
#   options, matched exactly, and a bare `--`; its payload after `--` is held to RUN-FILTER as
#   `python -m pytest <payload>` is. With no conventions file, or no declaration, a wrapper is refused in
#   both RUN-SHAPE and RUN-FILTER as before. The one language reaches every RUN-SHAPE and RUN-FILTER call
#   here (canon_gate, run_bind, and the --record-run pre-check, which is RUN-FILTER only). RESIDUAL: the wrapper's `--cwd`/`--python` can relocate the run to
#   another checkout or interpreter, as a plain run's absolute path into another checkout already can, and
#   `--cwd <repo>/<subdir>` narrows the collection to a subdirectory, as `--record-run --dir <subdir>` already can
#   (its recorded .dir is not checked by run_bind).
#   THE EXEMPTION. A `Canonical run:` value that is not a run (record-only-diff.sh RUN-SHAPE, given
#   the conventions file so its declared canonical command counts as a runner) is a no-run claim, however it is spelled (`none,
#   <reason>`, `N/A`, `TBD`, empty). It is accepted, with no result line, only when
#   `record-only-diff.sh paths <story> <base> <frozen>` exits 0: the record-only partition,
#   decided over the WHOLE story on every pass. <story> is
#   `--story <f>` (repo-relative). In the merge <base> <frozen> is the manifest's base and sha, read
#   in the manifest's worktree; the gate-2 partition's base is gate 1's base on every pass, so that
#   range is the whole story, and the merge refuses `--range`. In --check-serial the seat passes
#   `--range <b> <f>` (no manifest exists), read in the serial file's own repository, and <b> is held
#   to a gate-1 base's shape: an ancestor of <f>, at which the story is absent or carries no
#   `Full-collection run:` line, is not `review` or `done`, and was never `review` or `done` in <b>'s
#   history (record-only-diff.sh STORY-BASE: the status history discriminates); the
#   seat passes <f> as story-base's third operand, so a story that is no file at <b> or at <f> (a typo,
#   a directory, a path inside .git/) is UNEVALUABLE and REFUSED rather than read as absent. A
#   claimed exemption with no --story or no range is REFUSED; a bare `none` is REFUSED.
#   THE WAIVER. After every STORY-BIND check below and before `paths`, `record-only-diff.sh waiver <story> <base>
#   <value>` decides `none, <AC-id> waives it`: exit 0 (the story AT <base>, never at <frozen>, carries
#   `- **<AC-id>** waives the canonical run` under `## Canonical-run waivers`) accepts with no result line, 1 falls
#   through to `paths`, any other exit REFUSES. It is honoured only over a LEAD-WRITTEN base: the merge's base when the
#   lead's partition record named it, or --lead-range over a recorded dispatch. Under a seat's --range, an unrecorded
#   --lead-range or an unrecorded merge, a value the test reads WAIVED is REFUSED naming --record-dispatch (serial) or
#   --record-partition (merge).
#   `--story` must be the story file sprint-status lists at the frozen sha, and its basename must
#   carry the review's index (`story-<idx>.md`, or `story-<idx>-<slug>.md` whose slug does not open
#   with a digit, so index `1` never names `story-1-2-y.md`) OR the view's row naming it at the frozen
#   sha must be keyed under that index (THE ROW STEM RULE, BL-956: the key with the REVIEW's sprint
#   stripped from the slot after `story-` only, sprint-status.sh stem-names, is `story-<idx>`, so
#   `6-qa-validation.md` binds `story-1-6-<slug>.md` under row `story-<N>-6`, and `story-3-3` in sprint 3
#   names index 3), else STORY-BIND REFUSES. The one-story and history checks below count an entry under
#   the index by the same two rules (stem_rows); and on the no-run exemption claim, when --story binds by
#   the row alone, the history check holds --story's pairs to the index from --base to frozen (every row a
#   version of the view in that window pairs with --story's basename must be keyed under the index), so a
#   range that re-keys the view cannot bind another story's file, and read its waiver, under this index,
#   while a re-key the lead made in planning, before --base, binds. THE DECLARED-ROW RULE (BL-1258) is the fallback
#   when both fail, for a --story named `story-<idx>-<slug>.md` whose slug opens with a digit (review 4-1, story
#   `story-4-1-903b-<slug>.md`, row `story-<N>-10`): it binds when (F2) the one row naming --story at the frozen sha
#   declares it by `file:` (a key-only row resolving through its key binds nothing), (F3) that row's key names no other
#   reading of the name (each leading run of its components after `story-` that idx_ok accepts, `4`, `4-1-903b`, by
#   stem_rows), so `story-2-1` never binds `story-2-1-y.md` to index 2, (F4) the key's slot after `story-` is the review's
#   sprint, and (F5) no other entry of the view at <base> or <frozen> names a file `story-<idx>.md` or `story-<idx>-*.md`
#   of ANY slug, or is keyed under the index; no --base, no fallback. Each failure refuses with the index refusal's
#   text, then the row and the condition that failed. The review's
#   <idx> is `-`-joined components, each digits with at most one trailing lower-case letter (`1-1`,
#   `2-3a`), so a review named for a slug (`1-1-z-qa-validation.md`) carries no index; or a letter-led index (`B1`,
#   `B-1`, `DASH`), any text with no `/`, `.` or whitespace, bound the same way: the index is compared with --story's
#   basename and the view's entries LITERALLY (no pattern is built from it), so an index the view lists under no story
#   is REFUSED by the row and basename checks. Empty and a leading `-` carry no index. And --story must
#   be the ONLY story under that index: every entry of the implementation view at <base> and at
#   <frozen> (`sprint-status.sh list-stories --ref`) whose declared `file:` or resolved file passes the
#   same index rule is REFUSED unless it IS --story, WHATEVER its status; and a view that gives no
#   answer at either ref (absent, no `sprint:`, a `stories:` block that is not ok) is REFUSED, never
#   read as "nothing listed". A range that adds a fresh story under the index, and lists it under
#   another key or by repointing the row's `file:`, still has the real story named at <base>; a base
#   one record-only commit made by deleting the view, stripping the row's status, naming the story
#   twice or renaming its file (the row keeps its `file:`) is refused the same way. And every `file:`
#   value that a commit of the implementation view added or removed between the commit that created
#   --story's directory and <frozen> (`sprint-status.sh view-history`, which owns the view's path and
#   grammar) refuses when it is under the index, in this sprint and not --story, so a base whose row
#   was deleted or repointed off the index still has the real story named in the view's history; a
#   history that cannot be read is REFUSED, and a key-only row (no `file:`) is not seen. When --story bound by THE
#   DECLARED-ROW RULE, the history reads under it too: a version of the view from --base to frozen pairing --story's
#   basename with a key passes when that key meets F3 and F4, and a `file:` value of another basename under the index
#   by any slug (`story-<idx>-*.md`, a digit-led slug included) refuses. The one-story check is unchanged by the rule,
#   whose F5 already reads both ends. THE SPRINT is the review's own:
#   <N> of its lead-assigned slot `docs/reviews/s<N>/` (qa.md; in the merge, the shard directory's
#   `docs/reviews/s<N>/shards/` parent), and a claimed exemption on a review path carrying no `s<N>` is REFUSED. The
#   view's `sprint:` must read <N> at <base> and at <frozen>, and --story must sit in stories_dir(<N>), so a seat
#   that rolls the view to another sprint cannot move the directory the walk starts from. That walk starts at
#   stories_dir(<N>)'s creation, chosen by ancestry and refused when ambiguous, and refuses a shallow repository; at
#   that creation commit only, a `file:` value its parent's view (an earlier sprint) resolves into that sprint's own
#   stories directory (sprint-status.sh resolve_story_file) is the earlier sprint's story retired by the roll and is
#   not named. Replace objects and grafts are ignored by every git call that reads it, sprint-status.sh is called
#   with the seat's AI_DLC_SPRINT_STATUS_SCHEMA and AI_DLC_PROJECT_ROOT unset (so it reads the schema its own install
#   ships), the merge unsets git's GIT_DIR and GIT_WORK_TREE family at entry, and --check-serial reads <N> from the
#   review's logical directory, so a relative review path names its slot. A slot is named exactly `s<N>`, `s` then
#   digits and nothing else (`s2x`, `s2.Ab12` carry no sprint). Measured on
#   the reference consumer's 109 bound QA reviews (s317-s320), each driven as a none claim with its
#   bound story: 0 STORY-BIND refusals at every recorded, recovered or derived gate-1 base, the same
#   109 verdicts as the binding before this rule.
#   LEGACY. The merge holds a set to this rule only when qa.md AS INSTALLED at the manifest's frozen
#   sha (`.claude/team-roles/qa.md`, then `core/team-roles/qa.md`, read in the manifest's worktree),
#   or, when neither is TRACKED there, the on-disk copy in that worktree (the one QA read), carries
#   the phrase in CANON_SENTINEL; installed without it, stdout carries
#       LEGACY: canonical-run lines not checked: <path> prescribes no column-0 `Canonical run:` label
#   and the rule is skipped. Neither tracked nor on disk is held to the rule, and each refusal names
#   both paths tried. --check-serial reads no manifest and keys on the qa.md it already reads
#   (ROLE_MD), the same way, except that ROLE_MD lives under a root the environment may name
#   (AI_DLC_PROJECT_ROOT, CLAUDE_PROJECT_DIR), so it can hold the rule but never skip it: LEGACY also
#   needs the review's own repository (its git toplevel) to carry a qa.md, read at the range's base as THE LEAD'S
#   RE-RUN reads it (on disk when no range is given), either layout, that lacks the phrase; one carrying it, or none,
#   holds the rule and every refusal says why. Under --lead-range with qa.md a tracked blob at the dispatch base, that
#   blob alone decides, as the merge decides from qa.md at its sha; sr_era is the one decision, shared with THE RUN
#   RECORD's era.
#   OVERRIDES. A consumer `overrides/` entry shadowing qa.md's `Validation Checklist` (the section
#   holding the sentinel) is not composed here: no existing program composes a role file with its
#   overrides. After the pull the rule holds while QA reads the override's checklist, so the
#   reconcile's HARD-OVERRIDE-DRIFT-SECTION adjudication adopts the two `Canonical run` lines into
#   the override; until it does, the first PASS refuses with a message naming that fix.
#   STORY-BIND ON THE RUN BRANCH. The index rule and the view-row rule above also hold a `Canonical run:` that IS a
#   run, whenever --story and a frozen sha are given (the merge always has its manifest's sha), so a run claim never
#   carries another story's --story. THE DECLARED-ROW RULE holds there too, F5 included, and refuses a run claim given
#   no --base. The one-story, history and record-only rules stay the exemption's own.
#   THE PARTITION RECORD. `--record-partition <qa shard-dir>`, run by the lead right after the gate-2 partition and
#   before any QA is dispatched, writes the story's `partition-base`, `partition-sha` (the manifest's) and `qa-era`
#   (`held` when qa.md as installed AT THE BASE, tracked first, else on disk in the manifest's worktree at that moment,
#   carries CANON_SENTINEL or is unreadable; else `legacy`) as `key: value` lines in the lead's story record,
#   `<git common dir>/ai-dlc/stories/s<N>-<idx>` (lead_record_path), named by the shard directory's physical
#   `docs/reviews/s<N>/shards/` parent and its <idx>. Each key carries the shard directory's basename
#   (`partition-sha.<idx>-qa-validation-<sha12>[-p<M>]`), so every pass has its own and a later pass, recorded or not,
#   is never compared with an earlier one's; re-recording one shard directory replaces its three keys and no other. The
#   --gate qa merge reads them back from the same name: .manifest's base and sha must equal the record's, else
#   REFUSED [owner: lead] naming the re-partition (implementation.md Gate-2 dispatch) and a re-dispatch; and LEGACY
#   (above) also needs the record's era to be `legacy`, so a range that strips, deletes or rewrites qa.md, tracked or
#   on disk, holds the rule. A shard directory with no recorded keys (partitioned before 0.995.0, or re-partitioned
#   without --record-partition) merges as before, with one `LEGACY-UNRECORDED: story <idx> (s<N>-<idx>) ...` line. The record lives outside the story
#   worktree and outside base..sha, in the .git the seat shares, so a deliberate overwrite is not defended.
#   THE RUN RECORD (BL-905). `--record-run <qa shard-dir> [--dir <subdir>] -- <invocation...>` or `--record-run
#   <serial review file> --frozen <go-signal sha> [--dir <subdir>] -- <invocation...>`,
#   run by the execution owner (cross / cross-1, or the serial seat) from the lead checkout, is the canonical run
#   itself: the record name s<N>-<idx> and the frozen sha come from the shard directory (shard_slot, .manifest's
#   `worktree` and `sha`) or the review path (docs/reviews/s<N>/ in its repository) and --frozen, the full go-signal
#   sha taken literally (nothing records it before the run, and the worktree's own HEAD would compare with itself); it
#   REFUSES when the worktree's HEAD is not the frozen sha (untracked files never refuse) and a --dir that is absolute
#   or carries `..`; RECORD = CHECK: before anything runs it holds the backticked rr_quote form of the invocation (the
#   form run_bind later filters) to record-only-diff.sh RUN-FILTER, the same rule run_bind holds it to, and never to
#   RUN-SHAPE, which the check reads on the review's `Canonical run:` value (a trailing count makes a runner-less
#   invocation such as `bash tests/fixtures/x/run.sh` a run there), under <worktree>/docs/coding-conventions.md
#   when readable -- the file the check half reads, as the merge's M_WT and this mode's shard-directory worktree are
#   the one .manifest `worktree` line, and --check-serial's repository and this mode's serial worktree are the one
#   toplevel of the review file's directory -- and REFUSES, nothing run or recorded, saying the check half would refuse
#   the record and naming the reason; it runs the invocation in <worktree>/<dir>, never refuses on its exit, and takes the summary line
#   (OSC, SGR and CR stripped; vitest's last `Test Files` line joined to the next `Tests` line with `; `, else
#   pytest's last `=== ... in <n>s` session line, else the last line carrying the count grammar above that is no
#   per-test line -- no `::`, no ` PASSED`/` FAILED` with a `[ NN%]` tail; `=` runs and blanks trimmed). No summary
#   line writes nothing and refuses.
#   It writes run.<key>.sha, .exit, .dir, .invocation and .result (key: the shard directory's or review file's
#   basename; the latest run wins; the invocation is the argv as one shell line, rr_quote, every argument that is not a
#   bare word single-quoted, so `-m 'a and b'` stays the marker the conventions declare) and prints `RECORDED-RESULT: <line>` and `RECORDED-RUN: <invocation> (in <dir>,
#   sha <sha>)`. The binding (run_bind) sits on canon_gate's RUN branch after the result's count check; a no-run
#   claim never reaches it. ERA: held when qa.md prescribes RUN_SENTINEL -- in the merge, the partition record's
#   run-era (written by --record-partition from qa.md at the base, unreadable held), else qa.md at the manifest's
#   base (neither readable: legacy); in --check-serial, held when ROLE_MD carries it (it can hold, never acquit) or
#   the review repository's qa.md at the range's base or on disk (SR_QA_AT) does -- except under --lead-range with
#   qa.md a tracked blob at the dispatch base, where that blob alone decides, as the merge's base read does. Unheld: one `LEGACY: canonical-run record not checked: <qa.md read> prescribes no <RUN_SENTINEL> line`
#   and the merge proceeds. Held: the story record must carry a run at the frozen sha (the manifest's, or the
#   go-signal sha, else the review repository's HEAD) -- this pass's key first, then any earlier pass's key at the
#   same sha, then (with --story only) an earlier pass's run whose change to the frozen sha is record-only by
#   `record-only-diff.sh paths` (exit 0 only; 1 and 2 refuse) -- else REFUSED naming the shas found, the
#   predicate's lines and the --record-run remedy. The recorded invocation is held to RUN-FILTER (a declared
#   wrapper's included, CANONICAL RUN's THE DECLARED WRAPPER); the `Canonical
#   run:` invocation (the span RUN-FILTER reads, `record-only-diff.sh run-span`) must equal the recorded invocation,
#   and the `Canonical result:` value the recorded result, each pair with backticks and `=` removed and whitespace
#   collapsed, else REFUSED naming both. RESIDUAL: a seat that records a stub (`--record-run -- printf '5561 passed'`)
#   and copies its invocation is not stopped; binding the invocation to the conventions' declared one would.
#
# OWNER TAILS. Every REFUSED line ends in `[owner: <key>...]`, naming the shard whose FILE must
#   change; the lead re-dispatches that seat with the line verbatim and never edits its shard.
#   A per-shard refusal names that shard. The owner-duplicate refusal names the NON-owning shard,
#   and it is the one refusal that does not stop the run: every duplicate in every shard is printed,
#   each in the same `REFUSED: ... [owner: <key>]` form, the checks go on, and the run exits 2 after
#   the per-shard loop. A later per-shard refusal still prints and exits at once, after the
#   duplicates already printed; an earlier shard's per-shard refusal stops the run before any later
#   duplicate is read. So one run can print several REFUSED lines, two of them naming one shard: the
#   lead re-dispatches each named seat with EVERY REFUSED line that names it.
#   A missing shard names its key; an unfinished shard in a marked set names it. A duplicate key
#   names both filenames. The hand-over join names both the part and CROSS_FIRST. A Check 1
#   multi-match names every shard whose body matches the pattern outside a fence, else `lead`.
#   A bad name, a non-regular file, and every set-level input (manifest, map, pass marker, --out,
#   role and gate files, conservation, an absent content-seal.sh) take `lead`.
#   THE PASS MARKER. Pass 1 carries none; pass M (M a decimal integer >= 2, no leading zero)
#   appends `-p<M>` to BOTH the shard directory and the review file. The merge REFUSES unless
#   the two markers are equal and --out's basename is the gate's review-file shape for the
#   directory's <idx>: a shard directory partitioned for one pass is never merged into
#   another pass's review file. `-p1` is refused -- pass 1 has no marker.
#
# WHY IT EXISTS. A sharded review is N part reviewers plus one cross reviewer per cross group; Check 1 in
#   gate-validation.md keeps reading exactly one review file. This is the deterministic JOIN
#   that writes it. Shard verdicts are ADVISORY inputs; the merged verdict is RECOMPUTED as the
#   worst of them in the gate's order above. Never a count, never the cross shard alone,
#   never the last one read. Under either gate an unmet hand-over replay (HAND-OVERS below)
#   also raises it to at least NEEDS_REWORK.
#
# THE PART SET IS RE-DERIVED, NEVER READ OFF THE DIRECTORY. The manifest's worktree, base, sha,
#   min-files and max-parts are handed back to partition-review-diff.sh --map (sibling of this
#   file); its map must byte-match the manifest's `part` lines. A listing of the shard directory
#   is the set of shards that ARRIVED, not the set that was owed.
#
# SHARD GRAMMAR (the role file's "As a shard" clause cites this; it does not restate it).
#   Outside ``` / ~~~ fences, at column 0, each shard carries EXACTLY ONE of each:
#       reviewed-sha: <full frozen sha>        must equal the manifest's sha (40 or 64 hex
#                                              characters -- never a go-signal's short sha)
#       shard-verdict: APPROVED | NEEDS_REWORK | BLOCKED     (--gate code-review)
#       shard-verdict: PASS | NEEDS_REWORK                   (--gate qa)
#   A shard carries NO line Check 1's grep matches. Shapes that DO match, and so must not appear
#   in a shard outside a fence: any heading whose text is or ends in `Verdict` or `Decision`
#   (`## Verdict`, `### QA Decision`), a label `Verdict:` or `<Word> verdict: ...` (`QA verdict:
#   PASS`), and the same in bold (`**Verdict:** PASS`). A pipe-led table row does not match, so
#   QA's per-AC results are a table (`| AC | Result | Expected | Got |`, qa.md's shape; a column
#   headed `Verdict` is read the same way as `Result`), one row per AC. The merge does not
#   police that per shard; it counts Check 1's matches over the ASSEMBLED file and refuses
#   unless there is exactly one, which is the property that matters.
#   --gate qa ONLY, counted outside fences, case-insensitively, on a `## ` or `### ` heading
#   whose text BEGINS with the section name, whatever follows it -- `## Acceptance Criteria:`,
#   `##  acceptance criteria`, `### Deferred ACs` and `## Deferred / operator-owned` all count.
#   A `#### ` heading never counts: that level is a FINDING, and a finding titled
#   `#### Acceptance criteria ...` is a finding, not a second per-AC section:
#       the FIRST cross shard carries EXACTLY ONE `## Acceptance Criteria` (the story's per-AC
#       table) and AT MOST ONE `## Deferred ACs` (every deferred-AC discharge predicate); a part
#       shard and every other cross shard carry NEITHER. The closing writer reads both from the
#       merged file, so a second copy, or one in another shard, is a second answer to one question.
#   A FINDING is a `#### ` heading inside the shard's `## Findings` section (to the next `## `),
#   under the template's `### Critical / Important / Suggestions` containers. Each finding
#   carries EXACTLY ONE line
#       parts: <ordinal>[, <ordinal>...]
#   before the next heading. A part shard cites ONLY its own ordinal; a cross shard cites two
#   or more DISTINCT ordinals (the owner rule above). Ordinals compare numerically
#   (`1` and `01` are one ordinal).
#   Every shard carries a `## Findings` section, even an empty one; a shard without one is
#   REFUSED. A `parts:` line anywhere else -- under another `## ` section, before the first
#   `#### `, indented, or behind a list bullet (`- parts: 3`) -- is REFUSED, never skipped: a
#   finding written as a bullet or under `## Critical Issues` would otherwise merge uncited.
#   HAND-OVERS, BOTH GATES (a code-review part shard replays its part's mutation-REDs exactly as
#   a QA part shard does, so the grammar, the declared count and the join are one). A part shard
#   whose mutation-RED replay for an AC cannot reach a GREEN baseline hands that AC to the FIRST
#   cross shard (the execution owner: the replay runs in the frozen worktree) with a finding
#   (under `### Important`, never `### Deferred...`) carrying its one `parts: <own ordinal>` line
#   and EXACTLY ONE column-0 line
#       handover: <AC-id>
#   The first cross shard runs each handed-over replay and records it inside a `#### ` finding as
#   one column-0 line per replay
#       handover-run: <ordinal> <AC-id> RED | GREEN-SURVIVED | NO-BASELINE
#   A cross finding carrying `handover-run:` lines cites exactly the ordinals those lines name,
#   one or more, and is exempt from the owner rule; every other cross finding still cites two or
#   more. <AC-id> is one token of
#   letters, digits, `.`, `_`, `-` that BEGINS with a letter or digit. Both lines count only
#   outside fences. REFUSED: a `handover:` line in any cross shard; a `handover-run:` line in a
#   part shard or in any cross shard but the first; either line outside a `#### ` finding,
#   indented, bulleted or in another case; a
#   MALFORMED hand-over line anywhere -- the label decorated (`**handover:**`, `*handover*:`),
#   quoted (`` `handover: AC7` ``, `> handover: AC7`), hyphenated (`hand-over:`) or, at column 0,
#   missing its colon (`handover AC7`, `handover - AC7`); a `handover:` line naming more than one
#   AC, or none; two `handover:` lines in one finding; the
#   same hand-over twice; and any hand-over (keyed `<ordinal> <AC-id>`) not matched by exactly
#   one `handover-run:`, or a `handover-run:` matching no hand-over.
#   THE DECLARED COUNT. Every PART shard carries, beside `reviewed-sha:` and `shard-verdict:`,
#   EXACTLY ONE column-0 line outside fences
#       handovers: <n>
#   with <n> a non-negative decimal integer (`0` when it handed nothing over) equal to the number
#   of `handover:` lines the merge PARSED in that shard. REFUSED: a part shard with no such line or
#   two, a non-integer <n>, an <n> that differs from the parsed count, and any `handovers:` line in
#   any cross shard. This is the fail-closed half: a hand-over spelled any way the parser does not
#   read is not counted, so it disagrees with its writer's declaration whatever the spelling. The
#   malformed-line refusals above stay, for the precise message on the common forms; the no-colon
#   form there takes any run of non-alphanumerics as its separator (` - `, an em or en dash, `=`,
#   `->`), ends at the AC-id's token boundary rather than the end of the line, and both it and the
#   decorated form allow a numbered-list prefix (`1. `). A hand-over is not a verdict
#   of its own, but its replay is a HARD GATE: a `handover-run:` result of GREEN-SURVIVED (the
#   mutation did not turn the test RED) or NO-BASELINE (the cross shard could not reach GREEN
#   either) raises the merged verdict to NEEDS_REWORK whatever the shard verdicts say, and never
#   lowers one: under --gate code-review a BLOCKED shard keeps the merge BLOCKED.
#   EXACTLY ONCE. Each hand-over is keyed `<ordinal> <AC-id>` and joined in both directions: a
#   hand-over no replay names, a replay no hand-over names, the same hand-over handed over twice and
#   the same replay recorded twice are each REFUSED, so every handed-over replay is accounted for
#   exactly once, counted, across the part shards and the execution owner.
#   THE ADVISOR LINE, BOTH GATES. Every shard, part and cross, carries outside fences EXACTLY ONE
#   column-0 line
#       advisor: called | unavailable
#   `called` when an advisor call returned a result; `unavailable` when the tool was absent, or every
#   call errored or was rate-limited (remediator.md's meanings). It is checked PER SHARD, never on the
#   merged file, which carries one per delivered shard. Under --check-serial the review file carries one.
#   REFUSED in every era: two such lines; a value outside the two (trailing blanks and CR tolerated, as
#   join-remediator-shards.sh tolerates them); and the label indented, bulleted (the remediator's own
#   `- advisor: called` is the near-miss), decorated (`**advisor:**`) or numbered. The label is matched
#   in lower case only, so a prose `Advisor: ...` sentence is neither the line nor a malformed one.
#   THE ERA. A shard with NO such line is refused only when the gate's role file (qa.md under --gate qa,
#   code-reviewer.md under --gate code-review) carries the sentinel ADVISOR_SENTINEL as the shards were
#   briefed on it: read with `git show` at the manifest's frozen sha, consumer layout first, the way
#   the SEVERITY BOUNDARY reads qa.md. The reference consumer (graph) tracks both role files, so the
#   frozen-sha read is the live path there. A role file tracked at the sha without the sentinel prints
#   one `LEGACY: advisor: line not checked: <path> prescribes no column-0 \`advisor:\` label` line and
#   accepts the absence; a file unreadable at the sha holds it. A role file UNTRACKED at the sha falls
#   back to the on-disk installed copy in the manifest's worktree, as the CANONICAL RUN arm does: without
#   the sentinel, LEGACY; with it, the absence is REFUSED naming the fallback (`untracked at <sha>, read
#   on disk`) and its remedy, commit `.claude/team-roles/`, because the on-disk copy may postdate the
#   shards. --check-serial keys on the INSTALLED role file, as its canonical-run branch does.
#   THE CLASS LINE, BOTH GATES. A `#### ` finding under a Critical or Important container in
#   `## Findings` carries at most one column-0 line outside fences
#       Class: <one member of the set the gate's role file's template declares>
#   The set is LIFTED from the gate's installed role file (code-reviewer.md under --gate
#   code-review, qa.md under --gate qa: ROLE_MD) by CLASS_SET_AWK, byte-identical to the
#   renderer's, never retyped; I129 holds qa.md's set equal to code-reviewer.md's and both gates
#   to this one lift. REFUSED: a present value outside that set, and two `Class:` lines in one
#   finding. A finding with NO `Class:` line is ACCEPTED: old-engine findings carry none, and an
#   unclassed finding is fail-closed downstream (partition-review-diff.sh --route sends the next
#   pass to a full re-review or re-validation), so an omission costs a pass and never a miss. An
#   installed role file declaring no `Class:` template line (a consumer between the engine pull
#   and the reconcile merge, at either gate) declares no set, and no `Class:` line is checked.
#   Checked per shard by the merge and --check-shard, and on the one file by --check-serial.
#   THE FILES LINE, BOTH GATES, read by the same pass as THE CLASS LINE (so a role file declaring no
#   Class set checks neither). A CODE or TEST finding carries at most one column-0 line outside fences
#       Files: <repo-relative path>[, <repo-relative path>...]
#   REFUSED: a `Files:` line on a finding whose Class is not CODE or TEST (none included); two in one
#   finding; an empty list; an entry carrying a backtick, `:`, `,` or a blank, a leading `/` or `./`,
#   or a `..` component; and, under the merge and --check-shard, an entry that is neither tracked at
#   the manifest's frozen sha nor a path <base>..<sha> changes (a deleted file is allowed). Matched
#   whole, never by basename, and never read off HEAD. --check-serial has no frozen sha and runs the
#   syntactic refusals only; a path naming no file there moves that file between the narrowed set and
#   its residue, both of which are reviewed. A CODE or TEST finding with NO `Files:` line is ACCEPTED:
#   partition-review-diff.sh --narrow answers FULL on it, so an omission costs a narrowing, never a miss.
#   THE NARROWED MANIFEST. A manifest carrying `narrow-from\t<repo-relative path>` is re-derived with
#   `--narrow-from <that path>`, resolved under the shard directory's work tree. A narrowed manifest
#   whose narrow-from line is dropped is re-derived flagless, and is REFUSED by the map cmp whenever that
#   map differs from its own part lines; when the residue is empty the two partitions are identical
#   and the merge accepts it.
#
# CHECK 1'S PATTERN IS DERIVED, NEVER RETYPED. It is lifted from gate-validation.md's own
#   `grep -inE '<pattern>' <review-file>` directive the way core/fixtures/gate-verdict-grep-shape
#   lifts it, and the lift must find exactly ONE directive. The verdict set is lifted from the
#   gate's role file's `## Verdict` template line by the expression render-vocabulary-index.sh
#   uses, and must be exactly the values the gate's ranking above orders -- code-reviewer.md's
#   three, qa.md's two -- so an added value refuses rather than being ranked by accident. Both
#   files are located under the project root (AI_DLC_PROJECT_ROOT, else a walk up from this
#   file, else CLAUDE_PROJECT_DIR, else a walk up from the cwd), consumer layout first.
#
# THE OUTPUT. The gate's merged title, a summary naming the range and shard count, the
#   `## Verdict` heading with the worst-of value on the next line (the template's own shape), a
#   table of shard verdicts, the part map, then every shard body in ordinal order, the cross
#   shards last in group order (`## Shard: cross` for one delivered cross shard,
#   `## Shard: cross-<g> (<ordinals>)` for each group otherwise).
#   CONSERVATION: every finding heading of every shard appears in the output, counted.
#   The assembled file must match Check 1's pattern exactly once, and the value read back Check
#   1's way (the value rule gate-validation.md Check 1 states) must equal the recomputed verdict.
#
# EXIT
#   0  merged (stdout `MERGED: ...`), or <review-file> already exists byte-identical (`UNCHANGED:`);
#      under --check-shard, stdout `SHARD-OK: <path> findings=<n>`. Either may be preceded by
#      `LEGACY: ...` lines: one per legacy marker (SEAT-COMPLETE), and, under --gate qa over a qa.md
#      declaring no severity container, one `LEGACY: <qa.md> declares no severity containers; QA
#      verdict backing is count-only` line first (VERDICT BACKING).
#   2  REFUSED (stdout one `REFUSED: <reason> [owner: <key>...]` line, or several when owner
#      duplicates were collected: OWNER TAILS) -- nothing written at <review-file>.
#      An existing <review-file> that differs is refused: a review the gate may already have read
#      is never silently overwritten. --check-shard writes nothing in either case.
#   --check-serial: 0 with stdout `SERIAL-OK: <file> verdict=<v>` (under --gate qa possibly preceded
#      by the container-mode LEGACY line), 2 with one `REFUSED: ... [owner: serial]`; it writes nothing.
#   REQUIRES jq on PATH and every shard inside a git worktree: the content seal reads its rows
#   with jq from the ledger it locates through git. Without them each shard's seal is
#   SEAL-UNAVAILABLE and the merge is REFUSED `[owner: lead]` -- an environment the lead repairs,
#   never a shard a reviewer rewrites.
set -u

refuse() { printf 'REFUSED: %s [owner: %s]\n' "$*" "$OWNER"; exit 2; }

refuse_to() { OWNER="$1"; shift; refuse "$*${CG_NOTE:-}"; }

# A sibling script asked in process: <sibling path> <its entry function> <its arguments>. The sibling is sourced
# (its BASH_SOURCE guard returns before it runs) and its entry called inside a subshell, so its `exit`, its
# EXIT trap and every variable it sets end with the call; stdin, stdout and stderr are the caller's redirections.
mrs_sib() { ( _sib_s="$1"; _sib_f="$2"; shift 2; . "$_sib_s" && "$_sib_f" "$@" ); }

collect_dup() { printf 'REFUSED: %s [owner: %s]\n' "$*" "$OWNER"; DUP_N=$((DUP_N + 1)); }

# ---- the project root and the two files the merge derives from --------------------------
# --- AI_DLC_ROOT ------------------------------------------------------------
# Inline on purpose, in every script that needs it: a shared lib cannot fix this,
# because locating the lib is the same unsolved problem. install.sh splits what
# shares a parent in core/, so no fixed hop count from $0 reaches the root in both
# layouts. core/fixtures/validator-path-resolution asserts both agree.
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

# THE SEVERITY CONTAINERS, lifted from the same template the verdict set is (the role file's
# `## Findings` block after its first `## Verdict`, to the next `## `), never retyped: the first word
# of each `### ` heading, in order -- the first is the Critical class, the second the Important
# class, the third the class an APPROVED or PASS shard downgrades to. ONE lift for both gates.
# code-reviewer.md declares three. qa.md declares three, or -- the qa.md a consumer runs this engine
# against from pull step 3 until the reconcile merge -- none: then SEV is 0, every container classes
# "other", and the QA rule is count-only (header: VERDICT BACKING).
lift_containers() { # <role file> -> the first word of each `### ` heading in its ## Findings template
  awk '/^## Verdict$/ { v = 1; next }
       v && /^## Findings[ \t]*$/ { on = 1; next }
       on && /^## / { exit }
       on && /^### / { s = $0; sub(/^###[ \t]+/, "", s); sub(/[^A-Za-z].*$/, "", s); print s }' "$1" \
    | tr '\n' ' '
}

rank() {
  case "$GATE:$1" in
    code-review:APPROVED) echo 1 ;;
    code-review:NEEDS_REWORK) echo 2 ;;
    code-review:BLOCKED) echo 3 ;;
    qa:PASS) echo 1 ;;
    qa:NEEDS_REWORK) echo 2 ;;
    *) echo 0 ;;
  esac
}

# ---- THE CHECK 1 READ-BACK, ONE value reader for the merge and --check-serial; each caller applies its
# own count policy (the merge: exactly one match; --check-serial: every match reads the same value,
# gate-validation.md Check 1's "two matches reading the same value are one verdict").
# check1_read <file> -> C1N, the count of Check 1's pattern matches (grep -ciE, the gate's own count);
# C1V, the value the FIRST match reads; C1D, the number of DISTINCT values the matches read; C1L, those
# values, blank-separated. The value is read Check 1's way: after the `:` on the matched line, else at
# the next non-blank line; spaces and `*` skipped; the run of capitals and underscores there, when the
# character after it is the end of the line, a space, `.`, `,`, `(`, `)` or `*`; otherwise the whole
# whitespace-delimited token (so `PASS-pending` reads `PASS-pending`, outside every set).
check1_read() {
  C1N="$(grep -ciE -- "$PAT" "$1")" || C1N=0
  C1V=""; C1D=0; C1L=""
  [ "$C1N" -ge 1 ] || return 0
  c1_out_="$(PAT_="$PAT" awk '
    function val(s,   r, nx) {
      sub(/^[ \t*]+/, "", s)
      if (match(s, /^[A-Z_]+/)) { r = substr(s, 1, RLENGTH); nx = substr(s, RLENGTH + 1, 1)
        if (nx == "" || index(" \t.,()*", nx) > 0) return r }
      if (match(s, /^[^ \t]+/)) return substr(s, 1, RLENGTH)
      return "" }
    { L[NR] = $0 }
    END {
      p = tolower(ENVIRON["PAT_"])
      for (i = 1; i <= NR; i++) {
        if (tolower(L[i]) !~ p) continue
        if (index(L[i], ":") > 0) s = substr(L[i], index(L[i], ":") + 1)
        else { s = ""; for (j = i + 1; j <= NR; j++) if (L[j] ~ /[^ \t]/) { s = L[j]; break } }
        v = val(s); if (v == "") v = "<none>"
        if (first == "") first = v
        if (!(v in seen)) { seen[v] = 1; nd++; lst = lst (lst == "" ? "" : " ") v }
      }
      printf "%d\t%s\t%s\n", nd + 0, first, lst }' "$1")" \
    || refuse_to lead "reading the verdict value of $1 did not run (awk failed); repair the environment in the lead checkout and check again"
  C1D="${c1_out_%%	*}"; c1_out_="${c1_out_#*	}"; C1V="${c1_out_%%	*}"; C1L="${c1_out_#*	}"
  [ "$C1D" -ge 1 ] 2>/dev/null \
    || refuse_to lead "reading the verdict value of $1 returned no value for $C1N match(es); the value reader is broken, not the file"
}

# ---- FAIL ROWS (header). fail_rows <file> -> "<line> <AC-id>" per data row of the file's
# `## Acceptance Criteria` table(s), outside fences, whose result column reads FAIL; `-` for an AC
# cell carrying no id. Each table's header row names its columns; a table with no `Result` or
# `Verdict` column is not read.
fail_rows() {
  awk '
    f && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { f = 0; next } }
    !f && /^[ \t]*(```+[^`]*|~~~+.*)$/ { f = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    f { next }
    /^##?#?[ \t]/ { lc = tolower($0); sec = (lc ~ /^###?[ \t]+acceptance criteria/); hdr = 0; next }
    !sec { next }
    !/^[ \t]*\|/ { hdr = 0; next }
    { n = split($0, c, "|")
      if (!hdr) { hdr = 1; rc = 0; ac = 0
        for (i = 2; i <= n; i++) { h = c[i]; gsub(/[*]/, "", h); gsub(/^[ \t]+|[ \t]+$/, "", h); h = tolower(h)
          if (!rc && (h == "result" || h == "verdict")) rc = i
          if (!ac && h == "ac") ac = i }
        if (!ac) ac = 2
        next }
      if ($0 ~ /^[ \t]*\|[ \t:|-]*$/ || !rc || rc > n) next
      v = c[rc]; gsub(/[*`]/, "", v); gsub(/^[ \t]+|[ \t]+$/, "", v); v = tolower(v)
      if (v !~ /^fail(ed)?([^a-z]|$)/) next
      a = c[ac]; gsub(/[*`]/, "", a); sub(/^[ \t]+/, "", a)
      if (match(a, /^[A-Za-z0-9][A-Za-z0-9._-]*/)) a = substr(a, 1, RLENGTH); else a = "-"
      print NR, a }' "$1"
}

# ac_named <AC-id> <file> -> 0 when a `#### ` finding under the file's `## Findings`, outside fences,
# names the id as a WHOLE token (no letter, digit or `.` on either side, so `AC-4.1` does not name
# `AC-4`), in its heading or its body. Its `parts:`, `handover:` and `handover-run:` lines are the
# merge's own grammar, not prose about the AC, and are not read.
ac_named() {
  AC_="$1" awk '
    function tok(s, o,   i, p, q) {
      while ((i = index(s, o)) > 0) {
        p = (i > 1) ? substr(s, i - 1, 1) : ""; q = substr(s, i + length(o), 1)
        if (p !~ /[A-Za-z0-9.]/ && q !~ /[A-Za-z0-9.]/) return 1
        s = substr(s, i + 1) }
      return 0 }
    f && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { f = 0; next } }
    !f && /^[ \t]*(```+[^`]*|~~~+.*)$/ { f = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    f { next }
    /^## / { inf = ($0 ~ /^## Findings[ \t]*$/); inx = 0; next }
    /^#/ { inx = (inf && $0 ~ /^#### /) }
    /^(parts|handover|handover-run):/ { next }
    inx && tok($0, ENVIRON["AC_"]) { hit = 1; exit }
    END { exit !hit }' "$2"
}

# fail_gate <table file> <owner> <list of files whose findings may name the AC>: the FAIL ROWS rules
# over <table file>'s per-AC table, against the verdict in WORST. One function for the merge and
# --check-serial.
fail_gate() {
  fg_x_="$1"; fg_o_="$2"; fg_l_="$3"
  fail_rows "$fg_x_" > "$T/failrows" || refuse_to "$fg_o_" "reading the per-AC table of $fg_x_ did not run"
  while read -r fg_n_ fg_a_; do
    [ "$fg_a_" != "-" ] \
      || refuse_to "$fg_o_" "$fg_x_:$fg_n_ is a per-AC row reading FAIL whose AC cell carries no AC id; begin the cell with the AC's id"
    [ "$WORST" = NEEDS_REWORK ] \
      || refuse_to "$fg_o_" "$fg_x_:$fg_n_ per-AC row $fg_a_ reads FAIL but the QA verdict is $WORST; a FAIL row is an unmet acceptance criterion. Either set NEEDS_REWORK in the file that owns the failure, backed by a '#### ' finding naming $fg_a_ under '### ${CRIT_NAME:-Critical}' or '### ${IMP_NAME:-Important}', or correct the row with the evidence that $fg_a_ passes"
    fg_hit_=0
    while IFS= read -r fg_f_; do ac_named "$fg_a_" "$fg_f_" && { fg_hit_=1; break; }; done < "$fg_l_"
    [ "$fg_hit_" = 1 ] \
      || refuse_to "$fg_o_" "$fg_x_:$fg_n_ per-AC row $fg_a_ reads FAIL but no '#### ' finding names $fg_a_; a FAIL row is backed by a finding. File one naming $fg_a_ where its cause is owned -- a part shard under its own ordinal, a cross shard under a 'parts:' set it owns (partition-document.sh --cross-owner), or name $fg_a_ in the finding the owning shard already carries -- or correct the row with the evidence that $fg_a_ passes"
  done < "$T/failrows"
}

adv_has() { grep -qF -- "$ADVISOR_SENTINEL" "$1"; } # <role file> -> 0 when it prescribes the line

# story_idx_ok <basename> <idx>: 0 when <basename> carries story index <idx> (header: THE EXEMPTION), as
# `story-<idx>.md` or `story-<idx>-<slug>.md` whose slug does not open with a digit (index 1 is not story-1-2-y.md).
# A digit-led slug it refuses is THE DECLARED-ROW RULE's to bind (dr_f1 onward), never this test's.
# Every comparison against <idx> is a LITERAL string comparison: no pattern is built from the index text, so an index
# carrying `*`, `?` or `[` names only itself.
story_idx_ok() {
  si_p_="story-$2"
  [ "$1" != "$si_p_.md" ] || return 0
  [ "${1:0:${#si_p_}+1}" = "$si_p_-" ] || return 1
  si_r_="${1:${#si_p_}+1}"
  case "$si_r_" in [0-9]*) return 1 ;; esac
  case "$si_r_" in ?*.md) return 0 ;; esac
  return 1
}

# idx_ok <idx>: 0 when <idx> is a story index (header: THE EXEMPTION). A digit-led index is `-`-joined components, each
# digits with at most one trailing lower-case letter (`1-1`, `2-3a`), so a review named for a slug
# (`1-1-z-qa-validation.md`) carries no index. A letter-led index (`B1`, `B-1`, `DASH`, `SR1`) is any text with no `/`,
# `.` or whitespace; STORY-BIND then binds it as it binds a numeric one, by story_idx_ok's literal match against
# --story and the implementation view's row listing that story, so a letter-led index no listed story carries is REFUSED
# there. Empty and a leading `-` are refused by the digit-led grammar. THE DECLARED-ROW RULE's F3 (dr_f3_bad) reads a
# story name's other indexes by this grammar, so for a letter-led index every leading run of components is a reading.
idx_ok() {
  ix_s_="$1"
  case "$ix_s_" in [ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz]*) case "$ix_s_" in */* | *.* | *[[:space:]]*) return 1 ;; esac; return 0 ;; esac
  while :; do
    ix_c_="${ix_s_%%-*}"; case "$ix_c_" in *[a-z]) ix_c_="${ix_c_%?}" ;; esac
    case "$ix_c_" in '' | *[!0-9]*) return 1 ;; esac
    [ "$ix_s_" != "${ix_s_#*-}" ] || return 0
    ix_s_="${ix_s_#*-}"
  done
}

# review_sprint <dir>: the sprint <N> a review path files under, from its lead-assigned slot directory, named exactly
# `s<N>` (`s` then digits and nothing else, so `s2x` and `s2.Ab12` are no slot); nothing when <dir> is no slot.
review_sprint() {
  rs_d_="${1%/}"; rs_d_="${rs_d_##*/}"
  case "$rs_d_" in s[0-9]*) ;; *) return 1 ;; esac
  rs_n_="${rs_d_#s}"
  case "$rs_n_" in *[!0-9]*) return 1 ;; esac
  printf '%s' "$rs_n_"
}
# ---- NEXT-GATE3 (header). ng3_get <file> <key>: NG3V, the first `<key>: ` line's value (builtins only); 1 when none.
ng3_get() {
  NG3V=""
  while IFS= read -r ng3_l_; do case "$ng3_l_" in "$2: "*) NG3V="${ng3_l_#"$2: "}"; return 0 ;; esac; done < "$1"
  return 1
}
# ng3_newest <plan dir> <idx> <gate key>: NG3K, the highest pass p<K> (as a number; 0 when none), and NG3P, its plan.
ng3_newest() {
  NG3K=0; NG3P=""
  for ng3_f_ in "$1/$2-g$3-p"*.plan; do
    [ -f "$ng3_f_" ] || continue
    ng3_k_="${ng3_f_##*-g$3-p}"; ng3_k_="${ng3_k_%.plan}"
    case "$ng3_k_" in '' | *[!0-9]* | 0*) continue ;; esac
    [ "$ng3_k_" -gt "$NG3K" ] || continue
    NG3K="$ng3_k_"; NG3P="$ng3_f_"
  done
}
# ng3_reads <worktree> <rel> <verdict>: 0 when the review file at <rel> (worktree first, else the root) reads <verdict>.
ng3_reads() {
  ng3_r_="$1/$2"; [ -f "$ng3_r_" ] || ng3_r_="$ROOT/$2"
  [ -f "$ng3_r_" ] || return 1
  check1_read "$ng3_r_"
  [ "$C1N" -ge 1 ] && [ "$C1D" = 1 ] && [ "$C1V" = "$3" ]
}
# ng3_anc <a> <b>: 0 when <a> is an ancestor of (or equal to) <b> in the root's git, 1 when not, 2 when git cannot say.
ng3_anc() {
  git --no-replace-objects -C "$ROOT" merge-base --is-ancestor "$1" "$2" > /dev/null 2>&1 < /dev/null
  case "$?" in 0) return 0 ;; 1) return 1 ;; *) return 2 ;; esac
}
# ng3_g1 <plan dir> <idx>: the story's gate-1 plans under gate-transition.sh g1_scan's index forms, deduplicated. Sets
# ng_nf_ (how many forms carry a plan), and for the last such form ng_1p_ (its newest plan), ng_1k_ (its pass) and ng_1i_ (the form).
ng3_g1() {
  ng_f2_="$2"; ng_f3_="$2"
  case "$2" in *-*) ng_f2_="${2%%-*}.${2#*-}" ;; esac
  case "$2" in *.*) ng_f3_="${2%%.*}-${2#*.}" ;; esac
  ng_nf_=0; ng_1p_=""; ng_1k_=0; ng_1i_=""; ng_fs_=" "
  for ng_fm_ in "$2" "$ng_f2_" "$ng_f3_"; do
    case "$ng_fs_" in *" $ng_fm_ "*) continue ;; esac
    ng_fs_="$ng_fs_$ng_fm_ "
    ng3_newest "$1" "$ng_fm_" 1; [ "$NG3K" -gt 0 ] || continue
    ng_nf_=$((ng_nf_ + 1)); ng_1p_="$NG3P"; ng_1k_="$NG3K"; ng_1i_="$ng_fm_"
  done
}
# next_gate3 <sprint>: the NEXT-GATE3 lines on stdout, one per story whose gates 1 and 2 have both passed.
next_gate3() {
  ng_n_="$1"; ng_d_="$ROOT/_bmad-output/implementation-artifacts/s$1/gate-transition"
  [ -d "$ng_d_" ] || return 0
  ng_seen_=" "
  for ng_f_ in "$ng_d_"/*-g2-p*.plan; do
    [ -f "$ng_f_" ] || continue
    ng_i_="${ng_f_##*/}"; ng_i_="${ng_i_%-g2-p*.plan}"
    case "$ng_seen_" in *" $ng_i_ "*) continue ;; esac
    ng_seen_="$ng_seen_$ng_i_ "
    ng3_newest "$ng_d_" "$ng_i_" 2; [ "$NG3K" -gt 0 ] || continue
    ng_2p_="$NG3P"; ng_2k_="$NG3K"
    ng3_get "$ng_2p_" sha && [ -n "$NG3V" ] || continue; ng_2s_="$NG3V"
    ng3_get "$ng_2p_" worktree && [ -n "$NG3V" ] || continue; ng_wt_="$NG3V"
    ng3_get "$ng_2p_" base && [ -n "$NG3V" ] || continue; ng_b_="$NG3V"
    ng3_get "$ng_2p_" story-file && [ -n "$NG3V" ] || continue; ng_sf_="$NG3V"
    ng_sx_=""; [ "$ng_2k_" -ge 2 ] && ng_sx_="-p$ng_2k_"
    ng3_reads "$ng_wt_" "docs/reviews/s$ng_n_/$ng_i_-qa-validation$ng_sx_.md" PASS || continue
    # Gate 1: the index forms gate-transition.sh's g1_scan reads, deduplicated; exactly one may carry g1 plans.
    ng3_g1 "$ng_d_" "$ng_i_"
    [ "$ng_nf_" = 1 ] || continue
    ng3_get "$ng_1p_" sha && [ -n "$NG3V" ] || continue; ng_1s_="$NG3V"
    ng3_get "$ng_1p_" gate || continue
    case "$NG3V" in
      skip) ;;
      1) ng_sx_=""; [ "$ng_1k_" -ge 2 ] && ng_sx_="-p$ng_1k_"
         ng3_reads "$ng_wt_" "docs/reviews/s$ng_n_/$ng_1i_-code-review$ng_sx_.md" APPROVED || continue ;;
      *) continue ;;
    esac
    # Gate 3: a newest g3 plan at or after both shas already ran; an older one is re-armed at the next pass.
    ng_px_=""
    ng3_newest "$ng_d_" "$ng_i_" 3
    if [ "$NG3K" -gt 0 ]; then
      ng3_get "$NG3P" sha && [ -n "$NG3V" ] || continue
      ng3_anc "$ng_2s_" "$NG3V"; ng_a2_=$?
      ng3_anc "$ng_1s_" "$NG3V"; ng_a1_=$?
      [ "$ng_a2_" != 2 ] && [ "$ng_a1_" != 2 ] || continue
      [ "$ng_a2_" = 1 ] || [ "$ng_a1_" = 1 ] || continue
      ng_px_="--pass $((NG3K + 1)) "
    fi
    printf 'next: scripts/ai-dlc/gate-transition.sh %s 3 %s-C %s --base %s --sprint %s --story-file %s --transcript-dir <transcript dir>\n' \
      "$ng_i_" "$ng_px_" "$ng_wt_" "$ng_b_" "$ng_n_" "$ng_sf_"
    # g3_run's argv, as the values themselves (one tab-separated row per line; `-` for no --pass), never the line re-split.
    ng_pk_=-; [ -z "$ng_px_" ] || ng_pk_="$((NG3K + 1))"
    [ -z "${NG3_ROWS:-}" ] || printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$ng_i_" "$ng_pk_" "$ng_wt_" "$ng_b_" "$ng_n_" "$ng_sf_" >> "$NG3_ROWS"
  done
}
# mrs_next_gate3 <review file> [<idx>]: after a MERGED: or SERIAL-OK: line, the NEXT-GATE3 lines for the sprint the review path
# files under (its `s<N>` directory, review_sprint's grammar), and nothing else: the reader runs in a subshell whose
# exit and REFUSED lines are dropped, so the caller's exit and output stand. No plan directory, no subshell. With <idx>
# (a FREEZE-VOID persist) that story's own line is left out.
mrs_next_gate3() {
  ng_sk_="${2:-}"
  ng_s_="${1%/*}"; ng_s_="${ng_s_##*/}"
  case "$ng_s_" in s[0-9]*) ;; *) return 0 ;; esac
  ng_s_="${ng_s_#s}"
  case "$ng_s_" in *[!0-9]*) return 0 ;; esac
  [ -d "$ROOT/_bmad-output/implementation-artifacts/s$ng_s_/gate-transition" ] || return 0
  ng_o_="$(next_gate3 "$ng_s_" 2> /dev/null < /dev/null)" || ng_o_=""
  while IFS= read -r ng_l_; do
    case "$ng_l_" in
      'next: '*) [ -z "$ng_sk_" ] || case "$ng_l_" in "next: scripts/ai-dlc/gate-transition.sh $ng_sk_ 3 "*) continue ;; esac
                 printf '%s\n' "$ng_l_" ;;
    esac
  done <<EOF
$ng_o_
EOF
  return 0
}
# ---- PERSIST-START (header). g3_run <next: line>: start gate 3 from one NEXT-GATE3 line, only while no gate is in flight.
# Sets G3O to started, refused or queued and prints the GATE3-* outcome. The gate-checkpoint.sh verbs `busy` and
# `ledger-dir` name the in-flight markers and the ledger directory, so the lock lives beside the markers it guards: a
# lock file held from the busy check through the gate-transition.sh call, released on every exit (the EXIT, TERM and INT
# traps). The lock file holds its owner's pid and is linked into place whole (`ln` fails when the lock exists), so no lock
# is ever without an owner; a contender that finds a dead owner moves the lock to `<lock>.stale.<pid>`, re-reads its pid
# there (a live pid is put back, the start queues) and then takes the lock the same way.
g3_lock_pid() { # g3_lock_pid <lock>: sets g3_lp_ to the owner pid in the lock file, empty when unreadable
  g3_lp_=""; [ -f "$1" ] && { IFS= read -r g3_lp_ < "$1" || :; } 2> /dev/null
  case "$g3_lp_" in '' | *[!0-9]*) g3_lp_="" ;; esac
  return 0
}
g3_lock_take() { # g3_lock_take <lock>: 0 when this process now owns it; 1 when held, G3HP naming the owner pid
  g3_lk_="$1"; g3_tm_="$1.$$"; G3HP="?"
  rm -f "$g3_tm_" 2> /dev/null; printf '%s\n' "$$" > "$g3_tm_" 2> /dev/null || return 1
  while :; do
    [ ! -d "$g3_lk_" ] || { rm -f "$g3_tm_"; return 1; }
    if ln "$g3_tm_" "$g3_lk_" 2> /dev/null; then rm -f "$g3_tm_"; return 0; fi
    g3_lock_pid "$g3_lk_"; G3HP="${g3_lp_:-?}"
    if [ -z "$g3_lp_" ] || kill -0 "$g3_lp_" 2> /dev/null; then rm -f "$g3_tm_"; return 1; fi
    g3_st_="$g3_lk_.stale.$$"
    mv "$g3_lk_" "$g3_st_" 2> /dev/null || { rm -f "$g3_tm_"; return 1; }
    g3_lock_pid "$g3_st_"
    if [ -n "$g3_lp_" ] && kill -0 "$g3_lp_" 2> /dev/null; then
      ln "$g3_st_" "$g3_lk_" 2> /dev/null; rm -f "$g3_st_" "$g3_tm_"; G3HP="$g3_lp_"; return 1
    fi
    rm -f "$g3_st_"
  done
}
g3_unlock() { # releases the start lock only when this process owns it
  [ -n "$G3LOCK" ] || return 0
  g3_lock_pid "$G3LOCK"; [ "$g3_lp_" != "$$" ] || rm -f "$G3LOCK" 2> /dev/null
  G3LOCK=""; return 0
}
g3_run() {
  g3_l_="${1#next: scripts/ai-dlc/gate-transition.sh }"; g3_l_="${g3_l_% --transcript-dir <transcript dir>}"
  g3_i_="${g3_l_%% *}"; G3O=queued
  # The argv is next_gate3's own values (its NG3_ROWS row for this story), so a path holding a space stays one argument.
  g3_v_=""
  if [ -n "${NG3_ROWS:-}" ] && [ -f "$NG3_ROWS" ]; then
    while IFS="$TAB" read -r g3_ri_ g3_rk_ g3_rw_ g3_rb_ g3_rn_ g3_rs_; do
      [ "$g3_ri_" = "$g3_i_" ] || continue
      g3_v_=1; break
    done < "$NG3_ROWS"
  fi
  if [ -z "$g3_v_" ]; then printf 'GATE3-QUEUED: %s (no NEXT-GATE3 values for it)\n' "$g3_i_"; return 0; fi
  g3_ck_="$AI_DLC_SELF_DIR/gate-checkpoint.sh"; g3_ld_=""
  if [ -f "$g3_ck_" ]; then g3_ld_="$(bash "$g3_ck_" --root "$ROOT" ledger-dir 2> /dev/null < /dev/null)" || g3_ld_=""; fi
  if [ -z "$g3_ld_" ]; then printf 'GATE3-QUEUED: %s (the gate ledger is unreadable)\n' "$g3_i_"; return 0; fi
  mkdir -p "$g3_ld_" 2> /dev/null
  if ! g3_lock_take "$g3_ld_/gate3-start.lock"; then printf 'GATE3-QUEUED: %s (start in progress, lock %s pid %s)\n' "$g3_i_" "$g3_ld_/gate3-start.lock" "$G3HP"; return 0; fi
  G3LOCK="$g3_ld_/gate3-start.lock"; trap 'exit 143' TERM; trap 'exit 130' INT
  if ! g3_b_="$(bash "$g3_ck_" --root "$ROOT" busy 2> /dev/null < /dev/null)"; then g3_b_="UNREADABLE ledger"; fi
  if [ -n "$g3_b_" ]; then
    printf 'GATE3-QUEUED: %s (gate %s in flight, %s)\n' "$g3_i_" "${g3_b_#* }" "${g3_b_%% *}"
  else
    set -- "$g3_ri_" 3
    [ "$g3_rk_" = - ] || set -- "$@" --pass "$g3_rk_"
    set -- "$@" -C "$g3_rw_" --base "$g3_rb_" --sprint "$g3_rn_" --story-file "$g3_rs_"
    g3_o_="$(cd "$ROOT" && AI_DLC_PROJECT_ROOT="$ROOT" bash "$AI_DLC_SELF_DIR/gate-transition.sh" "$@" --transcript-dir "$TDIR" 2>&1 < /dev/null)"; g3_rc_=$?
    if [ "$g3_rc_" = 0 ]; then G3O=started; printf 'GATE3-STARTED: %s\n' "$g3_i_"
    else G3O=refused; printf 'GATE3-REFUSED: %s rc=%s\n' "$g3_i_" "$g3_rc_"; fi
    [ -z "$g3_o_" ] || printf '%s\n' "$g3_o_"
  fi
  g3_unlock; trap - TERM INT
  return 0
}
# g3_pop <sprint>: gate-transition.sh close and --next-gate3 with --transcript-dir. The first NEXT-GATE3 line is started
# (g3_run) once mrs_persist_do lets it; the other lines follow, and every line follows a queued or unpersisted start.
g3_pop() {
  NG3_ROWS="$T/ng3-rows"; : > "$NG3_ROWS"
  g3_all_="$(next_gate3 "$1" 2> /dev/null < /dev/null)" || g3_all_=""
  g3_first_=""; g3_rest_=""
  while IFS= read -r g3_x_; do
    case "$g3_x_" in
      'next: '*) if [ -z "$g3_first_" ]; then g3_first_="$g3_x_"; else g3_rest_="$g3_rest_$g3_x_
"; fi ;;
    esac
  done <<EOF
$g3_all_
EOF
  [ -n "$g3_first_" ] || return 0
  g3_sp_="${g3_first_#next: scripts/ai-dlc/gate-transition.sh }"; g3_sp_="${g3_sp_%% *}"
  if ! mrs_persist_do "$1" "$g3_sp_"; then
    # A void freeze is cured by the re-pin, never by running this story's line: it is not printed.
    [ "$PS_VOID" = 1 ] || printf '%s\n' "$g3_first_"; [ -z "$g3_rest_" ] || printf '%s' "$g3_rest_"
    return 0
  fi
  g3_run "$g3_first_"
  if [ "$G3O" != started ]; then printf '%s\n' "$g3_first_"; fi
  [ -z "$g3_rest_" ] || printf '%s' "$g3_rest_"
  return 0
}
# mrs_story_plans <sprint number> <story>: the ONE plan resolution, of the persist and of --freeze-story. Sets ps_n_, ps_st_, ps_d_;
# ps_2p_ the story's newest gate-2 plan across the index forms, ps_2k_ its pass, ps_i_ its form, ps_wt_ its worktree, ps_g2_ its
# gate; ng3_g1's values for its gate-1 plans and ps_g1_ the newest one's gate; ps_qr_ the QA record that pass writes (empty for a
# `gate: skip` plan). 1 when the sprint has no plan directory, 2 when the story has no gate-2 plan, 3 when that plan names no
# worktree. ps_tie decides two forms at one pass: the plan whose sha descends from the other's, else the form <story> spells.
ps_tie() { # ps_tie <plan> <form>: 0 when <plan> replaces ps_2p_
  ng3_get "$ps_2p_" sha || NG3V=""; ps_ta_="$NG3V"
  ng3_get "$1" sha || NG3V=""; ps_tb_="$NG3V"
  if [ -n "$ps_ta_" ] && [ -n "$ps_tb_" ] && [ "$ps_ta_" != "$ps_tb_" ]; then
    ng3_anc "$ps_ta_" "$ps_tb_" && return 0
    ng3_anc "$ps_tb_" "$ps_ta_" && return 1
  fi
  [ "$2" = "$ps_st_" ]
}
mrs_story_plans() {
  ps_n_="$1"; ps_st_="$2"
  ps_i_=""; ps_2p_=""; ps_2k_=0; ps_wt_=""; ps_g2_=""; ps_g1_=""; ps_qr_=""; ps_qf_=""; ng_nf_=0
  ps_d_="$ROOT/_bmad-output/implementation-artifacts/s$ps_n_/gate-transition"
  [ -d "$ps_d_" ] || return 1
  for ps_f_ in "$ps_d_"/*-g2-p*.plan; do
    [ -f "$ps_f_" ] || continue
    ps_c_="${ps_f_##*/}"; ps_c_="${ps_c_%-g2-p*.plan}"
    ps_c2_="$ps_c_"; ps_c3_="$ps_c_"
    case "$ps_c_" in *-*) ps_c2_="${ps_c_%%-*}.${ps_c_#*-}" ;; esac
    case "$ps_c_" in *.*) ps_c3_="${ps_c_%%.*}-${ps_c_#*.}" ;; esac
    case "$ps_st_" in "$ps_c_" | "$ps_c2_" | "$ps_c3_") ;; *) continue ;; esac
    ps_k_="${ps_f_##*-g2-p}"; ps_k_="${ps_k_%.plan}"
    case "$ps_k_" in '' | *[!0-9]* | 0*) continue ;; esac
    [ "$ps_k_" -ge "$ps_2k_" ] || continue
    if [ "$ps_k_" = "$ps_2k_" ]; then ps_tie "$ps_f_" "$ps_c_" || continue; fi
    ps_i_="$ps_c_"; ps_2k_="$ps_k_"; ps_2p_="$ps_f_"
  done
  [ -n "$ps_i_" ] || return 2
  ng3_get "$ps_2p_" gate || NG3V=""; ps_g2_="$NG3V"
  if [ "$ps_g2_" != skip ]; then
    ps_sx_=""; [ "$ps_2k_" -ge 2 ] && ps_sx_="-p$ps_2k_"
    ps_qr_="docs/reviews/s$ps_n_/$ps_i_-qa-validation$ps_sx_.md"
  fi
  ng3_g1 "$ps_d_" "$ps_i_"
  if [ "$ng_nf_" = 1 ]; then ng3_get "$ng_1p_" gate || NG3V=""; ps_g1_="$NG3V"; fi
  ng3_get "$ps_2p_" worktree && [ -n "$NG3V" ] || return 3
  ps_wt_="$NG3V"
  return 0
}
# ps_repin: PF_CMD, the gate-2 re-pin at the next pass over the plan's own values.
ps_repin() {
  ng3_get "$ps_2p_" base || NG3V=""; pf_b_="$NG3V"
  ng3_get "$ps_2p_" story-file || NG3V=""
  PF_CMD="gate-transition.sh $ps_i_ 2 --pass $((ps_2k_ + 1)) -C $ps_wt_ --base ${pf_b_:-<base>} --sprint $ps_n_ --story-file ${NG3V:-<story file>}"
}
# ps_freeze: the freeze over mrs_story_plans' values and ps_qf_, the QA record file to read (absent or empty: not read). It prints
# nothing. 0 when the freeze holds. 1 with PF_CLASS, PF_WHY (the reason) and PF_CMD (ps_repin):
#   deferred  the gate-1 plan's sha strictly descends from the gate-2 pin through a change fz_diff does not admit
#             (asked only when ng_nf_ is 1);
#   void      HEAD is neither the pin nor a chain past it of paths fz_diff admits, or the QA record's column-0
#             reviewed-sha: is neither the pin nor a sha ps_qa_sha admits (a record with none is not read).
# ps_qa_sha <R>: the QA record's sha when it is not the pin, over ps_freeze's own values. 0 when R is a full hex object name of
# a commit, that commit descends from the pin and is HEAD or its ancestor, and pin..R changes only what fz_diff admits with no
# story file (D4's call). 1 with PQW, the VOID reason; a git error is 1.
ps_qa_sha() {
  PQW="the QA record $ps_qr_ reviewed $1, not the pinned sha $pf_p_"
  case "$1" in *[!0123456789abcdef]*) return 1 ;; esac
  case "${#1}" in 40 | 64) ;; *) return 1 ;; esac
  pq_r_="$("${pf_git_[@]}" rev-parse -q --verify "$1^{commit}" 2> /dev/null < /dev/null)" && [ -n "$pq_r_" ] || return 1
  fz_anc "$ps_wt_" "$pq_r_" "$pf_p_" || return 1
  [ "$pq_r_" = "$pf_h_" ] || fz_anc "$ps_wt_" "$pf_h_" "$pq_r_" || return 1
  fz_diff "$ps_wt_" "$pq_r_" "$pf_p_" "$ps_n_" "" "$ps_i_" && return 0
  case "$FZL" in
    "HEAD $pq_r_ is past "*) PQW="the QA record $ps_qr_ reviewed $pq_r_, past ${FZL#"HEAD $pq_r_ is past "}" ;;
    *) PQW="the QA record $ps_qr_: $FZL" ;;
  esac
  return 1
}
ps_freeze() {
  PF_CLASS=held; PF_WHY=""; PF_CMD=""
  ng3_get "$ps_2p_" sha || NG3V=""; pf_pin_="$NG3V"
  ng3_get "$ps_2p_" story-file || NG3V=""; pf_sf_="$NG3V"
  pf_git_=(git --no-replace-objects -C "$ps_wt_")
  case "$pf_pin_" in '' | -*) pf_pin_="" ;; esac
  # D4: a gate-1 pass past the pin defers only when pin..<its sha> changes a path outside the sprint's records
  # (fz_diff with no story file: no 7-reads start); a records-only or comment-only re-run does not.
  if [ -n "$pf_pin_" ] && [ "$ng_nf_" = 1 ] && ng3_get "$ng_1p_" sha && [ -n "$NG3V" ] && [ "$NG3V" != "$pf_pin_" ] \
    && "${pf_git_[@]}" merge-base --is-ancestor "$pf_pin_" "$NG3V" > /dev/null 2>&1 < /dev/null \
    && ! fz_diff "$ps_wt_" "$NG3V" "$pf_pin_" "$ps_n_" "" "$ps_i_"; then
    pf_g1_="$NG3V"; PF_CLASS=deferred; ps_repin
    PF_WHY="gate-1 pass $ng_1k_ reviewed $pf_g1_, past the gate-2 pin $pf_pin_ with a change outside the sprint records: re-pin gate 2 at $pf_g1_"
    return 1
  fi
  pf_h_=""; pf_p_=""; pf_o_=""; pf_why_=""
  if [ -n "$pf_pin_" ]; then
    if pf_o_="$("${pf_git_[@]}" rev-parse 'HEAD^{commit}' "${pf_pin_}^{commit}" 2> /dev/null < /dev/null)"; then
      pf_h_="${pf_o_%%$'\n'*}"; pf_p_="${pf_o_#*$'\n'}"
    fi
  fi
  if [ -z "$pf_p_" ] || [ -z "$pf_h_" ]; then
    if [ -n "$pf_pin_" ] && [ -z "$pf_o_" ]; then pf_why_="$ps_wt_ has no readable HEAD"
    else pf_why_="the pinned sha ${pf_pin_:-<none>} does not resolve in $ps_wt_"; fi
  elif [ "$pf_h_" != "$pf_p_" ]; then
    if fz_anc "$ps_wt_" "$pf_h_" "$pf_p_" && fz_diff "$ps_wt_" "$pf_h_" "$pf_p_" "$ps_n_" "$pf_sf_" "$ps_i_"; then :; else pf_why_="$FZL"; fi
  fi
  if [ -z "$pf_why_" ] && [ -n "$ps_qf_" ] && [ -f "$ps_qf_" ]; then
    # The merge's own per-shard reader (parse_shard's R line: the count, then the first value, `-` when empty).
    pf_rl_="$(CRIT_NAME="${CRIT_NAME:-}" IMP_NAME="${IMP_NAME:-}" parse_shard "$ps_qf_" | awk '$1 == "R" { print $2 " " $3; exit }')" || pf_rl_=""
    case "${pf_rl_%% *}" in
      '' | 0) ;;
      *) [ "${pf_rl_#* }" = "$pf_p_" ] || ps_qa_sha "${pf_rl_#* }" || pf_why_="$PQW" ;;
    esac
  fi
  [ -n "$pf_why_" ] || return 0
  PF_CLASS=void; ps_repin
  PF_WHY="$pf_why_ (the gate-2 plan $ps_2p_ pins ${pf_pin_:-<none>})"
  return 1
}
fs_repin() { # print PF_CMD, after the copy gate 2's own prior-pass lookup needs: the found QA file to the plan's form in ps_wt_
  if [ -n "$ps_qf_" ] && [ ! -f "$ps_wt_/$fs_q_" ] && [ ! -f "$ROOT/$fs_q_" ]; then printf 'repin: first copy %s to %s, then %s\n' "$ps_qf_" "$ps_wt_/$fs_q_" "$PF_CMD"
  else printf 'repin: %s\n' "$PF_CMD"; fi
}
# mrs_freeze_story <sprint> <story> <worktree> (header: FREEZE-STORY): prints the answer; returns 0, 1 or 3.
mrs_freeze_story() {
  fs_wp_="$(cd "$3" 2> /dev/null && pwd -P)" || refuse "--freeze-story: the worktree $3 is not enterable"
  mrs_story_plans "$1" "$2"
  case "$?" in 1 | 2) printf 'FREEZE-UNPINNED: no gate-2 plan for %s in sprint %s\n' "$2" "$1"; return 3 ;; esac
  ng3_get "$ps_2p_" sha || NG3V=""; fs_pin_="${NG3V:-<none>}"
  fs_q_="$ps_qr_"
  if [ -n "$ps_qr_" ]; then
    # The QA file at the plan's own pass: the plan's own form first (the worktree, then the root), then each other form.
    fs_t_="${ps_qr_#"docs/reviews/s$ps_n_/$ps_i_"}"; fs_f2_="$ps_i_"; fs_f3_="$ps_i_"
    case "$ps_i_" in *-*) fs_f2_="${ps_i_%%-*}.${ps_i_#*-}" ;; esac
    case "$ps_i_" in *.*) fs_f3_="${ps_i_%%.*}-${ps_i_#*.}" ;; esac
    for fs_f_ in "$ps_i_" "$fs_f2_" "$fs_f3_"; do
      ps_qr_="docs/reviews/s$ps_n_/$fs_f_$fs_t_"
      if [ -f "$ps_wt_/$ps_qr_" ]; then ps_qf_="$ps_wt_/$ps_qr_"; break; fi
      if [ -f "$ROOT/$ps_qr_" ]; then ps_qf_="$ROOT/$ps_qr_"; break; fi
    done
  fi
  fs_pp_=""
  [ -z "$ps_wt_" ] || fs_pp_="$(cd "$ROOT" 2> /dev/null && cd "$ps_wt_" 2> /dev/null && pwd -P)" || fs_pp_=""
  if [ "$fs_pp_" != "$fs_wp_" ]; then
    printf 'FREEZE-VOID: %s is not the worktree the gate-2 plan names, %s (the gate-2 plan %s pins %s)\n' "$3" "${ps_wt_:-<none>}" "$ps_2p_" "$fs_pin_"
    ps_wt_="$3"; ps_repin; fs_repin; return 1
  fi
  if [ -n "$ps_qr_" ] && [ -z "$ps_qf_" ]; then
    printf 'FREEZE-DEFERRED: %s waiting for qa: no %s in %s or %s\n' "$ps_i_" "$fs_q_" "$ps_wt_" "$ROOT"
    printf 'remedy: dispatch QA from %s (its run writes that file); or, when QA already ran on %s and its record sits under another name, copy THAT record to %s; then re-run gate 3\n' \
      "$ps_2p_" "$fs_pin_" "$ps_wt_/$fs_q_"
    return 1
  fi
  if ps_freeze; then fs_rc_=0; printf 'FREEZE-HELD: %s (the gate-2 plan %s pins %s)\n' "$ps_i_" "$ps_2p_" "$fs_pin_"
  else
    fs_rc_=1
    if [ "$PF_CLASS" = deferred ]; then printf 'FREEZE-DEFERRED: %s\n' "$PF_WHY"; else printf 'FREEZE-VOID: %s\n' "$PF_WHY"; fi
    fs_repin
  fi
  [ "$ng_nf_" -le 1 ] || printf 'note: gate-1 plans of %s sit under more than one index form, so no gate-1 pass past the gate-2 pin was looked for\n' "$ps_i_"
  return "$fs_rc_"
}
# mrs_persist_do <sprint number> <story>: the records commit shared by the merge and the close pop. Returns 0 when gate 3
# may start (PERSISTED printed, or nothing to commit) and 1 after printing the PERSIST-DEFERRED or PERSIST-REFUSED line.
mrs_persist_do() {
  PS_VOID=0
  mrs_story_plans "$1" "$2"
  case "$?" in
    1) return 1 ;;
    2) printf 'PERSIST-DEFERRED: %s waiting for qa\n' "$ps_st_"; return 1 ;;
    3) printf 'PERSIST-REFUSED: %s names no worktree\n' "$ps_2p_"; return 1 ;;
  esac
  if [ "$ng_nf_" -gt 1 ]; then printf 'PERSIST-REFUSED: gate-1 plans of %s sit under more than one index form\n' "$ps_i_"; return 1; fi
  # Each gate's record is a `gate: skip` plan or its review file, worktree first, else the root (ng3_reads' order).
  ps_rels_=""; ps_wait_=""
  if [ -n "$ps_qr_" ]; then
    ps_r_="$ps_qr_"; ps_qf_="$ps_wt_/$ps_qr_"
    if [ -f "$ps_wt_/$ps_r_" ] || [ -f "$ROOT/$ps_r_" ]; then ps_rels_="$ps_rels_$ps_r_
"; else ps_wait_="qa"; fi
  fi
  if [ "$ps_g1_" != skip ]; then
    ps_r_=""
    if [ "$ng_nf_" = 1 ] && [ "$ps_g1_" = 1 ]; then
      ps_sx_=""; [ "$ng_1k_" -ge 2 ] && ps_sx_="-p$ng_1k_"
      ps_r_="docs/reviews/s$ps_n_/$ng_1i_-code-review$ps_sx_.md"
    fi
    if [ -n "$ps_r_" ] && { [ -f "$ps_wt_/$ps_r_" ] || [ -f "$ROOT/$ps_r_" ]; }; then ps_rels_="$ps_rels_$ps_r_
"; else ps_wait_="${ps_wait_:+$ps_wait_ and }code-review"; fi
  fi
  [ -z "$ps_wait_" ] || { printf 'PERSIST-DEFERRED: %s waiting for %s\n' "$ps_i_" "$ps_wait_"; return 1; }
  ps_why_=""
  while IFS= read -r ps_r_; do
    [ -n "$ps_r_" ] || continue
    [ -f "$ps_wt_/$ps_r_" ] || { ps_why_="$ROOT/$ps_r_ is not in the frozen worktree $ps_wt_"; break; }
  done <<EOF
$ps_rels_
EOF
  ps_git_=(git --no-replace-objects -C "$ps_wt_")
  if [ -z "$ps_why_" ]; then
    "${ps_git_[@]}" rev-parse --git-dir > /dev/null 2>&1 < /dev/null || ps_why_="$ps_wt_ is not a git worktree"
  fi
  if [ -z "$ps_why_" ]; then
    ps_lk_="$("${ps_git_[@]}" rev-parse --git-path index.lock 2> /dev/null < /dev/null)"
    case "$ps_lk_" in /*) ;; *) ps_lk_="$ps_wt_/$ps_lk_" ;; esac
    [ ! -e "$ps_lk_" ] || ps_why_="$ps_lk_ exists in the frozen worktree $ps_wt_"
  fi
  # The persist set: every changed or untracked record path under docs/reviews/s<N>/ (record-only-diff.sh's partition:
  # a collectable *.py *.sh *.toml *.cfg conftest.py pytest.ini or a symlink is no record), without drafts and merge temps.
  set --
  if [ -z "$ps_why_" ]; then
    "${ps_git_[@]}" status --porcelain=v1 -z --no-renames --untracked-files=all > "$T/ps-status" 2> /dev/null < /dev/null \
      || ps_why_="git status failed in $ps_wt_"
  fi
  ps_bad_=""
  if [ -z "$ps_why_" ]; then
    while IFS= read -r -d '' ps_e_; do
      ps_p_="${ps_e_:3}"
      case "$ps_p_" in
        "docs/reviews/s$ps_n_/"*)
          case "$ps_p_" in */) ps_bad_="$ps_bad_ $ps_p_"; continue ;; esac
          [ ! -d "$ps_wt_/$ps_p_" ] || { ps_bad_="$ps_bad_ $ps_p_"; continue; }
          case "${ps_p_##*/}" in *.draft | *.merge-tmp.*) continue ;; esac
          case "${ps_p_##*/}" in *.py | *.sh | *.toml | *.cfg | conftest.py | pytest.ini) ps_bad_="$ps_bad_ $ps_p_"; continue ;; esac
          [ ! -L "$ps_wt_/$ps_p_" ] || { ps_bad_="$ps_bad_ $ps_p_"; continue; }
          set -- "$@" "$ps_p_" ;;
        *) ps_bad_="$ps_bad_ $ps_p_" ;;
      esac
    done < "$T/ps-status"
    [ -z "$ps_bad_" ] || ps_why_="the frozen worktree $ps_wt_ holds a change that is no review record:$ps_bad_"
  fi
  if [ -n "$ps_why_" ]; then printf 'PERSIST-REFUSED: %s\n' "$ps_why_"; return 1; fi
  # THE FREEZE (header: PERSIST-START), committing or not: HEAD is the gate-2 plan's sha or a records-only chain past it.
  if ! ps_freeze; then
    if [ "$PF_CLASS" = deferred ]; then printf 'PERSIST-DEFERRED: %s waiting for qa (%s, %s)\n' "$ps_i_" "$PF_WHY" "$PF_CMD"
    else PS_VOID=1; printf 'PERSIST-REFUSED: FREEZE-VOID: %s\n' "$PF_WHY"; fi
    return 1
  fi
  if [ "$#" -gt 0 ]; then
    # A live gate of this story (busy's nonce on one of its g3 plans) or an unreadable ledger: no commit under it.
    ps_ck_="$AI_DLC_SELF_DIR/gate-checkpoint.sh"; ps_bz_=""
    if [ ! -f "$ps_ck_" ] || ! ps_bz_="$(bash "$ps_ck_" --root "$ROOT" busy 2> /dev/null < /dev/null)"; then ps_bz_="UNREADABLE"; fi
    case "$ps_bz_" in
      '') ;;
      'OPEN unknown' | UNREADABLE) printf 'GATE3-QUEUED: %s (the gate ledger is unreadable)\n' "$ps_i_"; return 1 ;;
      *) for ps_f_ in "$ps_d_/$ps_i_-g3-p"*.plan; do
           [ -f "$ps_f_" ] && ng3_get "$ps_f_" nonce && [ "$NG3V" = "${ps_bz_#* }" ] || continue
           printf 'GATE3-QUEUED: %s (gate %s in flight, %s)\n' "$ps_i_" "${ps_bz_#* }" "${ps_bz_%% *}"; return 1
         done ;;
    esac
    ps_pre_="$("${ps_git_[@]}" rev-parse HEAD 2> /dev/null < /dev/null)"
    if ps_o_="$("${ps_git_[@]}" add -- "$@" 2>&1 < /dev/null && "${ps_git_[@]}" commit -q --only -m "records: story $ps_i_ gate 1 and gate 2 review records" -- "$@" 2>&1 < /dev/null)"; then :
    else
      "${ps_git_[@]}" reset -q -- "$@" > /dev/null 2>&1 < /dev/null
      printf 'PERSIST-REFUSED: commit failed: %s\n' "$(printf '%s\n' "$ps_o_" | sed -n '1p')"
      return 1
    fi
    ps_new_="$("${ps_git_[@]}" rev-parse HEAD 2> /dev/null < /dev/null)"
    printf 'PERSISTED: %s sha=%s parent=%s paths=%s\n' "$ps_i_" "$ps_new_" "$ps_pre_" "$#"
  fi
  return 0
}
# mrs_persist_start <review file>: after a MERGED:, UNCHANGED: or SERIAL-OK: line under --transcript-dir (header: PERSIST-START).
# With both gates' records of the story's current pass present, commits them in the frozen worktree and starts gate 3.
mrs_persist_start() {
  ps_rf_="$1"
  ps_s_="${1%/*}"; ps_s_="${ps_s_##*/}"
  case "$ps_s_" in s[0-9]*) ;; *) return 0 ;; esac
  ps_n_="${ps_s_#s}"
  case "$ps_n_" in *[!0-9]*) return 0 ;; esac
  ps_b_="${1##*/}"
  case "$ps_b_" in
    *-code-review*) ps_st_="${ps_b_%%-code-review*}" ;;
    *-qa-validation*) ps_st_="${ps_b_%%-qa-validation*}" ;;
    *) return 0 ;;
  esac
  if ! mrs_persist_do "$ps_n_" "$ps_st_"; then
    # A void freeze is cured by the re-pin, never by running this story's line: it is not printed.
    if [ "$PS_VOID" = 1 ]; then mrs_next_gate3 "$ps_rf_" "$ps_i_"; else mrs_next_gate3 "$ps_rf_"; fi
    return 0
  fi
  # START: the story's own NEXT-GATE3 line.
  NG3_ROWS="$T/ng3-rows"; : > "$NG3_ROWS"
  ps_all_="$(next_gate3 "$ps_n_" 2> /dev/null < /dev/null)" || ps_all_=""
  ps_line_=""
  while IFS= read -r ps_x_; do
    case "$ps_x_" in "next: scripts/ai-dlc/gate-transition.sh $ps_i_ 3 "*) ps_line_="$ps_x_" ;; esac
  done <<EOF
$ps_all_
EOF
  if [ -z "$ps_line_" ]; then
    while IFS= read -r ps_x_; do case "$ps_x_" in 'next: '*) printf '%s\n' "$ps_x_" ;; esac; done <<EOF
$ps_all_
EOF
    return 0
  fi
  g3_run "$ps_line_"
  # Every other story's line follows; this story's own line only when its start queued or refused.
  while IFS= read -r ps_x_; do
    case "$ps_x_" in
      'next: '*) [ "$ps_x_" != "$ps_line_" ] || [ "$G3O" != started ] || continue; printf '%s\n' "$ps_x_" ;;
    esac
  done <<EOF
$ps_all_
EOF
  return 0
}
# rec_idx_ok <idx>: 0 when <idx> may key a lead record, its own grammar beside idx_ok: any story index the lead
# dispatches under (`1-1`, `B1`, `B6-rebind`, `5-browser-smoke`), ASCII letters, digits, `_` and `-`, opening with a
# letter or digit. Never `/`, `.`, whitespace, a leading `-` or empty: the name is one path component under stories/.
# idx_ok stays STORY-BIND's grammar, so a digit-led slug-named review (`1-1-z`, `5-browser-smoke`) carries no index there.
rec_idx_ok() {
  case "$1" in '' | -* | *[!ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-]*) return 1 ;; esac
}
# THE LEAD RECORD (header: CHECK-SERIAL, THE LEAD'S RE-RUN): one file per story, `<git common dir>/ai-dlc/stories/<name>`,
# <name> `s<N>-<story-index>`, plain `key: value` lines. Its path and format live in these three helpers;
# dispatch-story.sh appends worktree:/deliverable: lines and validate-held-stories.sh reads the files directly. lead_record_path <repo or dir> <name> -> the path (0), or 1
# when <name> is not `s<digits>-<index>` (<index> by rec_idx_ok) or git names no common dir there.
lead_record_path() {
  case "$2" in s[0-9]*-?*) ;; *) return 1 ;; esac
  lr_n_="${2%%-*}"; lr_n_="${lr_n_#s}"; lr_i_="${2#*-}"
  case "$lr_n_" in '' | *[!0-9]*) return 1 ;; esac
  rec_idx_ok "$lr_i_" || return 1
  lr_c_="$(cd "$1" 2> /dev/null && unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR && git rev-parse --git-common-dir 2> /dev/null < /dev/null)" || return 1
  case "$lr_c_" in /*) ;; ?*) lr_c_="$(cd "$1" && cd "$lr_c_" 2> /dev/null && pwd -P)" || return 1 ;; *) return 1 ;; esac
  printf '%s/ai-dlc/stories/%s' "$lr_c_" "$2"
}
# common_dir_phys <path> -> the physical git common dir of <path> (0), or 1 when git names none there (header: THE
# LEAD CHECKOUT). One subshell: enter <path>, ask git, enter the answer (relative or absolute) and print pwd -P.
common_dir_phys() {
  ( cd "$1" 2> /dev/null && unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR && cdp_c_="$(git rev-parse --git-common-dir 2> /dev/null < /dev/null)" \
      && [ -n "$cdp_c_" ] && cd "$cdp_c_" 2> /dev/null && pwd -P )
}
# lead_checkout_only <path> <what>: REFUSED [owner: lead] unless <path>'s physical git common dir is this run's working
# directory's (header: THE LEAD CHECKOUT). The lead record lives under the lead checkout's common dir, so a reviewed or
# shard repository keyed elsewhere (a redirected gitfile, a clone, a run from another checkout) would read no record.
lead_checkout_only() {
  lc_h_="$(common_dir_phys .)" || lc_h_=""; lc_t_="$(common_dir_phys "$1")" || lc_t_=""
  [ -n "$lc_h_" ] && [ "$lc_h_" = "$lc_t_" ] \
    || refuse_to lead "$2 $1 keeps its git common dir at ${lc_t_:-<none>}, and this run's working directory $(pwd) keeps it at ${lc_h_:-<none>}, so the lead record cannot be read: run it again from the lead checkout (the repository the dev worktrees were added from); no re-dispatch is needed"
}
# slot_rel <dir as given> -> <dir>'s path below its worktree top (0); 1 when that path reads differently through the
# spelling given (logical) and physically (pwd -P), 3 when <dir> is not enterable or git names no top there. Both
# sides are taken RELATIVE TO THE TOP, never as absolute paths, so a checkout reached through a symlinked prefix
# (/tmp on macOS) is one path: the logical spelling must end in the physical path below the top.
slot_rel() {
  ( cd "$1" 2> /dev/null || exit 3
    sl_l_="$(pwd)"; sl_p_="$(pwd -P)"
    sl_t_="$(unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR; git rev-parse --show-toplevel 2> /dev/null < /dev/null)" && [ -n "$sl_t_" ] \
      && sl_t_="$(cd "$sl_t_" 2> /dev/null && pwd -P)" || exit 3
    case "$sl_p_" in "$sl_t_"/?*) sl_r_="${sl_p_#"$sl_t_"/}" ;; *) exit 3 ;; esac
    case "$sl_l_" in */"$sl_r_") ;; *) exit 1 ;; esac
    printf '%s' "$sl_r_" )
}
# shard_slot <shard dir as given> <what> -> SS_N, the sprint <N> of the lead record name s<N>-<idx> (header: THE
# PARTITION RECORD), read off the shard directory's own path below its worktree top, which must be exactly
# docs/reviews/s<N>/shards/<dir>. REFUSED [owner: lead] when the directory is reached through a symlink (a seat that
# moves it under another slot or out of shards/ and links it back would move the record name), and when the path
# names no slot: that is no lead-assigned shard directory, never a partition recorded before 0.995.0.
shard_slot() {
  SS_N=""
  ss_r_="$(slot_rel "$1")"; ss_c_=$?
  [ "$ss_c_" != 1 ] || refuse_to lead "$2 $1 is reached through a symlink: its path below the worktree top reads differently as given and physically, so the record name it derives is not the one the lead assigned. The shard directory must not be reached through a symlink: re-run from the lead checkout with the shard directory in place (no symlink); no re-dispatch is needed"
  [ "$ss_c_" = 0 ] || refuse_to lead "$2 $1 is not enterable or git names no worktree top there, so it names no lead record: re-run from the lead checkout with the shard directory in place (no symlink); no re-dispatch is needed"
  ss_t_="${ss_r_#docs/reviews/}"; ss_s_="${ss_t_%%/*}"; ss_b_="${ss_t_#"$ss_s_"/shards/}"
  case "$ss_b_" in "$ss_t_" | "" | */*) ;; *) SS_N="$(review_sprint "$ss_s_")" || SS_N="" ;; esac
  [ "$ss_t_" != "$ss_r_" ] && [ -n "$SS_N" ] \
    || refuse_to lead "$2 $1 sits at $ss_r_ below its worktree top, not at docs/reviews/s<N>/shards/<dir>, so it names no story record s<N>-<idx>: partition into the path implementation.md names (Gate-2 dispatch: partition-review-diff.sh --map, then --record-partition) and run from the lead checkout"
}
# lead_record_put <repo or dir> <name> <key> <value>: replaces <key>'s line (or appends it), keeping every other key.
lead_record_put() {
  lp_f_="$(lead_record_path "$1" "$2")" || return 1
  mkdir -p "${lp_f_%/*}" || return 1
  { [ ! -f "$lp_f_" ] || awk -v k="$3: " 'index($0, k) != 1' "$lp_f_"; printf '%s: %s\n' "$3" "$4"; } > "$lp_f_.tmp.$$" \
    && mv "$lp_f_.tmp.$$" "$lp_f_"
}
# lead_record_get <repo or dir> <name> <key> -> the value of <key>'s first line (0), or 1 when the file or key is absent.
lead_record_get() {
  lg_f_="$(lead_record_path "$1" "$2")" && [ -f "$lg_f_" ] || return 1
  awk -v k="$3: " 'index($0, k) == 1 { print substr($0, length(k) + 1); f = 1; exit } END { exit !f }' "$lg_f_"
}
# sr_qa_at <repo> <commit or empty> -> 0 with $T/qa-at-b holding the review repository's qa.md AT <commit> (tracked,
# `.claude/team-roles/` then `core/team-roles/`), else its on-disk copy in <repo>; SR_QA_AT names what was read (the
# bare on-disk path when no commit was given). 1, SR_QA_AT empty, when neither exists (header: CHECK-SERIAL, THE LEAD'S
# RE-RUN). SR_QA_TRK is 1 only when $T/qa-at-b is the tracked blob at <commit>, else 0.
# sr_era <sentinel> <base decides: 1 or 0> -> SR_ERA, after sr_qa_at, the one era decision of --check-serial's canonical
# lines and run record (header: CANONICAL RUN, LEGACY; THE RUN RECORD). With <base decides> 1 (--lead-range, qa.md a
# tracked blob at the dispatch base) that blob alone decides: `base` when it carries <sentinel>, else `legacy`.
# Otherwise `role` when ROLE_MD carries it (it can hold, never acquit), `absent` when sr_qa_at read no qa.md, `base`
# when the qa.md it read carries it, else `legacy`. Each caller maps `absent` itself.
sr_era() {
  if [ "$2" = 1 ]; then
    if grep -qF -- "$1" "$T/qa-at-b"; then SR_ERA=base; else SR_ERA=legacy; fi
    return 0
  fi
  if grep -qF -- "$1" "$ROLE_MD"; then SR_ERA=role
  elif [ -z "$SR_QA_AT" ]; then SR_ERA=absent
  elif grep -qF -- "$1" "$T/qa-at-b"; then SR_ERA=base
  else SR_ERA=legacy; fi
}
sr_qa_at() {
  SR_QA_AT=""; SR_QA_TRK=0
  [ -n "$1" ] || return 1
  if [ -n "$2" ]; then
    for sq_p_ in ".claude/team-roles/$ROLE_NAME" "core/team-roles/$ROLE_NAME"; do
      git --no-replace-objects -C "$1" cat-file -e "${2}:${sq_p_}" 2> /dev/null < /dev/null || continue
      git --no-replace-objects -C "$1" show "${2}:${sq_p_}" > "$T/qa-at-b" 2> /dev/null < /dev/null || return 1
      SR_QA_AT="$sq_p_ at $2"; SR_QA_TRK=1; return 0
    done
  fi
  for sq_p_ in "$1/.claude/team-roles/$ROLE_NAME" "$1/core/team-roles/$ROLE_NAME"; do
    [ -r "$sq_p_" ] || continue
    cp "$sq_p_" "$T/qa-at-b" || return 1
    SR_QA_AT="$sq_p_"; [ -z "$2" ] || SR_QA_AT="$sq_p_ (on disk, untracked at $2)"; return 0
  done
  return 1
}
# ss_bound <args...>: sprint-status.sh beside this script, in this shell's subshell, with the seat's schema override
# ignored, so STORY-BIND reads stories_dir from the schema the install ships (header: THE EXEMPTION). AI_DLC_PROJECT_ROOT
# is ignored for the same reason: in the consumer layout it is what locates .claude/schemas/, so a seat-set root would
# choose the schema; without it sprint-status.sh walks up from its own install path.
ss_bound() { ( unset AI_DLC_SPRINT_STATUS_SCHEMA AI_DLC_PROJECT_ROOT; . "$cg_ss_" && ss_main "$@" ); }
# stem_rows <entry keys, one per line>: THE ROW STEM RULE (BL-956), the one helper every STORY-BIND site that binds a
# view row by its KEY calls, each after the literal story_idx_ok rule. Prints, one per line, each key whose
# sprint-stripped stem is `story-<cg_i_>` under the REVIEW's sprint cg_n_ (never the view's), as sprint-status.sh
# stem-names decides it, so no second key grammar exists here; non-zero when that gives no answer.
# A caller tests a key's membership in the printed set as a literal string. THE DECLARED-ROW RULE asks the same seam
# under other indexes through stem_rows_at: F3 (a key's other readings) and F4 (its sprint slot).
stem_rows() { stem_rows_at "$1" "$cg_i_"; }
# stem_rows_at <entry keys> <idx>: stem_rows for another index <idx>, the seam THE DECLARED-ROW RULE asks of a key's
# other readings (F3) and of its sprint slot (F4).
stem_rows_at() { [ -n "$1" ] || return 0; ss_bound stem-names --sprint "$cg_n_" --keys "$1" "$2" < /dev/null; }
# THE DECLARED-ROW RULE (BL-1258, header: THE EXEMPTION): the fallback STORY-BIND tries, after the literal and the row
# stem rule both fail, for --story story-<idx>-<digit-led slug>.md. dr_f1 <basename> is F1, a pure literal test (no
# pattern is built from the index): 0 when <basename> opens `story-<cg_i_>-`, the rest opens with a digit and ends `.md`.
dr_f1() {
  df_p_="story-$cg_i_-"
  [ "${1:0:${#df_p_}}" = "$df_p_" ] || return 1
  df_r_="${1:${#df_p_}}"
  case "$df_r_" in [0-9]*.md) return 0 ;; esac
  return 1
}
# dr_under <basename>: 0 when <basename> is `story-<cg_i_>.md` or opens `story-<cg_i_>-`, whatever its slug (F5 and the
# history's file lines under the rule), compared literally.
dr_under() {
  du_p_="story-$cg_i_"
  [ "$1" = "$du_p_.md" ] || [ "${1:0:${#du_p_}+1}" = "$du_p_-" ]
}
# dr_f3_bad <keys>: F3. Prints each key that stem_rows_at reads under ANOTHER reading of --story's basename: every leading
# run of its `-` components after `story-` (`.md` dropped) that idx_ok accepts (story-4-1-903b-w.md reads 4, 4-1,
# 4-1-903b), the index itself excepted. One stem-names call per reading; non-zero when one gives no answer.
dr_f3_bad() {
  d3_n_="${STORY_F##*/}"; d3_n_="${d3_n_#story-}"; d3_n_="${d3_n_%.md}"; d3_a_=""
  while :; do
    d3_a_="${d3_a_:+$d3_a_-}${d3_n_%%-*}"
    idx_ok "$d3_a_" || return 0
    if [ "$d3_a_" != "$cg_i_" ]; then stem_rows_at "$1" "$d3_a_" || return 1; fi
    [ "$d3_n_" != "${d3_n_#*-}" ] || return 0
    d3_n_="${d3_n_#*-}"
  done
}
# dr_f4_ok <key>: F4, 0 when the slot after `story-` in <key> is the review's sprint: stem_rows_at for the rest of the
# key prints the key itself (one stem-names call, so the sprint slot's spelling stays sprint-status.sh's).
dr_f4_ok() {
  d4_o_="$(stem_rows_at "$1" "${1#story-*-}")" && [ "$d4_o_" = "$1" ]
}
# dr_bind: F2-F5 over --story (cg_sr_) and its row cg_rk_; sets cg_fb_=1 when it binds, else REFUSES with the index
# message (cg_ix_) as prefix, naming the condition that failed, then the remedy (cg_im_).
dr_bind() {
  db_x_="$cg_ix_; the view's row ${cg_rk_:-<none>} names it, and"
  [ -n "$cg_rk_" ] \
    || refuse_to "$cg_o_" "$db_x_ no single row with a status names it at $cg_z_; $cg_im_"
  [ -n "$cg_b_" ] \
    || refuse_to "$cg_o_" "$db_x_ no --base was given, so no other entry under the index can be ruled out at the base; $cg_im_"
  # F2: the row, in list-stories at <frozen>, declares --story by `file:` and resolves to it.
  db_lz_="$(ss_bound list-stories --ref "$cg_z_" --root "$cg_r_" 2>&1 < /dev/null)" \
    || refuse_to "$cg_o_" "$db_x_ the implementation view gives no answer at $cg_z_ (${db_lz_##*$'\n'}); $cg_im_"
  db_d_="$(awk -F'\t' -v k="$cg_rk_" '$1 == k { print $3 "\t" $4; exit }' <<<"$db_lz_")"
  db_dd_="${db_d_%%$'\t'*}"
  [ "${db_d_#*$'\t'}" = "$cg_sr_" ] && [ "${db_dd_##*/}" = "${cg_sr_##*/}" ] \
    || refuse_to "$cg_o_" "$db_x_ that row does not declare it by 'file:' (declared ${db_dd_:--}); a row that names it only through its key binds no digit-led slug; $cg_im_"
  # F3: the key reads no other index of --story's name.
  db_3_="$(dr_f3_bad "$cg_rk_" 2>&1)" \
    || refuse_to "$cg_o_" "$db_x_ its key cannot be read under the other indexes of that name (${db_3_##*$'\n'}); $cg_im_"
  [ -z "$db_3_" ] \
    || refuse_to "$cg_o_" "$db_x_ its key reads another index of ${cg_sr_##*/}, so the name binds that index, not $cg_i_; $cg_im_"
  # F4: the key's slot after `story-` is the review's sprint.
  dr_f4_ok "$cg_rk_" \
    || refuse_to "$cg_o_" "$db_x_ its key carries no sprint-$cg_n_ slot right after 'story-'; $cg_im_"
  # F5: no other entry at <base> or <frozen> names a file under the index, by a literal basename of any slug or by its key.
  db_lb_="$(ss_bound list-stories --ref "$cg_b_" --root "$cg_r_" 2>&1 < /dev/null)" \
    || refuse_to "$cg_o_" "$db_x_ the implementation view gives no answer at $cg_b_ (${db_lb_##*$'\n'}); $cg_im_"
  db_ok_=""
  for db_ref_ in "$cg_b_" "$cg_z_"; do
    if [ "$db_ref_" = "$cg_b_" ]; then db_l_="$db_lb_"; else db_l_="$db_lz_"; fi
    while IFS=$'\t' read -r db_k_ db_s_ db_dd_ db_p_; do
      [ -n "$db_k_" ] && [ "$db_p_" != "$cg_sr_" ] && [ "${db_dd_##*/}" != "${cg_sr_##*/}" ] || continue
      { dr_under "${db_dd_##*/}" || dr_under "${db_p_##*/}"; } \
        && refuse_to "$cg_o_" "$db_x_ the view's entry $db_k_ (status $db_s_, file $db_dd_, resolved $db_p_) names another file under index $cg_i_ at $db_ref_; $cg_im_"
      db_ok_="$db_ok_$db_k_"$'\n'
    done <<<"$db_l_"
  done
  db_5_="$(stem_rows "$db_ok_" 2>&1)" \
    || refuse_to "$cg_o_" "$db_x_ the view's keys cannot be read under that index (${db_5_##*$'\n'}); $cg_im_"
  [ -z "$db_5_" ] \
    || refuse_to "$cg_o_" "$db_x_ the view's entry ${db_5_%%$'\n'*} is keyed under index $cg_i_ at --base $cg_b_ or frozen; $cg_im_"
  cg_fb_=1
}

# pr_record <qa shard-dir>: `--record-partition`, written through the lead-record helpers above (the one copy of the
# record's path and format). Run by the lead right after the gate-2 partition writes the shard
# directory and before any QA is dispatched, so the manifest it copies is the partition's own. Writes the story's
# partition-base, partition-sha (the manifest's base and sha) and qa-era (`held` or `legacy`: qa.md as installed AT
# THE BASE, tracked first, else on disk in the manifest's worktree now; neither readable is `held`) into the record
# named by the shard directory's physical `docs/reviews/s<N>/shards/` parent and its <idx>. A re-partition replaces
# these three keys and touches no other.
pr_record() {
  [ "$#" -eq 1 ] && [ -n "$1" ] || refuse "usage: merge-review-shards.sh --record-partition <qa shard-dir>"
  pr_d_="${1%/}"
  [ -d "$pr_d_" ] || refuse "shard directory $pr_d_ does not exist; run partition-review-diff.sh --map ... --shard-dir <it> first"
  pr_l_="$pr_d_"; pr_d_="$(cd "$pr_d_" && pwd -P)" || refuse "shard directory $1 is not enterable"
  lead_checkout_only "$pr_d_" "--record-partition: the shard directory"
  shard_slot "$pr_l_" "--record-partition: the shard directory"; pr_n_="$SS_N"
  MF="$pr_d_/.manifest"
  [ -f "$MF" ] || refuse "no manifest at $MF; --record-partition runs right after the partition writes it"
  for k in worktree base sha; do
    [ "$(awk -F'\t' -v k="$k" '$1 == k { n++ } END { print n + 0 }' "$MF")" = 1 ] || refuse "$MF carries no single '$k' line"
  done
  pr_wt_="$(mf worktree)"; pr_b_="$(mf base)"; pr_s_="$(mf sha)"
  for pr_x_ in "$pr_b_" "$pr_s_"; do
    case "$pr_x_" in *[!0-9a-f]*|"") refuse "$MF names '$pr_x_', not a full hex object name" ;; esac
    git --no-replace-objects -C "$pr_wt_" rev-parse -q --verify "${pr_x_}^{commit}" > /dev/null 2>&1 < /dev/null \
      || refuse "$pr_x_ is not a commit in the manifest's worktree $pr_wt_"
  done
  pr_sb_="${pr_d_##*/}"; pr_12_="$(printf '%s' "$pr_s_" | cut -c1-12)"
  case "$pr_sb_" in
    *-qa-validation-"$pr_12_") pr_i_="${pr_sb_%-qa-validation-"$pr_12_"}" ;;
    *-qa-validation-"$pr_12_"-p*) pr_i_="${pr_sb_%-qa-validation-"$pr_12_"-p*}" ;;
    *) refuse "shard directory $pr_sb_ is not <idx>-qa-validation-<sha12>[-p<M>] for the manifest's sha $pr_s_" ;;
  esac
  rec_idx_ok "$pr_i_" || refuse "shard directory $pr_sb_ names no story index"
  pr_e_=held; pr_at_=""
  for pr_p_ in .claude/team-roles/qa.md core/team-roles/qa.md; do
    git --no-replace-objects -C "$pr_wt_" cat-file -e "${pr_b_}:${pr_p_}" 2> /dev/null < /dev/null || continue
    pr_at_=1; git --no-replace-objects -C "$pr_wt_" show "${pr_b_}:${pr_p_}" 2> /dev/null < /dev/null | grep -qF -- 'column-0 `Canonical run:`' || pr_e_=legacy
    break
  done
  if [ -z "$pr_at_" ]; then
    for pr_p_ in .claude/team-roles/qa.md core/team-roles/qa.md; do
      [ -r "$pr_wt_/$pr_p_" ] || continue
      grep -qF -- 'column-0 `Canonical run:`' "$pr_wt_/$pr_p_" || pr_e_=legacy
      break
    done
  fi
  pr_nm_="s$pr_n_-$pr_i_"
  # THE RUN RECORD's era (header: CANONICAL RUN, THE RUN RECORD), read at the base as qa-era is; unreadable is held.
  pr_re_="$(era_at "$pr_wt_" "$pr_b_" "$RUN_SENTINEL")"; [ "$pr_re_" = legacy ] || pr_re_=held
  lead_record_put "$pr_d_" "$pr_nm_" "partition-base.$pr_sb_" "$pr_b_" && lead_record_put "$pr_d_" "$pr_nm_" "partition-sha.$pr_sb_" "$pr_s_" \
    && lead_record_put "$pr_d_" "$pr_nm_" "qa-era.$pr_sb_" "$pr_e_" && lead_record_put "$pr_d_" "$pr_nm_" "run-era.$pr_sb_" "$pr_re_" \
    || refuse "cannot write the partition record $pr_nm_ under the git common dir of $pr_d_"
  printf 'RECORDED: %s partition-base=%s partition-sha=%s qa-era=%s run-era=%s\n' "$(lead_record_path "$pr_d_" "$pr_nm_")" "$pr_b_" "$pr_s_" "$pr_e_" "$pr_re_"
}

# era_at <worktree> <commit> <sentinel> -> `held` or `legacy` when qa.md AT <commit> (tracked, `.claude/team-roles/`
# then `core/team-roles/`) carries <sentinel> or not, else the same of its on-disk copy in <worktree>; `none` when
# neither is readable. Each caller decides what `none` means (header: CANONICAL RUN, THE RUN RECORD).
era_at() {
  for ea_p_ in .claude/team-roles/qa.md core/team-roles/qa.md; do
    git --no-replace-objects -C "$1" cat-file -e "${2}:${ea_p_}" 2> /dev/null < /dev/null || continue
    if git --no-replace-objects -C "$1" show "${2}:${ea_p_}" 2> /dev/null < /dev/null | grep -qF -- "$3"; then echo held; else echo legacy; fi
    return 0
  done
  for ea_p_ in .claude/team-roles/qa.md core/team-roles/qa.md; do
    [ -r "$1/$ea_p_" ] || continue
    if grep -qF -- "$3" "$1/$ea_p_"; then echo held; else echo legacy; fi
    return 0
  done
  echo none
}
# rr_summary <capture> -> the run's summary line (0), or 1 when the capture carries none (header: THE RUN RECORD). OSC
# (ESC ] ... BEL) and SGR escapes and CRs stripped; a vitest run's last `Test Files` line joined to the `Tests` line
# after it with `; `, else pytest's last session line (`=== ... passed|failed|error ... in <n>s`), else the last line
# carrying canon_gate's count that is no per-test line (no `::`, no ` PASSED`/` FAILED` with a `[ NN%]` progress tail);
# leading and trailing runs of `=` and whitespace stripped from each part.
rr_summary() {
  awk -v esc="$(printf '\033')" -v bel="$(printf '\007')" '
    function trim(s) { sub(/^[[:space:]=]+/, "", s); sub(/[[:space:]=]+$/, "", s); return s }
    { gsub(esc "\\][^" bel "]*" bel, ""); gsub(esc "\\[[0-9;?]*[A-Za-z]", ""); gsub(/\r/, ""); l[NR] = $0
      if ($0 ~ /^=+ .*(passed|failed|errors?).* in [0-9.]+s/) ps = NR
      if (tolower($0) ~ /[0-9]+[[:space:]]+(passed|failed|collected|errors?)([^a-z]|$)/ && $0 !~ /::/ && $0 !~ /( PASSED| FAILED).*\[ *[0-9]+%\]/) c = NR
      if ($0 ~ /^[[:space:]]*Test Files[[:space:]]/) tf = NR }
    END { if (tf) { s = trim(l[tf]); if (l[tf + 1] ~ /^[[:space:]]*Tests[[:space:]]/) s = s "; " trim(l[tf + 1]) }
          else if (ps) s = trim(l[ps])
          else if (c) s = trim(l[c])
          if (s == "") exit 1
          print s }' "$1"
}
# rr_norm <text> -> the text with backticks and `=` removed, whitespace collapsed and trimmed: the one comparison form
# of a recorded result and a `Canonical result:` value.
rr_norm() {
  awk '{ gsub(/[`=\r]/, ""); gsub(/[[:space:]]+/, " "); sub(/^ /, ""); sub(/ $/, ""); print }' <<<"$1"
}
# rr_quote <arg...> -> RR_Q, the argv as one shell line a seat can copy and re-run: an argument of only
# [A-Za-z0-9_./=:,+@-] bare, any other single-quoted (an embedded ' as '\''), joined by one space. Not `printf %q`: its
# `a\ and\ b` is read by RUN-FILTER's marker scan as the marker `a\`, while `'a and b'` is read as `a and b`, the value
# a conventions file's `-m "a and b"` declares. No fork.
rr_quote() {
  local a sq="'" rp="'\\''"
  RR_Q=""
  for a in "$@"; do
    case "$a" in ''|*[!A-Za-z0-9_./=:,+@-]*) a="'${a//$sq/$rp}'" ;; esac
    RR_Q="$RR_Q${RR_Q:+ }$a"
  done
}
# rr_record <qa shard-dir | serial review file> [--dir <subdir>] -- <invocation...>: `--record-run` (header: THE RUN
# RECORD). Runs the invocation in the frozen worktree and writes its summary line into the lead's story record.
rr_record() {
  rr_u_="usage: merge-review-shards.sh --record-run <qa shard-dir> [--dir <relative subdir>] -- <invocation...> | --record-run <serial review file> --frozen <go-signal sha> [--dir <relative subdir>] -- <invocation...>"
  [ "$#" -ge 1 ] && [ -n "$1" ] || refuse "$rr_u_"
  rr_a_="$1"; shift; rr_sub_=""; rr_fz_=""
  while [ "${1:-}" = --dir ] || [ "${1:-}" = --frozen ]; do
    [ "$#" -ge 2 ] && [ -n "$2" ] || refuse "$rr_u_"
    if [ "$1" = --dir ]; then rr_sub_="$2"; else rr_fz_="$2"; fi
    shift 2
  done
  [ "${1:-}" = -- ] && [ "$#" -ge 2 ] || refuse "$rr_u_"
  shift
  [ -z "$rr_sub_" ] || case "/$rr_sub_/" in //*|*/../*) refuse "--record-run --dir '$rr_sub_' is absolute or climbs out with '..'; name the subdirectory of the frozen worktree the canonical run starts in" ;; esac
  if [ -d "$rr_a_" ]; then
    [ -z "$rr_fz_" ] || refuse "--record-run --frozen is read only with a serial review file; a shard directory's frozen sha is its manifest's"
    rr_l_="${rr_a_%/}"; rr_d_="$(cd "$rr_l_" && pwd -P)" || refuse "shard directory $rr_a_ is not enterable"
    lead_checkout_only "$rr_d_" "--record-run: the shard directory"
    shard_slot "$rr_l_" "--record-run: the shard directory"; rr_n_="$SS_N"
    MF="$rr_d_/.manifest"
    [ -f "$MF" ] || refuse "no manifest at $MF; --record-run takes the shard directory the gate-2 partition wrote"
    for k in worktree sha; do
      [ "$(awk -F'\t' -v k="$k" '$1 == k { n++ } END { print n + 0 }' "$MF")" = 1 ] || refuse "$MF carries no single '$k' line"
    done
    rr_wt_="$(mf worktree)"; rr_s_="$(mf sha)"
    case "$rr_s_" in *[!0-9a-f]*|"") refuse "$MF names '$rr_s_', not a full hex object name" ;; esac
    rr_sb_="${rr_d_##*/}"; rr_12_="$(printf '%s' "$rr_s_" | cut -c1-12)"
    case "$rr_sb_" in
      *-qa-validation-"$rr_12_") rr_i_="${rr_sb_%-qa-validation-"$rr_12_"}" ;;
      *-qa-validation-"$rr_12_"-p*) rr_i_="${rr_sb_%-qa-validation-"$rr_12_"-p*}" ;;
      *) refuse "shard directory $rr_sb_ is not <idx>-qa-validation-<sha12>[-p<M>] for the manifest's sha $rr_s_" ;;
    esac
    rr_rp_="$rr_d_"; rr_k_="run.$rr_sb_"
  else
    # A serial review file: it need not exist yet, its docs/reviews/s<N>/ directory must, in the frozen worktree.
    rr_pd_="$(cd "$(dirname "$rr_a_")" 2> /dev/null && pwd -P)" || refuse "the directory of $rr_a_ does not exist; --record-run takes the shard directory or the serial validation file's path at docs/reviews/s<N>/ in the frozen worktree"
    rr_wt_="$(cd "$rr_pd_" && unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR && git rev-parse --show-toplevel 2> /dev/null < /dev/null)" \
      || refuse "$rr_a_ is not inside a git worktree; --record-run takes the serial validation file's path in the frozen worktree"
    lead_checkout_only "$rr_wt_" "--record-run: the review's repository"
    rr_n_="$(review_sprint "$(dirname "$rr_a_")")" && [ "$rr_pd_" = "$(cd "$rr_wt_" && pwd -P)/docs/reviews/s$rr_n_" ] \
      || refuse "$rr_a_ is not at docs/reviews/s<N>/ in its own repository $rr_wt_; pass the validation file's path qa.md names"
    rr_sb_="$(basename "$rr_a_")"; rr_i_=""
    case "$rr_sb_" in
      ?*-qa-validation.md) rr_i_="${rr_sb_%-qa-validation.md}" ;;
      ?*-qa-validation-p*.md) rr_i_="${rr_sb_%-qa-validation-p*.md}" ;;
    esac
    # The frozen sha is the go-signal sha the lead sent, taken literally and never resolved, so the HEAD check below
    # compares the worktree against it (a sha read off the worktree's own HEAD would compare HEAD with HEAD).
    case "$rr_fz_" in
      "") refuse "--record-run on a serial review file takes --frozen <the full go-signal sha>; $rr_u_" ;;
      *[!0-9a-f]*) refuse "--record-run --frozen '$rr_fz_' is not a full lowercase hex sha; pass the full sha of the gate-2 go-signal" ;;
    esac
    { [ "${#rr_fz_}" = 40 ] || [ "${#rr_fz_}" = 64 ]; } || refuse "--record-run --frozen '$rr_fz_' is not a full sha; pass the full sha of the gate-2 go-signal"
    rr_s_="$rr_fz_"; rr_rp_="$rr_wt_"; rr_k_="run.$rr_sb_"
  fi
  rec_idx_ok "$rr_i_" || refuse "$rr_a_ names no story index the lead record can be keyed on"
  rr_nm_="s$rr_n_-$rr_i_"
  rr_f_="$(lead_record_path "$rr_rp_" "$rr_nm_")" || refuse "--record-run: '$rr_nm_' names no lead record under the git common dir of $rr_rp_"
  # The run tests the frozen tree only when the worktree's HEAD is the frozen sha; untracked files never refuse.
  rr_h_="$(git --no-replace-objects -C "$rr_wt_" rev-parse -q --verify HEAD 2> /dev/null < /dev/null)" || rr_h_=""
  [ -n "$rr_s_" ] && [ "$rr_h_" = "$rr_s_" ] \
    || refuse "--record-run: the frozen worktree $rr_wt_ is at HEAD ${rr_h_:-<none>}, not the frozen sha ${rr_s_:-<none>}, so the run would test other code; nothing was recorded. Check out the frozen sha there (nothing else mutates the frozen worktree) and run it again"
  rr_wd_="$rr_wt_${rr_sub_:+/$rr_sub_}"
  [ -d "$rr_wd_" ] || refuse "--record-run: $rr_wd_ is not a directory of the frozen worktree; nothing was recorded"
  # RECORD = CHECK (header: THE RUN RECORD): the invocation is held, before it runs, to the RUN-FILTER run_bind
  # applies to its record, under the conventions file the check half reads in this same frozen worktree.
  rr_quote "$@"; rr_inv_="${RR_Q//$'\n'/ }"
  # The check half's resolution (AI_DLC_SELF_DIR, RO): this script's own directory, made absolute, so mrs_sib's `.`
  # never searches PATH for a slashless name.
  case "${BASH_SOURCE[0]}" in */*) rr_ro_="${BASH_SOURCE[0]%/*}" ;; *) rr_ro_=. ;; esac
  rr_ro_="$(cd "$rr_ro_" && pwd)/record-only-diff.sh" || refuse "--record-run: this script's directory is not enterable; nothing was run or recorded"
  [ -f "$rr_ro_" ] || refuse "--record-run: record-only-diff.sh is not beside this script at $rr_ro_; the canonical-run check reads its grammar there; nothing was run or recorded"
  rr_cv_=""; [ ! -r "$rr_wt_/docs/coding-conventions.md" ] || rr_cv_="$rr_wt_/docs/coding-conventions.md"
  # RUN-FILTER only, the one rule run_bind holds the recorded invocation to; RUN-SHAPE is read at check time on the
  # review's `Canonical run:` value, where a trailing count can make a runner-less invocation a run.
  rr_pf_="$(mrs_sib "$rr_ro_" ro_main run-filter "\`$rr_inv_\`" ${rr_cv_:+"$rr_cv_"} 2>&1 < /dev/null)" \
    || refuse "--record-run: the check half would refuse this record: \`$rr_inv_\` ${rr_pf_%%$'\n'*} (record-only-diff.sh RUN-FILTER, the rule run_bind holds the recorded invocation to); nothing was run or recorded"
  rr_t_="$(mktemp -d "${TMPDIR:-/tmp}/record-run.XXXXXX")" || refuse "--record-run: mktemp failed"
  rr_cap_="$rr_t_/capture.txt"
  ( cd "$rr_wd_" && exec "$@" ) > "$rr_cap_" 2>&1 < /dev/null; rr_rc_=$?
  # The exit is recorded and never refused on: a PASS may carry the story's permitted pre-existing failures.
  rr_res_="$(rr_summary "$rr_cap_")" \
    || refuse "--record-run: the run exited $rr_rc_ and its output ($rr_cap_) carries no summary line with a count, so it timed out, was interrupted or never finished; nothing was recorded. Run it again to completion"
  lead_record_put "$rr_rp_" "$rr_nm_" "$rr_k_.sha" "$rr_s_" && lead_record_put "$rr_rp_" "$rr_nm_" "$rr_k_.exit" "$rr_rc_" \
    && lead_record_put "$rr_rp_" "$rr_nm_" "$rr_k_.dir" "$rr_wd_" && lead_record_put "$rr_rp_" "$rr_nm_" "$rr_k_.invocation" "$rr_inv_" \
    && lead_record_put "$rr_rp_" "$rr_nm_" "$rr_k_.result" "$rr_res_" \
    || refuse "--record-run: cannot write the run record $rr_f_"
  printf 'RECORDED-RESULT: %s\n' "$rr_res_"
  printf 'RECORDED-RUN: %s (in %s, sha %s)\n' "$rr_inv_" "$rr_wd_" "$rr_s_"
  printf 'RECORDED-CAPTURE: %s (exit %s, record %s key %s)\n' "$rr_cap_" "$rr_rc_" "$rr_f_" "$rr_k_"
}
# run_bind <file> <owner> <Canonical result: value> <conventions file or empty> <Canonical run: value>: THE RUN RECORD's binding (header), on canon_gate's
# run branch. The caller sets RB_ERA (`legacy` acquits), RB_AT (named in the LEGACY line), RB_REPO and RB_NAME (the
# lead record), RB_KEY (this pass's run key), RB_SHA (this pass's frozen sha), RB_WT (the repository the frozen sha is
# read in), RB_ARG (the --record-run operand the remedy names) and RB_FZ (the serial form's --frozen sha, empty for a
# shard directory).
run_bind() {
  if [ "$RB_ERA" = legacy ]; then
    printf 'LEGACY: canonical-run record not checked: %s prescribes no %s line\n' "$RB_AT" "$RUN_SENTINEL"; return 0
  fi
  rb_rr_="merge-review-shards.sh --record-run $RB_ARG${RB_FZ:+ --frozen $RB_FZ} [--dir <subdir>] --<the canonical invocation>, run from the lead checkout, and copy its RECORDED-RESULT line verbatim and alone into 'Canonical result:'"
  rb_f_=""; [ -z "$RB_NAME" ] || [ -z "$RB_SHA" ] || rb_f_="$(lead_record_path "$RB_REPO" "$RB_NAME")" || rb_f_=""
  [ -n "$rb_f_" ] || refuse_to "$2" "$1 reads PASS, and its canonical run cannot be looked up: no lead record name or no frozen sha (record ${RB_NAME:-<none>}, sha ${RB_SHA:-<none>}); write the review at the path qa.md names with its reviewed-sha: line, and run $rb_rr_"
  # Every recorded run of the story, `<key>\t<sha>`, from the record's `run.<key>.sha` lines.
  rb_all_="$(awk '/^run\..*\.sha: / { k = $1; sub(/^run\./, "", k); sub(/\.sha:$/, "", k); print k "\t" $2 }' "$rb_f_" 2> /dev/null)" || rb_all_=""
  [ -n "$rb_all_" ] || refuse_to "$2" "$1 reads PASS, and no canonical run is recorded for this story ($rb_f_ holds none); run $rb_rr_"
  # This pass's own key at the frozen sha first, then any earlier pass's run at the same sha.
  rb_k_="$(awk -F'\t' -v k="${RB_KEY#run.}" -v s="$RB_SHA" '$1 == k && $2 == s { print $1; f = 1; exit } $2 == s && e == "" { e = $1 } END { if (!f && e != "") print e }' <<<"$rb_all_")"
  if [ -z "$rb_k_" ]; then
    rb_shas_="$(awk -F'\t' '{ printf "%s%s", (NR > 1 ? ", " : ""), $2 }' <<<"$rb_all_")"
    [ -n "$STORY_F" ] \
      || refuse_to "$2" "$1 reads PASS, and no canonical run is recorded at the frozen sha $RB_SHA (recorded at: $rb_shas_); an earlier pass's run is reused only over a record-only change, decided with --story: pass --story <story file>, or run $rb_rr_"
    rb_why_=""
    while IFS=$'\t' read -r rb_ek_ rb_es_; do
      # An earlier pass's run, reused when the change since it is record-only by the exemption's own predicate.
      rb_po_="$(mrs_sib "$RO" ro_main paths -C "$RB_WT" "$STORY_F" "$rb_es_" "$RB_SHA" 2>&1 < /dev/null)" && { rb_k_="$rb_ek_"; break; }
      rb_why_="$rb_why_; $rb_es_..$RB_SHA: ${rb_po_%%$'\n'*}"
    done <<<"$rb_all_"
    [ -n "$rb_k_" ] \
      || refuse_to "$2" "$1 reads PASS, and no canonical run is recorded at the frozen sha $RB_SHA, and no earlier pass's run is reusable (record-only-diff.sh paths${rb_why_}); an earlier pass's run is accepted only when it ran at this frozen sha or the change since it is record-only: run $rb_rr_"
  fi
  rb_rv_="$(lead_record_get "$RB_REPO" "$RB_NAME" "run.$rb_k_.result")" || rb_rv_=""
  rb_ri_="$(lead_record_get "$RB_REPO" "$RB_NAME" "run.$rb_k_.invocation")" || rb_ri_=""
  # The recorded invocation is held to the canonical profile as the `Canonical run:` line is (record-only-diff.sh RUN-FILTER).
  rb_rf_="$(mrs_sib "$RO" ro_main run-filter "\`$rb_ri_\`" ${4:+"$4"})" \
    || refuse_to "$2" "$1 reads PASS, and the recorded run (run.$rb_k_) invoked \`$rb_ri_\`, which $rb_rf_; run $rb_rr_ with the full collection"
  # The `Canonical run:` invocation (the span RUN-FILTER reads, record-only-diff.sh run-span) is the recorded one, so a
  # recorded replay of an old capture cannot stand behind a review naming the canonical command.
  rb_rs_="$(mrs_sib "$RO" ro_main run-span "$5")" || rb_rs_=""
  [ "$(rr_norm "$rb_rs_")" = "$(rr_norm "$rb_ri_")" ] \
    || refuse_to "$2" "$1 'Canonical run: \`$rb_rs_\`' is not the recorded run's invocation \`$rb_ri_\` (run.$rb_k_ in $rb_f_); copy the RECORDED-RUN invocation into 'Canonical run:', or run $rb_rr_"
  [ "$(rr_norm "$3")" = "$(rr_norm "$rb_rv_")" ] \
    || refuse_to "$2" "$1 'Canonical result: $3' is not the recorded run's result '$rb_rv_' (run.$rb_k_ in $rb_f_, sha $(awk -F'\t' -v k="$rb_k_" '$1 == k { print $2; exit }' <<<"$rb_all_")); copy the RECORDED-RESULT line verbatim and alone, commentary on the next line"
  return 0
}

canon_gate() {
  cg_f_="$1"; cg_o_="$2"; cg_r_="$3"; cg_b_="$4"; cg_z_="$5"; cg_c_="${6:-}"; cg_i_="${7:-}"; cg_n_="${8:-}"; cg_lw_="${9:-}"
  [ "$WORST" = PASS ] || return 0
  [ -f "$RO" ] || refuse_to lead "record-only-diff.sh is not beside this script at $AI_DLC_SELF_DIR; the canonical-run check reads its grammar there"
  cg_run_="$(mrs_sib "$RO" ro_main label 'Canonical run:' < "$cg_f_")" \
    || refuse_to "$cg_o_" "$cg_f_ reads PASS and carries no 'Canonical run:' line; a PASS waits for QA's own canonical full-collection run: write 'Canonical run: <invocation and working directory>' and 'Canonical result: <its summary line with counts>' (or 'Canonical run: none, <reason>' when the story's diff is record-only). A consumer whose overrides/ entry shadows qa.md's Validation Checklist adopts these two lines into it (the reconcile's HARD-OVERRIDE-DRIFT-SECTION adjudication)"
  # A value that is not a run (record-only-diff.sh RUN-SHAPE) is a no-run claim, however it is spelled.
  cg_x_=0
  if ! mrs_sib "$RO" ro_main run-shape "$cg_run_" ${cg_c_:+"$cg_c_"}; then
    cg_x_=1
    mrs_sib "$RO" ro_main none-reason "$cg_run_" 2>/dev/null; cg_nr_=$?
    [ "$cg_nr_" -ne 1 ] \
      || refuse_to "$cg_o_" "$cg_f_ 'Canonical run: $cg_run_' gives no reason; write 'none, <reason>' (accepted only on a record-only diff), 'none, <AC-id> waives it' (accepted only when the story at a lead-written base carries that AC's '## Canonical-run waivers' entry) or the run itself"
    [ -n "$STORY_F" ] && [ -n "$cg_b_" ] && [ -n "$cg_z_" ] \
      || refuse_to "$cg_o_" "$cg_f_ 'Canonical run: ${cg_run_:-<empty>}' records no run (no backticked invocation, \`\$ \` line or count; a wrapper is a run only when docs/coding-conventions.md declares it, with its options and a bare \`--\` before \`<pytest args>\`, and the run passes it only declared options), so it claims the record-only exemption, and no --story and --range were given to decide it; re-run with --story <story file> --range <base> <frozen>, or record the run"
  fi
  # STORY-BIND ON BOTH BRANCHES (header: THE EXEMPTION): the index and view-row binding below runs for a no-run claim
  # and for a run claim alike whenever --story and a frozen sha are given (the merge always has the manifest's sha), so
  # a run claim cannot carry another story's --story; THE DECLARED-ROW RULE (dr_bind, F5 included) runs on both too.
  # The one-story, history and record-only checks stay the exemption's.
  if [ "$cg_x_" = 1 ] || { [ -n "$STORY_F" ] && [ -n "$cg_z_" ]; }; then
    # STORY-BIND (header: THE EXEMPTION): --story is the story file the implementation view lists at <frozen>.
    [ -n "$cg_i_" ] && idx_ok "$cg_i_" \
      || refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption and its name carries no story index (<idx>-$DSUF.md or <idx>-$DSUF-p<M>.md, <idx> digits joined by '-', each with at most one trailing letter, or opening with a letter and carrying no '/', '.' or whitespace); write the review at the path qa.md names"
    [ -n "$cg_n_" ] \
      || refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption and its path carries no sprint (docs/reviews/s<N>/, the slot qa.md names); write the review at the path qa.md names"
    cg_sr_="$(ME=record-only-diff mrs_sib "$RO" ro_story_rel "$cg_r_" "$STORY_F" 2>&1)" \
      || refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption and --story $STORY_F is not a path inside the repository ($cg_sr_); pass the story file"
    cg_ss_="$AI_DLC_SELF_DIR/sprint-status.sh"
    [ -f "$cg_ss_" ] \
      || refuse_to "$cg_o_" "STORY-BIND: sprint-status.sh is not beside this script at $AI_DLC_SELF_DIR; the record-only exemption binds --story to its sprint-status row there"
    cg_row_="$(ss_bound story-status --ref "$cg_z_" --root "$cg_r_" "$cg_sr_" 2>&1 < /dev/null)"
    # THE INDEX (BL-956): --story carries the review's index literally, else the view's row naming --story at <frozen>
    # (the row read below) is keyed under that index (stem_rows), so `6-qa-validation.md` binds story-1-6-<slug>.md
    # when row story-<N>-6 names it. The row is not required at <base>. Else THE DECLARED-ROW RULE (BL-1258, header:
    # THE EXEMPTION) binds a digit-led slug, story-<idx>-<digit>...md, by the row that declares it by `file:` (dr_bind).
    cg_fb_=""; cg_rk_=""
    if ! story_idx_ok "${cg_sr_##*/}" "$cg_i_"; then
      cg_rk_="$(awk -F'\t' '$1 == "row" { n++; s = $2; k = $3 } END { if (n == 1 && s != "") { sub(/ \(.*$/, "", k); print k } }' <<<"$cg_row_")"
      cg_ix_="STORY-BIND: $cg_f_ claims the record-only exemption for story index $cg_i_, and --story $STORY_F is not story-$cg_i_.md or story-$cg_i_-*.md, or its slug opens with a digit (a longer index)"
      cg_im_="--story binds index $cg_i_ only as story-$cg_i_.md or story-$cg_i_-<slug>.md whose slug opens with no digit, by a view row at $cg_z_ whose key with the review's sprint stripped from the slot after 'story-' is story-$cg_i_, or, for story-$cg_i_-<digit-led slug>.md, by the row keyed story-$cg_n_-<...> that declares it by 'file:' and whose key reads no other index of that name, with no other entry naming a file under the index at --base or frozen; pass the lead's own story file for this review, or correct the view's row"
      if [ -n "$cg_rk_" ] && cg_sk_="$(stem_rows "$cg_rk_")" && [ "$cg_sk_" = "$cg_rk_" ]; then :
      elif dr_f1 "${cg_sr_##*/}"; then dr_bind
      else refuse_to "$cg_o_" "$cg_ix_; $cg_im_"; fi
    fi
    # Keyed on the `row` line naming an entry with a status, never on the exit: story-status exits 0
    # on a path no entry names.
    cg_rw_="$(awk -F'\t' '$1 == "row" { n++; s = $2; w = $3 } END { if (n == 1 && s != "") print "ok"; else if (n == 1) print w; else print "story-status printed " n + 0 " row line(s)" }' <<<"$cg_row_")"
    [ "$cg_rw_" = ok ] \
      || refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption, and --story $cg_sr_ is not a story the implementation view lists at $cg_z_ (${cg_rw_:-$cg_row_}); pass the lead's own story file for this review (implementation.md, the lead re-runs a serial QA's check), which the view must list at $cg_z_ under one row with a status, keyed for index $cg_i_ or, for a digit-led slug story-$cg_i_-<digit>...md, declaring it by 'file:' under the declared-row rule; on the no-run exemption claim STORY-BIND also holds --story's pairs to the index from --base to frozen, because inside the range the view is a record the dev writes, so a row moved there is no authority"
    STORY_F="$cg_sr_"
  fi
  if [ "$cg_x_" = 1 ]; then
    if [ "$cg_o_" = serial ]; then
      # The seat supplies its own range, so its base is held to a gate-1 base's shape (header).
      GIT_NO_REPLACE_OBJECTS=1 GIT_GRAFT_FILE=/dev/null/ai-dlc-no-grafts git -C "$cg_r_" merge-base --is-ancestor "$cg_b_" "$cg_z_" 2> /dev/null < /dev/null \
        || refuse_to "$cg_o_" "$cg_f_ claims the record-only exemption over --range $cg_b_ $cg_z_, and $cg_b_ is not an ancestor of $cg_z_; pass the base gate 1 used"
      cg_sb_="$(mrs_sib "$RO" ro_main story-base -C "$cg_r_" "$STORY_F" "$cg_b_" "$cg_z_" 2>&1)" \
        || refuse_to "$cg_o_" "$cg_f_ claims the record-only exemption over --range $cg_b_ $cg_z_, and $cg_b_ is not the story's gate-1 base ($cg_sb_); the exemption is decided over the WHOLE story, from the base gate 1 used, on every pass"
    fi
    # STORY-BIND, ONE STORY PER INDEX (header: THE EXEMPTION): no OTHER entry of the implementation view at <base> or at
    # <frozen> names a file under the review's index, by its declared `file:` or its resolved file, WHATEVER its status;
    # a view that gives no answer at either ref (absent, no `sprint:`, a `stories:` block that is not ok) is REFUSED,
    # never read as "nothing listed". It runs after the serial base checks, so a base that is no gate-1 base is refused
    # with that remedy, not this one. THE DECLARED-ROW RULE does not widen it: the rule's own F5 reads both ends wider.
    for cg_ref_ in "$cg_b_" "$cg_z_"; do
      cg_ls_="$(ss_bound list-stories --ref "$cg_ref_" --root "$cg_r_" 2>&1 < /dev/null)" \
        || refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption for story index $cg_i_, and the implementation view gives no answer at $cg_ref_ (${cg_ls_##*$'\n'}), so the stories under that index are unknown; the exemption is decided only over a range whose view lists the sprint's stories at both ends"
      # THE ROW STEM RULE (BL-956): the keys of the entries naming a file that is not --story, asked of stem_rows once
      # per ref; an entry under one of them counts for the index as a literal basename does. An entry naming NO file
      # (no declared and no resolved file) is not a candidate: at a base before --story existed, --story's own key-only
      # row resolves to nothing, and counting it would refuse a story that bound before BL-956 (receipt-bl956.sh
      # lit-keyonly). Such a row names no other story, so the literal rule never counted it either.
      cg_ok_=""
      while IFS=$'\t' read -r cg_ck_ cg_cs_ cg_cd_ cg_cp_; do
        [ -n "$cg_ck_" ] && [ "$cg_cp_" != "$STORY_F" ] && [ "${cg_cd_##*/}" != "${STORY_F##*/}" ] && { [ "$cg_cp_" != - ] || [ "$cg_cd_" != - ]; } \
          && cg_ok_="$cg_ok_$cg_ck_"$'\n'
      done <<<"$cg_ls_"
      cg_sk_="$(stem_rows "$cg_ok_" 2>&1)" \
        || refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption for story index $cg_i_, and the implementation view's keys at $cg_ref_ cannot be read under that index (${cg_sk_##*$'\n'}); the exemption is decided only where every entry's index is known"
      while IFS=$'\t' read -r cg_k_ cg_s_ cg_d_ cg_p_; do
        { [ "${cg_d_##*/}" != "${STORY_F##*/}" ] && story_idx_ok "${cg_d_##*/}" "$cg_i_"; } \
          || { [ "$cg_p_" != "$STORY_F" ] && story_idx_ok "${cg_p_##*/}" "$cg_i_"; } \
          || { [ "$cg_p_" != "$STORY_F" ] && [ "${cg_d_##*/}" != "${STORY_F##*/}" ] && [ -n "$cg_k_" ] && case $'\n'"$cg_sk_"$'\n' in *$'\n'"$cg_k_"$'\n'*) : ;; *) false ;; esac; } || continue
        refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption for story index $cg_i_, and --story $STORY_F is not the only story under that index: the implementation view's entry $cg_k_ (status $cg_s_, file $cg_d_) names another story under it at $cg_ref_; pass the story the view listed for this index before the range, and decide the exemption over it"
      done <<<"$cg_ls_"
    done
    # STORY-BIND, THE VIEW'S HISTORY (header: THE EXEMPTION): every `file:` value a commit of the implementation view added
    # or removed, from the commit that created --story's directory to <frozen> (`sprint-status.sh view-history`, which
    # owns the view's path and grammar), under the index, in this sprint and not --story, refuses; no `since` line refuses.
    # A value is under the index by its literal basename or, BL-956, by the key of the row that named it (stem_rows over
    # the keys of `view-history --with-key`); --story's own pairs are held to the index from --base to frozen (THE RE-KEY, below).
    # When --story bound by THE DECLARED-ROW RULE (cg_fb_), a value is also under the index by a basename of any slug
    # (dr_under), and --story's pairs pass on a key meeting F3 and F4.
    cg_vh_="$(ss_bound view-history --with-key --ref "$cg_z_" --base "$cg_b_" --sprint "$cg_n_" --root "$cg_r_" "$STORY_F" 2>&1 < /dev/null)" \
      && [ "${cg_vh_%%$'\t'*}" = since ] \
      || refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption for story index $cg_i_, and the implementation view's history up to $cg_z_ is unknown (${cg_vh_##*$'\n'}); the exemption is decided only where that history can be read"
    cg_bd_="${cg_vh_%%$'\n'*}"; cg_bd_="${cg_bd_#since$'\t'}"
    cg_ok_=""
    while IFS=$'\t' read -r cg_k_ cg_hk_ cg_d_; do
      { [ "$cg_k_" = file ] || [ "$cg_k_" = window ]; } && [ -n "$cg_hk_" ] && cg_ok_="$cg_ok_$cg_hk_"$'\n'
    done <<<"${cg_vh_}"
    cg_sk_="$(stem_rows "$cg_ok_" 2>&1)" \
      || refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption for story index $cg_i_, and the implementation view's history keys up to $cg_z_ cannot be read under that index (${cg_sk_##*$'\n'}); the exemption is decided only where every entry's index is known"
    # THE DECLARED-ROW RULE (cg_fb_): a `window` key pairing --story's basename passes when it meets F3 and F4, as the
    # frozen row cg_rk_ (proved at the bind, so never asked again) did: F3 once per reading over every other window key.
    cg_fk_="$cg_rk_"$'\n'
    if [ "$cg_fb_" = 1 ]; then
      cg_wk_=""
      while IFS=$'\t' read -r cg_k_ cg_hk_ cg_d_; do
        [ "$cg_k_" = window ] && [ -n "$cg_hk_" ] && [ "$cg_hk_" != "$cg_rk_" ] && [ "${cg_d_##*/}" = "${STORY_F##*/}" ] || continue
        case $'\n'"$cg_wk_" in *$'\n'"$cg_hk_"$'\n'*) ;; *) cg_wk_="$cg_wk_$cg_hk_"$'\n' ;; esac
      done <<<"$cg_vh_"
      cg_w3_="$(dr_f3_bad "$cg_wk_" 2>&1)" \
        || refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption for story index $cg_i_, and the implementation view's history keys pairing --story's file cannot be read under the other indexes of its name (${cg_w3_##*$'\n'}); the exemption is decided only where every entry's index is known"
      while IFS= read -r cg_hk_; do
        [ -n "$cg_hk_" ] || continue
        case $'\n'"$cg_w3_"$'\n' in *$'\n'"$cg_hk_"$'\n'*) continue ;; esac
        dr_f4_ok "$cg_hk_" && cg_fk_="$cg_fk_$cg_hk_"$'\n'
      done <<<"$cg_wk_"
    fi
    while IFS=$'\t' read -r cg_k_ cg_hk_ cg_d_; do
      [ "$cg_k_" = file ] || [ "$cg_k_" = window ] || continue
      # THE RE-KEY (BL-956): --story's own file, when --story does not carry the index literally, binds only by its row,
      # so every row a version of the view from --base to <frozen> pairs with its basename (the `window` lines) must be
      # keyed under the index: a range that moves another story's file onto this index's key (the row it had at <base>
      # keyed elsewhere, or absent) binds that story, whose waiver is then read. Neither the literal rule nor the key's
      # stem naming <idx> is a key under ANOTHER index. A version BEFORE --base is the lead's planning, not the range's,
      # so a story the lead re-keyed there binds; the other stories' values stay the `file` lines, from the creation.
      # Under THE DECLARED-ROW RULE a pair also passes on a key in cg_fk_ (F3 and F4 met).
      cg_rx_=""
      if [ "${cg_d_##*/}" = "${STORY_F##*/}" ]; then
        [ "$cg_k_" = window ] || continue
        story_idx_ok "${cg_d_##*/}" "$cg_i_" && continue
        [ -n "$cg_hk_" ] && case $'\n'"$cg_sk_"$'\n' in *$'\n'"$cg_hk_"$'\n'*) continue ;; esac
        [ "$cg_fb_" = 1 ] && [ -n "$cg_hk_" ] && case $'\n'"$cg_fk_" in *$'\n'"$cg_hk_"$'\n'*) continue ;; esac
        cg_rx_=rekey
      else
        [ "$cg_k_" = file ] || continue
      fi
      [ -n "$cg_rx_" ] || story_idx_ok "${cg_d_##*/}" "$cg_i_" || { [ "$cg_fb_" = 1 ] && dr_under "${cg_d_##*/}"; } \
        || { [ -n "$cg_hk_" ] && case $'\n'"$cg_sk_"$'\n' in *$'\n'"$cg_hk_"$'\n'*) : ;; *) false ;; esac; } || continue
      # This sprint only: the declared directory, its leading ../ and ./ stripped, is a component suffix of --story's.
      cg_dd_="${cg_d_%/*}"; [ "$cg_dd_" != "$cg_d_" ] || cg_dd_=""
      while :; do case "$cg_dd_" in ../*) cg_dd_="${cg_dd_#../}" ;; ./*) cg_dd_="${cg_dd_#./}" ;; *) break ;; esac; done
      case "/${STORY_F%/*}" in "/$cg_dd_" | *"/$cg_dd_") : ;; *) [ -z "$cg_dd_" ] || continue ;; esac
      [ -z "$cg_rx_" ] \
        || refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption for story index $cg_i_, and the implementation view keyed --story's file $cg_d_ under row ${cg_hk_:-<none>}, not under that index, in a version of the view between --base $cg_b_ and $cg_z_: --story binds this index only by its row, and the no-run exemption claim holds --story's pairs to the index from --base to frozen; pass the lead's own story file for this review"
      refuse_to "$cg_o_" "STORY-BIND: $cg_f_ claims the record-only exemption for story index $cg_i_, and the implementation view named $cg_d_ under that index between ${cg_bd_:0:12} (where ${STORY_F%/*} was created) and $cg_z_; pass the story the view listed for this index, and decide the exemption over it"
    done <<<"$cg_vh_"
    # THE WAIVER (record-only-diff.sh WAIVER): `none, <AC-id> waives it`, read against the story AT THE BASE, never at
    # <frozen>: the story is a record path inside the range, so an entry added there is the judged party's own. 0 accepts,
    # 1 falls through to the record-only exemption below, any other exit refuses. Honoured only over a LEAD-WRITTEN base
    # (cg_lw_ = lead: the merge's .manifest base cross-checked against the lead's partition record, or --lead-range
    # over a recorded dispatch); a seat-supplied base cannot choose the story text that waives its own run.
    cg_wv_="$(mrs_sib "$RO" ro_main waiver -C "$cg_r_" "$STORY_F" "$cg_b_" "$cg_run_" 2>&1)" && cg_wr_=0 || cg_wr_=$?
    case "$cg_wr_" in
      0)
        if [ "$cg_lw_" != lead ]; then
          if [ "$cg_o_" = serial ]; then cg_wm_="record the story's dispatch with 'merge-review-shards.sh --record-dispatch s<N>-<idx> <dispatch sha>' from the lead checkout and re-run with --lead-range, so the base is the lead's"
          else cg_wm_="record the partition with 'merge-review-shards.sh --record-partition <shard-dir>' from the lead checkout at the gate-2 partition, so the base is the lead's"; fi
          refuse_to "$cg_o_" "$cg_f_ 'Canonical run: $cg_run_' claims a canonical-run waiver (${cg_wv_}), and the base $cg_b_ it is read at was not written by the lead; a waiver is honoured only over a lead-written base: $cg_wm_"
        fi
        return 0 ;;
      1) : ;;
      *) refuse_to "$cg_o_" "$cg_f_ 'Canonical run: $cg_run_': the canonical-run waiver test could not decide over $STORY_F at $cg_b_ (exit $cg_wr_: ${cg_wv_}); repair the story or the range and check again" ;;
    esac
    cg_ro_="$(mrs_sib "$RO" ro_main paths -C "$cg_r_" "$STORY_F" "$cg_b_" "$cg_z_" 2>&1)" \
      || refuse_to "$cg_o_" "$cg_f_ 'Canonical run: ${cg_run_:-<empty>}' claims the record-only exemption, and $cg_b_..$cg_z_ is not record-only for $STORY_F (${cg_ro_}); run the canonical full collection and record it, or waive it from planning: a '- **<AC-id>** waives the canonical run: <reason>' entry under '## Canonical-run waivers' in the story at the base, claimed as 'Canonical run: none, <AC-id> waives it'"
    return 0
  fi
  cg_rf_="$(mrs_sib "$RO" ro_main run-filter "$cg_run_" ${cg_c_:+"$cg_c_"})" \
    || refuse_to "$cg_o_" "$cg_f_ 'Canonical run: $cg_run_' $cg_rf_; the canonical run is the full collection the project's conventions declare${cg_c_:+ ($cg_c_)}"
  cg_res_="$(mrs_sib "$RO" ro_main label 'Canonical result:' < "$cg_f_")" \
    || refuse_to "$cg_o_" "$cg_f_ reads PASS with no 'Canonical result:' line; a PASS waits for the canonical run's summary line: write 'Canonical result: <its counts>'"
  grep -qiE 'not[[:space:]]+finished|in[[:space:]]+progress|still[[:space:]]+running' <<<"$cg_res_" \
    && refuse_to "$cg_o_" "$cg_f_ 'Canonical result: $cg_res_' says the run has not finished; a PASS waits for the run's summary line"
  grep -qiE '[0-9]+[[:space:]]+(passed|failed|collected|errors?)([^A-Za-z]|$)' <<<"$cg_res_" \
    || refuse_to "$cg_o_" "$cg_f_ 'Canonical result: $cg_res_' carries no count; copy the run's summary line (e.g. '812 passed, 3 skipped')"
  # THE RUN RECORD (header): the result is a recorded run's, in an era whose qa.md prescribes --record-run.
  run_bind "$cg_f_" "$cg_o_" "$cg_res_" "$cg_c_" "$cg_run_"
  return 0
}

adv_gate() {
  ad_o_="$(awk '
    f && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { f = 0; next } }
    !f && /^[ \t]*(```+[^`]*|~~~+.*)$/ { f = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    f { next }
    /^advisor:/ { n++; if (n == 1) { v = $0; sub(/^advisor:[ \t]*/, "", v); sub(/[ \t\r]+$/, "", v); gsub(/[ \t]+/, "_", v); av = v }; next }
    /^[ \t>*_`+-]*([0-9]+\.[ \t]*)?[ \t>*_`+-]*advisor[*_` \t]*:/ { if (!m) m = NR }
    END { printf "%d %s %d\n", n + 0, (av == "" ? "-" : av), m + 0 }' "$1")" \
    || refuse_to lead "reading the advisor line of $1 did not run (awk failed); repair the environment in the lead checkout and check again"
  read -r ad_n_ ad_v_ ad_m_ <<<"$ad_o_"
  [ "${ad_n_:-0}" -le 1 ] \
    || refuse "$1 carries $ad_n_ 'advisor:' lines outside a fence; it carries exactly one column-0 'advisor: called' or 'advisor: unavailable'"
  [ "${ad_m_:-0}" = 0 ] \
    || refuse "$1:$ad_m_ is a malformed advisor line (indented, bulleted or decorated); write it bare at column 0 as 'advisor: called' or 'advisor: unavailable' -- not the remediator's bulleted '- advisor: called'"
  if [ "${ad_n_:-0}" = 1 ]; then
    case "$ad_v_" in
      called|unavailable) ;;
      *) refuse "$1 'advisor: ${ad_v_//_/ }' is not called or unavailable; 'called' when an advisor call returned a result, 'unavailable' when the tool was absent or every call errored or was rate-limited" ;;
    esac
    return 0
  fi
  if [ "$ADV_AT" = legacy ]; then
    [ -n "$ADV_LEG" ] || printf 'LEGACY: advisor: line not checked: %s prescribes no %s label\n' "$ADV_AT_PATH" "$ADVISOR_SENTINEL"
    ADV_LEG=1
  else refuse "$1 carries no column-0 'advisor:' line${ADV_WHY}: write 'advisor: called' when an advisor call returned a result, 'advisor: unavailable' when the tool was absent or every call errored or was rate-limited"
  fi
}

# ---- THE CLASS LINE (header: SHARD GRAMMAR, THE CLASS LINE). class_gate <file>: one function for the
# per-shard check and --check-serial, both gates. Fences are read as adv_gate reads them.
class_gate() {
  [ -n "$CLASS_SET" ] || return 0
  cg_o_="$(CG_SET=" $CLASS_SET" awk '
    function close_f(   i, n, a, e) {
      if (inf && ncls == 0) print "ABSENT\t" fl
      if (inf && nfl > 1) print "FDUP\t" fln2
      else if (inf && nfl == 1) {
        if (cv != "CODE" && cv != "TEST") print "FNC\t" fln1 "\t" cv
        else if (fv == "") print "FEMPTY\t" fln1
        else { n = split(fv, a, /, /)
               for (i = 1; i <= n; i++) { e = a[i]
                 if (e == "" || e ~ /[`:,[:blank:]]/ || e ~ /^\// || e ~ /^\.\// || e ~ /(^|\/)\.\.(\/|$)/) { print "FBAD\t" fln1 "\t" e; break }
                 print "FPATH\t" fln1 "\t" e } } }
      inf = 0; ncls = 0; nfl = 0; cv = ""; fv = ""
    }
    f && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { f = 0; next } }
    !f && /^[ \t]*(```+[^`]*|~~~+.*)$/ { f = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    f { next }
    /^# / || /^## / { close_f(); fs = ($0 ~ /^## [ \t]*[Ff]indings/); sev = 0; next }
    /^### / { close_f(); h = tolower(substr($0, 5)); sub(/^[ \t*]+/, "", h); sev = fs && (h ~ /^(critical|important)/); next }
    /^#### / { close_f(); if (sev) { inf = 1; fl = NR }; next }
    inf && /^Class:/ { ncls++; v = $0; sub(/^Class:[ \t]*/, "", v); sub(/[ \t\r]+$/, "", v)
                       if (ncls == 1) cv = v
                       if (ncls > 1) print "DUP\t" NR
                       else if (v == "" || v ~ /[ \t]/ || index(ENVIRON["CG_SET"] " ", " " v " ") == 0) print "BAD\t" NR "\t" v }
    inf && /^Files:/ { nfl++; if (nfl == 1) { fln1 = NR; v = $0; sub(/^Files:[ \t]*/, "", v); sub(/[ \t\r]+$/, "", v); fv = v } else fln2 = NR }
    END { close_f() }' "$1")" \
    || refuse_to lead "reading the Class lines of $1 did not run (awk failed); repair the environment in the lead checkout and check again"
  cg_fp_=""
  while IFS="$TAB" read -r cg_k_ cg_l_ cg_v_; do
    case "$cg_k_" in
      ABSENT) continue ;; # an unclassed finding is accepted; partition-review-diff.sh --route sends the next pass full
      FDUP) refuse "$1:$cg_l_ is a second 'Files:' line in one finding; a CODE or TEST finding carries one, its paths separated by ', '" ;;
      FNC) refuse "$1:$cg_l_ is a 'Files:' line on a Class ${cg_v_:-<none>} finding; only a CODE or TEST finding names its files" ;;
      FEMPTY) refuse "$1:$cg_l_ 'Files:' names no path; write 'Files: <repo-relative path>[, <repo-relative path>...]', or no Files: line at all" ;;
      FBAD) refuse "$1:$cg_l_ 'Files:' entry '$cg_v_' is not a bare repo-relative path (no backtick, ':', ',' or blank inside an entry, no leading '/' or './', no '..'); entries are separated by ', '" ;;
      FPATH) cg_fp_="$cg_fp_$cg_l_$TAB$cg_v_$NL_" ;;
      DUP) refuse "$1:$cg_l_ is a second 'Class:' line in one finding; a Critical or Important finding carries one, a member of ${CLASS_SET% } ($ROLE_NAME's template)" ;;
      BAD) refuse "$1:$cg_l_ 'Class: $cg_v_' is not one of ${CLASS_SET% } ($ROLE_NAME's template); TEST is code-class, and a finding admitting any code fix is CODE" ;;
    esac
  done <<<"$cg_o_"
  # THE FILES LINE's path rule needs the frozen sha, so it runs only where a manifest names one (the
  # merge and --check-shard, never --check-serial). Read lazily: a shard naming no file pays nothing.
  [ -n "$cg_fp_" ] && [ -n "${M_SHA:-}" ] || return 0
  if [ -z "${FILES_KNOWN:-}" ]; then
    { git -C "$M_WT" -c core.quotePath=false ls-tree -r --name-only "$M_SHA" && git -C "$M_WT" -c core.quotePath=false diff --name-only --no-renames "${M_BASE}..${M_SHA}"; } \
      > "$T/files-known" 2>/dev/null < /dev/null \
      || refuse_to lead "cannot list the files tracked at $M_SHA or changed in ${M_BASE}..${M_SHA} in $M_WT, so no Files: path can be checked"
    FILES_KNOWN=1
  fi
  while IFS="$TAB" read -r cg_l_ cg_v_; do
    [ -n "$cg_v_" ] || continue
    grep -qxF -- "$cg_v_" "$T/files-known" \
      || refuse "$1:$cg_l_ 'Files:' entry '$cg_v_' is neither tracked at the frozen sha $M_SHA nor a path the range ${M_BASE:0:12}..${M_SHA:0:12} changes; write the full repo-relative path"
  done <<<"$cg_fp_"
}

mf() { awk -F'\t' -v k="$1" '$1 == k { sub(/^[^\t]*\t/, ""); print; exit }' "$MF"; }

# A pass marker is a decimal integer >= 2 with no leading zero; pass 1 carries none.
pass_ok() { case "$1" in ""|0*|1|*[!0-9]*) return 1 ;; esac; return 0; }

pass_name() { if [ -n "$1" ]; then printf 'pass %s' "$1"; else printf 'pass 1 (no marker)'; fi; }

norm_ord() { # "003" -> 03 at width W; empty unless digits within 1..K
  case "$1" in ""|*[!0-9]*) return 0 ;; esac
  local n=$((10#$1))
  [ "$n" -ge 1 ] && [ "$n" -le "$K" ] || return 0
  printf '%0*d' "$W" "$n"
}

# THE DELIVERED SHAPE (header: THE CROSS SHARDS). XTABLE_KEYS is the table's grouped spelling and
# names what a `cross-<g>` may be; CROSS_KEYS, CROSS_FIRST and XG are the shape the set DELIVERED --
# the table's until the staging (or --check-shard's target) reads a lone `cross.md`, then `cross`,
# `cross` and 1. Every set-level reader below reads these three, never G.
cross_shape() { # <grouped|lone>
  if [ "$1" = lone ]; then CROSS_KEYS="cross"; XG=1; else CROSS_KEYS="$XTABLE_KEYS"; XG="$G"; fi
  CROSS_FIRST="${CROSS_KEYS%% *}"
}

is_cross() { case "$1" in cross|cross-*) return 0 ;; esac; return 1; }

# ---- THE SHARD KEY: one grammar, read by the staging below, by --check-shard's target and by the
# marker's key check (d). <basename> -> KEY_OF; rc 1 not a shard name, rc 2 an ordinal outside 1..K.
key_of_name() {
  KEY_OF=""
  case "$1" in
    cross.md) KEY_OF="cross" ;;
    cross-*.md)
      kn_g_="${1#cross-}"; kn_g_="${kn_g_%.md}"
      case "$kn_g_" in ""|*[!0-9]*|??????????*) return 1 ;; esac
      KEY_OF="cross-$((10#$kn_g_))" ;;
    *.md)
      case "${1%.md}" in ""|*[!0-9]*) return 1 ;; esac
      KEY_OF="$(norm_ord "${1%.md}")"
      [ -n "$KEY_OF" ] || return 2 ;;
    *) return 1 ;;
  esac
  return 0
}

key_refuse() { # <rc of key_of_name> <path> -- the staging's own refusal texts, owner lead
  if [ "$1" -eq 2 ]; then b_="$(basename "$2")"; refuse "$2 names ordinal ${b_%.md}, outside 1..$K"; fi
  refuse "$2 is not a shard name (<ordinal>.md, cross.md or cross-<g>.md)"
}

has_marker() {  # $1 = path
  MT_="$MARK_TOKEN" awk '
    # A fence opens on a run of 3+ backticks (info string carrying no backtick) or 3+ tildes; it closes only on a run of the SAME
    # character at least as long, with nothing but blanks after it.
    match($0, /^[ \t]*(```+|~~~+)/) {
      r = substr($0, RSTART, RLENGTH); sub(/^[ \t]*/, "", r)
      if (fc == "") { if (!(substr(r, 1, 1) == "`" && substr($0, RSTART + RLENGTH) ~ /`/)) { fc = substr(r, 1, 1); fl = length(r) } }
      else if (substr(r, 1, 1) == fc && length(r) >= fl && substr($0, RSTART + RLENGTH) ~ /^[ \t\r]*$/) { fc = ""; fl = 0 }
    }
    NF { l = $0 }
    END { exit ((fc == "" && l !~ /\r/ && index(l, ENVIRON["MT_"]) == 1) ? 0 : 1) }' "$1" 2>/dev/null
}

content_hash() {  # $1 = path -> a content hash, empty when unreadable
  if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" 2>/dev/null | cut -d' ' -f1
  elif command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" 2>/dev/null | cut -d' ' -f1
  else cksum < "$1" 2>/dev/null | tr -d ' \t'; fi
}

seal_body() {  # $1 = path, $2 = 1 to keep the last non-blank line -> bytes on stdout
  awk -v k="${2:-0}" 'NF { L = NR } { a[NR] = $0 } END { if (k == 1) L++; for (i = 1; i < L; i++) print a[i] }' "$1" 2>/dev/null
}

seal_of() {
  so_s_="$(awk 'NF { l = $0 } END { n = split(l, w, /[ \t]+/); f = "N"
    for (i = 1; i <= n; i++) if (w[i] ~ /^sha=/) { f = "Y"; s = substr(w[i], 5) }; print f s }' "$1" 2>/dev/null)"
  case "$so_s_" in
    Y*) so_s_="${so_s_#Y}" ;;
    *) SEAL_V="legacy"; return 2 ;;
  esac
  so_d_="$(seal_body "$1" | content_hash /dev/stdin)"
  if [ -n "$so_s_" ] && [ -n "$so_d_" ] && [ "$so_s_" = "$so_d_" ]; then SEAL_V="sealed"; return 0; fi
  SEAL_V="broken"; return 1
}

engine_at_sha() {
  [ -z "$ENGINE" ] || return 0
  ENGINE="unreadable"
  command -v git >/dev/null 2>&1 || return 0
  git --no-replace-objects -C "$M_WT" rev-parse -q --verify "${M_SHA}^{commit}" > /dev/null 2>&1 < /dev/null || return 0
  for ea_p_ in scripts/ai-dlc/wait-for-deliverable.sh core/scripts/wait-for-deliverable.sh; do
    git --no-replace-objects -C "$M_WT" cat-file -e "${M_SHA}:${ea_p_}" 2> /dev/null < /dev/null || continue
    git --no-replace-objects -C "$M_WT" show "${M_SHA}:${ea_p_}" > "$T/engine" 2> /dev/null < /dev/null || return 0
    ENGINE_AT="$ea_p_"
    if grep -qF -- '# MARK-KEY-WRITER v1' "$T/engine"; then ENGINE="present"; else ENGINE="absent"; fi
    return 0
  done
  return 0
}

qa_at_sha() {
  [ -z "$QA_AT" ] || return 0
  QA_AT="unreadable"
  command -v git >/dev/null 2>&1 || return 0
  git --no-replace-objects -C "$M_WT" rev-parse -q --verify "${M_SHA}^{commit}" > /dev/null 2>&1 < /dev/null || return 0
  for qa_p_ in .claude/team-roles/qa.md core/team-roles/qa.md; do
    git --no-replace-objects -C "$M_WT" cat-file -e "${M_SHA}:${qa_p_}" 2> /dev/null < /dev/null || continue
    git --no-replace-objects -C "$M_WT" show "${M_SHA}:${qa_p_}" > "$T/qa-at" 2> /dev/null < /dev/null || return 0
    QA_AT_PATH="$qa_p_"
    if [ -z "$(lift_containers "$T/qa-at" | tr -d ' ')" ]; then QA_AT="legacy"; else QA_AT="severity"; fi
    return 0
  done
  return 0
}

adv_at_sha() {
  [ -z "$ADV_AT" ] || return 0
  ADV_AT="unreadable"
  ADV_WHY="; $ROLE_NAME cannot be read at the frozen sha $M_SHA in $M_WT (tracked, or on disk, in either layout), so the shard cannot be shown to predate the line"
  command -v git >/dev/null 2>&1 || return 0
  if git --no-replace-objects -C "$M_WT" rev-parse -q --verify "${M_SHA}^{commit}" > /dev/null 2>&1 < /dev/null; then
    for ad_p_ in ".claude/team-roles/$ROLE_NAME" "core/team-roles/$ROLE_NAME"; do
      git --no-replace-objects -C "$M_WT" cat-file -e "${M_SHA}:${ad_p_}" 2> /dev/null < /dev/null || continue
      git --no-replace-objects -C "$M_WT" show "${M_SHA}:${ad_p_}" > "$T/adv-at" 2> /dev/null < /dev/null || return 0
      ADV_AT_PATH="$ad_p_ at $M_SHA"
      if adv_has "$T/adv-at"; then ADV_AT="present"; ADV_WHY="; $ADV_AT_PATH prescribes it"; else ADV_AT="legacy"; fi
      return 0
    done
  fi
  # Untracked at the frozen sha (a consumer that does not commit .claude/team-roles/): the on-disk copy.
  for ad_p_ in ".claude/team-roles/$ROLE_NAME" "core/team-roles/$ROLE_NAME"; do
    [ -r "$M_WT/$ad_p_" ] || continue
    ADV_AT_PATH="$M_WT/$ad_p_ (on disk, untracked at $M_SHA)"
    if adv_has "$M_WT/$ad_p_"; then ADV_AT="disk"
      ADV_WHY="; $ROLE_NAME is untracked at $M_SHA, read on disk at $M_WT/$ad_p_, which prescribes it. The on-disk copy may postdate the shards: commit .claude/team-roles/ so the frozen sha decides, or write the line"
    else ADV_AT="legacy"; fi
    return 0
  done
  return 0
}

# ---- per-shard parse --------------------------------------------------------------------
# Emits: R <n> <first value>   V <n> <first value>   X <line> <n-parts-lines> <parts>   C <findings>
#        F <has ## Findings>   S <first stray parts: line>   A <## Acceptance Criteria count>
#        D <## Deferred ACs count>   (A and D are read under --gate qa only)
#        HO <line> <finding line> <AC>   HR <line> <finding line> <ordinal> <AC> <result> [extra]
#        H <first stray handover:/handover-run: line>   HM <first malformed hand-over line>
#        N <handovers: count> <first value>   (HO, HR, H, HM, N and X's last two fields --
#        handover: and handover-run: lines in that finding -- are read under both gates)
#        K <findings under the Critical container> <findings under the Important container>
#          <line of the first `#### ` under ## Findings with no `### ` above it there, 0 if none>
#        (the container of a `#### ` is the last `### ` above it inside ## Findings, classed by a
#        case-insensitive PREFIX match of its text against CRIT_NAME / IMP_NAME, lifted above; any
#        other container, or none, is "other". C counts every finding whatever its container.)
parse_shard() {
  PS_CRIT_="$CRIT_NAME" PS_IMP_="$IMP_NAME" awk '
    function cls(t, n) { n = tolower(n); return (n != "" && index(t, n) == 1 && substr(t, length(n) + 1, 1) !~ /[a-z0-9]/) }
    function flush() { if (fl > 0) printf "X %d %d %s %d %d\n", fl, fn, (fst == "" ? "-" : fst), fh + 0, fr + 0; fl = 0 }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    /^reviewed-sha:/ { nr++; if (nr == 1) { v = $0; sub(/^reviewed-sha:[ \t]*/, "", v); sub(/[ \t]+$/, "", v); rv = v } }
    /^shard-verdict:/ { nv++; if (nv == 1) { v = $0; sub(/^shard-verdict:[ \t]*/, "", v); sub(/[ \t]+$/, "", v); vv = v } }
    /^handovers:/ { nh++; if (nh == 1) { v = $0; sub(/^handovers:[ \t]*/, "", v); sub(/[ \t]+$/, "", v); gsub(/[ \t]+/, "_", v); hv = v } }
    { lc = tolower($0) }
    lc ~ /^###?[ \t]+acceptance criteria/ { nac++ }
    lc ~ /^###?[ \t]+deferred/ { nda++ }
    /^## / { flush(); infind = ($0 ~ /^## Findings[ \t]*$/); if (infind) hasfind = 1; cc = ""; hasc = 0; next }
    /^### / { flush(); t = lc; sub(/^###[ \t]+/, "", t); hasc = 1
              cc = cls(t, ENVIRON["PS_CRIT_"]) ? "crit" : (cls(t, ENVIRON["PS_IMP_"]) ? "imp" : ""); next }
    infind && /^#### / { flush(); fl = NR; fn = 0; fst = ""; fh = 0; fr = 0; nfind++
                         if (!hasc && !unc) unc = NR
                         if (cc == "crit") ncrit++; else if (cc == "imp") nimp++; next }
    infind && fl > 0 && /^parts:/ { fn++; v = $0; sub(/^parts:[ \t]*/, "", v); gsub(/[ \t]+/, "", v); fst = v; next }
    infind && fl > 0 && /^handover:/ { fh++; v = $0; sub(/^handover:[ \t]*/, "", v); sub(/[ \t]+$/, "", v)
                                       printf "HO %d %d %s\n", NR, fl, (v == "" ? "-" : v); next }
    infind && fl > 0 && /^handover-run:/ { fr++; v = $0; sub(/^handover-run:[ \t]*/, "", v); sub(/[ \t]+$/, "", v)
                                           printf "HR %d %d %s\n", NR, fl, (v == "" ? "-" : v); next }
    lc ~ /^[ \t]*([-*+][ \t]+)?handover(-run)?[ \t]*:/ { if (!hstray) hstray = NR; next }
    lc ~ /^[ \t>*_`+-]*([0-9]+\.[ \t]*)?[ \t>*_`+-]*hand[- ]?over(-run)?[*_` \t]*:/ \
      || lc ~ /^([0-9]+\.[ \t]+)?hand-?over[^a-z0-9]+[a-z0-9][a-z0-9._-]*[0-9][a-z0-9._-]*([^a-z0-9._-]|$)/ \
      || lc ~ /^([0-9]+\.[ \t]+)?hand-?over-run[^a-z0-9]+[0-9]+[^a-z0-9]+[a-z0-9]/ { if (!hbad) hbad = NR }
    /^[ \t]*([-*+][ \t]+)?parts:/ { if (!stray) stray = NR }
    END { flush(); printf "R %d %s\n", nr + 0, (rv == "" ? "-" : rv); printf "V %d %s\n", nv + 0, (vv == "" ? "-" : vv); printf "C %d\n", nfind + 0
          printf "F %d\n", hasfind + 0; printf "S %d\n", stray + 0; printf "H %d\n", hstray + 0; printf "HM %d\n", hbad + 0
          printf "N %d %s\n", nh + 0, (hv == "" ? "-" : hv)
          printf "A %d\n", nac + 0; printf "D %d\n", nda + 0; printf "K %d %d %d\n", ncrit + 0, nimp + 0, unc + 0 }
  ' "$1"
}

# same_set <file> <label> <ordinals, blank-separated> -> 0 when a column-0 `<label>:` line outside
# a fence in <file> cites exactly that set of ordinals (order, padding and repeats free).
same_set() {
  awk -v lab="$2:" -v want="$3" '
    BEGIN { n = split(want, w, /[ \t]+/); for (i = 1; i <= n; i++) if (w[i] != "") { W[w[i] + 0] = 1; nw++ } }
    f && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { f = 0; next } }
    !f && /^[ \t]*(```+[^`]*|~~~+.*)$/ { f = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    f || index($0, lab) != 1 { next }
    { v = substr($0, length(lab) + 1); m = split(v, a, /[ ,\t]+/); delete G; ng = 0; ok = 1
      for (i = 1; i <= m; i++) if (a[i] ~ /^[0-9]+$/ && !((a[i] + 0) in G)) { G[a[i] + 0] = 1; ng++; if (!((a[i] + 0) in W)) ok = 0 }
      if (ok && ng == nw) { hit = 1; exit } }
    END { exit !hit }' "$1"
}

# ---- THE PER-SHARD CHECK: one function, called by the merge for every shard in key order and by
# --check-shard for its one target, so the two cannot apply different grammars. Reads the globals
# `key` and `sf` (never positional parameters: the body re-binds them with `set --`), and `scn`, the
# marker count to hold the shard to (empty: no marker and no --findings). Every refusal inside it
# names `key` as its owner unless the site names another.
check_shard() {
  OWNER="$key"
  P="$T/parse.$key"
  parse_shard "$sf" > "$P" || refuse "parsing $sf did not run"
  set -- $(awk '$1 == "R" { print $2, $3 }' "$P")
  [ "${1:-0}" = "1" ] || refuse "$sf carries ${1:-0} 'reviewed-sha:' line(s) outside a fence; a shard carries exactly one"
  [ "${2:-}" = "$M_SHA" ] || refuse "$sf reviewed ${2:-<none>}, not the frozen sha $M_SHA; the shard reviewed another tree"
  set -- $(awk '$1 == "V" { print $2, $3 }' "$P")
  [ "${1:-0}" = "1" ] || refuse "$sf carries ${1:-0} 'shard-verdict:' line(s) outside a fence; a shard carries exactly one"
  v="${2:-}"; r="$(rank "$v")"
  [ "$r" -gt 0 ] || refuse "$sf shard-verdict '${v:-<none>}' is not one of $RANKED"
  if [ "$r" -gt "$WORST_R" ]; then WORST_R="$r"; WORST="$v"; fi
  printf '| %s | %s |\n' "$key" "$v" >> "$T/vtable" || refuse "cannot stage the verdict table"
  adv_at_sha; adv_gate "$sf"
  class_gate "$sf"
  nf="$(awk '$1 == "C" { print $2 }' "$P")"; NFIND=$((NFIND + ${nf:-0}))
  # The marker's count against the findings parsed here: a shard truncated after its marker, or
  # marked before its findings, disagrees. `scn` is set by the caller (the staged marker, or under
  # --check-shard the target's own marker, else --findings).
  [ -z "$scn" ] || [ "$scn" = "${nf:-0}" ] \
    || refuse "$sf ends in 'seat-complete: ... findings=$scn' but its ## Findings section heads ${nf:-0} finding(s); the marker is written once, last, counting the shard's findings"
  [ "$(awk '$1 == "F" { print $2 }' "$P")" = "1" ] \
    || refuse "$sf carries no '## Findings' section; a shard reports its findings there, even when it has none"
  sl="$(awk '$1 == "S" { print $2 }' "$P")"
  [ "${sl:-0}" = "0" ] \
    || refuse "$sf:$sl carries a 'parts:' line outside a '#### ' finding under '## Findings' (indented, bulleted, or under another section); every finding is a '#### ' heading there"
  if [ "$GATE" = "qa" ]; then
    nac="$(awk '$1 == "A" { print $2 }' "$P")"; nda="$(awk '$1 == "D" { print $2 }' "$P")"
    if [ "$key" = "$CROSS_FIRST" ]; then
      [ "${nac:-0}" = "1" ] \
        || refuse "$sf carries ${nac:-0} '## Acceptance Criteria' section(s) outside a fence; the cross shard carries exactly one, the story's per-AC table"
      [ "${nda:-0}" -le 1 ] \
        || refuse "$sf carries ${nda:-0} '## Deferred ACs' sections outside a fence; the cross shard carries at most one"
    elif is_cross "$key"; then
      [ "${nac:-0}" = "0" ] \
        || refuse "$sf ($key) carries a '## Acceptance Criteria' section; only $CROSS_FIRST, the execution owner, writes the per-AC table"
      [ "${nda:-0}" = "0" ] \
        || refuse "$sf ($key) carries a '## Deferred ACs' section; only $CROSS_FIRST, the execution owner, writes the deferred-AC discharge predicates"
    else
      [ "${nac:-0}" = "0" ] \
        || refuse "$sf (part shard $key) carries a '## Acceptance Criteria' section; only the cross shard writes the per-AC table"
      [ "${nda:-0}" = "0" ] \
        || refuse "$sf (part shard $key) carries a '## Deferred ACs' section; only the cross shard writes the deferred-AC discharge predicates"
    fi
  fi

  { # HAND-OVERS, read under both gates (header)
    hl="$(awk '$1 == "H" { print $2 }' "$P")"
    [ "${hl:-0}" = "0" ] \
      || refuse "$sf:$hl carries a 'handover:' or 'handover-run:' line outside a '#### ' finding under '## Findings' (indented, bulleted, another case, or under another section); each sits at column 0 inside its finding"
    hm="$(awk '$1 == "HM" { print $2 }' "$P")"
    # THE DECLARED COUNT, before the malformed-line refusal: a hand-over spelled any way the parser
    # does not read is not counted, so it disagrees with the count its writer declared, and this
    # refusal needs no list of bad spellings. A count that agrees leaves the precise message below.
    # READ, NEVER WORD-SPLIT: `set -- $(...)` globbed the value, so `handovers: ?` became `0` in a
    # cwd holding a file named `0` and merged PASS over a hidden hand-over (measured).
    nhd=""; hdv=""
    read -r nhd hdv <<<"$(awk '$1 == "N" { print $2, $3 }' "$P")"
    nhd="${nhd:-0}"; hdv="${hdv:--}"
    nho_s="$(grep -c '^HO ' "$P")" || nho_s=0
    hmnote=""; [ "${hm:-0}" = "0" ] || hmnote=" ($sf:$hm is a malformed hand-over line)"
    if is_cross "$key"; then
      [ "$nhd" = "0" ] \
        || refuse "$sf carries a 'handovers:' line; only a part shard declares a hand-over count, the cross shard records its replays as 'handover-run:'"
    else
      [ "$nhd" = "1" ] \
        || refuse "$sf (part shard $key) carries $nhd 'handovers:' line(s) outside a fence; a part shard carries exactly one column-0 'handovers: <n>', 0 when it handed nothing over"
      case "$hdv" in *[!0-9]*|??????????*) refuse "$sf (part shard $key) 'handovers: ${hdv//_/ }' is not a non-negative integer" ;; esac
      [ "$((10#$hdv))" -eq "$nho_s" ] \
        || refuse "$sf (part shard $key) declares 'handovers: $hdv' but the merge parsed $nho_s 'handover:' line(s); a hand-over is counted only as a bare column-0 'handover: <AC-id>' line inside its '#### ' finding$hmnote"
    fi
    [ "${hm:-0}" = "0" ] \
      || refuse "$sf:$hm is a malformed hand-over line (decorated, quoted, hyphenated or missing its colon); a hand-over is written bare as 'handover: <AC-id>' or 'handover-run: <ordinal> <AC-id> <result>' at column 0"
    while read -r tag hline hfl a1 a2 a3 a4; do
      case "$tag" in
        HO)
          ! is_cross "$key" || refuse "$sf:$hline carries a 'handover:' line; only a part shard hands an AC over, the cross shard records the replay as 'handover-run:'"
          [ -z "${a2:-}" ] || refuse "$sf:$hline handover: '${a1:-} ${a2:-}' names more than one AC; a hand-over line names exactly one <AC-id>"
          [[ ${a1:-} =~ $RE_AC ]] || refuse "$sf:$hline handover: '${a1:-}' is not an <AC-id> (one token beginning with a letter or digit)"
          printf '%s %s\n' "$key" "$a1" >> "$T/hand" || refuse "cannot stage the hand-over set" ;;
        HR)
          is_cross "$key" || refuse "$sf:$hline (part shard $key) carries a 'handover-run:' line; only the cross shard runs a handed-over replay"
          [ "$key" = "$CROSS_FIRST" ] \
            || refuse "$sf:$hline ($key) carries a 'handover-run:' line; only $CROSS_FIRST, the execution owner, runs a handed-over replay in the frozen worktree"
          o="$(norm_ord "${a1:-}")"
          [ -n "$o" ] && [[ ${a2:-} =~ $RE_AC ]] && [ -z "${a4:-}" ] \
            || refuse "$sf:$hline handover-run: '${a1:-} ${a2:-} ${a3:-} ${a4:-}' is not <ordinal 1..$K> <AC-id> <result>"
          case "${a3:-}" in
            RED) ;;
            GREEN-SURVIVED|NO-BASELINE) FORCE="${FORCE:-$o $a2 $a3}" ;;
            *) refuse "$sf:$hline handover-run result '${a3:-}' is not RED, GREEN-SURVIVED or NO-BASELINE" ;;
          esac
          printf '%s %s\n' "$o" "$a2" >> "$T/runs" || refuse "cannot stage the hand-over replay set"
          printf '%s %s\n' "$hfl" "$o" >> "$T/runords" || refuse "cannot stage the hand-over replay set"
          printf '| %s | %s | %s |\n' "$o" "$a2" "$a3" >> "$T/htable" || refuse "cannot stage the hand-over replay table" ;;
      esac
    done < "$P"
  } # end HAND-OVERS

  while read -r tag line nlines cited nho nhr; do
    [ "$tag" = "X" ] || continue
    [ "$nlines" = "1" ] || refuse "$sf:$line finding carries $nlines 'parts:' lines; each finding carries exactly one"
    [[ $cited =~ $RE_CITED ]] || refuse "$sf:$line parts: '$cited' is not <ordinal>[, <ordinal>...]"
    distinct=""
    for c in $(printf '%s' "$cited" | tr ',' ' '); do
      o="$(norm_ord "$c")"
      [ -n "$o" ] || refuse "$sf:$line cites part $c, outside 1..$K"
      case " $distinct " in *" $o "*) ;; *) distinct="$distinct $o" ;; esac
    done
    [ "${nho:-0}" -le 1 ] || refuse "$sf:$line finding carries $nho 'handover:' lines; a hand-over finding names exactly one AC"
    if is_cross "$key" && [ "${nhr:-0}" -gt 0 ]; then
      want="$(awk -v f="$line" '$1 == f { print $2 }' "$T/runords" | sort -u | tr '\n' ' ')"
      got="$(printf '%s\n' $distinct | sort -u | tr '\n' ' ')"
      [ "$want" = "$got" ] \
        || refuse "$sf:$line (cross shard) cites$distinct but its 'handover-run:' lines name ${want% }; a hand-over replay finding cites exactly the parts it ran replays for"
      continue
    fi
    set -- $distinct
    if is_cross "$key"; then
      [ $# -ge 2 ] || refuse "$sf:$line (cross shard) cites only$distinct; a cross finding cites two or more parts, a one-part finding belongs to that part's shard"
      # THE OWNER RULE: the one group --cross-owner names, never any other that also covers it.
      own="$(mrs_sib "$XPART" pdoc_main --cross-owner "$K" "$(printf '%s' "${distinct# }" | tr ' ' ',')" 2> "$T/own.err" < /dev/null)" \
        || refuse "partition-document.sh --cross-owner $K on$distinct failed: $(head -1 "$T/own.err")"
      if [ "$XG" -eq 1 ]; then ownk="cross"; else ownk="cross-$own"; fi
      # A cross reviewer reads the whole diff and may cite any part, so a finding outside its
      # owner's shard is accepted -- unless the owner's shard carries the IDENTICAL cited set.
      if [ "$ownk" != "$key" ]; then
        # The owner's file: the staged one under the merge; under --check-shard the sibling in the
        # directory, read ONLY when it is finished and sealed (has_marker, and seal_of reads sealed)
        # -- an owner still being written is not yet a duplicate, and the merge stays the backstop.
        osf=""
        if [ -z "$CHECK" ]; then osf="$(awk -F'\t' -v k="$ownk" '$1 == k { print $2; exit }' "$T/shards")"
        else
          for o_f_ in "$SDIR"/cross*.md; do
            [ -f "$o_f_" ] && key_of_name "$(basename "$o_f_")" && [ "$KEY_OF" = "$ownk" ] || continue
            has_marker "$o_f_" && seal_of "$o_f_" && osf="$o_f_"; break
          done
        fi
        [ -z "$osf" ] || ! same_set "$osf" parts "$distinct" \
          || collect_dup "$sf:$line ($key) cites$distinct, a finding owned by $ownk (partition-document.sh --cross-owner), whose shard carries the identical set; one finding is reported once, or the merged verdict and finding count depend on the cover"
      fi
    else
      [ $# -eq 1 ] && [ "$1" = "$key" ] \
        || refuse "$sf:$line (shard $key) cites$distinct; a part shard reports only findings citing its own part alone"
    fi
  done < "$P"

  # ---- THE VERDICT IS BACKED BY THE SHARD'S OWN FINDINGS (header: VERDICT BACKING). After every
  # grammar and owner refusal, so a finding the remedy tells the seat to file is one this shard may own.
  read -r kc_ ki_ ku_ <<<"$(awk '$1 == "K" { print $2, $3, $4 }' "$P")"
  kc_="${kc_:-0}"; ki_="${ki_:-0}"; ku_="${ku_:-0}"; best_="${RANKED%% *}"
  # THE SEVERITY BOUNDARY: a qa shard of a set frozen over a qa.md that declared no container is
  # held to the count-only rule, with a LEGACY line, whatever the current qa.md declares.
  sev_="$SEV"
  if [ "$SEV" = 1 ] && [ "$GATE" = qa ]; then
    qa_at_sha
    if [ "$QA_AT" = legacy ]; then sev_=0
      printf 'LEGACY: %s held to the count-only QA rule only because the frozen sha %s'"'"'s %s declares no severity containers\n' "$sf" "$M_SHA" "$QA_AT_PATH"
    fi
  fi
  if [ "$sev_" = 1 ]; then
    [ "$ku_" = 0 ] \
      || refuse "$sf:$ku_ is a '#### ' finding under '## Findings' with no '### ' container above it; every finding sits under '### $CRIT_NAME', '### $IMP_NAME' or '### $SUG_NAME', the $ROLE_NAME ## Findings template: put it under the container its severity names"
    case "$v" in
      NEEDS_REWORK|BLOCKED)
        [ "$((kc_ + ki_))" -ge 1 ] \
          || refuse "$sf carries 'shard-verdict: $v' but no '#### ' finding under '### $CRIT_NAME' or '### $IMP_NAME' in its '## Findings'; a shard's verdict is backed by its own findings. If the finding belongs to another shard, set 'shard-verdict: $best_' here and let that shard's verdict carry it; otherwise file the finding that makes it $v here, as a '#### ' heading under '### $CRIT_NAME' or '### $IMP_NAME' with a 'parts:' set this shard may own (one the owning group's shard does not already carry), or move the finding this shard already files under '### $SUG_NAME' there" ;;
      APPROVED|PASS)
        [ "$kc_" -eq 0 ] \
          || refuse "$sf carries 'shard-verdict: $v' but $kc_ '#### ' finding(s) under '### $CRIT_NAME'; a Critical finding is not approvable. Either downgrade the finding to '### $IMP_NAME' or '### $SUG_NAME' with the evidence that it is not Critical, or set 'shard-verdict: NEEDS_REWORK'" ;;
    esac
  else
    case "$v" in
      NEEDS_REWORK)
        [ "${nf:-0}" -ge 1 ] \
          || refuse "$sf carries 'shard-verdict: NEEDS_REWORK' but no '#### ' finding in its '## Findings'; a shard's verdict is backed by its own findings. If the finding belongs to another shard, set 'shard-verdict: $best_' here and let that shard's verdict carry it; otherwise file the finding that makes it NEEDS_REWORK here, as a '#### ' heading under '## Findings' (any '### ' container, or none) with a 'parts:' set this shard may own (one the owning group's shard does not already carry)" ;;
    esac
  fi

  # ---- THE MARKER'S KEY (d) and the LEGACY rule (header: SEAT-COMPLETE). Not applied when
  # --findings stands in for the marker: --mark drops the old marker and writes its own.
  SEAL_MODE="--legacy"
  mk_l_=""
  [ -n "$CHECK" ] && [ "$CHECK_N_SET" = 1 ] \
    || mk_l_="$(awk 'NF { l = $0 } END { if (l ~ /^seat-complete: /) print l }' "$sf")"
  if [ -n "$mk_l_" ]; then
    set -f; set -- $mk_l_; set +f
    mk_sh_="${4:-}"; mk_k_=""; mk_nk_=0
    for mk_w_ in "$@"; do case "$mk_w_" in key=*) mk_nk_=$((mk_nk_ + 1)); mk_k_="${mk_w_#key=}" ;; esac; done
    if [ "$mk_nk_" -gt 0 ]; then
      [ "$mk_nk_" -eq 1 ] \
        || refuse "$sf's seat-complete marker carries $mk_nk_ 'key=' tokens; the marker --mark writes carries one: re-dispatch the reviewer for that shard"
      key_of_name "$mk_k_.md" && [ "$KEY_OF" = "$key" ] \
        || refuse "$sf's seat-complete marker carries key=$mk_k_, not this shard's key $key (its file name); the marker belongs to another shard: re-dispatch the reviewer for that shard"
      key_of_name "$mk_sh_.md" && [ "$KEY_OF" = "$key" ] \
        || refuse "$sf's seat-complete marker names shard '$mk_sh_', not this shard's key $key (its file name); the <shard> field is the shard's own key: re-dispatch the reviewer for that shard"
      SEAL_MODE=""
    else
      engine_at_sha
      case "$ENGINE" in
        absent) LEGACY_LINE="LEGACY: $sf accepted without key= only because reviewed sha $M_SHA predates the key= engine" ;;
        present) refuse "$sf's seat-complete marker carries no key=, but the frozen sha $M_SHA's $ENGINE_AT is the key= engine, whose --mark always writes key=; the marker was not written by --mark: re-dispatch the reviewer for that shard" ;;
        *) refuse "$sf's seat-complete marker carries no key=, and wait-for-deliverable.sh cannot be read at the frozen sha $M_SHA in $M_WT (in neither scripts/ai-dlc/ nor core/scripts/), so the marker cannot be shown to predate the key= engine: re-dispatch the reviewer for that shard" ;;
      esac
    fi
  else
    # AN UNMARKED SHARD is read against the engine at the frozen sha too: over the key= engine
    # (`present`) it takes the NON-legacy seal, which requires a row, so stripping every marker from
    # a set cannot reopen the legacy window. `absent` or `unreadable` keeps --legacy, as before.
    engine_at_sha
    [ "$ENGINE" != present ] || SEAL_MODE=""
  fi

  # ---- THE CONTENT SEAL (content-seal.sh --review-shard, beside this script) ----------------
  # Skipped under --findings and for a target outside the directory: both are --mark's call, which
  # runs `content-seal.sh --review-shard` (non-legacy) itself over the pre-write bytes (B4).
  if [ -z "$CHECK" ] || { [ "$CHECK_IN" = 1 ] && [ "$CHECK_N_SET" = 0 ]; }; then
  [ -f "$SEAL_SH" ] || refuse_to lead "cannot read the content seal of $sf: $SEAL_SH is absent; reinstall ai-dlc"
  seal_out_="$(mrs_sib "$SEAL_SH" seal_main --review-shard "$sf" $SEAL_MODE 2>&1 < /dev/null)"; seal_rc_=$?
  seal_out_="$(printf '%s' "$seal_out_" | tr '\n' ' ')"; seal_out_="${seal_out_% }"
  case "$seal_rc_:$SEAL_MODE" in
    0:*|3:--legacy) ;;
    1:*) refuse "$seal_out_" ;;
    4:*) refuse_to lead "$sf: the content seal cannot be read in this environment ($seal_out_); the merge needs jq on PATH, the shard inside a git worktree and a ledger that parses: repair the environment in the lead checkout and merge again, never re-dispatch a reviewer for it" ;;
    *) refuse "$sf: content-seal.sh --review-shard${SEAL_MODE:+ $SEAL_MODE} exited $seal_rc_ (${seal_out_:-no output}); a shard whose seal cannot be read is not merged: re-dispatch the reviewer for that shard" ;;
  esac
  fi
  if [ -n "${LEGACY_LINE:-}" ]; then printf '%s\n' "$LEGACY_LINE"; LEGACY_LINE=""; fi
  OWNER="lead"
}

# The owner of a multi-match: every shard whose body matches PAT outside a fence, else the lead.
pat_owners() {
  po_=""
  for key in $ORDINALS $CROSS_KEYS; do
    sf="$(awk -F'\t' -v k="$key" '$1 == k { print $2; exit }' "$T/shards")"
    PAT_="$PAT" awk '
      f && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { f = 0; next } }
      !f && /^[ \t]*(```+[^`]*|~~~+.*)$/ { f = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
      f || /^seat-complete: / { next }
      tolower($0) ~ tolower(ENVIRON["PAT_"]) { hit = 1; exit }
      END { exit !hit }' "$sf" && po_="$po_${po_:+ }$key"
  done
  printf '%s' "${po_:-lead}"
}

mrs_main() {
export LC_ALL=C
# Git's repository discovery is the review file's and the manifest's own (`-C`, `--show-toplevel`), never the seat's
# environment: a GIT_WORK_TREE or GIT_DIR left in it would point every read at another checkout (header: THE EXEMPTION).
unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
# THE RUN RECORD's era sentinel (header: CANONICAL RUN, THE RUN RECORD): qa.md's prescription of --record-run. Set here,
# inside mrs_main, so --record-partition, --record-run and canon_gate all read it; an empty one would hold every era.
RUN_SENTINEL='column-0 `Canonical result:` copied from `--record-run`'
[ -n "$RUN_SENTINEL" ] || { echo "REFUSED: RUN_SENTINEL is empty [owner: lead]"; exit 2; }
# --record-partition (header: THE PARTITION RECORD) is its own mode, taken before the argument loop.
if [ "$#" -gt 0 ] && [ "$1" = "--record-partition" ]; then OWNER="lead"; shift; pr_record "$@"; exit $?; fi
# --record-run (header: THE RUN RECORD) likewise.
if [ "$#" -gt 0 ] && [ "$1" = "--record-run" ]; then OWNER="lead"; shift; rr_record "$@"; exit $?; fi

# Every refusal names the shard whose file must CHANGE (header: OWNER TAILS). OWNER is `lead`
# outside the per-shard function and that shard's key inside it; refuse_to names it explicitly.
OWNER="lead"
# collect_dup: the owner-duplicate refusal, printed in refuse's exact form but not exiting; every shard
# is still checked, and the run exits 2 at the DUP barrier after the per-shard loop (and after the one
# --check-shard target), so one pass names every duplicate (header: OWNER TAILS).
DUP_N=0
CG_NOTE=""
USAGE="usage: merge-review-shards.sh <shard-dir> --gate code-review|qa --out <review-file> [--story <f>] [--transcript-dir <dir>] | <shard-dir> --gate code-review|qa --check-shard <file>.md [--findings <n>] | --check-serial <file> --gate code-review|qa [--story <f> --range <base> <frozen>] [--transcript-dir <dir>] | --check-serial <absolute file> --gate qa [--story <f>] --lead-range <seat base> <go-signal sha> | --read-verdict <file> --gate code-review|qa | --next-gate3 <N> [--transcript-dir <dir>] | --freeze-check <worktree> <pinned sha> | --freeze-story <N> <story-index> <worktree> | --record-dispatch s<N>-<story-index> <sha> | --sprint-dispatched <N> | --record-partition <qa shard-dir> | --record-run <qa shard-dir> [--dir <subdir>] -- <invocation...> | --record-run <serial review file> --frozen <go-signal sha> [--dir <subdir>] -- <invocation...>"

SDIR=""; GATE=""; OUT=""; CHECK=""; CHECK_N=""; CHECK_N_SET=0; SERIAL=""; STORY_F=""; R_BASE=""; R_FROZEN=""; LEAD=0
SEAT_B=""; RD_NAME=""; RD_SHA=""; RV=""; SD_N=""; NG3=""; TDIR=""; FZ_WT=""; FZ_SHA=""; NG3_ROWS=""; FS_N=""; FS_I=""; FS_WT=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    -h|--help) awk 'NR > 1 && /^set -u/ { exit } NR > 1' "$0"; exit 0 ;;
    --gate) [ "$#" -ge 2 ] || refuse "$USAGE"; GATE="$2"; shift 2 ;;
    --out) [ "$#" -ge 2 ] || refuse "$USAGE"; OUT="$2"; shift 2 ;;
    --check-serial) [ "$#" -ge 2 ] && [ -n "$2" ] || refuse "$USAGE"; SERIAL="$2"; shift 2 ;;
    --check-shard) [ "$#" -ge 2 ] && [ -n "$2" ] || refuse "$USAGE"; CHECK="$2"; shift 2 ;;
    --read-verdict) [ "$#" -ge 2 ] && [ -n "$2" ] || refuse "$USAGE"; RV="$2"; shift 2 ;;
    --next-gate3) [ "$#" -ge 2 ] && [ -n "$2" ] || refuse "$USAGE"; NG3="$2"; shift 2 ;;
    --transcript-dir) [ "$#" -ge 2 ] && [ -n "$2" ] || refuse "$USAGE"; TDIR="$2"; shift 2 ;;
    --freeze-check) [ "$#" -ge 3 ] && [ -n "$2" ] && [ -n "$3" ] || refuse "$USAGE"; FZ_WT="$2"; FZ_SHA="$3"; shift 3 ;;
    --freeze-story) [ "$#" -ge 4 ] && [ -n "$2" ] && [ -n "$3" ] && [ -n "$4" ] || refuse "$USAGE"; FS_N="$2"; FS_I="$3"; FS_WT="$4"; shift 4 ;;
    --findings) [ "$#" -ge 2 ] || refuse "$USAGE"; CHECK_N="$2"; CHECK_N_SET=1; shift 2 ;;
    --story) [ "$#" -ge 2 ] && [ -n "$2" ] || refuse "$USAGE"; STORY_F="${2#./}"; shift 2 ;;
    --range) [ "$#" -ge 3 ] && [ -n "$2" ] && [ -n "$3" ] && [ "$LEAD$R_BASE" = 0 ] || refuse "$USAGE"; R_BASE="$2"; R_FROZEN="$3"; shift 3 ;;
    --lead-range) [ "$#" -ge 3 ] && [ -n "$3" ] && [ "$LEAD$R_BASE" = 0 ] || refuse "$USAGE"; LEAD=1; SEAT_B="$2"; R_FROZEN="$3"; shift 3 ;;
    --record-dispatch) [ "$#" -ge 3 ] && [ -n "$2" ] && [ -n "$3" ] || refuse "$USAGE"; RD_NAME="$2"; RD_SHA="$3"; shift 3 ;;
    --sprint-dispatched) [ "$#" -ge 2 ] && [ -n "$2" ] || refuse "$USAGE"; SD_N="$2"; shift 2 ;;
    --*) refuse "unknown flag $1; $USAGE" ;;
    *) [ -z "$SDIR" ] || refuse "unexpected argument $1; $USAGE"; SDIR="$1"; shift ;;
  esac
done
# ---- --record-dispatch (header: CHECK-SERIAL, THE LEAD'S RE-RUN): the dispatch step writes the story's dispatch sha to
# its lead record, once (a rework keeps the original), through the shared record helpers. Run from the lead checkout.
if [ -n "$RD_NAME" ]; then
  [ -z "$SERIAL$SDIR$GATE$OUT$CHECK$STORY_F$R_BASE$R_FROZEN$RV$NG3$TDIR$FZ_WT$FS_N" ] && [ "$LEAD" = 0 ] || refuse "--record-dispatch takes no other argument; $USAGE"
  rd_sha_="$(git --no-replace-objects rev-parse -q --verify "${RD_SHA}^{commit}" 2> /dev/null < /dev/null)" \
    || refuse "--record-dispatch: $RD_SHA is not a commit in $(pwd); pass the commit the dev worktree was cut from: the sprint-branch HEAD, or the predecessor story's dev-branch tip (a branch name or sha) when this story depends on its content"
  rd_f_="$(lead_record_path . "$RD_NAME")" || refuse "--record-dispatch: '$RD_NAME' is not s<N>-<story-index> (the index joins its parts with '-', never '.': story 3.1 of sprint 323 is s323-3-1), or $(pwd) is not in a git repository"
  if rd_v_="$(lead_record_get . "$RD_NAME" dispatch)"; then
    printf 'RECORD-KEPT: %s dispatch: %s\n' "$rd_f_" "$rd_v_"; exit 0
  fi
  lead_record_put . "$RD_NAME" dispatch "$rd_sha_" || refuse "--record-dispatch: cannot write $rd_f_"
  printf 'RECORDED: %s dispatch: %s\n' "$rd_f_" "$rd_sha_"; exit 0
fi
# ---- --sprint-dispatched <N>: 0 when any `s<N>-*` lead record carries a `dispatch:` key, 1 when none does, 2 on error.
# The directory comes from lead_record_path and every key read from lead_record_get; a name those helpers refuse
# (a leftover `.tmp.<pid>` file) is skipped, and no other key counts.
if [ -n "$SD_N" ]; then
  [ -z "$SERIAL$SDIR$GATE$OUT$CHECK$STORY_F$R_BASE$R_FROZEN$RV$RD_NAME$NG3$FS_N" ] && [ "$LEAD" = 0 ] || refuse "--sprint-dispatched takes no other argument; $USAGE"
  case "$SD_N" in *[!0-9]*) refuse "--sprint-dispatched: '$SD_N' is not digits" ;; esac
  sd_p_="$(lead_record_path . "s$SD_N-x")" || refuse "--sprint-dispatched: $(pwd) is not in a git repository"
  sd_d_="${sd_p_%/*}"
  [ -d "$sd_d_" ] || exit 1
  for sd_f_ in "$sd_d_"/s"$SD_N"-*; do
    [ -f "$sd_f_" ] || continue
    lead_record_get . "${sd_f_##*/}" dispatch > /dev/null 2>&1 && exit 0
  done
  exit 1
fi
# ---- --freeze-check (header: FREEZE-CHECK): is the worktree's HEAD still the commit both gates judged.
# fz_accepted <sprint N> <new mode> <path> [story idx]: 0 when one changed path is a record the freeze admits. The ONE
# case list, where a new admitted path class is one line: a regular file or deletion (never mode 120000 or 160000) under
# docs/reviews/s<N>/, test-results/s<N>/ or test-results/s<N>-<name>/ (<name> non-empty), or a flat
# test-results/s<N>-<name> with no `/` in <name>, that is not collectable; one of the two sprint-status.yaml paths; the
# dev seat's deliverable _bmad-output/implementation-artifacts/s<N>/dev-<idx>.md (dispatch-story.sh) and the DELETION of its
# dev-<idx>.md.draft; a gate repair
# record _bmad-output/planning-artifacts/s<N>/<artifact>-repair-p<K>.md (gate-validation.md Gate Failure); the dev
# report forms consumers write, the root dev-report.md and, for the persist's story only,
# _bmad-output/implementation-artifacts/dev-s<N>-<idx>.md. The story file is fz_story's, never this list's.
# Provenance: core-named are the review and test records, sprint-status.yaml, dev-<idx>.md (dispatch-story.sh) and the
# repair records (gate-validation.md Gate Failure); graph-observed are dev-report.md and dev-s<N>-<idx>.md, and the story
# file's non-AC edits (Check 5's remedy is core-named). The narrowing that set it: graph s323/s324, 42 gate-2-pin windows,
# read 20 VOID under the records-only set and 7 under this one (5 code windows, s324 5-2's AC re-scope, s324 5-9); 17 gate-3-repair windows: 4 VOID (2 TP, 2 FP).
# Never admitted: code, tests, .gitignore, _bmad-output/planning-artifacts/carry-over-backlog.md (a test input).
fz_accepted() {
  case "$2" in 120000 | 160000) return 1 ;; esac
  case "$3" in
    _bmad-output/implementation-artifacts/sprint-status.yaml | _bmad-output/planning-artifacts/sprint-status.yaml) return 0 ;;
    dev-report.md) return 0 ;;
    "_bmad-output/implementation-artifacts/dev-s$1-${4:-}.md") [ -n "${4:-}" ] && return 0; return 1 ;;
    "_bmad-output/implementation-artifacts/s$1/dev-"*.md.draft)
      [ "$2" = 000000 ] || return 1
      case "${3#"_bmad-output/implementation-artifacts/s$1/dev-"}" in .md.draft | */*) return 1 ;; esac
      return 0 ;;
    "_bmad-output/implementation-artifacts/s$1/dev-"*.md)
      case "${3#"_bmad-output/implementation-artifacts/s$1/dev-"}" in .md | */*) return 1 ;; esac
      return 0 ;;
    "_bmad-output/planning-artifacts/s$1/"*-repair-p*.md)
      fz_k_="${3##*-repair-p}"; fz_k_="${fz_k_%.md}"
      case "${3#"_bmad-output/planning-artifacts/s$1/"}" in -repair-p* | */*) return 1 ;; esac
      case "$fz_k_" in '' | *[!0-9]*) return 1 ;; esac
      return 0 ;;
    "test-results/s$1-"*)
      case "${3#"test-results/s$1-"}" in '' | /*) return 1 ;; esac
      case "${3##*/}" in '' | *.py | *.sh | *.toml | *.cfg | conftest.py | pytest.ini) return 1 ;; esac
      return 0 ;;
    "docs/reviews/s$1/"* | "test-results/s$1/"*)
      case "${3##*/}" in '' | *.py | *.sh | *.toml | *.cfg | conftest.py | pytest.ini) return 1 ;; esac
      return 0 ;;
  esac
  return 1
}
# fz_anc <worktree> <head> <pin>: 0 when <pin> is an ancestor of <head>; 1 with FZL, the VOID reason (no prefix), when not.
fz_anc() {
  git --no-replace-objects -C "$1" merge-base --is-ancestor "$3" "$2" > /dev/null 2>&1 < /dev/null; fz_rc_=$?
  case "$fz_rc_" in
    0) FZL=""; return 0 ;;
    1) FZL="HEAD $2 does not descend from the pinned sha $3" ;;
    *) FZL="git cannot say whether HEAD $2 descends from the pinned sha $3 (exit $fz_rc_)" ;;
  esac
  return 1
}
# fz_story <worktree> <head> <pin> <story file>: 0 when the story file at <head> and at <pin> carry the same Acceptance
# Criteria section and the same front-matter `deferred_acs` lines (the change QA judged); its status, Dev Agent Record,
# trace rows and every other line may move. The section is strategy-rows.sh's (a level 1-6 heading or the bold label
# whose whole text is Acceptance Criteria, to the next heading of the same or a shallower level); here, as there, a
# fenced line is never a heading. A line inside a ``` or
# ~~~ fence (closed by a run of the opener's character at least as long, as CommonMark closes it) is section content,
# never a heading, so a fenced `# comment` cannot end the section. A file absent at either sha is 1, and so is a pin
# copy that yields no AC line: an empty section on both sides proves nothing about the change QA judged.
FZ_ACS='NR == 1 && $0 == "---" { fm = 1; next }
fm && $0 == "---" { fm = 0; next }
fm { if ($0 ~ /^[ \t]*deferred_acs[ \t]*:/) { d = 1; print "D " $0; next }
     if (d && $0 ~ /^([ \t]|-)/) { print "D " $0; next }
     d = 0; next }
/^ ? ? ?(```|~~~)/ { r = $0; sub(/^ */, "", r); c = substr(r, 1, 1); n = 0; while (substr(r, n + 1, 1) == c) n++
       if (!fen) { fen = 1; fc = c; fn = n } else if (c == fc && n >= fn && substr(r, n + 1) ~ /^[ \t]*$/) fen = 0
       if (sec) print "A " $0; next }
fen { if (sec) print "A " $0; next }
/^#/ { l = match($0, /^#+/) ? RLENGTH : 0; curh = l; t = tolower(substr($0, l + 1))
       if (l <= 6 && t ~ /^[ \t]*\**[ \t]*acceptance[ \t]+criteria[ \t]*\**[ \t]*:?[ \t]*\**[ \t]*$/) { sec = 1; secl = l; print "A " $0; next }
       if (sec && l <= secl) sec = 0 }
tolower($0) ~ /^[ \t]*\*\*[ \t]*acceptance[ \t]+criteria[ \t]*:?[ \t]*\*\*[ \t]*:?[ \t]*$/ { sec = 1; secl = curh ? curh : 7 }
sec { print "A " $0 }'
fz_story() {
  fz_b1_="$(git --no-replace-objects -C "$1" show "$3:$4" 2> /dev/null < /dev/null)" || return 1
  fz_b2_="$(git --no-replace-objects -C "$1" show "$2:$4" 2> /dev/null < /dev/null)" || return 1
  fz_a1_="$(printf '%s\n' "$fz_b1_" | awk "$FZ_ACS")"
  case "${fz_nl_}${fz_a1_}" in *"${fz_nl_}A "*) ;; *) return 1 ;; esac
  [ "$fz_a1_" = "$(printf '%s\n' "$fz_b2_" | awk "$FZ_ACS")" ]
}
fz_nl_='
'
# fz_comment <worktree> <head> <pin> <raw diff line> (header: COMMENT-ONLY): 0 when the one path of that `git diff --raw` line is
# modified at an unchanged regular mode and differs in comments alone. Both blobs are read through `cat-file` (no textconv).
# FZ_DIRECTIVES is one lower-case pattern for both languages, matched case-insensitively; it holds no backslash (awk -v).
FZ_DIRECTIVES='#!|coding[=:]|noqa|type:|pragma|pylint|mypy|pyright|ty: ignore|pyre-|pyrefly|ruff|yapf|autopep8|fmt:|isort|cython:|nosec|nosemgrep|shellcheck'
FZ_PY='import io, re, sys, tokenize
def side(path):
    raw = open(path, "rb").read()
    enc = tokenize.detect_encoding(io.BytesIO(raw).readline)[0]
    lines = raw.decode(enc).split("\n")
    block, inside = [], False
    for l in lines:
        inside = l.startswith("# ///") or (inside and l.startswith("#"))
        block.append(inside)
    found = {}
    for t in tokenize.tokenize(io.BytesIO(raw).readline):
        if t.type != tokenize.COMMENT: continue
        i, a, b = t.start[0] - 1, t.start[1], t.end[1]
        if i in found or t.end[0] != t.start[0] or lines[i][a:b] != t.string or t.string[:1] != "#": raise ValueError(i)
        found[i] = t.string
        lines[i] = lines[i][:a] + lines[i][b:]
    return enc, lines, found, block
directive = re.compile(sys.argv[3], re.I)
ea, la, ca, ba = side(sys.argv[1])
eb, lb, cb, bb = side(sys.argv[2])
if ea != eb or la != lb: sys.exit(1)
for i in set(ca) | set(cb):
    x, y = ca.get(i, ""), cb.get(i, "")
    if x != y and (directive.search(x) or directive.search(y) or ba[i] or bb[i]): sys.exit(1)
print("comment-only")'
FZ_SH='function pre(s,  i, c, p) { for (i = 1; i <= length(s); i++) { c = substr(s, i, 1)
         if (c == "#" && (i == 1 || index(" \t;&|()<>", p))) return i - 1; p = c } return length(s) }
FILENAME == ARGV[1] { a[++n] = $0; ia = ($0 ~ /^# \/\/\//) || (ia && $0 ~ /^#/); ba[n] = ia; next }
{ m++; ib = ($0 ~ /^# \/\/\//) || (ib && $0 ~ /^#/); if (m > n) exit; if ($0 == a[m]) next
  k++; x = pre(a[m]); y = pre($0)
  if (substr(a[m], 1, x) != substr($0, 1, y) || ba[m] || ib) bad = 1
  if (tolower(substr(a[m], x + 1)) ~ d || tolower(substr($0, y + 1)) ~ d) bad = 1 }
END { exit !(k > 0 && !bad && m == n) }'
# fz_bash <args>: the bare bash every shell step runs under, its stdout to the caller; 0 only with exit 0 AND nothing on stderr
# (bash 3.2 answers 0 on some syntax errors and says so on stderr alone).
fz_bash() { env -i PATH=/usr/bin:/bin LC_ALL=C bash --noprofile --norc "$@" 2> "$fz_cd_/err" < /dev/null && [ ! -s "$fz_cd_/err" ]; }
fz_comment_sh() { # over $fz_cd_/a and /b, each step only after the one before it holds: no blob runs unless it parses as one body
  fz_bash -n "$fz_cd_/a" > /dev/null && fz_bash -n "$fz_cd_/b" > /dev/null || return 1
  LC_ALL=C awk -v d="$FZ_DIRECTIVES" "$FZ_SH" "$fz_cd_/a" "$fz_cd_/b" 2> /dev/null < /dev/null || return 1
  for fz_cs_ in a b; do
    { printf 'f() {\n'; cat "$fz_cd_/$fz_cs_"; printf '\n}\n'; } > "$fz_cd_/w$fz_cs_" || return 1
    fz_bash -n "$fz_cd_/w$fz_cs_" > /dev/null || return 1
  done
  for fz_cs_ in a b; do
    printf 'declare -f f\n' >> "$fz_cd_/w$fz_cs_" && fz_bash "$fz_cd_/w$fz_cs_" > "$fz_cd_/d$fz_cs_" && [ -s "$fz_cd_/d$fz_cs_" ] || return 1
  done
  cmp -s "$fz_cd_/da" "$fz_cd_/db"
}
fz_comment() {
  fz_cm_="${4%%$'\t'*}"; fz_cp_="${4#*$'\t'}"
  case "$fz_cm_" in ":100644 100644 "*" M" | ":100755 100755 "*" M") ;; *) return 1 ;; esac
  case "$fz_cp_" in *.py | *.sh | *.bash) ;; *) return 1 ;; esac
  fz_cd_="$(mktemp -d "${TMPDIR:-/tmp}/mrs-comment.XXXXXX")" || return 1
  fz_cr_=1
  if git --no-replace-objects -C "$1" cat-file blob "$3:$fz_cp_" > "$fz_cd_/a" 2> /dev/null < /dev/null \
    && git --no-replace-objects -C "$1" cat-file blob "$2:$fz_cp_" > "$fz_cd_/b" 2> /dev/null < /dev/null; then
    case "$fz_cp_" in
      *.py) fz_co_="$(python3 -I -c "$FZ_PY" "$fz_cd_/a" "$fz_cd_/b" "$FZ_DIRECTIVES" 2> /dev/null < /dev/null)" && [ "$fz_co_" = comment-only ] && fz_cr_=0 ;;
      *) fz_comment_sh && fz_cr_=0 ;;
    esac
  fi
  rm -rf "$fz_cd_"
  return "$fz_cr_"
}
# fz_diff <worktree> <head> <pin> <sprint N> [story file] [story idx]: ONE diff pinned..HEAD, whatever the chain length; 0 when every
# changed path is inside fz_accepted's set (the story file: fz_story; with a story file, also a path gate 3's Check 7
# reads, from `validate-gate3-tables.sh 7-reads`, never mode 120000/160000 and never carry-over-backlog.md) or changes comments
# alone (fz_comment, asked last), else 1 with
# FZL naming the first path outside it (or the failed diff).
fz_diff() {
  FZL=""; fz_tab_=$'\t'; fz_c7d_=0; fz_c7_=""; fz_c7e_=""
  fz_o_="$(git --no-replace-objects -c core.quotePath=false -C "$1" diff --raw --no-renames "$3" "$2" 2> /dev/null < /dev/null)" \
    || { FZL="git diff $3 $2 failed in $1"; return 1; }
  while IFS= read -r fz_l_; do
    [ -n "$fz_l_" ] || continue
    fz_m_="${fz_l_%%"$fz_tab_"*}"; fz_x_="${fz_l_#*"$fz_tab_"}";fz_m_="${fz_m_#:* }"; fz_m_="${fz_m_%% *}"
    if [ -n "${5:-}" ] && [ "$fz_x_" = "$5" ]; then
      case "$fz_m_" in 100644 | 100755) fz_story "$1" "$2" "$3" "$5" && continue ;; esac
      FZL="HEAD $2 is past the pinned sha $3 and the story file $fz_x_ (mode $fz_m_) changes its Acceptance Criteria section or deferred_acs"
      return 1
    fi
    fz_accepted "$4" "$fz_m_" "$fz_x_" "${6:-}" && continue
    # A CHECK 7 DOCS REPAIR: a path gate 3's Check 7 reads in this worktree at HEAD, asked of the validator itself
    # (validate-gate3-tables.sh 7-reads, check 7's own c7_reads), once per diff and only when some path needs it.
    if [ -n "${5:-}" ] && [ "$fz_c7d_" = 0 ]; then
      fz_c7d_=1
      # Its stderr is captured with its list (no added process): a refusal (any non-zero exit) is an EMPTY list, and its
      # REFUSED line goes into the VOID reason below, so the VOID names the real cause (an unclosed fence), not a path.
      fz_c7_="$(bash "${AI_DLC_SELF_DIR:-.}/validate-gate3-tables.sh" 7-reads --root "$1" --story-file "$5" --base "$3" --sha "$2" 2>&1 < /dev/null)" \
        || { case "$fz_c7_" in *"REFUSED: "*) fz_c7e_="REFUSED: ${fz_c7_##*REFUSED: }"; fz_c7e_="${fz_c7e_%%"$fz_nl_"*}" ;;
               *) fz_c7e_="7-reads failed with no REFUSED line" ;; esac; fz_c7_=""; }
    fi
    case "$fz_m_" in 120000 | 160000) ;; *)
      case "${fz_x_##*/}" in carry-over-backlog.md) ;; *)
        case "$fz_nl_$fz_c7_$fz_nl_" in *"$fz_nl_$fz_x_$fz_nl_"*) continue ;; esac ;; esac ;; esac
    fz_comment "$1" "$2" "$3" "$fz_l_" && continue
    FZL="HEAD $2 is past the pinned sha $3 and $fz_x_ (mode $fz_m_) is no record of sprint $4"
    [ -z "$fz_c7e_" ] || FZL="$FZL; gate 3's Check 7 read set is unknown: $fz_c7e_"
    return 1
  done <<EOF
$fz_o_
EOF
  return 0
}
if [ -n "$FZ_WT" ]; then
  [ -z "$SERIAL$SDIR$GATE$OUT$CHECK$STORY_F$R_BASE$R_FROZEN$RV$NG3$TDIR$RD_NAME$FS_N" ] && [ "$LEAD" = 0 ] && [ "$CHECK_N_SET" = 0 ] \
    || refuse "--freeze-check takes no other argument; $USAGE"
  fz_h_="$(git --no-replace-objects -C "$FZ_WT" rev-parse -q --verify 'HEAD^{commit}' 2> /dev/null < /dev/null)" \
    || { printf 'FREEZE-VOID: %s has no readable HEAD\n' "$FZ_WT"; exit 1; }
  fz_p_="$(git --no-replace-objects -C "$FZ_WT" rev-parse -q --verify "${FZ_SHA}^{commit}" 2> /dev/null < /dev/null)" \
    || { printf 'FREEZE-VOID: the pinned sha %s does not resolve in %s\n' "$FZ_SHA" "$FZ_WT"; exit 1; }
  if [ "$fz_h_" = "$fz_p_" ]; then printf 'FREEZE-HELD\n'; exit 0; fi
fi
AI_DLC_SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AI_DLC_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$AI_DLC_SELF_DIR" || true)"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
[ -n "$AI_DLC_ROOT" ] || {
  echo "REFUSED: cannot resolve the project root from ${AI_DLC_SELF_DIR} (no .git or"
  echo "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root."
  exit 2
}
# --- end AI_DLC_ROOT --------------------------------------------------------
SELF_DIR="$AI_DLC_SELF_DIR"; ROOT="$AI_DLC_ROOT"
if [ -n "$FZ_WT" ]; then
  fz_anc "$FZ_WT" "$fz_h_" "$fz_p_" || { printf 'FREEZE-VOID: %s\n' "$FZL"; exit 1; }
  # The story's sprint <N>: the one s<N> whose gate-transition plans' `worktree:` (resolved from the root) is this worktree.
  fz_wp_="$(cd "$FZ_WT" 2> /dev/null && pwd -P)" || { printf 'FREEZE-VOID: %s is not enterable\n' "$FZ_WT"; exit 1; }
  fz_nl_='
'
  fz_hit_="$fz_nl_"; fz_miss_="$fz_nl_"; fz_ns_=" "
  # The persist's story inputs to fz_diff: the `story-file:` and index of the gate-2 plans naming this worktree at the
  # pinned sha, each kept only when every such plan agrees on it (`-` marks a disagreement), so both readers judge one set.
  fz_sf_=""; fz_ix_=""
  for fz_f_ in "$ROOT"/_bmad-output/implementation-artifacts/s*/gate-transition/*.plan; do
    [ -f "$fz_f_" ] || continue
    fz_s_="${fz_f_%/gate-transition/*}"; fz_s_="${fz_s_##*/}"; fz_s_="${fz_s_#s}"
    case "$fz_s_" in '' | *[!0-9]*) continue ;; esac
    ng3_get "$fz_f_" worktree && [ -n "$NG3V" ] || continue
    case "$fz_miss_" in *"$fz_nl_$NG3V$fz_nl_"*) continue ;; esac
    case "$fz_hit_" in
      *"$fz_nl_$NG3V$fz_nl_"*) ;;
      *) fz_r_="$(cd "$ROOT" 2> /dev/null && cd "$NG3V" 2> /dev/null && pwd -P)" || fz_r_=""
         if [ -n "$fz_r_" ] && [ "$fz_r_" = "$fz_wp_" ]; then fz_hit_="$fz_hit_$NG3V$fz_nl_"; else fz_miss_="$fz_miss_$NG3V$fz_nl_"; continue; fi ;;
    esac
    case "$fz_ns_" in *" $fz_s_ "*) ;; *) fz_ns_="$fz_ns_$fz_s_ " ;; esac
    case "${fz_f_##*/}" in *-g2-p*.plan) ;; *) continue ;; esac
    ng3_get "$fz_f_" sha && [ "$NG3V" = "$fz_p_" ] || continue
    ng3_get "$fz_f_" story-file || NG3V=""
    case "$fz_sf_" in '') fz_sf_="${NG3V:--}" ;; "$NG3V") ;; *) fz_sf_=- ;; esac
    fz_i_="${fz_f_##*/}"; fz_i_="${fz_i_%-g2-p*.plan}"
    case "$fz_ix_" in '') fz_ix_="$fz_i_" ;; "$fz_i_") ;; *) fz_ix_=- ;; esac
  done
  [ "$fz_sf_" != - ] || fz_sf_=""; [ "$fz_ix_" != - ] || fz_ix_=""
  set -f; set -- $fz_ns_; set +f
  case "$#" in
    1) fz_n_="$1" ;;
    0) printf 'FREEZE-VOID: no gate-transition plan under %s names the worktree %s, so its sprint is unknown\n' "$ROOT/_bmad-output/implementation-artifacts" "$fz_wp_"; exit 1 ;;
    *) printf 'FREEZE-VOID: gate-transition plans of more than one sprint (%s) name the worktree %s\n' "$*" "$fz_wp_"; exit 1 ;;
  esac
  fz_diff "$FZ_WT" "$fz_h_" "$fz_p_" "$fz_n_" "$fz_sf_" "$fz_ix_" || { printf 'FREEZE-VOID: %s\n' "$FZL"; exit 1; }
  printf 'FREEZE-HELD records-only %s\n' "$fz_h_"; exit 0
fi
[ -z "$TDIR" ] || [ -n "$NG3$SERIAL" ] || { [ -n "$SDIR" ] && [ -n "$OUT" ] && [ -z "$CHECK$RV" ]; } \
  || refuse "--transcript-dir is read only by the merge, --check-serial and --next-gate3; $USAGE"
if [ -n "$FS_N" ]; then
  # FREEZE-STORY (header): a read, like NEXT-GATE3. GATE is set only so the role-file lift below runs.
  OWNER="lead"
  [ -z "$SERIAL$SDIR$GATE$OUT$CHECK$STORY_F$R_BASE$R_FROZEN$RV$NG3$TDIR" ] && [ "$CHECK_N_SET$LEAD" = 00 ] \
    || refuse "--freeze-story takes no other argument; $USAGE"
  case "$FS_N" in *[!0-9]*) refuse "--freeze-story takes the sprint number, not '$FS_N'; $USAGE" ;; esac
  GATE=code-review
elif [ -n "$NG3" ]; then
  # NEXT-GATE3 (header): a read of the plan and review files. GATE is set only so the role-file lift below runs.
  OWNER="lead"
  [ -z "$SERIAL$SDIR$GATE$OUT$CHECK$STORY_F$R_BASE$R_FROZEN$RV" ] && [ "$CHECK_N_SET$LEAD" = 00 ] \
    || refuse "--next-gate3 takes no other argument; $USAGE"
  case "$NG3" in *[!0-9]*) refuse "--next-gate3 takes the sprint number, not '$NG3'; $USAGE" ;; esac
  GATE=code-review
elif [ -n "$RV" ]; then
  OWNER="serial"
  [ -z "$SERIAL$SDIR$OUT$CHECK$STORY_F$R_BASE$R_FROZEN" ] && [ "$CHECK_N_SET$LEAD" = 00 ] && [ -n "$GATE" ] \
    || refuse "--read-verdict takes only --gate; $USAGE"
  [ -f "$RV" ] || refuse "$RV is not a regular file; name the review file whose verdict is read"
elif [ -n "$SERIAL" ]; then
  OWNER="serial"
  [ -z "$SDIR" ] && [ -z "$OUT" ] && [ -z "$CHECK" ] && [ "$CHECK_N_SET" = 0 ] && [ -n "$GATE" ] \
    || refuse "--check-serial takes only --gate, --story and --range; $USAGE"
  [ -f "$SERIAL" ] || refuse "$SERIAL is not a regular file; write the review file, then check it"
  [ "$LEAD" = 0 ] || [ "$GATE" = qa ] || refuse "--lead-range is read only under --gate qa; $USAGE"
elif [ "$LEAD" = 1 ]; then
  refuse "--lead-range is read only by --check-serial; $USAGE"
elif [ -n "$CHECK" ]; then
  [ -n "$SDIR" ] && [ -n "$GATE" ] && [ -z "$OUT" ] || refuse "--check-shard takes no --out; $USAGE"
  [ -z "$STORY_F$R_BASE" ] || refuse "--story and --range are read only by the qa merge and --check-serial; $USAGE"
  if [ "$CHECK_N_SET" = 1 ]; then
    case "$CHECK_N" in ""|*[!0-9]*|??????????*) refuse "--findings '$CHECK_N' is not a non-negative integer" ;; esac
    CHECK_N="$((10#$CHECK_N))"
  fi
else
  [ "$CHECK_N_SET" = 0 ] || refuse "--findings is read only with --check-shard; $USAGE"
  [ -n "$SDIR" ] && [ -n "$GATE" ] && [ -n "$OUT" ] || refuse "$USAGE"
fi
# The per-gate table in the header, as data. RANKED is the worst-of order, best first; WANT_VSET
# is the same set sorted the way the lift below sorts it.
case "$GATE" in
  code-review) ROLE_NAME="code-reviewer.md"; DSUF="code-review"; TITLE="Code Review"
               RANKED="APPROVED NEEDS_REWORK BLOCKED"; WANT_VSET="APPROVED BLOCKED NEEDS_REWORK "; NWORD="three" ;;
  qa)          ROLE_NAME="qa.md"; DSUF="qa-validation"; TITLE="QA Validation"
               RANKED="PASS NEEDS_REWORK"; WANT_VSET="NEEDS_REWORK PASS "; NWORD="two" ;;
  *) refuse "--gate '$GATE' is not code-review or qa" ;;
esac
[ "$GATE" = qa ] || [ -z "$STORY_F$R_BASE" ] || refuse "--story and --range are read only under --gate qa; $USAGE"
# The merge decides the exemption over the manifest's base..sha, the whole story on every pass; a
# caller-supplied range could only narrow it.
[ -n "$SERIAL" ] || [ -z "$R_BASE" ] || refuse "--range is read only by --check-serial; the merge decides the record-only exemption over the manifest's base and sha (the whole story's range on every pass); $USAGE"
# ONE SPRINT PER PATH (STORY-BIND, --gate qa). --check-serial reads the sprint <N> from the review's logical directory
# and the merge from the shard directory's physical `docs/reviews/s<N>/shards/` parent, so a symlinked directory naming
# another s<M> would choose the sprint for either reader. one_sprint <slot dir, logical> <slot dir, physical> refuses
# when the two spellings name different sprints (compared as review_sprint answers, never as paths), naming both.
one_sprint() {
  os_l_="$(review_sprint "$1")" || os_l_=""; os_p_="$(review_sprint "$2")" || os_p_=""
  [ "$os_l_" = "$os_p_" ] \
    || refuse "STORY-BIND: the review path names two sprints: the logical directory $1 reads sprint ${os_l_:-<none>} and the physical directory $2 reads sprint ${os_p_:-<none>}; write the review at the path qa.md names, with no symlink choosing its sprint"
}
[ -z "$SERIAL" ] || [ "$GATE" != qa ] || one_sprint "$(cd "$(dirname "$SERIAL")" 2> /dev/null && pwd)" "$(cd "$(dirname "$SERIAL")" 2> /dev/null && pwd -P)"
if [ -n "$SERIAL$RV$NG3$FS_N" ]; then :
else
SDIR="${SDIR%/}"
[ -d "$SDIR" ] || refuse "shard directory $SDIR does not exist"
[ "$GATE" != qa ] || one_sprint "$(cd "$SDIR/../.." 2> /dev/null && pwd)" "$(cd "$SDIR/../.." 2> /dev/null && pwd -P)"
SDIR_IN="$SDIR"; SDIR="$(cd "$SDIR" && pwd -P)" || refuse "shard directory is not enterable"
if [ -z "$CHECK" ]; then
case "$OUT" in */) refuse "--out $OUT names a directory" ;; esac
OUT_DIR="$(dirname "$OUT")"
[ -d "$OUT_DIR" ] || refuse "the directory of --out ($OUT_DIR) does not exist"
OUT="$(cd "$OUT_DIR" && pwd -P)/$(basename "$OUT")" || refuse "the directory of --out is not enterable"
case "$OUT" in "$SDIR"/*) refuse "--out $OUT is inside the shard directory" ;; esac
else
  # The target's KEY is its basename alone. A target inside the shard directory is spelled exactly as
  # the merge's own staging spells it (the physical SDIR), so a refusal text is byte-equal to the
  # full merge's. A target OUTSIDE it is --mark's pre-write snapshot: it is checked against this
  # directory's map and siblings, and its content seal is --mark's own call on the real file.
  CHECK_DIR="$(cd "$(dirname "$CHECK")" 2>/dev/null && pwd -P)" || refuse "the directory of --check-shard $CHECK is not enterable"
  CHECK="$CHECK_DIR/$(basename "$CHECK")"
  CHECK_IN=0; [ "$CHECK_DIR" = "$SDIR" ] && CHECK_IN=1
fi
fi # end the shard-directory resolution (skipped by --check-serial)

T="$(mktemp -d "${TMPDIR:-/tmp}/merge-review-shards.XXXXXX")" || refuse "mktemp failed"
G3LOCK=""
trap 'rm -rf "$T"; g3_unlock' EXIT
TAB="$(printf '\t')"
NL_='
'

GATE_MD=""
for c in "$ROOT/.claude/skills/ai-dlc/steps/gate-validation.md" "$ROOT/core/skills/ai-dlc/steps/gate-validation.md"; do
  [ -r "$c" ] && { GATE_MD="$c"; break; }
done
[ -n "$GATE_MD" ] || refuse "gate-validation.md is not readable in either layout under $ROOT"
ROLE_MD=""
for c in "$ROOT/.claude/team-roles/$ROLE_NAME" "$ROOT/core/team-roles/$ROLE_NAME"; do
  [ -r "$c" ] && { ROLE_MD="$c"; break; }
done
[ -n "$ROLE_MD" ] || refuse "$ROLE_NAME is not readable in either layout under $ROOT"

PATS="$(sed -n "s/.*grep -inE '\(.*\)' <review-file>.*/\1/p" "$GATE_MD")"
n_pat="$(printf '%s\n' "$PATS" | grep -c .)" || n_pat=0
[ "$n_pat" = "1" ] || refuse "found $n_pat \`grep -inE '<pattern>' <review-file>\` directives in $GATE_MD (want exactly 1); Check 1's pattern is derived, never retyped"
PAT="$PATS"

# Byte-identical to vocab_extract_review_verdicts in scripts/render-vocabulary-index.sh.
VSET="$(awk '/^## Verdict$/ { on = 1; next }
       on && /^[A-Z_]+( \| [A-Z_]+)+$/ { n = split($0, m, /[[:blank:]]*\|[[:blank:]]*/)
                                         for (i = 1; i <= n; i++) print m[i]; exit }' "$ROLE_MD" \
    | LC_ALL=C sort -u | tr '\n' ' ')"
[ "$VSET" = "$WANT_VSET" ] \
  || refuse "$ROLE_NAME's ## Verdict template declares '${VSET% }', not exactly $RANKED; the worst-of ranking orders only those $NWORD"
if [ -n "$FS_N" ]; then mrs_freeze_story "$FS_N" "$FS_I" "$FS_WT"; exit $?; fi
if [ -n "$NG3" ]; then
  if [ -n "$TDIR" ]; then g3_pop "$NG3"; else next_gate3 "$NG3"; fi
  exit 0
fi
# ---- --read-verdict (header: READ-VERDICT). check1_read and the lifted set, nothing else; before the severity lift,
# so a qa read prints no container LEGACY line.
if [ -n "$RV" ]; then
  check1_read "$RV"
  [ "$C1N" -ge 1 ] || refuse "$RV matches Check 1's verdict pattern 0 time(s), so it carries no verdict to read"
  [ "$C1D" -eq 1 ] || refuse "$RV matches Check 1's verdict pattern $C1N time(s) reading $C1D different values ($C1L); one review file carries one verdict"
  rv_in_=0
  for rv_v_ in $RANKED; do [ "$rv_v_" != "$C1V" ] || rv_in_=1; done
  [ "$rv_in_" = 1 ] || refuse "Check 1 reads '$C1V' from $RV, which is not one of $RANKED ($ROLE_NAME's ## Verdict set)"
  printf 'VERDICT: %s verdict=%s\n' "$RV" "$C1V"
  exit 0
fi
# THE FINDING-CLASS SET (header: SHARD GRAMMAR, THE CLASS LINE). Byte-identical to CLASS_SET_AWK in
# scripts/render-vocabulary-index.sh (I129). Lifted for BOTH gates from the gate's own role file;
# empty when the installed role file declares none.
CLASS_SET_AWK='/^Class: [A-Z_]+( \| [A-Z_]+)+$/ { n = split(substr($0, 8), m, /[[:blank:]]*\|[[:blank:]]*/); for (i = 1; i <= n; i++) print m[i]; exit }'
CLASS_SET="$(awk "$CLASS_SET_AWK" "$ROLE_MD" | LC_ALL=C sort -u | tr '\n' ' ')"
CRIT_NAME=""; IMP_NAME=""; SUG_NAME=""; SEV=1
CNAMES="$(lift_containers "$ROLE_MD")"
set -f; set -- $CNAMES; set +f
if [ "$GATE" = qa ] && [ "$#" -eq 0 ]; then
  SEV=0
  printf 'LEGACY: %s declares no severity containers; QA verdict backing is count-only\n' "$ROLE_MD"
else
  [ "$#" -eq 3 ] && [ -n "$1" ] && [ -n "$2" ] && [ -n "$3" ] \
    || refuse "$ROLE_NAME's ## Findings template declares $# severity container(s) ('${CNAMES% }'), not exactly three; the verdict-backing rule reads the first two as the Critical and Important classes"
  CRIT_NAME="$1"; IMP_NAME="$2"; SUG_NAME="$3"
fi

# ---- CANONICAL RUN (header). canon_gate <file> <owner> <repo or empty> <base or empty> <frozen or empty>:
# under a PASS in WORST, the file must carry QA's own canonical run and its summary with counts, or the
# record-only exemption over <base>..<frozen>. The partition and both grammars are record-only-diff.sh's.
CANON_SENTINEL='column-0 `Canonical run:`'
# THE ADVISOR LINE's era sentinel (header: SHARD GRAMMAR, ADVISOR LINE), matched as CANON_SENTINEL is.
ADVISOR_SENTINEL='column-0 `advisor:`'
# The serial reviewed-sha line's era sentinel (header: CHECK-SERIAL, THE LEAD'S RE-RUN), qa.md's own prescription.
RSHA_SENTINEL='column-0 `reviewed-sha: <full go-signal sha>`'
RO="$AI_DLC_SELF_DIR/record-only-diff.sh"
# ---- THE ADVISOR LINE (header: SHARD GRAMMAR). adv_gate <file>: one function for the per-shard check
# and --check-serial. The caller sets ADV_AT (`legacy` acquits an absent line; any other value holds
# it), ADV_AT_PATH (named in the LEGACY line) and ADV_WHY (appended to the absence refusal) first.
# The label is matched CASE-SENSITIVELY: graph's s319 shards carry 8 prose lines opening `Advisor:` or
# `- Advisor:` and 0 lowercase ones, so a case-insensitive malformed-line refusal would refuse a
# legacy shard in every era (BL-790 body).
ADV_LEG=""
# ---- --check-serial (header: CHECK-SERIAL). The merge's own Check 1 read-back and set membership on
# ONE serial file, then, under --gate qa, the FAIL ROWS rules over its own table and findings.
if [ -n "$SERIAL" ]; then
  check1_read "$SERIAL"
  [ "$C1N" -ge 1 ] \
    || refuse "$SERIAL matches Check 1's verdict pattern 0 time(s); write the verdict as '## Verdict' with the value alone on the next non-blank line, or as one 'Verdict: <VALUE>' line"
  [ "$C1D" = 1 ] \
    || refuse "$SERIAL matches Check 1's verdict pattern $C1N time(s) reading $C1D different values ($C1L); matches reading one value are one verdict, different values fail Check 1. Write the verdict in one form, never both, and keep every other line off that pattern (per-AC results go in a pipe-led table)"
  case " $RANKED " in
    *" $C1V "*) ;;
    *) refuse "Check 1 reads '$C1V' from $SERIAL, which is not one of $RANKED ($ROLE_NAME's ## Verdict set); write the value alone, a member of that set" ;;
  esac
  # THE ADVISOR LINE, both gates, keyed on the INSTALLED role file (the seat runs this before it returns).
  ADV_AT_PATH="$ROLE_MD"; ADV_WHY="; $ROLE_MD prescribes it"
  if adv_has "$ROLE_MD"; then ADV_AT="present"; else ADV_AT="legacy"; fi
  adv_gate "$SERIAL"
  class_gate "$SERIAL"
  if [ "$GATE" = qa ]; then
    WORST="$C1V"
    printf '%s\n' "$SERIAL" > "$T/serialfiles" || refuse "cannot stage the serial file"
    fail_gate "$SERIAL" serial "$T/serialfiles"
    sr_repo_="$(git -C "$(dirname "$SERIAL")" rev-parse --show-toplevel 2>/dev/null < /dev/null)" || sr_repo_=""
    # THE RANGE'S TWO COMMITS (header: CHECK-SERIAL, THE LEAD'S RE-RUN): qa.md is read at the base, never at the frozen
    # sha the seat's range ends at, so a commit inside the range cannot change the rule the review is held to.
    sr_b_=""; sr_f_=""
    if [ -n "$sr_repo_" ]; then
      [ -z "$R_BASE" ] || sr_b_="$(git --no-replace-objects -C "$sr_repo_" rev-parse -q --verify "${R_BASE}^{commit}" 2> /dev/null < /dev/null)" || sr_b_=""
      [ -z "$R_FROZEN" ] || sr_f_="$(git --no-replace-objects -C "$sr_repo_" rev-parse -q --verify "${R_FROZEN}^{commit}" 2> /dev/null < /dev/null)" || sr_f_=""
    fi
    if [ "$LEAD" = 1 ]; then
      # THE LEAD'S RE-RUN (header: CHECK-SERIAL): the review is the lead-assigned file at its physical docs/reviews/s<N>/
      # slot in its own repository, the go-signal sha the frozen end, and the base the story's lead record's `dispatch:`
      # (written by --record-dispatch at dev dispatch). With no record, LEGACY-UNRECORDED: the seat's base, as before.
      [ -n "$sr_repo_" ] || refuse "$SERIAL is not inside a git worktree; the lead re-runs the check on the review file at the path it assigned"
      lead_checkout_only "$sr_repo_" "--lead-range: the review's repository"
      [ -n "$sr_f_" ] || refuse "--lead-range go-signal sha '${R_FROZEN}' is not a commit in $sr_repo_; pass the full sha the lead recorded at the gate-2 go-signal"
      sr_top_="$(cd "$sr_repo_" 2> /dev/null && pwd -P)" && sr_pd_="$(cd "$(dirname "$SERIAL")" 2> /dev/null && pwd -P)" \
        && sr_ln_="$(review_sprint "$(dirname "$SERIAL")")" && [ "$sr_pd_" = "$sr_top_/docs/reviews/s$sr_ln_" ] \
        || refuse "$SERIAL is not at docs/reviews/s<N>/ in its own repository $sr_repo_ (physically ${sr_pd_:-unresolved}); the lead re-runs the check on the review path it assigned, never on a path the seat reports"
      sr_li_=""; sr_rec_=0
      case "$(basename "$SERIAL")" in
        ?*-"$DSUF".md) sr_li_="$(basename "$SERIAL" ".md")"; sr_li_="${sr_li_%-"$DSUF"}" ;;
        ?*-"$DSUF"-p*.md) sr_li_="$(basename "$SERIAL" ".md")"; sr_li_="${sr_li_%-"$DSUF"-p*}" ;;
      esac
      sr_rn_="s$sr_ln_-$sr_li_"
      sr_rp_="$(lead_record_path "$sr_repo_" "$sr_rn_")" || refuse "$SERIAL names no story index the lead record can be keyed on (s$sr_ln_-${sr_li_:-<none>}); write the review at the path qa.md names"
      if sr_rd_="$(lead_record_get "$sr_repo_" "$sr_rn_" dispatch)" \
        && sr_b_="$(git --no-replace-objects -C "$sr_repo_" rev-parse -q --verify "${sr_rd_}^{commit}" 2> /dev/null < /dev/null)"; then
        GIT_NO_REPLACE_OBJECTS=1 GIT_GRAFT_FILE=/dev/null/ai-dlc-no-grafts git -C "$sr_repo_" merge-base --is-ancestor "$sr_b_" "$sr_f_" 2> /dev/null < /dev/null \
          || refuse "the go-signal sha $sr_f_ does not descend from the dispatch sha $sr_b_ in $sr_rp_, so $SERIAL reviewed a history the story was not dispatched on; send the story back to the dev to rebuild it on its dispatched branch"
        sr_rec_=1
      else
        sr_b_=""
        [ -z "$SEAT_B" ] || [ "$SEAT_B" = - ] \
          || sr_b_="$(git --no-replace-objects -C "$sr_repo_" rev-parse -q --verify "${SEAT_B}^{commit}" 2> /dev/null < /dev/null)" || sr_b_=""
        printf 'LEGACY-UNRECORDED: %s has no dispatch record at %s; checked over the seat base %s as 0.994.0 did (the dispatch step writes it with --record-dispatch)\n' "$sr_rn_" "$sr_rp_" "${SEAT_B:--}"
      fi
      R_BASE="$sr_b_"
    fi
    sr_qa_at "$sr_repo_" "$sr_b_" || SR_QA_AT=""
    if [ "$LEAD" = 1 ]; then
      # THE REVIEWED SHA (header: CHECK-SERIAL, THE LEAD'S RE-RUN), held when qa.md at the dispatch sha prescribes the
      # serial line; LEGACY otherwise. Exactly one column-0 line outside fences, its value the go-signal sha alone.
      if [ -n "$SR_QA_AT" ] && grep -qF -- "$RSHA_SENTINEL" "$T/qa-at-b"; then
        # The merge's own per-shard reader (parse_shard's R line: the count, then the first value, `-` when empty).
        sr_rl_="$(parse_shard "$SERIAL" | awk '$1 == "R" { n = $2; sub(/^R [0-9]+ /, ""); print n "\t" $0; exit }')" \
          || refuse "parsing $SERIAL did not run"
        [ "${sr_rl_%%$'\t'*}" = 1 ] \
          || refuse "$SERIAL carries ${sr_rl_%%$'\t'*} 'reviewed-sha:' line(s) outside a fence; $SR_QA_AT prescribes exactly one, naming the go-signal sha $sr_f_"
        sr_rv_="${sr_rl_#*$'\t'}"
        [ "$sr_rv_" = "$sr_f_" ] \
          || refuse "$SERIAL reviewed '${sr_rv_:-<empty>}', not the go-signal sha $sr_f_ alone; the validation is of another tree, or its reviewed-sha: line carries more than the full sha"
      else
        printf 'LEGACY: reviewed-sha not checked: %s prescribes no %s line\n' "${SR_QA_AT:-$ROLE_NAME (absent at $sr_b_ and on disk)}" "$RSHA_SENTINEL"
      fi
    fi
    # ROLE_MD sits under a root the environment may choose (AI_DLC_PROJECT_ROOT, CLAUDE_PROJECT_DIR), so it can hold
    # the rule but never acquit it: LEGACY also needs the checked repo's own qa.md (at the range's base, else on disk,
    # either layout) to lack the sentinel. An unreadable one holds (header: CANONICAL RUN, LEGACY). Under --lead-range
    # with qa.md a tracked blob at the dispatch base, that blob alone decides (sr_era), as the merge decides from qa.md
    # at its frozen sha and as the run record's era is decided below. The blob decides only when the dispatch record
    # named the base: a LEGACY-UNRECORDED story's base is the seat's own, and a seat must not choose its era by choosing
    # an old base, so there the installed qa.md holds as before and its refusal names the remedy (sr_rh_).
    sr_bd_=0; if [ "$LEAD" = 1 ] && [ "${SR_QA_TRK:-0}" = 1 ] && [ "${sr_rec_:-0}" = 1 ]; then sr_bd_=1; fi
    sr_rh_=0; sr_unrec_=0; [ "$LEAD" = 0 ] || [ "${sr_rec_:-0}" = 1 ] || sr_unrec_=1
    sr_era "$CANON_SENTINEL" "$sr_bd_"; sr_held_=1; sr_leg_="$ROLE_MD"
    [ "$sr_unrec_" = 0 ] || [ "$SR_ERA" != role ] || grep -qF -- "$CANON_SENTINEL" "$T/qa-at-b" || sr_rh_=1
    case "$SR_ERA" in
      role) : ;;
      absent) CG_NOTE=" (held: $ROLE_MD prescribes no $CANON_SENTINEL label, and the checked repo ${sr_repo_:-<none>} has no $ROLE_NAME in either layout${sr_b_:+ at $sr_b_ or on disk})" ;;
      base) grep -qF -- "$CANON_SENTINEL" "$ROLE_MD" || CG_NOTE=" (held: $SR_QA_AT prescribes the $CANON_SENTINEL label; $ROLE_MD, under the project root, does not)" ;;
      *) sr_held_=0; sr_leg_="$SR_QA_AT" ;;
    esac
    if [ "$sr_held_" = 1 ]; then
      [ -z "$R_BASE" ] || [ -n "$sr_repo_" ] || refuse "--range was given and $SERIAL is not inside a git worktree to read it in"
      sr_conv_=""; [ -z "$sr_repo_" ] || [ ! -r "$sr_repo_/docs/coding-conventions.md" ] || sr_conv_="$sr_repo_/docs/coding-conventions.md"
      sr_idx_=""
      case "$(basename "$SERIAL")" in
        ?*-"$DSUF".md) sr_idx_="$(basename "$SERIAL" ".md")"; sr_idx_="${sr_idx_%-"$DSUF"}" ;;
        ?*-"$DSUF"-p*.md) sr_idx_="$(basename "$SERIAL" ".md")"; case "${sr_idx_##*-"$DSUF"-p}" in ''|*[!0-9]*) sr_idx_="" ;; *) sr_idx_="${sr_idx_%-"$DSUF"-p*}" ;; esac ;;
      esac
      sr_n_="$(cd "$(dirname "$SERIAL")" 2> /dev/null && review_sprint "$(pwd)")" || sr_n_=""
      # THE RUN RECORD (header): the era is qa.md at the range's base in the review's repository (SR_QA_AT, on disk with
      # no range), else the installed ROLE_MD; the frozen sha is the go-signal sha, else the review repository's HEAD.
      # ROLE_MD can hold the era and never acquit it, as for the canonical lines: a seat that strips the sentinel from the
      # review repository's on-disk qa.md does not reach LEGACY while the lead's installed qa.md prescribes --record-run.
      # Under --lead-range, when qa.md is a tracked blob at the dispatch base, that blob ALONE decides, as the merge decides
      # from qa.md at its base: a seat cannot edit a committed base, and a lead whose install moved past the base (a pull
      # mid-sprint) must not hold a serial story the merge would read LEGACY for the same base.
      # The decision is sr_era's, shared with the canonical lines above; only an absent qa.md differs (legacy here).
      RB_ERA=legacy; RB_AT="${SR_QA_AT:-$ROLE_MD}"
      sr_era "$RUN_SENTINEL" "$sr_bd_"
      case "$SR_ERA" in role|base) RB_ERA=held ;; esac
      [ "$sr_unrec_" = 0 ] || [ "$SR_ERA" != role ] || grep -qF -- "$RUN_SENTINEL" "$T/qa-at-b" || sr_rh_=1
      [ "$sr_rh_" = 0 ] || CG_NOTE="$CG_NOTE (held by the installed $ROLE_MD, not by qa.md at the seat base ${SEAT_B:--}: $sr_rn_ has no dispatch record, and a seat-supplied base never decides the era; record the dispatch with 'merge-review-shards.sh --record-dispatch $sr_rn_ <dispatch sha>' from the lead checkout, or re-run QA at the current base)"
      RB_SHA="$sr_f_"; [ -n "$RB_SHA" ] || [ -z "$sr_repo_" ] || RB_SHA="$(git --no-replace-objects -C "$sr_repo_" rev-parse -q --verify HEAD 2> /dev/null < /dev/null)" || RB_SHA=""
      RB_REPO="$sr_repo_"; RB_NAME=""; [ -z "$sr_n_" ] || [ -z "$sr_idx_" ] || RB_NAME="s$sr_n_-$sr_idx_"
      RB_KEY="run.$(basename "$SERIAL")"; RB_WT="$sr_repo_"; RB_ARG="$SERIAL"; RB_FZ="${sr_f_:-<the full go-signal sha>}"
      # THE WAIVER's base (canon_gate): lead-written only under --lead-range over a recorded dispatch.
      sr_lw_=seat; if [ "$LEAD" = 1 ] && [ "${sr_rec_:-0}" = 1 ]; then sr_lw_=lead; fi
      canon_gate "$SERIAL" serial "$sr_repo_" "$R_BASE" "$R_FROZEN" "$sr_conv_" "$sr_idx_" "$sr_n_" "$sr_lw_"
    else
      printf 'LEGACY: canonical-run lines not checked: %s prescribes no %s label\n' "$sr_leg_" "$CANON_SENTINEL"
    fi
  fi
  printf 'SERIAL-OK: %s verdict=%s\n' "$SERIAL" "$C1V"
  if [ -n "$TDIR" ]; then mrs_persist_start "$SERIAL"; else mrs_next_gate3 "$SERIAL"; fi
  exit 0
fi

# ---- the manifest, and the re-derived part map ------------------------------------------
MF="$SDIR/.manifest"
[ -f "$MF" ] || refuse "no manifest at $MF (partition-review-diff.sh --map ... --shard-dir writes it)"
for k in worktree base sha min-files max-parts; do
  n="$(awk -F'\t' -v k="$k" '$1 == k { n++ } END { print n + 0 }' "$MF")"
  [ "$n" = "1" ] || refuse "$MF carries $n '$k' line(s); want exactly 1"
done
M_WT="$(mf worktree)"; M_BASE="$(mf base)"; M_SHA="$(mf sha)"; M_MIN="$(mf min-files)"; M_MAX="$(mf max-parts)"
case "$M_SHA" in *[!0-9a-f]*|"") refuse "$MF sha '$M_SHA' is not a full hex object name" ;; esac
[ "${#M_SHA}" -eq 40 ] || [ "${#M_SHA}" -eq 64 ] || refuse "$MF sha '$M_SHA' is not a FULL object name (40 or 64)"
awk -F'\t' '$1 == "part" { sub(/^part\t/, ""); print }' "$MF" > "$T/mfmap" || refuse "cannot stage the manifest map"
grep -q . "$T/mfmap" || refuse "$MF lists no part"
SB="$(basename "$SDIR")"
S12="$(printf '%s' "$M_SHA" | cut -c1-12)"
DPASS=""
case "$SB" in
  *-"$DSUF-$S12") IDX="${SB%-"$DSUF-$S12"}" ;;
  *-"$DSUF-$S12"-p*) IDX="${SB%-"$DSUF-$S12"-p*}"; DPASS="${SB##*-"$DSUF-$S12"-p}" ;;
  *) refuse "shard directory $SB is not <idx>-$DSUF-<sha12> for the manifest's sha $M_SHA (a later pass appends -p<M>)" ;;
esac
[ -n "$IDX" ] || refuse "shard directory $SB names no story index"
[ -z "$DPASS" ] || pass_ok "$DPASS" \
  || refuse "shard directory $SB carries pass marker -p$DPASS; a pass marker is -p<M> with M an integer >= 2 (pass 1 carries none)"
if [ -z "$CHECK" ]; then
OB="$(basename "$OUT")"
OPASS=""
case "$OB" in
  "$IDX-$DSUF.md") ;;
  "$IDX-$DSUF"-p*.md) OPASS="${OB#"$IDX-$DSUF"-p}"; OPASS="${OPASS%.md}"
    pass_ok "$OPASS" \
      || refuse "--out $OB carries pass marker -p$OPASS; a pass marker is -p<M> with M an integer >= 2 (pass 1 carries none)" ;;
  *) refuse "--out $OB is not $IDX-$DSUF.md or $IDX-$DSUF-p<M>.md, the --gate $GATE review file for shard directory $SB" ;;
esac
[ "$OPASS" = "$DPASS" ] \
  || refuse "pass marker mismatch: shard directory $SB is $(pass_name "$DPASS") and --out $OB is $(pass_name "$OPASS"); a shard directory is merged only into its own pass's review file"
fi
# THE PARTITION RECORD (header), --gate qa merge only: the lead's record of the partition, named by the shard
# directory's s<N> (shard_slot: its docs/reviews/s<N>/shards/ path below the worktree top, read the same through the
# spelling given and physically) and $IDX, decides the base, the sha and (with the frozen tree) the canonical-run era.
# No record, or one missing a key: LEGACY-UNRECORDED and the 0.994.0 merge. A record: .manifest's base and sha must equal it.
PR_ERA=""
if [ "$GATE" = qa ] && [ -z "$CHECK" ]; then
  lead_checkout_only "$SDIR" "the qa merge: the shard directory"
  shard_slot "$SDIR_IN" "the qa merge: the shard directory"; pr_n_="$SS_N"
  pr_nm_="s$pr_n_-$IDX"; pr_b_=""; pr_s_=""
  # Keyed PER SHARD DIRECTORY (<idx>-qa-validation-<sha12>[-p<M>]): each pass's partition has its own keys, so an
  # earlier pass's values are never compared with a later pass's manifest.
  pr_k_="$SB"
  pr_b_="$(lead_record_get "$SDIR" "$pr_nm_" "partition-base.$pr_k_")" || pr_b_=""
  pr_s_="$(lead_record_get "$SDIR" "$pr_nm_" "partition-sha.$pr_k_")" || pr_s_=""
  PR_ERA="$(lead_record_get "$SDIR" "$pr_nm_" "qa-era.$pr_k_")" || PR_ERA=""
  if [ -z "$pr_b_" ] || [ -z "$pr_s_" ] || [ -z "$PR_ERA" ]; then
    PR_ERA=""
    printf 'LEGACY-UNRECORDED: story %s (%s) has no partition record for %s (merge-review-shards.sh --record-partition, at the gate-2 partition); base, sha and the canonical-run era are read from %s and the frozen tree as before 0.995.0\n' "$IDX" "$pr_nm_" "$SB" "$MF"
  else
    [ "$PR_ERA" = legacy ] || PR_ERA=held
    [ "$pr_b_" = "$M_BASE" ] \
      || refuse "the lead's partition record $pr_nm_ names base $pr_b_, and $MF names base $M_BASE: this shard directory is not the partition the lead recorded. Remove it, re-partition (implementation.md Gate-2 dispatch: partition-review-diff.sh --map, then --record-partition) and re-dispatch every QA seat of the story"
    [ "$pr_s_" = "$M_SHA" ] \
      || refuse "the lead's partition record $pr_nm_ names sha $pr_s_, and $MF names sha $M_SHA: this shard directory is not the partition the lead recorded. Remove it, re-partition (implementation.md Gate-2 dispatch: partition-review-diff.sh --map, then --record-partition) and re-dispatch every QA seat of the story"
  fi
fi

PART="$SELF_DIR/partition-review-diff.sh"
[ -f "$PART" ] || refuse "cannot re-derive the part map: $PART is absent"
# A NARROWED manifest (`narrow-from\t<path>`, partition-review-diff.sh THE NARROWED RE-REVIEW) is
# re-derived with that prior handed back, resolved against the shard directory's work tree, where the
# review files live. Without it the map is re-derived flagless, and the cmp below refuses whenever that
# map differs; an empty residue makes the two partitions identical, and the cmp accepts it.
n_nf="$(awk -F'\t' '$1 == "narrow-from" { n++ } END { print n + 0 }' "$MF")"
[ "$n_nf" -le 1 ] || refuse "$MF carries $n_nf 'narrow-from' line(s); want at most 1"
NF_ARGS=()
if [ "$n_nf" = 1 ]; then
  M_NF="$(mf narrow-from)"
  NF_TOP="$(git -C "$SDIR" rev-parse --show-toplevel 2>/dev/null < /dev/null)" \
    || refuse "$MF is narrowed from $M_NF, but $SDIR is not inside a git work tree to resolve it in"
  [ -f "$NF_TOP/$M_NF" ] || refuse "$MF is narrowed from $M_NF, which is not a file under $NF_TOP"
  NF_ARGS=(--narrow-from "$NF_TOP/$M_NF")
fi
mrs_sib "$PART" prd_main --map "$M_WT" "$M_BASE" "$M_SHA" --min-files "$M_MIN" --max-parts "$M_MAX" ${NF_ARGS[@]+"${NF_ARGS[@]}"} > "$T/map" 2> "$T/map.err"; prc=$?
[ "$prc" -eq 0 ] || refuse "partition-review-diff.sh --map re-run exited $prc: $(head -1 "$T/map") $(head -1 "$T/map.err")"
cmp -s "$T/map" "$T/mfmap" || refuse "the part map re-derived from $MF's inputs differs from the map it records; the shards were briefed on another partition"
K="$(grep -c . "$T/map")" || K=0
[ "$K" -ge 2 ] || refuse "the part map has $K part(s); a merge needs two or more"
W=${#K}
ORDINALS="$(cut -f1 "$T/map" | tr '\n' ' ')"; ORDINALS="${ORDINALS% }"

# ---- the cross groups, read from their one speller ----------------------------------------
# CROSS_KEYS is `cross` when the table has one row (K=2) and `cross-1 .. cross-<G>` otherwise;
# nothing here restates the construction. CROSS_FIRST is the execution owner (header).
XPART="$SELF_DIR/partition-document.sh"
[ -f "$XPART" ] || refuse "cannot read the cross groups: $XPART is absent"
mrs_sib "$XPART" pdoc_main --cross-groups "$K" > "$T/groups" 2> "$T/groups.err" < /dev/null; grc=$?
[ "$grc" -eq 0 ] || refuse "partition-document.sh --cross-groups $K exited $grc: $(head -1 "$T/groups.err")"
G="$(grep -c . "$T/groups")" || G=0
[ "$G" -ge 1 ] || refuse "partition-document.sh --cross-groups $K printed no group"
i=0
while IFS="$TAB" read -r gg gl; do
  i=$((i + 1))
  [ "$gg" = "$i" ] && [[ $gl =~ ^[0-9]+(,[0-9]+)+$ ]] \
    || refuse "partition-document.sh --cross-groups $K printed row $i as '$gg	$gl'; want <g>\\t<ordinal,ordinal,...> with g = 1..G in order"
done < "$T/groups"
if [ "$G" -eq 1 ]; then XTABLE_KEYS="cross"
else XTABLE_KEYS="$(awk '{ printf "%scross-%d", (NR > 1 ? " " : ""), NR }' "$T/groups")"; fi
cross_shape grouped


# ---- THE SEAL READER, for the owner-duplicate check under --check-shard ---------------------
# Copied, not sourced: wait-for-deliverable.sh executes on load and exports no library. Each body
# is byte-identical to its definition there (has_marker, content_hash, seal_body, seal_of); the
# byte-compare that binds the copies is owed by the fixture (header: SEAT-COMPLETE).
MARK_TOKEN="seat-complete: "

# ---- THE KEY= ENGINE AT THE FROZEN SHA (the legacy rule, header: SEAT-COMPLETE) ---------------
# Set-level, so read once and memoised. ENGINE is `present` (the frozen tree's wait-for-deliverable.sh
# carries the sentinel the key= writer carries), `absent` (the file is there without it: the tree
# predates the key= engine) or `unreadable` (no commit, or the file in neither layout) -- which
# never acquits.
ENGINE=""; ENGINE_AT=""
# ---- qa.md AT THE FROZEN SHA (the SEVERITY BOUNDARY, header: VERDICT BACKING) -------------------
# Set-level, memoised. QA_AT is `legacy` when the frozen tree's installed qa.md (consumer layout
# first, then the distribution's) lifts NO severity container -- the shards were briefed on a qa.md
# that never asked for one; `severity` when it lifts any; `unreadable` when the commit or the file in
# both layouts cannot be read. Only `legacy` acquits; `unreadable` never does, as the key= rule's
# `unreadable` engine never acquits a marker. The rule that judges stays the CURRENT qa.md's.
QA_AT=""; QA_AT_PATH=""
# ---- THE GATE'S ROLE FILE AT THE FROZEN SHA (the ADVISOR LINE's era, header: SHARD GRAMMAR) --------
# Set-level, memoised, one reader for both gates (ROLE_NAME). ADV_AT is `legacy` when the role file the
# shards were written under carries no ADVISOR_SENTINEL, `present` when it carries it, `disk` when the
# file is untracked at the frozen sha and the ON-DISK installed copy in the manifest's worktree carries
# it, `unreadable` when neither the commit nor either layout on disk can be read. Only `legacy`
# acquits an absent line. The on-disk read is the canonical-run arm's own fallback, taken only when the
# file is tracked in neither layout at the sha; a copy found there decides, as there.
ADV_AT=""; ADV_AT_PATH=""; ADV_WHY=""
SEAL_SH="$SELF_DIR/content-seal.sh"

# ---- the shard set ----------------------------------------------------------------------
# --check-shard skips this staging: its one shard's key is taken from the target's own name.
if [ -z "$CHECK" ]; then
: > "$T/shards" || refuse "cannot stage the shard set"
for f in "$SDIR"/*; do
  [ -e "$f" ] || continue
  b="$(basename "$f")"
  [ -f "$f" ] || refuse "$f is not a regular file; the shard directory holds only <ordinal>.md and the cross shards ($CROSS_KEYS)"
  key_of_name "$b" || key_refuse "$?" "$f"
  key="$KEY_OF"
  printf '%s\t%s\n' "$key" "$f" >> "$T/shards" || refuse "cannot stage the shard set"
done
dup="$(cut -f1 "$T/shards" | sort | uniq -d | head -1)"
[ -z "$dup" ] || refuse_to "$(awk -F'\t' -v k="$dup" '$1 == k { b = $2; sub(/.*\//, "", b); printf "%s%s", (n++ ? " " : ""), b }' "$T/shards")" \
  "shard $dup was delivered more than once in $SDIR"
# The cross shards delivered are ONE of two shapes at any K: a lone `cross.md`, or EXACTLY the
# table's `cross-1..G` (`cross.md` again when G=1). A mix of the two, a `cross-<g>` the table does
# not print, and a partial `cross-<g>` set (the missing-shard loop) are each refused by name.
x_plain=0; x_num=0
while IFS="$TAB" read -r xk xf; do
  case "$xk" in
    cross) x_plain=1 ;;
    cross-*) x_num=1
      case " $XTABLE_KEYS " in *" $xk "*) ;; *) refuse "$xf is $xk, which partition-document.sh --cross-groups $K does not print (the cross shards for K=$K are: $XTABLE_KEYS, or one cross.md)" ;; esac ;;
  esac
done < "$T/shards"
[ "$x_plain" -eq 1 ] && [ "$x_num" -eq 1 ] \
  && refuse "$SDIR mixes cross.md with cross-<g>.md; a shard set is one cross shape or the other (for K=$K: one cross.md, or $XTABLE_KEYS)"
if [ "$x_plain" -eq 1 ]; then cross_shape lone; fi
x_alt=""; [ "$XTABLE_KEYS" = cross ] || [ "$CROSS_KEYS" = cross ] || x_alt=", or one cross.md in place of the groups"
for idx in $ORDINALS $CROSS_KEYS; do
  [ -n "$(awk -F'\t' -v k="$idx" '$1 == k { print; exit }' "$T/shards")" ] \
    || refuse_to "$idx" "shard $idx is missing from $SDIR (expected: $ORDINALS and $CROSS_KEYS$x_alt)"
done

# ---- seat-complete (the belt; the join beat's --complete is the braces) --------------------
# If ANY shard's last non-blank line is the marker, every shard's must be. See the header.
: > "$T/sc" || refuse "cannot stage the completion check"
while IFS="$TAB" read -r sk sf_; do
  # Y carries the marker's declared count (`findings=<n>`, `-` when absent), checked per shard below.
  if awk 'NF { l = $0 } END { exit !(l ~ /^seat-complete: /) }' "$sf_"; then
    printf 'Y\t%s\t%s\n' "$sk" "$(awk 'NF { l = $0 } END { if (match(l, /findings=[0-9]+[ \t]*$/)) { v = substr(l, RSTART + 9); sub(/[ \t]+$/, "", v); print v } else print "-" }' "$sf_")" >> "$T/sc"
  else printf 'N\t%s\t%s\n' "$sk" "$sf_" >> "$T/sc"; fi || refuse "cannot stage the completion check"
done < "$T/shards"
if grep -q '^Y' "$T/sc" && grep -q '^N' "$T/sc"; then
  sc_bad="$(awk -F'\t' '$1 == "N" { print $3; exit }' "$T/sc")"
  refuse_to "$(awk -F'\t' '$1 == "N" { print $2; exit }' "$T/sc")" \
    "$sc_bad does not end in 'seat-complete: ' while another shard in $SDIR does; that shard is unfinished (its last non-blank line must be 'seat-complete: <step> <seat> <shard>')"
fi
fi # end the shard-set staging (skipped by --check-shard)

RE_CITED='^[0-9]+(,[0-9]+)*$'
RE_AC='^[A-Za-z0-9][A-Za-z0-9._-]*$'
WORST=""; WORST_R=0; NFIND=0; FORCE=""
: > "$T/hand" && : > "$T/runs" && : > "$T/runords" && : > "$T/htable" || refuse "cannot stage the hand-over set"
: > "$T/body" || refuse "cannot stage the merged body"
: > "$T/vtable" || refuse "cannot stage the verdict table"

if [ -n "$CHECK" ]; then
  # --check-shard: the one target, keyed by its own name; the set-level joins are the merge's.
  key_of_name "$(basename "$CHECK")" || key_refuse "$?" "$CHECK"
  key="$KEY_OF"; sf="$CHECK"
  # The delivered shape is the target's own: a `cross.md` target is the lone cross shard at any K,
  # so it is the execution owner and the owner of every cross finding (as the merge reads it).
  if [ "$key" = cross ]; then cross_shape lone; fi
  [ -f "$sf" ] || refuse_to "$key" "$sf is not a regular file; write the shard, then check it"
  scn=""
  if [ "$CHECK_N_SET" = 1 ]; then scn="$CHECK_N"
  elif awk 'NF { l = $0 } END { exit !(l ~ /^seat-complete: /) }' "$sf"; then
    scn="$(awk 'NF { l = $0 } END { if (match(l, /findings=[0-9]+[ \t]*$/)) { v = substr(l, RSTART + 9); sub(/[ \t]+$/, "", v); print v } else print "-" }' "$sf")"
  fi
  check_shard
  [ "$DUP_N" -eq 0 ] || exit 2
  printf 'SHARD-OK: %s findings=%s\n' "$sf" "${nf:-0}"
  exit 0
fi

for key in $ORDINALS $CROSS_KEYS; do
  sf="$(awk -F'\t' -v k="$key" '$1 == k { print $2; exit }' "$T/shards")"
  scn="$(awk -F'\t' -v k="$key" '$1 == "Y" && $2 == k { print $3; exit }' "$T/sc")"
  check_shard
  if [ "$key" = "cross" ]; then printf '\n## Shard: cross\n\n' >> "$T/body" || refuse "cannot stage the merged body"
  elif is_cross "$key"; then
    printf '\n## Shard: %s (%s)\n\n' "$key" "$(awk -F'\t' -v g="${key#cross-}" '$1 == g { print $2; exit }' "$T/groups")" >> "$T/body" \
      || refuse "cannot stage the merged body"
  else printf '\n## Shard: part %s\n\n' "$key" >> "$T/body" || refuse "cannot stage the merged body"; fi
  # The seat-complete marker is dropped: inside the merged file it would read as the merge's own.
  awk '!/^seat-complete: /' "$sf" >> "$T/body" || refuse "cannot stage the body of $sf"
done
# THE DUP BARRIER: every owner-duplicate refusal was printed above; none reaches the set-level joins.
[ "$DUP_N" -eq 0 ] || exit 2

# ---- the hand-over join (both gates) -----------------------------------------------------
# Every part hand-over is matched by EXACTLY ONE cross replay, and every replay by a hand-over.
# Keys are `<ordinal> <AC-id>`, the ordinal normalised, compared under LC_ALL=C.
{
  d1="$(sort "$T/hand" | uniq -d | head -1)"
  [ -z "$d1" ] || refuse_to "${d1%% *}" "hand-over '$d1' (<ordinal> <AC-id>) is handed over more than once"
  d1="$(sort "$T/runs" | uniq -d | head -1)"
  [ -z "$d1" ] || refuse_to "$CROSS_FIRST" "hand-over '$d1' has more than one 'handover-run:' line in $CROSS_FIRST.md; each hand-over is run exactly once"
  sort -u "$T/hand" > "$T/hand.s" && sort -u "$T/runs" > "$T/runs.s" || refuse "cannot sort the hand-over sets"
  # The join's two halves live in two files, so a broken pair names BOTH: the part and CROSS_FIRST.
  d1="$(comm -23 "$T/hand.s" "$T/runs.s" | head -1)"
  [ -z "$d1" ] || refuse_to "${d1%% *} $CROSS_FIRST" "hand-over '$d1' (part shard $(printf '%s' "$d1" | cut -d' ' -f1)) has no 'handover-run:' line in $CROSS_FIRST.md; the cross shard runs every handed-over replay before the merge"
  d1="$(comm -13 "$T/hand.s" "$T/runs.s" | head -1)"
  [ -z "$d1" ] || refuse_to "${d1%% *} $CROSS_FIRST" "$CROSS_FIRST.md carries 'handover-run: $d1' but part shard $(printf '%s' "$d1" | cut -d' ' -f1) handed over no such AC"
  NHAND="$(grep -c . "$T/hand.s")" || NHAND=0
  # An unmet HARD GATE: the replay did not go RED, or never reached a GREEN baseline. It raises
  # the verdict to NEEDS_REWORK and never lowers one (a code-review BLOCKED stays BLOCKED).
  if [ -n "$FORCE" ] && [ "$WORST_R" -lt "$(rank NEEDS_REWORK)" ]; then WORST="NEEDS_REWORK"; WORST_R="$(rank NEEDS_REWORK)"; fi
}

# ---- FAIL ROWS (--gate qa, set-level; header): CROSS_FIRST's per-AC table against the merged verdict
# and every shard's findings.
if [ "$GATE" = qa ]; then
  cut -f2 "$T/shards" > "$T/shardfiles" || refuse "cannot stage the shard list"
  fail_gate "$(awk -F'\t' -v k="$CROSS_FIRST" '$1 == k { print $2; exit }' "$T/shards")" "$CROSS_FIRST" "$T/shardfiles"
  # CANONICAL RUN (header), on the execution owner's file, held only when qa.md as installed at the
  # frozen sha prescribes the label; unreadable is held.
  cr_inst_=""; cr_held_=1
  if git --no-replace-objects -C "$M_WT" rev-parse -q --verify "${M_SHA}^{commit}" > /dev/null 2>&1 < /dev/null; then
    for cr_p_ in .claude/team-roles/qa.md core/team-roles/qa.md; do
      git --no-replace-objects -C "$M_WT" cat-file -e "${M_SHA}:${cr_p_}" 2> /dev/null < /dev/null || continue
      cr_inst_="$cr_p_ at $M_SHA"
      git --no-replace-objects -C "$M_WT" show "${M_SHA}:${cr_p_}" 2> /dev/null < /dev/null | grep -qF -- "$CANON_SENTINEL" || cr_held_=0
      break
    done
  fi
  # Not tracked at the frozen sha (a consumer that does not commit .claude/team-roles/): QA read the
  # ON-DISK installed copy in that worktree, so that copy decides.
  if [ -z "$cr_inst_" ]; then
    for cr_p_ in .claude/team-roles/qa.md core/team-roles/qa.md; do
      [ -r "$M_WT/$cr_p_" ] || continue
      cr_inst_="$M_WT/$cr_p_ (on disk, untracked at $M_SHA)"
      grep -qF -- "$CANON_SENTINEL" "$M_WT/$cr_p_" || cr_held_=0
      break
    done
  fi
  # Neither readable: held (an unreadable role file never acquits), and every refusal names both paths tried.
  [ -n "$cr_inst_" ] || CG_NOTE=" (held: qa.md is neither tracked at ${M_SHA}:.claude/team-roles/qa.md nor on disk at $M_WT/.claude/team-roles/qa.md, either layout)"
  # LEGACY also needs the lead's recorded era to be legacy (header: THE PARTITION RECORD): a held record holds the rule
  # whatever the range did to qa.md at the frozen sha or on disk.
  [ "$PR_ERA" != held ] || cr_held_=1
  if [ "$cr_held_" = 0 ]; then
    printf 'LEGACY: canonical-run lines not checked: %s prescribes no %s label\n' "$cr_inst_" "$CANON_SENTINEL"
  else
    # The exemption is decided over the WHOLE story: the manifest's base is gate 1's base on every
    # pass (implementation.md Gate-2 dispatch), and the merge takes no --range to narrow it.
    cr_conv_=""; [ ! -r "$M_WT/docs/coding-conventions.md" ] || cr_conv_="$M_WT/docs/coding-conventions.md"
    # The merge's sprint is the dispatch path's: <shard-dir> is docs/reviews/s<N>/shards/<idx>-...-<sha12>[-p<M>].
    cr_n_=""; [ "$(basename "$(dirname "$SDIR")")" != shards ] || cr_n_="$(review_sprint "$(dirname "$(dirname "$SDIR")")")" || cr_n_=""
    # THE RUN RECORD (header): its era is the partition record's run-era, else qa.md at the manifest's base (none: legacy).
    RB_ERA="$(lead_record_get "$SDIR" "s$pr_n_-$IDX" "run-era.$SB")" || RB_ERA=""; RB_AT="the partition record s$pr_n_-$IDX (run-era.$SB)"
    if [ -z "$PR_ERA" ] || [ -z "$RB_ERA" ]; then
      RB_ERA="$(era_at "$M_WT" "$M_BASE" "$RUN_SENTINEL")"; RB_AT="qa.md at the base $M_BASE in $M_WT"
      [ "$RB_ERA" != none ] || { RB_ERA=legacy; RB_AT="$M_WT (no qa.md at the base $M_BASE or on disk)"; }
    fi
    RB_REPO="$SDIR"; RB_NAME="s$pr_n_-$IDX"; RB_KEY="run.$SB"; RB_SHA="$M_SHA"; RB_WT="$M_WT"; RB_ARG="$SDIR_IN"; RB_FZ=""
    # THE WAIVER's base (canon_gate): lead-written only when the lead's partition record named it (THE PARTITION RECORD).
    cr_lw_=seat; [ -z "$PR_ERA" ] || cr_lw_=lead
    canon_gate "$(awk -F'\t' -v k="$CROSS_FIRST" '$1 == k { print $2; exit }' "$T/shards")" "$CROSS_FIRST" "$M_WT" "$M_BASE" "$M_SHA" "$cr_conv_" "$IDX" "$cr_n_" "$cr_lw_"
  fi
  CG_NOTE=""
fi

{
  printf '# %s: %s (merged from %s shards)\n\n' "$TITLE" "$IDX" "$((K + XG))"
  printf '## Summary\n\n'
  if [ "$XG" -eq 1 ]; then XWORD="one cross shard"; else XWORD="$XG cross shards"; fi
  printf 'Merged by merge-review-shards.sh from %s part shards and %s, all reviewing\n' "$K" "$XWORD"
  printf '`%s..%s`. The verdict below is RECOMPUTED as the worst shard verdict; the\n' "$M_BASE" "$M_SHA"
  printf 'shard verdicts in the table are advisory inputs to it.\n\n'
  if [ -n "$FORCE" ]; then
    printf 'A handed-over replay is an unmet HARD GATE (%s), so the verdict is at least NEEDS_REWORK\n' "$FORCE"
    printf 'whatever the shard verdicts say.\n\n'
  fi
  printf '## Verdict\n%s\n\n' "$WORST"
  printf '## Shard verdicts\n\n| shard | shard-verdict |\n|---|---|\n'
  cat "$T/vtable"
  if [ -s "$T/htable" ]; then
    printf '\n## Hand-over replays\n\n| part | AC | handover-run |\n|---|---|---|\n'
    sort "$T/htable"
  fi
  printf '\n## Part map\n\n```text\n'
  cat "$T/map"
  printf '```\n'
  cat "$T/body"
} > "$T/out" || refuse "cannot stage the merged review"

# ---- conservation and the Check 1 read-back ---------------------------------------------
n_out="$(parse_shard "$T/out" | awk '$1 == "C" { print $2 }')"
[ "$n_out" = "$NFIND" ] || refuse "the merged review carries $n_out finding heading(s) where the shards carry $NFIND; a finding was lost or invented"
check1_read "$T/out"; n1="$C1N"
[ "$n1" = "1" ] || refuse_to "$(pat_owners)" "the merged review matches Check 1's verdict pattern $n1 time(s), want exactly 1 (a shard body carrying a verdict line such as '## Verdict' is the usual cause; shards write 'shard-verdict:')"
READ="$C1V"
[ "$READ" = "$WORST" ] || refuse "Check 1 would read '$READ' from the merged review, not the recomputed $WORST"

if [ -e "$OUT" ]; then
  if cmp -s "$T/out" "$OUT"; then
    printf 'UNCHANGED: %s verdict=%s\n' "$OUT" "$WORST"
    [ -z "$TDIR" ] || mrs_persist_start "$OUT"
    exit 0
  fi
  refuse "$OUT already exists and differs from this merge; a review file is never overwritten"
fi
cp "$T/out" "$OUT.merge-tmp.$$" && mv "$OUT.merge-tmp.$$" "$OUT" || { rm -f "$OUT.merge-tmp.$$"; refuse "writing $OUT failed"; }
printf 'MERGED: %s verdict=%s parts=%s findings=%s sha=%s\n' "$OUT" "$WORST" "$K" "$NFIND" "$M_SHA"
if [ -n "$TDIR" ]; then mrs_persist_start "$OUT"; else mrs_next_gate3 "$OUT"; fi
exit 0
}
# The program runs only when executed; sourced (a fixture asking a decision in process), it defines
# the functions above and mrs_main, and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
mrs_main "$@"
