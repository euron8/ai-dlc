#!/bin/bash
#
# join-remediator-shards.sh -- the deterministic JOIN for a sharded adversarial repair.
#
# A repair pass may be split across several remediators only on DISJOINT FILE SETS, edited in
# place. This script is what makes that disjointness a measured fact rather than a promise in a
# dispatch brief: it reads the planning-artifact write ledger that
# `ai-dlc-gate-remediation-guard.sh` appends on every dispatched agent's Edit/Write/MultiEdit
# (`<state>/planning-artifacts/.artifact-writes.jsonl`, rows `kind: "artifact-write"`), and it
# REFUSES when any file under the artifact was written by more than one distinct `agent_id`
# inside the repair window. Only then does it concatenate the shard repair records into the one
# record every existing reader globs for. A LEAD write to a subject file is a sanctioned lead
# re-render: the guard records it as a row with `agent_id` "", which no arm here counts as a writer.
#
# USAGE
#   join-remediator-shards.sh --sprint <N> --artifact <name> --pass <M> \
#       --artifact-path <path under the project root> --since <ISO> --until <ISO>
#
#   --artifact        the artifact NAME, as in `<artifact>-repair-p<M>.md` (e.g. `stories`)
#   --artifact-path   the SPRINT SLOT, relative to the project root, in the ledger's own spelling
#                     (`_bmad-output/planning-artifacts/s172`). A stories repair edits the stories
#                     AND their slot siblings -- `epics/epics.md` above all -- so the slot, not
#                     `s<N>/stories`, is the set of files a repair may write. One directory the
#                     ledger already spells, never a hand-listed set of paths: the file set stays
#                     DERIVED from the ledger. Files outside the slot (`docs/`, a top-level
#                     `planning-artifacts/prd.md`) are not a stories repair's to edit, and a part
#                     citing one is refused as a claimed edit with no write.
#   --since/--until   the repair window, `YYYY-MM-DDTHH:MM:SSZ`, inclusive both ends. Explicit
#                     and required: an mtime or a "last N minutes" default is a window the
#                     filesystem or the clock can move.
#   --rerun <part>.md@<ISO>   (repeatable) judge that part's cited files from <ISO> on; see
#                     "RE-RUN OF ONE PART" below.
#
#   join-remediator-shards.sh --agent-writes <agent_id> [--since <ISO>]
#       An EXCLUSIVE mode, like --sources and --escalations: it takes no other flag and joins
#       nothing. It prints, sorted and unique, each `path` that ONE agent wrote according to the
#       write ledger (rows `kind: "artifact-write"`, `agent_id` equal to <agent_id>, and `ts` at or
#       after --since when given), then one trailer line stating what the ledger cannot see: Bash
#       writes, and writes outside planning-artifacts/, specs/s<N>/, gate-adjudication part files
#       and the documents sections split manifests name. A handoff runs it for each
#       stopped agent, with the `TaskStop` task_id as <agent_id>, so the agent's partial edits are
#       read from the ledger and never inferred from `git status`. An agent with no rows, or a
#       missing ledger, prints the trailer alone and exits 0; a malformed id exits 2.
#
#   join-remediator-shards.sh --check-part <part.md>
#       An EXCLUSIVE mode, like --agent-writes: it takes no other flag and joins nothing. It runs
#       the join's own entry contract (contract_probe, contract_check and contract_refusals, parts
#       mode) over ONE part, so a remediator checks its part before `--mark` with the classifier the
#       join will apply. Each finding is the join's own REFUSED line. Exit 0
#       with one `CHECK-PART:` line when every arm holds, 2 with `REFUSED:` lines otherwise, 4 on a
#       HARNESS fault that is no verdict on the part (a self-probe that failed, a mktemp that failed,
#       arm H's sibling missing: hdie), which wait-for-deliverable.sh --mark reads as one WARN and marks.
#       PART FIELDS -- part_fields, the join's own per-part judgement and text: arm H's `disposition:`,
#         `edit:` and `derivation:` fields (repair_field), and the check fields `advisor:` and
#         `derivations:` (checks_field 0); a `lane-<n>.md` part of a `-serial-repair-p<M>/` dir owes none of
#         arm H's three only when pf_entryless finds a title and plain prose, no entry in any spelling (its comment
#         states the rules), and the join and this check acquit the same bytes. The join's CF_DEFER comes from --document/--subject, which
#         a part cannot pass, so it is derived from the part's dir: `sections/.manifest` (the join
#         refuses that dir without --document) or `.subject` (the join refuses --subject without it)
#         reads deferral-legal, and so does a `<x>-serial-repair-p<M>/` dir whose round one still holds its
#         kept section copies (lane_copies_kept); neither, inside the layout, reads files mode; outside the layout it
#         reads deferral-legal. Residual, fail-open: a dir carrying `.subject` that the lead joins in
#         files mode accepts `deferred to the join` here and is refused at the join. Two
#       more arms read the part's own tree, located from the PART PATH the way the join locates
#       it (`<state>/planning-artifacts/s<N>/shards/<dir>/<part>.md`):
#       PARTY SOURCES -- when <dir> names a party round by the join's own PARTY derivation (an
#         artifact ending `-party` or `-party-serial`, or the subject's `requirements-party-repair`),
#         src_check runs over the part against `<state>/party-mode/s<N>/*.md` and prints the join's
#         own NOSOURCE / BADFORM / FOREIGN / NOFILE / UNRESOLVED line. Then the join's seat checks
#         (seat_complete_check: an unfinished cited seat in the marker era, and seat_row_check's
#         spawn-row join) run over the same part in WARN FORM: each finding prints
#         `WARN: the join will refuse: <the join's text>` and never refuses the part, and each
#         `SEAT-ROWS: SKIP` line is printed `NOTE: SEAT-ROWS: SKIP`. They judge whole rounds and other
#         agents' seat files, and the part's only clearing edit is deleting its source: citation,
#         which silences the join too; the join and --sources still refuse (seat_refuse).
#       LEDGER CITATION -- each `edit:` token, by the join's own extractor (part_cites, escalated
#         entries dropped), that matches NO `artifact-write` row of
#         `<state>/planning-artifacts/.artifact-writes.jsonl` at all (any agent, any ts, the
#         coverage join's equal-or-`/`-suffix rule, in either direction) is refused with this
#         mode's own text, which says the join refuses the same token. A deliberate SUPERSET of the
#         join's UNWRITTEN: the join also filters by --artifact-path, --since and --until, which a
#         part cannot know, so this arm never refuses a token the join accepts.
#       A part outside that layout, an absent seat dir, an absent or unparseable ledger, or no jq
#       prints one `NOTE:` line on stdout per skipped arm; a NOTE is never a refusal. With
#       AI_DLC_CHECK_BYTES naming a readable file, the part's BYTES are read from it (a seal's
#       snapshot; give it the part's basename, which the REFUSED lines name) and the tree is
#       still located from <part.md>. No seal is read. JOIN-ONLY, because no single part decides
#       them: disjointness (distinct writers), the window, DOUBLE, SPAN, AMBIG, UNCITED, the
#       escalation closure (which the join reports and never refuses) and source coverage.
#
# READS   <state>/planning-artifacts/.artifact-writes.jsonl
#         <state>/planning-artifacts/s<N>/shards/<artifact>-repair-p<M>/*.md   (placement rule P1)
#         NOT `shards/<artifact>-p<M>/`: that directory holds the ADVERSARY shards for the review
#         of the same pass, and `merge-adversarial-shards.sh` refuses any entry in it that is not
#         `<digits>.md` or `cross.md`. The two programs never share a directory.
# WRITES  <state>/planning-artifacts/s<N>/<artifact>-repair-p<M>.md       (placement rule P5)
#
# EXIT  0 joined; 2 REFUSED (one `REFUSED:` line on stderr per reason, nothing written).
#
# WHAT IT REFUSES, AND THE ORDER IS NOT SIGNIFICANT -- every reason is reported:
#   - an ARTIFACT that ends in `-adversarial`, in files mode and document mode (the dir or
#     --artifact): the adversarial repair record carries no round word, so its owed name is
#     `<artifact minus -adversarial>-repair-p<M>` for the shard dir and the record, and arm H of
#     validate-adversarial-convergence.sh reads only that name. --subject names are fixed by the
#     script and are untouched;
#   - an empty shard directory (a glob that matched nothing is not a join of zero parts);
#   - no ledger, or no ledger row under the artifact in the window (disjointness unproven);
#     a row under `s<N>/shards/` is a shard's OWN record (a remediator writing its part, or an
#     adversary its shard), and a row under `s<N>/rounds/` is the round's own machinery (a
#     dispatcher brief, the `<round>.return` file, a part record written at a mis-named path);
#     neither is an artifact write, and files mode drops both from the file set first --
#     otherwise every such record reads as a written file no part cites. A remediator whose
#     artifact writes no part under shards/ cites is still a missing shard;
#   - any file under the artifact written by two or more distinct agent_ids in the window;
#   - a written file that no part's `edit:` lines cite (the missing shard -- the file set is
#     DERIVED from the ledger, never passed in);
#   - a file cited by two parts, or one part citing files written by two different agents;
#   - a part citing a file no agent wrote in the window -- including a write whose ledger row
#     was lost, because the hook's append is silent on failure and this is where that surfaces;
#   - a part that arm H would not read as structured on its own (see below);
#   - an existing `<artifact>-repair-p<M>.md` (a join never overwrites a record);
#   - a part record or section copy whose bytes differ from its newest content-seal row, i.e. one
#     amended through Bash after its last Write or Edit (THE CONTENT SEAL; `content-seal.sh` owns it).
#     `--sources` and `--escalations` refuse the same way, at mode entry, a RECORD whose bytes differ
#     from its newest seal row (this join's program row, or the serial remediator's later Edit).
#
# PARTS ARE KEYED ON THE FILES THEY CITE, NEVER ON AN AGENT ID THEY REPORT. The ledger's
# `agent_id` is the harness's attribution and no dispatched model is shown it, so the join
# compares harness ids only with harness ids, and joins a part to a writer through the files the
# part's `edit:` lines name. A cited token is a path-shaped run ending in a document extension
# (`:<line>` suffixes and prose fall away); an absolute one under the state dir's parent is cut to
# the ledger's spelling; then it resolves to the written file it equals or is a `/`-suffix of.
# Only the `edit:` line is read; a wrapped citation names a file that reads UNCITED -- a refusal.
#
# "STRUCTURED IFF EVERY PART IS". Arm H of `validate-adversarial-convergence.sh` reads a record as
# structured when each of `disposition:`, `edit:`, `derivation:` opens a line ANYWHERE in it, so a
# concatenation of one structured part and one narrative part reads structured. The join therefore
# tests EVERY part and refuses if any fails, and it tests with arm H's own `repair_field()`,
# extracted from the sibling and evaluated -- the same move `check-24-adversarial-convergence` and
# `validate-gate-adjudication.sh` make -- so the predicate cannot drift from the gate's.
#
# WHAT IT CANNOT SEE. A remediator that edited nothing AND delivered no part is invisible: the
# file set is derived from edits, and an agent with none contributes nothing to it. A part that
# cites no file at all is accepted (an all-escalated shard is legitimate). The ledger rows
# are PreToolUse attempts, not completed writes, so an attempted overlap refuses -- the
# conservative direction. Writes made through Bash reach no Edit matcher and no ledger row.
# The lead's rows (`agent_id` "") are selected by no writer, owner, overlap or citation arm, so a
# lead's write is neither a second writer nor a citation's evidence.
# The slot is wide on purpose, so ANY other dispatched agent writing in it inside the window is
# an uncited file and a refusal: the window must be the repair window alone.
#
# RE-RUN OF ONE PART -- `--rerun <part>.md@<ISO>`, repeatable; files, --document and --subject.
#   One owner per file in its window; earlier writes on re-run files are superseded, and the
#   re-run part accounts for the whole section diff against the split slice. When one part's
#   remediator is re-run after the others finished, no single window joins: a narrow one reads the
#   other parts UNWRITTEN, a wide one gives the re-run part's files two writers. So the outer
#   window stays every other part's, and the named part P gets its own start S_P:
#   - F_P is the set of written files P's `edit:` lines cite, resolved against the UNNARROWED rows.
#     Only rows on F_P with ts < S_P are dropped; their writers are P's SUPERSEDED writers. Every
#     arm above (distinct-writer, UNWRITTEN, AMBIG, UNCITED, DOUBLE, SPAN) then runs unchanged on the
#     narrowed rows, so P's files need exactly one writer in [S_P, until] and every other part still
#     needs its own writes in [since, until].
#   - Refused: a part not among the parts; a part named twice; S_P malformed or outside
#     [since, until]; a part citing no written file; a superseded writer with ANY row on a file
#     outside F_P in the outer window (it was not only P's writer); a superseded writer with any row
#     at or after S_P (the original is still writing); P's re-run writer being one of its
#     superseded writers (the re-run is a NEW dispatch, a new agent id). Refused with --sources and
#     --escalations, which read no ledger window (their one ledger read is spec_write_check's, floored at a commit).
#   - THE PART RECORDS `<repair dir>/<part>.md` sit outside every mode's file set, so they are read
#     separately, non-recursively, in the outer window. Refused: a superseded writer of P with a row
#     on ANY part record at or after S_P; a superseded writer with a row on ANOTHER part's record;
#     a row on P's own record at or after S_P by any agent but P's re-run writer, or no such row by
#     the re-run writer at all (the covering account is then the re-run's); the re-run writer with a
#     row on any file or part record outside F_P and P's own record in the outer window -- a
#     finished part's agent is not a new dispatch.
#   - THE RE-RUN WRITER. When F_P has a row at or after S_P, it is every writer of F_P at or after
#     S_P, and RECW (the agents that wrote P's own record at or after S_P) must be among them -- the
#     foreign-record refusal above. When F_P has none, the re-run is RECORD-ONLY (the cure was a
#     record change): nothing on F_P is superseded, its earlier writers' rows STAND and still need
#     exactly one writer, and the re-run writer is RECW, which must be exactly one agent that is not
#     one of F_P's writers before S_P; either refusal names the record. The record line reads
#     `rerun: <part> since <S_P>; record-only, by <id>; kept on <file>: <ids> (<n> rows, ..)`.
#     A nested writer folds into its dispatcher before any of this is read, so a re-run writer's
#     own subagent editing F_P is the re-run writer.
#     Residual, stated: the record-only decision is per PART, over all of F_P, so a re-run that edits
#     one of two cited files supersedes both, and the unedited one then reads UNWRITTEN.
#   - Subject mode classifies in-place writes (sectioned or part-less subject files) on the
#     unnarrowed rows, before any narrowing.
#   - The record keeps the outer `window` line and adds one `rerun: <part> since <S_P>; superseded
#     on <file>: <ids> (<n> rows, <first>..<last>)` line per re-run; JOINED counts the superseded.
#   - DOUBLE-WRITE: NO START IS ADMISSIBLE. Over P's rows on F_P (the whole cited file set, after the
#     nested fold), WRITERS(P) are the agents with a row there, first..last over those rows. NOADM(P)
#     holds iff P has two or more writers and none, W, has first(W) > last(o) for every other writer o
#     (strict, as ISO strings). A passing start must leave exactly ONE writer across F_P (the
#     distinct-writer and SPAN arms), so it must cut after every other writer's last row and at or
#     before W's first; NOADM says no such W exists. The record-only escape cannot pass either when
#     F_P has two or more writers: it supersedes nothing, so those writers' rows stand and the
#     distinct-writer and SPAN arms refuse. ALIAS GATE: NOADM is off when any writer has exactly ONE
#     row on F_P carrying session, tool_use_id and transcript_path with agent_transcript false -- a
#     conservative superset of the rows the alias rule below can fold, since an alias can collapse two
#     raw ids into one writer and let a start pass that the raw-id arithmetic says cannot. Where NOADM
#     holds and a SAME fires, the join prints `REFUSED: DOUBLE-WRITE <P>:` once per part in its place,
#     naming each writer's first..last (ordered by first row, then id) and the remedy: preserve P's
#     bytes, confirm every writer stopped, re-dispatch a NEW remediator, join with --rerun
#     P@<its dispatched-at>, and disclose that the joined part is not independent if the new seat read
#     the preserved bytes. OUT, LATE, the part-record lines and RWOUT still print beside it, and the
#     distinct-writer and SPAN refusals still follow. A part where some start is admissible keeps SAME
#     byte-identical. It is decided under --rerun ONLY, at the SAME site; the merge decides it in every
#     mode, at its two-dispatch test, and the join's generic distinct-writer refusal is unchanged. The
#     line differs from the merge's DOUBLE-WRITE line only where the join differs: a part for a shard, a
#     NEW remediator for a NEW adversary, join for merge, join-side spans, and no seal-agent clause (the
#     join reads no seal holder). NOADM is a subset of "no start": it never claims no start falsely,
#     and it does not catch every no-start case (a start refused only by a part-record or RWOUT arm
#     still reads SAME).
#   Residual, stated: bytes a superseded writer wrote before S_P stay in the file, covered only by
#   the re-run part's own account of the whole diff against the split slice. That account's AUTHOR
#   is enforced (the part-record refusals above); its CONTENT is not checked by any program.
#
# AN ALIAS IS ONE WRITER, AND ONLY ON TRANSCRIPT EVIDENCE. The hook records, beside `agent_id`,
#   the payload's `tool_use_id`, its `transcript_path` (the PARENT session's file, which every
#   subagent of the session carries) and `agent_transcript` (whether that agent's own
#   `<session dir>/subagents/agent-<id>.jsonl` existed at write time). A row r by agent A on file f
#   is read as B's write (B another writer of f in the window) only when ALL hold:
#     1. r carries a non-empty tool_use_id and r's session is every one of B's rows' session on f;
#     2. A has no transcript: r's agent_transcript is false AND `<session dir>/subagents/agent-A.jsonl`
#        is absent at join time;
#     3. B's transcript holds EXACTLY ONE assistant `tool_use` block -- parsed with jq, so a
#        tool_result quoting the id never counts -- whose id is r's, whose name is Edit, Write or
#        MultiEdit, and whose `input.file_path` normalises to f by the hook's own normalisation;
#     4. A has no other row in the file set.
#   A shared transcript_path is NEVER evidence of one writer: it is the parent's, on every subagent.
#   A row that fails any clause still refuses, and the refusal names its tool_use_id, whether A's
#   transcript exists and which transcript, if any, holds that id. A row carrying none of the new
#   keys is judged exactly as before they existed.
#
# A NESTED WRITER IS ITS DISPATCHER'S, ONE LEVEL UP AND ONLY ON TWO LEDGER ROWS. A remediator that
#   spawns a subagent of its own gets that subagent's writes under the subagent's agent id A. The
#   join folds A into its dispatcher P when A's own chain resolves:
#     1. `<state>/subagent-context.jsonl` (ai-dlc-subagent-probe.sh) holds a row with agent_id A,
#        and every such row carries one non-empty tool_use_id T;
#     2. `<state>/spawn-ledger.jsonl` (ai-dlc-dispatch-guard.sh) holds a row with tool_use_id T that
#        HAS the `parent_agent_id` key, and its value P is one non-empty id other than A.
#   `parent_agent_id: ""` is the lead's own dispatch and folds nothing; a row with no such key was
#   written by an older guard and folds nothing either. The fold is ONE level: P's own chain is never
#   consulted. It is applied where the detailed rows are built, to every row of A (the file rows and
#   the part-record rows a --rerun reads), so the re-run, alias and distinct-writer arms all see P.
#   Every fold is named in the JOINED output and in the record: `nested: <A> is <P>'s subagent
#   (spawn <T>); its <n> rows on <files> are counted as <P>`. A writer whose chain does not resolve
#   stays its own writer, and a file it shares is refused naming, per writer, the ledger that lacked
#   the row.
#   Residual, stated: two children of one dispatcher, run in parallel and editing one file, read as
#   ONE writer. The fold cannot tell them apart, because both resolve to P.
#   A ROUND MEMBER IS NOT A NESTED WRITER. A fold is undone when P's own spawn, the `toolUseId` of
#   `<session dir>/subagents/agent-P.meta.json` beside one of A's in-window write rows'
#   `transcript_path`, has no row in the spawn ledger. The dispatch guard writes no row for a
#   role-less dispatch from the lead, which is how a round-dispatcher is spawned (rule-28.md "A wide
#   round is run by a round-dispatcher"), so its members join as their own writers, one per part,
#   and a file two members both edit is refused. A P whose meta.json is absent keeps the fold.
#   No fold is owed elsewhere: merge-adversarial-shards.sh refuses a nested writer earlier, on role
#   (an adversary is a leaf and spawns nothing), and validate-gate-adjudication.sh counts no writers.
#
# SECTION-KEYED LANES (`--document ... --keep-sections`, BL-716). The join assembles with `partition-document.sh
#   --assemble --keep`, so `sections/<n>.md` stay on disk, and the lane report keys its nodes on those copies, not on
#   the one document: two sections no edit set and no MOVED-CITE joins are two lanes. The worklist's document lines are
#   re-spelled section-local (a HIT or a citing line by its post-edit section, a cited line by the section holding it
#   before the repair); a line in an out-of-scope gap stays as written and lands in the fan-in. A hit spanning lanes is
#   one FANIN item, as everywhere. `LANE-SECTIONS:` names the copies and `LANE-ARTIFACT-PATH:` prints their directory.
#   A MOVED-CITE line whose citing file is the document ends in ` "<the citing line's text>"`: its line number moves when
#   a lane edits a copy, its text is what the fan-in finds the place by. Without the flag the report is one lane over the
#   document.
# THE SECTION-LANE JOIN. A files-mode join of `<x>-serial` pass M whose --artifact-path is exactly round one's
#   `<state>/planning-artifacts/s<N>/shards/<x>-repair-p<M>/sections` proves one writer per COPY (rows under shards/ count
#   there and nowhere else in files mode), seals the copies beside the parts, and after every refusal has cleared runs
#   `partition-document.sh --reassemble` on round one's dir, which writes the document once and removes the copies. A
#   reassembly that refuses writes no record. THEN THE JOIN REPLAYS THE LANES: validate-artifact-derivations.sh, beside
#   this script, runs once over every part of the round, whatever its `derivations:` line says, because a fence over the
#   document was written before the document held any lane's edit. A stale fence or no verdict writes no record. The
#   parts are then corrected against the reassembled document and the same join is run again: the reassembly answers
#   UNCHANGED, and a part still stating the deferral is accepted, because this replay covers it. The record opens with the document's sha triple, first assembly ->
#   reassembly; no lane changed a copy, no triple. A run that died after the reassembly is run again as it was. While
#   round one's `sections/` still holds a numbered copy, a lane join given any other --artifact-path refuses and prints
#   the right one: it would write a record over lane edits the document never received.
# THE PER-ROUND COMMIT. A join of round M >= 2 refuses while round M-1's joined record is uncommitted
#   (`git status` on the record); `partition-document.sh --shard-dir` refuses the same for that record and the
#   artifact. FORWARD-ONLY: only a series whose opening pass carries the era token (era-token.sh's ai_dlc_era_open, the one
#   era resolve) is judged; any other series prints `ROUND-COMMIT: SKIP pre-era <name>` and
#   passes. A record or path the repository does not track or ignore reads clean there.
# THE SPEC RENDER is owed by whoever appended the decision, before its own mark: a subject-mode join prints
#   `SPEC-RENDER: DEFERRED` for a stale memlog (the SPEC part marked without rendering; re-dispatch it to render) and
#   writes its record; `--sources` and `--escalations` over the finished records refuse it. A Render line appended
#   since the memlog's last commit with no dispatch's `SPEC.md` Write row to account for it is the same tier, in the
#   subject join, a lane (`<x>-serial`) join whose window wrote the memlog, and the record modes (spec_write_check).
#
# NOT A MODE OF THE ADVERSARY MERGE. A separate program on purpose: the adversary-shard fix and
# this one close different backlog entries, and a shared mode would let either close both.
#
# DOCUMENT MODE -- ONE DOCUMENT REPAIRED BY SECTION.
#   join-remediator-shards.sh --document <path> <repair-dir> --since <ISO> --until <ISO>
#   (--sprint/--artifact/--pass may replace or accompany <repair-dir>; when both are given the
#   dir must be the one the flags name. Omitted flags are read off `s<N>/shards/<artifact>-repair-p<M>`.)
#
#   The lead has run `partition-document.sh --split <doc> <repair-dir>`, so the repair dir holds
#   `sections/<ordinal>.md` (the copies each remediator edits) and `sections/.manifest`. Each
#   remediator edits ONLY its `sections/<i>.md` and writes its part `<repair-dir>/<i>.md`, whose
#   `edit:` lines cite the section file. What changes, and nothing else does:
#   - THE FILE SET is the ledger rows under `<repair-dir>/sections/`. Files mode drops every row
#     under `s<N>/shards/` (a shard's own record); here those section rows ARE the artifact writes,
#     so the shards exclusion does not apply and `--artifact-path` is refused -- the sections dir
#     is the path. Distinct-writer, UNWRITTEN, AMBIG, UNCITED, DOUBLE and SPAN are the same code.
#   - PARTS stay `<repair-dir>/*.md`, non-recursive, so no section copy is ever read as a part.
#   - `--document` must be the manifest's `document` (both resolved to a physical absolute path;
#     a relative `--document` is taken under the project root). `<repair-dir>`, when given, must
#     be the dir the flags name -- it is accepted so a caller can spell what it split into.
#   - ASSEMBLY RUNS BEFORE THE RECORD IS WRITTEN. After every refusal above has cleared, the join
#     runs the sibling `partition-document.sh --assemble <repair-dir>`; if that refuses (the
#     document moved in place, a section is missing or foreign, a section lost its trailing
#     newline) the join exits 2 with its line and writes NOTHING. A re-run after a record-write
#     failure is safe: the assembler answers UNCHANGED for a document it already assembled.
#   - THE RECORD opens with `- artifact:` (the document, root-relative), `- artifact_sha_before:`
#     (the sha the split recorded in the manifest) and `- artifact_sha_after:` (the assembled
#     document, re-hashed), so arm J2 reads the join as one repair link. The serial cross-section
#     remediator appends its own triple after it, its before equal to this after.
#   Files mode also refuses a repair dir that carries `sections/.manifest`: its section writes are
#   under shards/ and would all be dropped, so a files-mode join would record a repair whose
#   document was never assembled.
#
# SUBJECT MODE -- THE REQUIREMENTS SUBJECT REPAIRED BY PART.
#   join-remediator-shards.sh --subject <N> --pass <M>|party|elicitation [--artifact gate-<type>]
#       [<repair-dir>] [--base <sha>] --since <ISO> --until <ISO>
#
#   The lead has run `partition-subject.sh --split <N> <repair-dir>`, which wrote
#   `<repair-dir>/.subject` (every part: its stem, its file, its section copy or `-` for a
#   WHOLE-FILE part) and `<repair-dir>/<stem>/sections/` for every stem mapped into sections.
#     --pass <M>           <repair-dir> s<N>/shards/requirements-repair-p<M>/  -> s<N>/requirements-repair-p<M>.md
#     --pass party         s<N>/shards/requirements-party-repair/       -> s<N>/requirements-party-repair.md
#     --pass elicitation   s<N>/shards/requirements-elicitation-repair/ -> s<N>/requirements-elicitation-repair.md
#     --artifact gate-<type> --pass <M>   (the requirements gate's FAILURE repair; <M> numeric)
#                          s<N>/shards/gate-<type>-repair-p<M>/ -> s<N>/gate-<type>-repair-p<M>.md,
#                          the non-subject path's own naming, so arm H never reads it as an
#                          adversarial pass's repair.
#   The party and elicitation records sit OUTSIDE `*-repair-p<M>.md`, so neither can stand in for
#   an adversarial pass's repair record in arm H.
#   What changes, and nothing else does:
#   - THE FILE SET is the four subject files, the spec kernel's sibling `.memlog.md` (the SPEC's
#     owner repairs through `bmad-spec`, which writes both), and the section copies `.subject`
#     names. Ledger rows anywhere else are not this join's. Slot confinement is not applied: the
#     subject spans `planning-artifacts/`, `planning-artifacts/s<N>/` and `specs/s<N>/`.
#   - A SECTIONED file written in place is REFUSED by name: its parts edit section copies, and
#     a write to the file itself is a write to out-of-scope text (the assembler would refuse it
#     too, as a moved document; this says which file and who). A subject file with NO part in
#     the split -- unchanged since the base -- written in the window is refused the same way.
#     Both read dispatched rows only: a lead write to a subject file is a SANCTIONED LEAD
#     RE-RENDER, recorded (`agent_id` "") and sealed, never a refusal and never a distinct writer;
#     the SPEC render-write arm (`spec_write_check`) reads the lead's SPEC.md Write from its
#     content-seal row (actor `session`), not from that guard row, and counts it as a render.
#   - The manifest the split recorded must be the sprint's subject manifest, and `--base`, when
#     given, must equal its base: the base is read, never re-chosen.
#   - ASSEMBLY (`partition-subject.sh --assemble`) runs after every refusal has cleared and
#     before the record is written; WHOLE-FILE parts are never reassembled. The record opens with
#     `- artifact:` (the manifest) and per-stem `- artifact_sha_before:` / `- artifact_sha_after:`
#     lists, every stem on both sides.
#   Distinct-writer, UNWRITTEN, AMBIG, UNCITED, DOUBLE and SPAN are the same code.
#
# PARTY REPAIRS -- EVERY ENTRY NAMES THE SEAT FINDING IT APPLIES (BL-462).
#   A party round's seats write findings and edit nothing; one repair writer applies them. So a
#   party repair is joined like any other repair, and in addition every entry carries
#   `source: <seat-file>#<finding-id>` naming the seat finding it applied. A party repair is:
#     --subject <N> --pass party                          (the requirements subject)
#     --artifact <name>-party --pass 1 [files | --document]  (seats x parts, seats x sections)
#   and its seat files are `<state>/party-mode/s<N>/*.md`, DERIVED, never passed in. The files and
#   document forms keep the `<name>-party-repair-p1` dir and record name graph already writes, so
#   the document-mode dir parse and the derivation-capture hook's `*/shards/*-repair-p*/` section
#   exemption hold unchanged; arm H reads such a record for an adversarial series only as FOREIGN.
#
#   join-remediator-shards.sh --escalations <record> [--sprint <N>]
#   the same entry contract and escalation closure over a record with no seat files (the entry
#   contract's arm 5); writes nothing, refuses no open escalation.
#
#   join-remediator-shards.sh --sources <record> --sprint <N>
#   checks one record that no join wrote -- the unsharded round's single repair writer, the
#   one-part subject, the serial remediator's appended entries -- and writes nothing.
#
#   join-remediator-shards.sh --seat-round <step> --sprint <N> [--state-dir <dir>]
#   the seat-record check of one sharded party round, alone; writes nothing. --state-dir reads the
#   round under that directory (relative = under the project root) instead of `_bmad-output`; with
#   any other mode it is refused.
#
#   FINDING IDS COLLIDE ACROSS SEATS (graph s317, read by src_ids below: 19 ids, `F-1` among them,
#   appear in more than one `architecture-*` seat file), so a source resolves on the PAIR (seat file, id), never the id alone. The refusals:
#   an entry carrying `disposition:` and no `source:` line; a `source:` line with no
#   `<file>.md#<id>` token; a token whose file is not a seat file of sprint <N> (a path that is not
#   a suffix of `<state>/party-mode/s<N>/<file>` names another sprint's seat); a token whose seat
#   file carries no finding of that id. A SELF-PROBE runs the resolver on a seeded pair before the
#   corpus is read: a resolving source must pass and an id another seat carries must refuse.
#
#   THE ID GRAMMAR IS GRAPH'S, MEASURED. A finding id is the first token of a `##`..`######`
#   heading, emphasis and a leading `Finding ` dropped, trailing `.`/`-` trimmed, holding a digit:
#   `## A1-1 (major) sections: 1`, `## Finding D4-1 (MAJOR) ...`, `## F-5.1 MAJOR`,
#   `## Finding 1 (minor), sections: 3`, `### F1 (MAJOR) ...`, `## X-1 — MINOR — ...`. Fenced
#   lines are skipped. Over graph's 55 seat files carrying `sections:` in s315-s317, this grammar
#   reads fewer ids than `sections:` lines on 2: one counts a `sections:` legend line, and
#   `carry-over-evaluation-architect-2.md` writes its findings as bullets with no id at all -- an
#   unattributable seat file, which is what the procedure now forbids.
#   FALSE-POSITIVE SET: ZERO, and how it got there. No real record carries `source:` yet, so the
#   set was measured on scratch copies of graph's twelve s317 party parts (architecture spine 1-8,
#   carry-over evaluation 1-4), each entry's OWN attribution rewritten as a `source:` line --
#   `### architect A1-1`, `### dev-5 F-1`, `### F-6.1 (dev)`, `### carry-over-evaluation-pm-1:F1`,
#   `### Architect-1 / TEA F-T7-01 / PM-1` (one entry, three findings: one line, three tokens) --
#   against a copy of graph's real `party-mode/s317/`. 279 entries; 278 carry 287 sources, 279 of
#   which resolve, and 217 of the 287 carry an id that ANOTHER seat file also carries, which an
#   id-only key cannot attribute. The narrowings, in order: a `Finding ` lead is dropped (`## Finding D4-1`); `.`
#   is an id character (`F-5.1`); a seat file with headings but no id is told apart from a wrong
#   id. What still refuses is graph's own attribution gap, not the grammar: 8 sources name
#   `carry-over-evaluation-architect-2.md`, whose findings are `- **MAJOR. ...**` bullets carrying
#   no id at all, and 1 entry (`### ADR-S317-9 alignment`) is an edit no seat finding asked for.
#   A heading such as `### 3.1.1 ladder` reads as an id `3.1.1`: that widens the accept set and
#   never refuses a correct source.

set -u
export LC_ALL=C

refuse_n=0
GAP_LINES=""; GAP_N=0
# THE ERA TOKEN (era-token.sh, sourced below): the per-round commit refusal and the coe opening-pass keyed-source rule judge only a
# series whose opening pass carries it, as ai_dlc_era_open (era-token.sh, the one era resolve) answers.
[ -f "$(dirname "${BASH_SOURCE[0]}")/era-token.sh" ] && . "$(dirname "${BASH_SOURCE[0]}")/era-token.sh"
AI_DLC_ERA_TOKEN="${AI_DLC_ERA_TOKEN:-}"
declare -F ai_dlc_era_open >/dev/null || ai_dlc_era_open() { AI_DLC_ERA_OPEN=""; return 1; }   # absent copy: no era judged
# Every variable record_tail prints has a global default: contract_refusals assigns them, and a run
# that never reaches it must print empty under `set -u`, never die naming an unbound variable.
CHAIN_LINES=""; ESC_SUP=""; ESC_LINES=""; ESC_CLOSED=""; ESC_N=0; ESC_X=0; SPEC_WLINE=""
refuse() { echo "REFUSED: $*" >&2; refuse_n=$((refuse_n + 1)); }
die() { echo "REFUSED: $*" >&2; exit 2; }
# hdie: a HARNESS fault -- a self-probe that failed, a mktemp that failed -- is no verdict on the input.
#   The join exits 2 on it as on any refusal; --check-part exits 4, the code wait-for-deliverable.sh --mark
#   reads as "no verdict" (one WARN line, the part is marked), so a seat is never held on the engine's fault.
hdie() { echo "REFUSED: $*" >&2; [ "${PARTMODE:-0}" != 1 ] || exit 4; exit 2; }
# lane_name <round-1 record basename> -> "<lane artifact>\t<pass>", the ONE derivation of a lane
# round's name (BL-716): `<x>-repair-p<M>.md` -> `<x>-serial` and `<M>`; `<x>-repair.md` (the
# subject's party and elicitation records) -> `<x>-serial` and `1`. The lane join run as
# `--artifact <lane artifact> --pass <pass>` writes `<lane artifact>-repair-p<pass>.md`, which is the
# sibling `--sources`/`--escalations` require after this record, and a `*-party-serial` name turns
# the `source:` rule on. Parts mode prints it as `LANE-ARTIFACT:` so the lead copies it: inferred
# from the subject's `requirements` it names another round's lane record. Exit 1 on a lane record
# or a name of neither shape.
lane_name() {
  case "$1" in
    *-serial-repair-p*.md) return 1 ;;
    *-repair-p*.md) _ln_p="${1##*-repair-p}"; printf '%s-serial\t%s\n' "${1%-repair-p*}" "${_ln_p%.md}" ;;
    *-repair.md) printf '%s-serial\t1\n' "${1%-repair.md}" ;;
    *) return 1 ;;
  esac
}
# party_name <record basename, shard dir name or artifact> -> 0 iff the join reads it as a PARTY round's:
# `.md`, then `-repair-p<M>` or `-repair` (the lane_name grammar) stripped, the artifact ends `-party` or
# `-party-serial` (the subject's `requirements-party-repair` strips to `requirements-party`). The ONE name
# rule: the parts-mode dir derivation and the --artifact derivation below call it, and
# wait-for-deliverable.sh --mark-repair loads it behind the SRC-TOKENS-MARK sentinel. Builtins only.
# Every name it admits contains `-party`: the seal opens this file only for such a basename, a necessary
# condition of this rule, never a second rule. Keep it so.
party_name() {
  local pn_="${1%.md}"
  case "$pn_" in
    *-repair-p[0-9]*) pn_="${pn_%-repair-p*}" ;;
    *-repair) pn_="${pn_%-repair}" ;;
  esac
  case "$pn_" in *-party|*-party-serial) return 0 ;; esac
  return 1
}

# lane_copies_kept <shard dir>: 0 iff <dir> is a lane round's (`<x>-serial-repair-p<M>`) and round one's dir beside it
# (`<x>-repair-p<M>`) still holds a split manifest and a numbered section copy, so its lanes edit copies. Builtins only.
# ai-dlc-derivation-capture.sh restates this test (lane_sections), because a hook cannot source this file: the two must agree.
lane_copies_kept() {
  local b_="${1##*/}" f_
  case "$b_" in *-serial-repair-p*) ;; *) return 1 ;; esac
  b_="${1%/*}/${b_%-serial-repair-p*}-repair-p${b_##*-serial-repair-p}/sections"
  [ -f "$b_/.manifest" ] || return 1
  for f_ in "$b_"/[0-9]*.md; do
    [ -f "$f_" ] || continue
    case "${f_##*/}" in *[!0-9]*.md) ;; *) return 0 ;; esac
  done
  return 1
}
SPRINT=""; ARTIFACT=""; PASS=""; APATH=""; SINCE=""; UNTIL=""; DOCUMENT=""; REPDIR=""; DOCMODE=0; KEEPSEC=0; LSEC=0; LSEC_DIR=""
SUBJMODE=0; SUBJ_BASE=""; SRCMODE=0; SRC_REC=""; SRC_MORE=""; RERUN=""; AGENTMODE=0; AGENT_ID=""; SEATROUND=""
PARTMODE=0; CHKPART=""; CP_PATH=""; CP_STATE=""; SR_STATE=""
FP_ROWS=""; FP_PRESENT=0; FP_N=0
# --- THE DISPOSITION KEY (BL-823). ONE predicate, read by every site that recognises the key: src_check,
# contract_check (whose `dfull` BADDISP reads), checks_field's no-edit-line and repaired counts, the
# --escalations entry count, part_cites and esc_cites. Each awk takes it as `-v DK="$DISP_KEY_ERE"` and
# tests `$0 ~ DK`; the grep takes it as its pattern. No site spells the key itself, so none can drift.
# The key is recognised LOWERCASE in any form, as before, OR in ANY CASE on a LIST ITEM. A capitalised
# column-0 line is a SUMMARY, never a key: measured over graph main 91a665334 (1638 committed repair,
# fold and shard records under planning-artifacts), 7565 lowercase key lines, every one a list item, and
# 7 capitalised lines, none a list item -- s292 product-brief-repair-p1:7 and research-repair-p1:6
# (`**Disposition:** 4 repaired / 0 escalated.`), s302 architecture-repair-p1:424 (prose), s304
# derivation-hygiene-repair-p4:11 and s315 gate-planning-repair-p2:7, :56 and :100. Folding case on
# every line would read those as keys: a summary inside an entry overwrites its disposition. No
# backslash may enter this value: `awk -v` strips one level of escaping.
# CF_NOEDIT_AWK, on the SAME line as DISP_KEY_ERE because wait-for-deliverable.sh --mark evals exactly the
# `^DISP_KEY_ERE=` line beside checks_field: the one text of val() (a field's value, `*_\`` stripped,
# lowercased, trimmed), kw() (it leads with a keyword) and noedit() (an `edit:` value naming no write:
# `n/a` or `none`, but never `n/a (insertion)` or `n/a (deletion)`). It is program text, prepended to
# checks_field's awk and part_cites' awk, so the no-edit judgement has one copy.
DISP_KEY_ERE='^([[:space:]-]*[*_`]*disposition|[[:space:]]*-[[:space:]]*[*_`]*[Dd][Ii][Ss][Pp][Oo][Ss][Ii][Tt][Ii][Oo][Nn])[*_`]*:'; CF_NOEDIT_AWK='function val(  v) { v = $0; sub(/^[^:]*:/, "", v); gsub(/[*_`\r]/, "", v); v = tolower(v); gsub(/^[ \t]+|[ \t]+$/, "", v); return v } function kw(v, re) { return v ~ ("^(" re ")[ \t]*($|[(;,]|--)") } function noedit(v) { return kw(v, "n/a|none") && v !~ /^n\/a[ \t]*\((insertion|deletion)\)/ }'

# THE BATCH FORM (BL-877). A self-probe asks one shared grammar function many questions, and each question used to
# be one awk start (about 33 starts per join invocation). Each of contract_check, checks_field, gap_section, src_check
# and spec_render_scan takes `-b` and then several questions: it runs its OWN awk program once, each question a GROUP
# of operands opened by `G_=<n>`, and prints each group's answer exactly as the one-question call prints it. The
# answers are separated by a line holding only BT_SEP (\034, the ASCII field separator, a byte no record or probe
# file carries). Each awk resets its state at a group boundary and runs its END logic for the group that closed, so
# no state crosses groups. A group the awk never opened (an empty file) leaves the boundary count short, and the
# batch then prints a final BATCHLOST line, so the probe's comparison fails closed. The join's own calls ask one
# question and print no separator. The probes call the same function the join calls, never a copy of its grammar.
BT_SEP=$'\034'
# bt_pop -- BT holds a batch's output; BT_O becomes its next answer, as `$( )` would have captured it alone.
bt_pop() {
  BT_O="${BT%%"$BT_SEP"*}"
  case "$BT" in *"$BT_SEP"*) BT="${BT#*"$BT_SEP"}"; BT="${BT#$'\n'}" ;; *) BT="" ;; esac
  while [ "${BT_O%$'\n'}" != "$BT_O" ]; do BT_O="${BT_O%$'\n'}"; done
}
# bt_cat <n> -- BT_O becomes the next <n> answers concatenated, as `$(f a; f b; ...)` would have captured them.
bt_cat() {
  local i_=0 c_=""
  while [ "$i_" -lt "$1" ]; do bt_pop; [ -z "$BT_O" ] || c_="${c_:+${c_}$'\n'}${BT_O}"; i_=$((i_ + 1)); done
  BT_O="$c_"
}

# --- PARTY SOURCES (BL-462). Every applied entry names `source: <seat-file>#<finding-id>`, and the
# pair resolves against the sprint's seat files -- never the id alone, which collides across seats.
# src_ids <seat file>... -> "<basename>\t<finding id>" per finding heading (grammar: the header).
src_ids() {
  awk '
    FNR == 1 { fence = 0; b = FILENAME; sub(/.*\//, "", b); print b "\t" }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    /^##+[ \t]/ {
      s = $0; sub(/^#+[ \t]+/, "", s); gsub(/[*`_]/, "", s); gsub(/[][]/, "", s); sub(/^[ \t]+/, "", s)
      sub(/^[Ff]inding[ \t]+/, "", s)
      if (match(s, /^[A-Za-z0-9][A-Za-z0-9.-]*/)) {
        t = substr(s, 1, RLENGTH); sub(/[.-]+$/, "", t)
        if (t ~ /[0-9]/) print b "\t" t
      }
    }' "$@"
}
# src_check <seat dir> <record>... -> one "<KIND>\t<record>\t<detail>" line per defect, then
# "N\t<entries>\t<sources>". An ENTRY is the text under one heading; it needs a source only if
# it carries a `disposition:` line (the label arm H reads), so a preamble or a "for the lead"
# section is not an entry. No `{n,m}` interval in these regexes: the macOS awk is not assumed to
# carry them.
# src_check -b <seat dir> <record>... -> the same lines per record, each record its own question, ONE token awk
# and ONE resolver over the seat dir (BT_SEP).
src_check() {
  local sd="$1" sdp ids toks g_=0 n_; shift
  if [ "$sd" = -b ]; then sd="$1"; shift; n_=$#
    while [ "$n_" -gt 0 ]; do g_=$((g_ + 1)); set -- "$@" "G_=$g_" "$1"; shift; n_=$((n_ - 1)); done
  fi
  sdp="$(cd "$sd" 2>/dev/null && pwd -P)" || sdp="$sd"
  toks="$(src_tokens "$g_" "$@")"
  # One awk over every seat file of the sprint; a glob that matched nothing leaves no file, and
  # every source then reads NOFILE -- a refusal, never a pass.
  set -- "$sd"/*.md
  ids=""
  [ -f "$1" ] && ids="$(src_ids "$@")"
  { printf '%s\n' "$ids" | sed '/^$/d; s/^/I\t/'; printf '%s\n' "$toks"; } | awk -F'\t' -v sd="$sd" -v sdp="$sdp" '
    $1 == "I" && $3 == "" { f[$2] = 1; next }
    $1 == "I" { has[$2 SUBSEP $3] = 1; nid[$2]++; who[$3] = (($3 in who) ? who[$3] " " : "") $2; next }
    $1 == "T" {
      t = $3; i = index(t, "#"); p = substr(t, 1, i - 1); id = substr(t, i + 1)
      b = p; sub(/.*\//, "", b); full = sd "/" b; fullp = sdp "/" b
      ok = (p == b || p == full || p == fullp \
            || (length(full) > length(p) && substr(full, length(full) - length(p)) == "/" p) \
            || (length(fullp) > length(p) && substr(fullp, length(fullp) - length(p)) == "/" p))
      if (!ok) { print "FOREIGN\t" $2 "\t" t; next }
      if (!(b in f)) { print "NOFILE\t" $2 "\t" t "\t" b; next }
      if (!((b SUBSEP id) in has)) { print "UNRESOLVED\t" $2 "\t" t "\t" b "\t" id "\t" ((id in who) ? who[id] : "no seat file") "\t" (nid[b] + 0); next }
      next }
    { print }'
}
# THE TOKEN SCAN, exposed (BL-974): src_check calls src_tokens, and wait-for-deliverable.sh --mark-repair
# extracts src_tokens, src_badform and src_nosource below this sentinel (with party_name and DISP_KEY_ERE) and
# relays the join's own BADFORM and NOSOURCE text at the seal. Column 0, one line: the seal reads support from it.
# SRC-TOKENS-MARK v1
# src_tokens <groups> <record>... -> per record "T\t<rec>\t<token>" per seat token, "BADFORM\t<rec>\t<line>" per
# `source:` line naming none, "NOSOURCE\t<rec>\t<heading>" per dispositioned entry with no `source:` line, then
# "N\t<entries>\t<sources>"; fences skipped. <groups> is 0 for one question, else the batch group count (G_=).
src_tokens() {
  awk -v DK="$DISP_KEY_ERE" -v NG_="$1" '
    function flush() { if (disp && !nsrc && !ruled) print "NOSOURCE\t" cf "\t" cur; if (disp) ne++; disp = 0; nsrc = 0; ruled = 0 }
    # THE BATCH BOUNDARY: the last group tail, then its counts reset.
    FNR == 1 && G_ != pg { if (ng_++) { flush(); print "N\t" ne + 0 "\t" ns + 0; print "\034"; ne = 0; ns = 0 }; pg = G_ }
    FNR == 1 { flush(); cur = "(before any heading)"; cf = FILENAME; sub(/.*\//, "", cf); fence = 0 }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    /^#+[ \t]/ { flush(); cur = $0; sub(/^#+[ \t]+/, "", cur); next }
    $0 ~ DK { disp = 1; v = tolower($0); sub(/^[^:]*:/, "", v); gsub(/[*_`]/, "", v); sub(/^[ \t]+/, "", v)
      sub(/[^a-z-].*$/, "", v); ruled = (v == "operator-ruling"); next }
    /^[[:space:]-]*[*_`]*source[*_`]*:/ {
      nsrc++; v = $0; sub(/^[^:]*:/, "", v); n = 0
      while (match(v, /[A-Za-z0-9_.\/-]+[.]md#[A-Za-z0-9][A-Za-z0-9.-]*/)) {
        t = substr(v, RSTART, RLENGTH); v = substr(v, RSTART + RLENGTH); sub(/[.-]+$/, "", t); n++; ns++
        gsub(/\/\/+/, "/", t); print "T\t" cf "\t" t
      }
      if (!n) { l = $0; sub(/^[ \t]+/, "", l); print "BADFORM\t" cf "\t" l }
      next }
    END { flush(); if (NG_ > 0 && ng_ != NG_) print "BATCHLOST"; print "N\t" ne + 0 "\t" ns + 0 }' "${@:2}"
}
# src_badform <record> <line> -> SRC_BADFORM, the join's BADFORM refusal text (a variable, so no fork per line).
src_badform() {
  SRC_BADFORM="${1}: '${2}' names no <seat-file>.md#<finding-id>"
}
# src_nosource <record> <heading> -> SRC_NOSOURCE, the join's NOSOURCE refusal text (a variable, as src_badform's).
src_nosource() {
  SRC_NOSOURCE="${1}: the entry '${2}' carries a disposition and no 'source:' line; a party repair names the seat finding it applies as 'source: <seat-file>#<finding-id>'"
}
# src_refusals <src_check output> -> calls refuse per defect; SRC_E / SRC_S carry the counts.
src_refusals() {
  local k r d b i w c
  SRC_E=0; SRC_S=0
  while IFS='	' read -r k r d b i w c; do
    case "$k" in
      N) SRC_E="$r"; SRC_S="$d" ;;
      NOSOURCE)   src_nosource "$r" "$d"; refuse "$SRC_NOSOURCE" ;;
      BADFORM)    src_badform "$r" "$d"; refuse "$SRC_BADFORM" ;;
      FOREIGN)    refuse "${r}: source ${d} names a file outside ${SEAT_DIR}; a party repair applies its own sprint's seat findings" ;;
      NOFILE)     refuse "${r}: source ${d} names no seat file (${SEAT_DIR}/${b} does not exist)" ;;
      UNRESOLVED) if [ "${c:-0}" = 0 ]; then
                    refuse "${r}: source ${d} is UNRESOLVED -- ${b} carries no finding id at all (no '## <id> ...' heading); the seat wrote findings nothing can attribute"
                  else
                    refuse "${r}: source ${d} is UNRESOLVED -- ${b} carries no finding ${i}; a source is keyed on the seat file AND the id, because ids collide across seats (${i} is in: ${w})"
                  fi ;;
    esac
  done <<SRCEOF
$1
SRCEOF
}
# THE SEAT-COMPLETE BELT. Every seat writes its findings file early and closes it with ONE final
# `seat-complete: <step> <seat> <shard> findings=<n>` line (`_gate-procedures.md` "Validation cycle"
# item 1); the join beat's `--complete` is the braces. Scoped to the seat files the records' `source:`
# tokens CITE. THE ERA IS DECIDED PER STEP, over the whole seat directory: a step is in the marker
# era when ANY of its seat files there (`<step>-*.md`) ends in a marker naming that step, and then
# every CITED seat file of that step must end in one, or a repair is applying a seat that had not
# finished. Deciding it over the cited set alone acquitted a lone cited unmarked seat whose siblings
# had all finished; deciding it over the whole dir convicted an earlier step's seat written before
# the instruction. A cited file of a step with no marker anywhere is accepted unchecked -- exactly
# as the merges treat an unmarked directory. The marker predicate is the beat's: last non-blank
# line, no carriage return, outside an unclosed fence (opened by 3+ backticks whose info string
# carries no backtick, or by 3+ tildes; closed only by the opener's character, at least as long).
# seat_marked <file> -> 0 iff it ends in the marker; prints the marker's <step> token.
SEAT_FENCE_AWK='
    function fence_line(   r) {
      if (!match($0, /^[ \t]*(```+|~~~+)/)) return 0
      r = substr($0, RSTART, RLENGTH); sub(/^[ \t]*/, "", r)
      if (fc == "") { if (substr(r, 1, 1) == "`" && substr($0, RSTART + RLENGTH) ~ /`/) return 0; fc = substr(r, 1, 1); fl = length(r) }
      else if (substr(r, 1, 1) == fc && length(r) >= fl && substr($0, RSTART + RLENGTH) ~ /^[ \t\r]*$/) { fc = ""; fl = 0 }
      return 1
    }'
seat_marked() {
  awk "$SEAT_FENCE_AWK"'
    { fence_line() }
    NF { l = $0 }
    END { if (fc == "" && l !~ /\r/ && index(l, "seat-complete: ") == 1) { split(l, w, " "); print w[2]; exit 0 }; exit 1 }' "$1" 2>/dev/null
}
# seat_refuse <text>: every refusal seat_complete_check and seat_row_check make. The join and --sources refuse
# (SEAT_IN_PART unset or 0). --check-part (SEAT_IN_PART=1) prints `WARN: the join will refuse: <the same text>`
# instead and counts nothing, ON PURPOSE -- do not upgrade it to a refusal. Both checks judge whole rounds and other
# agents' seat files, never the part's own bytes, and the part's only clearing edit is to delete its source:
# citation (`cited` is built from source: lines alone, and seat_row_check returns early with nothing cited), which
# would also silence the join: a seal-time refusal would teach a writer to silence the join. The join and --sources
# still refuse the same text.
seat_refuse() { if [ "${SEAT_IN_PART:-0}" = 1 ]; then echo "WARN: the join will refuse: $*"; else refuse "$*"; fi; }
# seat_complete_check <seat dir> <record>... -> refuse once per cited seat file that is unfinished.
seat_complete_check() {
  local sd="$1" cited b steps="" f st m
  shift
  cited="$(awk "$SEAT_FENCE_AWK"'
    FNR == 1 { fc = ""; fl = 0 }
    fence_line() { next }
    fc != "" { next }
    /^[[:space:]-]*[*_`]*source[*_`]*:/ {
      v = $0; sub(/^[^:]*:/, "", v)
      while (match(v, /[A-Za-z0-9_.\/-]+[.]md#/)) {
        t = substr(v, RSTART, RLENGTH - 1); v = substr(v, RSTART + RLENGTH); sub(/.*\//, "", t); print t
      }
    }' "$@" | LC_ALL=C sort -u)"
  # Before the marker era is read, which returns early when no seat is marked: a hand-written round
  # carries no marker at all, and its rows are joined regardless.
  seat_row_check "$sd" "$cited"
  # The steps in the marker era: every marker's own <step> token, over the WHOLE directory.
  for f in "$sd"/*.md; do
    [ -f "$f" ] || continue
    st="$(seat_marked "$f")" && [ -n "$st" ] && steps="$steps $st"
  done
  [ -n "$steps" ] || return 0
  while IFS= read -r b; do
    [ -n "$b" ] && [ -f "$sd/$b" ] || continue
    seat_marked "$sd/$b" >/dev/null && continue
    for st in $steps; do
      case "$b" in "$st"-*)
        m="$(cd "$sd" && for f in "$st"-*.md; do seat_marked "$f" >/dev/null && printf '%s ' "$f"; done)"
        seat_refuse "seat file ${b} does not end in its 'seat-complete:' line while its step '${st}' is in the marker era (${m% }); that seat had not finished, and a repair applying it applies unfinished findings"
        break ;;
      esac
    done
  done <<SCEOF
$cited
SCEOF
}
# --- EVERY SHARDED SEAT HAS ITS SPAWN ROW. A sharded party round runs as per-seat role-bound Agent
# spawns, and its per-seat RECORD is the dispatch guard's spawn-ledger row for that spawn (written by
# the hook at PreToolUse, never by the seat), plus the seat's own `--mark` line. A seat writes no
# provenance block and Check 17 runs no arm on a seat file, so without this join a seat spawned
# outside the guard, or a seat file written by hand, carries no record at all and nothing refuses it.
# This is the reader that runs after every sharded party round: the round's repair is joined (parts
# mode) or checked (--sources), and a party part is checked at its seal (--check-part); all three call
# seat_complete_check, which calls this. --check-part WARNs where the other two refuse (seat_refuse).
# THE JOIN KEY: a seat file `<step>-<seat>-<ordinal>.md` or `<step>-<seat>-cross[-<n>].md` (the
# name is the population, never its marker: a hand-written seat may carry none) needs EITHER a row
# whose `mark_file` (the dispatch guard copies it from the brief's `--mark` line; one pair of
# surrounding `"` or `'` stripped) ends in `party-mode/s<N>/<that basename>`, role-bound, whose `role`
# is the seat segment of that basename, and stamped at or after the install (matched by NAME, never
# by step, ordinal or K), OR, when no such row names it, a field-less row of
# `<state>/spawn-ledger.jsonl` with `sprint` N, `role` <seat>, `role_contract_cited: true`, and a
# `shard` whose first token is `<ordinal>/<K>` or `cross/<K>`, K the round's ordinal count (the
# largest ordinal among that step's seat files). Rows are consumed one per file, so two seat files
# of one (seat, ordinal, K) need two rows. The step is the name minus `-<seat>-<ordinal>` (the seat
# is the last hyphen segment before the ordinal); judged are the whole rounds of the steps the
# record cites, not only the cited files.
# NOT JUDGED: an unsharded seat file `<step>-<seat>.md` -- the Skill path's shape (i), one agent per
# seat that `/bmad-party-mode` spawns, which writes no row the guard can bind to a shard and carries
# the provenance block Check 17 reads instead. It has no ordinal suffix, so it never enters the scan.
# THE LEGACY BOUNDARY IS THE INSTALLED RULEBOOK. A consumer runs this engine from step 3 of the pull
# that delivers it, and the rulebook that moves sharded rounds off the Skill only at the reconcile
# merge; between them a sharded round run through `/bmad-party-mode` as the old prose says has no
# rows, correctly. So the join judges only when the installed
# `.claude/skills/ai-dlc/steps/_gate-procedures.md` carries SEAT_ROW_TOKEN, and otherwise prints one
# `SEAT-ROWS: SKIP` line naming why. The hole it leaves, stated: a consumer that has not merged the
# rulebook is not judged at all. Block presence is not the boundary: s318 shows 40 blocks stamped
# onto seat files after the fact, so a block is forgeable where the installed rulebook is not
# written by the round.
# FALSE-POSITIVE SET, MEASURED on copies of the reference consumer's party-mode/s318, s320, s321 and
# its spawn ledger: s321's two rounds (requirements K=13, architecture K=6, 56 seat files, 0 blocks)
# read 56 of 56 covered, 0 refused. Unbounded, s318 and s320 read 7 rounds uncovered in whole or part
# (Skill-path sharded seats with blocks, a sharded round whose rows carry per-group `cross/K gN/6`
# shards, a remediator-stamped round); every one predates the rulebook, so the boundary SKIPs them.
# THE NARROWINGS: K enters the key (stories and sprint-review were both K=13 in one sprint, and
# without K a row of one round covered a seat of the other); a file is matched on its NAME, not its
# marker. RESIDUALS, stated: a round whose findings dispatch no repair is never joined, so nothing
# runs this; a FIELD-LESS row (an older guard's, or one whose `mark_file` has no `party-mode/s<N>/`
# tail after quote stripping, which names no seat file and is read as a field-less row) of another
# round of the same sprint with the same (seat, ordinal, K) can cover a hand-written seat, and
# another round's tail-less post-install rows, read as field-less, can date a legacy round as judged
# and vote its K (the dispatch guard now extracts the tail from the brief, so a blank in the
# consumer's root no longer cuts it: this is reachable only from a brief whose --mark path carries no
# party-mode tail at all); a
# field-row is matched on its seat basename alone, so a post-install field-row of an earlier run of
# the same step and role covers the re-run's same-named seat at any K, and a round whose seats are
# all field seats has no K to disagree on; a field-row is its seat's only record, so an uncited one,
# or one of another role, refuses the seat even beside a field-less row that would cover it.
SEAT_ROW_TOKEN="record of a sharded party round's seat is the dispatch guard's spawn-ledger row"
# seat_row_scan: stdin `R<TAB>role<TAB>ord<TAB>K<TAB>ts` (a field-less row, or one whose `mark_file` has no
# `party-mode/s<N>/` tail), `M<TAB>seat basename<TAB>role<TAB>covers 1|0<TAB>ts` (a row carrying `mark_file`,
# quotes stripped and reduced to its `party-mode/s<SPRINT>/` tail; covers is `role_contract_cited`),
# `C<TAB>cited basename`, `F<TAB>seat basename` -> per
# cited step with seat files, in seat-file order: one `ROUND<TAB>step<TAB>latest ts or -1`, and when the install is
# known and that date is before it a fourth field, the round's parsed seat basenames each led by `/` (the dating
# list: the scan's own sharded-seat parse, so an unsharded `<step>-<seat>.md` never enters it), then either one
# `DIS<TAB>step<TAB>the K values, sorted` or one `MISS<TAB>file<TAB>seat<TAB>ord<TAB>K<TAB>step` per seat file with
# no row left. ONE KEY, ONE NORMALISATION, for the join and for the date: (role, ordinal) with the ordinal read
# numerically on both sides (a file's `07` and a row's `7/13` are ordinal 7; every `cross` and `cross-N` is
# `cross`). K IS THE ROWS', NEVER THE FILES': the step's K is a shard count that every seat file with a matched
# row has a row at. Rows name no step, so a seat of one round also matches rows of another round of the sprint at
# another K, which is why it is the COMMON K and not every K the rows name (measured on the reference consumer:
# the union disagrees on both s321 rounds, the common set is {13} and {6}). No common K is a DISAGREEMENT and the
# round is refused naming every K its seats' rows carry. Several common (s318 architecture {6,13}) cannot change
# which seats join, since each row-bearing seat has a row at each, only the duplicate count: the smallest keys it.
# A step none of whose seats has a row has no K (printed `K`) and every seat is a MISS. The round's date is the
# LATEST ts of every row its seats matched, at any K. $1 is the install epoch (empty: unknown). A row stamped before
# it still dates the round, and it neither names a K nor covers a seat: in a round judged at all (one with a
# post-install row) a pre-install row is another round's, and letting it cover or vote K re-opens the mid-sprint hole.
# A seat file some M row names is a FIELD SEAT: it never enters K inference, is dated by the latest of its M rows,
# and is covered only when one of them covers, carries the role the seat file's name parses to, and is stamped at
# or after $1; otherwise it is a MISS at the step's K, even beside an R row that would cover it. An M row of another
# role still names and dates the seat. R rows judge only seats no M row names.
seat_row_scan() {
  awk -F'\t' -v INST="${1:-}" -v SP="${2:-}" '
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
    function srt(a,   v, m, i, j, x, o) {
      m = 0; for (v in a) x[++m] = v + 0
      for (i = 2; i <= m; i++) { v = x[i]; for (j = i - 1; j >= 1 && x[j] > v; j--) x[j + 1] = x[j]; x[j + 1] = v }
      o = ""; for (i = 1; i <= m; i++) o = o (i > 1 ? " " : "") x[i]
      return o
    }
    function later(a, b) { return a + 0 > b + 0 }
    $1 == "L" { if (seat_tail($2)) { if ((ST_N "") != (SP "")) next; $0 = "M\t" ST_B "\t" $3 "\t" $4 "\t" $5 }
      else { if (!($6 == "1" && $4 == "1" && $7 ~ /^([0-9]+|cross)\/[0-9]+$/)) next
        split($7, tp, "/"); $0 = "R\t" $3 "\t" (tp[1] == "cross" ? "cross" : tp[1] + 0) "\t" (tp[2] + 0) "\t" $5 } }
    $1 == "R" { k = $2 SUBSEP $3
      if ($5 != "-1" && (!(k in ma) || later($5, ma[k]))) ma[k] = $5 + 0
      if (INST == "" || $5 == "-1" || $5 + 0 >= INST + 0) { n[k SUBSEP $4]++; KS[k] = KS[k] " " $4 }
      next }
    $1 == "M" { MF[$2] = 1
      if ($5 != "-1" && (!($2 in MT) || later($5, MT[$2]))) MT[$2] = $5 + 0
      if ($4 == "1" && (INST == "" || $5 == "-1" || $5 + 0 >= INST + 0) && seat_parse($2) && PS == $3) MC[$2] = 1
      next }
    $1 == "C" { if (seat_parse($2)) cs[PT] = 1; next }
    $1 == "F" { if (!seat_parse($2)) next
      nf++; FB[nf] = $2; FT[nf] = PT; FSE[nf] = PS; FO[nf] = PO
      next }
    END {
      for (t in cs) {
        delete U; delete I; nu = 0; hb = 0; RT[t] = -1
        for (i = 1; i <= nf; i++) if (FT[i] == t) {
          if (FB[i] in MF) continue
          m = split(KS[FSE[i] SUBSEP FO[i]], ka, " "); if (!m) continue
          delete H
          for (j = 1; j <= m; j++) { H[ka[j]] = 1; if (!(ka[j] in U)) { U[ka[j]] = 1; nu++ } }
          if (!hb) { for (c in H) I[c] = 1; hb = 1 } else { for (c in I) if (!(c in H)) delete I[c] }
        }
        ni = 0; for (c in I) if (!ni++ || c + 0 < ik + 0) ik = c
        if (ni) SK[t] = ik + 0; else if (nu) DS[t] = srt(U); else SK[t] = "K"
        for (i = 1; i <= nf; i++) if (FT[i] == t) {
          k = FSE[i] SUBSEP FO[i]; SL[t] = SL[t] "/" FB[i]
          if (FB[i] in MF) v = (FB[i] in MT) ? MT[FB[i]] : -1; else
          v = (k in ma) ? ma[k] : -1
          if (v != -1 && (RT[t] == -1 || later(v, RT[t]))) RT[t] = v
        }
      }
      for (i = 1; i <= nf; i++) {
        t = FT[i]; if (!(t in cs)) continue
        if (!(t in PR)) { PR[t] = 1; print "ROUND\t" t "\t" RT[t] (INST != "" && RT[t] + 0 < INST + 0 ? "\t" SL[t] : ""); if (t in DS) print "DIS\t" t "\t" DS[t] }
        if (FB[i] in MF) { if (!(FB[i] in MC)) print "MISS\t" FB[i] "\t" FSE[i] "\t" FO[i] "\t" SK[t] "\t" t; continue }
        if (t in DS) continue
        k = FSE[i] SUBSEP FO[i] SUBSEP SK[t]
        if (n[k] > 0) { n[k]--; continue }
        print "MISS\t" FB[i] "\t" FSE[i] "\t" FO[i] "\t" SK[t] "\t" t
      }
    }'
}
# The self-probe, both directions, before the corpus is read: one round, K 2 from its rows (a padded `01`
# file joins its `1/2` row and a `cross-1` file its `cross/2` row), its seat 2 with no row, a row of another
# K that must not cover, and an unsharded Skill-path file that never enters. The K disagreement is held by
# the fixture's SR7 and its mutant, and the latest-row date and the install coverage bound by SR8 and theirs, not
# here (every probe row shares one ts), so each mutant fails its own cell rather than this probe.
seat_row_probe() {
  local o
  o="$(printf 'R\ttea\t1\t2\t150\nR\ttea\tcross\t2\t150\nL\tparty-mode/s7/x/p-tea-01.md\ttea\t1\t150\t1\t1/3\nL\tparty-mode/s8/p-tea-02.md\ttea\t1\t150\t1\t2/2\nC\tp-tea-01.md\nF\tp-tea-01.md\nF\tp-tea-02.md\nF\tp-tea-cross-1.md\nF\tp-tea.md\n' | seat_row_scan "" 7 | tr '\t\n' ' |')"
  [ "$o" = "ROUND p 150|MISS p-tea-02.md tea 2 2 p|" ] || hdie "the seat spawn-row join's self-probe failed: a seeded round read '${o}'; no verdict"
}
# seat_row_check <seat dir> <cited basenames, one per line> -> refuse once per sharded seat file of a
# cited step with no role-bound spawn-ledger row; SKIP (one line) under a rulebook before the shape.
seat_row_check() {
  local sd="$1" sl="${1%/party-mode/*}/spawn-ledger.jsonl" gp="${JR_ROOT}/.claude/skills/ai-dlc/steps/_gate-procedures.md" f out l s o k t inst isha why rts sl4 st dirty files nseat era skipped="" judged="" np=""
  [ -n "$2" ] || return 0
  # --check-part prefixes every SKIP line `NOTE: `, the form wait-for-deliverable.sh --mark relays on a clean seal;
  # the join's and --sources' lines are unprefixed.
  if [ "${SEAT_IN_PART:-0}" = 1 ]; then np="NOTE: "; fi
  if ! command -v jq >/dev/null 2>&1; then
    echo "${np}SEAT-ROWS: SKIP jq-absent -- jq is not on PATH, so the spawn ledger cannot be read and no sharded party seat is joined to its row"
    return 0
  fi
  if ! grep -qF -e "$SEAT_ROW_TOKEN" "$gp" 2>/dev/null; then
    echo "${np}SEAT-ROWS: SKIP -- the installed ${gp} does not carry the sharded seat-record sentence, so sharded party seats are not joined to spawn-ledger rows under this rulebook"
    return 0
  fi
  seat_row_probe
  # The install commit's sha and epoch come from ONE line of the one -S call (the oldest), never a second git call.
  inst="$(git -C "$JR_ROOT" log -S"$SEAT_ROW_TOKEN" --format='%H %ct' -- .claude/skills/ai-dlc/steps/_gate-procedures.md 2>/dev/null | tail -n 1)"
  why="no commit of ${JR_ROOT} introduces the seat-record sentence into the tracked installed rulebook"
  isha="${inst%% *}"; inst="${inst#* }"
  case "$isha" in ''|*[!0-9a-f]*) inst="" ;; esac
  case "$inst" in *[!0-9]*) inst="" ;; esac
  # A row carrying `mark_file` (the seat file its brief named, written by the dispatch guard), one pair of surrounding
  # `"` or `'` stripped, is one `M<TAB>basename<TAB>role<TAB>covers 0|1<TAB>ts` when that path ends in
  # `party-mode/s<SPRINT>/<basename>`, and nothing when it ends in another sprint's. A `mark_file` with no such tail
  # names no seat file (a placeholder, or a path the guard cut at a blank), so the row is read as a field-less R row.
  # Only the TAIL is compared, never a root: a brief may name the seat by an absolute path of the checkout it ran in,
  # and the join may run under another root (a rehearsal copy, a worktree).
  out="$({ [ -f "$sl" ] && jq -nrR --argjson s "$SPRINT" 'inputs | fromjson? | select(type == "object")
      | ["L", ((.mark_file | strings) // ""), (.role | tostring), (if .role_contract_cited == true then "1" else "0" end),
         ((try (.ts | fromdateiso8601) catch -1) | tostring), (if .sprint == $s then "1" else "0" end),
         (if (.shard | type) == "string" then (.shard | split(" ")[0]) else "" end)]
      | @tsv' "$sl" 2>/dev/null
    printf '%s\n' "$2" | sed '/^$/d; s/^/C	/'
    for f in "$sd"/*.md; do [ -f "$f" ] && printf 'F\t%s\n' "${f##*/}"; done; } | seat_row_scan "$inst" "$SPRINT")"
  [ -n "$out" ] || return 0
  # The shallow probe sits after the empty-scan return: whether the scan prints anything does not depend on its
  # INST (a ROUND line is printed for every cited step with a parsed seat whatever the install), so a join with no
  # round pays for no probe, and a shallow clone still ends in install-date-unreadable below. `-S` cannot move:
  # its epoch is the scan's coverage bound.
  [ "$(git -C "$JR_ROOT" rev-parse --is-shallow-repository 2>/dev/null)" = true ] && { inst=""; why="${JR_ROOT} is a shallow clone, whose boundary commit git log -S reads as the install"; }
  # THE LEGACY TEST IS PER ROUND, from records another event wrote, against the oldest commit that introduced
  # SEAT_ROW_TOKEN into the tracked installed rulebook (unreadable, or a shallow clone whose boundary commit -S would
  # read as the install: SKIP, judge nothing). A round with a matched spawn-ledger row (`ts` ISO-8601 UTC, read by jq
  # fromdateiso8601, no date(1)) at or after the install is JUDGED. The round's date is its LATEST matched row, never
  # its earliest: rows name no step, so a mid-sprint pull's post-install round also matches the pre-install round's
  # rows at the same (role, ordinal, K), and the earliest of them acquitted it. And a pre-install row covers no seat
  # and names no K (seat_row_scan's INST): in a judged round it is another round's, so a seat covered only by one is
  # refused by name. A round with NO post-install row is dated by its seat files (the scan's parsed seat list, never a
  # `<step>-*` glob), each by the NEWEST commit that added it (`git log` is newest-first, so its first `A` entry; a
  # seat deleted and re-added after the install is judged): every seat added before the install is a legacy round
  # (SKIP legacy-round); any seat added at or after it is judged, and every seat with no post-install row is refused.
  # A seat whose adding commit IS the install commit (compared by full %H, never by its epoch) counts as added BEFORE
  # it. Where the install is a sprint squash onto main that also adds the sprint's seats, every such seat shares the
  # install's ct exactly and read judged, so a round whose rows all predate that squash had every seat refused. Such a
  # round was judged (or legacy) on the branch that produced it, against that branch's own earlier install commit;
  # main-line history does not carry that commit, so the squash's own adds are read as legacy here. GAP, stated: a
  # round whose every seat the install commit added, with no post-install row, is never re-judged on main-line history
  # (censuses, replays and carry-over re-checks read it legacy-round). A seat added by any other commit dated at or
  # after the install is still judged;
  # any seat never committed, or not clean in ONE `git status --porcelain` over the round's seats (modified, staged,
  # untracked, or a failed status), makes the round undatable (SKIP round-undatable, never folded into legacy and
  # never refused), since a re-run that overwrote committed seats carries no record of when it ran. A modification
  # that IS committed is not seen: first-add dating reads adds only. A missing spawn ledger refuses only when a cited
  # round is judged.
  case "$inst" in '')
    echo "${np}SEAT-ROWS: SKIP install-date-unreadable -- ${why}, so no round can be told from a legacy one"
    return 0 ;; esac
  while IFS='	' read -r l t rts sl4; do
    [ "$l" = ROUND ] || continue
    if [ "$rts" != -1 ] && [ "$rts" -ge "$inst" ]; then judged=1; continue; fi
    files=""; nseat=0; dirty=""
    sl4="${sl4#/}"
    while [ -n "$sl4" ]; do f="${sl4%%/*}"; files="$files ${sd}/${f}"; nseat=$((nseat + 1)); case "$sl4" in */*) sl4="${sl4#*/}" ;; *) sl4="" ;; esac; done
    # An empty list is never handed to git: an empty pathspec is the whole tree, and its answer is no seat's.
    if [ "$nseat" -eq 0 ]; then era=U
    else
      # shellcheck disable=SC2086
      st="$(git -C "$JR_ROOT" status --porcelain -- $files 2>/dev/null)" || st=FAIL
      [ -n "$st" ] && dirty=1
      # shellcheck disable=SC2086
      era="$(git -C "$JR_ROOT" log --diff-filter=A --format='@%ct %H' --name-only -- $files 2>/dev/null | awk -v n="$nseat" -v inst="$inst" -v isha="$isha" -v dirty="$dirty" '
        /^@/ { split(substr($0, 2), h, " "); ts = h[1] + 0; sh = h[2]; next }
        NF { b = $0; sub(/.*\//, "", b); if (!(b in A)) { A[b] = ts; S[b] = sh } }
        END { c = 0; late = 0; for (b in A) { c++; if (S[b] != isha && A[b] >= inst) late = 1 }; print (dirty != "" || c < n ? "U" : (late ? "J" : "L")) }')"
    fi
    case "$era" in
      J) judged=1 ;;
      L) echo "${np}SEAT-ROWS: SKIP legacy-round ${t}"; skipped="$skipped $t " ;;
      *) echo "${np}SEAT-ROWS: SKIP round-undatable ${t} ${nseat} seats -- no spawn-ledger row at or after the install and a seat file never committed or not clean in the working tree, so the round cannot be dated"
         skipped="$skipped $t " ;;
    esac
  done <<SRLEOF
$out
SRLEOF
  [ -f "$sl" ] || { [ -z "$judged" ] || seat_refuse "the cited steps' sharded seat files have no spawn ledger to be joined to (${sl} is absent); a sharded party seat's record is its role-bound spawn-ledger row"; return 0; }
  while IFS='	' read -r l f s o k t; do
    if [ "$l" = DIS ]; then
      case "$skipped" in *" $f "*) continue ;; esac
      seat_refuse "the sharded party round ${f}'s spawn-ledger rows disagree on K: its seat files match role-bound rows (sprint ${SPRINT}) at shard counts ${s} with no single K every row-bearing seat shares, so no seat of the round can be joined to its row. Re-dispatch the round as role-bound Agent spawns under one K"
      continue
    fi
    [ "$l" = MISS ] || continue
    case "$skipped" in *" $t "*) continue ;; esac
    seat_refuse "seat file ${f} is a sharded party seat (${s}, shard ${o}/${k}) with no role-bound row in ${sl} (sprint ${SPRINT}, role ${s}, role_contract_cited true, shard ${o}/${k}); a seat spawned outside the dispatch guard or written by hand has no record, and Check 17 runs no arm on a seat file. Re-dispatch that seat as a role-bound Agent spawn"
  done <<SROEOF
$out
SROEOF
}
# The self-probe, before any corpus is read: a resolving source passes, and an id that only ANOTHER
# seat carries refuses. Both directions, or a resolver keyed on the id alone reads as working.
src_probe() {
  local d o
  d="$(mktemp -d "${TMPDIR:-/tmp}/join-srcprobe.XXXXXX")" || hdie "mktemp failed; the source resolver cannot be probed"
  mkdir -p "$d/seats" || die "the source probe could not stage"
  printf '# seat a\n\n## F-1 (major) sections: 1\n' > "$d/seats/a-1.md"
  printf '# seat b\n\n## Finding A1-2 (MAJOR) sections: 1\n' > "$d/seats/b-1.md"
  printf '### F-1\n- disposition: repaired\n- source: a-1.md#F-1\n' > "$d/good.md"
  printf '### F-1\n- disposition: repaired\n- source: b-1.md#F-1\n' > "$d/bad.md"
  BT="$(src_check -b "$d/seats" "$d/good.md" "$d/bad.md")"
  bt_pop; o="$BT_O"
  [ "$o" = "N	1	1" ] || { rm -rf "$d"; hdie "the source resolver's self-probe failed: a resolving source read '${o}'; no verdict"; }
  bt_pop; o="$BT_O"
  case "$o" in UNRESOLVED*"b-1.md#F-1"*) ;; *) rm -rf "$d"; hdie "the source resolver's self-probe failed: an id only another seat carries read '${o}'; no verdict" ;; esac
  rm -rf "$d"
}

# --- THE ENTRY CONTRACT (BL-519). Every mode, and --sources. Arms (2) onward over every entry
# (the text under one heading that carries a `disposition:` line, as src_check reads it):
#   (2) SET-ASIDE. A `repaired` entry under a CRITICAL or MAJOR heading whose `claim now
#       asserted:` text matches `outside (this|my|the) (shard|part|section)|not required` and
#       names no hand-off (`escalat` or `serial remediator`) is refused: the out-of-shard part of
#       a fix is a second, `escalated` entry, never a scope ruling by the repair seat.
#       FALSE-POSITIVE SET, MEASURED over graph's s317/s318 repair shard parts (202 parts, 478
#       repaired MAJOR+ entries, counted with this awk's own heading-severity and disposition
#       grammar over `s31[78]/shards/*repair*/*.md`): 1 hit, the true positive
#       `s318/shards/stories-party-repair-p1/5.md:111` (sm-05 F-3, "outside this shard and is not
#       required"), 0 false positives; 8 further entries match the phrase and carry a hand-off,
#       and are accepted. THE NARROWING: `out of scope` was a candidate alternative and is NOT in
#       the regex, because its hits in that corpus are PRODUCT scope ("out of scope for this
#       story"), not shard scope. Severity is read off the entry HEADING (`### F-1 — MAJOR`):
#       the same corpus carries 0 `severity:` lines, so the heading is the grammar.
#   (3) ESCALATED, CLOSED IN --sources MODE ONLY, AND ONLY BY NAME. Every escalated entry is
#       printed as one `ESCALATED: <part> <heading>` line and counted. In --sources mode the record
#       may carry the serial remediator's own appended entries, so an escalated entry is CLOSED --
#       printed as `ESCALATED-CLOSED: <part> <heading>`, still visible to the lead, and left out of
#       the open count -- when a LATER entry dispositioned `repaired` carries a
#       `- closes: <part> <heading>` line naming it, byte-equal to its `ESCALATED:` line's tail
#       (whitespace and backticks around the value trimmed). <part> is the `<!-- shard: NN.md -->`
#       marker the join writes above each part, or the record's basename above the first marker.
#       NEVER keyed on the `source:` token: a later half-repair under the same token, of another
#       conjunct or in another part, closed the whole escalation (graph s318
#       architecture-party-repair-p1: dev-05#F-3 escalated in part 5.md and repaired under the same
#       token in the later part 6.md; dev-05#F-2 escalated in both 2.md and 5.md). Parts mode
#       closes nothing -- no part is later than another. Stated hole: the serial remediator's
#       appended entries sit after the LAST marker and so read as that shard's; an escalated entry
#       the serial remediator itself writes is closed only by a still later `closes:` naming that part.
#   (3b) THE SUPERSEDES CHAIN (BL-565), RECORD MODES ONLY. An escalated entry restating an earlier
#       escalation carries `- supersedes: <part> <heading>`, trimmed as `closes:` is. The links make
#       chains, transitive, and a chain is counted ONCE, under its latest OPEN member; every other open
#       member prints `ESCALATED-SUPERSEDED: <part> <heading>` alone, so the line is copyable as a
#       `closes:` tail, and the chain is named on its own `CHAIN:` line. CLOSURE IS PER MEMBER, as
#       remediator.md has it ("an escalation with no `closes:` line of its own stays open"): a
#       `closes:` naming one member leaves the rest open, and that is FLAGGED on a `CHAIN-OPEN:` line
#       after ESCALATED-COUNT -- reported, never refused. A `supersedes:` naming no earlier escalation
#       in the record, a later one included, is refused as a dangling link; the count still prints.
#       Parts mode reads no `supersedes:` line. NOTE, stated: graph's filed s319 elicitation record
#       carries 0 `supersedes:` lines, so this join alone does not repair that instance; its count
#       reads the same on the base and here.
#   (4b) SERIAL LANES (BL-716), PARTS MODE ONLY, printed after ESCALATED-COUNT. One serial agent
#       working every item of a 19-part round in sequence is the cost; the serial guarantee is only
#       owed WITHIN a set of files that interact. So the join partitions the serial work into LANES:
#       connected components over FILES, never parts. A node is a file a part's `edit:` lines cite
#       (resolved as the coverage join resolves it), mapped to the file a serial remediator edits
#       after the join: itself in files mode, the assembled document in document mode, the subject
#       file in subject mode (a section copy to its file, `.memlog.md` to its SPEC). Edges: one part's
#       files are one lane; a MOVED-CITE (a cite in one file into a line another file's edit moved)
#       joins its two files. MOVED-CITE edges exist only where a worklist exists: document and
#       subject mode run `serial-remediation-worklist.sh <dir> --record <record> --keep` beside this
#       script after assembly, and files mode keeps no pre-repair copy, so it has none (the worklist
#       exits 3 there). A worklist exit other than 0, or a missing worklist, joins EVERY file into one
#       lane -- the status quo, never N lanes that might share an edge nobody measured -- and says so
#       on `LANE-EDGES: UNASSESSED`; it is never a refusal and never zero items: exit 3 routes the items
#       it emitted, and any non-zero exit adds ONE `WORKLIST UNASSESSED:` item, so WORKLIST-COUNT is at
#       least 1: `LANE-ITEM: 1 WORKLIST UNASSESSED:` when there is exactly one lane (no fan-in), else a
#       `FANIN:` item FANIN-COUNT counts. A HIT never joins lanes: the fragment's hits all in one lane are
#       that lane's item, and hits in two or more lanes (s319's sprint-title `architecture_refs` line
#       HITs 18 stories) are ONE fan-in item. An escalation whose `edit:` files are one lane's is that
#       lane's; one naming files in two or more lanes, or no file, goes to the fan-in (s319 stories
#       party repair: 10 of 46 escalations name two or more files). One naming a file no lane edits
#       goes there too, EXCEPT in files mode, where a file on disk under the slot's stories/ or epics/
#       becomes a node: the escalation is the item of the one lane its other files are in, or a lane
#       of its own (graph s322 stories party: 5 of 7 fan-in escalations named one unedited story).
#       Lanes never merge on an escalation, so a file is never in two lanes. The lane or fan-in
#       writer decides and applies every one of its items. The fan-in runs after every lane, so with two or more lanes, at least
#       one of them holding a LANE-ITEM, it also owes one sweep over the assembled
#       files -- a lane's edit can create a hit elsewhere. No LANE-ITEM, no lane edits, no sweep. Lines: `LANE-ARTIFACT: <name> --pass <M>`
#       (the lane round's `--artifact` and `--pass`, from lane_name), `LANE-EDGES:`, one `LANE: <n> files:
#       ... parts: ...` per lane, `LANE-ITEM: <n> <item>`, `FANIN: <item>`, `LANE-COUNT:`,
#       `FANIN-COUNT:`. Not printed in a record mode, nor for a lane round's own join (`--artifact
#       <name>-serial`): its escalations are the fan-in's, and lanes of lanes would recurse.
#   (4c) THE PLAN FILE (BL-716). A join writes its record once and refuses to run again over it, so
#       what it prints after the record is the only copy of the serial plan. Every line from
#       `JOINED:` to the end of that output (the ESCALATED and SERIAL lines, every LANE, LANE-ITEM
#       and FANIN line, and the counts) is also written, byte for byte, to
#       `<shard dir>/.join-plan`, and the join's LAST line is `PLAN-FILE: <shard dir>/.join-plan`.
#       Read the plan from that file; a join over an existing record refuses and names it.
#   (4d) THE ROUTE FILE (BL-716), PARTS MODE, ROUND ONE ONLY. The lead writes
#       `<shard dir>/.findings-partition` before dispatching the shards: line 1 is exactly
#       `# findings-partition v1`, then one line per SERIAL-ROUTED finding, `serial<TAB><key><TAB><files>`,
#       <key> one token `<shard file>.md#<id>` (a leading directory is kept and the
#       ordinal read numerically, so `01.md#F-1` equals `1.md#F-1`, and `a/x.md#F-1` and `b/x.md#F-1` are two keys), <files> space-separated
#       project-relative paths, or `-` when unknown. No file: the output is byte-identical to a join
#       with no such feature. A file that exists is validated BEFORE anything is written, and refused
#       (exit 2, `REFUSED:`, no record, no plan file) on a bad header, a line without three TAB fields,
#       a first field other than `serial`, a bad key, a duplicate key, an empty files field, an absolute
#       path or a `..`. A lane round's join (`--artifact <name>-serial`) refuses the file in its own dir.
#       Printed: `CROSS-COUNT: <n>` right after ESCALATED-COUNT (and any GAPFILL lines), and each row as `LANE-ITEM: <n> CROSS:
#       <key> files: <files>` when its files are exactly one lane's, else `FANIN: CROSS: <key> files:
#       <files> (lanes <ls>)` (two or more lanes, a file in no lane, or `-`; lanes never merge on one).
#       CROSS items are dealt with every other item (4b). With LANE-COUNT 0 the FANIN lines are the
#       whole serial plan and nothing is dealt. `--sources` and `--escalations` locate round one's file
#       from the first record's name (`<dir>/shards/<record stem>/.findings-partition`) and print
#       `CROSS-OPEN: <key>` for each key no `source:` token of a record AFTER the first carries (the first record is
#       round one's own, whose entries never acquit; every token on a `source:` line covers; a bare token covers a
#       path-qualified key only when no other key shares its basename), then
#       `CROSS-OPEN-COUNT: <n>` -- reported, never refused; no file, nothing printed.
#   (6) THE DISPOSITION KEY AND ITS VOCABULARY (BL-542). Every check above keys on an entry's
#       `disposition:` line, so an entry that spells the key otherwise escaped all of them: graph's
#       s319 requirements-d-answers-fold.md renamed it `outcome:` on six entries and joined at exit
#       0. NODISP refuses an entry carrying an `edit:` line and no `disposition:` line, in every
#       mode. THE KEY IS `edit:` ALONE. A sha triple fires 474 times on legitimate record headings
#       over graph's s317-s319 corpus; `source:`, `derivation:` or `claim now asserted:` widen it
#       by three non-entries -- s317/shards/stories-adversarial-repair-serial-brief.md `## Record`,
#       s317/shards/stories-party-repair-brief.md `## Record format (exact)` and
#       s318/gate-sprint-review-repair-p2.md `### Sha-lock check` -- so they are not keyed.
#       BADDISP refuses a value outside repaired|escalated|skipped|not-reproduced|operator-ruling,
#       read with its hyphen kept (`not-reproduced`; a first-token read loses it). Before this,
#       a value such as `done` was read by no check at all. Every mode refuses it.
#       RULING: `operator-ruling` is an entry applying an operator's answer to the subject, so it
#       needs no seat `source:` (src_check exempts it from NOSOURCE) and carries `- ruling: <cite>`
#       instead, resolved by ruling_cite: an ISO stamp names an operator-requests-history.md heading
#       `## <ISO> -- (typed)`; 64 hex characters name an operator-answers-history.md `- SHA256:` line,
#       its `SHA256:` label and the blanks after it stripped first. Never a line number; an absent
#       history file resolves nothing. A third form, `DP-<s>-<n>`, names a timed decision and is asked of
#       timed-decision.sh, bound to this entry: `RULING <finding id> in <record>/<part>`, or `in <record>.md`
#       for an entry under no shard marker, so a part and its joined record ask one question. RECALL, STATED: a ruling given as a slash command is logged
#       `## <ISO> -- <command>`, and a typed request's `- SHA256:` line sits in the REQUESTS file;
#       neither form resolves, so such a ruling cannot be cited. No operator-ruling entry exists in
#       graph's corpus, so this refuses nothing today.
#       FALSE-POSITIVE SET, MEASURED by running this join (--escalations) over graph's 60 s317-s319
#       repair and fold records against 952b9319's, and this file's contract_check (parts mode) over
#       251 shard parts: 1 new refusal, the true positive above (6 NODISP); 0 BADDISP and 0 RULING
#       anywhere; parts mode 0. The adversary's parts-mode figure of 1 (s318
#       architecture-party-repair-p1/6.md) was a first-token read of its `not-reproduced`. Controls:
#       the same run read 1161 repaired lines in the parts, and a seeded `done` fires BADDISP.
#   (7) THE GAP-FILL TRIPWIRE (BL-556), A NOTE-TIER ARM, AND IT REPORTS, NEVER REFUSES. A `repaired`
#       entry whose `claim now asserted:` text says `gap fill` (`gap-fill`, `gapfill`) or `veto` is
#       printed as one `GAPFILL: <record> <entry> -- ...` line after the escalation count, in every
#       mode, and changes no exit code. It was a refusal first, and on graph's live s319 elicitation
#       repair record that refusal -- on the two true positives -- made --escalations exit 2 before
#       ESCALATED-COUNT, hiding all nine open escalations from the lead: a NOTE-tier arm must not
#       gate the report the lead adjudicates from. An agent that
#       applied a rule an operator decision does not state, and offered it for the lead's veto, wrote
#       an operator choice into the subject. Nothing in the record separates EXTENDING a D-/LR-/LRC-
#       decision from APPLYING one, so the arm keys on the words, and ITS RECALL DEPENDS ON THE AGENT
#       USING THOSE WORDS: a gap fill described any other way passes. THE LOCATION ONLY NARROWS IT:
#       when the entry's `edit:` cite resolves, the line gains `-- lands in <cite> under '<heading>',
#       which cites <token>` (or "cites no D-, LR- or LRC- decision"). The section is the nearest
#       heading at or above the line, to the next heading of the same or higher level; the token is
#       `D-<n>`, `LR-<x>` or `LRC-<x>`, word-bounded, outside fences, inside that section only. A live
#       file resolves under the project root, then the state dir's parent, then absolutely. Parts, --document and --subject modes run this
#       before assembly, so a `sections/<i>.md` cite is still a live copy there. In record mode the
#       copy is gone: the cite is matched by PART NUMBER (graph cites `sections/5.md`, the row and copy
#       were `05`) to the retained `.manifest`'s part row, and that row's span in its document is read,
#       said as "(span of <cite>, lines may have moved)". Neither resolves: `-- location unresolved
#       (<cite>)`. Never a refusal, and never an exit code. The FP set measured for the words above is
#       unchanged: 09.md F-4 and F-7 in the part and the same two in the joined record, all true
#       positives. Measured with this suffix on graph's real joined record, through the retained
#       manifest: F-4 lands at prd.md:1318 under 'Net P&L 24h triage and fix', which cites LR-S319-2
#       (the first decision token in the section wins, and it precedes D-5 on that line); F-7 lands at
#       prd.md:1354 under 'Merkl rewards cards', which cites no decision. So the location says where
#       an edit landed; it is no proof that the edit extended the decision the claim names.
#       FALSE-POSITIVE SET, MEASURED with this contract_check, parts mode over graph's 251 s317-s319
#       shard parts and record mode over its 60 repair and fold records: s319 requirements
#       elicitation repair 09.md F-4 and F-7, and the same two entries in the joined record, which is
#       the s319 gap-fill pair the entry was filed on; 0 others. An escalated entry saying the same
#       words is not reported (the self-probe's near-miss).
#   (8) THE CHECK FIELDS (BL-557). A remediator states under its sha triple whether the advisor ran,
#       `- advisor: called|unavailable`, and whether its derivations were replayed,
#       `- derivations: replayed <n>|not replayed|deferred to the join (section/subject shard)`;
#       checks_field reads them PER FILE, never per entry. `not replayed` is refused: the replay is
#       one validator call, and a part that skipped it hands the lead that call. Parts mode refuses
#       a part missing either line once it holds ANY dispositioned entry (a `disposition:` line, whatever
#       its value); a part holding none, a title and prose, is exempt.
#       A record (--sources, --escalations) binds from its first GRAMMAR line -- a value leading
#       with `called`, `unavailable`, `replayed <n>`, `not replayed` or `deferred`, read after
#       emphasis, carriage returns and case are dropped, so a trailer the template licenses falls
#       away. A line whose value leads with no keyword is PROSE and opens nothing, because graph
#       already writes these labels as prose: `- derivations: the validator reports OK on the PRD
#       (148 derivations ...)` in s317 requirements-repair-adv-p1.md and -p2.md, and
#       `- advisor: one attempt was made ...` in four s317 adversary files. A first cut opened the
#       era on the LABEL; it refused both of those records, which the base passes, and a refusal
#       exits before ESCALATED-COUNT, so their escalations went unreported -- the tip adversary
#       found it. Inside a bound file a prose line is a value outside the grammar. THE LABEL IS
#       CASE-SENSITIVE, as arm H's repair_field is. Graph writes `Advisor:` capitalised in 37 files
#       beyond the 6 the lowercase label reaches; 18 of those lines lead with a keyword
#       (`Advisor: unavailable (rate-limited) ...`), and read case-insensitively they would bind
#       s317 stories-repair-p1.md and shards/stories-adversarial-repair-p1/20.md -- each carries a
#       lone advisor line and no derivations line, so each would refuse where the base passes.
#       THE SERIAL BLOCKS ARE SEGMENTED BY THEIR TERMINATORS, and the lines are counted PER SEGMENT,
#       never per file. After the last shard marker, the last part runs to the first
#       `- artifact:` triple that follows one of ITS ENTRIES or ITS OWN SEAL -- an entry is its
#       `disposition:` line, and a non-entry `### ` heading is not one; the seal is the whole
#       column-0 line `--mark` writes, `seat-complete: <...> sha=<64 hex> findings=<n>`, outside a
#       fence -- because the serial remediator opens its block with its own triple (remediator.md)
#       and the part's own triple sits above its first entry and above its seal. A part with no
#       entry (a lane that repaired nothing) ends at its seal. The serial block opens BY POSITION, never by counting triples. The first
#       block runs from that triple to the first column-0 `repair-complete:` line, and each later
#       block from the previous terminator to its own. A block closed by `repair-complete:
#       serial ...` OWES BOTH LINES whatever any era says: that line and the check-fields rule
#       shipped together, so a record carrying it was written under the rule. A
#       `repair-complete: spec-render ...` block owes neither; an unterminated tail is era-gated
#       like a part. A serial terminator before any triple that follows an entry or the seal of the last
#       part is refused by name: that block's lines cannot be told from the last part's. An
#       unmarked record owes the lines only in a block its serial terminator closes; with none
#       it is one era-gated segment, as before. The parts' lines never satisfy a serial block.
#       Each part and the text above the first marker are judged on their own, era-gated each:
#       a pre-rule part carrying neither line charges nothing, so a record whose parts predate
#       the rule is still read (graph s319 requirements-repair-p1, parts 01-12). FALSE-POSITIVE
#       SET, MEASURED with this checks_field over graph's 4 s319 records carrying
#       `repair-complete: serial` (8 blocks, c3-term.py beside it): 0 new findings; the one CHK
#       line in requirements-repair-p1 (a prose `derivations: replayed. ...` value in the
#       spec-render block) is read identically at the base. 0 of the 343 `.md` files under graph's
#       `shards/*repair*` dirs carry two triple lines (313 carry one, the control), so no part
#       carries a second triple of its own for the position rule to misread. THE DEFINITION THIS
#       REPLACES -- "the block after the last marker", in the cluster file -- still holds the last
#       part's own lines, and a last-triple read lends a block with no triple of its own
#       (requirements-repair-p1 serial 3) the lines of the block before it. HOLE, STATED: a
#       serial pass writing neither line AND no terminator is outside every era.
#       MEASURED with this join, serially, against 952b9319's over graph's 60 s317-s319 repair and
#       fold records in both record modes: 0 runs refused by a check field; the base printed an
#       escalation count and this join did not on 2 runs, both the BL-542 true positive (the
#       d-answers fold, 6 NODISP); the 11 other differing runs are --sources on a non-party record,
#       refused at the base and here, collapsed to the one --escalations line (BL-561). Over the 251
#       shard parts with this contract_check and checks_field: 230 parts lack both lines, the
#       pre-rule residual (251 minus the 21 holding no repaired entry, which the checks_field of that
#       measurement passed over; an entry of any disposition binds a part here); 0 values
#       outside the grammar; 0 `not replayed`. A control: the labelled lines in the corpus number 57,
#       in 43 files case-insensitively and 6 case-sensitively, and all 6 lowercase-labelled files are
#       prose-only (0 grammar-led, 0 mixing a grammar line with a prose one).
#   Not caught, by design: a set-aside reworded past the regex; a substantive mis-repair whose
#   prose and pin agree.
#   (5) --escalations <record> [--sprint <N>]: arms 1-3 over one record with NO seat files, after a
#   serial pass appended to an adversarial, elicitation or gate repair record. --sources needs the
#   sprint's party-mode/s<N> seat dir and refuses without it, so before this mode nothing read the
#   serial remediator's closes: lines there. Prints ESCALATED: per open escalation, ESCALATED-CLOSED:
#   per closed one and the count; an open escalation is the lead's, reported and never refused.
# contract_check <0 parts | 1 --sources> <record>... -> one line per finding, then the tail
#   "N\t<entries>\t<entries with a real edit>".
#   E\t<part>\t<entry>         an open escalated entry (routed by the caller)
#   X\t<part>\t<entry>         an escalated entry a later repaired entry's closes: line named (--sources only)
#   SETASIDE\t<rec>\t<entry>\t<line>
# contract_check -b <0|1> <file> [<0|1> <file>]... -> the same lines per pair, ONE awk (BT_SEP).
contract_check() {
  local srcm="$1" g_=0 n_; shift
  if [ "$srcm" = -b ]; then srcm=0; n_=$(($# / 2))
    while [ "$n_" -gt 0 ]; do g_=$((g_ + 1)); set -- "$@" "G_=$g_" "src=$1" "$2"; shift 2; n_=$((n_ - 1)); done
  fi
  awk -v src="$srcm" -v DK="$DISP_KEY_ERE" -v NG_="$g_" '
    BEGIN { VOC["repaired"] = 1; VOC["escalated"] = 1; VOC["skipped"] = 1; VOC["not-reproduced"] = 1
            VOC["operator-ruling"] = 1 }
    function trim(v) { gsub(/^[ \t`]+|[ \t`]+$/, "", v); return v }
    function vtrim(v) { gsub(/^[ \t*_`\r]+|[ \t*_`\r]+$/, "", v); return v }
    # AN OPERATOR-RULING ENTRY THAT EDITS IS HELD TO THE SET-ASIDE CHECK A REPAIRED EDIT IS. Closure
    # and the gap-fill tripwire stay keyed on `repaired`: a ruling is a rule the operator gave,
    # never a gap fill.
    # fid(h): the finding id of a heading, the text before its em-dash or ` -- ` tail.
    function fid(h,   j) { if (j = index(h, " — ")) h = substr(h, 1, j - 1); if (j = index(h, " -- ")) h = substr(h, 1, j - 1); return h }
    function flush(   i, k, rp) {
      if (disp != "") {
        ne++
        rp = (disp == "repaired" || dfull == "operator-ruling")
        if (edt) nedt++
        if (disp ~ /^escalat/) { nesc++; ef[nesc] = part; en[nesc] = cur; ex[nesc] = 0 }
        if (disp == "repaired" && src == 1)
          for (k = 1; k <= ncl; k++) for (i = 1; i <= nesc; i++) if (cl[k] == ef[i] " " en[i]) ex[i] = 1
        # A SUPERSEDES LINK names an EARLIER escalation of this record, byte-equal to its ESCALATED: tail;
        # one naming none, or a later one, is a dangling link (record modes only; sp is never filled in parts mode).
        if (disp ~ /^escalat/) for (k = 1; k <= nsp; k++) { mh = 0
          for (i = 1; i < nesc; i++) if (sp[k] == ef[i] " " en[i]) { nlk++; la[nlk] = i; lb[nlk] = nesc; mh = 1 }
          if (!mh) print "DANGLING\t" cf "\t" cur "\t" sp[k] }
        if (rp && sev && claim ~ /outside (this|my|the) (shard|part|section)|not required/ \
            && claim !~ /escalat|serial remediator/) print "SETASIDE\t" cf "\t" cur "\t" hl
        if (disp == "repaired" && claim ~ /gap[- ]?fill|veto/) print "GAPFILL\t" cf "\t" cur (ecite != "" ? "\t" ecite : "")
        if (src == 0 && !(dfull in VOC)) print "BADDISP\t" cf "\t" cur "\t" draw
        # A DP cite is judged at the end of the file set: it names its entry by finding id, so another entry of the
        # part under the same id is found first, whichever comes first.
        k = cf SUBSEP part SUBSEP fid(cur); if (!(k in id1)) id1[k] = cur; else if (!(k in id2)) id2[k] = cur
        if (dfull == "operator-ruling") {
          if (rcite ~ /^DP-/) { ndp++; dpk[ndp] = k; dpr[ndp] = cf "\t" cur "\t" rcite "\t" part "\t" fid(cur); dpc[ndp] = cur }
          else print "RULING\t" cf "\t" cur "\t" rcite }
      }
      if (disp == "" && edf) print "NODISP\t" cf "\t" cur
      disp = ""; dfull = ""; edt = 0; edf = 0; rcite = ""; claim = ""; inclaim = 0; ncl = 0; nsp = 0; ecite = ""
    }
    # THE CHAIN (BL-565): escalations joined by supersedes links, rooted at the LATEST member. The latest OPEN
    # member carries the one count of the chain; every other open member is SUP (printed ESCALATED-SUPERSEDED,
    # never counted); a chain holding a closed member and an open one is CHOPEN, reported, never refused.
    function fnd(x) { while (x in par) x = par[x]; return x }
    function chains(   k, a, b, i, rt) {
      for (k = 1; k <= nlk; k++) { a = fnd(la[k]); b = fnd(lb[k]); if (a != b) { if (a < b) par[a] = b; else par[b] = a } }
      for (i = 1; i <= nesc; i++) { rt = fnd(i); csz[rt]++
        if (ex[i]) mcl[rt] = (rt in mcl) ? mcl[rt] " ; " ef[i] " " en[i] : ef[i] " " en[i]
        else { lop[rt] = i; mop[rt] = (rt in mop) ? mop[rt] " ; " ef[i] " " en[i] : ef[i] " " en[i] }
        if (i != rt) mem[rt] = (rt in mem) ? mem[rt] " ; " ef[i] " " en[i] : ef[i] " " en[i] }
      for (i = 1; i <= nesc; i++) { rt = fnd(i); if (csz[rt] > 1 && !ex[i] && i != lop[rt]) print "SUP\t" ef[i] "\t" en[i] }
      for (rt = 1; rt <= nesc; rt++) if (csz[rt] > 1 && fnd(rt) == rt) {
        print "CHAIN\t" ef[rt] " " en[rt] "\t" mem[rt]
        if ((rt in mcl) && (rt in mop)) print "CHOPEN\t" mcl[rt] "\t" mop[rt] }
    }
    # THE BATCH BOUNDARY: a new group closes the last one with this program END logic, under that group src.
    FNR == 1 && G_ != pg { if (ng_++) { s_ = src; src = ps_; ct_fin(); src = s_; print "\034"
                             ne = 0; nedt = 0; nesc = 0; nlk = 0
                             split("", ef); split("", en); split("", ex); split("", la); split("", lb); split("", par)
                             split("", csz); split("", mcl); split("", lop); split("", mop); split("", mem) }
                           pg = G_; ps_ = src }
    FNR == 1 { flush(); cur = "(before any heading)"; sev = 0; hl = 0; cf = FILENAME; sub(/.*\//, "", cf); part = cf; fence = 0 }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) {
      fence = 0; inclaim = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ {
      fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; inclaim = 0; next }
    fence { next }
    /^<!-- shard: [^ ]+ -->[ \t]*$/ { flush(); cur = "(before any heading)"; sev = 0
                 part = $0; sub(/^<!-- shard: /, "", part); sub(/ -->.*$/, "", part); next }
    /^#+[ \t]/ { flush(); cur = $0; sub(/^#+[ \t]+/, "", cur); gsub(/[\t\r]/, " ", cur); cur = trim(cur); h = toupper($0); hl = FNR
                 sev = (h ~ /(^|[^A-Z])(CRITICAL|MAJOR)([^A-Z]|$)/); next }
    /^[ \t]*$/ { inclaim = 0; next }
    $0 ~ DK {
      v = tolower($0); sub(/^[^:]*:/, "", v); gsub(/[*_`]/, "", v); sub(/^[ \t]+/, "", v)
      split(v, a, /[^a-z]/); disp = a[1]; draw = v; gsub(/[\t\r]/, " ", draw); sub(/[ \t]+$/, "", draw); dfull = v; sub(/[^a-z-].*$/, "", dfull); inclaim = 0; next }
    /^[[:space:]-]*[*_`]*edit[*_`]*:/ {
      v = $0; sub(/^[^:]*:/, "", v); edf = 1
      if (match(v, /[A-Za-z0-9_.\/-]+[.](md|json|jsonl|yaml|yml|txt|csv)(:[0-9]+)?/)) ecite = substr(v, RSTART, RLENGTH)
      if (match(v, /[A-Za-z0-9_.\/-]+[.](md|json|jsonl|yaml|yml|txt|csv)/)) edt = 1
      inclaim = 0; next }
    /^[[:space:]-]*[*_`]*ruling[*_`]*:/ { v = $0; sub(/^[^:]*:/, "", v); rcite = vtrim(v); gsub(/\t/, " ", rcite); inclaim = 0; next }
    /^[[:space:]-]*[*_`]*closes[*_`]*:/ { v = $0; sub(/^[^:]*:/, "", v); sub(/^[*_`]+/, "", v); cl[++ncl] = trim(v); inclaim = 0; next }
    /^[[:space:]-]*[*_`]*supersedes[*_`]*:/ { if (src == 1) { v = $0; sub(/^[^:]*:/, "", v); sub(/^[*_`]+/, "", v); sp[++nsp] = trim(v) }; inclaim = 0; next }
    /^[[:space:]-]*[*_`]*claim now asserted[*_`]*:/ { claim = tolower($0); inclaim = 1; next }
    /^[[:space:]-]*[*_`]*[a-z][a-z _]*[*_`]*:/ { inclaim = 0 }
    inclaim { claim = claim " " tolower($0) }
    function ct_fin(   i) {
      flush()
      if (nlk) chains()
      for (i = 1; i <= ndp; i++) print "RULING\t" dpr[i] ((dpk[i] in id2) ? "\t" (dpc[i] == id1[dpk[i]] ? id2[dpk[i]] : id1[dpk[i]]) : "")
      ndp = 0; split("", id1); split("", id2)
      for (i = 1; i <= nesc; i++) print (ex[i] ? "X" : "E") "\t" ef[i] "\t" en[i]
      print "N\t" ne + 0 "\t" nedt + 0
    }
    END { if (NG_ > 0 && ng_ != NG_) print "BATCHLOST"; ct_fin() }' "$@"
}
# ruling_cite <record> <entry> <cite> [<part> <0 parts | 1 record> <finding id> <entry sharing it>] -- an `operator-ruling` entry resolves its `- ruling:`
# cite against the operator's own record, never against a line number, or to a timed decision (ruling_timed).
# The record has two forms: the ISO stamp of an
# operator-requests-history.md heading, which must exist as the exact heading `## <ISO> -- (typed)`;
# or the 64 hex characters of an operator-answers-history.md `- SHA256: <hex>` line, one literal
# `SHA256:` label stripped first as validate-scope-confirmation.sh strips it. A history file that
# is absent resolves nothing: an absent file is an unresolved cite, never nothing to check.
# ruling_timed <record> <entry> <DP id> <part> <0 parts | 1 record> <finding id> [<the entry sharing that id>]: the decision
# releases this entry only when it was bound to `RULING <finding id> in <record>/<part>` (`in <record>.md` under no marker).
# <record> is the part's own directory, never that of the bytes a seal hands over. A decision is of one sprint: --sprint, or
# the `planning-artifacts/s<N>/shards/` a part lies under. A reply the operator typed is cited by its own heading.
ruling_timed() {
  local r="$1" d="$2" c="$3" p="$4" id="$6" s n="${SPRINT:-0}" o rc w="the operator's words ('- ruling: <ISO>' or '- ruling: <sha256>')"
  if [ -n "${7:-}" ]; then
    refuse "${r}: the ${d} entry's ruling cite '${c}' cannot name it alone: '${7}' in the same part has the finding id ${id} too. Give the entries distinct ids, or cite ${w}"; return
  fi
  if [ "$5" = 0 ]; then
    s="${SHARD_DIR:-}"; [ -z "${CP_PATH:-}" ] || s="$(cd "$(dirname "$CP_PATH")" 2>/dev/null && pwd)"
    if [ "$n" = 0 ] && [[ $s =~ /planning-artifacts/s([0-9]+)/shards/[^/]+$ ]]; then n="${BASH_REMATCH[1]}"; fi
    s="${s##*/}/${r}"
  elif [ "$p" = "$r" ]; then s="${r%.md}.md"; else s="${r%.md}/${p}"; fi
  o="${c#DP-}"; o="${o%%-*}"
  if [ "$n" = 0 ]; then
    if [ "$5" = 0 ]; then n="the part lies under no planning-artifacts/s<N>/shards/ directory; move it there"; else n="pass --sprint <N>"; fi
    refuse "${r}: the ${d} entry's ruling cite '${c}' is a decision of sprint ${o}, and this record's sprint is unknown: ${n}"; return
  fi
  [ "$n" = "$o" ] || { refuse "${r}: the ${d} entry's ruling cite '${c}' is a decision of sprint ${o}, and this record is sprint ${n}'s; cite ${w} or a decision of sprint ${n}"; return; }
  if [ ! -f "${JR_SCRIPT_DIR}/timed-decision.sh" ]; then
    refuse "${r}: the ${d} entry's ruling cite '${c}' cannot be verified: timed-decision.sh is not beside this script. Reinstall ai-dlc, or cite ${w}"; return
  fi
  o="$(AI_DLC_PROJECT_ROOT="$JR_ROOT" bash "${JR_SCRIPT_DIR}/timed-decision.sh" verify "$c" --release RULING "$id" in "$s" --closed 2>&1 </dev/null)"; rc=$?
  if [ "$rc" = 0 ]; then
    case "$o" in *"
LATE-OPERATOR-RECORD "*) echo "NOTE: ${r}: ${c}: ${o#*
} -- read that message; when it answers this decision write **Reversed:** in its entry" >&2 ;; esac
    return
  fi
  o="${o%%
*}"
  if [ "$rc" = 4 ]; then
    refuse "${r}: the ${d} entry's ruling cite '${c}' was answered by the operator; cite that answer's own heading in place of the decision, as '- ruling: <ISO>': ${o#TIMED-ANSWERED }"; return
  fi
  case "$o" in NOMATCH-UNBOUND*) w="its (Recommended) line must carry 'RULING ${id} in ${s}'. Cite ${w} or a decision released for this entry" ;; *) w="cite ${w} or a decision released for this entry" ;; esac
  refuse "${r}: the ${d} entry's ruling cite '${c}' does not release it (${o}); ${w}"
}
ruling_cite() {
  local r="$1" d="$2" c="$3" h n
  c="${c#SHA256:}"; c="${c#"${c%%[![:blank:]]*}"}"
  if [ -z "$c" ]; then
    refuse "${r}: the ${d} entry is dispositioned operator-ruling and carries no '- ruling:' cite; name the operator's answer as '- ruling: <ISO>' (an operator-requests-history.md heading) or '- ruling: <sha256>' (an operator-answers-history.md SHA256 line), or a released decision as '- ruling: DP-<s>-<n>'"
    return
  fi
  if [[ $c =~ ^DP-[0-9]+-[0-9]+$ ]]; then ruling_timed "$r" "$d" "$c" "${4:-$r}" "${5:-1}" "${6:-$d}" "${7:-}"; return; fi
  # shellcheck disable=SC2254
  case "$c" in
    $ISO) h="${STATE}/operator-requests-history.md"
          n="$(grep -c -x -F -- "## ${c} -- (typed)" "$h" 2>/dev/null)" || n=0 ;;
    *) if [ "${#c}" = 64 ] && case "$c" in *[!0-9a-f]*) false ;; *) true ;; esac; then
         h="${STATE}/operator-answers-history.md"
         n="$(grep -c -x -F -- "- SHA256: ${c}" "$h" 2>/dev/null)" || n=0
       else
         refuse "${r}: the ${d} entry's ruling cite '${c}' is neither an ISO stamp nor 64 lowercase hex characters, and is no DP-<s>-<n> id"; return
       fi ;;
  esac
  [ "$n" -ge 1 ] || refuse "${r}: the ${d} entry's ruling cite '${c}' resolves to nothing in ${h}; an operator-ruling applies an answer the operator gave, and the cite is how the join finds it"
}
# gap_section <file> <line> <lo> <hi> -> "<heading>\t<token>" for the section enclosing <line>: the nearest
# heading at or above it (not before <lo>), to the next heading of the same or higher level (not past <hi>);
# <token> is the first D-<n>, LR-<x> or LRC-<x> in it, word-bounded, outside fences, or empty. Nothing when
# <line> is outside [lo, hi] or the file has fewer lines.
# gap_section -b <file> <line> <lo> <hi> [<file> <line> <lo> <hi>]... -> the same per quadruple, ONE awk (BT_SEP).
gap_section() {
  local g_=0 n_ l_=0 o_=0 h_=0
  if [ "$1" = -b ]; then shift; n_=$(($# / 4))
    while [ "$n_" -gt 0 ]; do g_=$((g_ + 1)); set -- "$@" "G_=$g_" "L=$2" "lo=$3" "hi=$4" "$1"; shift 4; n_=$((n_ - 1)); done
  else l_="$2"; o_="$3"; h_="$4"; set -- "$1"; fi
  awk -v L="$l_" -v lo="$o_" -v hi="$h_" -v NG_="$g_" '
    function lvl(s) { match(s, /^#+/); return RLENGTH }
    function gs_fin(   s, e, tok, i, x) {
      if (L < lo || L > NR || L > hi) return
      s = (hs ? hs : lo); e = (he ? he : (NR < hi ? NR : hi)); tok = ""
      for (i = s; i <= e && tok == ""; i++) {
        x = " " t[i] " "
        if (match(x, /[^[:alnum:]_-](D-[0-9]+|LRC?-[[:alnum:]][[:alnum:]-]*)[^[:alnum:]_]/)) tok = substr(x, RSTART + 1, RLENGTH - 2)
      }
      sub(/^#+[ \t]+/, "", hd); gsub(/[\t\r]/, " ", hd); sub(/[ ]+$/, "", hd)
      print (hs ? hd : "(before any heading)") "\t" tok
    }
    # THE BATCH BOUNDARY: the last group judged under its own line, bounds and line count, then every reader reset.
    FNR == 1 && G_ != pg { if (ng_++) { sL = L; slo = lo; shi = hi; sNR = NR; L = pL; lo = plo; hi = phi; NR = ln_
                             gs_fin(); print "\034"; L = sL; lo = slo; hi = shi; NR = sNR
                             split("", t); hs = 0; he = 0; hv = 0; hd = ""; fence = 0; dn_ = 0 }
                           pg = G_; pL = L; plo = lo; phi = hi }
    # A batch keeps reading after a group reaches its <hi>: the group skips its remaining lines (dn_), and
    # its line count stays the one the one-question exit left (ln_). One question keeps the exit and NR.
    NG_ > 0 { if (dn_) next; NR = FNR; ln_ = FNR }
    NR < lo { next }
    NR > hi { if (NG_ > 0) { dn_ = 1; next }; exit }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; t[NR] = ""; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; t[NR] = ""; next }
    { t[NR] = fence ? "" : $0 }
    !fence && /^#+[ \t]/ { if (NR <= L) { hs = NR; hv = lvl($0); hd = $0 } else if (hs && !he && lvl($0) <= hv) he = NR - 1 }
    END {
      if (NG_ > 0) { if (ng_ != NG_) print "BATCHLOST"; NR = ln_ }
      gs_fin()
    }' "$@"
}
# gap_where <cite> -> the GAPFILL line's location suffix (BL-556), NOTE tier: it never refuses and changes no
# exit code. A LIVE file resolves under the project root, then the state dir's parent, then absolutely (the
# siblings control's order). A dead `<dir>/sections/<n>.md` -- assembly deletes the copies, so only the
# join itself sees them -- is looked up in `<dir>/sections/.manifest` by its PART NUMBER (5 matches a row
# 05 or 5; never a padded filename): its live copy `<row>.md` if present, else the row's span in the
# manifest's document, said to be a span. Neither: `location unresolved`.
gap_where() {
  local c="$1" f n p="" sd mf row ord a z doc out mode=live
  [ -n "$c" ] || return 0
  case "$c" in *:[0-9]*) f="${c%:*}"; n="${c##*:}" ;; *) printf ' -- location unresolved (%s, no line)' "$c"; return 0 ;; esac
  case "$f" in
    /*) [ -f "$f" ] && p="$f" ;;
    *) if [ -f "${JR_ROOT}/${f}" ]; then p="${JR_ROOT}/${f}"; elif [ -f "${STATE_PARENT}${f}" ]; then p="${STATE_PARENT}${f}"; fi ;;
  esac
  if [ -z "$p" ]; then
    case "$f" in
      */sections/*.md)
        sd="${f%/*}"; ord="${f##*/}"; ord="${ord%.md}"
        case "$ord" in ''|*[!0-9]*) ;; *)
          for mf in "${JR_ROOT}/${sd}/.manifest" "${STATE_PARENT}${sd}/.manifest" "${sd}/.manifest"; do [ -f "$mf" ] && break; done
          if [ -f "$mf" ]; then
            row="$(awk -F'\t' -v o="$ord" '$1 == "part" && ($2 + 0) == (o + 0) { print $2 "\t" $3 "\t" $4; exit }' "$mf")"
            doc="$(awk -F'\t' '$1 == "document" { print $2; exit }' "$mf")"
            if [ -n "$row" ]; then
              IFS='	' read -r ord a z <<ROWEOF
$row
ROWEOF
              if [ -f "${mf%/.manifest}/${ord}.md" ]; then p="${mf%/.manifest}/${ord}.md"
              elif [ -n "$doc" ] && [ -f "$doc" ]; then p="$doc"; mode=span; n=$((a + n - 1)); fi
            fi
          fi ;;
        esac ;;
    esac
  fi
  [ -n "$p" ] || { printf ' -- location unresolved (%s)' "$c"; return 0; }
  if [ "$mode" = span ]; then out="$(gap_section "$p" "$n" "$a" "$z")"; else out="$(gap_section "$p" "$n" 1 999999999)"; fi
  [ -n "$out" ] || { printf ' -- location unresolved (%s, line %s is outside the file)' "$c" "$n"; return 0; }
  local h="${out%%	*}" t="${out#*	}" w="$c"
  [ "$mode" = span ] && w="${doc}:${n} (span of ${c}, lines may have moved)"
  if [ -n "$t" ]; then printf " -- lands in %s under '%s', which cites %s" "$w" "$h" "$t"
  else printf " -- lands in %s under '%s', which cites no D-, LR- or LRC- decision" "$w" "$h"; fi
}
# contract_refusals <0 parts | 1 --sources> <contract_check output> -> refuse per finding;
# ESC_LINES / ESC_N carry the open escalated entries and ESC_CLOSED / ESC_X the closed ones, for the
# caller to print once the run has otherwise cleared.
contract_refusals() {
  local k r d l m i u cr_="$1"
  shift
  ESC_LINES=""; ESC_CLOSED=""; ESC_N=0; ESC_X=0; GAP_LINES=""; GAP_N=0
  ESC_SUP=""; CHAIN_LINES=""
  while IFS='	' read -r k r d l m i u; do
    case "$k" in
      N) ;;
      SUP) ESC_SUP="${ESC_SUP}${r} ${d}
" ;;
      CHAIN) CHAIN_LINES="${CHAIN_LINES}CHAIN: ${r} supersedes ${d}
" ;;
      CHOPEN) CHAIN_LINES="${CHAIN_LINES}CHAIN-OPEN: closes: named ${r} and left ${d} open; one closes: line per chain member (team-roles/remediator.md)
" ;;
      DANGLING) refuse "${r}: the ${d} entry's 'supersedes: ${l}' names no earlier escalation in this record; copy it from the tail of that escalation's ESCALATED: line, which must precede it" ;;
      E) case "
${ESC_SUP}" in
           *"
${r} ${d}
"*) ESC_CLOSED="${ESC_CLOSED}ESCALATED-SUPERSEDED: ${r} ${d}
"; continue ;;
         esac
         ESC_N=$((ESC_N + 1)); ESC_LINES="${ESC_LINES}ESCALATED: ${r} ${d}
" ;;
      X) ESC_X=$((ESC_X + 1)); ESC_CLOSED="${ESC_CLOSED}ESCALATED-CLOSED: ${r} ${d}
" ;;
      SETASIDE) refuse "${r}:${l}: the ${d} entry is dispositioned repaired while its claim sets part of the fix aside as outside the shard or not required, and names no hand-off; a fix that lies outside your files is a second entry, disposition escalated, carrying the same source: token" ;;
      NODISP) refuse "${r}: the ${d} entry carries an 'edit:' line and no 'disposition:' line, so no check reads it; every entry that edits is dispositioned (team-roles/remediator.md), and a renamed key ('outcome:', 'status:') is not the field" ;;
      BADDISP) refuse "${r}: the ${d} entry is dispositioned '${l}', which is none of repaired|escalated|skipped|not-reproduced|operator-ruling; any other value is read by no check" ;;
      RULING) ruling_cite "$r" "$d" "$l" "$m" "$cr_" "$i" "$u" ;;
      GAPFILL) GAP_N=$((GAP_N + 1)); GAP_LINES="${GAP_LINES}GAPFILL: ${r} ${d} -- repaired while its claim calls the fix a gap fill or offers it for veto; a rule the decision's own words do not state is the operator's, so this entry should be escalated with options and the artifact keep the decision's words (team-roles/remediator.md, \"Applying such a decision\")$(gap_where "$l")
" ;;
    esac
  done <<CTEOF
$1
CTEOF
}
# The self-probe, before any corpus is read. Arm (2): a set-aside refuses, and the split pair
# handing the remainder off passes. Closure (3), on
# a record with two shard markers escalating the SAME heading: a later repaired entry naming
# `closes: 01.md <heading>` closes 01's and leaves 02's open; a later repaired entry sharing the
# escalation's `source:` token and carrying no `closes:` closes nothing; a `closes:` written BEFORE
# the escalated entry closes nothing. A record carrying `siblings:` blocks (a consumer record written
# before the field was dropped) reads as plain entries: no finding.
contract_probe() {
  local d o
  d="$(mktemp -d "${TMPDIR:-/tmp}/join-ctprobe.XXXXXX")" || hdie "mktemp failed; the entry contract cannot be probed"
  printf '### F-1 — MAJOR\n- disposition: repaired\n- edit: s1/stories/a.md:3\n- siblings: n/a (insertion)\n- claim now asserted: X. Y is outside this shard and is not required.\n' > "$d/bad.md"
  printf '### F-1 — MAJOR\n- source: x/s-1.md#F-1\n- disposition: repaired\n- edit: s1/stories/a.md:3\n- siblings: n/a (insertion)\n- claim now asserted: X. Y is outside this shard; escalated below.\n\n### F-1 (remainder) — MAJOR\n- source: s-1.md#F-1\n- disposition: escalated\n- edit: n/a\n' > "$d/good.md"
  printf '### F-7 — MINOR\n- disposition: repaired\n- edit: s1/stories/a.md:3\n- siblings: checked\n\n### F-8 — MINOR\n- disposition: repaired\n- edit: s1/stories/a.md:4\n- **siblings:**\n\n```text\n$ grep -rn -F \047old\047 s1/stories/a.md\n$ grep -c -F \047new words\047 s1/stories/a.md\n1\n```\n\n### F-9 — MINOR\n- disposition: repaired\n- edit: s1/stories/a.md:5\n- siblings:\n\n```derived\n$ grep -rn -F \047old\047 s1/stories/a.md\n$ grep -c -F \047new\047 s1/stories/a.md\n1\n```\n' > "$d/forms.md"
  # Every record the probe asks contract_check about is written first, then ONE batched call answers all nine
  # questions (BT_SEP); each answer is compared below in the order the questions were asked.
  printf '<!-- shard: 01.md -->\n### F-6 — MAJOR\n- disposition: repaired\n- edit: n/a (no edit)\n- closes: 01.md F-6 — MAJOR\n\n### F-1 — MAJOR\n- source: s-1.md#F-1\n- disposition: escalated\n- edit: n/a\n\n### F-6 — MAJOR\n- disposition: escalated\n- edit: n/a\n\n<!-- shard: 02.md -->\n### F-1 — MAJOR\n- source: s-1.md#F-1\n- disposition: escalated\n- edit: n/a\n\n### serial F-1 by token — MAJOR\n- source: s-1.md#F-1\n- disposition: repaired\n- edit: n/a (no edit)\n\n### serial F-1 — MAJOR\n- disposition: repaired\n- edit: n/a (no edit)\n- **closes:** `01.md F-1 — MAJOR`\n' > "$d/close.md"
  # The disposition key and its vocabulary (BL-542). Offenders: a renamed key over an edit, a value
  # outside the vocabulary, an operator-ruling with its cite. Near-misses on the same run: a
  # preamble heading with no edit:, and `not-reproduced`, whose hyphen a first-token read loses.
  printf '# preamble\n\n### F-1\n- outcome: done\n- edit: n/a\n\n### F-2\n- disposition: done\n- edit: n/a\n\n### F-3\n- disposition: not-reproduced\n- edit: n/a\n\n### F-4\n- disposition: operator-ruling\n- edit: n/a\n- ruling: 2026-01-01T00:00:00Z\n' > "$d/vocab.md"
  # The gap-fill tripwire (BL-556): a repaired claim saying so fires; an escalated one does not.
  printf '### F-4\n- disposition: repaired\n- edit: n/a\n- claim now asserted: one pool down makes the total unavailable. This is a gap fill; the lead may veto it.\n\n### F-5\n- disposition: escalated\n- edit: n/a\n- claim now asserted: a gap fill the operator decides.\n' > "$d/gap.md"
  # The supersedes chain (BL-565), record mode: a serial escalation superseding a part escalation makes ONE
  # chain, the part member SUP and the latest the counted one; a closes: on the latest alone leaves the part
  # member open and flagged; a supersedes naming a LATER escalation is DANGLING. Near-miss: the same record
  # with no supersedes line reads two plain escalations, no chain.
  printf '<!-- shard: 01.md -->\n### F-1\n- disposition: escalated\n- edit: n/a\n\n### S-1\n- disposition: escalated\n- supersedes: 01.md F-1\n- edit: n/a\n\n### A-1\n- disposition: repaired\n- closes: 01.md S-1\n- edit: n/a\n\n### S-2\n- disposition: escalated\n- supersedes: 01.md S-3\n- edit: n/a\n\n### S-3\n- disposition: escalated\n- edit: n/a\n' > "$d/sup.md"
  grep -v -e '^- supersedes:' "$d/sup.md" > "$d/nosup.md"
  BT="$(contract_check -b 0 "$d/forms.md" 0 "$d/bad.md" 1 "$d/good.md" \
    1 "$d/close.md" 0 "$d/close.md" 0 "$d/vocab.md" 0 "$d/gap.md" 1 "$d/sup.md" 1 "$d/nosup.md")"
  bt_pop; o="$BT_O"
  [ "$o" = "N	3	3" ] || { rm -rf "$d"; hdie "the entry contract's self-probe failed: a record carrying siblings blocks read '${o}'; no verdict"; }
  bt_pop; o="$BT_O"
  case "$o" in SETASIDE*"F-1 — MAJOR"*) ;; *) rm -rf "$d"; hdie "the entry contract's self-probe failed: a set-aside read '${o}'; no verdict" ;; esac
  bt_pop; o="$BT_O"
  [ "$o" = "E	good.md	F-1 (remainder) — MAJOR
N	2	1" ] || { rm -rf "$d"; hdie "the entry contract's self-probe failed: a handed-off split pair read '${o}'; no verdict"; }
  bt_pop; o="$BT_O"
  [ "$o" = "X	01.md	F-1 — MAJOR
E	01.md	F-6 — MAJOR
E	02.md	F-1 — MAJOR
N	6	0" ] || { rm -rf "$d"; hdie "the entry contract's self-probe failed: escalated-entry closure read '${o}'; no verdict"; }
  bt_pop; o="$BT_O"
  [ "$o" = "E	01.md	F-1 — MAJOR
E	01.md	F-6 — MAJOR
E	02.md	F-1 — MAJOR
N	6	0" ] || { rm -rf "$d"; hdie "the entry contract's self-probe failed: parts mode closed an escalated entry ('${o}'); no verdict"; }
  bt_pop; o="$BT_O"
  [ "$o" = "NODISP	vocab.md	F-1
BADDISP	vocab.md	F-2	done
RULING	vocab.md	F-4	2026-01-01T00:00:00Z
N	3	0" ] || { rm -rf "$d"; hdie "the entry contract's self-probe failed: the disposition key and vocabulary read '${o}'; no verdict"; }
  bt_pop; o="$BT_O"
  [ "$o" = "GAPFILL	gap.md	F-4
E	gap.md	F-5
N	2	0" ] || { rm -rf "$d"; hdie "the entry contract's self-probe failed: the gap-fill tripwire read '${o}'; no verdict"; }
  bt_pop; o="$BT_O"
  [ "$o" = "DANGLING	sup.md	S-2	01.md S-3
CHAIN	01.md S-1	01.md F-1
CHOPEN	01.md S-1	01.md F-1
E	01.md	F-1
X	01.md	S-1
E	01.md	S-2
E	01.md	S-3
N	5	0" ] || { rm -rf "$d"; hdie "the entry contract's self-probe failed: the supersedes chain read '${o}'; no verdict"; }
  bt_pop; o="$BT_O"
  [ "$o" = "E	01.md	F-1
X	01.md	S-1
E	01.md	S-2
E	01.md	S-3
N	5	0" ] || { rm -rf "$d"; hdie "the entry contract's self-probe failed: a record with no supersedes line read '${o}'; no verdict"; }
  # The gap-fill location (BL-556): an edit line under a section citing D-5 names the token; the same file
  # two lines on, in the ADJACENT section citing D-7 only in a fence and D-50x in prose, names none -- a
  # whole-file scan, an unfenced scan or an unbounded token would each read a decision there.
  printf '# Doc\n\n## A\nThe rule per D-5.\nedited here\n\n## B\nedited there\n```text\nD-7\n```\nnot D-50x\n\n### B.1\nD-9 is a child of B\n' > "$d/sec.md"
  BT="$(gap_section -b "$d/sec.md" 5 1 999 "$d/sec.md" 8 1 13 "$d/sec.md" 8 1 999)"; bt_cat 3; o="$BT_O"
  [ "$o" = "A	D-5
B	
B	D-9" ] || { rm -rf "$d"; hdie "the gap-fill location self-probe failed: read '${o}'; no verdict"; }
  # The two check fields (BL-557): a part with a repaired entry and neither field fires twice, and so
  # does a part holding only an escalated entry; a part holding no entry is exempt, asked directly after
  # it so an entry count carried across the batch boundary fires; a record with neither field is outside
  # the era; a record that opened it and wrote `not replayed` fires once.
  printf '### F-1\n- disposition: repaired\n- edit: n/a\n' > "$d/nochk.md"
  printf '### F-1\n- disposition: escalated\n- edit: n/a\n' > "$d/esconly.md"
  printf '# Lane 1\n\nThis lane carries no item; no file was edited.\n' > "$d/noentry.md"
  printf -- '- advisor: called\n- derivations: not replayed\n\n### F-1\n- disposition: repaired\n- edit: n/a\n' > "$d/notrep.md"
  # Prose and trailers (the s317 shape): a record whose only labelled lines are prose never opens
  # the era and passes; a keyword-led value with a trailer, in CRLF, reads; a prose line beside a
  # grammar line in a bound file is the value outside the grammar.
  printf -- '- derivations: the validator reports OK on the PRD\n- advisor: one attempt was made\n\n### F-1\n- disposition: repaired\n- edit: n/a\n' > "$d/prose.md"
  printf -- '- advisor: called (no concerns)\r\n- derivations: replayed 3 -- validator OK\r\n\r\n### F-1\r\n- disposition: repaired\r\n- edit: n/a\r\n' > "$d/trail.md"
  printf -- '- advisor: called\n- derivations: the validator reports OK\n\n### F-1\n- disposition: repaired\n- edit: n/a\n' > "$d/mixed.md"
  # The serial blocks (BL-557): a joined record whose part carries both lines and whose SECOND serial
  # block, closed by its own terminator, omits both fires for that block alone; the same record with
  # the second block carrying both is quiet (the near-miss a last-part or last-triple read cannot
  # tell apart); a serial terminator with no triple after the entries of the last shard is refused
  # by name; a `spec-render` block owes neither line; an unterminated tail with no line is quiet.
  printf -- '- artifact: j\n\n<!-- shard: 01.md -->\n- artifact: p\n- advisor: called\n- derivations: replayed 1\n\n### F-1\n- disposition: repaired\n- edit: n/a\n\n- artifact: s\n- advisor: called\n- derivations: replayed 2\n\n### S-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 1\n\n%s\n### S-2\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 2\n\n- artifact: m\n- derivations: replayed 1\n\n### R-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: spec-render 2\n' '' > "$d/ser.md"
  printf -- '- artifact: j\n\n<!-- shard: 01.md -->\n- artifact: p\n- advisor: called\n- derivations: replayed 1\n\n### F-1\n- disposition: repaired\n- edit: n/a\n\n- artifact: s\n- advisor: called\n- derivations: replayed 2\n\n### S-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 1\n\n%s\n### S-2\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 2\n\n- artifact: m\n- derivations: replayed 1\n\n### R-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: spec-render 2\n' '- advisor: unavailable
- derivations: replayed 0
' > "$d/serok.md"
  printf -- '- artifact: j\n\n<!-- shard: 01.md -->\n- artifact: p\n- advisor: called\n- derivations: replayed 1\n\n### F-1\n- disposition: repaired\n- edit: n/a\n\n### S-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 1\n' > "$d/sernt.md"
  printf -- '- artifact: j\n\n<!-- shard: 01.md -->\n- artifact: p\n\n### F-1\n- disposition: repaired\n- edit: n/a\n\n- artifact: s\n\n### S-1\n- disposition: repaired\n- edit: n/a\n' > "$d/seropen.md"
  # A PART THAT WROTE NO TRIPLE (of graph's 266 s317-s319 parts, 5 repair parts with entries and no
  # triple, plus 6 one-line *-done.md markers): the serial block opens at its own triple, so it is
  # judged and passes (nonp); with no serial triple it is refused by name (nont). A count rule ("the
  # second triple") refuses nonp. The near-miss (lowp): a part triple BELOW its first entry is read as
  # the serial opener, and the block it opens owes both lines. A STATED LIMIT, FAIL-OPEN: had that part
  # triple carried BOTH lines, they would satisfy the serial block -- no signal in the position rule
  # separates it, and graph holds 0 of 266 parts with a triple below an entry and 0 with more than one.
  # A TITLE IS NOT AN ENTRY (ktitle): a non-entry `### ` heading above the own triple of the part must not
  # hand that triple to the serial block; an entry is seen at its `disposition:` line, so the serial
  # triple with neither line still fires twice. An any-`### ` rule reads it quiet.
  printf -- '- artifact: j\n\n<!-- shard: 01.md -->\n### F-1\n- disposition: repaired\n- edit: n/a\n\n- artifact: s\n- advisor: called\n- derivations: replayed 0\n\n### S-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 1\n' > "$d/nonp.md"
  printf -- '- artifact: j\n\n<!-- shard: 01.md -->\n### F-1\n- disposition: repaired\n- edit: n/a\n\n### S-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 1\n' > "$d/nont.md"
  printf -- '- artifact: j\n\n<!-- shard: 01.md -->\n### F-1\n- disposition: repaired\n- edit: n/a\n\n- artifact: p\n\n### S-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 1\n' > "$d/lowp.md"
  printf -- '- artifact: j\n\n<!-- shard: 01.md -->\n### Repair record -- shard 01\n- artifact: p\n- advisor: called\n- derivations: replayed 1\n\n### F-1\n- disposition: repaired\n- edit: n/a\n\n- artifact: s\n\n### S-1\n- disposition: repaired\n- edit: n/a\n\nrepair-complete: serial 1\n' > "$d/ktitle.md"
  # ONE batched checks_field call answers all sixteen questions; the three comparisons below each read
  # the concatenation of their own questions' answers, as the three `$( f; f; ... )` captures did.
  BT="$(checks_field -b 0 "$d/nochk.md" 0 "$d/esconly.md" 0 "$d/noentry.md" 1 "$d/nochk.md" 1 "$d/notrep.md" \
    1 "$d/prose.md" 1 "$d/trail.md" 1 "$d/mixed.md" \
    1 "$d/ser.md" 1 "$d/serok.md" 1 "$d/sernt.md" 1 "$d/seropen.md" 1 "$d/nonp.md" 1 "$d/nont.md" 1 "$d/lowp.md" 1 "$d/ktitle.md")"
  bt_cat 5; o="$BT_O"
  [ "$o" = "CHK	nochk.md	no advisor: line
CHK	nochk.md	no derivations: line
CHK	esconly.md	no advisor: line
CHK	esconly.md	no derivations: line
CHK	notrep.md	derivations: not replayed" ] || { rm -rf "$d"; hdie "the check-fields self-probe failed: read '${o}'; no verdict"; }
  bt_cat 3; o="$BT_O"
  [ "$o" = "CHK	mixed.md	no derivations: line
CHK	mixed.md	a value outside the grammar: derivations: the validator reports ok" ] || { rm -rf "$d"; hdie "the check-fields self-probe failed on prose and trailers: read '${o}'; no verdict"; }
  bt_cat 8; o="$BT_O"
  [ "$o" = "CHK	ser.md	no advisor: line (the block closed at line 27 by 'repair-complete: serial 2')
CHK	ser.md	no derivations: line (the block closed at line 27 by 'repair-complete: serial 2')
CHK	sernt.md	the serial block closed at line 16 by 'repair-complete: serial 1' opens with no sha triple of its own after the entries of the last shard, so its advisor: and derivations: lines cannot be told from those of shard 01.md
CHK	nont.md	the serial block closed at line 12 by 'repair-complete: serial 1' opens with no sha triple of its own after the entries of the last shard, so its advisor: and derivations: lines cannot be told from those of shard 01.md
CHK	lowp.md	no advisor: line (the block closed at line 14 by 'repair-complete: serial 1')
CHK	lowp.md	no derivations: line (the block closed at line 14 by 'repair-complete: serial 1')
CHK	ktitle.md	no advisor: line (the block closed at line 19 by 'repair-complete: serial 1')
CHK	ktitle.md	no derivations: line (the block closed at line 19 by 'repair-complete: serial 1')" ] \
    || { rm -rf "$d"; hdie "the check-fields self-probe failed on the serial blocks: read '${o}'; no verdict"; }
  rm -rf "$d"
}
# checks_field <0 parts | 1 record> <file> -> one "CHK\t<file>\t<what>" line per defect (BL-557).
# The two lines a remediator writes under its sha triple: `advisor: called|unavailable` and
# `derivations: replayed <n>|not replayed|deferred to the join (section/subject shard)`.
# A VALUE IS READ THE WAY THE DISPOSITION READER READS ITS OWN: emphasis, carriage returns and case
# dropped, then judged by its LEADING keyword in a CLOSED form: the keyword, then nothing, or a
# trailer opened by `(`, `;`, `,` or `--` -- `called (no concerns)`, `unavailable (rate-limited);
# the repair proceeded`, `replayed 3 -- validator OK` and `deferred to the join (section shard)`
# all read. A keyword followed by a WORD is prose that happens to start with it: graph writes
# `called before the first write ...` sixteen times, and `called the advisor but every call
# errored` or `replayed 3 of 5, two STALE` must not read as the keyword (the second tip adversary
# found the open form accepting both). `deferred to the join` is read only where a part may defer:
# a files-mode part may not, so there it is a value outside the grammar, unless it is a section lane's: its
# fence over the document reads stale until the lane join reassembles it, and that join replays every part. A line whose value leads with no
# keyword is PROSE: graph writes `- derivations: the validator reports OK on the PRD ...` and
# `- advisor: one attempt was made ...`, and such a line neither opens a record's era nor counts as
# the field. So a record binds only from its first GRAMMAR line, and inside a bound file a prose
# line is a value outside the grammar. The LABEL stays case-sensitive, as arm H's repair_field is.
# CF_LINES=1 (off by default, so the join and its self-probes read exactly the lines above) adds one
# "NRL\t <n>..." line naming the line numbers of the `not replayed` values in the segment the file's
# LAST terminator closes (a part: the whole part). `wait-for-deliverable.sh --mark`/`--mark-repair`
# extracts this function and reads that line to replay the record before sealing it (BL-804). When
# that segment states `replayed <n>` it adds "RPL\t<first line>\t<last line>", the segment's own line
# range (its first chunk's first line through the line before the next chunk opens, or the file's
# last line), which --mark uses to attribute a validator FAIL to the segment it closes (BL-816).
# A chunk edge is never inside a fence (`fence { next }` below), so a fence lies wholly in or out.
# CF_EDITS=1 (off by default) prints ONLY one "EDT\t<value>" line per `edit:` value that is not a no-edit
# value, under any heading whose entry is not dispositioned escalated, and nothing else: the no-lane
# acceptance's key 2 (BL-807). A no-edit value is `n/a` or `none` read by val() and kw() above, so
# `n/a (escalated)`, `` `none` `` and `**n/a** (the fix was already in place)` read as no edit, and an
# extension-less path, prose, `.MD:3` or an empty value wrapped onto the next line do not -- a value is
# judged, never tokenised, so a spelling part_cites cannot tokenise still refuses. `n/a (insertion)` and
# `n/a (deletion)` are NOT no-edit here: team-roles/remediator.md defines them as an edit that
# inserted or deleted text, so on an `edit:` line they name a write. Fail closed.
# An entry dispositioned repaired or operator-ruling that carries NO `edit:` line prints
# "EDT\t(no edit: line)": an absent value is not a no-edit value, so it cannot acquit key 2 either.
# checks_field -b <0|1> <file> [<0|1> <file>]... -> the same lines per pair, ONE awk (BT_SEP); the batch form never
# reads CF_LINES or CF_EDITS, so it asks only what the join and its self-probe ask.
checks_field() {
  local r_="$1" l_="${CF_LINES:-0}" e_="${CF_EDITS:-0}" g_=0 n_
  if [ "$r_" = -b ]; then shift; r_=0; l_=0; e_=0; n_=$(($# / 2))
    while [ "$n_" -gt 0 ]; do g_=$((g_ + 1)); set -- "$@" "G_=$g_" "rec=$1" "$2"; shift 2; n_=$((n_ - 1)); done
  else set -- "$2"; fi
  awk -v rec="$r_" -v dok="${CF_DEFER:-1}" -v nrl="$l_" -v ed="$e_" -v DK="$DISP_KEY_ERE" -v NG_="$g_" "$CF_NOEDIT_AWK"'
    # EVERY LINE LANDS IN A CHUNK, and segments are resolved in END: the serial block opens at a
    # triple that is known to be the serial one only once the LAST shard marker is known. A chunk
    # opens at line 1, at each shard marker (M), at each `- artifact:` triple line (T) and after each
    # column-0 `repair-complete:` terminator (E), which closes the chunk it ends.
    function brk(t) { nk++; ck[nk] = t; cl[nk] = FNR }
    function seg(lo, hi,   j) { sa = 0; sd = 0; sr = 0; sn = 0; sy = 0; sb = ""; sl = ""
      for (j = lo; j <= hi; j++) { sa += ca[j]; sd += cd[j]; sr += cr[j]; if (cn[j]) sn = 1; if (cy[j]) sy = 1; sb = sb cb[j]; sl = sl cnl[j] } }
    function emit(what, w) { print "CHK\t" b "\t" what w }
    # judge <chunks lo..hi> <label> <mode> <need>. Mode E: a part (or an unmarked record with no
    # terminator), bound only once it carries a grammar line, the record era per segment. Mode S: a
    # block closed by `repair-complete: serial`, which owes both lines whatever any era says. Mode V:
    # any other block, values only. need: charge nothing unless the segment holds a repaired entry --
    # A JOINED RECORD IS JUDGED PART BY PART. Parts mode binds a part from its first entry of any
    # disposition; this exemption stands for records joined before it did, whose parts holding no repaired
    # entry were passed over, so such a record does not fail its own reader (the third tip adversary).
    function judge(lo, hi, w, mode, need) {
      seg(lo, hi)
      if (need && !sr) return
      if (mode == "E" && sa + sd == 0) return
      if (mode != "V") { if (!sa) emit("no advisor: line", w); if (!sd) emit("no derivations: line", w) }
      if (sb != "") emit("a value outside the grammar:" sb, w)
      if (sn) emit("derivations: not replayed", w)
      if (sn && nrl == 1 && own) print "NRL\t" sl
      if (sy && nrl == 1 && own) print "RPL\t" cl[lo] "\t" (hi < nk ? cl[hi + 1] - 1 : FNR)
    }
    function blk(j) { return " (the block closed at line " tl[j] " by \047" tx[j] "\047)" }
    BEGIN { nk = 1; ck[1] = "H"; cl[1] = 1 }
    # THE BATCH BOUNDARY: a new group closes the last one with this program END logic, under that group rec.
    FNR == 1 && G_ != pg { if (ng_++) { s_ = rec; rec = pr_; cf_fin(); rec = s_; print "\034"
                             split("", ck); split("", cl); split("", ca); split("", cd); split("", cr); split("", cn); split("", cy)
                             split("", cb); split("", cnl); split("", cm); split("", tl); split("", tx); split("", ts); split("", ce)
                             nk = 1; ck[1] = "H"; cl[1] = 1; nent = 0; sawe = 0; fence = 0; own = 0 }
                           pg = G_; pr_ = rec; fn_ = FILENAME }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    # THE SEAL OF A PART ends it, entries or none: the whole line --mark writes, never a prose mention of one.
    rec == 1 && /^seat-complete: / && match($0, / sha=[0-9a-f]+ findings=[0-9]+$/) && index(substr($0, RSTART + 5), " ") == 65 { sawe = 1 }
    function eflush(   i) { if (edp !~ /^escalat/) for (i = 1; i <= nev; i++) print "EDT\t" ev[i]
      if (edp ~ /^(repaired|operator-ruling)/ && !esaw) print "EDT\t(no edit: line)"
      nev = 0; edp = ""; esaw = 0 }
    ed == 1 && /^#+[ \t]/ { eflush() }
    ed == 1 && $0 ~ DK { edp = val() }
    ed == 1 && /^[[:space:]-]*[*_`]*edit[*_`]*:/ { esaw = 1; v = val(); if (!noedit(v)) ev[++nev] = v; next }
    rec == 1 && /^<!-- shard: [^ ]+ -->[ \t]*$/ { sawe = 0; brk("M"); cm[nk] = $0; sub(/^<!-- shard: /, "", cm[nk]); sub(/ -->.*$/, "", cm[nk]); next }
    rec == 1 && /^repair-complete:/ { tl[nk] = FNR; tx[nk] = $0; gsub(/[\t\r]/, " ", tx[nk]); sub(/[ ]+$/, "", tx[nk])
                                      split(tx[nk], tw, " "); ts[nk] = (tw[2] == "serial"); brk("E"); next }
    rec == 1 && /^[[:space:]-]*[*_`]*artifact[*_`]*:/ { brk("T"); ce[nk] = sawe }
    /^[[:space:]-]*[*_`]*advisor[*_`]*:/ { v = val()
      if (kw(v, "called|unavailable")) ca[nk]++; else cb[nk] = cb[nk] " advisor: " v; next }
    /^[[:space:]-]*[*_`]*derivations[*_`]*:/ { v = val()
      if (kw(v, "not replayed")) { cd[nk]++; cn[nk] = 1; cnl[nk] = cnl[nk] " " FNR }
      else if (kw(v, "replayed [0-9]+")) { cd[nk]++; cy[nk] = 1 }
      else if (kw(v, "deferred to the join")) { cd[nk]++; if (!dok) cb[nk] = cb[nk] " derivations: deferred in a files-mode part" }
      else cb[nk] = cb[nk] " derivations: " v
      next }
    $0 ~ DK { nent++; if (rec == 1) sawe = 1; v = tolower(val()); sub(/[^a-z-].*$/, "", v); if (v == "repaired") cr[nk]++ }
    END {
      if (ed == 1) { eflush(); exit }
      if (NG_ > 0 && ng_ != NG_) print "BATCHLOST"
      cf_fin()
    }
    # One file judged: the END logic of a one-question call, and of each group of a batch. Every early
    # stop is a return, so a batch group that stops early still lets the next group run.
    function cf_fin(   j) {
      b = (fn_ != "" ? fn_ : FILENAME); sub(/.*\//, "", b)
      # A PART is one segment, bound unconditionally once it holds an entry of any disposition.
      if (rec == 0) { if (nent == 0) return; own = 1; judge(1, nk, "", "S", 0); return }
      lm = 0; nt = 0; lt = 0
      for (j = 1; j <= nk; j++) { if (ck[j] == "M") lm = j; if (tl[j]) { nt++; lt = j } }
      lo = 1
      if (!lm) {
        # AN UNMARKED RECORD (the one unsharded remediator, or a record no join wrote) owes the lines
        # unconditionally only in a block its serial terminator closes; with no terminator it is one
        # era-gated segment, as before.
        if (!nt) { judge(1, nk, "", "E", 0); return }
      } else {
        # The head and every shard segment, era-gated per segment. THE SERIAL BLOCK OPENS BY POSITION:
        # at the first `- artifact:` triple after the last marker that follows one of the entries of
        # that part (its `disposition:` line, outside a fence) or its seal (the `seat-complete:` line of --mark),
        # so a part that holds no entry still ends where it was sealed. A `### ` heading alone is not an entry: a
        # part titled `### Repair record -- shard 01` above its own triple would otherwise hand that
        # triple to the serial block, whose missing lines the part then satisfies (the ktitle probe).
        # The own triple of a part opens its record (team-roles/remediator.md:
        # the record "opens with the file it repaired"), so it sits ABOVE its first entry, and a triple
        # below an entry belongs to the serial remediator. Keyed on a COUNT ("the second triple") the rule refused a correct
        # serial block after a part that wrote no triple. Graph s317-s319 carry 266 parts: 255 whose
        # triple sits above its first entry, 0 below, and 11 with no triple -- 5 repair parts with
        # entries and no triple, plus 6 one-line *-done.md markers with no entries. THE NEAR-MISS, STATED: a part
        # whose OWN triple sat below its first entry would be read as the serial opener, so its lines
        # would be judged as the lines of a serial block -- and, closed by no terminator, as an era-gated tail.
        # A STATED LIMIT, FAIL-OPEN: such a part triple carrying BOTH lines is still read as the serial
        # opener, and its lines satisfy the serial block. No signal inside this rule separates it from a
        # serial triple; the corpus holds 0 of 266 parts with a triple below an entry and 0 with more
        # than one triple. The self-probe pins which way the engine answers it.
        s0 = 1
        for (j = 2; j <= lm; j++) if (ck[j] == "M") { judge(s0, j - 1, (s0 == 1 ? " (above the first shard marker)" : " (shard " cm[s0] ")"), "E", s0 > 1); s0 = j }
        t2 = 0
        for (j = lm + 1; j <= nk; j++) if (ck[j] == "T" && ce[j]) { t2 = j; break }
        hi = (t2 ? t2 - 1 : nk)
        # A SERIAL TERMINATOR BEFORE THAT TRIPLE closes a block with no triple of its own, whose lines
        # cannot be told from the last part, so it is refused by name, never judged.
        for (j = lm; j <= hi; j++) if (tl[j] && ts[j]) emit("the serial block closed at line " tl[j] " by \047" tx[j] "\047 opens with no sha triple of its own after the entries of the last shard, so its advisor: and derivations: lines cannot be told from those of shard " cm[lm], "")
        judge(lm, hi, " (shard " cm[lm] ")", "E", 1)
        if (!t2) return
        lo = t2
      }
      # THE BLOCKS: each runs to the terminator that closes it; the next opens after it. A block
      # closed by `repair-complete: serial` owes both lines; any other block (`spec-render`) is judged
      # on its values alone; an unterminated tail is era-gated like a part. Parts never reach a block.
      for (j = lo; j <= nk; j++) if (tl[j]) { own = (j == lt); judge(lo, j, blk(j), (ts[j] ? "S" : "V"), (lm && !ts[j])); own = 0; lo = j + 1 }
      if (lo <= nk) judge(lo, nk, (lm ? " (the unterminated block from line " cl[lo] ")" : ""), "E", (lm > 0))
    }' "$@"
}
checks_refusals() {  # <checks_field output>
  local k b w
  while IFS='	' read -r k b w; do
    [ "$k" = CHK ] || continue
    refuse "${b}: ${w}; a remediator's record states under its sha triple whether the advisor ran ('- advisor: called|unavailable') and whether its derivations were replayed ('- derivations: replayed <n>|deferred to the join (section/subject shard)'), and the join refuses 'not replayed' (team-roles/remediator.md)"
  done <<CKEOF
$1
CKEOF
}
# rf_load: arm H's own predicate, repair_field, from the sibling. Same dir in both layouts (core/scripts/ and
# scripts/ai-dlc/ each hold both files), so no walk from one core file to another. A missing or ambiguous
# sibling is a harness fault (hdie: the join exits 2, --check-part 4), never a verdict on a part.
rf_load() {
  local s_="${JR_SCRIPT_DIR}/validate-adversarial-convergence.sh" n_
  [ -f "$s_" ] || hdie "arm H's validator is not beside this script (${s_}); reinstall ai-dlc"
  n_="$(grep -c '^repair_field() {' "$s_")" || n_=0
  [ "$n_" = "1" ] || hdie "found ${n_} 'repair_field() {' definitions in ${s_} (want exactly 1)"
  eval "$(grep -m1 '^repair_field() {' "$s_")"
}
# part_fields <part> [<named path>]: the join's per-part field judgement, ONE site for the join's parts loop and
# --check-part: arm H's three fields, then the check fields under the caller's CF_DEFER. <named path> is the path the
# part is filed at (--check-part under --mark reads a snapshot elsewhere); it defaults to <part>.
# AN ENTRY-LESS LANE PART carries no entry, so arm H's three fields have nothing to label: a part filed as
# `lane-<n>.md` in a `<x>-serial-repair-p<M>/` dir with none of the three labels is not refused for them only on
# positive evidence that it holds no entry in ANY spelling (pf_entryless): at least one non-blank line; no
# `##`-or-deeper heading, and no heading at all after the first non-blank line (the title); no list-item line; no line
# opening with `**` or `__`; no CRITICAL, MAJOR or MINOR; no label-shaped line (`<word...>:` at line start, emphasis
# allowed). The `seat-complete:` seal line is not read: the join reads the part sealed, and --mark checks the bytes with
# its provisional marker. A title and plain note lines pass (BL-974, s324 stories-serial-repair-p1 lane-1, whose writer added an
# entry to pass). Any other lane part -- an H1, bold or list entry, an off-label field -- is judged as before, so the
# joined record never reads it structured on another part's labels.
pf_entryless() { # <part> -> 0 when the part holds a title and plain prose only
  awk '/^[[:space:]]*$/ || /^seat-complete:[[:space:]]/ { next }
    { n++ }
    /^##+[[:space:]]/ || (n > 1 && /^#+[[:space:]]/) { bad = 1; exit }
    /^[[:space:]]*[-*+] / { bad = 1; exit }
    /^[[:space:]]*(\*\*|__)/ { bad = 1; exit }
    /CRITICAL|MAJOR|MINOR/ { bad = 1; exit }
    /^[[:space:]-]*[*_`]?[*_`]?[A-Za-z][A-Za-z ()_-]*[*_`]?[*_`]?:/ { bad = 1; exit }
    END { exit (bad || n == 0) }' "$1"
}
part_fields() {
  local f_ m_="" n_="${2:-$1}" d_
  for f_ in disposition edit derivation; do repair_field "$f_" "$1" || m_="$m_ $f_"; done
  if [ "$m_" = " disposition edit derivation" ]; then
    d_="${n_%/*}"; d_="${d_##*/}"
    case "$d_" in *?-serial-repair-p[0-9]*) case "${d_##*-serial-repair-p}" in *[!0-9]*) ;; *)
      case "${n_##*/}" in lane-[1-9]*.md) case "${n_##*/lane-}" in *[!0-9]*.md) ;; *) pf_entryless "$1" && m_="" ;; esac ;; esac ;;
    esac ;; esac
  fi
  for f_ in $m_; do
    refuse "$(basename "$1") has no '${f_}:' field as arm H reads it; the joined record would read structured on another part's labels"
  done
  checks_refusals "$(checks_field 0 "$1")"
}
ISO='[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z'

# Sourced (the remediator-shard-join fixture's unit arms), the file stops here: everything above defines
# the entry contract's functions and constants; nothing below runs.
SPEC_RENDER_PHRASE="re-derived from memlog through"
# spec_render_scan <memlog> -> "<last render line> <decisions after it> <first such line>", 0 0 0 with no render.
# spec_render_scan -b <memlog>... -> the same line per memlog, ONE awk, the answers split by bt_pop (the batch form;
# see BT_SEP). The self-probe asks its four memlogs this way; the join's own call passes one memlog.
spec_render_scan() {
  local g_=0 n_
  if [ "$1" = -b ]; then shift; n_=$#
    while [ "$n_" -gt 0 ]; do g_=$((g_ + 1)); set -- "$@" "G_=$g_" "$1"; shift; n_=$((n_ - 1)); done
  else set -- "$1"; fi
  awk -v ph="$SPEC_RENDER_PHRASE" -v NG_="$g_" '
    FNR == 1 && G_ != pg { if (ng_++) { print r + 0, n + 0, f + 0; print "\034"; r = 0; n = 0; f = 0 }; pg = G_ }
    NG_ > 0 { NR = FNR }
    /^[[:space:]]*[-*][[:space:]]*\(event([[:space:]][^)]*)?\)[[:space:]]+Render/ && index($0, ph) { r = NR; n = 0; f = 0; next }
    /^[[:space:]]*[-*][[:space:]]*\(decision([[:space:]][^)]*)?\)/ { if (r) { n++; if (!f) f = NR } }
    END { if (NG_ > 0 && ng_ != NG_) print "BATCHLOST"; print r + 0, n + 0, f + 0 }' "$@"
}
# spec_render_check <memlog or empty> <why empty> -> SPEC_LINE (one SPEC-RENDER: line), or a refusal.
# NEVER CALLED INSIDE $( ): refuse() counts in this shell, and a subshell would drop the count.
spec_render_check() {
  local m="$1" s r n f
  SPEC_LINE=""
  if [ -z "$m" ]; then SPEC_LINE="SPEC-RENDER: SKIP -- $2"; return 0; fi
  # A SPEC part whose memlog does not exist yet has recorded no render and no decision to compare.
  if [ ! -f "$m" ]; then SPEC_LINE="SPEC-RENDER: SKIP -- ${m} does not exist"; return 0; fi
  s="$(spec_render_scan "$m")" || { refuse "${m}: the memlog could not be read; no render verdict"; return 0; }
  r="${s%% *}"; s="${s#* }"; n="${s%% *}"; f="${s#* }"
  if [ "$r" = 0 ]; then
    SPEC_LINE="SPEC-RENDER: SKIP -- ${m} carries no '(event) Render ... ${SPEC_RENDER_PHRASE}' line, so no render is recorded to compare against"
  elif [ "$n" -gt 0 ] && [ "${SPEC_DEFER:-0}" = 1 ]; then
    # A round's join does not refuse a stale SPEC: the render is owed by whoever appended the decision, before its own
    # mark, so here the SPEC part marked without rendering. This join writes its record and is never run again, so the
    # remedy is a re-dispatch of that part, not --rerun; the record modes (--sources, --escalations) refuse a stale SPEC.
    SPEC_LINE="SPEC-RENDER: DEFERRED -- ${m}:${f}: ${n} (decision) entry(ies) after the last render (line ${r}); the SPEC part marked without rendering: re-dispatch it, with its generated brief, as a NEW agent, to re-derive SPEC.md from .memlog.md and append its Render line before any serial remediator, which renders only what it appends; this join is not run again; --sources/--escalations refuse a stale SPEC"
  elif [ "$n" -gt 0 ]; then
    refuse "${m}:${f}: ${n} (decision) entry(ies) after the last render (line ${r}), so SPEC.md does not carry them; re-derive SPEC.md whole from .memlog.md under the instructions Read from .claude/skills/bmad-spec/SKILL.md and append '- (event) Render <pass>: ${SPEC_RENDER_PHRASE} <last decision>' (a change applied with Edit is '(event) Hand-edit', never Render)"
  else
    SPEC_LINE="SPEC-RENDER: ${m} -- rendered through its last decision (line ${r})"
  fi
}
# THE RENDER IS A WRITE (BL-1292). A Render is one whole-file Write of `SPEC.md` by the dispatch, or the lead, that
# appends the Render line; a Render line whose writer made no Write of `SPEC.md` is a Hand-edit. A LEAD RE-RENDER is
# sanctioned (BL-1293): the lead's whole-file Write of `SPEC.md` is sealed (`content-seal.sh`, actor `session`) and
# counts in D like a dispatch's. The stale check above cannot
# see a false Render line placed after the last decision; this join can, against the write ledger:
#   J = phrased Render lines (spec_render_scan's grammar) appended to the memlog SINCE ITS LAST COMMIT: the lines past
#       the committed memlog's BODY (the text below its `---` frontmatter, whose `updated:` a memlog append rewrites),
#       which must be a byte prefix of the working body; less every such line a later
#       `(event) Correction <pass>: line <n> ...` names (n a whole-file line number above the floor and itself a
#       phrased Render line), and only when a phrased Render line follows that Correction;
#   D = `tool: "Write"` artifact-write rows on that spec's `SPEC.md` (any agent; `agent_id` non-empty), plus the
#       lead's `tool: "Write"` content-seal rows on it (actor `session`; a seal row is PostToolUse, so a write an arm
#       of the guard denied has none; an agent's own seal row is not counted, so one agent Write counts once), ts at
#       or after the AUTHOR time of the memlog's last commit (every row when the memlog was never committed), with no
#       upper bound, as J has none;
#   fired iff J > D: a Render line no Write accounts for. A JOIN also requires that its window wrote the memlog (a row
#       on it in [--since, --until]); the record modes judge the whole span since the floor.
# THE FLOOR IS THE PER-ROUND COMMIT. A line the memlog's last commit holds belongs to a closed round and is never
#   judged, so a false Render line committed before this arm shipped cannot wedge a live sprint. D is counted over
#   the same span as J, not the join's window alone: a lane join after its round's subject join sees the subject
#   part's true Render (line and Write both before the lane window) as one of each.
# THE EXIT IS THE CORRECTION PATH. The remedy appends a Correction naming the false line, Writes SPEC.md, and appends
#   a new Render: the named line leaves J, the new Write and the new Render pair, and the span reads clean before its
#   round commit. A Correction with no Render after it discounts nothing, so a Correction-only exit stays fired.
#   The floor is the author time, which an amend or rebase of the floor commit does not move.
# SKIP, NEVER DEFERRED, when the span cannot be read: no repository whose top is the project root, git or jq absent,
#   the committed body not a prefix of the working one (rewritten above the floor), or no write ledger.
# RECORD MODES JUDGE EVERY RECORD. --sources and --escalations with --sprint <N> run this arm on the sprint's one spec
#   memlog whenever it exists, whether or not the record cites specs/s<N>/; the stale arm alone keeps that gate. A
#   first dispatch writing `edit: n/a` cites no spec path, and with the gate on this arm its record took the
#   cites-no-specs SKIP while the false Render stood. With no sprint memlog the SKIP stands. Measured on a graph
#   c002fbe4a clone: 514 non-lane repair records, 278 taking the cites-no-specs SKIP at base, 0 rc differences base
#   vs this form. The 0 is structural: every memlog in a clone is committed, so J is 0 by the floor. The live span:
#   while an uncorrected false Render sits uncommitted inside a requirements round before its commit, every
#   --escalations call in that sprint refuses until the Correction lands.
# VERDICT: the stale arm's tier. A join prints `SPEC-RENDER: DEFERRED`; --sources and --escalations refuse.
# KNOWN GAPS (false negatives), stated: an Edit then a byte-identical Write of SPEC.md reads as a Write (no program
#   compares the bytes with the memlog; graph s321:99); one Write covering several Render lines (graph s322:54/:57)
#   is caught only while the span's Render lines outnumber its Write rows, so a second Write anywhere in the span
#   covers one; a JOIN whose window no dispatch wrote the memlog in (a Render line the lead appended leaves a guard
#   row and, on completion, a seal row, neither of which `nw` counts) is not judged there, only by the record modes; a handoff commit taking the memlog mid-round moves the floor;
#   an amend of the floor commit that adds memlog lines written after earlier Write rows keeps the old author time,
#   so those Writes pad D; a Correction naming any above-floor Render line discounts one, whichever line is false;
#   a lead SPEC.md Write with no lead Render line covers an agent's false Render line (D counts Write rows, not
#   writer-and-Render pairs). `nw` counts dispatched writes of the memlog only: a lead memlog write moves no window.
# FALSE-POSITIVE SET AND ITS NARROWING. The window-only form (D over [--since, --until]) fires on every honest lane
#   join after a rendered subject part, so D is counted from the floor. A key on "the last tagged line is a Render"
#   fires on an honest `(event) Hand-edit` after an earlier true Render, so the key is the count. A key on all of the
#   memlog fires on the committed history (graph s325 memlog lines 83/84), so the floor. D counted as distinct agents
#   fires on one dispatch's two true Renders with two Writes (graph s322:27/:29, :69/:71), so D counts Write rows.
#   The set, from the reference consumer's s319-s325 per-dispatch Write/Edit tally (figures in BL-1292), is
#   enumerated: graph s322:39, s321:61 and s325:84, Render lines where no SPEC text was owed. Shapes it can take: a
#   whole-file Write the ledger holds no row for (a Bash or python rewrite of SPEC.md reaches no Edit matcher; a lead
#   Write seals since BL-1293, so the lead's own re-render no longer fires), and a dispatch whose rows straddle a
#   commit of the memlog. A lead re-render's false-positive set over graph s319-s325 is not yet enumerated (BL-1293).
# spec_write_check <memlog abs> <memlog in the ledger's spelling> <window since or ""> <until or ""> -> SPEC_WLINE.
# NEVER CALLED INSIDE $( ): it refuses in the record modes.
spec_write_check() {
  local m="$1" ml="$2" ws="$3" wu="$4" d top rp ct="" fl="" hk=0 fo sz j dw nw sl q b
  SPEC_WLINE=""
  sl="${ml%/.memlog.md}/SPEC.md"
  command -v git >/dev/null 2>&1 && command -v jq >/dev/null 2>&1 || { SPEC_WLINE="SPEC-RENDER: SKIP write -- git or jq is not on PATH, so no Render line is joined to a SPEC.md Write"; return 0; }
  [ -f "$LEDGER" ] || { SPEC_WLINE="SPEC-RENDER: SKIP write -- no write ledger at ${LEDGER}, so no Render line is joined to a SPEC.md Write"; return 0; }
  d="$(dirname "$m")"
  top="$(unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR; git -C "$d" rev-parse --show-toplevel 2>/dev/null)" || top=""
  rp="$(cd "$JR_ROOT" 2>/dev/null && pwd -P)" || rp=""
  [ -n "$top" ] && [ "$(cd "$top" 2>/dev/null && pwd -P)" = "$rp" ] \
    || { SPEC_WLINE="SPEC-RENDER: SKIP write -- ${m} is not in a repository whose top is the project root, so its last commit (the floor) cannot be read"; return 0; }
  ct="$(unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR; git -C "$d" log -1 --format=%at -- .memlog.md 2>/dev/null)" || ct=""
  # The working file's frontmatter length (fo lines) and, past the floor, its body is compared with the committed body.
  fo="$(awk 'NR == 1 && $0 != "---" { exit } NR == 1 { next } $0 == "---" { print NR; e = 1; exit } END { if (!e) print 0 }' "$m")" \
    || { refuse "${m}: the memlog could not be read; no render-write verdict"; return 0; }
  fo="${fo:-0}"
  if [ -n "$ct" ]; then
    fl="$(jq -rn --argjson t "$ct" '$t | todateiso8601' 2>/dev/null)" || fl=""
    [ -n "$fl" ] || { SPEC_WLINE="SPEC-RENDER: SKIP write -- the commit time of ${m} could not be read"; return 0; }
    q="$(mktemp "${TMPDIR:-/tmp}/join-specw.XXXXXX")" || hdie "mktemp failed; the SPEC render-write arm cannot run"
    b="$(mktemp "${TMPDIR:-/tmp}/join-specw.XXXXXX")" || { rm -f "$q"; hdie "mktemp failed; the SPEC render-write arm cannot run"; }
    (unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR; git -C "$d" show "HEAD:./.memlog.md") 2>/dev/null \
      | awk 'NR == 1 && $0 == "---" { fm = 1; next } fm && $0 == "---" { fm = 0; next } fm { next } { print }' > "$q"
    awk -v o="$fo" 'NR > o' "$m" > "$b"
    sz="$(wc -c < "$q" | tr -d ' ')"; hk="$(awk 'END { print NR }' "$q")"
    if [ "$sz" -gt 0 ] && { [ "$(tail -c 1 "$q" | wc -l | tr -d ' ')" != 1 ] || ! head -c "$sz" "$b" | cmp -s - "$q"; }; then
      rm -f "$q" "$b"; SPEC_WLINE="SPEC-RENDER: SKIP write -- ${m} does not extend its committed text (rewritten above its last commit), so the lines since that commit cannot be told"; return 0
    fi
    rm -f "$q" "$b"
  fi
  # J over whole-file line numbers above the floor (fo + hk); a Correction discounts the floor-above Render line it
  # names only when a phrased Render line follows the Correction (lr, the last Render line, past cut[x]).
  j="$(awk -v ph="$SPEC_RENDER_PHRASE" -v k="$((fo + hk))" '
    /^[[:space:]]*[-*][[:space:]]*\(event([[:space:]][^)]*)?\)[[:space:]]+Render/ && index($0, ph) { if (NR > k) { n++; rl[NR] = 1 }; lr = NR; next }
    /^[[:space:]]*[-*][[:space:]]*\(event([[:space:]][^)]*)?\)[[:space:]]+Correction[^:]*:[[:space:]]*line[[:space:]]+[0-9]+/ {
      x = $0; sub(/^[^:]*:[[:space:]]*line[[:space:]]+/, "", x); sub(/[^0-9].*$/, "", x)
      if ((x + 0) in rl && !((x + 0) in cut)) cut[x + 0] = NR }
    END { for (y in cut) if (lr > cut[y]) c++; print n - c }' "$m")" \
    || { refuse "${m}: the memlog could not be read; no render-write verdict"; return 0; }
  q="$(jq -rn --arg f "$fl" --arg u "$wu" --arg ws "$ws" --arg ml "$ml" --arg sl "$sl" '
    [inputs | select(type == "object")] as $all
    | [$all[] | select(.kind == "artifact-write")
     | select((.agent_id // "") != "") | select((.ts | type) == "string")
     | select($f == "" or .ts >= $f)] as $r
    | ([$all[] | select(.kind == "content-seal" and .actor == "session" and .tool == "Write" and .path == $sl)
        | select((.ts | type) == "string") | select($f == "" or .ts >= $f)] | length) as $lw
    | (([$r[] | select(.path == $sl and .tool == "Write")] | length) + $lw) as $d
    | ([$r[] | select(.path == $ml) | select($ws == "" or .ts >= $ws) | select($u == "" or .ts <= $u)] | length) as $w
    | "\($d) \($w)"' "$LEDGER" 2>/dev/null)" \
    || { SPEC_WLINE="SPEC-RENDER: SKIP write -- the write ledger ${LEDGER} does not parse as JSON lines"; return 0; }
  dw="${q%% *}"; nw="${q#* }"
  if { [ -n "$ws" ] && [ "$nw" = 0 ]; } || [ "$j" -le "$dw" ]; then
    SPEC_WLINE="SPEC-RENDER: ${m} -- ${j} uncorrected Render line(s) since its last commit${fl:+ (${fl})}, ${dw} Write row(s) of SPEC.md since then; ${nw} write(s) of the memlog${ws:+ in this window}"
    return 0
  fi
  # One remedy for both tiers. A lead re-render (a whole-file Write of SPEC.md by the lead, sealed actor `session`)
  # counts as a Write, so a Render line no Write accounts for is one whose writer, lead or dispatch, made none.
  q="a Render line whose writer made no Write of SPEC.md is a Hand-edit. A lead re-render is sanctioned: Write SPEC.md whole with the Write tool, then append the Render line. Otherwise correct it (a remediator dispatched as a repair-single, or the lead): append '- (event) Correction <pass>: line <n> \"<false Render line>\" was a Hand-edit', walk every (decision) since the last true Render, Write SPEC.md whole, then append '- (event) Render <new pass label>: ${SPEC_RENDER_PHRASE} <last decision>'"
  if [ "${SPEC_DEFER:-0}" = 1 ]; then
    SPEC_WLINE="SPEC-RENDER: DEFERRED -- ${m}: ${j} uncorrected Render line(s) since its last commit${fl:+ (${fl})} and only ${dw} Write row(s) of ${sl} since then: ${q}; --sources/--escalations refuse an unwritten Render"
  else
    refuse "${m}: ${j} uncorrected Render line(s) since its last commit${fl:+ (${fl})} and only ${dw} Write row(s) of ${sl} since then: ${q}"
  fi
}
# spec_memlog_of_sprint -> sets SPEC_MEMLOG to the one specs/s<N>/*/.memlog.md, or empty with SPEC_WHY.
spec_memlog_of_sprint() {
  local g c=0 hit=""
  SPEC_MEMLOG=""; SPEC_WHY=""
  if [ -z "$SPRINT" ] || [ "$SPRINT" = 0 ]; then SPEC_WHY="no --sprint, so no spec memlog is named"; return 0; fi
  for g in "${STATE}/specs/s${SPRINT}"/*/.memlog.md; do [ -f "$g" ] && { c=$((c + 1)); hit="$g"; }; done
  case "$c" in
    1) SPEC_MEMLOG="$hit" ;;
    0) SPEC_WHY="no ${STATE}/specs/s${SPRINT}/*/.memlog.md" ;;
    *) SPEC_WHY="${c} memlogs under ${STATE}/specs/s${SPRINT}/; the kernel is exactly one" ;;
  esac
}
# The self-probe, before any corpus is read, in both directions: a phrased render then a decision fires;
# a decision then a phrased render is quiet; no render skips; and THE ACQUITTAL GUARD -- an
# `(event) Render` line WITHOUT the phrase, then a decision, skips rather than reading as rendered.
spec_render_probe() {
  local d o
  d="$(mktemp -d "${TMPDIR:-/tmp}/join-specprobe.XXXXXX")" || hdie "mktemp failed; the SPEC render arm cannot be probed"
  printf -- '- (decision) a\n- (event) Render p1: %s a\n- (decision by pm) b\n' "$SPEC_RENDER_PHRASE" > "$d/stale.md"
  printf -- '- (decision) a\n- (event) Render p1: %s a\n' "$SPEC_RENDER_PHRASE" > "$d/fresh.md"
  printf -- '- (decision) a\n- (decision) b\n' > "$d/none.md"
  printf -- '- (event) Render (fold): ran no renderer; applied to SPEC.md by hand\n- (decision) a\n' > "$d/hand.md"
  BT="$(spec_render_scan -b "$d/stale.md" "$d/fresh.md" "$d/none.md" "$d/hand.md")"
  bt_pop; o="$BT_O"; [ "$o" = "2 1 3" ] || { rm -rf "$d"; hdie "the SPEC render arm's self-probe failed: a decision after a render read '${o}'; no verdict"; }
  bt_pop; o="$BT_O"; [ "$o" = "2 0 0" ] || { rm -rf "$d"; hdie "the SPEC render arm's self-probe failed: a render after its decision read '${o}'; no verdict"; }
  bt_pop; o="$BT_O"; [ "$o" = "0 0 0" ] || { rm -rf "$d"; hdie "the SPEC render arm's self-probe failed: a memlog with no render read '${o}'; no verdict"; }
  bt_pop; o="$BT_O"; [ "$o" = "0 0 0" ] || { rm -rf "$d"; hdie "the SPEC render arm's self-probe failed: an unphrased Render line read '${o}', acquitting a hand edit; no verdict"; }
  rm -rf "$d"
}
# record_tail <record> -- the entry contract over one record no join wrote, then its escalations:
# shared by --sources and --escalations, so each line below exists once.
# fp_open <record>... -- COVERAGE of the route file (header 4d). Round one's `<state>/planning-artifacts/s<N>/shards/<record stem>/.findings-partition`
# is located from the FIRST record's name; each key no `source:` token carries prints
# `CROSS-OPEN: <key>`, then `CROSS-OPEN-COUNT: <n>` (ordinals compared numerically). A token counts from any record after the first, and from the
# first only past the join-written part: the last `<!-- shard: X -->` section is the line count of `<shard dir>/X` long, and entries the serial
# remediator appends sit beyond it; a shard section's own entries never count. Reported, never refused; an absent or unreadable file prints nothing.
fp_open() {
  local _fp="${1%/*}/shards/${1##*/}"; [ "${1%/*}" != "$1" ] || _fp="./shards/${1##*/}"
  _fp="${_fp%.md}/.findings-partition"
  [ -f "$_fp" ] || return 0
  awk -F'\t' -v fp="$_fp" -v sd="${_fp%/*}" '
    function nk(k,   f, id, b, d) { f = k; sub(/#.*/, "", f); id = substr(k, length(f) + 2); sub(/^\.\//, "", f); d = ""
      if (f ~ /\//) { d = f; sub(/[^\/]*$/, "", d) }; sub(/^.*\//, "", f); b = f; sub(/\.md$/, "", b)
      if (b ~ /^[0-9]+$/) return d (b + 0) ".md#" id; return d f "#" id }
    function bk(k,   f) { f = nk(k); sub(/^.*\//, "", f); return f }
    BEGIN { c = 0; while ((getline l < fp) > 0) { c++; if (c == 1) { if (l != "# findings-partition v1") { bad = 1; break }; continue }
        if (split(l, q, "\t") == 3 && q[1] == "serial") { ord[++no] = q[2]; nrm[no] = nk(q[2]); cnt[bk(q[2])]++ } }
      close(fp); }
    function addt(t) { have[nk(t)] = 1; hb[bk(t)] = 1; if (t !~ /\//) bare[nk(t)] = 1 }
    FNR == 1 { fi++ }
    fi == 1 && /^<!-- shard: [^ ]+ -->[ \t]*$/ { ms++; ml = FNR; mn = $0; sub(/^<!-- shard: /, "", mn); sub(/ -->.*$/, "", mn); next }
    /^[ \t]*-?[ \t]*[*_`]*source[*_`]*:/ { x = $0; sub(/^[^:]*:/, "", x)
      while (match(x, /[A-Za-z0-9_][A-Za-z0-9_.\/-]*\.md#[A-Za-z0-9][A-Za-z0-9._-]*/)) { t = substr(x, RSTART, RLENGTH); x = substr(x, RSTART + RLENGTH)
        sub(/[.-]+$/, "", t); if (fi > 1) addt(t); else if (ms > 0) { nc++; ct[nc] = t; cl[nc] = FNR; cs[nc] = ms } } }
    function cov(i,   b) { b = bk(ord[i]); if (nrm[i] !~ /\//) return (b in hb)
      return (nrm[i] in have) || ((b in bare) && cnt[b] == 1) }
    END { if (nc > 0) { f = sd "/" mn; sn = 0; while ((r = getline z < f) > 0) sn++; close(f); if (r < 0) sn = 0
        for (i = 1; i <= nc; i++) if (cs[i] == ms && cl[i] > ml + sn) addt(ct[i]) }
      n = 0; for (i = 1; i <= no; i++) if (!cov(i)) { print "CROSS-OPEN: " ord[i]; n++ }
      if (no > 0 || !bad) print "CROSS-OPEN-COUNT: " n }' "$@"
}
record_tail() {  # <record> [<lane round's record>...] -- closure is positional across them, in this order
  local _r _sp=0
  contract_probe
  contract_refusals 1 "$(contract_check 1 "$@")"
  for _r in "$@"; do
    checks_refusals "$(checks_field 1 "$_r")"
    grep -q -F "specs/s${SPRINT}/" "$_r" && _sp=1
  done
  spec_render_probe
  # ONLY A RECORD THAT REPAIRED THE SPEC IS JUDGED BY THE STALE ARM. Without this, a stale SPEC refuses an
  # architecture or stories record, which repaired no SPEC, and its refusal hides that record's escalation list. The
  # test is the record citing the sprint's spec dir at all (its edit: lines name `.memlog.md` or `SPEC.md` there).
  # THE WRITE ARM JUDGES EVERY RECORD of the sprint whose spec memlog exists (header "RECORD MODES JUDGE EVERY RECORD").
  spec_memlog_of_sprint
  if [ "$_sp" = 1 ]; then
    spec_render_check "$SPEC_MEMLOG" "$SPEC_WHY"
  else
    SPEC_LINE="SPEC-RENDER: SKIP -- ${1} cites no specs/s${SPRINT}/ file, so it repaired no SPEC"
  fi
  [ -z "$SPEC_MEMLOG" ] || [ ! -f "$SPEC_MEMLOG" ] || spec_write_check "$SPEC_MEMLOG" "${STATE##*/}/${SPEC_MEMLOG#"$STATE"/}" "" ""
  # The header lines assert that the record checked out, so they print only on a pass.
  if [ "$refuse_n" -eq 0 ]; then
    [ "$SRCMODE" = 1 ] && echo "SOURCES: ${1} -- ${SRC_E} entries, ${SRC_S} sources, every one resolved in ${SEAT_DIR}"
    [ "$SRCMODE" = 2 ] && echo "ESCALATIONS: ${1} -- every escalated entry, open or closed by a closes: line"
  fi
  # THE ESCALATION REPORT PRINTS WHETHER OR NOT THE RECORD REFUSED. These are the LEAD's to
  # adjudicate, never a re-dispatch of the serial remediator: the record may be the serial
  # remediator's own, appended after the join. A refusal
  # of any arm is a defect in the record, never a reason to stop reporting what is still open in it.
  # THIS HOLDS IN RECORD MODE ONLY. A refused PARTS join prints no ESCALATED: line and no count, by
  # design: the refusal writes no record, so the parts it read are not a joined set and a count from
  # them may be wrong; the escalations print on the re-run that joins (arm EC32 pins the silence).
  # In record mode:
  # exiting first, as this mode once did, let one prose check line in a bound record hide every open
  # escalation from the lead (a joined record whose serial block wrote graph's own s317 prose
  # `- derivations: the validator reports OK ...` printed no count at all). The exit code still
  # carries the refusal.
  printf '%s' "$ESC_LINES"
  printf '%s' "$ESC_CLOSED"
  echo "ESCALATED-COUNT: ${ESC_N} (${ESC_X} closed by a later repaired entry's closes: line)"
  fp_open "$@"
  # The supersedes chains (3b) and the gap-fill tripwire (7) REPORT: neither gates the count above.
  printf '%s' "$CHAIN_LINES"
  printf '%s' "$GAP_LINES"
  [ "$refuse_n" -eq 0 ] || exit 2
  printf '%s\n' "$SPEC_LINE"
  [ -z "$SPEC_WLINE" ] || printf '%s\n' "$SPEC_WLINE"
  exit 0
}

join_main() {  # everything below: argument parsing, ledger, window, writers, lanes, assembly, record write
while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
    --check-part) [ $# -ge 2 ] || die "--check-part needs <part.md>"; CHKPART="$2"; PARTMODE=1; shift 2 ;;
    --rerun) [ $# -ge 2 ] || die "--rerun needs <part>.md@<ISO>"
             RERUN="${RERUN}${2}
"; shift 2 ;;
    --agent-writes) AGENT_ID="${2:-}"; AGENTMODE=1; SRCMODE=2; shift 2 ;;
    --sources|--escalations)
      _m=1; [ "$1" = --escalations ] && _m=2
      [ "$SRCMODE" = 0 ] || [ "$SRCMODE" = "$_m" ] || die "--sources and --escalations are two modes; pass one, once per record"
      if [ -z "$SRC_REC" ]; then SRC_REC="${2:-}"; else SRC_MORE="${SRC_MORE}${2:-}
"; fi
      SRCMODE="$_m"; shift 2 ;;
    --seat-round) SEATROUND="${2:-}"; shift 2 ;;
    --state-dir) [ -n "${2:-}" ] || die "--state-dir needs <dir>"; SR_STATE="$2"; shift 2 ;;
    --subject) SPRINT="${2:-}"; SUBJMODE=1; shift 2 ;;
    --base) SUBJ_BASE="${2:-}"; shift 2 ;;
    --sprint) SPRINT="${2:-}"; shift 2 ;;
    --artifact) ARTIFACT="${2:-}"; shift 2 ;;
    --pass) PASS="${2:-}"; shift 2 ;;
    --artifact-path) APATH="${2:-}"; shift 2 ;;
    --since) SINCE="${2:-}"; shift 2 ;;
    --until) UNTIL="${2:-}"; shift 2 ;;
    --document) DOCUMENT="${2:-}"; DOCMODE=1; shift 2 ;;
    --keep-sections) KEEPSEC=1; shift ;;
    -h|--help) awk 'NR == 1 { next } !/^#/ { exit } { print }' "$0"; exit 0 ;;
    -*) die "unknown argument '$1' (see --help)" ;;
    *) { [ "$DOCMODE" = 1 ] || [ "$SUBJMODE" = 1 ]; } && [ -z "$REPDIR" ] || die "unknown argument '$1' (see --help)"
       REPDIR="$1"; shift ;;
  esac; [ "$#" -lt "$_args_left" ] || die "$1 needs a value"
done
# A party repair: its entries must each name the seat finding they apply.
PARTY=0; SEAT_IN_PART=0
if [ "$AGENTMODE" = 1 ]; then
  [ "$DOCMODE$SUBJMODE$PARTMODE" = 000 ] && [ -z "$SPRINT$ARTIFACT$PASS$APATH$UNTIL$REPDIR$SRC_REC$SUBJ_BASE$RERUN$DOCUMENT" ] \
    || die "--agent-writes prints one agent's ledger writes and takes only --since <ISO>"
  case "$AGENT_ID" in ''|*[!A-Za-z0-9_-]*) die "--agent-writes needs an agent id of letters, digits, _ and - (got '${AGENT_ID}')" ;; esac
  case "$SINCE" in ''|[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z) ;; *) die "--since must be YYYY-MM-DDTHH:MM:SSZ (got '${SINCE}')" ;; esac
  command -v jq >/dev/null 2>&1 || die "jq is not on PATH; the ledger cannot be read; install jq and rerun"
fi
[ -z "$SR_STATE" ] || [ -n "$SEATROUND" ] || die "--state-dir is taken only with --seat-round <step>"
if [ -n "$SEATROUND" ]; then
  [ "$DOCMODE$SUBJMODE$PARTMODE$SRCMODE$AGENTMODE" = 00000 ] && [ -z "$ARTIFACT$PASS$APATH$SINCE$UNTIL$REPDIR$SRC_REC$SUBJ_BASE$RERUN$DOCUMENT" ] \
    || die "--seat-round checks one round's seat files against the spawn ledger and takes only --sprint <N> and --state-dir <dir>"
  case "$SEATROUND" in *[!A-Za-z0-9_-]*) die "--seat-round needs a step name of letters, digits, _ and - (got '${SEATROUND}')" ;; esac
fi
if [ "$PARTMODE" = 1 ]; then
  [ "$DOCMODE$SUBJMODE$SRCMODE" = 000 ] && [ -z "$SPRINT$ARTIFACT$PASS$APATH$SINCE$UNTIL$REPDIR$SRC_REC$SUBJ_BASE$RERUN$DOCUMENT" ] \
    || die "--check-part checks one part file and takes no other flag"
  [ -n "$CHKPART" ] && [ -f "$CHKPART" ] || die "--check-part needs an existing part file (got '${CHKPART}')"
  SPRINT=0
  # The part's tree, from its PATH: `<state>/planning-artifacts/s<N>/shards/<dir>/<part>.md`, the
  # layout the join's SHARD_DIR spells. ARTIFACT is the join's own `<artifact>-repair-p<M>` stem, so
  # the PARTY case below reads it unchanged; the subject's party dir is fixed by --pass party.
  CP_PATH="$CHKPART"
  _cpd="$(dirname "$CP_PATH")"; _cps="$(dirname "$_cpd")"; _cpn="$(dirname "$_cps")"; _cpp="$(dirname "$_cpn")"
  _cpk="${_cpn##*/}"; _cpk="${_cpk#s}"
  if [ "${_cps##*/}" = shards ] && [ "${_cpp##*/}" = planning-artifacts ] && [ "${_cpn##*/}" = "s${_cpk}" ]; then
    case "$_cpk" in
      ''|*[!0-9]*) ;;
      *) CP_STATE="$(cd "$(dirname "$_cpp")" 2>/dev/null && pwd)" || CP_STATE=""
         if [ -n "$CP_STATE" ]; then
           SPRINT="$_cpk"
           case "${_cpd##*/}" in
             *-repair-p[0-9]*) ARTIFACT="${_cpd##*/}"; ARTIFACT="${ARTIFACT%-repair-p*}" ;;
             *) ! party_name "${_cpd##*/}" || PARTY=1 ;;
           esac
         fi ;;
    esac
  fi
  if [ -n "${AI_DLC_CHECK_BYTES:-}" ]; then
    [ -f "$AI_DLC_CHECK_BYTES" ] && [ -r "$AI_DLC_CHECK_BYTES" ] || die "AI_DLC_CHECK_BYTES names no readable file (got '${AI_DLC_CHECK_BYTES}'); unset it, or point it at a readable file"
    CHKPART="$AI_DLC_CHECK_BYTES"
  fi
fi
if [ "$SRCMODE" != 0 ] && [ "$AGENTMODE" = 0 ]; then
  [ "$DOCMODE$SUBJMODE$PARTMODE" = 000 ] && [ -z "$ARTIFACT$PASS$APATH$SINCE$UNTIL$REPDIR" ] \
    || die "--sources and --escalations check one record and take only --sprint <N>"
  [ -z "$RERUN" ] || die "--rerun narrows a join's ledger window; --sources and --escalations read no ledger"
  [ -n "$SRC_REC" ] && [ -f "$SRC_REC" ] || die "--sources and --escalations need an existing record (got '${SRC_REC}')"
  [ "$SRCMODE" = 1 ] && PARTY=1
  # A LANE ROUND'S RECORD IS READ WITH ITS ROUND-1 RECORD, AFTER IT (BL-716). Lane remediators close
  # round-1 escalations in `<stem>-serial-repair-p<M>.md`, so a call over either record alone reads
  # a closed escalation open, or never sees an open one. Closure is positional across the records
  # given, so the round-1 record comes first; when its lane-round sibling is on disk it must follow.
  _sb="${SRC_REC##*/}"; _sd="${SRC_REC%/*}"; [ "$_sd" = "$SRC_REC" ] && _sd="."
  case "$_sb" in
    *-serial-repair-p*.md) die "${SRC_REC} is a lane round's record; pass the round-1 record it repairs first, then this one" ;;
  esac
  _sib=""
  if _ln="$(lane_name "$_sb")"; then _sib="${_ln%%	*}-repair-p${_ln##*	}.md"; fi
  SRC_ALL="${SRC_REC}
${SRC_MORE}"
  while IFS= read -r _r; do
    [ -n "$_r" ] || continue
    [ -f "$_r" ] || die "--sources and --escalations need an existing record (got '${_r}')"
  done <<SMEOF
$SRC_MORE
SMEOF
  if [ -n "$_sib" ] && [ -f "${_sd}/${_sib}" ]; then
    _hit=0
    while IFS= read -r _r; do [ "${_r##*/}" = "$_sib" ] && _hit=1; done <<SMEOF
$SRC_MORE
SMEOF
    [ "$_hit" = 1 ] || die "${_sd}/${_sib} is the lane round's record for ${SRC_REC}, and its entries close this record's escalations; pass it after this one"
  fi
fi
[ "$SUBJMODE" = 1 ] && [ "$PASS" = party ] && [ -z "$ARTIFACT" ] && PARTY=1
if [ "$SUBJMODE" = 1 ]; then
  [ "$DOCMODE" = 0 ] || die "--subject and --document are two modes; pass one"
  GATE_ART=""
  case "$ARTIFACT" in
    "") ;;
    gate-?*) case "${ARTIFACT#gate-}" in *[!a-z0-9-]*) die "--artifact ${ARTIFACT} is not gate-<type> (lowercase, digits, hyphens)" ;; esac
             GATE_ART="$ARTIFACT" ;;
    *) die "--artifact applies with --subject only as gate-<type>, the requirements gate's failure repair; the artifact is the requirements subject" ;;
  esac
  [ -z "$APATH" ] || die "--artifact-path does not apply with --subject; the file set is the subject's"
  case "$PASS" in
    party) SUBJ_DIRNAME="requirements-party-repair"; SUBJ_RECNAME="requirements-party-repair.md" ;;
    elicitation) SUBJ_DIRNAME="requirements-elicitation-repair"; SUBJ_RECNAME="requirements-elicitation-repair.md" ;;
    ''|*[!0-9]*) die "--pass must be a pass number, party or elicitation in subject mode (got '${PASS}')" ;;
    *) SUBJ_DIRNAME="requirements-repair-p${PASS}"; SUBJ_RECNAME="requirements-repair-p${PASS}.md" ;;
  esac
  if [ -n "$GATE_ART" ]; then
    case "$PASS" in ''|*[!0-9]*) die "--artifact ${GATE_ART} names a gate repair, which needs a numeric --pass (got '${PASS}')" ;; esac
    SUBJ_DIRNAME="${GATE_ART}-repair-p${PASS}"; SUBJ_RECNAME="${GATE_ART}-repair-p${PASS}.md"
  fi
  ARTIFACT="requirements"
fi

[ "$KEEPSEC" = 0 ] || [ "$DOCMODE" = 1 ] || die "--keep-sections applies with --document only"
# Document mode may name the repair dir instead of the three flags: `.../s<N>/shards/<artifact>-repair-p<M>`.
if [ "$DOCMODE" = 1 ] && [ -n "$REPDIR" ]; then
  _rb="$(basename "${REPDIR%/}")"; _rs="$(basename "$(dirname "$(dirname "${REPDIR%/}")")")"
  case "$_rb" in *-repair-p*) ;; *) die "the repair dir ${REPDIR} is not named <artifact>-repair-p<M>; pass the shard dir the repair round was split into" ;; esac
  [ -n "$ARTIFACT" ] || ARTIFACT="${_rb%-repair-p*}"
  [ -n "$PASS" ] || PASS="${_rb##*-repair-p}"
  [ -n "$SPRINT" ] || SPRINT="$_rs"
fi
SPRINT="${SPRINT#s}"
# --escalations reads one record and no seat directory, so its --sprint is optional.
[ "$SRCMODE" = 2 ] && [ -z "$SPRINT" ] && SPRINT=0
case "$SPRINT" in ''|*[!0-9]*) die "--sprint must be a sprint number (got '${SPRINT}')" ;; esac
[ -z "$ARTIFACT" ] || ! party_name "$ARTIFACT" || PARTY=1
# Set before the mode split: the record modes read it too (one form of an operator-ruling cite is an ISO stamp).
if [ "$SRCMODE" != 0 ] || [ "$PARTMODE" = 1 ] || [ -n "$SEATROUND" ]; then
  :
else
[ "$SUBJMODE" = 1 ] || case "$PASS" in ''|*[!0-9]*) die "--pass must be a pass number (got '${PASS}')" ;; esac
case "$ARTIFACT" in ''|*/*) die "--artifact must be a bare artifact name (got '${ARTIFACT}')" ;; esac
if [ "$SUBJMODE" = 0 ]; then
  case "$ARTIFACT" in
    *-adversarial)
      _owed="${ARTIFACT%-adversarial}-repair-p${PASS}"; _given="--artifact ${ARTIFACT}"
      [ -z "$REPDIR" ] || _given="$REPDIR"
      die "the artifact '${ARTIFACT}' ends in -adversarial (given as ${_given}): the adversarial repair record carries no round word. Name the shard dir shards/${_owed}/ and the record ${_owed}.md; arm H of validate-adversarial-convergence.sh reads only that name" ;;
  esac
fi
if [ "$SUBJMODE" = 1 ]; then
  :
elif [ "$DOCMODE" = 1 ]; then
  [ -n "$DOCUMENT" ] || die "--document needs a path"
  [ -z "$APATH" ] || die "--artifact-path does not apply with --document; the file set is the repair dir's sections/"
else
  [ -n "$APATH" ] || die "--artifact-path is required; pass the path of the artifact the remediators repaired"
fi
APATH="${APATH%/}"
# shellcheck disable=SC2254
case "$SINCE" in $ISO) ;; *) die "--since must be YYYY-MM-DDTHH:MM:SSZ (got '${SINCE}')" ;; esac
# shellcheck disable=SC2254
case "$UNTIL" in $ISO) ;; *) die "--until must be YYYY-MM-DDTHH:MM:SSZ (got '${UNTIL}')" ;; esac
[ "$SINCE" \> "$UNTIL" ] && die "--since ${SINCE} is after --until ${UNTIL}; pass the repair window's start as --since and its end as --until"
command -v jq >/dev/null 2>&1 || die "jq is not on PATH; the ledger cannot be read; install jq and rerun"
# A FUTURE --until (BL-807). The window's upper bound is a time the lanes have already reported by, so
# one later than this join's own clock is an estimate used as fact. 120s of slack absorbs clock skew.
# The answer is read as the literal `true`/`false`: a jq that cannot evaluate refuses, never acquits.
# Both sides go through fromdateiso8601, so a jq whose parser applies a local DST offset applies it to
# both and the skew cancels (`now` alone is epoch seconds and would not carry it).
_fut="$(jq -n --arg u "$UNTIL" '($u | fromdateiso8601) > ((now | todateiso8601 | fromdateiso8601) + 120)' 2>/dev/null)" || _fut=""
case "$_fut" in
  false) ;;
  true) die "--until ${UNTIL} is later than this join's clock ($(date -u +%Y-%m-%dT%H:%M:%SZ)) by more than 120s: take --until from \`date -u\` after the last lane reports; a hand-chosen future time mis-scopes the window" ;;
  *) die "--until ${UNTIL} could not be compared with this join's clock (jq fromdateiso8601 did not answer); take --until from \`date -u\` after the last lane reports" ;;
esac
fi

# --- AI_DLC_ROOT ------------------------------------------------------------
# Walk UP for a marker, never count `..` hops. The canonical block, precedence bound by I75:
# override -> walk up from this script -> CLAUDE_PROJECT_DIR -> walk up from cwd -> exit 2.
# Inline on purpose: locating a shared lib is the same unsolved problem.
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
JR_SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
JR_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$JR_ROOT" ] || JR_ROOT="$(ai_dlc_resolve_root "$JR_SCRIPT_DIR" || true)"
[ -n "$JR_ROOT" ] || JR_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$JR_ROOT" ] || JR_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
[ -n "$JR_ROOT" ] || {
  echo "REFUSED: cannot resolve the project root from ${JR_SCRIPT_DIR} (no .git or" >&2
  echo "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root." >&2
  exit 2
}
# --- end AI_DLC_ROOT --------------------------------------------------------

_STATE_DIR="${SR_STATE:-_bmad-output}"
# --check-part: the state dir is the one the part path sits in, so every path below derives from it.
[ -n "$CP_STATE" ] && _STATE_DIR="$CP_STATE"
case "$_STATE_DIR" in /*) STATE="$_STATE_DIR" ;; *) STATE="${JR_ROOT}/${_STATE_DIR}" ;; esac
STATE="${STATE%/}"
# The state dir's PARENT, logical and physical, slash-terminated: an absolute citation under it
# is cut to the ledger's `<state-dir-name>/...` spelling (the token loop below). Never the root:
# a nested or absolute state dir has a parent that is not the root. `pwd` collapses the `//` a
# trailing-slash root leaves in STATE; `pwd -P` is the spelling a resolved symlink gives.
STATE_PARENT="${STATE%/*}/"; STATE_PARENT_P="$STATE_PARENT"
if _sl="$(cd "$STATE" 2>/dev/null && pwd)"; then STATE_PARENT="${_sl%/*}/"; fi
if _sp="$(cd "$STATE" 2>/dev/null && pwd -P)"; then STATE_PARENT_P="${_sp%/*}/"; fi
PA="${STATE}/planning-artifacts"
LEDGER="${PA}/.artifact-writes.jsonl"
if [ "$AGENTMODE" = 1 ]; then
  if [ -f "$LEDGER" ]; then
    [ -r "$LEDGER" ] || die "the write ledger ${LEDGER} is not readable"
    _aw="$(jq -rn --arg a "$AGENT_ID" --arg s "$SINCE" '[inputs | select(type == "object") | select(.kind == "artifact-write" and .agent_id == $a and (.path | type) == "string" and ($s == "" or .ts >= $s)) | .path] | unique | .[]' "$LEDGER" 2>/dev/null)" \
      || die "the write ledger ${LEDGER} does not parse as JSON lines"
    [ -z "$_aw" ] || printf '%s\n' "$_aw"
  fi
  echo "not covered: Bash writes, and writes outside planning-artifacts/, specs/s<N>/, gate-adjudication part files and sections-split documents"
  exit 0
fi
# --seat-round <step> --sprint <N>: the seat-record check of one sharded party round, alone. It is seat_row_check's own
# call over a synthetic cite of the step (never a `<step>-*` glob, which also matches a step prefixed `<step>-`), so
# its refusals and SKIP lines are the join's own. wait-for-deliverable.sh --complete runs it once its sharded seat
# files all deliver. The positive line is printed only when no `SEAT-ROWS: SKIP` line was.
if [ -n "$SEATROUND" ]; then
  SEAT_DIR="${STATE}/party-mode/s${SPRINT}"
  _sr_n=0
  for _sr_f in "$SEAT_DIR"/"${SEATROUND}"-*.md; do
    [ -f "$_sr_f" ] || continue
    _sr_b="${_sr_f##*/}"; _sr_b="${_sr_b%.md}"
    case "$_sr_b" in
      *-cross|*-cross-[0-9]*) _sr_b="${_sr_b%-cross*}" ;;
      *-[0-9]*) case "${_sr_b##*-}" in *[!0-9]*) continue ;; esac; _sr_b="${_sr_b%-*}" ;;
      *) continue ;;
    esac
    case "${_sr_b#"${SEATROUND}"-}" in ''|*-*) continue ;; esac
    _sr_n=$((_sr_n + 1))
  done
  [ "$_sr_n" -gt 0 ] || { echo "SEAT-ROWS: SKIP no-sharded-seats ${SEATROUND} -- ${SEAT_DIR} holds no sharded seat file of that step (an unsharded round has no per-seat spawn row)"; exit 0; }
  _sr_o="$(mktemp "${TMPDIR:-/tmp}/join-seatround.XXXXXX")" || die "mktemp failed; the seat round cannot be checked"
  seat_row_check "$SEAT_DIR" "${SEATROUND}-x-1.md" > "$_sr_o"
  cat "$_sr_o"
  _sr_k=1; grep -qF 'SEAT-ROWS: SKIP' "$_sr_o" && _sr_k=0
  rm -f "$_sr_o"
  [ "$refuse_n" -eq 0 ] || exit 2
  [ "$_sr_k" = 0 ] || echo "SEAT-ROUND: ${SEATROUND} ${_sr_n} seat(s) joined to rows"
  exit 0
fi

# --- THE CONTENT SEAL ON A RECORD (BL-530). `--sources` and `--escalations` read one joined record,
# which is in the sealed set: this join's own write leaves a program row, and the serial remediator's
# Edit append fires the recorder, whose newer row is the one compared. A record whose bytes differ
# from its newest seal row -- a python3 rewrite, a `sed -i`, a Bash append -- is REFUSED here, at mode
# entry, before any body reads it, naming that row's writer. A record with no seal row is not
# compared. `content-seal.sh`, beside this script, owns the set and the comparison. A tree with NO
# state dir has no ledger and so no seal row: it is not compared, exactly as before seals existed,
# because the library refuses a missing state dir (exit 2) and that would refuse correct input.
SEAL="${JR_SCRIPT_DIR}/content-seal.sh"
if [ "$SRCMODE" != 0 ] && [ -d "$STATE" ]; then
  if [ -f "$SEAL" ]; then
    while IFS= read -r _r; do
      [ -n "$_r" ] || continue
      _seal_out="$(bash "$SEAL" --check "$STATE" "$_r" 2>&1)"; _seal_rc=$?
      case "$_seal_rc" in
        0) ;;
        1) die "$_seal_out" ;;
        *) die "the content-seal check over ${LEDGER} did not run (exit ${_seal_rc}): $(printf '%s\n' "$_seal_out" | head -1)" ;;
      esac
    done <<SLEOF
$SRC_ALL
SLEOF
  elif [ -f "$LEDGER" ] && grep -qE '"actor":[[:space:]]*"(agent|session)"' "$LEDGER"; then
    die "${LEDGER} carries content-seal rows but ${SEAL} is absent, so the record's bytes cannot be compared with its seal; reinstall ai-dlc"
  fi
fi

SEAT_DIR="${STATE}/party-mode/s${SPRINT}"
# THE SPEC IS NOT STALE AGAINST ITS MEMLOG (BL-560, BL-546). A SPEC part appends a `(decision)` entry
# to the spec's `.memlog.md` and re-derives `SPEC.md` whole from it, then appends one
# `- (event) Render <pass>: re-derived from memlog through <last decision>` line; a change applied with
# Edit is recorded `(event) Hand-edit`, never Render (requirements.md, "The SPEC is repaired through its
# own render path"). A `(decision)` entry AFTER the last such Render line is a SPEC that does not carry
# its own decisions, and the adversary and the gate would read it. Refused here, so the stale state
# cannot pass the join that hands the subject on.
# AN ORDER TEST, NEVER A DATE TEST. Memlog entries carry no timestamp (memlog.py writes the frontmatter
# `updated` only), so "dated after the last render" is unimplementable; line order is the record.
# THE KEY IS THE FULL PHRASE `re-derived from memlog through` ON AN `(event) Render` LINE. The reference
# consumer carries exactly one `(event) Render` line across 19 memlogs, and it is the disclosure of a
# hand edit ("loaded instructions only and ran no renderer ... applied to SPEC.md by hand"): a key on
# the word Render alone acquits the very case this arm exists for. The tag grammar is the producer
# grammar validate-spec-join.sh reads at its `(capability)` predicate: an optional qualifier after the
# type word is legal.
# A MEMLOG WITH NO SUCH LINE IS SKIPPED, VISIBLY. Measured over the reference consumer 19 committed
# memlogs: 0 carry the phrase, so all 19 SKIP and 0 fire; the unskipped form (every decision is after a
# render that never happened) fires on 18 of 19. So the firing arm has NO corpus instance; its receipt
# is the seeded self-probe below and the fixture, never this zero. A memlog joins this arm from its
# first phrased Render line onward. A piecemeal Edit to SPEC.md followed by a phrased Render line is
# spec_write_check's (a Render line no dispatch's SPEC.md Write accounts for, since the memlog's last
# commit); its known gaps and false-positive set are stated beside it.
# WHERE: --sources and --escalations judge a record for staleness ONLY when it cites `specs/s<N>/` (it repaired the
# SPEC; spec_write_check judges every record of the sprint), and then resolve the sprint memlog from --sprint, `specs/s<N>/*/.memlog.md`,
# exactly one (requirements.md: the kernel is exactly one match); none or several SKIP. A refusal here
# still prints the record's ESCALATED: lines and count before its exit, as every record_tail refusal does
# (only SPEC-RENDER: is withheld). Those modes run
# AFTER the serial remediator appends, which is the case BL-560 was filed on. --subject reads it only
# when the split gave the SPEC a part (SUBJ_SET carries its memlog), the part-remediator shape.
# --sources ON A RECORD THAT IS NOT A PARTY REPAIR (BL-561). The seat dir's existence says only that
# a party round ran this sprint, never that THIS record applies one, so a non-party record resolved
# against it and read as 138 refused sources (graph s319 elicitation repair). Keyed on token SHAPE:
# every source token a non-party record carries names a part, `<N>.md` or `cross[-<N>].md`, and no
# seat file is named so (`<step>-<seat>-<ordinal>.md`). A record carrying at least one token, every
# one part-shaped, is refused with ONE line naming --escalations, before any token is resolved.
# FALSE-POSITIVE SET, MEASURED with this join over the 60 graph s317-s319 repair and fold records in
# sprints that have a party-mode dir: 0 of 9 party records refused, and no party token or seat file
# in that corpus is part-shaped. THE NARROWING: a record with NO token was keyed too, and that
# refused s317/architecture-spine-party-repair-p1.md, a party record written before the source rule
# (192 entries, 0 source: lines) -- one line naming --escalations, the wrong remedy for it, where the
# NOSOURCE arm below already refuses each entry by name. So a token-less record falls through to
# NOSOURCE. RECALL, STATED: three older elicitation records cite their own `<artifact>-elicitation.md`
# (s317/s318 architecture, carry-over-evaluation and stories elicitation repairs), which is neither
# shape; they are still refused, by NOFILE, but without the --escalations remedy. A record mixing a
# seat token with a part token is not refused here either: its part tokens refuse as NOFILE.
src_kind() {  # <record> -> "PARTY", "PART" or "NONE" from its source: tokens, outside fences
  awk '
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    /^[[:space:]-]*[*_`]*source[*_`]*:/ {
      v = $0; sub(/^[^:]*:/, "", v)
      while (match(v, /[A-Za-z0-9_.\/-]+[.]md#[A-Za-z0-9][A-Za-z0-9.-]*/)) {
        t = substr(v, RSTART, RLENGTH); v = substr(v, RSTART + RLENGTH)
        t = substr(t, 1, index(t, "#") - 1); sub(/.*\//, "", t)
        if (t ~ /^([0-9]+|cross(-[0-9]+)?)[.]md$/) np++; else ns++
      }
    }
    END { print (ns ? "PARTY" : (np ? "PART" : "NONE")) }' "$1"
}
# part_cites <part> -> the ledger-spelled tokens its `edit:` lines cite, one per line. Defined here,
# above the --check-part exit, because that mode's ledger-citation arm calls it too.
# A run of slashes in a cited token is squeezed to one before the strip below: a TMPDIR ending in
# `/` spells every path under it `T//x`, while STATE_PARENT comes from `pwd`, which collapses it,
# so the literal prefix strip never matched and an absolute citation under the root refused.
# AN ESCALATED ENTRY CITES NOTHING. Its `edit:` names the file the fix lies in (remediator.md pins
# that form), which is the serial remediator's to edit after the join, never this shard's: counted
# as a citation it read as a second shard claiming a sibling's file (DOUBLE) or as a claimed edit
# with no write (UNWRITTEN). So tokens are buffered per heading and dropped when the entry under it
# is dispositioned escalated. Measured over graph's s317/s318 shard parts: 15 of 66 escalated
# entries carry a path on `edit:`.
# A NO-EDIT `edit:` LINE CITES NOTHING: `n/a (... part 01.md's edits)` names no write, so its tokens are
# not claimed edits. The test is checks_field's own noedit(val()) (CF_NOEDIT_AWK); the tokens are still
# cut from the RAW line, so case and `_` in a cited path survive.
part_cites() {
  local _toks _t
  _toks="$(awk -v DK="$DISP_KEY_ERE" "$CF_NOEDIT_AWK"'
    function emit(   i) { if (disp !~ /^escalat/) for (i = 1; i <= nt; i++) print tk[i]; nt = 0; disp = "" }
    /^#+[ \t]/ { emit(); next }
    $0 ~ DK {
      disp = tolower($0); sub(/^[^:]*:/, "", disp); gsub(/[*_`]/, "", disp); sub(/^[ \t]+/, "", disp); next }
    /^[[:space:]-]*[*_`]*edit[*_`]*:/ {
      if (noedit(val())) next
      line = $0; sub(/^[^:]*:/, "", line)
      while (match(line, /[A-Za-z0-9_.\/-]+[.](md|json|jsonl|yaml|yml|txt|csv)/)) {
        tok = substr(line, RSTART, RLENGTH); gsub(/\/\/+/, "/", tok); tk[++nt] = tok
        line = substr(line, RSTART + RLENGTH)
      }
    }
    END { emit() }' "$1" | sort -u)"
  while IFS= read -r _t; do
    [ -n "$_t" ] || continue
    _t="${_t#"$STATE_PARENT"}"; _t="${_t#"$STATE_PARENT_P"}"
    # Subject mode: a part may cite the root-relative spelling `.subject` records; the ledger spells
    # the state dir by its basename.
    [ "$SUBJMODE" = 1 ] && case "$_t" in "${SREL}"/*) _t="${STATE_NAME}/${_t#"${SREL}"/}" ;; esac
    printf '%s\n' "$_t"
  done <<PCEOF
$_toks
PCEOF
}
# --check-part <part>: the join's own entry contract, parts mode, over ONE part before its remediator
# returns -- the same probe, classifier and refusal text the join applies, so a finding the join
# would refuse is refused here first, while the remediator can still fix it. Three more arms read the
# part's own tree (the header's --check-part paragraph): its party sources, its edit: tokens against
# the write ledger, and last the seat checks over the seats it cites (WARN form, clean parts only). No seal. A skipped arm prints one NOTE: line and never refuses.
if [ "$PARTMODE" = 1 ]; then
  contract_probe
  contract_refusals 0 "$(contract_check 0 "$CHKPART")"
  rf_load
  CF_DEFER=1
  [ -n "$CP_STATE" ] && [ ! -f "${_cpd}/sections/.manifest" ] && [ ! -f "${_cpd}/.subject" ] && ! lane_copies_kept "$_cpd" && CF_DEFER=0
  part_fields "$CHKPART" "$CP_PATH"
# CHECK-PART-MARK v1
  _cpb="${CP_PATH##*/}"
  if [ "$PARTY" = 1 ]; then
    if [ -d "$SEAT_DIR" ]; then
      src_probe
      src_refusals "$(src_check "$SEAT_DIR" "$CHKPART")"
    else
      echo "NOTE: ${_cpb} is a party repair part but ${SEAT_DIR} does not exist; its sources were not resolved (the join refuses a party repair with no seat files)"
    fi
  fi
  if [ -z "$CP_STATE" ]; then
    echo "NOTE: ${CP_PATH} is not under <state>/planning-artifacts/s<N>/shards/<dir>/; the party-source and ledger-citation arms were not run"
  elif [ ! -f "$LEDGER" ]; then
    echo "NOTE: no write ledger at ${LEDGER}; the edit: citations of ${_cpb} were not resolved"
  elif ! command -v jq >/dev/null 2>&1; then
    echo "NOTE: jq is not on PATH; the edit: citations of ${_cpb} were not resolved against ${LEDGER}"
  else
    _cpt="$(part_cites "$CHKPART")"
    if [ -n "$_cpt" ]; then
      if _cpl="$(jq -rn '[inputs | select(type == "object") | select(.kind == "artifact-write") | select((.agent_id // "") != "") | select((.path | type) == "string") | .path] | unique | .[]' "$LEDGER" 2>/dev/null)"; then
        # The coverage join's rule (equal, or the token a `/`-suffix of the path), and its mirror (the
        # path a `/`-suffix of the token), so a spelling the join converts first is never refused here.
        _cpu="$({ printf '%s\n' "$_cpl" | sed '/^$/d; s/^/W\t/'; printf '%s\n' "$_cpt" | sed '/^$/d; s/^/C\t/'; } | awk -F'\t' '
          $1 == "W" { P[++np] = $2; next }
          { t = $2; for (i = 1; i <= np; i++) { p = P[i]
              if (p == t || (length(p) > length(t) && substr(p, length(p) - length(t)) == "/" t) \
                 || (length(t) > length(p) && substr(t, length(t) - length(p)) == "/" p)) next }
            print t }')"
        while IFS= read -r _t; do
          [ -n "$_t" ] || continue
          refuse "${_cpb} cites ${_t} on an edit: line, and no row of the write ledger ${LEDGER} names that file, by any agent at any time; the join refuses the same token as UNWRITTEN. Every <name>.md/.json/.jsonl/.yaml/.yml/.txt/.csv token on an edit: line is read as a file this part edited, a note's prose included: cite only files written with Edit, Write or MultiEdit, and move any other file name off the edit: line"
        done <<CPUEOF
$_cpu
CPUEOF
      else
        echo "NOTE: the write ledger ${LEDGER} does not parse as JSON lines; the edit: citations of ${_cpb} were not resolved (the join refuses that ledger)"
      fi
    fi
  fi
  # THE SEAT BELT: the seat checks the join and --sources run, in WARN form (seat_refuse): a finding here is
  # printed `WARN: the join will refuse: ...` and never refuses the part. Deliberate, not an oversight to upgrade:
  # they judge whole rounds and other agents' seat files, and the part's only clearing edit is deleting its
  # source: citation (cited is built from source: lines alone; seat_row_check returns early with nothing cited),
  # which also silences the join. The join and --sources still refuse the same text. The belt only WARNs and its
  # probe can hdie (exit 4, no verdict), so it runs LAST and only on an otherwise clean part: every real refusal
  # arm above reports first, in one call. Called directly, never inside $( ).
  if [ "$PARTY" = 1 ] && [ -d "$SEAT_DIR" ]; then
    if [ "$refuse_n" -eq 0 ]; then
      SEAT_IN_PART=1
      seat_complete_check "$SEAT_DIR" "$CHKPART"
    fi
  fi
  printf '%s' "$GAP_LINES"
  [ "$refuse_n" -eq 0 ] || exit 2
  echo "CHECK-PART: ${CP_PATH} -- the join's entry contract, the disposition/edit/derivation repair fields and the check fields (advisor:, derivations:) hold; the cross-part arms (DOUBLE, coverage, the window) are the join's"
  exit 0
fi
if [ "$SRCMODE" != 0 ]; then
  set --
  while IFS= read -r _r; do [ -n "$_r" ] && set -- "$@" "$_r"; done <<SAEOF
$SRC_ALL
SAEOF
fi
if [ "$SRCMODE" = 1 ]; then
  [ -d "$SEAT_DIR" ] || die "no seat files at ${SEAT_DIR}; a party repair's sources resolve there"
  [ "$(src_kind "$SRC_REC")" = PART ] \
    && die "${SRC_REC} names only part tokens (<N>.md, cross-<N>.md) in its source: lines, so it is not a party repair; its escalations are read with --escalations ${SRC_REC} --sprint ${SPRINT}"
  src_probe
  src_refusals "$(src_check "$SEAT_DIR" "$@")"
  seat_complete_check "$SEAT_DIR" "$@"
  [ "$SRC_E" -gt 0 ] || refuse "${SRC_REC} carries no entry with a 'disposition:' line; nothing is attributed"
  record_tail "$@"
fi
# --escalations: the same contract and closure over a record with NO seat files -- an adversarial,
# elicitation or gate repair after its serial pass appended -- where --sources refuses for want of a
# party-mode/s<N> directory. Open escalations are reported, never a refusal.
if [ "$SRCMODE" = 2 ]; then
  n_disp="$(grep -c -E -e "$DISP_KEY_ERE" "$SRC_REC")" || n_disp=0
  [ "$n_disp" -gt 0 ] || die "${SRC_REC} carries no entry with a 'disposition:' line; no escalation can be read"
  record_tail "$@"
fi

SHARD_DIR="${PA}/s${SPRINT}/shards/${ARTIFACT}-repair-p${PASS}"
OUT="${PA}/s${SPRINT}/${ARTIFACT}-repair-p${PASS}.md"
if [ "$SUBJMODE" = 1 ]; then
  SHARD_DIR="${PA}/s${SPRINT}/shards/${SUBJ_DIRNAME}"
  OUT="${PA}/s${SPRINT}/${SUBJ_RECNAME}"
fi
# The shards root in the LEDGER's spelling: the hook writes `<basename of the state dir>/...`
# (its STATE_DIR_NAME), so this is derived the same way.
SHARD_REL="${_STATE_DIR##*/}/planning-artifacts/s${SPRINT}/shards"
# The round machinery root beside it (dispatcher briefs, `<round>.return`), dropped with shards/ in files mode.
ROUNDS_REL="${SHARD_REL%/shards}/rounds"
MANIFEST="${SHARD_DIR}/sections/.manifest"
# THE PER-ROUND COMMIT. Round M joins only when round M-1's accepted repair record is committed: one commit per
# round, so a later round's diff is its own. A missing previous record, a tree with no repository and a path the
# repository ignores are not judged (git reports nothing for them).
case "$PASS" in
  [2-9]|[1-9][0-9]*)
    case "$PASS" in *[!0-9]*) ;; *)
      _pr="${OUT%-p${PASS}.md}-p$((PASS - 1)).md"
      if [ "$_pr" != "$OUT" ] && [ -f "$_pr" ]; then
        _ea=SKIP
        ai_dlc_era_open "${PA}/s${SPRINT}" "${ARTIFACT}" "$((PASS - 1))" && _ea=OWED
        [ "$_ea" = OWED ] || echo "ROUND-COMMIT: SKIP pre-era ${ARTIFACT}" >&2
        _pd=""
        [ "$_ea" != OWED ] || _pd="$(unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR; git -C "$(dirname "$_pr")" status --porcelain --untracked-files=all -- "$_pr" 2>/dev/null)"
        [ -z "$_pd" ] || refuse "round ${PASS} cannot join: round $((PASS - 1))'s accepted repair record ${_pr##*/} is uncommitted (${_pd}); commit the round first (one commit per round)"
      fi ;;
    esac ;;
esac
phys() { # <path> -> physical absolute path of an existing file or dir, rc 1 if its parent is gone
  local d b
  if [ -d "$1" ]; then (cd "$1" 2>/dev/null && pwd -P); return; fi
  d="$(cd "$(dirname "$1")" 2>/dev/null && pwd -P)" || return 1
  b="$(basename "$1")"; printf '%s/%s\n' "$d" "$b"
}
# root_rel <physical abs path> -> the path relative to the PHYSICAL project root, or as given when it
# lies outside it. The record's `- artifact:` line and the ledger spelling below share it.
root_rel() {
  local r
  r="$(cd "$JR_ROOT" 2>/dev/null && pwd -P)" || r=""
  if [ -n "$r" ]; then case "$1" in "$r"/*) printf '%s\n' "${1#"$r"/}"; return 0 ;; esac; fi
  printf '%s\n' "$1"
}
# ledger_rel <physical abs path> -> the write ledger's spelling of that file: `<state-dir-name>/...`
# inside the state dir, else root_rel. The recorder's manifest arm in
# `ai-dlc-gate-remediation-guard.sh` (manifest_doc_rel) spells a sections document by the same rule.
ledger_rel() {
  local s
  s="$(cd "$STATE" 2>/dev/null && pwd -P)" || s=""
  if [ -n "$s" ]; then case "$1" in "$s"/*) printf '%s/%s\n' "${STATE##*/}" "${1#"$s"/}"; return 0 ;; esac; fi
  root_rel "$1"
}
SUBJ_SET=""; SUBJ_SECTIONED=""; SUBJ_OUTSIDE=""
if [ "$SUBJMODE" = 1 ]; then
  SUBJ_REC="${SHARD_DIR}/.subject"
  if [ -n "$REPDIR" ]; then
    _rd="$(phys "$REPDIR")" || die "the repair dir ${REPDIR} does not exist; pass the shard dir the repair round was split into"
    _sd="$(phys "$SHARD_DIR")" || die "the repair dir ${SHARD_DIR} does not exist; check --sprint, --artifact and --pass name the round that was split"
    [ "$_rd" = "$_sd" ] || die "the repair dir ${REPDIR} is not ${SHARD_DIR}, the one --subject/--pass name"
  fi
  [ -f "$SUBJ_REC" ] || die "no subject split record at ${SUBJ_REC}; run partition-subject.sh --split ${SPRINT} ${SHARD_DIR} before dispatching the remediators"
  PSUBJ="${JR_SCRIPT_DIR}/partition-subject.sh"
  [ -f "$PSUBJ" ] || die "partition-subject.sh is not beside this script (${PSUBJ}); reinstall ai-dlc"
  _srm="$(awk -F'\t' '$1 == "manifest" { print $2; exit }' "$SUBJ_REC")"
  # partition-subject.sh records every path ROOT-relative (`<state dir relative to the root>/...`),
  # computed exactly as below; the ledger spells the same paths from the state dir's BASENAME. The
  # two differ for a nested state dir, so the recorded spelling is compared as recorded and every
  # path that meets the ledger is converted once, by to_ledger.
  _rootp="$(cd "$JR_ROOT" 2>/dev/null && pwd -P)" || die "the project root ${JR_ROOT} does not exist; set AI_DLC_PROJECT_ROOT to the repo root"
  case "$_STATE_DIR" in
    /*) _sdp="$(cd "$_STATE_DIR" 2>/dev/null && pwd -P)" || die "the state dir ${_STATE_DIR} does not exist"
        case "$_sdp" in "$_rootp"/*) SREL="${_sdp#"$_rootp"/}" ;; *) die "the state dir ${_STATE_DIR} is not under the project root ${_rootp}" ;; esac ;;
    *) SREL="${_STATE_DIR%/}" ;;
  esac
  STATE_NAME="${STATE##*/}"
  to_ledger() { awk -v p="${SREL}/" -v n="${STATE_NAME}/" 'index($0, p) == 1 { print n substr($0, length(p) + 1); next } { print }'; }
  _want_mf="${SREL}/planning-artifacts/s${SPRINT}/requirements-subject.md"
  [ "$_srm" = "$_want_mf" ] || die "${SUBJ_REC} was split against ${_srm:-no manifest}, not sprint ${SPRINT}'s subject manifest ${_want_mf}"
  [ -f "${JR_ROOT}/${_srm}" ] || die "the subject manifest ${JR_ROOT}/${_srm} is gone"
  SUBJ_MF_BASE="$(awk '/REQUIREMENTS_SUBJECT v1/ { inb = 1; next } inb && /^base: / { print $2; exit }' "${JR_ROOT}/${_srm}")"
  [ "$(awk -F'\t' '$1 == "base" { print $2; exit }' "$SUBJ_REC")" = "$SUBJ_MF_BASE" ] \
    || die "${SUBJ_REC} was split under a base other than the manifest's (${SUBJ_MF_BASE:-none}); the base is read, never re-chosen"
  if [ -n "$SUBJ_BASE" ]; then
    _bf="$(git -C "$JR_ROOT" rev-parse --verify --quiet "${SUBJ_BASE}^{commit}" 2>/dev/null)" || _bf=""
    [ -n "$_bf" ] && [ "$_bf" = "$SUBJ_MF_BASE" ] || die "--base ${SUBJ_BASE} is not the subject manifest's base ${SUBJ_MF_BASE}"
  fi
  # The file set, in the ledger's spelling: section copies, the subject files with a WHOLE-FILE
  # part, and the spec's .memlog.md beside its SPEC.md when the SPEC has a part.
  SUBJ_SET="$(awk -F'\t' '
    $1 == "part" && $7 != "-" { print $7 }
    $1 == "part" && $7 == "-" { print $4; if ($3 == "SPEC") { m = $4; sub(/SPEC\.md$/, ".memlog.md", m); print m } }' "$SUBJ_REC" | to_ledger | awk '!seen[$0]++')"
  SUBJ_SECTIONED="$(awk -F'\t' '$1 == "part" && $7 != "-" { print $4 }' "$SUBJ_REC" | to_ledger | awk '!seen[$0]++')"
  # A subject file with no part at all: unchanged since the base, so nobody owns a write to it.
  SUBJ_OUTSIDE="$(awk 'FILENAME == ARGV[1] { split($0, c, "\t"); if (c[1] == "part") h[c[4]] = 1; next }
    /REQUIREMENTS_SUBJECT v1/ { inb = 1; next } /REQUIREMENTS_SUBJECT_END/ { inb = 0 }
    inb && /^file: / && !($3 in h) { print $3 }' "$SUBJ_REC" "${JR_ROOT}/${_srm}" | to_ledger)"
  [ -n "$SUBJ_SET" ] || die "${SUBJ_REC} lists no part; run partition-subject.sh --split ${SPRINT} ${SHARD_DIR} again before dispatching the remediators"
  APATH="${STATE_NAME}"
elif [ "$DOCMODE" = 1 ]; then
  # The section copies are the file set, in the ledger's spelling.
  APATH="${SHARD_REL}/${ARTIFACT}-repair-p${PASS}/sections"
  PARTITION="${JR_SCRIPT_DIR}/partition-document.sh"
  [ -f "$PARTITION" ] || die "partition-document.sh is not beside this script (${PARTITION}); reinstall ai-dlc"
  [ -f "$MANIFEST" ] || die "no split manifest at ${MANIFEST}; run partition-document.sh --split <doc> ${SHARD_DIR} before dispatching the section remediators"
  case "$DOCUMENT" in /*) ;; *) DOCUMENT="${JR_ROOT}/${DOCUMENT}" ;; esac
  [ -f "$DOCUMENT" ] || die "--document ${DOCUMENT} is not a file; pass the document partition-document.sh --split was given"
  DOC_ABS="$(phys "$DOCUMENT")" || die "cannot resolve --document ${DOCUMENT}"
  MF_DOC="$(awk -F'\t' '$1 == "document" { print $2; exit }' "$MANIFEST")"
  [ "$DOC_ABS" = "$MF_DOC" ] || die "--document ${DOC_ABS} is not the document ${MANIFEST} was split from (${MF_DOC:-none recorded})"
  if [ -n "$REPDIR" ]; then
    _rd="$(phys "$REPDIR")" || die "the repair dir ${REPDIR} does not exist; pass the shard dir the repair round was split into"
    _sd="$(phys "$SHARD_DIR")" || die "the repair dir ${SHARD_DIR} does not exist; check --sprint, --artifact and --pass name the round that was split"
    [ "$_rd" = "$_sd" ] || die "the repair dir ${REPDIR} is not ${SHARD_DIR}, the one --sprint/--artifact/--pass name"
  fi
else
  [ -e "$MANIFEST" ] && die "${SHARD_DIR} was split by section (${MANIFEST}); join it with --document, or its document is never assembled"
  # THE SECTION-LANE JOIN (header): the lane round of a --keep-sections round, whose file set is round one's kept copies.
  if [ "${ARTIFACT%-serial}" != "$ARTIFACT" ]; then
    _r1="${ARTIFACT%-serial}-repair-p${PASS}"
    if [ "$APATH" = "${SHARD_REL}/${_r1}/sections" ]; then
      LSEC=1; LSEC_DIR="${PA}/s${SPRINT}/shards/${_r1}"
      PARTITION="${JR_SCRIPT_DIR}/partition-document.sh"
      [ -f "$PARTITION" ] || die "partition-document.sh is not beside this script (${PARTITION}); reinstall ai-dlc"
      DERIVV="${JR_SCRIPT_DIR}/validate-artifact-derivations.sh"
      [ -f "$DERIVV" ] || die "validate-artifact-derivations.sh is not beside this script (${DERIVV}), so no lane's derivation can be replayed; reinstall ai-dlc"
      [ -f "${LSEC_DIR}/sections/.manifest" ] || die "no split manifest at ${LSEC_DIR}/sections/.manifest; --artifact-path ${APATH} names the section copies of round ${_r1}, which only its own join (--document <doc> --keep-sections) keeps"
    else
      for _f in "${PA}/s${SPRINT}/shards/${_r1}/sections"/[0-9]*.md; do
        [ -f "$_f" ] || continue
        case "${_f##*/}" in *[!0-9]*.md) continue ;; esac
        die "round ${_r1} kept its section copies (${_f}) for this lane round, and a join under ${APATH} would never write them into the document; run it again with --artifact-path ${SHARD_REL}/${_r1}/sections"
      done
    fi
  fi
fi

rf_load

# --- the parts. A glob that matches nothing is a refusal, never a join of zero parts.
PARTS=""
for p in "$SHARD_DIR"/*.md; do
  [ -f "$p" ] || continue
  PARTS="${PARTS}${p}
"
done
PARTS="$(printf '%s' "$PARTS" | sort)"
[ -n "$PARTS" ] || die "no shard records at ${SHARD_DIR}/*.md; check --sprint, --artifact and --pass name the round the remediators wrote to"

# --- THE CONTENT SEAL (BL-530): a part record or section copy amended after its last sealed write is
# refused. `content-seal.sh`, beside this script, owns the sealed set, the row and the comparison; this
# site hands it every `*.md` under the repair dir (the parts and, in document and subject mode, the
# section copies the assembler reads). Seal rows are `kind: "content-seal"` and are read there with no
# agent_id filter; a section-lane join hands it round one's kept copies too. Every ledger read below keys on `kind == "artifact-write"`, so neither sees the
# other's rows. A file with no seal row is not compared. The joined record this program writes is
# sealed too, and compared where it is read: `--sources` and `--escalations`, at mode entry above.
if [ -f "$SEAL" ]; then
  _seal_out="$(find "$SHARD_DIR" ${LSEC_DIR:+"$LSEC_DIR/sections"} -type f -name '*.md' | LC_ALL=C sort | bash "$SEAL" --check "$STATE" - 2>&1)"; _seal_rc=$?
  case "$_seal_rc" in
    0) ;;
    1) while IFS= read -r _sl; do [ -n "$_sl" ] && refuse "$_sl"; done <<SEALEOF
$_seal_out
SEALEOF
       ;;
    *) die "the content-seal check over ${LEDGER} did not run (exit ${_seal_rc}): $(printf '%s\n' "$_seal_out" | head -1)" ;;
  esac
elif [ -f "$LEDGER" ] && grep -qE '"actor":[[:space:]]*"(agent|session)"' "$LEDGER"; then
  # A TOOL seal row (only seal rows carry `actor`); a program row alone is record-only.
  die "${LEDGER} carries content-seal rows but ${SEAL} is absent, so no part's bytes can be compared with its seal; reinstall ai-dlc"
fi

# --- the ledger: per-file distinct writers inside the window, under the artifact path.
[ -f "$LEDGER" ] || die "no write ledger at ${LEDGER}; disjointness cannot be proven"
_jdoc="$DOCMODE"; [ "$SUBJMODE$LSEC" = 00 ] || _jdoc=1
ROWS="$(jq -rn --arg since "$SINCE" --arg until "$UNTIL" --arg ap "$APATH" --arg sh "$SHARD_REL" --arg rd "$ROUNDS_REL" --arg doc "$_jdoc" '
  [inputs | select(type == "object") | select(.kind == "artifact-write")
   | select((.agent_id // "") != "") | select((.ts | type) == "string")
   | select(.ts >= $since and .ts <= $until)
   | select(.path == $ap or (.path | startswith($ap + "/")))
   | select($doc == "1" or ((.path | startswith($sh + "/") or startswith($rd + "/")) | not))
   | [.path, .agent_id]] | unique | .[] | @tsv' "$LEDGER" 2>/dev/null)" \
  || die "the write ledger ${LEDGER} does not parse as JSON lines"
if [ "$SUBJMODE" = 1 ]; then
  # Keep the subject's file set; name every in-place write to a sectioned or part-less subject
  # file; drop everything else (the parts themselves, other agents' unrelated writes).
  _subjf="$(mktemp "${TMPDIR:-/tmp}/join-subject.XXXXXX")" || hdie "mktemp failed"
  { printf '%s\n' "$SUBJ_SET" | sed 's/^/K\t/'
    printf '%s\n' "$SUBJ_SECTIONED" | sed '/^$/d; s/^/S\t/'
    printf '%s\n' "$SUBJ_OUTSIDE" | sed '/^$/d; s/^/O\t/'; } > "$_subjf"
  _bad="$(printf '%s\n' "$ROWS" | awk -F'\t' -v sf="$_subjf" '
    BEGIN { while ((getline l < sf) > 0) { split(l, a, "\t"); C[a[2]] = a[1] } }
    NF >= 2 && C[$1] == "S" { print "S\t" $1 "\t" $2 }
    NF >= 2 && C[$1] == "O" { print "O\t" $1 "\t" $2 }')"
  ROWS="$(printf '%s\n' "$ROWS" | awk -F'\t' -v sf="$_subjf" '
    BEGIN { while ((getline l < sf) > 0) { split(l, a, "\t"); C[a[2]] = a[1] } }
    NF >= 2 && C[$1] == "K"')"
  rm -f "$_subjf"
  if [ -n "$_bad" ]; then
    while IFS='	' read -r _k _p _a; do
      case "$_k" in
        S) refuse "${_p} was written IN PLACE by ${_a}, but the split sectioned it: its parts edit section copies, and an in-place write is a write to text outside every in-scope part (the serial remediator edits it AFTER the join)" ;;
        O) refuse "${_p} has no part in this split (unchanged since the base) and was written in the window by ${_a}; no shard owns it" ;;
      esac
    done <<BADEOF
$_bad
BADEOF
  fi
fi

# resolve_cites <ledger paths> <tokens> -> the written file each token names (equal, or a `/`-suffix
# of exactly one), the coverage join's own rule below; a token naming none or several prints nothing.
resolve_cites() {
  { printf '%s\n' "$1" | sed '/^$/d; s/^/W\t/'; printf '%s\n' "$2" | sed '/^$/d; s/^/C\t/'; } | awk -F'\t' '
    $1 == "W" { if (!($2 in s)) { s[$2] = 1; P[++np] = $2 }; next }
    { n = 0; for (i = 1; i <= np; i++) { p = P[i]
        if (p == $2 || (length(p) > length($2) && substr(p, length(p) - length($2)) == "/" $2)) { n++; h = p } }
      if (n == 1) print h }' | sort -u
}

# --- THE ROUTE FILE (BL-716; the header's arm 4d). fp_norm_key <key> -> the key with its shard ordinal
# read numerically and a path-qualified file part KEPT with its directory, so `01.md#F-1` and `1.md#F-1` are one key and `a/1.md#F-1`
# and `b/1.md#F-1` are two. fp_check <file> validates the lead's
# `<shard dir>/.findings-partition` and refuses (nothing is written yet) on any malformed line; on a clean
# file FP_ROWS holds one `R<TAB><key><TAB><files>` row per line and FP_N their count.
fp_norm_key() {
  local f="${1%%#*}" b nb d=""
  case "$f" in */*) d="${f%/*}/" ;; esac
  f="${f##*/}"; b="${f%.md}"
  case "$b" in ''|*[!0-9]*) printf '%s' "${d}${f}#${1#*#}"; return 0 ;; esac
  nb="$b"; while [ "${nb#0}" != "$nb" ] && [ "${#nb}" -gt 1 ]; do nb="${nb#0}"; done
  printf '%s' "${d}${nb}.md#${1#*#}"
}
fp_check() {
  local f="$1" line n=0 t key rest files kf ki b nk seen="" bad tb=$'\t' nl=$'\n'
  FP_ROWS=""; FP_N=0
  IFS= read -r line < "$f" || :
  if [ "$line" != "# findings-partition v1" ]; then
    refuse "${f}: line 1 is not exactly '# findings-partition v1'; a malformed route file is never dealt from: fix it, or delete it and brief those findings to the writer by hand"
    return 0
  fi
  while IFS= read -r line || [ -n "$line" ]; do
    n=$((n + 1)); [ "$n" -gt 1 ] || continue
    t="${line//[^$tb]/}"
    if [ "${#t}" != 2 ]; then refuse "${f}:${n}: a route line is exactly three TAB-separated fields: serial, key, files"; continue; fi
    rest="${line#*$tb}"; key="${rest%%$tb*}"; files="${rest#*$tb}"; bad=""
    [ "${line%%$tb*}" = serial ] || bad="the first field is not 'serial'"
    kf="${key%%#*}"; ki="${key#*#}"; b="${kf##*/}"; b="${b%.md}"
    case "${kf%/*}" in *[!A-Za-z0-9._/-]*|*..*) bad="the key '${key}' has a directory part outside [A-Za-z0-9._/-] or holding '..'" ;; esac
    case "$kf" in *.md) ;; *) bad="the key '${key}' is not <shard file>.md#<id>" ;; esac
    case "$b" in ''|[!A-Za-z0-9]*|*[!A-Za-z0-9_-]*) bad="the key '${key}' is not <shard file>.md#<id>" ;; esac
    case "$ki" in ''|[!A-Za-z0-9]*|*[!A-Za-z0-9._-]*) bad="the key '${key}' is not <shard file>.md#<id>" ;; esac
    [ "${kf}#${ki}" = "$key" ] || bad="the key '${key}' is not <shard file>.md#<id>"
    if [ -z "$files" ]; then bad="the files field is empty (write - when the files are unknown)"
    elif [ "$files" != "-" ]; then
      case " ${files} " in *"  "*|*" - "*) bad="the files field '${files}' has an empty or '-' member" ;; esac
      case "$files" in /*|*" /"*|*..*) bad="the files field '${files}' holds an absolute path or a '..'" ;; esac
    fi
    if [ -z "$bad" ]; then
      nk="$(fp_norm_key "$key")"
      case "${nl}${seen}" in *"${nl}${nk}${nl}"*) bad="the key '${key}' repeats an earlier line (ordinals compare numerically)" ;; esac
      seen="${seen}${nk}${nl}"
    fi
    if [ -n "$bad" ]; then refuse "${f}:${n}: ${bad}"; continue; fi
    FP_ROWS="${FP_ROWS}R${tb}${key}${tb}${files}${nl}"; FP_N=$((FP_N + 1))
  done < "$f"
}

# --- SERIAL LANES (BL-716; the header's arm 4b). Printed after CROSS-COUNT on a written record.
# esc_cites <part> -> "<part> <heading>\t<token>" for every token an ESCALATED entry's `edit:` names,
# and "<part> <heading>\t-" for one naming none. The heading is contract_check's own `cur` spelling,
# so the key equals the tail of its ESCALATED: line; a key that does not match routes to the fan-in.
esc_cites() {
  awk -v pt="${1##*/}" -v DK="$DISP_KEY_ERE" '
    function trim(v) { gsub(/^[ \t`]+|[ \t`]+$/, "", v); return v }
    function emit(   i) { if (disp ~ /^escalat/) { if (nt == 0) print pt " " cur "\t-"; for (i = 1; i <= nt; i++) print pt " " cur "\t" tk[i] }
                          nt = 0; disp = "" }
    /^[ \t]*(```|~~~)/ { fence = !fence; next }
    fence { next }
    /^#+[ \t]/ { emit(); cur = $0; sub(/^#+[ \t]+/, "", cur); gsub(/[\t\r]/, " ", cur); cur = trim(cur); next }
    $0 ~ DK {
      disp = tolower($0); sub(/^[^:]*:/, "", disp); gsub(/[*_`]/, "", disp); sub(/^[ \t]+/, "", disp); next }
    /^[[:space:]-]*[*_`]*edit[*_`]*:/ {
      line = $0; sub(/^[^:]*:/, "", line)
      while (match(line, /[A-Za-z0-9_.\/-]+[.](md|json|jsonl|yaml|yml|txt|csv)/)) {
        tok = substr(line, RSTART, RLENGTH); gsub(/\/\/+/, "/", tok); tk[++nt] = tok
        line = substr(line, RSTART + RLENGTH)
      }
    }
    END { emit() }' "$1"
}
lane_report() {
  local _keys="" _wl="" _wrc=0 _p _k _t _x _e _ek _ec _la _lan _lap _slotp=""
  # THE LANE ROUND'S NAME, derived from this round's record by lane_name, never from --artifact:
  # the subject's records are `requirements-party-repair.md` and the like, under ARTIFACT=requirements.
  if _la="$(lane_name "${OUT##*/}")"; then
    _lan="${_la%%	*}"; _lap="${_la##*	}"
    echo "LANE-ARTIFACT: ${_lan} --pass ${_lap}"
    # THE LANE JOIN'S --artifact-path, in the ledger's spelling, so the lead copies it: the slot after
    # a files round, the document after a sections round (the kept copies' directory under --keep-sections),
    # the state dir after a subject round.
    if [ "$SUBJMODE" = 1 ]; then echo "LANE-ARTIFACT-PATH: ${STATE_NAME}"
    elif [ "$KEEPSEC" = 1 ]; then echo "LANE-ARTIFACT-PATH: ${APATH}"
    elif [ "$DOCMODE" = 1 ]; then echo "LANE-ARTIFACT-PATH: $(ledger_rel "$DOC_ABS")"
    else echo "LANE-ARTIFACT-PATH: ${SHARD_REL%/shards}"; fi
  fi
  # THE NODE MAP: every written file in the ledger's spelling -> the file a serial remediator edits.
  if [ "$SUBJMODE" = 1 ]; then
    _keys="$(awk -F'\t' '$1 == "part" { print ($7 != "-" ? $7 : $4) "\t" $4
      if ($7 == "-" && $3 == "SPEC") { m = $4; sub(/SPEC\.md$/, ".memlog.md", m); print m "\t" $4 } }' "$SUBJ_REC" \
      | awk -F'\t' -v p="${SREL}/" -v n="${STATE_NAME}/" '{ for (i = 1; i <= 2; i++) if (index($i, p) == 1) $i = n substr($i, length(p) + 1); print $1 "\t" $2 }' OFS='\t')"
  elif [ "$DOCMODE" = 1 ] && [ "$KEEPSEC" = 1 ]; then
    # SECTION-KEYED LANES: the kept section copies are the nodes, so two disjoint sections are two lanes.
    _keys="$(printf '%s\n' "$ROWS" | awk -F'\t' 'NF >= 2 { print $1 "\t" $1 }')"
  elif [ "$DOCMODE" = 1 ]; then
    _keys="$(printf '%s\n' "$ROWS" | awk -F'\t' -v d="$DOC_REL" 'NF >= 2 { print $1 "\t" d }')"
  else
    _keys="$(printf '%s\n' "$ROWS" | awk -F'\t' 'NF >= 2 { print $1 "\t" $1 }')"
  fi
  # THE EDGES a worklist derives: document and subject mode only, over the assembled bytes, keeping
  # the pre-repair copies for the lead's own run. Anything but exit 0 is one lane.
  _wl="files mode keeps no pre-repair copy: no worklist, so no MOVED-CITE edge"
  if [ "$DOCMODE$SUBJMODE" != 00 ]; then
    if [ -f "${JR_SCRIPT_DIR}/serial-remediation-worklist.sh" ]; then
      _wl="$(AI_DLC_PROJECT_ROOT="$JR_ROOT" bash "${JR_SCRIPT_DIR}/serial-remediation-worklist.sh" "$SHARD_DIR" --record "$OUT" --keep 2>&1)"; _wrc=$?
    else
      _wl="serial-remediation-worklist.sh is not beside this script"; _wrc=2
    fi
  fi
  # THE SLOT a files-mode lane round may edit (its LANE-ARTIFACT-PATH), so an escalation naming a file
  # no part edited can be a lane of its own there. Document and subject mode keep it empty: their
  # lane join's artifact path is the one assembled document, its kept section copies, or the state dir's own parts.
  [ "$DOCMODE$SUBJMODE" = 00 ] && _slotp="${SHARD_REL%/shards}/"
  # The worklist speaks in document lines (post for a hit or a citing line, pre for the cited line); a section-keyed
  # round re-spells each in the section copy it falls in, section-local, from the manifest's pre ranges and the
  # kept copies' own lengths. A line in no section (an out-of-scope gap) is left as the worklist wrote it.
  # A citing line in the document carries its text, read at the post line before the re-spelling, tabs as blanks.
  if [ "$KEEPSEC" = 1 ] && [ "$DOCMODE" = 1 ] && [ "$_wrc" = 0 ]; then
    _zt="$(for _o in $(awk -F'\t' '$1 == "part" { print $2 }' "$MANIFEST"); do printf 'Z\t%s\t%s\n' "$_o" "$(awk 'END { print NR }' "${SHARD_DIR}/sections/${_o}.md" 2>/dev/null)"; done)"
    _wl="$({ awk -F'\t' '$1 == "part" || $1 == "gap" { print }' "$MANIFEST"; printf '%s\n' "$_zt"; printf 'L\n'; printf '%s\n' "$_wl"; } | JR_DOC="$DOC_ABS" awk -F'\t' -v dr="$DOC_REL" -v sk="${APATH}" '
      function suf(a, b) { return a == b || (length(a) > length(b) && substr(a, length(a) - length(b)) == "/" b) || (length(b) > length(a) && substr(b, length(b) - length(a)) == "/" a) }
      function pre_of(n,  i) { for (i = 1; i <= nr; i++) if (K[i] == "p" && n >= F[i] && n <= E[i]) return i; return 0 }
      function post_of(n,  i) { for (i = 1; i <= nr; i++) if (K[i] == "p" && n >= PS[i] && n <= PE[i]) return i; return 0 }
      function split_cite(t, o,  c) { c = t; sub(/:[0-9,-]+$/, "", c); o[1] = c; c = t; sub(/^.*:/, "", c); o[2] = c }
      function quoted(n) { return (n in DL) ? " \"" DL[n] "\"" : "" }
      BEGIN { nr = 0; run = 1; inw = 0; nd = 0
              while ((getline t < ENVIRON["JR_DOC"]) > 0) { sub(/\r$/, "", t); gsub(/\t/, " ", t); DL[++nd] = t } }
      inw { if ($0 ~ /^ +HIT /) { t = $0; sub(/^ +HIT /, "", t); split_cite(t, q)
              if (suf(q[1], dr) && q[2] ~ /^[0-9]+$/ && (i = post_of(q[2] + 0))) { print "    HIT " sk "/" O[i] ".md:" (q[2] - PS[i] + 1); next } }
            else if ($0 ~ /^MOVED-CITE /) { n = split($0, m, " ")
              split_cite(m[2], a); split_cite(m[3], b); qt = ""
              if (suf(a[1], dr) && a[2] ~ /^[0-9]+$/) qt = quoted(a[2] + 0)
              if (suf(a[1], dr) && suf(b[1], dr) && a[2] ~ /^[0-9]+$/ && b[2] ~ /^[0-9]+$/ && (i = post_of(a[2] + 0)) && (j = pre_of(b[2] + 0))) {
                to = m[5]; if (to ~ /^[0-9]+$/) { if ((k = post_of(to + 0)) == j) to = to - PS[j] + 1; else to = "doc:" to }
                print "MOVED-CITE " sk "/" O[i] ".md:" (a[2] - PS[i] + 1) "  " sk "/" O[j] ".md:" (b[2] - F[j] + 1) " -> " to qt; next }
              print $0 qt; next }
            print; next }
      $0 == "L" { inw = 1; at = 1; for (i = 1; i <= nr; i++) { if (K[i] == "p") { PS[i] = at; PE[i] = at + Z[O[i]] - 1; at = PE[i] + 1 } else at += E[i] - F[i] + 1 } next }
      $1 == "part" { nr++; K[nr] = "p"; O[nr] = $2; F[nr] = $3; E[nr] = $4; next }
      $1 == "gap" { nr++; K[nr] = "g"; F[nr] = $2; E[nr] = $3; next }
      $1 == "Z" { Z[$2] = $3 + 0; next }')"
    echo "LANE-SECTIONS: kept -- lanes edit ${SHARD_REL}/${ARTIFACT}-repair-p${PASS}/sections/<n>.md, section-local lines; the lane join (--artifact ${_lan:-} --pass ${_lap:-} --artifact-path ${APATH}) reassembles the document once"
  fi
  _e=""
  while IFS= read -r _p; do
    [ -n "$_p" ] || continue
    _ec="$(esc_cites "$_p")" || die "could not read the escalated entries of ${_p##*/} for the serial lanes"
    while IFS='	' read -r _ek _t; do
      [ -n "$_ek" ] || continue
      _x=0
      if [ "$_t" != "-" ]; then
        _t="${_t#"$STATE_PARENT"}"; _t="${_t#"$STATE_PARENT_P"}"
        [ "$SUBJMODE" = 1 ] && case "$_t" in "${SREL}"/*) _t="${STATE_NAME}/${_t#"${SREL}"/}" ;; esac
        [ -f "${STATE_PARENT}${_t}" ] && _x=1
      fi
      _e="${_e}T	${_ek}	${_t}	${_x}
"
    done <<LNEOF
${_ec}
LNEOF
  done <<LPEOF
$PARTS
LPEOF
  { printf '%s\n' "$_keys" | sed '/^$/d; s/^/K\t/'
    printf '%s' "$CITES"
    printf '%s' "$_e"
    printf '%s' "$ESC_LINES" | sed -n 's/^ESCALATED: /S\t/p'
    printf '%s' "$FP_ROWS"
    if [ "$DOCMODE$SUBJMODE" = 00 ]; then printf 'F\t%s\n' "$_wl"
    elif [ "$_wrc" = 0 ]; then printf '%s\n' "$_wl" | sed 's/^/W\t/'
    else [ "$_wrc" = 3 ] && printf '%s\n' "$_wl" | sed 's/^/W\t/'
      printf 'U\texit %s: %s\n' "$_wrc" "$(printf '%s\n' "$_wl" | grep -m1 -E '^(UNASSESSABLE|ERROR)' || printf '%s\n' "$_wl" | head -1)"; fi
  } | awk -F'\t' -v slotp="$_slotp" '
    function fnd(x) { while (x in par) x = par[x]; return x }
    function uni(a, b) { a = fnd(a); b = fnd(b); if (a != b) { if (a < b) par[b] = a; else par[a] = b } }
    # A path names a node when it equals the node, or either ends in "/" + the other: the ledger and a
    # root-relative spelling differ only by a leading state-dir prefix.
    function keyof(p,   k, n, h) { n = 0; h = ""
      for (k in isk) if (k == p || (length(k) > length(p) && substr(k, length(k) - length(p)) == "/" p) \
                         || (length(p) > length(k) && substr(p, length(p) - length(k)) == "/" k)) { n++; h = (h == "" ? k : h SUBSEP k) }
      return h }
    function wkey(p,   i, n, a) { n = 0; for (i = 1; i <= nw; i++) { if (W[i] == p || (length(W[i]) > length(p) && substr(W[i], length(W[i]) - length(p)) == "/" p)) { n++; a = W[i] } }
      return (n == 1) ? node[a] : "" }
    function lanes_of(list,   n, a, i, s, l, out) { n = split(list, a, SUBSEP); out = ""; delete seenl
      # Every list opens with SUBSEP, so a[1] is empty by construction; a later empty member is an
      # entry that named no file, which no lane owns.
      for (i = 2; i <= n; i++) { if (a[i] == "") { l = "out" } else { s = keyof(a[i]); l = (s == "" || index(s, SUBSEP)) ? "out" : lane[fnd(s)]; if (l == "") l = "out" }
        if (!(l in seenl)) { seenl[l] = 1; out = out (out == "" ? "" : " ") l } }
      return out }
    function frag(   ls) { if (ft == "") return; if (fh != "") { nwk++; ls = lanes_of(fh)
        if (ls ~ /^[0-9]+$/) item[ls] = item[ls] "LANE-ITEM: " ls " HIT \"" ft "\" at " fhs "\n"
        else fan = fan "FANIN: HIT \"" ft "\" at " fhs " (lanes " ls ")\n" }
      ft = ""; fh = ""; fhs = "" }
    $1 == "K" { node[$2] = $3; isk[$3] = 1; W[++nw] = $2; next }
    $1 == "C" { k = wkey($3); if (k == "") next; if (!(($2, k) in pk)) { pk[$2, k] = 1; pks[$2] = pks[$2] SUBSEP k }
                if ($2 in first) uni(first[$2], k); else first[$2] = k; next }
    $1 == "T" { et[$2] = et[$2] SUBSEP ($3 == "-" ? "" : $3); if ($4 == "1") onDisk[$3] = 1; next }
    $1 == "S" { es[++ne] = $2; next }
    $1 == "R" { rk[++nrow] = $2; rf[nrow] = $3; next }
    $1 == "F" { edges = "files, by edit set (" $2 ")"; next }
    $1 == "U" { unassessed = $2; next }
    $1 == "W" { wl[++nwl] = $2; if ($2 ~ /^MOVED-CITE /) { split($2, m, " "); sub(/:[0-9]+$/, "", m[2]); sub(/:[0-9,-]+$/, "", m[3])
                  mvf[nwl] = m[2]; mvt[nwl] = m[3] }; next }
    END {
      if (unassessed != "") { edges = "UNASSESSED -- the worklist did not run clean (" unassessed "); every file is ONE lane"
        for (k in isk) { if (r == "") r = k; else uni(r, k) } }
      else if (edges == "") { nmv = 0
        for (i = 1; i <= nwl; i++) if (i in mvf) { ma = keyof(mvf[i]); mb = keyof(mvt[i])
          if (ma != "" && mb != "" && !index(ma, SUBSEP)) { nb = split(mb, bb, SUBSEP); for (j = 1; j <= nb; j++) uni(ma, bb[j]); nmv++ } }
        edges = "files, by edit set and " nmv " MOVED-CITE edge(s) from serial-remediation-worklist.sh" }
      # AN ESCALATION NAMING A FILE NO PART EDITED (BL-716), files mode only (slotp set). It was a
      # FANIN item because no lane owned its file, so a decision on one unedited story waited for every
      # lane (graph s322 stories party: 5 of 7 fan-in escalations named one such story). Now each file it
      # names that is on disk under the slot`s stories/ or epics/ (the artifact`s own files, as the
      # remediator role names them; a record, a seat file or a shard never) and in no lane becomes a node; the
      # escalation joins its nodes to at most ONE existing lane and is that lane`s item, or forms a lane
      # of its own. One naming no file, a file outside the slot, an ambiguous spelling, or the files of
      # TWO OR MORE part lanes stays a FANIN item: lanes never merge, so no file is ever in two lanes.
      if (slotp != "") {
        for (p in pks) { n = split(pks[p], a, SUBSEP); for (i = 2; i <= n; i++) hp[fnd(a[i])] = 1 }
        for (i = 1; i <= ne; i++) { if (!(es[i] in et)) continue
          n = split(et[es[i]], a, SUBSEP); ok = (n >= 2); nr = 0; nlr = 0; delete rs; delete nw2
          for (j = 2; j <= n && ok; j++) { q = a[j]
            if (q == "") { ok = 0; break }
            s = keyof(q)
            if (s == "") { if ((index(q, slotp "stories/") != 1 && index(q, slotp "epics/") != 1) || !(q in onDisk)) { ok = 0; break }
              nw2[q] = 1; continue }
            if (index(s, SUBSEP)) { ok = 0; break }
            rt = fnd(s); if (!(rt in rs)) { rs[rt] = 1; nr++; if (rt in hp) nlr++ } }
          if (!ok || nlr > 1) continue
          for (q in nw2) { isk[q] = 1; uo[q] = 1 }
          first0 = ""; for (rt in rs) { first0 = rt; break }
          for (q in nw2) { if (first0 == "") first0 = q; else { h = (fnd(first0) in hp) || (fnd(q) in hp); uni(first0, q); if (h) hp[fnd(first0)] = 1 } }
          for (rt in rs) { h = (fnd(first0) in hp) || (fnd(rt) in hp); uni(first0, rt); if (h) hp[fnd(first0)] = 1 } } }
      # Lanes, numbered in sorted node order; only nodes some part cites, or an escalation made, are lanes.
      nk = 0; for (k in isk) ks[++nk] = k
      for (i = 2; i <= nk; i++) { v = ks[i]; for (j = i - 1; j >= 1 && ks[j] > v; j--) ks[j + 1] = ks[j]; ks[j + 1] = v }
      for (p in pks) { n = split(pks[p], a, SUBSEP); for (i = 2; i <= n; i++) cited[fnd(a[i])] = 1 }
      for (q in uo) cited[fnd(q)] = 1
      nl = 0; for (i = 1; i <= nk; i++) { rt = fnd(ks[i]); if (!(rt in cited)) continue
        if (!(rt in lane)) lane[rt] = ++nl; lf[lane[rt]] = lf[lane[rt]] " " ks[i] }
      for (p in pks) { n = split(pks[p], a, SUBSEP); l = lane[fnd(a[2])]; lp[l] = lp[l] " " p }
      # The worklist routed: a fragment by the lanes its hits land in, a moved cite by its file.
      for (i = 1; i <= nwl; i++) { x = wl[i]
        if (x ~ /^  text: /) { frag(); ft = substr(x, 9); continue }
        if (x ~ /^    HIT /) { h = substr(x, 9); fhs = fhs (fhs == "" ? "" : ", ") h; sub(/:[0-9]+$/, "", h); fh = fh SUBSEP h; continue }
        frag()
        if (i in mvf) { nwk++; ls = lanes_of(SUBSEP mvf[i] SUBSEP mvt[i])
          if (ls ~ /^[0-9]+$/) item[ls] = item[ls] "LANE-ITEM: " ls " " x "\n"; else fan = fan "FANIN: " x " (lanes " ls ")\n" } }
      frag()
      # A worklist that did not run clean is ONE item and one WORKLIST-COUNT unit (BL-508): its hits are partial or unread,
      # so the serial round is dispatched and its writer runs the grep and the cite walk; never a count of 0. UNASSESSED
      # joins every file into one lane, so with exactly one lane it is that lane`s item (one lane, no fan-in); otherwise a
      # FANIN item.
      if (unassessed != "") { nwk++; x = "WORKLIST UNASSESSED: " unassessed " -- grep each replaced text and walk every cite into an edited file by hand\n"
        if (nl == 1) item[1] = item[1] "LANE-ITEM: 1 " x; else fan = fan "FANIN: " x }
      # Escalations: one lane when every file it names is that lane`s; otherwise the fan-in.
      for (i = 1; i <= ne; i++) { ls = (es[i] in et) ? lanes_of(et[es[i]]) : "out"
        if (ls ~ /^[0-9]+$/) item[ls] = item[ls] "LANE-ITEM: " ls " ESCALATED: " es[i] "\n"; else fan = fan "FANIN: ESCALATED: " es[i] " (lanes " ls ")\n" }
      # SERIAL-ROUTED FINDINGS (the route file, arm 4d): one CROSS item per row, by the lanes its files are in. Lanes never merge
      # on one: exactly one lane makes it that lane`s item; two or more, a file in no lane, or `-` make it a FANIN item.
      for (i = 1; i <= nrow; i++) { cl = ""
        if (rf[i] == "-") cl = SUBSEP
        else { nm = split(rf[i], cf, " "); for (j = 1; j <= nm; j++) cl = cl SUBSEP cf[j] }
        ls = lanes_of(cl)
        if (ls ~ /^[0-9]+$/) item[ls] = item[ls] "LANE-ITEM: " ls " CROSS: " rk[i] " files: " rf[i] "\n"
        else fan = fan "FANIN: CROSS: " rk[i] " files: " rf[i] " (lanes " ls ")\n" }
      # THE SWEEP follows lane edits: a plan with no LANE-ITEM dispatches no lane, so it owes none.
      nit = 0; for (l in item) if (item[l] != "") nit = 1
      if (nl >= 2 && nit) fan = fan "FANIN: sweep -- after every lane, grep -rn -F the text each lane replaced over the assembled files; a lane edit can leave a hit in another lane\n"
      print "LANE-EDGES: " edges
      for (l = 1; l <= nl; l++) { s = lp[l]; ns = split(s, sp, " "); for (i = 2; i <= ns; i++) { v = sp[i]; for (j = i - 1; j >= 1 && sp[j] > v; j--) sp[j + 1] = sp[j]; sp[j + 1] = v }
        s = ""; for (i = 1; i <= ns; i++) s = s " " sp[i]
        print "LANE: " l " files:" lf[l] " parts:" s; printf "%s", item[l] }
      printf "%s", fan
      print "LANE-COUNT: " nl
      # Counted at line starts: an item may quote text of the document.
      fan = "\n" fan; nf = gsub(/\nFANIN: /, "&", fan); print "FANIN-COUNT: " nf
      # THE MOVED-CITE WORKLIST ITEMS (a HIT fragment or a MOVED-CITE line, counted once each, from the one worklist call
      # above, plus the one WORKLIST UNASSESSED item when it did not exit 0): above 0 dispatches the serial round beside ESCALATED-COUNT and CROSS-COUNT.
      print "WORKLIST-COUNT: " nwk + 0
    }'
}

# --- THE DETAILED ROWS: every row (not unique per writer) with its ts and the hook's evidence keys.
# Read only when a --rerun narrows the window or the distinct-writer arm already has an overlap to
# test for an alias; otherwise ROWS above is the whole input and the default join is unchanged.
# Fields: path, agent, ts, session, tool_use_id, transcript_path, agent_transcript; `-` for empty.
DROWS=""; RR_SUPERSEDED=0; RR_LINES=""; AL_LINES=""; AL_N=0

# --- NESTED WRITERS (see "A NESTED WRITER IS ITS DISPATCHER'S"). FOLD_MAP holds one
# `<A>\t<P>\t<T>` line per writer that folds, FOLD_WHY one `<A>\t<reason>` line per writer that
# does not; every agent id with an artifact-write row in the window is resolved, so the part-record
# rows a re-run reads are folded by the same map.
PROBE_LEDGER="${STATE}/subagent-context.jsonl"; SPAWN_LEDGER="${STATE}/spawn-ledger.jsonl"
FOLD_MAP=""; FOLD_WHY=""; NEST_LINES=""
_fwr="$(jq -rn --arg since "$SINCE" --arg until "$UNTIL" '
  inputs | select(type == "object") | select(.kind == "artifact-write")
  | select((.agent_id // "") != "") | select((.ts | type) == "string")
  | select(.ts >= $since and .ts <= $until) | .agent_id | tostring' "$LEDGER" 2>/dev/null | sort -u)"
if [ -n "$_fwr" ]; then
  _fpr=""; _fsp=""
  [ -f "$PROBE_LEDGER" ] && _fpr="$(jq -nrR 'inputs | fromjson? | select(type == "object")
    | select((.agent_id // "") != "") | [(.agent_id | tostring), (.tool_use_id // "" | tostring)] | @tsv' "$PROBE_LEDGER" 2>/dev/null)"
  [ -f "$SPAWN_LEDGER" ] && _fsp="$(jq -nrR 'inputs | fromjson? | select(type == "object")
    | select((.tool_use_id // "") != "")
    | [(.tool_use_id | tostring), (if has("parent_agent_id") then "K" else "N" end), (.parent_agent_id // "" | tostring)]
    | @tsv' "$SPAWN_LEDGER" 2>/dev/null)"
  _fres="$({ printf '%s\n' "$_fwr" | sed '/^$/d; s/^/W\t/'
             printf '%s\n' "$_fpr" | sed '/^$/d; s/^/P\t/'
             printf '%s\n' "$_fsp" | sed '/^$/d; s/^/S\t/'; } | awk -F'\t' \
      -v pl="$PROBE_LEDGER" -v sl="$SPAWN_LEDGER" -v hp="$([ -f "$PROBE_LEDGER" ] && echo 1)" -v hs="$([ -f "$SPAWN_LEDGER" ] && echo 1)" '
    $1 == "W" { W[++nw] = $2; next }
    $1 == "P" { np[$2]++; if ($3 != "" && !(($2, $3) in pt)) { pt[$2, $3] = 1; nt[$2]++; tu[$2] = $3 }; next }
    $1 == "S" { ns[$2]++
                if ($3 == "K") { nk[$2]++; if (!(($2, $4) in sp)) { sp[$2, $4] = 1; npar[$2]++; par[$2] = $4 } }
                next }
    END {
      for (i = 1; i <= nw; i++) { a = W[i]
        if (!(a in np)) { print "U\t" a "\t" (hp ? "no row for " a " in " pl : pl " is absent"); continue }
        if (!(a in nt)) { print "U\t" a "\tits row in " pl " carries no tool_use_id"; continue }
        if (nt[a] > 1) { print "U\t" a "\tits rows in " pl " carry " nt[a] " different tool_use_ids"; continue }
        t = tu[a]
        if (!(t in ns)) { print "U\t" a "\t" (hs ? "no row for its spawn " t " in " sl : sl " is absent"); continue }
        if (!(t in nk)) { print "U\t" a "\tits spawn " t " in " sl " carries no parent_agent_id key (an older guard)"; continue }
        if (npar[t] > 1) { print "U\t" a "\tits spawn " t " in " sl " carries " npar[t] " different parent_agent_id values"; continue }
        p = par[t]
        if (p == "") { print "U\t" a "\tits spawn " t " in " sl " is the lead\047s own dispatch (parent_agent_id \"\")"; continue }
        if (p == a) { print "U\t" a "\tits spawn " t " in " sl " names " a " as its own parent"; continue }
        print "F\t" a "\t" p "\t" t
      }
    }')"
  FOLD_MAP="$(printf '%s\n' "$_fres" | sed -n 's/^F	//p')"
  FOLD_WHY="$(printf '%s\n' "$_fres" | sed -n 's/^U	//p')"
  # A ROUND MEMBER IS NOT A NESTED WRITER (see "A NESTED WRITER IS ITS DISPATCHER'S"): a fold
  # whose parent P's own spawn, read from P's meta.json beside A's session, has no spawn-ledger
  # row is undone, and A stays its own writer.
  if [ -n "$FOLD_MAP" ]; then
    _fsids="$(printf '%s\n' "$_fsp" | awk -F'\t' '{ print $1 }' | sort -u)"; _fkeep=""
    while IFS='	' read -r _fa _fp _ft; do
      [ -n "$_fa" ] || continue
      _fmt=""; _fpu=""
      # A ledger jq that fails leaves no transcript path, so the fold stands (the behaviour before this check).
      if ! _ftps="$(jq -rn --arg a "$_fa" --arg since "$SINCE" --arg until "$UNTIL" 'inputs | select(type == "object")
  | select(.kind == "artifact-write") | select((.agent_id // "" | tostring) == $a)
  | select((.ts | type) == "string") | select(.ts >= $since and .ts <= $until)
  | (.transcript_path // empty | tostring)' "$LEDGER" 2>/dev/null)"; then
        _ftps=""
      fi
      while IFS= read -r _ftp; do
        [ -n "$_ftp" ] && [ -f "${_ftp%.jsonl}/subagents/agent-${_fp}.meta.json" ] || continue
        _fmt="${_ftp%.jsonl}/subagents/agent-${_fp}.meta.json"
        _fpu="$(jq -r '.toolUseId // empty | tostring' "$_fmt" 2>/dev/null)"; break
      done <<FMEOF
$_ftps
FMEOF
      if [ -n "$_fpu" ] && ! grep -qxF -- "$_fpu" <<<"$_fsids"; then
        FOLD_WHY="${FOLD_WHY:+${FOLD_WHY}
}${_fa}	its parent ${_fp} is a round-dispatcher (its spawn ${_fpu}, from ${_fmt}, has no row in ${SPAWN_LEDGER}), so ${_fa} is a round member and its own writer"
      else
        _fkeep="${_fkeep:+${_fkeep}
}${_fa}	${_fp}	${_ft}"
      fi
    done <<FKEOF
$FOLD_MAP
FKEOF
    FOLD_MAP="$_fkeep"
  fi
fi

_ovl0="$(printf '%s\n' "$ROWS" | awk -F'\t' 'NF >= 2 { n[$1]++ } END { for (f in n) if (n[f] > 1) { print f; exit } }')"
if [ -n "$RERUN" ] || [ -n "$_ovl0" ] || [ -n "$FOLD_MAP" ]; then
  DROWS="$(jq -rn --arg since "$SINCE" --arg until "$UNTIL" --arg ap "$APATH" --arg sh "$SHARD_REL" --arg doc "$_jdoc" '
    def d: if . == null or . == "" then "-" else tostring end;
    inputs | select(type == "object") | select(.kind == "artifact-write")
     | select((.agent_id // "") != "") | select((.ts | type) == "string")
     | select(.ts >= $since and .ts <= $until)
     | select(.path == $ap or (.path | startswith($ap + "/")))
     | select($doc == "1" or ((.path | startswith($sh + "/")) | not))
     | [.path, .agent_id, .ts, (.session | d), (.tool_use_id | d), (.transcript_path | d),
        (if has("agent_transcript") then (.agent_transcript | tostring) else "-" end)] | @tsv' "$LEDGER" 2>/dev/null)" \
    || die "the write ledger ${LEDGER} does not parse as JSON lines"
  # Subject mode kept only the subject's file set; keep the same paths here. A NESTED writer's agent
  # id (column 2) becomes its dispatcher's HERE, before the re-run, alias and distinct-writer arms
  # read a row, and each fold is named once: `N\t<line>` comes back beside the rows.
  _dm="$({ printf '%s\n' "$FOLD_MAP" | sed '/^$/d; s/^/M\t/'; printf '%s\n' "$ROWS" | sed '/^$/d; s/^/K\t/'
           printf '%s\n' "$DROWS" | sed '/^$/d; s/^/D\t/'; } | awk -F'\t' '
    BEGIN { OFS = "\t" }
    $1 == "M" { fm[$2] = $3; ft[$2] = $4; next }
    $1 == "K" { k[$2] = 1; next }
    ($2 in k) { $0 = substr($0, 3)
      if ($2 in fm) { a = $2; nr[a]++; if (!((a, $1) in fs)) { fs[a, $1] = 1; fl[a] = (a in fl) ? fl[a] ", " $1 : $1; if (!(a in seen)) { seen[a] = 1; A[++na] = a } }
                      $2 = fm[a] }
      print "R", $0 }
    END { for (i = 1; i <= na; i++) { a = A[i]
            print "N", "nested: " a " is " fm[a] "\047s subagent (spawn " ft[a] "); its " nr[a] " rows on " fl[a] " are counted as " fm[a] } }')"
  DROWS="$(printf '%s\n' "$_dm" | sed -n 's/^R	//p')"
  NEST_LINES="$(printf '%s\n' "$_dm" | sed -n 's/^N	//p')"
  [ -z "$NEST_LINES" ] || NEST_LINES="${NEST_LINES}
"
  ROWS="$(printf '%s\n' "$DROWS" | awk -F'\t' 'NF >= 2 { print $1 "\t" $2 }' | sort -u)"
fi

# --- RE-RUN NARROWING (see "RE-RUN OF ONE PART"). F_P resolves against the UNNARROWED rows.
if [ -n "$RERUN" ]; then
  _rspec=""; _rseen=" "
  _allpaths="$(printf '%s\n' "$ROWS" | awk -F'\t' 'NF >= 2 { print $1 }' | sort -u)"
  while IFS= read -r _r; do
    [ -n "$_r" ] || continue
    case "$_r" in *@*) ;; *) refuse "--rerun ${_r} is not <part>.md@<ISO>"; continue ;; esac
    _rp="${_r%@*}"; _rs="${_r##*@}"
    # shellcheck disable=SC2254
    case "$_rs" in $ISO) ;; *) refuse "--rerun ${_r}: the re-run start must be YYYY-MM-DDTHH:MM:SSZ (got '${_rs}')"; continue ;; esac
    if [ "$_rs" \< "$SINCE" ] || [ "$_rs" \> "$UNTIL" ]; then
      refuse "--rerun ${_r}: the re-run start ${_rs} is outside the window [${SINCE}, ${UNTIL}]"; continue
    fi
    case "$_rseen" in *" ${_rp} "*) refuse "--rerun names ${_rp} twice; one part has one re-run start"; continue ;; esac
    _rseen="${_rseen}${_rp} "
    _rpf="$(printf '%s\n' "$PARTS" | awk -v b="$_rp" '{ n = $0; sub(/.*\//, "", n) } n == b { print; exit }')"
    [ -n "$_rpf" ] || { refuse "--rerun ${_r}: ${_rp} is not a part under ${SHARD_DIR}"; continue; }
    _rfp="$(resolve_cites "$_allpaths" "$(part_cites "$_rpf")")"
    [ -n "$_rfp" ] || { refuse "--rerun ${_r}: ${_rp} cites no file written in the window, so it has nothing to re-run"; continue; }
    _rspec="${_rspec}$(printf '%s\n' "$_rfp" | awk -v p="$_rp" -v s="$_rs" '{ print "R\t" p "\t" s "\t" $0 }')
"
  done <<RREOF
$RERUN
RREOF
  if [ -n "$_rspec" ]; then
    # THE PART RECORDS: rows on `<repair dir>/<part>.md`, non-recursive, in the outer window. They sit
    # outside every mode's file set (shards/ and rounds/ are dropped in files mode; document and subject mode keep
    # only section copies and subject files), so the authorship of the account is read here alone.
    _prpfx="${SHARD_REL}/${SHARD_DIR##*/}/"
    _prrows="$(jq -rn --arg since "$SINCE" --arg until "$UNTIL" --arg px "$_prpfx" '
      inputs | select(type == "object") | select(.kind == "artifact-write")
       | select((.agent_id // "") != "") | select((.ts | type) == "string")
       | select(.ts >= $since and .ts <= $until)
       | select((.path | type) == "string" and (.path | startswith($px)))
       | (.path | ltrimstr($px)) as $b | select(($b | contains("/") | not) and ($b | endswith(".md")))
       | [$b, .agent_id, .ts] | @tsv' "$LEDGER" 2>/dev/null)" \
      || die "the write ledger ${LEDGER} does not parse as JSON lines"
    # The same nested-writer fold as the file rows, so a record written by the re-run writer's own
    # subagent is the re-run writer's. Each such fold is NAMED, on the same `nested:` output as the file
    # rows' folds: `N\t<line>` comes back beside the rows, one line per nested agent with part-record rows.
    if [ -n "$FOLD_MAP" ]; then
      _prq="$({ printf '%s\n' "$FOLD_MAP" | sed '/^$/d; s/^/M\t/'; printf '%s\n' "$_prrows" | sed '/^$/d; s/^/Q\t/'; } | awk -F'\t' -v px="$_prpfx" '
        BEGIN { OFS = "\t" }
        $1 == "M" { fm[$2] = $3; ft[$2] = $4; next }
        { $0 = substr($0, 3)
          if ($2 in fm) { a = $2; nr[a]++; f = px $1
                          if (!((a, f) in fs)) { fs[a, f] = 1; fl[a] = (a in fl) ? fl[a] ", " f : f; if (!(a in seen)) { seen[a] = 1; A[++na] = a } }
                          $2 = fm[a] }
          print "Q", $0 }
        END { for (i = 1; i <= na; i++) { a = A[i]
                print "N", "nested: " a " is " fm[a] "\047s subagent (spawn " ft[a] "); its " nr[a] " rows on " fl[a] " are counted as " fm[a] } }')"
      _prrows="$(printf '%s\n' "$_prq" | sed -n 's/^Q	//p')"
      _prn="$(printf '%s\n' "$_prq" | sed -n 's/^N	//p')"
      [ -z "$_prn" ] || NEST_LINES="${NEST_LINES}${_prn}
"
    fi
    _rres="$({ printf '%s' "$_rspec"; printf '%s\n' "$DROWS" | sed '/^$/d; s/^/D\t/'; printf '%s\n' "$_prrows" | sed '/^$/d; s/^/Q\t/'; } | awk -F'\t' -v px="$_prpfx" '
      $1 == "R" { if (!($2 in S)) { S[$2] = $3; PP[++npp] = $2 }; inF[$2, $4] = 1; nf[$2]++; F[$2, nf[$2]] = $4; fp[$4] = $2; next }
      $1 == "D" { nr++; for (j = 2; j <= NF; j++) r[nr, j - 1] = $j; next }
      $1 == "Q" { nq++; qb[nq] = $2; qa[nq] = $3; qt[nq] = $4; next }
      END {
        # Pass 0, RECORD-ONLY: P is record-only when no row on F_P falls at or after S_P. Its files then leave
        # fp, so pass 1 supersedes none of their rows, and its re-run writer is RECW, the agents that wrote P own
        # record at or after S_P: exactly one, and not one of the writers of F_P before S_P.
        for (i = 1; i <= nr; i++) {
          f = r[i, 1]; a = r[i, 2]; t = r[i, 3]
          if (!(f in fp)) continue
          p = fp[f]
          if (t >= S[p]) { post[p] = 1; continue }
          pre[p, a] = 1; k = p SUBSEP f; kn[k]++
          if (!((k, a) in kid)) { kid[k, a] = 1; kids[k] = (k in kids) ? kids[k] " " a : a }
          if (!(k in kf) || t < kf[k]) kf[k] = t
          if (!(k in kl) || t > kl[k]) kl[k] = t
        }
        for (i = 1; i <= nq; i++) {
          b = qb[i]; a = qa[i]; t = qt[i]
          if ((b in S) && t >= S[b] && !((b, a) in recw)) { recw[b, a] = 1; nrw[b]++; rwl[b, nrw[b]] = a; rws[b] = (b in rws) ? rws[b] " " a : a }
        }
        for (q = 1; q <= npp; q++) { p = PP[q]
          if (p in post) continue
          ro[p] = 1
          for (m = 1; m <= nf[p]; m++) delete fp[F[p, m]]
          if (nrw[p] == 0) continue
          if (nrw[p] > 1) print "RECMANY\t" p "\t" rws[p] "\t" px p
          else if ((p, rwl[p, 1]) in pre) print "RECOLD\t" p "\t" rwl[p, 1] "\t" px p
          else continue
          # Refused here, so the foreign-record and no-record lines, which presume a re-run writer, stand down.
          own[p] = 1; for (m = 1; m <= nrw[p]; m++) pq[p, rwl[p, m], "F"] = 1
        }
        # Pass 1: rows on a re-run file before its start are superseded; their writers are the superseded writers of P.
        for (i = 1; i <= nr; i++) {
          f = r[i, 1]; a = r[i, 2]; t = r[i, 3]
          if ((f in fp) && t < S[fp[f]]) {
            p = fp[f]; drop[i] = 1; sw[p, a] = 1
            k = p SUBSEP f; sn[k]++
            if (!((k, a) in sid)) { sid[k, a] = 1; sids[k] = (k in sids) ? sids[k] " " a : a }
            if (!(k in sf) || t < sf[k]) sf[k] = t
            if (!(k in sl) || t > sl[k]) sl[k] = t
          }
        }
        # NOADM(P), DOUBLE-WRITE (see "DOUBLE-WRITE" in the header): over the rows on F_P (inF, which pass 0 leaves
        # whole), each writer first..last. NOADM holds iff P has two or more writers and none, W, has a first row later
        # than every other writer last row; a writer with ONE row on F_P carrying the alias keys turns it off.
        for (ii = 1; ii <= nr; ii++)
          for (q = 1; q <= npp; q++) { p = PP[q]
            if (!((p, r[ii, 1]) in inF)) continue
            x = r[ii, 2]
            if (!((p, x) in dwn)) { dwA[p, ++dwnw[p]] = x; dwf[p, x] = r[ii, 3]; dwl[p, x] = r[ii, 3] }
            dwn[p, x]++
            if (r[ii, 3] < dwf[p, x]) dwf[p, x] = r[ii, 3]
            if (r[ii, 3] > dwl[p, x]) dwl[p, x] = r[ii, 3]
            dwk[p, x] = (r[ii, 4] != "-" && r[ii, 5] != "-" && r[ii, 6] != "-" && r[ii, 7] == "false")
          }
        for (q = 1; q <= npp; q++) { p = PP[q]
          if (dwnw[p] < 2) continue
          noadm[p] = 1
          for (kk = 1; kk <= dwnw[p]; kk++) { ww = dwA[p, kk]
            if (dwn[p, ww] == 1 && dwk[p, ww]) { delete noadm[p]; break }
            ok = 1
            for (jj = 1; jj <= dwnw[p]; jj++) { oo = dwA[p, jj]; if (oo != ww && !(dwf[p, ww] > dwl[p, oo])) ok = 0 }
            if (ok) { delete noadm[p]; break }
          }
          if (!(p in noadm)) continue
          for (kk = 2; kk <= dwnw[p]; kk++) { x = dwA[p, kk]
            for (jj = kk - 1; jj >= 1 && (dwf[p, dwA[p, jj]] > dwf[p, x] || (dwf[p, dwA[p, jj]] == dwf[p, x] && dwA[p, jj] > x)); jj--) dwA[p, jj + 1] = dwA[p, jj]
            dwA[p, jj + 1] = x }
          dwsp[p] = ""; for (kk = 1; kk <= dwnw[p]; kk++) { x = dwA[p, kk]; dwsp[p] = dwsp[p] (kk > 1 ? ", " : "") x " (" dwf[p, x] ".." dwl[p, x] ")" }
        }
        # Pass 2: every row of a superseded writer, over the whole file set. A SAME on a NOADM part prints DW once instead.
        for (i = 1; i <= nr; i++) {
          f = r[i, 1]; a = r[i, 2]; t = r[i, 3]
          for (q = 1; q <= npp; q++) { p = PP[q]
            if (!((p, a) in sw)) continue
            if (!((p, f) in inF)) print "OUT\t" p "\t" a "\t" f "\t" t
            if (t >= S[p]) {
              if (((p, f) in inF) && (p in noadm)) { if (!(p in dwo)) { dwo[p] = 1; print "DW\t" p "\t" dwsp[p] "\t" f } }
              else if ((p, f) in inF) { if (!((p, a) in same)) { same[p, a] = 1; print "SAME\t" p "\t" a "\t" f "\t" t } }
              else print "LATE\t" p "\t" a "\t" f "\t" t
            }
          }
          if (!(i in drop)) { l = r[i, 1]; for (j = 2; j <= 7; j++) l = l "\t" r[i, j]; print "K\t" l }
        }
        # The RE-RUN WRITERS of P: every writer of a row on F_P at or after S_P.
        for (i = 1; i <= nr; i++) {
          f = r[i, 1]; a = r[i, 2]; t = r[i, 3]
          if ((f in fp) && t >= S[fp[f]]) rw[fp[f], a] = 1
        }
        # A record-only P: its one record writer, not an earlier writer of F_P, is its re-run writer.
        for (q = 1; q <= npp; q++) { p = PP[q]; if ((p in ro) && nrw[p] == 1 && !((p, rwl[p, 1]) in pre)) rw[p, rwl[p, 1]] = 1 }
        # The re-run writer is a NEW dispatch: no row on a file outside F_P, in any part or none.
        for (i = 1; i <= nr; i++) {
          f = r[i, 1]; a = r[i, 2]; t = r[i, 3]
          for (q = 1; q <= npp; q++) { p = PP[q]
            if (((p, a) in rw) && !((p, f) in inF) && !((p, a, f) in rwo)) { rwo[p, a, f] = 1; print "RWOUT\t" p "\t" a "\t" f "\t" t }
          }
        }
        # The part records: who wrote which account, and when.
        for (i = 1; i <= nq; i++) {
          b = qb[i]; a = qa[i]; t = qt[i]
          for (q = 1; q <= npp; q++) { p = PP[q]
            if ((p, a) in sw) {
              if (t >= S[p] && !((p, a, b, "L") in pq)) { pq[p, a, b, "L"] = 1; print "PRLATE\t" p "\t" a "\t" px b "\t" t }
              if (b != p && !((p, a, b, "O") in pq)) { pq[p, a, b, "O"] = 1; print "PROUT\t" p "\t" a "\t" px b "\t" t }
            }
            if (b == p && t >= S[p]) {
              if ((p, a) in rw) own[p] = 1
              else if (!((p, a, "F") in pq)) { pq[p, a, "F"] = 1; print "PRFOREIGN\t" p "\t" a "\t" px b "\t" t }
            }
            if (((p, a) in rw) && b != p && !((p, a, b, "R") in pq)) { pq[p, a, b, "R"] = 1; print "RWOUT\t" p "\t" a "\t" px b "\t" t }
          }
        }
        for (q = 1; q <= npp; q++) { p = PP[q]; if (!(p in own)) print "PRNONE\t" p "\t" px p }
        for (q = 1; q <= npp; q++) { p = PP[q]; ln = "rerun: " p " since " S[p]
          if (p in ro) { ln = ln "; record-only, by " rws[p]
            for (m = 1; m <= nf[p]; m++) { f = F[p, m]; k = p SUBSEP f
              ln = ln "; kept on " f ": " ((k in kn) ? kids[k] " (" kn[k] " rows, " kf[k] ".." kl[k] ")" : "none") }
            print "L\t" ln; continue }
          for (m = 1; m <= nf[p]; m++) { f = F[p, m]; k = p SUBSEP f
            if (k in sn) { ln = ln "; superseded on " f ": " sids[k] " (" sn[k] " rows, " sf[k] ".." sl[k] ")"; ns += sn[k] }
            else ln = ln "; superseded on " f ": none" }
          print "L\t" ln }
        print "N\t" ns + 0
      }')"
    _rres_nk="$(printf '%s\n' "$_rres" | grep -v '^K	')"
    while IFS='	' read -r _k _a _b _c _d; do
      case "$_k" in
        OUT)  refuse "--rerun ${_a}: ${_b} is a superseded writer of ${_a} and also wrote ${_c} at ${_d}, outside the files ${_a} cites; it was not only ${_a}'s writer, so its earlier writes cannot be set aside" ;;
        LATE) refuse "--rerun ${_a}: ${_b} is a superseded writer of ${_a} and wrote ${_c} at ${_d}, at or after the re-run start; the original is still writing" ;;
        SAME) refuse "--rerun ${_a}: ${_b} wrote ${_c} both before the re-run start and at ${_d}, after it; the re-run is a NEW dispatch, and its writer must not be one of the writers it supersedes" ;;
        DW) refuse "DOUBLE-WRITE ${_a}: ${_c} was written by ${_b}; no --rerun ${_a}@<ISO> start can pass, because a writer kept writing after another writer's first row (a stop directive not honored) -- preserve ${_a}'s current bytes, confirm every writer of ${_a} has stopped, re-dispatch a NEW remediator for ${_a}, and join with --rerun ${_a}@<that dispatch's dispatched-at>; if the new seat read the preserved bytes, the joined part is not independent and that must be disclosed" ;;
        PRLATE) refuse "--rerun ${_a}: ${_b} is a superseded writer of ${_a} and wrote the part record ${_c} at ${_d}, at or after the re-run start; a superseded writer writes no account after it is superseded" ;;
        PROUT) refuse "--rerun ${_a}: ${_b} is a superseded writer of ${_a} and also wrote ${_c} at ${_d}, another part's record; it was not only ${_a}'s writer, so its earlier writes cannot be set aside" ;;
        PRFOREIGN) refuse "--rerun ${_a}: ${_b} wrote ${_a}'s own part record ${_c} at ${_d}, at or after the re-run start, and is not its re-run writer; the covering account is the re-run writer's alone" ;;
        PRNONE) refuse "--rerun ${_a}: no row on ${_a}'s own part record ${_b} at or after the re-run start was written by its re-run writer; the account covering the superseded bytes must be the re-run's" ;;
        RWOUT) refuse "--rerun ${_a}: ${_b}, the re-run writer of ${_a}, also wrote ${_c} at ${_d}, which belongs to no file ${_a} cites; the re-run is a NEW dispatch, never a finished part's agent" ;;
        RECMANY) refuse "--rerun ${_a}: no file ${_a} cites was written at or after the re-run start, so this is a record-only re-run, and its own part record ${_c} was written after the start by more than one agent (${_b}); a record-only re-run has exactly one writer" ;;
        RECOLD) refuse "--rerun ${_a}: no file ${_a} cites was written at or after the re-run start, so this is a record-only re-run, and its own part record ${_c} was written after the start by ${_b}, which wrote ${_a}'s files before it; the re-run is a NEW dispatch, never the writer it re-runs" ;;
        L) RR_LINES="${RR_LINES}${_a}
" ;;
        N) RR_SUPERSEDED="$_a" ;;
      esac
    done <<RROUT
${_rres_nk}
RROUT
    DROWS="$(printf '%s\n' "$_rres" | sed -n 's/^K	//p')"
    ROWS="$(printf '%s\n' "$DROWS" | awk -F'\t' 'NF >= 2 { print $1 "\t" $2 }' | sort -u)"
  fi
fi

# --- THE ALIAS RULE (see "AN ALIAS IS ONE WRITER"). Tested only on a file the narrowed rows still
# give two or more writers; rows without the hook's evidence keys never enter it.
# hook_norm <file_path> -> the ledger spelling record_artifact_write gives it, or nothing.
# Cuts at the FIRST `<state-dir-name>/` in the path, so a nested repeat of that name mis-spells: fails safe (no alias).
hook_norm() {
  local _n="${_STATE_DIR%/}"; _n="${_n##*/}"
  case "$1" in
    "$STATE"/planning-artifacts/*|"$STATE"/specs/s[0-9]*/*) printf '%s\n' "${_n}/${1#"$STATE"/}" ;;
    */"${_n}"/planning-artifacts/*|*/"${_n}"/specs/s[0-9]*/*) printf '%s\n' "${_n}/${1#*/"${_n}"/}" ;;
    "${_n}"/planning-artifacts/*|"${_n}"/specs/s[0-9]*/*) printf '%s\n' "$1" ;;
  esac
}
# tu_blocks <transcript> <tool_use_id> -> "<name>\t<input.file_path>" per ASSISTANT tool_use block with
# that id, parsed structurally: a tool_result or any prose quoting the id is not a block.
tu_blocks() {
  [ -f "$1" ] || return 0
  jq -nrR --arg id "$2" '
    inputs | fromjson? | select(type == "object" and .type == "assistant")
    | (.message | if type == "object" then .content else null end)
    | if type == "array" then .[] else empty end
    | select(type == "object" and .type == "tool_use" and (.id // "") == $id)
    | [(.name // "" | tostring), (.input.file_path // "" | tostring)] | @tsv' "$1" 2>/dev/null
}
if [ -n "$DROWS" ]; then
  _ovl="$(printf '%s\n' "$DROWS" | awk -F'\t' 'NF >= 2 && !(($1, $2) in s) { s[$1, $2] = 1; n[$1]++ } END { for (f in n) if (n[f] > 1) print f }' | sort)"
  _drop=""; _evid=""
  while IFS= read -r _f; do
    [ -n "$_f" ] || continue
    _ws="$(printf '%s\n' "$DROWS" | awk -F'\t' -v f="$_f" '$1 == f { print $2 }' | sort -u)"
    _fdone=0
    while IFS= read -r _A; do
      [ -n "$_A" ] && [ "$_fdone" = 0 ] || continue
      _nA="$(printf '%s\n' "$DROWS" | awk -F'\t' -v a="$_A" '$2 == a { n++ } END { print n + 0 }')"
      _rA="$(printf '%s\n' "$DROWS" | awk -F'\t' -v a="$_A" -v f="$_f" '$1 == f && $2 == a { print; exit }')"
      IFS='	' read -r _p _a _ts _sess _tuid _tpath _atr <<RAEOF
$_rA
RAEOF
      [ "$_nA" = 1 ] && [ "$_tuid" != "-" ] && [ "$_atr" = false ] && [ "$_tpath" != "-" ] && [ "$_sess" != "-" ] || continue
      _sd="${_tpath%.jsonl}"
      [ -e "${_sd}/subagents/agent-${_A}.jsonl" ] && continue
      while IFS= read -r _B; do
        [ -n "$_B" ] && [ "$_B" != "$_A" ] || continue
        _bs="$(printf '%s\n' "$DROWS" | awk -F'\t' -v f="$_f" -v b="$_B" '$1 == f && $2 == b { print $4 }' | sort -u)"
        [ "$_bs" = "$_sess" ] || continue
        _blk="$(tu_blocks "${_sd}/subagents/agent-${_B}.jsonl" "$_tuid")"
        [ "$(printf '%s\n' "$_blk" | grep -c .)" = 1 ] || continue
        _bn="${_blk%%	*}"; _bfp="${_blk#*	}"
        case "$_bn" in Edit|Write|MultiEdit) ;; *) continue ;; esac
        [ "$(hook_norm "$_bfp")" = "$_f" ] || continue
        _drop="${_drop}${_f}	${_A}
"
        AL_N=$((AL_N + 1))
        AL_LINES="${AL_LINES}alias: ${_A}'s row on ${_f} (${_ts}, tool_use_id ${_tuid}) is ${_B}'s write; its one tool_use with that id is in ${_sd}/subagents/agent-${_B}.jsonl and ${_A} has no transcript
"
        _fdone=1
        break
      done <<RBEOF
$_ws
RBEOF
    done <<RWEOF
$_ws
RWEOF
  done <<ROEOF
$_ovl
ROEOF
  if [ -n "$_drop" ]; then
    DROWS="$({ printf '%s' "$_drop" | sed 's/^/X\t/'; printf '%s\n' "$DROWS" | sed '/^$/d; s/^/D\t/'; } | awk -F'\t' '
      $1 == "X" { x[$2, $3] = 1; next } !(($2, $3) in x) { print substr($0, 3) }')"
    ROWS="$(printf '%s\n' "$DROWS" | awk -F'\t' 'NF >= 2 { print $1 "\t" $2 }' | sort -u)"
  fi
  # A file still overlapping: name the evidence of every writer whose rows carry the hook's keys.
  _ovl="$(printf '%s\n' "$DROWS" | awk -F'\t' 'NF >= 2 && !(($1, $2) in s) { s[$1, $2] = 1; n[$1]++ } END { for (f in n) if (n[f] > 1) print f }' | sort)"
  while IFS= read -r _f; do
    [ -n "$_f" ] || continue
    _ws="$(printf '%s\n' "$DROWS" | awk -F'\t' -v f="$_f" '$1 == f { print $2 }' | sort -u)"
    while IFS= read -r _A; do
      [ -n "$_A" ] || continue
      _nA="$(printf '%s\n' "$DROWS" | awk -F'\t' -v a="$_A" '$2 == a { n++ } END { print n + 0 }')"
      _rA="$(printf '%s\n' "$DROWS" | awk -F'\t' -v a="$_A" -v f="$_f" '$1 == f && $2 == a && $5 != "-" { print; exit }')"
      [ -n "$_rA" ] || continue
      IFS='	' read -r _p _a _ts _sess _tuid _tpath _atr <<RAEOF
$_rA
RAEOF
      _ex="no transcript_path recorded"; _hold="none"
      if [ "$_tpath" != "-" ]; then
        _sd="${_tpath%.jsonl}"
        if [ -e "${_sd}/subagents/agent-${_A}.jsonl" ]; then _ex="exists (${_sd}/subagents/agent-${_A}.jsonl)"; else _ex="absent (agent_transcript ${_atr} at write time)"; fi
        _hold=""
        while IFS= read -r _B; do
          [ -n "$_B" ] || continue
          _bt="${_sd}/subagents/agent-${_B}.jsonl"
          _c="$(tu_blocks "$_bt" "$_tuid" | grep -c .)" || _c=0
          [ "$_c" -gt 0 ] && _hold="${_hold}${_hold:+, }${_bt} (${_c} block(s))"
        done <<RHEOF
$_ws
RHEOF
        [ -n "$_hold" ] || _hold="no writer's transcript"
      fi
      refuse "${_f}: ${_A}'s row at ${_ts} is not an alias of another writer (tool_use_id ${_tuid}; ${_A}'s transcript ${_ex}; ${_A} has ${_nA} row(s) in the file set; the id is held by ${_hold})"
    done <<RWEOF
$_ws
RWEOF
  done <<ROEOF
$_ovl
ROEOF
fi
# AN EMPTY LEDGER IS DECIDED AFTER THE PARTS ARE READ (BL-807), never refused here: a round in which no
# lane wrote the subject is trivially disjoint, and only the parts' own `edit:` lines can say so.
NOLANE=0; NOLANE_LINE=""
[ -n "$ROWS" ] || NOLANE=1

OVERLAPS="$(printf '%s\n' "$ROWS" | awk -F'\t' '
  { n[$1]++; w[$1] = (w[$1] == "" ? $2 : w[$1] ", " $2) }
  END { for (f in n) if (n[f] > 1) print f "\t" w[f] }' | sort)"
if [ -n "$OVERLAPS" ]; then
  while IFS='	' read -r f w; do
    # Each writer that did not fold as a nested writer, and the ledger that lacked the link.
    _nf="$(printf '%s\n' "$FOLD_WHY" | awk -F'\t' -v w=", ${w}, " 'NF >= 2 && index(w, ", " $1 ", ") { printf "%s%s (%s)", (n++ ? "; " : ""), $1, $2 }')"
    refuse "${f} was written by more than one agent in the window: ${w}${_nf:+; not folded as a nested writer: ${_nf}}"
  done <<OVEOF
$OVERLAPS
OVEOF
fi
WRITERS="$(printf '%s\n' "$ROWS" | awk -F'\t' '{print $2}' | sort -u)"

# --- each part: structured by arm H's own reading, and the FILES its `edit:` lines cite.
# The part is keyed on what it says it EDITED, never on an agent id it reports about itself:
# the ledger's `agent_id` is the harness's attribution, which no dispatched model is shown, so a
# self-reported id could only ever match it by luck (measured on the reference consumer: 1 of 29
# verdict stems carried an `adjudicator_agent_id` equal to the harness id that wrote it).
# A cited token is a path-shaped run ending in a document extension; a `:<line>` suffix, prose
# and backticks around it fall away because the token grammar cannot spell them.
CITES=""
EDITS=""
CF_DEFER=1; [ "$DOCMODE$SUBJMODE$LSEC" = 000 ] && CF_DEFER=0
while IFS= read -r p; do
  [ -n "$p" ] || continue
  part_fields "$p"
  EDITS="${EDITS}$(CF_EDITS=1 checks_field 0 "$p")"
  _pc="$(part_cites "$p")"
  while IFS= read -r _t; do
    [ -n "$_t" ] || continue
    CITES="${CITES}C	$(basename "$p")	${_t}
"
  done <<TOKEOF
${_pc}
TOKEOF
done <<PAREOF
$PARTS
PAREOF

# --- A ROUND IN WHICH NO LANE WROTE THE SUBJECT (BL-807). Accepted only on THREE keys together:
#   1. no in-window row under the artifact path (ROWS empty, decided above);
#   2. no part cites an edited file: every non-escalated entry's `edit:` VALUE is n/a or none as
#      checks_field's val()/kw() read it (EDITS empty), and no token was cited (CITES empty). Keyed on
#      CITES alone it was keyed on TOKENS, and a lane that wrote through Bash with an off-grammar `edit:`
#      (`.../story-2.1` with no extension, prose, `.MD:3`, `.markdown:3`, a cite wrapped onto the next
#      line) cited nothing part_cites can spell and was accepted under a header saying no lane wrote;
#   3. no LANE AGENT has a subject row at ANY time. The lane agents are the writers of the part records
#      themselves (`<repair dir>/<part>.md`, non-recursive, the rows the re-run arm reads), and a subject
#      row is one ROWS' own path filters keep with the time filter dropped, a part record excepted. A
#      lane that wrote and failed to ledger its write cites it (key 2); a lane whose write fell outside a
#      mis-chosen window still holds the row (key 3). Every part must hold a row of its own, or the lane
#      set is not the round's and key 3 would pass over nothing.
# A part citing a file over an empty window falls through to the coverage join, where every citation
# is UNWRITTEN with the ledger's own remedy (BL-803), beside the refusal this line always gave.
if [ "$NOLANE" = 1 ]; then
  if [ -n "$CITES" ] || [ -n "$EDITS" ]; then
    refuse "the ledger records no dispatched write under ${APATH} in [${SINCE}, ${UNTIL}]; disjointness is unproven"
  else
    _nlpx="${SHARD_REL}/${SHARD_DIR##*/}/"
    _nlr="$(jq -rn --arg ap "$APATH" --arg sh "$SHARD_REL" --arg rd "$ROUNDS_REL" --arg doc "$_jdoc" --arg px "$_nlpx" '
      inputs | select(type == "object") | select(.kind == "artifact-write")
       | select((.agent_id // "") != "") | select((.path | type) == "string")
       | (.path | ltrimstr($px)) as $b
       | if (.path | startswith($px)) and ($b | contains("/") | not) and ($b | endswith(".md"))
         then ["P", $b, (.agent_id | tostring)] | @tsv
         elif (.path == $ap or (.path | startswith($ap + "/"))) and ($doc == "1" or ((.path | startswith($sh + "/") or startswith($rd + "/")) | not))
         then ["S", .path, (.agent_id | tostring), (.ts // "-" | tostring)] | @tsv
         else empty end' "$LEDGER" 2>/dev/null)" \
      || die "the write ledger ${LEDGER} does not parse as JSON lines"
    # Subject mode: APATH is the whole state dir, so a subject row is one on the split's own file set
    # (the K, S and O paths ROWS' subject filter reads), never another sprint's or seat's file.
    _nlk=""
    [ "$SUBJMODE" = 1 ] && _nlk="$(printf '%s\n%s\n%s\n' "$SUBJ_SET" "$SUBJ_SECTIONED" "$SUBJ_OUTSIDE" | sed '/^$/d; s/^/K	/')"
    _nlres="$({ printf '%s\n' "$PARTS" | sed '/^$/d; s@.*/@B	@'; printf '%s\n' "$_nlk" | sed '/^$/d'; printf '%s\n' "$_nlr" | sed '/^$/d'; } | awk -F'\t' -v sj="$SUBJMODE" '
      $1 == "B" { pb[++nb] = $2; next }
      $1 == "K" { ks[$2] = 1; next }
      $1 == "P" { has[$2] = 1; la[$3] = 1; next }
      $1 == "S" { if (sj == "1" && !($2 in ks)) next; s[++ns] = $2 "\t" $3 "\t" $4; next }
      END {
        for (i = 1; i <= nb; i++) if (!(pb[i] in has)) print "NOROW\t" pb[i]
        for (i = 1; i <= ns; i++) { split(s[i], f, "\t"); if (f[2] in la) print "WROTE\t" s[i] }
        n = 0; for (a in la) n++; print "LANES\t" n
      }')"
    _nll=0
    while IFS='	' read -r _k _a _b _c; do
      case "$_k" in
        NOROW) refuse "no lane wrote under ${APATH} in the window and no part cites a file, but ${_nlpx}${_a} has no ledger row, so its writer is unknown and cannot be shown to have written nothing; re-dispatch that lane writing its part record through Edit, Write or MultiEdit" ;;
        WROTE) refuse "no lane wrote under ${APATH} in [${SINCE}, ${UNTIL}], but lane agent ${_b} wrote ${_a} at ${_c}, outside that window and cited by no part: take --since from the first lane dispatch and --until from \`date -u\` after the last lane reports, and cite the edit in that lane's part" ;;
        LANES) _nll="$_a" ;;
      esac
    done <<NLEOF
$_nlres
NLEOF
    NOLANE_LINE="no lane wrote the subject: 0 ledger rows under ${APATH} in [${SINCE}, ${UNTIL}], and every part cites no edited file (${_nll} lane agent(s), none with a subject row at any time)"
  fi
fi

# THE COVERAGE JOIN. Ledger side: file -> writers (harness ids). Part side: part -> cited files.
# A cited token resolves to the ledger path it equals or is a `/`-suffix of, so a bare basename,
# a `stories/<file>` spelling and a full `_bmad-output/...` path all land on the same file.
#   UNWRITTEN  a part cites a file no agent wrote under the artifact in the window. This is also
#              how a LOST LEDGER ROW surfaces: the hook's append is silent on failure (it must
#              never block the Edit), so a write it failed to record reads here as a claimed
#              edit with no write, and the join refuses rather than acquits. Its remedy is read
#              from the ledger with the time filter dropped: a write of that path set aside by
#              this join, a last write before --since or a first write after --until is named
#              with its ts and agent, and only a path with no row at all keeps the Bash cause.
#   AMBIG      a cited token matches more than one written file -- the citation names no file.
#   UNCITED    a written file no part cites: its writer delivered no record (the missing shard).
#   DOUBLE     one written file cited by two parts: two records claim one region.
#   SPAN       one part cites files written by two different agents: the part is not one shard.
JOINRES="$({ printf '%s\n' "$ROWS" | awk -F'\t' 'NF >= 2 { print "W\t" $1 "\t" $2 }'
             printf '%s' "$CITES"; } | awk -F'\t' '
  $1 == "W" { if (!($2 in wr)) { np++; P[np] = $2 }
              if (!(($2, $3) in ws)) { ws[$2, $3] = 1; wr[$2] = ($2 in wr) ? wr[$2] " " $3 : $3 }
              next }
  $1 == "C" { part = $2; tok = $3; n = 0; hit = ""
              for (i = 1; i <= np; i++) {
                p = P[i]
                if (p == tok || (length(p) > length(tok) && substr(p, length(p) - length(tok)) == "/" tok)) {
                  n++; hit = (hit == "" ? p : hit " " p) }
              }
              if (n == 0) { print "UNWRITTEN\t" part "\t" tok; next }
              if (n > 1)  { print "AMBIG\t" part "\t" tok "\t" hit; next }
              if (!((hit, part) in cs)) { cs[hit, part] = 1; cov[hit] = (hit in cov) ? cov[hit] " " part : part; ncov[hit]++ }
              k = split(wr[hit], a, " ")
              for (j = 1; j <= k; j++) if (!((part, a[j]) in pw)) {
                pw[part, a[j]] = 1; npw[part]++; pwl[part] = (part in pwl) ? pwl[part] " " a[j] : a[j] }
              next }
  END {
    for (i = 1; i <= np; i++) {
      p = P[i]
      if (!(p in cov)) print "UNCITED\t" p "\t" wr[p]
      else if (ncov[p] > 1) print "DOUBLE\t" p "\t" cov[p]
    }
    for (q in npw) if (npw[q] > 1) print "SPAN\t" q "\t" pwl[q]
  }' | sort)"

# THE UNWRITTEN REMEDY (BL-803). Read only when JOINRES carries an UNWRITTEN row: ONE jq pass over the
# ledger under ROWS' own kind / agent_id / APATH / SHARD_REL-DOCMODE filters, the time filter dropped.
# Each UNWRITTEN token resolves by the coverage join's rule (a path equal to it, or it a `/`-suffix of
# the path); a token resolving to no path or to more than one keeps the two-cause text. For the one
# path P: ASIDE = its earliest in-window row (in the window, yet absent from ROWS: this join set it
# aside); BEFORE = its LATEST row before SINCE; AFTER = its EARLIEST row after UNTIL. `-` is empty.
# Lines: token, P, aside ts, aside agent, before ts, before agent, after ts, after agent.
UW_LOOK=""
_uw="$(printf '%s\n' "$JOINRES" | awk -F'\t' '$1 == "UNWRITTEN" { print $3 }' | sort -u)"
if [ -n "$_uw" ]; then
  UW_LOOK="$({ printf '%s\n' "$_uw" | sed '/^$/d; s/^/T\t/'
               jq -rn --arg ap "$APATH" --arg sh "$SHARD_REL" --arg rd "$ROUNDS_REL" --arg doc "$_jdoc" '
    inputs | select(type == "object") | select(.kind == "artifact-write")
     | select((.agent_id // "") != "") | select((.ts | type) == "string")
     | select(.path == $ap or (.path | startswith($ap + "/")))
     | select($doc == "1" or ((.path | startswith($sh + "/") or startswith($rd + "/")) | not))
     | ["R", .path, (.agent_id | tostring), .ts] | @tsv' "$LEDGER" 2>/dev/null; } | awk -F'\t' -v s="$SINCE" -v u="$UNTIL" '
    $1 == "T" { nt++; TK[nt] = $2; next }
    $1 == "R" { p = $2; ag = $3; ts = $4
                if (!(p in seen)) { seen[p] = 1; np++; P[np] = p }
                if (ts >= s && ts <= u) { if (!(p in at) || ts < at[p]) { at[p] = ts; aa[p] = ag } }
                else if (ts < s)        { if (!(p in bt) || ts > bt[p]) { bt[p] = ts; ba[p] = ag } }
                else                    { if (!(p in ft) || ts < ft[p]) { ft[p] = ts; fa[p] = ag } }
                next }
    function d(x) { return (x == "" ? "-" : x) }
    END {
      for (k = 1; k <= nt; k++) {
        tok = TK[k]; n = 0; hit = ""
        for (i = 1; i <= np; i++) {
          p = P[i]
          if (p == tok || (length(p) > length(tok) && substr(p, length(p) - length(tok)) == "/" tok)) { n++; hit = p }
        }
        if (n != 1) continue
        print tok "\t" hit "\t" d(at[hit]) "\t" d(aa[hit]) "\t" d(bt[hit]) "\t" d(ba[hit]) "\t" d(ft[hit]) "\t" d(fa[hit])
      }
    }')"
fi
unwritten_remedy() { # <token> -> the remedy clause after " -- "
  local _l _x _p _at _aa _bt _ba _ft _fa _r=""
  _l="$(printf '%s\n' "$UW_LOOK" | awk -F'\t' -v t="$1" '$1 == t { print; exit }')"
  if [ -n "$_l" ]; then
    IFS='	' read -r _x _p _at _aa _bt _ba _ft _fa <<UWEOF
$_l
UWEOF
    if [ "$_at" != "-" ]; then
      if [ -n "$RERUN" ]; then
        printf '%s' "${_p} was written in the window at ${_at} by ${_aa}, but this join set that write aside (a --rerun supersedes it): the re-run writes it after its start, or the part stops citing it"
      else
        printf '%s' "${_p} was written in the window at ${_at} by ${_aa}, but this join set that write aside: see the join's other refusal for that file, or the part stops citing it"
      fi
      return 0
    fi
    [ "$_bt" != "-" ] && _r="the ledger's last write of ${_p} was at ${_bt} by ${_ba}, before --since ${SINCE}: the part cites an edit it did not make in this window; rewrite the part record through a re-dispatch writing with Write, an entry whose fix was already in place taking \`edit: n/a\`, then re-run the join with the same --since and a new --until, or re-dispatch that shard if the edit is still owed"
    if [ "$_ft" != "-" ]; then
      _x="the ledger's first write of ${_p} after the window was at ${_ft} by ${_fa}, after --until ${UNTIL}: take a new --until after the shard reports and re-run the join"
      _r="${_r:+${_r}; also }${_x}"
    fi
  fi
  [ -n "$_r" ] || _r="the file was written through Bash or another tool that reaches no Edit matcher, or it was never written; re-dispatch that shard writing through Edit, Write or MultiEdit"
  printf '%s' "$_r"
}

if [ -n "$JOINRES" ]; then
  while IFS='	' read -r kind a b c; do
    case "$kind" in
      UNWRITTEN) refuse "${a} cites ${b}, which no dispatched agent wrote under ${APATH} in the window -- $(unwritten_remedy "$b")" ;;
      AMBIG)     refuse "${a} cites ${b}, which matches more than one written file (${c}); cite the path, not the basename" ;;
      UNCITED)   refuse "${a} was written in the window by ${b} and is cited by no shard record -- a missing shard" ;;
      DOUBLE)    refuse "${a} is cited by more than one shard record (${b}); one file belongs to one shard" ;;
      SPAN)      refuse "${a} cites files written by more than one agent (${b}); a shard record covers one writer's files" ;;
    esac
  done <<JREOF
$JOINRES
JREOF
fi

# A party repair: every entry of every part names the seat finding it applied, resolved on the
# pair (seat file, id). Reported beside every other reason, before anything is assembled.
if [ "$PARTY" = 1 ]; then
  if [ -d "$SEAT_DIR" ]; then
    src_probe
    set --
    while IFS= read -r p; do [ -n "$p" ] && set -- "$@" "$p"; done <<SRCPEOF
$PARTS
SRCPEOF
    src_refusals "$(src_check "$SEAT_DIR" "$@")"
    seat_complete_check "$SEAT_DIR" "$@"
  else
    refuse "no seat files at ${SEAT_DIR}; a party repair's sources resolve there"
  fi
fi

# A coe OPENING-pass repair round (shards/coe-repair-p<O>, parts mode; O is pass 1, or a restarted cycle's first pass, whose
# shards/coe-p<O>/.era partition-document.sh --shard-dir wrote): every entry of every part names the pass-O review finding
# it applied or escalated as `source: <review-shard-file>#<finding-id>`, resolved on the pair against shards/coe-p<O>/, by
# the party round's own resolver. A series whose shards/coe-p<O>/.era lacks the era token (era-token.sh), or at O >= 2 lacks
# the restart marker naming O, reads SKIP, never a refusal. A continuation pass (no .era of its own) is not judged.
COE_DIR="${PA}/s${SPRINT}/shards/coe-p${PASS}"
_coe_owed=0; _coe_serial=0; _coe_open=0
if [ "$PARTY" = 0 ] && [ "$SUBJMODE" = 0 ] && [ "$DOCMODE" = 0 ] && [ "$ARTIFACT" = coe ]; then
  case "$PASS" in 1) _coe_open=1 ;; ''|0*|*[!0-9]*) ;; *) [ -f "${COE_DIR}/.era" ] && _coe_open=1 ;; esac
fi
if [ "$_coe_open" = 1 ]; then
  # A SERIAL opening pass (partition-document.sh --shard-dir wrote shards/coe-p<O>/.era and one adversary wrote the pass)
  # has no review shard: its sources resolve against the pass file itself, and every CRITICAL/MAJOR heading of it must be
  # closed by a repaired or escalated entry (validate-adversarial-convergence.sh arm P1J reads the same keys).
  _coe_sh=0; for _f in "${COE_DIR}"/*.md; do [ -f "$_f" ] && { _coe_sh=1; break; }; done
  if ai_dlc_era_open "${PA}/s${SPRINT}" coe "$PASS" && [ "$AI_DLC_ERA_OPEN" = "$PASS" ] && [ -f "${COE_DIR}/.era" ] \
      && { [ "$PASS" = 1 ] || { [ -n "${AI_DLC_ERA_RESTART:-}" ] && grep -qxF -- "${AI_DLC_ERA_RESTART} ${PASS}" "${COE_DIR}/.era"; }; }; then
    if [ "$_coe_sh" = 1 ]; then _coe_owed=1; else _coe_serial=1; fi
  else echo "COE-SOURCES: SKIP pre-era coe" >&2; fi
fi
if [ "$_coe_owed" = 1 ]; then
  if [ -d "$COE_DIR" ]; then
    SEAT_DIR="$COE_DIR"
    set --
    while IFS= read -r p; do [ -n "$p" ] && set -- "$@" "$p"; done <<COEPEOF
$PARTS
COEPEOF
    src_refusals "$(src_check "$COE_DIR" "$@")"
  else
    refuse "no pass-${PASS} review shards at ${COE_DIR}; a coe pass-${PASS} repair's sources resolve there"
  fi
fi
if [ "$_coe_serial" = 1 ]; then
  _cs_pf="${PA}/s${SPRINT}/coe-adversarial-p${PASS}.md"
  if [ -f "$_cs_pf" ]; then
    _cs_d="$(mktemp -d "${TMPDIR:-/tmp}/join-coeserial.XXXXXX")" || hdie "mktemp failed; the serial coe sources cannot be resolved"
    cp "$_cs_pf" "${_cs_d}/coe-adversarial-p${PASS}.md"
    set --
    while IFS= read -r p; do [ -n "$p" ] && set -- "$@" "$p"; done <<COESPEOF
$PARTS
COESPEOF
    src_refusals "$(src_check "$_cs_d" "$@")"
    # The finding -> entry join: a key is closed by a `source:` token of a repaired or escalated entry.
    _cs_keys="$(awk '
      /SKILL_INVOCATION_PROVENANCE v1/ { skip = 1; next }
      /SKILL_INVOCATION_PROVENANCE_END/ { skip = 0; next }
      skip { next }
      fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
      !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
      fence { next }
      /^## / { fnd = ($0 ~ /^## Findings[ \t]*$/); next }
      /^### / && fnd && ($0 ~ /CRITICAL/ || $0 ~ /MAJOR/) {
        s = $0; sub(/^#+[ \t]+/, "", s); gsub(/[*`_]/, "", s); gsub(/[][]/, "", s); sub(/^[ \t]+/, "", s); sub(/^[Ff]inding[ \t]+/, "", s)
        if (match(s, /^[A-Za-z0-9][A-Za-z0-9.-]*/)) { t = substr(s, 1, RLENGTH); sub(/[.-]+$/, "", t); if (t ~ /[0-9]/ && !seen[t]++) print t }
      }' "$_cs_pf")"
    _cs_closed="$(awk '
      /^### / || /^<!-- shard:/ { src = ""; next }
      /^[[:space:]-]*[*_`]*source[*_`]*:/ { src = $0; sub(/^[^:]*:/, "", src); next }
      /^[[:space:]-]*[*_`]*disposition[*_`]*:/ { v = tolower($0); sub(/^[^:]*:/, "", v); gsub(/[*_`]/, "", v); sub(/^[ \t]+/, "", v); sub(/[^a-z-].*$/, "", v)
        if ((v == "repaired" || v == "escalated") && src != "") { n = split(src, tk, /[[:space:],;]+/); for (i = 1; i <= n; i++) if (tk[i] != "") { b = tk[i]; sub(/^.*\//, "", b); print b } }
        src = ""; next }' "$@")"
    while IFS= read -r _cs_k; do
      [ -n "$_cs_k" ] || continue
      grep -qxF "coe-adversarial-p${PASS}.md#${_cs_k}" <<CSEOF || refuse "coe-adversarial-p${PASS}.md#${_cs_k} is a CRITICAL/MAJOR finding of the serial pass ${PASS} that no repaired or escalated entry names as its source: (the pass-${PASS} join, arm P1J, fails it)"
$_cs_closed
CSEOF
    done <<CSKEOF
$_cs_keys
CSKEOF
    rm -f "${_cs_d}/coe-adversarial-p${PASS}.md"; rmdir "${_cs_d}"
  else
    refuse "no serial pass-${PASS} record at ${_cs_pf}; a serial coe pass-${PASS} repair's sources resolve there"
  fi
fi

# The entry contract over every part, in every mode (BL-519 set-aside).
contract_probe
set --
while IFS= read -r p; do [ -n "$p" ] && set -- "$@" "$p"; done <<CTPEOF
$PARTS
CTPEOF
contract_refusals 0 "$(contract_check 0 "$@")"

# The SPEC render arm (above record_tail), subject mode: only when the split gave the SPEC a part, whose
# memlog SUBJ_SET carries in the ledger spelling. Every other mode prints nothing for it.
SPEC_LINE=""
if [ "$SUBJMODE" = 1 ]; then
  spec_render_probe
  _sm="$(printf '%s\n' "$SUBJ_SET" | awk '/(^|\/)specs\/s[0-9]+\/[^\/]+\/\.memlog\.md$/ { print; exit }')"
  if [ -n "$_sm" ]; then SPEC_DEFER=1; spec_render_check "${STATE_PARENT}${_sm}" ""
    [ ! -f "${STATE_PARENT}${_sm}" ] || spec_write_check "${STATE_PARENT}${_sm}" "$_sm" "$SINCE" "$UNTIL"; SPEC_DEFER=0
  else SPEC_LINE="SPEC-RENDER: SKIP -- the split gave the SPEC no part, so no SPEC was repaired in this join"; fi
elif [ "$DOCMODE" = 0 ] && [ "${ARTIFACT%-serial}" != "$ARTIFACT" ]; then
  # A LANE JOIN (files mode, `<x>-serial`) that wrote the sprint's spec memlog in its window: the render-write arm
  # alone (spec_write_check). A lane join whose window holds no row on that memlog prints nothing for it.
  _sm="$(printf '%s\n' "$ROWS" | awk -F'\t' -v s="s${SPRINT}" '$1 ~ ("(^|/)specs/" s "/[^/]+/\\.memlog\\.md$") { print $1; exit }')"
  if [ -n "$_sm" ] && [ -f "${STATE_PARENT}${_sm}" ]; then
    SPEC_DEFER=1; spec_write_check "${STATE_PARENT}${_sm}" "$_sm" "$SINCE" "$UNTIL"; SPEC_DEFER=0
  fi
fi

PLAN="${SHARD_DIR}/.join-plan"
if [ -e "$OUT" ]; then
  if [ -f "$PLAN" ]; then
    refuse "${OUT} already exists; a join never overwrites a repair record. Its serial plan (every line the join printed after JOINED:, the LANE and FANIN lines included) is in ${PLAN}: read the plan there and dispatch from it, never re-run the join"
  else
    refuse "${OUT} already exists; a join never overwrites a repair record. No plan file is at ${PLAN}, so the join that wrote this record printed its plan only to its own output"
  fi
fi

# THE ROUTE FILE (header 4d), read only by a round-one parts-mode join, and BEFORE anything is written.
FP_FILE="${SHARD_DIR}/.findings-partition"
if [ -e "$FP_FILE" ]; then
  if [ "${ARTIFACT%-serial}" != "$ARTIFACT" ]; then
    refuse "${FP_FILE} exists in a lane round's shard dir: the route file belongs to round one's dir and is never read by a lane join; delete it here"
  else
    FP_PRESENT=1; fp_check "$FP_FILE"
  fi
fi

[ "$refuse_n" -eq 0 ] || exit 2

# --- document mode: assemble BEFORE the record. A refusal here writes nothing -- the assembler
# refuses without touching the document, and no record is written after it.
ASM_LINE=""
SUBJ_BEFORE=""; SUBJ_AFTER=""
if [ "$SUBJMODE" = 1 ]; then
  # The pair separator: `@` only when the sibling merge's --pair-sep exits 0 printing exactly `@`
  # (an old merge prints REFUSED and exits 2); anything else is `=`. Asked once.
  if JR_PS="$(bash "${JR_SCRIPT_DIR}/merge-adversarial-shards.sh" --pair-sep 2>/dev/null)" && [ "$JR_PS" = "@" ]; then JR_SEP='@'; else JR_SEP='='; fi
  SUBJ_BEFORE="$(awk -F'\t' -v sep="$JR_SEP" '$1 == "sha" { printf " %s%s%s", $2, sep, $3 }' "$SUBJ_REC")"
  ASM_LINE="$(bash "$PSUBJ" --assemble "$SHARD_DIR" 2>&1)" || {
    printf '%s\n' "$ASM_LINE" >&2
    die "the sections of the sprint ${SPRINT} subject did not assemble; no repair record was written"
  }
  for _st in product-brief SPEC prd architecture-impact; do
    _rel="$(awk '/REQUIREMENTS_SUBJECT v1/ { inb = 1; next } /REQUIREMENTS_SUBJECT_END/ { inb = 0 } inb && $1 == "file:" && $2 == s { print $3 }' s="$_st" "${JR_ROOT}/${_srm}")"
    [ -n "$_rel" ] || continue
    if command -v shasum >/dev/null 2>&1; then _h="$(shasum -a 256 "${JR_ROOT}/${_rel}" | cut -d' ' -f1)"
    else _h="$(sha256sum "${JR_ROOT}/${_rel}" | cut -d' ' -f1)"; fi
    SUBJ_AFTER="${SUBJ_AFTER} ${_st}${JR_SEP}${_h}"
  done
elif [ "$DOCMODE" = 1 ]; then
  # The document's sha before is the one the split recorded (the bytes the shards were cut from);
  # after is re-hashed off the assembled document, so the record is a J2 repair link.
  DOC_BEFORE="$(awk -F'\t' '$1 == "sha256" { print $2; exit }' "$MANIFEST")"
  ASM_LINE="$(bash "$PARTITION" --assemble "$SHARD_DIR" $([ "$KEEPSEC" = 1 ] && echo --keep) 2>&1)" || {
    printf '%s\n' "$ASM_LINE" >&2
    die "the sections of ${DOC_ABS} did not assemble; no repair record was written"
  }
  if command -v shasum >/dev/null 2>&1; then DOC_AFTER="$(shasum -a 256 "$DOC_ABS" | cut -d' ' -f1)"
  else DOC_AFTER="$(sha256sum "$DOC_ABS" | cut -d' ' -f1)"; fi
  DOC_REL="$(root_rel "$DOC_ABS")"
elif [ "$LSEC" = 1 ]; then
  # The section-lane join: the lanes' copies become the document here, once, and both shas are read off
  # the one line the reassembler prints (`REASSEMBLED:` or, on a rerun, `UNCHANGED:`).
  ASM_LINE="$(bash "$PARTITION" --reassemble "$LSEC_DIR" 2>&1)" || {
    printf '%s\n' "$ASM_LINE" >&2
    die "the section copies under ${APATH} did not reassemble; no repair record was written"
  }
  DOC_AFTER="${ASM_LINE##* sha256=}"; DOC_BEFORE="${DOC_AFTER##* from=}"; DOC_AFTER="${DOC_AFTER%% from=*}"
  [ "${#DOC_BEFORE}" = 64 ] && [ "${#DOC_AFTER}" = 64 ] || die "partition-document.sh --reassemble answered without both shas (${ASM_LINE}); no repair record was written"
  DOC_REL="${ASM_LINE#*: }"; DOC_REL="$(root_rel "${DOC_REL% sha256=*}")"
  # THE REPLAY (header): one validator run over every part. Exit 0 is a pass, a part with no fence included; exit 1
  # beside the validator's own `FAIL: <n> stale` summary is a verdict; anything else is none.
  _dvp=(); while IFS= read -r p; do [ -z "$p" ] || _dvp+=("$p"); done <<DVEOF
$PARTS
DVEOF
  _dvo="$(AI_DLC_PROJECT_ROOT="$JR_ROOT" bash "$DERIVV" "${_dvp[@]}" 2>&1)"; _dvrc=$?
  if [ "$_dvrc" -ne 0 ]; then
    printf '%s\n' "$_dvo" >&2
    _dvn=""
    case "$_dvo" in *"FAIL: "[0-9]*" stale or unrunnable derivation"*) [ "$_dvrc" -ne 1 ] || for p in "${_dvp[@]}"; do
      case "$_dvo" in *"): ${p}:"[0-9]*) _dvn="${_dvn} ${p##*/}" ;; esac; done ;; esac
    [ -n "$_dvn" ] || die "${DOC_REL} is reassembled, and the replay of the lanes' derivations over it gave no verdict (validate-artifact-derivations.sh exit ${_dvrc}, its output above); no repair record was written. Clear the fault, then run this same join again"
    die "${DOC_REL} is reassembled, and these parts of ${SHARD_DIR#"${JR_ROOT}"/} carry a derivation that does not hold over it (each FAIL line above names the part, the line and the command):${_dvn}. No repair record was written. In each named part correct the fence against ${DOC_REL} as it now is, state 'derivations: replayed <n>' and --mark it again; edit neither ${DOC_REL} nor any other part; then run this same join again"
  fi
fi

# --- write the single record every reader globs for.
TMP="${OUT}.join.$$"
{
  echo "# ${ARTIFACT} repair — sprint ${SPRINT}, pass ${PASS} (joined from $(printf '%s\n' "$PARTS" | grep -c .) shard records)"
  echo ""
  echo "Joined by join-remediator-shards.sh from ${SHARD_DIR#"${JR_ROOT}"/}; window ${SINCE} .. ${UNTIL};"
  # A re-run: one owner per file in ITS window, and every re-run's window and superseded writers named.
  _inwin="in that window"
  if [ -n "$RR_LINES" ]; then
    printf '%s' "$RR_LINES"
    echo "one owner per file in its window: a re-run part's cited files from its re-run start, every other file in the window above;"
    echo "earlier writes on re-run files are superseded, and the re-run part accounts for the whole section diff against the split slice;"
    _inwin="in its window"
  fi
  [ -z "$AL_LINES" ] || printf '%s' "$AL_LINES"
  [ -z "$NEST_LINES" ] || printf '%s' "$NEST_LINES"
  if [ "$SUBJMODE" = 1 ]; then
    if [ -n "$NOLANE_LINE" ]; then echo "${NOLANE_LINE};"; else echo "every subject file and section copy was written by exactly one agent ${_inwin};"; fi
    printf '%s\n' "$ASM_LINE" | sed 's/^/partition-subject.sh: /'
    echo ""
    echo "- artifact: ${_srm}"
    echo "- artifact_sha_before:${SUBJ_BEFORE}"
    echo "- artifact_sha_after:${SUBJ_AFTER}"
  elif [ "$DOCMODE" = 1 ]; then
    if [ -n "$NOLANE_LINE" ]; then echo "${NOLANE_LINE};"; else echo "every section under ${APATH} was written by exactly one agent ${_inwin};"; fi
    echo "partition-document.sh: ${ASM_LINE}"
    echo ""
    echo "- artifact: ${DOC_REL}"
    echo "- artifact_sha_before: ${DOC_BEFORE}"
    echo "- artifact_sha_after: ${DOC_AFTER}"
  elif [ "$LSEC" = 1 ]; then
    if [ -n "$NOLANE_LINE" ]; then echo "${NOLANE_LINE};"; else echo "every section copy written under ${APATH} was written by exactly one agent ${_inwin};"; fi
    echo "partition-document.sh: ${ASM_LINE}"
    # An unchanged document is no repair link: an identity triple would stop a chain walk that follows shas.
    if [ "$DOC_BEFORE" != "$DOC_AFTER" ]; then
      echo ""
      echo "- artifact: ${DOC_REL}"
      echo "- artifact_sha_before: ${DOC_BEFORE}"
      echo "- artifact_sha_after: ${DOC_AFTER}"
    fi
  else
    if [ -n "$NOLANE_LINE" ]; then echo "${NOLANE_LINE}."; else echo "every file under ${APATH} outside ${SHARD_REL}/ and ${ROUNDS_REL}/ was written by exactly one agent ${_inwin}."; fi
  fi
  echo ""
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    echo "<!-- shard: $(basename "$p") -->"
    cat "$p"
    echo ""
  done <<CATEOF
$PARTS
CATEOF
} > "$TMP" || { echo "REFUSED: could not write ${TMP}" >&2; exit 2; }
mv "$TMP" "$OUT" || { echo "REFUSED: could not move the joined record into ${OUT}" >&2; exit 2; }
# The program's own seal row: the joined record is sealed, and `--sources`/`--escalations` compare it
# (content-seal.sh, PROGRAM ROWS). A failed append leaves the record with no row, which is never
# compared, so it changes no outcome.
[ -f "$SEAL" ] && { bash "$SEAL" --record "$STATE" program:join-remediator-shards "$OUT" \
  || echo "NOTE: the program seal row for ${OUT} was not appended" >&2; }
_jx=""
[ -z "$RERUN" ] || _jx=", ${RR_SUPERSEDED} superseded rows"
[ "$AL_N" = 0 ] || _jx="${_jx}, ${AL_N} alias rows"
# THE PLAN FILE (header 4c): the lines below are captured once, printed, and written to $PLAN, so a
# lead whose capture of this output is cut short, by a tail for one, reads the plan back from the file.
# The plan: JOINED, then every escalated entry by part and the count; ESCALATED-COUNT, CROSS-COUNT or WORKLIST-COUNT above 0
# dispatches the serial remediator, in every mode, with every ESCALATED: line in its brief
# (_gate-procedures.md, "Adversarial repair dispatch"); then the lanes, except in a lane round
# (an artifact ending -serial). The substitution holds no comment and no case: bash 3.2 ends a
# command substitution at the closing parenthesis of a case pattern.
_plan="$(
echo "JOINED: ${OUT} ($(printf '%s\n' "$PARTS" | grep -c .) parts, $(printf '%s\n' "$WRITERS" | grep -c .) writers${_jx})"
[ -z "$NEST_LINES" ] || printf '%s' "$NEST_LINES"
printf '%s' "$ESC_LINES"
echo "ESCALATED-COUNT: ${ESC_N}"
printf '%s' "$GAP_LINES"
[ "$FP_PRESENT" = 0 ] || echo "CROSS-COUNT: ${FP_N}"
[ "${ARTIFACT%-serial}" = "$ARTIFACT" ] && lane_report
[ -z "$SPEC_LINE" ] || printf '%s\n' "$SPEC_LINE"
[ -z "$SPEC_WLINE" ] || printf '%s\n' "$SPEC_WLINE"
)"; _prc=$?
printf '%s\n' "$_plan"
[ "$_prc" = 0 ] || exit "$_prc"
if printf '%s\n' "$_plan" > "${PLAN}.join.$$" && mv "${PLAN}.join.$$" "$PLAN"; then
  echo "PLAN-FILE: ${PLAN}"
else
  echo "NOTE: the plan file ${PLAN} was not written; the lines above are the only copy of the plan" >&2
fi
exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
join_main "$@"
