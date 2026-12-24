#!/usr/bin/env bash
# merge-adversarial-shards.sh -- join a sharded adversarial pass into the ONE pass file every
# gate reads.
#
# USAGE
#   merge-adversarial-shards.sh <shard-dir>
#   merge-adversarial-shards.sh [--document <path> | --subject <N>] --derived-map <shard-dir>
#                                                   the rows of that mode's map this pass OWES
#                                                   (THE DERIVED SET); a flag, in any position
#   merge-adversarial-shards.sh --derived-set <pass file>   the set a merged pass owed (arm N)
#   merge-adversarial-shards.sh --repair-introduced <pass file>
#                                                   THE REPAIR-INTRODUCED CLASS re-derived; writes
#                                                   nothing (arm R)
#   merge-adversarial-shards.sh --body-counts <pass file>...   per file `<file>\t<C>\t<M>`, its body's
#                                                   CRITICAL and MAJOR finding headings (Check 24)
#   merge-adversarial-shards.sh --batch (derived-set|repair-introduced):<pass file>...
#                                                   those two modes over many files in ONE start: per
#                                                   argument `@@BATCH <n>`, the mode's output, `@@BATCH-END <rc>`
#   merge-adversarial-shards.sh --map <shard-dir>   print `<ordinal>\t<basename>`, one per story,
#                                                   for the lead to put in each shard brief
#   merge-adversarial-shards.sh --document <path> <shard-dir>
#                                                   SECTION mode: one single-file artifact, sharded
#                                                   by the parts partition-document.sh --map prints
#   merge-adversarial-shards.sh --check-header <shard-file> --axis convergence|elicitation
#                                                   ONE shard's header, by the merge's own checks
#                                                   (THE HEADER CHECK, below): exit 0 and nothing
#                                                   printed on pass; exit 1 and the merge's own
#                                                   `REFUSED: <reason>` line on the first failure;
#                                                   exit 2 on bad arguments. Reads no sibling, no
#                                                   harness record and no shard dir, so a delivery
#                                                   join can call it on one file while its agent lives.
#   merge-adversarial-shards.sh --check-keys <pass-file>
#                                                   an UNSHARDED pass the adversary wrote itself (no merge
#                                                   ran check_keys on it): the reservation and key rules of
#                                                   check_keys on the convergence axis; prints KEYS-OK and
#                                                   exits 0, or REFUSED: <reason> and exits 1.
#   merge-adversarial-shards.sh --check-shard-dir <dir>...
#                                                   the DISPATCH-TIME answer for a shard dir a brief
#                                                   names: the merge's placement and name lines on
#                                                   the path string, nothing read; one OK / SKIP /
#                                                   REFUSED line per dir (check_shard_dirs, below)
#   merge-adversarial-shards.sh --check-shard <shard-file> --findings <n>
#                                                   ONE shard at its seal, by the merge's own per-shard
#                                                   checks plus agreement with its SEALED siblings (THE
#                                                   SHARD CHECK, below): exit 0 `SHARD-OK`; 2 one
#                                                   `REFUSED: <reason>` line per refusal; 3 `SKIP: <reason>`;
#                                                   4 a harness fault, no verdict (the shard was never
#                                                   parsed; the mark WARNs and proceeds); 64 bad arguments.
#   Every merge mode (not --map) also reads the three harness records named under THE DISPATCH ID,
#   and refuses a shard set they do not cover: a caller seeding shards by hand seeds the records too.
#
#   <shard-dir> is `<planning>/s<N>/shards/<artifact>-p<M>/`. Everything else is DERIVED from
#   that one path, so the placement cannot be mis-spelled by a caller:
#     stories   <planning>/s<N>/<artifact>/          (the multi-file artifact under review)
#     output    <planning>/s<N>/<artifact>-adversarial-p<M>.md
#   No project root is resolved: the siblings read are the convergence validator and, in
#   section mode, partition-document.sh, both located beside this script (both layouts put them
#   in one directory). A shard's relative `artifact:` is resolved by walking UP from s<N>/ for
#   the first directory it names a file under -- a walk, never a root. The three harness records
#   the dispatch ids come from (THE DISPATCH ID, below) are found the same way: `<planning>` must
#   be named `planning-artifacts`, and the state directory is its parent.
#     write ledger    <planning>/.artifact-writes.jsonl
#     spawn ledger    <state>/spawn-ledger.jsonl
#     probe ledger    <state>/subagent-context.jsonl     (corroborates every meta file; sole source for a pre-upgrade row)
#
# THE DISPATCH ID IS DERIVED, NEVER SELF-REPORTED. A dispatched model cannot know the
#   `tool_use_id` of the Agent call that spawned it, so a shard's own `tool_use_id:` is whatever
#   someone typed. Measured on the reference consumer, sprints 315-319: of 413 convergence shard
#   files, 360 carried a final id written by someone other than the adversary; the lead hand-filled
#   whole shard sets; a hand-copied typo merged; 12 fabricated ids passed the old `toolu_` shape
#   check and 13 carried `NOT_ACCESSIBLE`. So each shard's id is derived from records the harness
#   wrote, in three hops:
#     1. shard -> writing agent: the write ledger's `kind: "artifact-write"` rows whose `path` is
#        `<state-dir-name>/planning-artifacts/s<N>/shards/<artifact>-p<M>/<file>` (the spelling
#        ai-dlc-gate-remediation-guard.sh normalises every payload path to). Each gives `agent_id`.
#     2. agent -> dispatch id: `<transcript_path minus .jsonl>/subagents/agent-<agent_id>.meta.json`,
#        field `toolUseId`, from that row's own `transcript_path`. A row with no `transcript_path`
#        (written before the hook recorded one) falls back to the probe ledger's `agent_id ->
#        tool_use_id` row, and to nothing else.
#     3. dispatch id -> role: every spawn-ledger row carrying that `tool_use_id` names role
#        `adversary`.
#   THE META FILE IS CORROBORATED. The lead can Write `agent-<id>.meta.json`; it cannot Write the
#   probe ledger, a guarded root that ai-dlc-subagent-probe.sh fills at SubagentStop with the
#   `toolUseId` it read from that same meta file. So a credited writer resolved through its meta file
#   must also have a probe row, and every probe row for it must carry the meta's id (a writer --rerun
#   supersedes is held to the second half only; see RE-DISPATCH). Measured on the reference
#   consumer: 44 of 44 shard writers resolved through a meta file had a probe row carrying the same id,
#   and 0 of the 732 agents with a row on an adversary shard lacked a probe row. The probe row
#   lands after the agent's last write (p50 7s, p99 52s, max 150s on that corpus). A `sha=` seal is
#   DELIVERED with no window (wait-for-deliverable.sh), so the merge can run ahead of the row; the
#   refusal then names the wait. The hook has silent no-row paths (unreadable transcript, peak 0, no
#   jq), so an absent row on a CREDITED writer is refused, never trusted: merge once the adversary
#   has stopped, and if it has stopped with no row, re-dispatch the shard and merge with --rerun,
#   which makes the row-less writer a superseded one (RE-DISPATCH, below).
#   REFUSED (exit 2, nothing written): a shard with no write-ledger row; a writer whose meta file
#   or `toolUseId` is absent; a writer whose meta file names a dispatch the probe ledger has no row
#   for, or names another dispatch than its probe rows; a pre-upgrade writer with no probe row; a
#   dispatch id with no spawn row; a writer of any role other than `adversary` (a remediator, an sm,
#   ...); two or more adversary dispatches writing one shard; one dispatch deriving for two shards;
#   one dispatch writing in this shard dir and under any OTHER `shards/<x>-p<M>/` dir a merge can read
#   (ONE DISPATCH, ONE SHARD DIR, below, names the two shapes none can); a row under
#   this shard dir written in ANOTHER TREE (ONE TREE, below); and a self-reported id that is REAL
#   (`DISPATCH_ID_ERE`, declared beside the ceilings in validate-adversarial-convergence.sh and read
#   from there: `toolu_` and 24 base64url characters, `toolu_` with 13 digits and a counter, or `call_`
#   and 32 hex characters under a local-model lead) and differs from the derived one. Any other self
#   value -- `NOT_ACCESSIBLE`, `unavailable`, absent, or a fabricated `toolu_cross1_g1_dispatch` -- is
#   ignored: the derived id is written. NOTHING FALLS BACK TO THE SELF-REPORT. There is no
#   zero-writer refusal of its own: a shard with no writer has no row, and a shard whose writers
#   are all of another role is refused on the role.
#   The merged `tool_use_id` is the derived id of the first cross shard, and `shard_tool_use_ids`
#   lists the derived ids.
#   THE CONTENT SEAL. A shard whose bytes differ from its newest `kind: "content-seal"` row (taken
#   by ai-dlc-content-seal.sh after every Write or Edit) is REFUSED, naming that row's writer and the
#   remedy; a shard with no seal row is not compared. content-seal.sh owns the set and the check.
#   THE MARKER ADMISSION (BL-750). A marked shard is also handed to `content-seal.sh --admit-marker`:
#   a bare `seat-complete:` line (no `sha=`) merges only while the installed role file its seat names
#   is in the legacy state, and a `sha=` marker must match the body above it. content-seal.sh owns it.
#   A shard whose LAST TOOL seal row (actor `agent` or `session`, in file order; program rows such as
#   `--mark`'s skipped; `content-seal.sh --last-tool-row`, one call over all shards) is the top-level
#   session's is REFUSED in the same phase, naming its tool and ts and the remedy: re-dispatch the
#   adversary and merge with `--rerun <shard>.md@<ISO>`. A later agent row clears it. A shard with no
#   tool row is not judged. An agent-teams teammate writes with no `agent_id` and so reads as `session`
#   here; such a shard is already refused at the write-ledger join, whose rows need an agent_id, so this
#   adds no new refusal for it.
#   LIMITS. A shard written with Bash (a redirect, `sed -i`, a script's open) leaves no row and is
#   refused: write shards with Write or Edit. A shard AMENDED with Bash after a Write is refused by
#   the seal. A row is an ATTEMPT recorded at PreToolUse, not proof
#   that the recorded agent authored the bytes on disk. A lead Bash write to any of the three
#   records, or to `subagent-context.jsonl`, can forge the join; the hook denies Write/Edit to all
#   four, and BL-530's second half owns the Bash floor. No second ledger is kept here.
#   Rows are keyed on the FULL path under this shard dir (the prefix above), never on a basename:
#   a row for `2.md` under another shard dir or another sprint is not a row for this shard.
#   ONE DISPATCH, ONE SHARD DIR: the agents with a row in this dir, superseded writers included, are
#   then looked up across the whole write ledger, and a row of theirs under another `shards/*-p<M>/`
#   dir refuses. Rows outside every `-p<M>` dir are not read, so a `.draft` beside its shard is this
#   dir's. Nor is a row under `<state>/planning-artifacts/s<N>/rounds/` read, whatever directories it
#   names below that: no merge reads `rounds/`, so nothing written there is a shard of a second merge.
#   Nor is a file directly under `<state>/planning-artifacts/s<N>/shards/<x>-adversarial-p<M>/`: merge_name
#   refuses that dir name in every mode that reads a `-p<M>` dir, so no merge can deliver a row there. A
#   writer that first wrote under the misnamed dir and then under the right one merges.
#   LIMIT: a row in a misnamed dir of any other shape still refuses.
#   False-positive set, measured on the reference consumer's ledger as it stood, `rounds/` rows left
#   out: 28 agents have rows under two or more `-p<M>` dirs. 7 are adversaries, each of which wrote under
#   `architecture-adversarial-p1/` and then under `architecture-p1/`; the exclusion above exempts all 7.
#   The other 21 are remediators and remain: the role hop refuses one that wrote a shard first, and one
#   with only a `.draft` row in this dir reaches this check. The write ledger is transient, so that is one
#   snapshot and a floor, not a census.
#   THE WAY FORWARD, stated by the refusal itself: a ledger row never expires and --rerun still reads a
#   superseded writer's rows, so no option of this script and no file deletion clears the refusal. The pass is
#   re-dispatched to NEW adversaries under the next unused pass number, in the dir `partition-document.sh
#   --shard-dir` prints for it, and that dir is merged; the refused number keeps no pass file.
#   LIMIT: an elicitation round (--subject <N> --elicitation) has one fixed dir and no pass number, so its
#   refusal states no way forward.
#   ONE TREE. A row's `path` is normalised to start at the state dir's name, so a write to a
#   worktree's or a scratch clone's copy of this shard reads byte-identical to one in this tree. The
#   hook records `root`, the physical directory holding the state dir the write landed in; a row
#   under this shard dir whose `root` is not this tree's is refused by name. A row with no `root`
#   predates the field and is read as this tree's, so a ledger written before it still merges.
#   The meta file supplies the id whenever the row carries `transcript_path`, and the probe ledger
#   corroborates it (above); the probe row SUPPLIES the id only for a row without one. A dispatch id with two spawn rows is refused if ANY of
#   them names a role other than `adversary`.
#
# RE-DISPATCH OF ONE SHARD -- `--rerun <shard>.md@<ISO>`, repeatable; every merge mode.
#   Write-ledger rows never expire, so when the lead re-dispatches a stalled adversary the shard
#   carries rows from two dispatches and the join above refuses it as two adversaries. The grammar
#   and messages parallel `join-remediator-shards.sh --rerun`. For each named shard P with start S:
#   - rows on P with ts < S are dropped; their writers are P's SUPERSEDED writers. Rows on `P.draft`
#     (the adversary's draft path) are never dropped and never credit a writer: the join keys rows on
#     the exact file, so a draft row is read only by the superseded-writer checks below and by
#     NOADM. Every refusal of the join then runs unchanged on the narrowed rows, so P needs exactly
#     one adversary dispatch writing it at or after S, and that dispatch must have written no other
#     shard.
#   - Every superseded writer is resolved through the same chain as a shard writer (meta file or
#     probe row, the spawn ledger), and refused unless it is an `adversary` dispatch: a non-adversary
#     write on a shard is a role violation, not a stale dispatch. Its probe corroboration is
#     EQUALITY ONLY: a stalled adversary never reached SubagentStop, so it has no probe row, and
#     requiring one would make a re-dispatched shard unmergeable. A probe row it does have must carry
#     its meta file's id.
#     RESIDUAL, ACQUITTED: a forged meta on a superseded writer that never stopped resolves to
#     whatever dispatch id the lead typed into it, so a non-adversary that never reached SubagentStop
#     can be passed off as an adversary and set aside. Narrower than before this check existed,
#     which acquitted every superseded writer whatever its role.
#   - Refused: <ISO> malformed; P not a shard in the dir; P named twice; a superseded writer with
#     ANY row in the shard dir on a file other than P or `P.draft` (it was not only P's writer --
#     another shard's adversary that edited P is a cross-shard write, never a stale dispatch); a
#     superseded writer with any row on P at or after S (the re-run is a NEW dispatch, never one of
#     the writers it supersedes); an S further than BACKDATE_TOL_S (read from
#     validate-artifact-budget.sh, the BACKDATED arm's own tolerance) from any spawn-ledger `ts` of
#     the dispatch the join credits for P, or a `ts` that does not parse. `--map` with `--rerun` is
#     refused.
#   - DOUBLE-WRITE (BL-946): NO START IS ADMISSIBLE. Over the write rows on P, WRITERS(P) are the agents
#     with a row on exact P (a draft-only agent is not one); first(W) is over W's P rows, last(o) over
#     o's P and `P.draft` rows. NOADM(P) holds iff P has two or more writers and none, W, has
#     first(W) > last(o) for every other writer o (strict, as ISO strings). Then every start fails, on
#     SAME or on the two-dispatch refusal, because a writer kept writing after another writer's first
#     row: a stop directive not honored. The merge says so in one line, `REFUSED: DOUBLE-WRITE <P>:`,
#     exit 2, nothing written, naming each writer's first..last, the agent of P's last agent seal row
#     (the bytes on disk; "no agent seal row" when there is none, and a separate wording when
#     content-seal.sh is absent), and the remedy: preserve P's bytes, confirm every writer stopped,
#     re-dispatch a NEW adversary, merge with --rerun P@<its dispatched-at>, and disclose that the
#     merged shard is not independent if the new seat read the preserved bytes. It is decided at ONE
#     site, the join's two-dispatch test, in every mode, after every writer of P is resolved, so a
#     role violation or an unstopped writer keeps its own message. Under --rerun, a SAME on a NOADM
#     shard leaves P un-narrowed so that site decides; an OUT is still printed first. A shard where
#     some start is admissible keeps SAME and the two-dispatch message byte-identical. Not collected
#     under --dry-run. The ts it needs are read only once the join has found two dispatches.
#     RESIDUAL: NOADM ignores the BL-598 binding. When another writer's last row falls after W's spawn
#     plus BACKDATE_TOL_S but before W's first write, a start passes the arithmetic and none passes the
#     binding, so the lead still gets SAME or FAR, not DOUBLE-WRITE. NOADM is a subset of "no start":
#     it never claims no start falsely, and it does not catch every no-start case.
#   - The merged block adds one `rerun: <shard> since <S>; superseded: <agent ids> (<n> rows,
#     <first>..<last>)` line per re-run after `shard_tool_use_ids:`, and MERGED adds `superseded=<n>`.
#   S is the re-dispatch's dispatched-at, and is checked against the time its dispatch recorded, so a
#   typed S binds to nothing (BL-598). Without --rerun nothing above runs and the output is the
#   bytes it was.
#
# THE INVOKED_AT BOUND. A shard's self-reported invoked_at is the one value the merge copies into the
#   pass that Check 24's arm G orders the series by, so it is bounded, in every mode, by two records
#   the harness wrote and the shard did not. EARLY: no more than BACKDATE_TOL_S (validate-artifact-
#   budget.sh, read on every merge) before the EARLIEST spawn-ledger `ts` of the dispatch the join
#   credited, the PreToolUse instant ai-dlc-dispatch-guard.sh records before the adversary exists.
#   LATE: no more than BACKDATE_TOL_S after the LAST write-ledger row the credited writers have on
#   the shard, since an adversary starts before its last write. The last row and not the earliest:
#   an adversary that writes a draft and stamps the start afterwards is honest, and an earliest-row
#   bound refused 127 such shards in the reference consumer where the last-row bound refuses 16.
#   The shard file's mtime is not read: a checkout resets it (412 of 586 reference-consumer shards
#   share five checkout instants). Each refusal names the shard, both times, the tolerance and the
#   remedy (re-dispatch, then --rerun). THE LEGACY BOUNDARY: a verdict REFUSES only when a spawn row
#   of the credited dispatch carries `invoked_bound: true`, which the guard writes and a shard cannot;
#   a dispatch an older guard recorded is printed as `WARN:` on stderr naming the shard and both
#   times, and merges. With no spawn row, or no credited write row, that side is not judged (the
#   dispatch-id refusals own a missing record).
#
# THE DERIVED SET (BL-911). Where the installed rulebook above the sprint
#   (`.claude/skills/ai-dlc/steps/_gate-procedures.md`, first found walking up) carries the era token
#   (ERA_TOKEN, declared in validate-adversarial-convergence.sh and read from there), a convergence pass
#   M with a series predecessor (the HIGHEST earlier `<artifact>-adversarial-p<k>.md`, never literal
#   M-1) has a derived set, and the merge stamps it.
#     files     (stories) NEVER narrowed: pass M owes the FULL map, with the `full width:` reason
#               FILES_FULL_WHY. --derived-set judges a pass that dispatched every ordinal of its map by
#               that rule, and any other files pass (an older engine's narrowed one) by the older
#               derivation: a story is owed when its disk sha differs from the predecessor's
#               `<stem>=<sha>` (keyed on story BASENAME, rendered onto this pass's ordinals) or the
#               predecessor's CRITICAL and MAJOR findings cite it.
#     document, subject  owe only: the parts whose BYTES changed since the predecessor notarized them,
#               the parts the predecessor's CRITICAL and MAJOR findings cite (on their own `stories:`
#               lines, through the predecessor's embedded `## Shard ordinal map`, whatever their
#               disposition), and the cross shard. Narrowed by PART CONTENT: every such convergence
#               pass notarizes `part_sha:`, one `<ordinal>=<sha256>` per map row (partition-document.sh --part-sha, the bytes --split
#               would cut), so no pre-repair snapshot is kept. A part is unchanged only when its digest
#               (subject: (file, digest)) occurs exactly once in the predecessor's list and once in this
#               pass's; a boundary that shifted, a renamed or new section and both copies of a duplicate
#               are owed. Cited parts map forward by that unique digest. The pass also notarizes
#               `part_run:`, the parts holding the pieces of one cut table (`-`, or runs of two or more
#               ordinals joined by `,`, runs joined by `;`), printed by the same --part-sha that cuts the
#               table; a run is owed whole when any member is. No heading is read.
#   A file outside every part (an epic, a spine, a PRD outside the subject) widens nothing: the cross
#   shard reads the whole subject. FAIL TOWARD FULL WIDTH: an unreadable predecessor map, sha list
#   or findings (declared counts that disagree with the headed findings, a finding with other
#   than one citation line) owes the full map, never cross-only. A document or subject pass also owes
#   the full map, with a `full width:` reason on the derived header, when the predecessor carries no
#   `part_sha:` or no `part_run:` (an older engine merged it), the pass's own lists are absent
#   (--derived-set), either list is malformed or not joinable to its map, or the series is LEGACY or
#   NOTOKEN under NARROW_ERA_TOKEN.
#   The merge then REFUSES a shard outside the derived set (reachable in document and subject mode
#   only) and a missing derived shard, notarizes the disk sha of EVERY stem in files mode so F4,
#   REVERT_REPAIR and sha_key see a whole list, and writes `shard_set_derived_from: <predecessor
#   basename>`. A files-mode first pass, elicitation, and a
#   files-mode tree whose rulebook lacks the token are unchanged byte for byte (a later convergence pass
#   carries THE REPAIR-INTRODUCED CLASS's header lines in every mode and era); a document or subject
#   convergence pass ALWAYS carries `part_sha:` and `part_run:`, in every era, first pass included.
#   THE ERA is the convergence validator's era_resolve, extracted (d_era_load), keyed on the series'
#   FIRST pass: the merge stamps exactly where arm N binds, and a LEGACY series keeps the full map. The
#   document and subject narrowing is a SECOND era, the same era_resolve asked with NARROW_ERA_TOKEN (d_nera).
#   `--derived-map` (a flag on files mode, `--document` and `--subject`, in any position) prints the
#   derived rows of the map that mode prints (in files mode the whole map, under a `# derived from
#   <predecessor> (full width: ...)` header) -- the lead's dispatch list; `--map` is unchanged, so its
#   other callers (party rounds, sprint review) keep the full map;
#   `--derived-set <pass file>` recomputes the set pass M owed from its own notarized record (arm N).
#
# THE SERIES STEM IS NOT THE ARTIFACT. A shard dir whose <artifact> ends in `-adversarial`
#   (`shards/coe-adversarial-p1/`) names the SERIAL file's stem, not the artifact, and was merged
#   silently into `coe-adversarial-adversarial-p1.md`, a series no gate reads. It is REFUSED
#   right after <artifact> is derived, in every mode, before anything is read or written.
#   False-positive set: 0 of the 82 shard directories on disk in the reference consumer (75
#   committed) end in `-adversarial-p<M>`, against 73 ending in `-p<M>` as the control. Narrowing: the test keys on the stem SUFFIX only, so a stem that merely
#   contains the word (`adversarial-notes-p1`) stays legal. Limit: it does not catch the
#   full-step-name shape (`carry-over-evaluation-p<M>`), which the generic `<artifact>` of
#   `_gate-procedures.md` literally yields; the step file names the `coe` stem for that.
#
# SECTION MODE (--document)
#   The unit is a SECTION of one document, not a story file. The ordinal set is the parts
#   `partition-document.sh --map <path>` prints -- never a listing of the shard directory -- and a
#   document it calls SERIAL is REFUSED: a SERIAL document is reviewed by one adversary, so a
#   shard set for it is a dispatch that should not have happened. The shard set, the finding
#   partition, the count check, the sums and the recomputed verdict are the files-mode ones
#   below, with three differences:
#     citation   each finding carries exactly one `sections: <ordinal>[, ...]`; a `stories:`
#                line is REFUSED by its own guard, which runs before the one-citation count --
#                a finding carrying one of each passes the count and is refused only there.
#     sha        EVERY shard, cross included, reviewed the whole document and notarizes the
#                sha256 of the whole document, which must equal the bytes on disk; the merged
#                block carries that ONE `artifact_sha`, because the convergence validator's
#                arms read one sha per pass.
#     artifact   every shard's `artifact:` must resolve to the same absolute path as
#                --document; the same bytes under another name are another artifact.
#   The merged block adds `shard_wall: <key>=<invoked_at>/<mtime> ...`, each shard's claimed
#   start and its file's modification time (UTC), so the wall clock a section fan-out actually
#   bought is readable from the pass file rather than argued about.
#
# SUBJECT MODE (--subject <N> [--base <sha>] [--elicitation] <shard-dir>)
#   The requirements step's SUBJECT -- brief, SPEC, PRD, architecture-impact, mapped over what
#   changed since one base -- reviewed as one artifact. The ordinal set is the parts
#   `partition-subject.sh --map <N> --manifest <s<N>/requirements-subject.md>` prints, and the base
#   is the one that manifest RECORDS: this merge never derives a base and never writes the
#   manifest (no manifest refuses). `--base` is an assertion against it. A subject the map calls
#   SERIAL is refused, as a SERIAL document is: one adversary writes that pass itself.
#     shard dir  `s<N>/shards/requirements-p<M>/` -> `s<N>/requirements-adversarial-p<M>.md`;
#                with --elicitation `s<N>/shards/requirements-elicitation/` ->
#                `s<N>/requirements-elicitation.md`. The sprint in the path must be <N>.
#     citation   `sections: <ordinal>[, ...]`, the document-mode grammar over SUBJECT ordinals.
#     sha        every shard notarizes `artifact_sha:` as `<stem>=<sha>` for ALL FOUR subject
#                stems (any order), each equal to that file on disk; the merged block carries the
#                list in subject order. `artifact:` must resolve to the subject manifest.
#     elicitation  no shard may carry `verdict:` and the merge writes none -- elicitation is not
#                a convergence pass -- and every shard declares `skill: bmad-advanced-elicitation`.
#   `--document` and files mode REFUSE a shard dir named `requirements-p<M>`, so subject mode is
#   the only writer of that series.
#
# WHY IT EXISTS
#   A multi-file artifact is reviewed by one adversary per story ORDINAL plus one cross-story
#   adversary. Each writes a shard; the convergence validator, the hooks and every other
#   reader keep reading exactly one `<artifact>-adversarial-p<M>.md`. This script is the
#   deterministic JOIN that writes it. Shard verdicts are ADVISORY: the merged verdict is
#   RECOMPUTED from the summed residue, because three shards each holding 2 blocking MAJOR
#   may each honestly stamp EXIT_CONDITION_MET while the artifact holds 6.
#
# SHARD FILES (non-recursive, `<shard-dir>/*`)
#   `<ordinal>.md` one per story, plus the CROSS SHARDS in one of two shapes, both accepted at ANY
#   K and never mixed. The DISPATCHED shape is ONE cross adversary reading every unit, writing
#   `cross.md`. The GROUPED shape (the dispatch before that, still merged) is one shard per row of
#   `partition-document.sh --cross-groups <K>` (K = the unit count, in EVERY mode), named
#   `cross-<g>.md` -- and `cross.md` iff that table has exactly one row (G=1, i.e. K=2). The
#   table is read from that one speller, never restated here. A grouped set must be complete; a
#   partial `cross-<g>` set, a `cross-<g>` the table does not print, `cross.md` beside any
#   `cross-<g>.md`, and `cross-<g>.md` when G=1 are each REFUSED. Every reader takes the DELIVERED
#   shape: a lone `cross.md` is the one cross key, its first shard and the owner of every cross
#   finding. Any other non-dot entry is REFUSED -- a
#   re-dispatch written beside the original must not be silently ignored. The one exception is
#   `<shard name>.draft` where `<shard name>` is itself a valid shard name (`2.md.draft`,
#   `cross-1.md.draft`): the adversary's unfinished copy, which the write ledger already accepts
#   beside its shard (RE-DISPATCH, and ONE DISPATCH, ONE SHARD DIR). It is skipped and reported on
#   stderr as `NOTE: ignored draft <name>`, never read and never merged. `notes.md`, and a draft of a
#   name that is no shard, still refuse.
#
# THE OWNER RULE. The cross groups overlap (every unordered pair of units is in at least one
#   group, some pairs in several), so a finding two groups both see would be summed twice. Each
#   cross finding has one owner, the group `partition-document.sh --cross-owner <K> <cited
#   ordinals>` names. A cross shard reads the WHOLE document and may cite any ordinal, so a
#   finding outside its owner's shard is accepted, and REFUSED only when the owner's shard
#   carries a finding citing the IDENTICAL set -- the one case the two are the same finding.
#
# SEAT-COMPLETE. A shard dispatched under the early-write brief ends, as its LAST NON-BLANK line,
#   in `seat-complete: <step> adversary <shard> findings=<n>`, written once as its final write.
#   If ANY shard in the directory ends in that line, every shard must, and one
#   that does not is REFUSED as unfinished; a marker whose `findings=<n>` differs from the
#   findings parsed in its shard is REFUSED as truncated. Keyed on the marker's
#   presence in the directory, not on an install stamp: this merge resolves no root and reads no
#   git, and a directory whose shards predate the brief carries no marker anywhere and merges as
#   before. Its limit: a set in which NO shard has finished yet carries no marker either, so this
#   is the belt; `wait-for-deliverable.sh --complete` at the join is the braces. The marker line is
#   dropped from the merged body.
#   THE KEY IS THE ORDINAL, NEVER THE FILENAME. Every `*.md` directly in
#   `<planning>/s<N>/<artifact>/` is a story whatever it is called (`story-<n>-`, `story-<e>-<n>-`,
#   `bug-`, `hotfix-`, ...); its ordinal is its 1-based position in the `LC_ALL=C` sorted listing,
#   zero-padded to the width of the story count K (`01.md` .. `12.md`). A slug never reaches a
#   shard path, because a slug can carry a sprint token the consumer's push guard refuses.
#   Ordinals compare numerically (`1.md` and `01.md` are the same shard, so both is a duplicate).
#
# REFUSED KEYS: a shard ordinal outside 1..K, a duplicate shard, a missing ordinal or cross
#   shard, an unreadable story file, fewer than two story files (a one-file artifact is never
#   sharded), a cross shard the group table does not name, and a shard-directory entry that is
#   none of `<digits>.md`, `cross.md`, `cross-<digits>.md`.
#
# THE HEADER CHECK (check_header; `--check-header` runs it on one file, the merge loop calls the
#   same functions at their own sites, so one source decides both and a shard defective twice prints
#   the refusal it always printed). Per shard: exactly one provenance block; integer
#   findings_critical and findings_major, prior_scope and underived within them; on the convergence
#   axis a verdict of EXIT_CONDITION_MET / EXIT_CONDITION_NOT_MET / DIVERGENT_HARD_BLOCK (so
#   `PENDING-LEAD`, absent, or the template's `<EXIT_CONDITION_MET|...>` placeholder fails), on the
#   elicitation axis no verdict and `skill: bmad-advanced-elicitation`; invoked_at per RE_ISO;
#   skill, mode and lead_role each present and not an unfilled `<...>` placeholder; the
#   CRITICAL/MAJOR heading counts; the `### ` reservation (FINDING GRAMMAR); THE FINDING ID; and, when the shard
#   ends in `seat-complete: ... findings=<n>`, that <n> equals the findings parsed.
#   MERGE-ONLY, never in --check-header: the derived dispatch id and the self-reported tool_use_id
#   (they need the harness records), the same skill/mode/lead_role across shards, a unique id per
#   shard, the mode-dependent artifact/artifact_sha checks (they need the map, the stories or the
#   document), citations against the ordinal set, and the seat-complete set rule.
#
# THE SHARD CHECK (--check-shard <shard-file> --findings <n>; BL-974). wait-for-deliverable.sh --mark runs it
#   on the snapshot it is about to seal, so a shard the merge would refuse is fixed while its adversary lives,
#   never by a resume after the merge. It reads the shard's bytes from $AI_DLC_CHECK_BYTES when that names a
#   readable file (the mark's snapshot plus its provisional marker), else from <shard-file>; everything else
#   is derived from <shard-file>'s PATH as a merge derives it from <shard-dir> (merge_locate, the
#   `<artifact>-p<M>` parse), and every message names <shard-file>, never the bytes file.
#     mode      `requirements-elicitation` -> subject mode, elicitation axis; `requirements-p<M>` -> subject
#               mode (the manifest s<N>/requirements-subject.md, its two stems); files mode (its ordinal
#               map) only when s<N>/ holds a directory entry spelled EXACTLY <artifact>, compared byte for
#               byte against the listing (never `[ -d ]` alone, which on a case-insensitive filesystem reads
#               s<N>/architecture-spine/ for ARCHITECTURE-SPINE), holding two or more story files; otherwise
#               document mode, whose document is the shard's own `artifact:` and must partition
#               (partition-document.sh --map exits 0). Citation axis as the merge: `stories:` in files
#               mode, `sections:` otherwise.
#     SKIP      exit 3, never a refusal, for what is dir-level or not this shard's to decide: a placement
#               merge_locate refuses, a dir name that is not `<artifact>-p<M>`, the series stem
#               (`<x>-adversarial-p<M>`), a repair or resolution series (the convergence validator's
#               exclusions), no subject resolvable (no manifest; fewer than two stories; no partitioning
#               document), a file that is not a shard name, a `.draft`, an ordinal outside 1..K; and a
#               file carrying NO provenance block at all (0 openings, 0 closings) in a dir that resolves no
#               mode, a repair-style part (stories-fences-p<M>, <artifact>-amend-p<M>). A half block in such
#               a dir (one opening or one closing without the other) still refuses.
#   THE SELF-ONLY CHECKS RUN BEFORE ANY SUBJECT IS DERIVED, so a SKIP for the subject never hides them
#   (only what holds no adversary shard -- a draft, a non-shard name, a placement merge_locate refuses, a
#   dir that is not `<artifact>-p<M>`, the series stem, a repair or resolution series -- SKIPs first): every one
#   below except check_shard_artifact. A refusal among them is REFUSED (exit 2); only when they all pass
#   does an unresolvable subject SKIP (exit 3), and the SKIP line names the checks that ran. The
#   citation token is read off the path; where no merge mode names it, the cite-line check is not run.
#   It runs, on SELF ONLY: check_header, unchanged (a provenance block-count failure prints that one line
#   and stops, as it skips the rest of the shard in the merge loop); the marker count against --findings
#   <n> when the bytes end in no marker (check_marker); check_cite_lines for every finding; and, in files
#   and subject mode, check_shard_artifact. check_cite_lines and check_shard_artifact are the merge loop's
#   own lines, moved into functions the loop calls at the sites they stood, so one source decides both.
#   NEW CODE, not a moved merge line: skill, mode and lead_role agreement against the SEALED siblings in
#   the dir, self and drafts excluded. A sibling is sealed when its last non-blank line is a
#   `seat-complete: ` marker carrying `sha=` and content-seal.sh --admit-marker admits it (the merge's own
#   marker admission). Self is compared with the merge loop's raw string test; whichever shard sealed first
#   sets the spelling, in both directions (`requirements` against a sealed `requirements.md`, and the
#   reverse). Sealed siblings disagreeing among themselves: `WARN:` on stderr, pass. None sealed: pass. The
#   merge does not normalise lead_role; what it accepts is unchanged.
#   MERGE-ONLY, never at --check-shard, each with the count of resumes it caused in the BL-974 population
#   (graph s321-s322 subagent transcripts, 23 in scope): the INVOKED_AT BOUND 1 (it needs the credited
#   dispatch's spawn rows); the derived dispatch id, the self-reported tool_use_id and the unique id 0 (the
#   probe row lands at SubagentStop, after the mark); the content-seal, marker-admission and last-tool-row
#   phases 0; the shard-set walk and missing shards 0; the cross OWNER RULE 0; the seat-complete set rule
#   0; the summed verdict 0; an existing output that differs 0; and in document mode the artifact /
#   artifact_sha checks 0 (the document is a merge's caller argument).
#   COMMENTS ARE STRIPPED, per `provenance-block.json` `parser.comments`, spelled as
#   validate-provenance-block.sh spells it (`\s+#.*$`): parse_shard cuts `[ \t]+#.*$` from the RAW
#   value, before the leading trim, so `findings_major: 2 # x` reads 2, `verdict: EXIT_CONDITION_MET # x`
#   reads EXIT_CONDITION_MET, and `verdict:   # none` reads empty (refused as `<none>`). Whitespace
#   before `#` is required: `findings_major: 1#x` is still not an integer and `artifact_sha: abc#def`
#   is untouched. One site, so every header field goes through it. Downstream: a commented real
#   `tool_use_id` is now compared with the derived id (as it should be), and the skill, mode,
#   lead_role and resolves_divergence values the merge writes carry no comment.
#
# FINDING GRAMMAR (the partition this script checks; `adversary.md` cites it, not restates it)
#   A finding is a `### ` heading carrying a severity word inside the shard `## Findings` section (up to the next
#   `## ` heading); lines inside ``` or ~~~ fences are not headings. A fence opens on a run of 3+ backticks whose info string carries no backtick, or 3+ tildes, and closes only on a bare run of its own character. Its severity is the FIRST
#   of CRITICAL / MAJOR / MINOR / NIT in the heading. Each finding carries EXACTLY ONE line
#       stories: <ordinal>[, <ordinal>...]          e.g. `stories: 03` or `stories: 01, 04`
#   outside a fence, citing ordinals from `--map`. A per-ordinal shard may cite ONLY its own
#   ordinal; a cross shard only findings citing two or more DISTINCT ordinals (the owner rule
#   above). Every cited ordinal must be within 1..K.
#   A CRITICAL or MAJOR finding also carries one or more `quote:` lines (THE REPAIR-INTRODUCED CLASS owns
#   their grammar); one with none is never refused, it is unjoinable and blocks.
#   Per shard, the CRITICAL-heading count must equal `findings_critical` and the MAJOR-heading
#   count `findings_major` -- otherwise the partition is checked over findings that are not
#   the ones the counts describe.
#   The severity word is UPPERCASE: `sev()` is case-sensitive, so `### F-1 (major)` carries no
#   severity.
#   `### ` UNDER `## Findings` IS RESERVED FOR A FINDING. A `### ` heading there opens a finding
#   ONLY if it carries one of CRITICAL / MAJOR / MINOR / NIT (the `sev()` rule above); on the
#   convergence axis a CRITICAL or MAJOR one must also carry a FINDING ID (THE FINDING ID, below), so
#   `### F-1 (MAJOR)` counts 1 and `### MAJOR: x` is REFUSED. Any other unfenced
#   `### ` heading there -- `### Probes run (no finding)`, `### F-7 — INFO`, `### F-1 (major)` -- is
#   REFUSED, never skipped and never counted, with a message naming the reserved form and the fix:
#   move it under its own `## ` section, or demote it to `#### `. Fenced lines stay ignored. The
#   refusal runs AFTER the CRITICAL/MAJOR count check, so a severity-less heading whose declared
#   counts disagree is still refused on the count, and BEFORE the seat-complete count.
#   Narrowing, and how the false-positive set reached zero: a census over the reference consumer's
#   934 committed shard files found 0 offenders in convergence `<artifact>-p<M>` dirs (the only
#   dirs this merge reads) and 16 elsewhere -- 9 lowercase `— major` headings in
#   `carry-over-evaluation-party-repair-p1/4.md`, 5 lowercase `E-<n> (major)` in
#   `stories-elicitation/05.md`, and 2 `F-7/F-8 — INFO`. The first 14 are outside this merge's
#   population by PROCEDURE: party-repair shards are joined by join-remediator-shards.sh
#   (`_gate-procedures.md`, "Shard by file" for the party round), and `<artifact>-elicitation/` is
#   read by no merge (`--map` refuses it, and `--elicitation` merges only the requirements
#   subject). Nothing MECHANICAL keeps them out: `carry-over-evaluation-party-repair-p1` parses as
#   `<artifact>-p<M>`, and only the absent `s<N>/<artifact>/` dir refuses it in files mode. Matching
#   severity case-insensitively was weighed and NOT taken: a lowercase heading would then count
#   toward findings_critical/findings_major, refusing on the count shards that merge today, and the
#   step files teach the UPPERCASE word. So the refusal names the UPPERCASE requirement instead.
#   `INFO` is not a severity: an INFO note is a non-finding the shard moves out of `## Findings` or
#   demotes, and the remedy text says so.
#   A finding is NEVER a `## ` heading. An unfenced `## ` heading outside the provenance block whose
#   first token is a finding id (`F-1`, `M1`: capital letters, an optional `-`, digits) is REFUSED
#   wherever it sits -- under `## Findings`, after it, or in a shard with no `## Findings` section at
#   all. That is the seat-file style of "Validation cycle" item 1, which ends the section here and
#   would otherwise merge the shard as zero findings.
#
# THE FINDING ID (convergence axis only; `--axis elicitation` and `--elicitation` are unchanged)
#   A finding's id is what the ID RULE derives from its heading: parse_shard carries that rule as a
#   byte copy (indentation aside) of join-remediator-shards.sh `src_ids`, which J3's `j3_keys` in
#   validate-adversarial-convergence.sh copies too, and finding-grammar-binding binds the three copies
#   (the id derivation and the fence lines; sev() and the `## Findings` match between this merge and
#   j3_keys) byte for byte, and counts every fence copy in core/scripts against an enumeration
#   so a new copy fails. Bound, not single-sourced: loading the text from a sibling would add forks on the
#   --check-header beat path, and a failed load would fail every beat. J3 closes a MAJOR only by a remediator `source: <shard>#<id>`
#   token keyed on that id, counting keys DISTINCT. So four shapes are REFUSED, by check_keys, at the
#   phase of the reservation above (the merge loop, --check-header and --dry-run alike):
#     - a CRITICAL or MAJOR heading the rule derives no id from (`### MAJOR — wiring check`): no token
#       can ever close it. The remedy names the keyed form `### F-<n> — MAJOR — <title>`. CRITICAL is
#       held too, though no arm keys CRITICALs today: its repair is a `source:` token like any other.
#       MINOR / NIT headings stay keyless-allowed (no arm keys them).
#     - two headings of ANY severity in one shard deriving the SAME id (`### **F-1** — MAJOR` and
#       `### F-1. — MINOR` both derive `F-1`): one token cannot close both, and a MINOR's token would
#       close the MAJOR. The same id in two DIFFERENT shards is fine -- the key carries the shard file.
#     - a fence still open at end of file: J3 reads the merged shards as one text, so it hides every
#       later shard's findings from J3 while this merge, parsing each shard alone, counts them.
#     - an unfenced `## Shard: ` line of the shard's own, outside its provenance block, that J3 maps to a shard file
#       other than this shard's (`## Shard: story 3` in 1.md -> 3.md; `## Shard: notes` -> `?`). The merged pass
#       carries the line verbatim and j3_keys re-points every later finding at it, so `3.md#F-1` is the key and
#       `source: 1.md#F-1` never closes it. parse_shard prints one `S` line per such heading through the SHARD MAP,
#       a byte copy of j3_keys' (finding-grammar-binding binds the two), and EVERY heading is checked, not only the
#       first: a matching `## Shard: story 1` followed by `## Shard: notes` still re-points what follows. The
#       shard's own file is its basename (`.draft` dropped) with the ordinal read as a number, as the merge keys
#       it, so `## Shard: part 04` in 4.md or 04.md matches (BL-962). A heading that maps to its own file is
#       accepted: it keys exactly as the heading the merge writes above it.
#   Narrowing, and how the false-positive set was measured: the real parse_shard and check_reserved
#   run over the reference consumer's committed convergence shards (`<artifact>-p<M>/` dirs at `main`
#   and at `ai-dlc/carry-over/epic5-closeout`, `-repair-`/`-resolution-` dirs excluded: 3104 files over
#   the two snapshots, which share most of them).
#   Keyless CRITICAL/MAJOR headings: 141 at main (77 files, s315-s317) and 158 on the branch (adds
#   s322) -- every one historical, and none re-merged by any gate: the convergence validator calls this
#   merge only with --derived-set and --map, which run no header check, and --check-header runs only
#   in live beats. Duplicate ids (all severities): 0. Fences open at end of file: 0. Controls in the same
#   run: seeded keyless, duplicate and open-fence files each fired, the filed S322 heading among the
#   keyless, and an impossible token read 0. Duplicates are therefore checked at every severity.
#   `## Shard: ` self-headings, measured the same way (parse_shard, check_reserved and check_keys extracted from
#   this file, over every `<x>-p<M>/*.md` outside `-elicitation`/`-repair-`/`-resolution-` dirs: 1498 files at
#   main, 1609 on the branch): 4 and 5 headings, every one mapping to its own file (s315 stories-p3/cross.md:1
#   `cross-story`, s322 requirements-p4/4.md:18 `part 4`, and three docs/reviews shards' own `part <n>`), 0 refused;
#   the excluded dirs (706 and 812 files) carry none. Controls in the same run: `story 3` in 1.md and a matching
#   heading followed by `## Shard: notes` each fired, `part 04` in 4.md and `cross-story` in cross.md did not,
#   and an impossible token read 0.
#
# THE MERGE
#   Sums findings_critical, findings_major, findings_minor, findings_critical_prior_scope and
#   findings_major_underived with the CONVERGENCE VALIDATOR defaults: prior_scope absent means
#   ALL of that shard CRITICALs (fail-closed), underived absent means zero. Verdict:
#     DIVERGENT_HARD_BLOCK   if any shard declared it, or (convergence axis, never --elicitation)
#                            if the SUMMED prior_scope exceeds PREV_CRIT, the findings_critical of the
#                            nearest earlier pass in this series that declares one -- arm C's test
#                            (validate-adversarial-convergence.sh, `prior -gt PREV_CRIT`, with PREV_CRIT
#                            rolled only over passes whose count reads), applied to the sum no shard saw;
#     EXIT_CONDITION_MET     iff summed critical <= CRITICAL_EXIT_CEILING and summed blocking
#                            MAJOR (the validator's blocking_major: major - max(underived,
#                            repair_introduced)) <= MAJOR_EXIT_CEILING;
#     EXIT_CONDITION_NOT_MET otherwise.
#   Both ceilings are READ from validate-adversarial-convergence.sh, never restated here. So are the
#   pieces of the summed-divergence walk: `order_key` (the `(pass|p)N` key), `block_field` and
#   `severity_count` (the FIRST provenance block's count, as arm C reads it) are extracted from the
#   validator as at_key is; only its `--series` exclusions (`*-resolution-p*`, `*-repair-p*`, `*-repair-*`, validator :187) are
#   restated, being a `case` inside its loop. The earlier passes are `<artifact>-adversarial-p*` beside
#   the output whose key is below <M>, nearest first; one with no readable count is skipped. No earlier
#   pass, or none readable, stamps nothing and leaves the series to the validator. The walk runs only
#   when the summed prior_scope is above 0. A DIVERGENT_HARD_BLOCK merge adds one body line under the
#   RECOMPUTED sentence naming the rule (`shard-declared`, or the summed count against the file and
#   its count); every other merge's bytes are unchanged. A stamped pass needs nothing a shard writes:
#   arms D and F read only its verdict, its own artifact_sha and the NEXT pass's resolves_divergence.
#   artifact_sha is `<basename-stem>=<sha> ...` in ordinal order (each per-ordinal shard claim,
#   each checked against the story bytes on disk); tool_use_id is the FIRST cross shard's DERIVED
#   id (`cross` or `cross-1`); shard_tool_use_ids is `<ordinal>=<id> ... cross-1=<id> ... cross-<G>=<id>`
#   (`cross=<id>` when one cross shard was delivered), every id derived; invoked_at is the EARLIEST shard, each shard's own
#   value first bounded on both sides (THE INVOKED_AT BOUND, below). The merged body opens with the
#   ordinal map (the `--map` output, fenced), then every shard body in ordinal order, the cross
#   shards last in group order under one header per group, each with its own provenance block
#   stripped, so the output carries exactly ONE provenance block.
#
# EXIT
#   0  merged (stdout `MERGED: ...`), or the output already exists byte-identical (`UNCHANGED:`)
#   2  REFUSED (stdout `REFUSED: <reason>`) -- nothing written. Includes an existing output that
#      differs: a pass file a remediator may already have read is never silently overwritten.
#
# --dry-run (every merge mode, not --map): the same checks, nothing written, and the refusals of the
#   FIRST FAILING PHASE all printed, one `REFUSED: <reason>` line each, instead of the first only. It
#   does NOT print every refusal of the merge: the phases are barriers, and a later phase is not
#   reached while an earlier one refuses. In order:
#     1. arguments, placement, the map, the ceilings          exit at once, one line
#     2. the shard-set walk (names, duplicates, cross shape, missing shards)   all collected
#     2b. the content seal (every shard whose bytes differ from its seal row)  all collected
#     3. the dispatch ids from the harness records (--rerun staging included)  exit at once, one line
#     4. the seat-complete set check                          exit at once, one line
#     5. per shard: a structural refusal (provenance block, counts, verdict, invoked_at, dispatch id,
#        skill, sha, artifact) skips the rest of THAT shard; finding-level refusals, the count
#        checks and THE INVOKED_AT BOUND are all collected
#     6. an existing output that differs                      exit at once, one line
#   Exit 2 when any line was printed; 0 with `DRY-RUN: clean` otherwise. Without --dry-run the first
#   refusal exits, as it always did.
set -u
export LC_ALL=C
# The separator class this merge's own pair parser READS (validate-adversarial-convergence.sh's).
PAIR_SEP='[=@]'
# The `full width:` reason of every files-mode pass after the first (THE DERIVED SET).
FILES_FULL_WHY='files (stories) mode reviews the full map on every pass'

refuse() { [ "${CS_SKIP:-0}" != 1 ] || { printf 'SKIP: %s%s\n' "$*" "${CS_RAN:+ -- the self-only checks ran and passed ($CS_RAN); only the subject-dependent artifact/artifact_sha check did not run}"; exit 3; }; printf 'REFUSED: %s\n' "$*"; exit 2; }
# collect: a refusal inside a phase that --dry-run walks to its end. Without --dry-run it IS refuse,
# so every merge without the flag exits at its first refusal, as before.
DRY=0; DRY_N=0
collect() {
  [ "$DRY" -eq 1 ] || refuse "$@"
  printf 'REFUSED: %s\n' "$*"; DRY_N=$((DRY_N + 1))
}
# phase_barrier: --dry-run stops here when the phase just walked collected anything.
phase_barrier() { [ "$DRY_N" -eq 0 ] || exit 2; }

# ---- THE HEADER CHECK: the shard grammar, shared by the merge loop and --check-header -----------
# One awk pass per shard. Emits:  B <starts> <ends>  /  F <key> <value>  /  X <line> <sev> <n-stories-lines> <stories>
# /  Y <line of a wrong-axis citation, 0 none>  /  H <line of the first unfenced `## <ID>` heading outside the block, 0 none>
# /  R <line of the first unfenced `### ` heading under `## Findings` with no severity word, 0 none>
# /  K <line> <severity><TAB><id>, one per finding heading the id rule keys (none for a keyless one)
# /  Z <line of the fence still open at end of file, 0 none>
# /  Q <finding line> <value>, one per `quote:` line of a finding (THE REPAIR-INTRODUCED CLASS)
# /  S <line> <shard file>, one per unfenced `## Shard: ` line outside the block: the shard file J3 keys what follows under
# Reads $CITE and $OTHER, which every caller sets first.
parse_shard() {
  awk '
    function sev(h,   best, bp, i, w, p) {
      best = ""; bp = 0
      split("CRITICAL MAJOR MINOR NIT", w, " ")
      for (i = 1; i <= 4; i++) {
        p = index(h, w[i])
        if (p > 0 && (bp == 0 || p < bp)) { bp = p; best = w[i] }
      }
      return best == "" ? "NONE" : best
    }
    function flush() {
      if (fl > 0) printf "X %d %s %d %s\n", fl, fs, fn, (fst == "" ? "-" : fst)
      fl = 0
    }
    /SKILL_INVOCATION_PROVENANCE v1/ { starts++; inblk = 1; next }
    /SKILL_INVOCATION_PROVENANCE_END/ { ends++; inblk = 0; next }
    inblk {
      if (match($0, /^[a-z_]+:/)) {
        k = substr($0, 1, RLENGTH - 1); v = substr($0, RLENGTH + 1)
        sub(/[ \t]+#.*$/, "", v)
        sub(/^[ \t]+/, "", v); sub(/[ \t]+$/, "", v)
        if (!(k in seen)) { seen[k] = 1; printf "F %s %s\n", k, v }
      }
      next
    }
    !fence { fo = NR }
    fence && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { fence = 0; next } }
    !fence && /^[ \t]*(```+[^`]*|~~~+.*)$/ { fence = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    fence { next }
    # THE SHARD HEADING MAP, a byte copy (indentation aside) of the 4 lines j3_keys opens its `## Shard:` rule with
    # (finding-grammar-binding binds the two): the shard file J3 keys every later finding under. No `next`: the
    # `## ` rule below still ends the findings section. fnd is J3s and unused here.
    /^## Shard: / { h = substr($0, 11); sh = "?"; fnd = 0
      if (match(h, /^cross-(story|section|part) group [0-9]+/)) { split(substr(h, RSTART, RLENGTH), a, " "); sh = "cross-" (a[3] + 0) ".md" }
      else if (h ~ /^cross-(story|section|part)[ \t]*$/) sh = "cross.md"
      else if (match(h, /^(story|section|part) [0-9]+/)) { split(substr(h, RSTART, RLENGTH), a, " "); sh = (a[2] + 0) ".md" }
      printf "S %d %s\n", NR, sh }
    /^## [A-Z]+-?[0-9]+([^A-Za-z0-9]|$)/ { if (hline == 0) hline = NR }
    /^## / { flush(); infind = ($0 ~ /^## Findings[ \t]*$/); next }
    infind && /^### / { flush(); if (sev($0) == "NONE") { if (rline == 0) rline = NR; next } fl = NR; fs = sev($0); fn = 0; fst = ""; b = "K " NR " " fs }
    # THE ID RULE, a byte copy (indentation aside) of join-remediator-shards.sh src_ids, which
    # J3 (validate-adversarial-convergence.sh j3_keys) copies too: finding-grammar-binding binds the three.
    # Only the finding heading just opened reaches it; its K line is `K <line> <severity>\t<id>`.
    fl != NR && /^#/ { next }
    /^##+[ \t]/ {
      s = $0; sub(/^#+[ \t]+/, "", s); gsub(/[*`_]/, "", s); gsub(/[][]/, "", s); sub(/^[ \t]+/, "", s)
      sub(/^[Ff]inding[ \t]+/, "", s)
      if (match(s, /^[A-Za-z0-9][A-Za-z0-9.-]*/)) {
        t = substr(s, 1, RLENGTH); sub(/[.-]+$/, "", t)
        if (t ~ /[0-9]/) print b "\t" t
      }
    }
    fl == NR { next }
    infind && fl > 0 && index($0, cite ":") == 1 {
      fn++; v = substr($0, length(cite) + 2); sub(/^[ \t]*/, "", v); gsub(/[ \t]+/, "", v); fst = v; next
    }
    # THE QUOTE LINE (THE REPAIR-INTRODUCED CLASS): `Q <finding line> <value>`, value trimmed at both ends.
    infind && fl > 0 && index($0, "quote:") == 1 { v = substr($0, 7); sub(/^[ \t]+/, "", v); sub(/[ \t\r]+$/, "", v); printf "Q %d %s\n", fl, v; next }
    infind && fl > 0 && other != "" && index($0, other ":") == 1 { if (wrong == 0) wrong = NR; next }
    END { flush(); printf "B %d %d\n", starts + 0, ends + 0; printf "Y %d\n", wrong + 0; printf "H %d\n", hline + 0; printf "R %d\n", rline + 0; printf "Z %d\n", (fence ? fo : 0) }
  ' cite="$CITE" other="$OTHER" "$1"
}

field() { # $1 parse file, $2 key
  awk -v k="$2" '$1 == "F" && $2 == k { sub(/^F [^ ]+ ?/, ""); print; exit }' "$1"
}
digits() { case "$1" in ""|*[!0-9]*) ;; *) printf '%s' "$1" ;; esac; }
# Held in variables: bash 3.2 reads an unquoted `[[ =~ $var ]]` regex as ERE, fork-free.
# invoked_at: to the second, optionally with a fraction -- the reference consumer stamps both.
RE_ISO='^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$'

# Each check below returns 0 on pass, or sets HDR_MSG (the refusal text, without `REFUSED: `) and
# returns 1. They are called in the MAIN shell, never inside `$( )`: check_header_core sets the
# shard's crit/major/prior/under/minor/v/at for the merge to sum, and ANY_DIVERGENT.
# check_header_core <parse file> <shard file> <axis: convergence|elicitation>
#   the block count, the integer counts and their bounds, the verdict (or its absence), invoked_at.
check_header_core() {
  local P="$1" sf="$2" ax="$3"
  set -- $(awk '$1 == "B" { print $2, $3 }' "$P")
  [ "${1:-0}" = "1" ] && [ "${2:-0}" = "1" ] \
    || { HDR_MSG="$sf carries ${1:-0} provenance block opening(s) and ${2:-0} closing(s); a shard carries exactly one block"; return 1; }
  crit="$(digits "$(field "$P" findings_critical)")"
  major="$(digits "$(field "$P" findings_major)")"
  [ -n "$crit" ] && [ -n "$major" ] \
    || { HDR_MSG="$sf does not declare integer findings_critical and findings_major"; return 1; }
  prior="$(digits "$(field "$P" findings_critical_prior_scope)")"
  [ -n "$prior" ] || prior="$crit"
  [ "$prior" -le "$crit" ] || { HDR_MSG="$sf declares findings_critical_prior_scope=$prior above findings_critical=$crit"; return 1; }
  under="$(digits "$(field "$P" findings_major_underived)")"
  [ -n "$under" ] || under=0
  [ "$under" -le "$major" ] || { HDR_MSG="$sf declares findings_major_underived=$under above findings_major=$major"; return 1; }
  minor="$(digits "$(field "$P" findings_minor)")"
  [ -n "$minor" ] || minor=0

  if [ "$ax" = elicitation ]; then
    # Elicitation is not a convergence pass: a verdict here would be read as one by every gate.
    [ -z "$(field "$P" verdict)" ] || { HDR_MSG="$sf declares a verdict; an elicitation shard carries none"; return 1; }
  else
  v="$(field "$P" verdict | tr '[:lower:]' '[:upper:]' | sed -e 's/[^A-Z]\{1,\}/_/g' -e 's/^_//' -e 's/_$//')"
  case "$v" in
    EXIT_CONDITION_MET|EXIT_CONDITION_NOT_MET) ;;
    DIVERGENT_HARD_BLOCK) ANY_DIVERGENT=1 ;;
    *) HDR_MSG="$sf declares verdict '${v:-<none>}', not one of EXIT_CONDITION_MET EXIT_CONDITION_NOT_MET DIVERGENT_HARD_BLOCK"; return 1 ;;
  esac
  fi

  at="$(field "$P" invoked_at)"
  [[ $at =~ $RE_ISO ]] || { HDR_MSG="$sf invoked_at '${at:-<none>}' is not ISO 8601 UTC to the second (an optional .<fraction> before Z is accepted)"; return 1; }
  return 0
}
# hdr_role <parse file> <shard file> <skill|mode|lead_role> <axis> -> HDR_VAL
#   present, not an unfilled `<...>` template placeholder, and on the elicitation axis skill is
#   bmad-advanced-elicitation. Agreement ACROSS shards is the merge's, never this check's.
hdr_role() {
  HDR_VAL="$(field "$1" "$3")"
  [ -n "$HDR_VAL" ] || { HDR_MSG="$2 declares no $3"; return 1; }
  case "$HDR_VAL" in
    "<"*) HDR_MSG="$2 declares $3 '$HDR_VAL', an unfilled template placeholder; the shard states the value it ran with"; return 1 ;;
  esac
  if [ "$3" = skill ] && [ "$4" = elicitation ] && [ "$HDR_VAL" != "bmad-advanced-elicitation" ]; then
    HDR_MSG="$2 declares skill '$HDR_VAL'; an elicitation shard runs bmad-advanced-elicitation"; return 1
  fi
  return 0
}
# check_reserved <parse file> <shard file>: no `### ` heading under `## Findings` without a severity
#   word (FINDING GRAMMAR, the reservation).
#   The same awk reads the K, Z and S lines for check_keys, which runs next (no fork of its own). The shard's OWN file,
#   as J3 keys it, is its basename with a `.draft` dropped and the ordinal read as a number (`04.md` and `4.md` are one
#   shard, `cross-01.md` is `cross-1.md`), the way the merge keys the file and J3 maps the heading the merge writes.
check_reserved() {
  local rl kr
  # Captured first, its status read: an awk that failed would otherwise feed the read an empty line, and every
  # check below would pass on nothing.
  kr="$(awk -v sf="$2" 'BEGIN { own = sf; sub(/.*\//, "", own); sub(/\.draft$/, "", own)
    if (own ~ /^[0-9]+\.md$/) own = (own + 0) ".md"; else if (own ~ /^cross-[0-9]+\.md$/) own = "cross-" (substr(own, 7) + 0) ".md" }
  $1 == "R" { r = $2 }
  $1 == "Z" { z = $2 }
  $1 == "S" && $3 != own && sl == 0 { sl = $2; sm = $3 }
  $1 == "K" { if ($3 == "CRITICAL" || $3 == "MAJOR") hk[$2] = 1; if (($4 in kl) && d == 0) { d = $2; da = kl[$4]; dk = $4 } else if (!($4 in kl)) kl[$4] = $2 }
  $1 == "X" && ($3 == "CRITICAL" || $3 == "MAJOR") && !($2 in hk) && c1 == 0 { c1 = $2; c1s = $3 }
  END { print r + 0, c1 + 0, (c1s == "" ? "-" : c1s), d + 0, da + 0, (dk == "" ? "-" : dk), z + 0, sl + 0, (sm == "" ? "-" : sm), (own == "" ? "-" : own) }' "$1")" \
    || { HDR_MSG="$2: reading its parse $1 for the reservation and the finding ids failed"; return 1; }
  read -r rl KEY_C1 KEY_C1S KEY_C2 KEY_C2A KEY_C2K KEY_Z KEY_SL KEY_SM KEY_OWN <<KREOF
$kr
KREOF
  KEY_P="$1"
  [ "${rl:-0}" = "0" ] || { HDR_MSG="$2:$rl is a \`### \` heading under \`## Findings\` with no severity word; there a \`### \` heading is reserved for a finding and carries one of CRITICAL / MAJOR / MINOR / NIT, UPPERCASE (FINDING GRAMMAR in merge-adversarial-shards.sh) -- move it under its own \`## \` section, or demote it to \`#### \`"; return 1; }
  return 0
}
# check_keys <parse file> <shard file> <axis>: on the CONVERGENCE axis only (FINDING GRAMMAR, THE FINDING
#   ID), every CRITICAL / MAJOR heading carries an id, no id repeats in the shard, no fence is still
#   open at end of file, and no `## Shard: ` line names another shard file than its own. Reads what
#   check_reserved's awk read from the same parse file.
check_keys() {
  [ "${KEY_P:-}" = "$1" ] || { HDR_MSG="$2: check_keys ran before check_reserved read its parse"; return 1; }
  [ "$3" = convergence ] || return 0
  [ "${KEY_C1:-0}" = "0" ] || { HDR_MSG="$2:$KEY_C1 is a $KEY_C1S finding heading from which no finding id is derived (FINDING GRAMMAR, THE FINDING ID, in merge-adversarial-shards.sh) -- write it in the keyed form \`### F-<n> — $KEY_C1S — <title>\`: J3 (validate-adversarial-convergence.sh) closes a MAJOR only by a \`source: <shard>#<id>\` token keyed on that id, so a keyless heading can never be closed"; return 1; }
  [ "${KEY_C2:-0}" = "0" ] || { HDR_MSG="$2:$KEY_C2 repeats finding id $KEY_C2K of the heading at line $KEY_C2A (FINDING GRAMMAR, THE FINDING ID, in merge-adversarial-shards.sh) -- give each finding its own id in the keyed form \`### F-<n> — MAJOR — <title>\`: J3 (validate-adversarial-convergence.sh) closes a MAJOR only by a \`source: <shard>#<id>\` token keyed on that id, and one token cannot close two findings"; return 1; }
  [ "${KEY_Z:-0}" = "0" ] || { HDR_MSG="$2:$KEY_Z opens a fence that is still open at end of file (FINDING GRAMMAR in merge-adversarial-shards.sh) -- close it with a bare run of its own character: J3 (validate-adversarial-convergence.sh) reads the merged shards as one text, so an open fence hides every later shard's findings from it"; return 1; }
  [ "${KEY_SL:-0}" = "0" ] || { HDR_MSG="$2:$KEY_SL is a \`## Shard: \` heading, which J3 (validate-adversarial-convergence.sh j3_keys) reads as shard file $KEY_SM, not this shard's own $KEY_OWN (FINDING GRAMMAR, THE FINDING ID, in merge-adversarial-shards.sh) -- remove it, or retitle it so it does not open \`## Shard: \`: the merge writes each shard's own \`## Shard:\` heading, and in the merged pass every finding after this line keys as $KEY_SM#<id>, which no \`source: $KEY_OWN#<id>\` token closes"; return 1; }
  return 0
}
# check_counts <parse file> <shard file>: the CRITICAL-heading count equals findings_critical and the
#   MAJOR-heading count findings_major (crit and major as check_header_core set them).
check_counts() {
  local nc nm
  nc="$(awk '$1 == "X" && $3 == "CRITICAL"' "$1" | grep -c .)" || nc=0
  nm="$(awk '$1 == "X" && $3 == "MAJOR"' "$1" | grep -c .)" || nm=0
  [ "$nc" -eq "$crit" ] && [ "$nm" -eq "$major" ] \
    || { HDR_MSG="$2 declares $crit CRITICAL / $major MAJOR but its ## Findings section heads $nc CRITICAL / $nm MAJOR findings"; return 1; }
  return 0
}
# ends_in_marker <shard file>: its last non-blank line opens `seat-complete: `.
ends_in_marker() { awk 'NF { l = $0 } END { exit !(l ~ /^seat-complete: /) }' "$1"; }
# marker_n <shard file>: the marker's declared `findings=<n>`, `-` when the marker carries none.
marker_n() { awk 'NF { l = $0 } END { if (match(l, /findings=[0-9]+[ \t]*$/)) { v = substr(l, RSTART + 9); sub(/[ \t]+$/, "", v); print v } else print "-" }' "$1"; }
# check_marker <parse file> <shard file> <declared n, empty when the shard ends in no marker>
#   the marker's count against the findings parsed here: a shard truncated after its marker, or
#   marked before its findings, disagrees.
check_marker() {
  local scn="$3" nfx
  if [ -n "$scn" ]; then
    nfx="$(grep -c '^X ' "$1")" || nfx=0
    [ "$scn" = "$nfx" ] \
      || { HDR_MSG="$2 ends in 'seat-complete: ... findings=$scn' but its ## Findings section heads $nfx finding(s); the marker is written once, last, counting the shard's findings"; return 1; }
  fi
  return 0
}
# check_header <parse file> <shard file> <axis>: every single-shard check, in the merge's order.
#   --check-header runs exactly this. The merge loop calls the same pieces at their own sites, so a
#   shard failing two of them prints the refusal it printed before this function existed.
check_header() {
  local k
  check_header_core "$1" "$2" "$3" || return 1
  for k in skill mode lead_role; do hdr_role "$1" "$2" "$k" "$3" || return 1; done
  check_counts "$1" "$2" || return 1
  check_reserved "$1" "$2" || return 1
  check_keys "$1" "$2" "$3" || return 1
  if ends_in_marker "$2"; then check_marker "$1" "$2" "$(marker_n "$2")" || return 1; fi
  return 0
}

# ---- THE PER-SHARD BODY CHECKS the merge loop and --check-shard share --------------------------
# Each is the merge loop's own lines, moved: the loop calls it at the site those lines stood, and
# --check-shard calls the same function. They set HDR_MSG and return 1; none uses `continue`, so a
# caller outside the loop is never affected (bash 3.2 lets a function's `continue` reach its caller).
# Their scratch names (sha, nt, tok, st, sv, want, art, xa, sb, disk) stay globals, as in the loop.
sha_of() {
  if command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1
  else sha256sum "$1" | cut -d' ' -f1; fi
}
RE_SHA='^[a-f0-9]{64}$'
# A shard's `artifact:` token, resolved to the absolute path it names (sets ART_ABS, empty when it
# names no file). An absolute token is taken as written; a relative one is tried against the
# sprint directory and each directory above it, nearest first, because a shard writes it relative
# to the project root and the merge resolves no root of its own. Both sides pass through
# `pwd -P`, so a symlinked parent (macOS `/tmp` is `/private/tmp`) never refuses a correct path.
resolve_artifact() {
  local t="$1" d
  ART_ABS=""
  case "$t" in
    /*) [ -f "$t" ] && ART_ABS="$(cd "$(dirname "$t")" && pwd -P)/$(basename "$t")"; return 0 ;;
  esac
  d="$SPRINT_DIR"
  while [ -n "$d" ]; do
    # $t is the shard-written token and may begin with `-`: its basename takes `--` (the dirname operand is absolute).
    if [ -f "$d/$t" ]; then ART_ABS="$(cd "$(dirname "$d/$t")" && pwd -P)/$(basename -- "$t")"; return 0; fi
    [ "$d" = "/" ] && return 0
    d="$(dirname "$d")"
  done
  return 0
}
# rd_same <value> <value>: two shards' `resolves_divergence:` values name ONE record. Each is resolved by the
#   convergence validator's own rule (resolve_record, resolve-record.sh beside this script, sourced on first use;
#   cwd-dependent exactly as the validator's), as the record of this merge's pass file $OUT, and compared as `pwd -P`
#   physical paths (a directory that does not exist compares as resolved).
rd_phys() {
  local d
  resolve_record "$1" "$OUT"; RD_PHYS="$RESOLVED_REC"
  d="$(cd "$(dirname -- "$RESOLVED_REC")" 2>/dev/null && pwd -P)" && RD_PHYS="$d/$(basename -- "$RESOLVED_REC")"
  return 0
}
rd_same() {
  local a
  declare -F resolve_record >/dev/null || . "$(dirname -- "$MERGE_SELF")/resolve-record.sh" \
    || refuse "resolve-record.sh is missing beside $MERGE_SELF; reinstall ai-dlc"
  rd_phys "$1"; a="$RD_PHYS"
  rd_phys "$2"
  [ "$a" = "$RD_PHYS" ]
}
# check_cite_lines <shard file> <finding line> <its count of $CITE: lines>: exactly one.
check_cite_lines() {
  [ "$3" = "1" ] || { HDR_MSG="$1:$2 finding carries $3 $CITE: lines; each finding carries exactly one"; return 1; }
  return 0
}
# check_shard_artifact <parse file> <shard file> <key> <is_x>: the mode-dependent artifact /
#   artifact_sha check, SUBJECT and FILES mode (document mode stays at the loop's own site: its
#   document is a caller argument). Subject: every shard notarizes ALL FOUR stems at their disk
#   bytes ($T/stems) and names the subject manifest ($SUBJ_MF). Files: a cross shard names an
#   artifact (xa; agreement across cross shards is the loop's), a per-ordinal shard notarizes its
#   story's disk sha (sha, sb; the story is the key's row of $T/map).
check_shard_artifact() {
  local P="$1" sf="$2" key="$3" is_x="$4"
  if [ -n "$SUBJECT" ]; then
    # Every shard -- cross included -- notarizes ALL FOUR stems at their disk bytes, and names the
    # subject manifest. Order-free: the list is compared stem by stem.
    sha="$(field "$P" artifact_sha)"
    [ -n "$sha" ] || { HDR_MSG="$sf declares no artifact_sha; a subject shard notarizes <stem>=<sha> for every subject file"; return 1; }
    # A pair is `<stem>=<sha>` or `<stem>@<sha>` (PAIR_SEP: readers accept both; this merge emits
    # the separator --pair-sep prints). PAIR_SEP is unquoted in each pattern, so it is a class.
    nt=0
    for tok in $sha; do
      nt=$((nt + 1))
      st="${tok%%$PAIR_SEP*}"; sv="$(printf '%s' "${tok#*$PAIR_SEP}" | tr 'A-F' 'a-f')"
      case "$tok" in ?*$PAIR_SEP*) ;; *) HDR_MSG="$sf artifact_sha token '$tok' is not <stem>=<sha> or <stem>@<sha>"; return 1 ;; esac
      want="$(awk -F'\t' -v s="$st" '$1 == s { print $2 }' "$T/stems")"
      [ -n "$want" ] || { HDR_MSG="$sf artifact_sha names stem '$st', not a subject stem ($(cut -f1 "$T/stems" | tr '\n' ' '))"; return 1; }
      [ "$sv" = "$want" ] || { HDR_MSG="$sf notarizes $st=$sv but that file is $want on disk; the shard reviewed other bytes"; return 1; }
    done
    nst="$(grep -c . "$T/stems")"
    [ "$nt" -eq "$nst" ] && [ "$(printf '%s\n' $sha | sed "s/$PAIR_SEP.*//" | sort -u | grep -c .)" -eq "$nst" ] \
      || { HDR_MSG="$sf artifact_sha carries $nt token(s); a subject shard notarizes each stem of the manifest once"; return 1; }
    art="$(field "$P" artifact)"
    [ -n "$art" ] || { HDR_MSG="$sf declares no artifact; a subject shard names the subject manifest"; return 1; }
    resolve_artifact "$art"
    [ "$ART_ABS" = "$SUBJ_MF" ] \
      || { HDR_MSG="$sf names artifact '$art', which resolves to ${ART_ABS:-nothing}, not the subject manifest $SUBJ_MF"; return 1; }
  elif [ "$is_x" -eq 1 ]; then
    xa="$(field "$P" artifact)"
    [ -n "$xa" ] || { HDR_MSG="$sf (cross-story) declares no artifact"; return 1; }
  else
    sha="$(field "$P" artifact_sha)"
    [[ $sha =~ $RE_SHA ]] || { HDR_MSG="$sf artifact_sha '${sha:-<none>}' is not one sha256"; return 1; }
    sb="$(awk -F'\t' -v k="$key" '$1 == k { print $2; exit }' "$T/map")"
    disk="$(sha_of "$STORIES_DIR/$sb")" || { HDR_MSG="story file $STORIES_DIR/$sb is unreadable"; return 1; }
    [ "$sha" = "$disk" ] || { HDR_MSG="$sf notarizes $sha but $sb is $disk on disk; the shard reviewed other bytes"; return 1; }
  fi
  return 0
}
# subj_stems_build: the two subject stems and their disk shas, in manifest order, `<stem>\t<sha>` in
#   $T/stems, from $SUBJ_MF (the merge's subject branch and --check-shard).
subj_stems_build() {
SUBJ_ROOT=""
SUBJ_FIRST="$(awk '/^file: / { print $3; exit }' "$SUBJ_MF")"
_d="$(dirname "$SUBJ_MF")"
while [ -n "$_d" ] && [ "$_d" != "/" ]; do
  if [ -f "$_d/$SUBJ_FIRST" ]; then SUBJ_ROOT="$_d"; break; fi
  _d="$(dirname "$_d")"
done
[ -n "$SUBJ_ROOT" ] || refuse "no directory above $SUBJ_MF holds $SUBJ_FIRST"
: > "$T/stems" || refuse "cannot stage the subject shas"
awk '/REQUIREMENTS_SUBJECT v1/ { inb = 1; next } /REQUIREMENTS_SUBJECT_END/ { inb = 0 } inb && /^file: /' "$SUBJ_MF" > "$T/mfiles" \
  || refuse "cannot read $SUBJ_MF"
while read -r _k _st _rel; do
  [ "$_k" = "file:" ] || continue
  _s="$(sha_of "$SUBJ_ROOT/$_rel")" || refuse "cannot hash $_rel"
  [[ $_s =~ ^[a-f0-9]{64}$ ]] || refuse "cannot hash $_rel"
  printf '%s\t%s\n' "$_st" "$_s" >> "$T/stems" || refuse "cannot stage the subject shas"
done < "$T/mfiles"
# two files, or four in a series opened before the subject became two (forward-only)
[ "$(grep -c . "$T/stems")" = "2" ] || [ "$(grep -c . "$T/stems")" = "4" ] || refuse "$SUBJ_MF does not list two subject files"
}
# files_map_build: the ordinal map, derived from the artifact directory $STORIES_DIR, into $T/map;
#   sets K and W (the merge's files branch and --check-shard).
files_map_build() {
# ---- the ordinal map, derived from the artifact directory ---------------------------------
# The glob expands in the C collation (LC_ALL=C above); it is re-sorted explicitly anyway so the
# order never depends on the shell's glob implementation.
: > "$T/listing" || refuse "cannot stage the story listing"
for f in "$STORIES_DIR"/*.md; do
  [ -e "$f" ] || continue
  printf '%s\n' "$(basename "$f")" >> "$T/listing" || refuse "cannot stage the story listing"
done
sort "$T/listing" > "$T/listing.sorted" || refuse "cannot order the story listing"
K="$(wc -l < "$T/listing.sorted" | tr -d ' ')"
[ "$K" -ge 2 ] || refuse "$STORIES_DIR holds $K story file(s); sharding applies to two or more"
W=${#K}
: > "$T/map" || refuse "cannot stage the ordinal map"
i=0
while IFS= read -r b; do
  i=$((i + 1))
  [ -f "$STORIES_DIR/$b" ] && [ -r "$STORIES_DIR/$b" ] || refuse "story file $STORIES_DIR/$b is unreadable"
  printf '%0*d\t%s\n' "$W" "$i" "$b" >> "$T/map" || refuse "cannot stage the ordinal map"
done < "$T/listing.sorted"
[ "$i" -eq "$K" ] || refuse "read $i of $K story files"
}

# ---- --check-shard: ONE adversary shard at its seal (header: THE SHARD CHECK) -----------------
# The next line is the sentinel wait-for-deliverable.sh --mark reads to know this mode exists.
# MARK-CHECK-SHARD v1
CS_SKIP=0; CS_N=0
cs_refuse() { printf 'REFUSED: %s\n' "$*"; CS_N=$((CS_N + 1)); }
cs_skip() { printf 'SKIP: %s\n' "$*"; exit 3; }
# cs_sealed <file>: a sibling the merge would admit as SEALED -- its last non-blank line is a
#   `seat-complete: ` marker (ends_in_marker) carrying a `sha=` token, and the merge's own admission
#   (`content-seal.sh --admit-marker`, which checks that sha against the body above it and the file
#   against its seal row) admits it. No content-seal.sh beside this script: nothing reads as sealed.
cs_sealed() {
  ends_in_marker "$1" || return 1
  awk 'NF { l = $0 } END { exit !(l ~ /[ \t]sha=[^ \t]/) }' "$1" || return 1
  [ -f "$CS_SEAL" ] || return 1
  bash "$CS_SEAL" --admit-marker "$1" >/dev/null 2>&1
}
# cs_sib_artifact <shard dir> <own name>: the `artifact:` every SEALED sibling (cs_sealed; self, drafts and non-shard
#   names excluded, as the agreement's walk excludes them) that declares one agrees on. Prints nothing when none
#   declares one; when they disagree among themselves, prints nothing and WARNs, as the agreement does.
cs_sib_artifact() {
  local sib v a="" n=0
  for sib in "$1"/*.md; do
    [ -f "$sib" ] || continue
    case "${sib##*/}" in "$2") continue ;; cross.md|cross-*.md|[0-9]*.md) ;; *) continue ;; esac
    cs_sealed "$sib" || continue
    parse_shard "$sib" > "$T/cs.fb" || continue
    v="$(field "$T/cs.fb" artifact)"
    [ -n "$v" ] || continue
    if [ "$n" -eq 0 ]; then a="$v"; n=1; elif [ "$v" != "$a" ]; then n=2; fi
  done
  if [ "$n" -eq 2 ]; then
    printf 'WARN: the sealed shards in %s disagree on artifact among themselves; %s takes no document from them\n' "$1" "$2" >&2
  elif [ "$n" -eq 1 ]; then printf '%s' "$a"; fi
  return 0
}
check_shard_main() {
  local sf n by bn key is_x pre mt k own ref reff nref sib sv_ v cs_e cs_art
  [ $# -eq 4 ] && [ "$3" = "--findings" ] \
    || { printf '%s\n' "usage: merge-adversarial-shards.sh --check-shard <shard-file> --findings <n>"; exit 64; }
  [ -z "$RERUN" ] && [ "$DRY" -eq 0 ] \
    || { printf '%s\n' "usage: --check-shard reads one shard; --rerun and --dry-run belong to a merge; drop them"; exit 64; }
  sf="$2"; n="$4"
  case "$n" in ""|*[!0-9]*) printf 'usage: --findings takes a count (got %s)\n' "$n"; exit 64 ;; esac
  [ -f "$sf" ] && [ -r "$sf" ] || { printf 'usage: %s is not a readable file; pass an existing shard file\n' "$sf"; exit 64; }
  by="$sf"
  if [ -n "${AI_DLC_CHECK_BYTES:-}" ]; then
    [ -f "$AI_DLC_CHECK_BYTES" ] && [ -r "$AI_DLC_CHECK_BYTES" ] \
      || { printf 'usage: AI_DLC_CHECK_BYTES=%s is not a readable file; unset it, or point it at a readable file\n' "$AI_DLC_CHECK_BYTES"; exit 64; }
    by="$AI_DLC_CHECK_BYTES"
  fi
  T="$(mktemp -d "${TMPDIR:-/tmp}/merge-adversarial-shards.cs.XXXXXX")" || { printf '%s\n' "SKIP: mktemp failed"; exit 3; }
  trap 'rm -rf "$T"' EXIT
  # THE PLACEMENT, the merge's own from the shard's path, and SKIP at once: a file that is not a shard
  # name, or a dir that is no adversary shard dir (a placement merge_locate refuses, a name that is not
  # `<artifact>-p<M>`, the series stem, a repair or resolution series), holds no adversary shard, so no
  # adversary check applies to it.
  # The shard path is a CLI operand and may be RELATIVE with a first component beginning with `-`: every
  # basename/dirname of it takes `--` (BSD reads `-x…` as an option otherwise), and merge_locate enters the
  # relative dir as ./<dir>.
  CS_SKIP=1
  bn="$(basename -- "$sf")"; is_x=0; key=""
  case "$bn" in
    *.draft) cs_skip "$bn is a draft; only a shard is checked" ;;
    cross.md|cross-[0-9]*.md) is_x=1; key="${bn%.md}" ;;
    *.md) key="${bn%.md}"; case "$key" in ""|*[!0-9]*) cs_skip "$bn is not a shard name; the shard-set walk is the merge's" ;; esac ;;
    *) cs_skip "$bn is not a shard name; the shard-set walk is the merge's" ;;
  esac
  merge_locate "$(dirname -- "$sf")"
  SUBJECT=""; DOCUMENT=""; ELICIT=0; AXIS=convergence; CITE=""; OTHER=""
  if [ "$SHARD_BASE" = "requirements-elicitation" ]; then
    ARTIFACT=requirements; ELICIT=1; AXIS=elicitation; SUBJECT="${SPRINT_DIR##*/s}"
  else
    # AN ELICITATION SHARD DIR OTHER THAN requirements-elicitation (s<N>/shards/<X>-elicitation/): no merge reads it,
    # so exactly the beat-join's own judgement runs (check_header on the elicitation axis, as `--check-header --axis
    # elicitation` runs it) and nothing else. A refusal is that line, REFUSED (exit 2); a pass is a SKIP naming it.
    case "$SHARD_BASE" in
      *-elicitation)
        CS_SKIP=0; CITE=stories; OTHER=""; ANY_DIVERGENT=0
        parse_shard "$by" > "$T/cs.p" || { printf 'REFUSED: parsing %s did not run; no verdict\n' "$sf"; exit 4; }
        check_header "$T/cs.p" "$by" elicitation || { printf 'REFUSED: %s\n' "${HDR_MSG//"$by"/$sf}"; exit 2; }
        CS_SKIP=1; CS_RAN="check_header (elicitation axis)"
        refuse "$SHARD_BASE is an elicitation shard dir; no merge reads it" ;;
    esac
    ARTIFACT="$(printf '%s' "$SHARD_BASE" | sed -n 's/^\(.*[^-]\)-p\([0-9][0-9]*\)$/\1/p')"
    PASS="$(printf '%s' "$SHARD_BASE" | sed -n 's/^\(.*[^-]\)-p\([0-9][0-9]*\)$/\2/p')"
    [ -n "$ARTIFACT" ] && [ -n "$PASS" ] || refuse "shard directory name $SHARD_BASE is not <artifact>-p<M>; pass a shard dir named <artifact>-p<M> (e.g. stories-p2)"
    case "$ARTIFACT" in *-adversarial) refuse "shard directory $SHARD_BASE names the series, not the artifact" ;; esac
    # The convergence validator's series exclusions, restated as the summed-divergence walk restates them.
    for v in "$SHARD_BASE" "$ARTIFACT-adversarial-p$PASS.md"; do
      case "$v" in *-resolution-p*|*-repair-p*|*-repair-*) refuse "$SHARD_BASE is a repair or resolution series, not an adversary shard dir" ;; esac
    done
    [ "$ARTIFACT" != requirements ] || SUBJECT="${SPRINT_DIR##*/s}"
  fi
  STORIES_DIR="$SPRINT_DIR/$ARTIFACT"
  CS_SKIP=0
  # THE SELF-ONLY CHECKS RUN NEXT, whether or not a subject resolves: none of them reads the subject.
  # The citation token is the merge's for the placement: `sections:` for the requirements subject,
  # `stories:` in FILES mode, `sections:` for a document the shard's artifact resolves to and
  # partition-document.sh splits. Where none holds no merge mode names it, so the cite-line check does
  # not run, and the SKIP line lists the checks that did.
  # FILES MODE is chosen only when s<N>/ holds an entry spelled EXACTLY $ARTIFACT, compared byte for
  # byte against the directory's own listing, and that entry holds two or more story files (the files
  # merge's own minimum). Never `[ -d ]` alone: on a case-insensitive filesystem (APFS) it answers yes
  # for s<N>/architecture-spine/ when asked about ARCHITECTURE-SPINE, a dir holding the ONE document
  # the pass was merged against with --document.
  cs_dir="$SHARD_DIR"; CS_MODE=""
  CS_SEAL="$(cd "$(dirname "$MERGE_SELF")" && pwd)/content-seal.sh"
  if [ -n "$SUBJECT" ]; then CITE=sections; OTHER=stories; CS_MODE=subject
  else
    cs_e=""
    for v in "$SPRINT_DIR"/*; do [ "${v##*/}" = "$ARTIFACT" ] && [ -d "$v" ] && { cs_e="$v"; break; }; done
    if [ -n "$cs_e" ]; then
      k=0; for v in "$cs_e"/*.md; do [ -f "$v" ] && k=$((k + 1)); done
      [ "$k" -ge 2 ] && { CITE=stories; CS_MODE=files; }
    fi
    if [ -z "$CS_MODE" ]; then
      CITE=sections; OTHER=stories
      parse_shard "$by" > "$T/cs.pre" || { printf 'REFUSED: parsing %s did not run; no verdict\n' "$sf"; exit 4; }
      # NO `artifact:` OF ITS OWN (its whole provenance block deleted, say): the document is the one the SEALED
      # siblings declare (cs_sib_artifact), so such a shard is refused here as the merge's join refuses it, never
      # SKIPped. No sealed sibling declaring one, or sealed siblings that disagree: no document, today's answer.
      cs_art="$(field "$T/cs.pre" artifact)"
      [ -n "$cs_art" ] || cs_art="$(cs_sib_artifact "$cs_dir" "$bn")"
      resolve_artifact "$cs_art"
      if [ -n "$ART_ABS" ] && bash "$(cd "$(dirname "$MERGE_SELF")" && pwd)/partition-document.sh" --map "$ART_ABS" > /dev/null 2>&1; then
        DOCUMENT="$ART_ABS"; CS_MODE=document
      else
        CITE=""; OTHER=""
        # NO SUBJECT AND NO PROVENANCE BLOCK AT ALL (0 openings, 0 closings): a repair-style part
        # (stories-fences-p<M>, <artifact>-amend-p<M>), never an adversary shard. A half block (one
        # opening or one closing without the other) still refuses below.
        set -- $(awk '$1 == "B" { print $2, $3 }' "$T/cs.pre")
        [ "${1:-0}" != "0" ] || [ "${2:-0}" != "0" ] \
          || cs_skip "$sf carries no provenance block and $SHARD_BASE resolves no subject (no files, subject or document mode); it is no adversary shard"
      fi
    fi
  fi
  # A provenance block that does not parse stops here, as it skips the rest of that shard in the merge
  # loop; past it every refusal is collected.
  CS_CITE="$CITE"; [ -n "$CITE" ] || CITE=stories
  parse_shard "$by" > "$T/cs.p" || { printf 'REFUSED: parsing %s did not run; no verdict\n' "$sf"; exit 4; }
  ANY_DIVERGENT=0
  set -- $(awk '$1 == "B" { print $2, $3 }' "$T/cs.p")
  if ! check_header "$T/cs.p" "$by" "$AXIS"; then
    cs_refuse "${HDR_MSG//"$by"/$sf}"
    [ "${1:-0}" = "1" ] && [ "${2:-0}" = "1" ] || exit 2
  fi
  if ! ends_in_marker "$by"; then check_marker "$T/cs.p" "$sf" "$n" || cs_refuse "$HDR_MSG"; fi
  [ -z "$CS_CITE" ] || while read -r tag line s nlines cited; do
    [ "$tag" = "X" ] || continue
    check_cite_lines "$sf" "$line" "$nlines" || cs_refuse "$HDR_MSG"
  done < "$T/cs.p"
  CITE="$CS_CITE"
  # BATCH-INVARIANT AGREEMENT -- NEW CODE, not a moved merge line: skill, mode and lead_role against
  # the SEALED siblings (cs_sealed), self and drafts excluded. The comparison is the merge loop's raw
  # string test. Sealed siblings that disagree among themselves: WARN, pass. None sealed: pass.
  : > "$T/cs.sibs"
  for sib in "$cs_dir"/*.md; do
    [ -f "$sib" ] || continue
    case "${sib##*/}" in "$bn") continue ;; cross.md|cross-*.md|[0-9]*.md) ;; *) continue ;; esac
    cs_sealed "$sib" || continue
    parse_shard "$sib" > "$T/cs.sib.${sib##*/}" || continue
    printf '%s\n' "$sib" >> "$T/cs.sibs"
  done
  for k in skill mode lead_role; do
    own="$(field "$T/cs.p" "$k")"
    [ -n "$own" ] || continue
    ref=""; reff=""; nref=0
    while IFS= read -r sib; do
      v="$(field "$T/cs.sib.${sib##*/}" "$k")"
      [ -n "$v" ] || continue
      if [ "$nref" -eq 0 ]; then ref="$v"; reff="$(dirname -- "$sf")/${sib##*/}"; nref=1
      elif [ "$v" != "$ref" ]; then nref=2; fi
    done < "$T/cs.sibs"
    if [ "$nref" -eq 2 ]; then
      printf 'WARN: the sealed shards in %s disagree on %s among themselves; %s is not compared with them\n' "$(dirname -- "$sf")" "$k" "$sf" >&2
    elif [ "$nref" -eq 1 ] && [ "$ref" != "$own" ]; then
      cs_refuse "$sf declares $k '$own' where the sealed shard $reff declares '$ref'; every shard in a pass declares one $k, spelled as the first shard sealed spells it -- write '$ref'"
    fi
  done
  # THE SELF-ONLY VERDICT, before any subject is derived: a refusal here is REFUSED, never a SKIP.
  if [ "$CS_N" -gt 0 ]; then exit 2; fi
  CS_RAN="check_header, the marker count, ${CS_CITE:+the $CS_CITE: cite-line check, }the skill/mode/lead_role agreement"
  # THE SUBJECT, the merge's own derivation: a refusal here SKIPs the subject-dependent
  # artifact/artifact_sha check only.
  CS_SKIP=1
  if [ -n "$SUBJECT" ]; then
    SUBJ_MF="$SPRINT_DIR/requirements-subject.md"
    [ -f "$SUBJ_MF" ] || refuse "no subject manifest at $SUBJ_MF"
    SUBJ_MF="$(cd "$(dirname "$SUBJ_MF")" && pwd -P)/$(basename "$SUBJ_MF")"
    subj_stems_build
  elif [ "$CS_MODE" = files ]; then
    files_map_build
    if [ "$is_x" -eq 0 ]; then
      [ "$((10#$key))" -ge 1 ] && [ "$((10#$key))" -le "$K" ] || refuse "$bn names ordinal $key, outside 1..$K"
      key="$(printf '%0*d' "$W" "$((10#$key))")"
    fi
  elif [ -z "$DOCUMENT" ]; then
    # DOCUMENT MODE: the document is a merge's caller argument; here it is the shard's own artifact, and
    # it is a subject only if partition-document.sh splits it, as the merge requires (resolved above).
    refuse "no subject resolvable: $SPRINT_DIR holds no entry spelled exactly $ARTIFACT with two or more story files, and the shard's artifact names no file partition-document.sh splits"
  fi
  CS_SKIP=0
  if [ -z "$DOCUMENT" ]; then
    check_shard_artifact "$T/cs.p" "$sf" "$key" "$is_x" || cs_refuse "$HDR_MSG"
  fi
  [ "$CS_N" -eq 0 ] || exit 2
  printf 'SHARD-OK\n'; exit 0
}

# ---- THE DERIVED SET (BL-911; header: THE DERIVED SET) -------------------------------------------
# THE ERA, ONE IMPLEMENTATION. ERA_TOKEN, era_cmp and era_resolve are the convergence validator's own
# definitions, extracted from it (each declared exactly once, as at_key is), so the merge narrows exactly
# where the validator's arm N binds. Absent or duplicated: no era, the full map, nothing stamped.
# NARROW_ERA_TOKEN, declared there beside ERA_TOKEN, is loaded by the same read; absent or duplicated,
# D_NERA stays 0 and document and subject passes keep the full map with a `full width:` reason.
d_era_load() {
  local v n nn fn l tl="" tok
  D_ERA=0; D_NERA=0; D_NERA_STATE=""
  v="$(cd "$(dirname "$MERGE_SELF")" && pwd)/validate-adversarial-convergence.sh"
  [ -f "$v" ] || return 0
  n=0; nn=0
  # grep exits 1 on no token line: an empty capture, then one empty line, which matches neither case
  # arm, so n stays 0 and the `[ "$n" = 1 ]` below returns with no era, as before.
  tok="$(grep -E "^(NARROW_)?ERA_TOKEN='[^']+'\$" "$v")" || tok=""
  while IFS= read -r l; do
    case "$l" in ERA_TOKEN=*) n=$((n + 1)); tl="$l" ;; NARROW_ERA_TOKEN=*) nn=$((nn + 1)); [ "$nn" -gt 1 ] || eval "$l" ;; esac
  done <<< "$tok"
  [ "$n" = 1 ] || return 0
  eval "$tl"
  for fn in era_cmp era_resolve; do
    n="$(grep -c "^$fn() {" "$v")" || n=0
    [ "$n" = 1 ] || return 0
    eval "$(awk -v h="$fn() {" 'index($0, h) == 1 { on = 1 } on { print } on && /^}/ { exit }' "$v")"
  done
  ERA_STATE=""; D_ERA=1
  [ "$nn" = 1 ] && D_NERA=1
  return 0
}
# d_era_bound <sprint dir> <artifact> -> 0 when the era binds this series: its FIRST pass (the lowest
# `<artifact>-adversarial-p<k>.md`) and that pass's invoked_at go to era_resolve. A series with no
# earlier pass on disk has no predecessor and is never narrowed, so it is never asked.
d_era_bound() {
  [ "$D_ERA" -eq 1 ] || return 1
  d_first "$1" "$2" || return 1
  era_resolve "$D_FIRST" "$D_FIRST_AT"
  [ "$ERA_STATE" = bound ]
}
# d_first <sprint dir> <artifact> -> D_FIRST, the series' FIRST pass (the lowest k), and D_FIRST_AT, its
# invoked_at; 1 when the series has no pass on disk.
d_first() {
  local f k bk=-1
  D_FIRST=""; D_FIRST_AT=""
  for f in "$1/$2-adversarial-p"*.md; do
    [ -f "$f" ] || continue
    k="${f##*-adversarial-p}"; k="${k%.md}"
    case "$k" in ""|*[!0-9]*) continue ;; esac
    k=$((10#$k))
    if [ "$bk" -lt 0 ] || [ "$k" -lt "$bk" ]; then bk="$k"; D_FIRST="$f"; fi
  done
  [ -n "$D_FIRST" ] || return 1
  D_FIRST_AT="$(awk '/SKILL_INVOCATION_PROVENANCE v1/ { i = 1; next } /SKILL_INVOCATION_PROVENANCE_END/ { i = 0 } i && /^invoked_at:/ { sub(/^invoked_at:[ \t]*/, ""); sub(/[ \t].*$/, ""); print; exit }' "$D_FIRST")"
}
# d_nera <sprint dir> <artifact> -> D_NERA_STATE bound|legacy|notoken|undeclared, the NARROWING era of the
# series: the one era_resolve, asked once with NARROW_ERA_TOKEN swapped in for ERA_TOKEN, every ERA_* value
# restored after, so the cap's era and this one never share a cached answer.
d_nera() {
  local st="${ERA_TOKEN:-}" ss="${ERA_STATE:-}" sp="${ERA_STAMP:-}" sr="${ERA_ROOT:-}"
  [ -z "$D_NERA_STATE" ] || return 0
  if [ "$D_ERA" -ne 1 ] || [ "$D_NERA" -ne 1 ]; then D_NERA_STATE=undeclared; return 0; fi
  d_first "$1" "$2" || { D_NERA_STATE=legacy; return 0; }
  ERA_TOKEN="$NARROW_ERA_TOKEN"; ERA_STATE=""
  era_resolve "$D_FIRST" "$D_FIRST_AT"
  D_NERA_STATE="$ERA_STATE"
  ERA_TOKEN="$st"; ERA_STATE="$ss"; ERA_STAMP="$sp"; ERA_ROOT="$sr"
}
# d_pred <sprint dir> <artifact> <pass M> -> D_PRED, the series predecessor: the HIGHEST k < M with a
# `<artifact>-adversarial-p<k>.md` beside the series, never literal M-1 (a series may skip a number).
d_pred() {
  local f k best=-1
  D_PRED=""
  for f in "$1/$2-adversarial-p"*.md; do
    [ -f "$f" ] || continue
    k="${f##*-adversarial-p}"; k="${k%.md}"
    case "$k" in ""|*[!0-9]*) continue ;; esac
    k=$((10#$k))
    if [ "$k" -lt "$3" ] && [ "$k" -gt "$best" ]; then best="$k"; D_PRED="$f"; fi
  done
}
# d_pairs <artifact_sha value> -> `<stem>\t<sha>` per `<stem>=<sha>` / `<stem>@<sha>` pair, sha lowercased.
d_pairs() {
  local g=0
  case "$-" in *f*) g=1 ;; esac
  set -f
  printf '%s\n' $1 | awk -v sep="$PAIR_SEP" '{ n = match($0, sep); if (n > 1) print substr($0, 1, n - 1) "\t" tolower(substr($0, n + 1)) }'
  [ "$g" = 1 ] || set +f
}
# d_map <pass file> -> the fenced `## Shard ordinal map` block a merged pass embeds, one row per part.
d_map() { awk '/^## Shard ordinal map[ \t]*$/ { s = 1; next } s == 1 && /^```/ { s = 2; next } s == 2 && /^```/ { exit } s == 2' "$1"; }
# d_psha <label> <part_sha value> <map file> -> `<ordinal>\t<sha>` per map row on stdout, rc 0; rc 1 with
#   D_PSHA_WHY when the list is malformed, names other ordinals than the map's in its order, or counts
#   other than the map's rows.
d_psha() {
  local g=0 out
  D_PSHA_WHY=""
  case "$-" in *f*) g=1 ;; esac
  set -f
  out="$(printf '%s\n' $2 | awk -v lb="$1" -v fm="$3" '
    BEGIN { while ((getline l < fm) > 0) { split(l, c, "\t"); MO[++m] = c[1] + 0 } }
    NF == 0 { next }
    { n++; t = $0; p = index(t, "="); o = substr(t, 1, p - 1); s = substr(t, p + 1)
      if (p < 2 || o ~ /[^0-9]/ || length(s) != 64 || s ~ /[^0-9a-f]/) { print "BAD\tthe part_sha of " lb " is malformed: token " t " is not <ordinal>=<sha256>"; bad = 1; exit }
      if (n <= m && o + 0 != MO[n]) { print "BAD\tthe part_sha of " lb " lists ordinal " o " at position " n ", where its shard ordinal map has " MO[n]; bad = 1; exit }
      R[n] = o "\t" s }
    END { if (bad) exit
      if (n != m) { print "BAD\tthe part_sha of " lb " lists " (n + 0) " parts but its shard ordinal map has " (m + 0) " rows"; exit }
      for (i = 1; i <= n; i++) print R[i] }')"
  [ "$g" = 1 ] || set +f
  case "$out" in BAD*) D_PSHA_WHY="${out#BAD?}"; return 1 ;; esac
  printf '%s\n' "$out"
}
# d_prun <label> <part_run value> <map file> -> one run per line (`<o>,<o>,...`) on stdout, rc 0; rc 1 with
#   D_PSHA_WHY. The grammar: `-` (no cut table spans two parts) or runs joined by `;`, each two or more
#   distinct ordinals of the map joined by `,`, no ordinal in two runs.
d_prun() {
  local out
  D_PSHA_WHY=""
  [ "$2" = "-" ] && return 0
  # Every run is checked before ANY is printed: a good run ahead of a bad one must not reach the caller,
  # so the output is either all the runs (in END) or the one BAD line.
  out="$(printf '%s\n' "$2" | awk -v lb="$1" -v fm="$3" '
    BEGIN { while ((getline l < fm) > 0) { split(l, c, "\t"); IN[c[1] + 0] = 1 } }
    { n = split($0, R, ";")
      for (r = 1; r <= n; r++) {
        if (R[r] !~ /^[0-9]+(,[0-9]+)+$/) { print "BAD\tthe part_run of " lb " is malformed: run " R[r] " is not <ordinal>,<ordinal>[,...]"; bad = 1; exit }
        m = split(R[r], q, ",")
        for (i = 1; i <= m; i++) {
          if (!((q[i] + 0) in IN)) { print "BAD\tthe part_run of " lb " names ordinal " q[i] ", outside its shard ordinal map"; bad = 1; exit }
          if ((q[i] + 0) in SEEN) { print "BAD\tthe part_run of " lb " names ordinal " q[i] " twice"; bad = 1; exit }
          SEEN[q[i] + 0] = 1
        }
        G[++ng] = R[r]
      } }
    END { if (bad) exit; for (r = 1; r <= ng; r++) print G[r] }')"
  case "$out" in BAD*) D_PSHA_WHY="${out#BAD?}"; return 1 ;; esac
  printf '%s\n' "$out"
}
# derive_set <mode files|document|subject> <sprint dir> <artifact> <pass M> <current map> <current source> [<label>]
#   current source -- files: `<basename>\t<sha>` per story; document and subject: a file whose line 1 is
#   the current `part_sha:` value and line 2 the current `part_run:` value (the merge's, from disk;
#   --derived-set's, pass M's own), <label> naming it.
#   Sets D_PRED (empty: the first pass, nothing derived) and D_FULL (why the set fell to full width,
#   empty when derived); writes the derived ordinals, bare, to $T/d.out. Every input it cannot read
#   widens to the full map, never narrows.
#   DOCUMENT AND SUBJECT MODES ARE NARROWED BY PART CONTENT, never by ordinal or line range: a repair that
#   grows one section shifts every later boundary. A current part is UNCHANGED only when its digest
#   (subject: its (file, digest)) occurs exactly once in the predecessor's `part_sha:` and once in the
#   current list; a new, renamed or duplicated part is owed, both copies of a duplicate. A cited part maps
#   forward by the same unique digest. A cut table's run, as this pass NOTARIZES it in `part_run:` (written
#   from partition-document.sh --part-sha, the program that cuts the table), is owed whole when any member
#   is owed; no heading is read. FULL, with the reason: the series not bound under NARROW_ERA_TOKEN
#   (d_nera), either pass lacking `part_sha:` or `part_run:`, or either list malformed or not joinable to
#   its map.
derive_set() {
  local mode="$1" sd="$2" art="$3" m="$4" cmap="$5" csrc="$6" lb="${7:-the current partition}" pv pc pm pq nx c sv_c sv_o
  D_FULL=""
  : > "$T/d.out" || return 1
  d_pred "$sd" "$art" "$m"
  [ -n "$D_PRED" ] || return 0
  if [ "$mode" != files ]; then
    d_nera "$sd" "$art"
    case "$D_NERA_STATE" in
      bound) ;;
      legacy) D_FULL="$mode mode narrows only a series opened after the installed rulebook's '$NARROW_ERA_TOKEN' sentence was committed; this series is LEGACY"; return 0 ;;
      notoken) D_FULL="the installed rulebook carries no '$NARROW_ERA_TOKEN' sentence, so $mode mode is not narrowed"; return 0 ;;
      *) D_FULL="validate-adversarial-convergence.sh declares no single NARROW_ERA_TOKEN, so $mode mode is not narrowed"; return 0 ;;
    esac
    ri_formula_load
    if ri_pred_prov "$D_PRED"; then
      D_FULL="$(basename "$D_PRED") is inside the exit ceiling only through repair-introduced MAJORs, so the pass after it is the confirming pass and reviews the full map"; return 0
    fi
  fi
  d_map "$D_PRED" > "$T/d.pmap" || return 1
  sv_c="${CITE:-}"; sv_o="${OTHER:-}"
  if [ "$mode" = files ]; then CITE=stories; OTHER=""; else CITE=sections; OTHER=stories; fi
  parse_shard "$D_PRED" > "$T/d.px"; c=$?
  CITE="$sv_c"; OTHER="$sv_o"
  [ "$c" -eq 0 ] || { D_FULL="$(basename "$D_PRED") could not be parsed"; return 0; }
  [ -s "$T/d.pmap" ] || { D_FULL="$(basename "$D_PRED") carries no shard ordinal map"; return 0; }
  pc="$(digits "$(field "$T/d.px" findings_critical)")"; pm="$(digits "$(field "$T/d.px" findings_major)")"
  nx="$(awk '$1 == "X" && ($3 == "CRITICAL" || $3 == "MAJOR")' "$T/d.px" | grep -c .)" || nx=0
  # A CRITICAL a part shard and the cross shard both filed is counted once and headed twice (THE PAIRED CRITICAL).
  pq="$(digits "$(field "$T/d.px" findings_critical_paired)")"; pq="${pq:-0}"
  if [ -z "$pc" ] || [ -z "$pm" ] || [ "$nx" -ne $((pc + pm + pq)) ]; then
    D_FULL="$(basename "$D_PRED") declares ${pc:-?} CRITICAL / ${pm:-?} MAJOR but heads $nx such findings, so its open findings cannot be read"
    return 0
  fi
  awk '$1 == "X" && ($3 == "CRITICAL" || $3 == "MAJOR") { print $4 "\t" $5 }' "$T/d.px" > "$T/d.fx" || return 1
  if [ "$mode" = document ] || [ "$mode" = subject ]; then
    pv="$(field "$T/d.px" part_sha)"
    [ -n "$pv" ] || { D_FULL="$(basename "$D_PRED") carries no part_sha list (merged by an engine before $mode-mode narrowing)"; return 0; }
    d_psha "$(basename "$D_PRED")" "$pv" "$T/d.pmap" > "$T/d.ppairs" || { D_FULL="$D_PSHA_WHY"; return 0; }
    pv="$(field "$T/d.px" part_run)"
    [ -n "$pv" ] || { D_FULL="$(basename "$D_PRED") carries no part_run list (merged by an engine before cut-table runs were notarized)"; return 0; }
    d_prun "$(basename "$D_PRED")" "$pv" "$T/d.pmap" > /dev/null || { D_FULL="$D_PSHA_WHY"; return 0; }
    pv="$(sed -n 1p "$csrc")" || return 1
    [ -n "$pv" ] || { D_FULL="$lb carries no part_sha list of its own, so the set it owed cannot be recomputed"; return 0; }
    d_psha "$lb" "$pv" "$cmap" > "$T/d.cpairs" || { D_FULL="$D_PSHA_WHY"; return 0; }
    pv="$(sed -n 2p "$csrc")" || return 1
    [ -n "$pv" ] || { D_FULL="$lb carries no part_run list of its own, so the set it owed cannot be recomputed"; return 0; }
    d_prun "$lb" "$pv" "$cmap" > "$T/d.cruns" || { D_FULL="$D_PSHA_WHY"; return 0; }
    # ONE awk: the content join (key: digest, subject (file, digest); unchanged = unique on both sides),
    # the cited parts mapped forward by that unique key, then the NOTARIZED cut-table runs (B1).
    awk -F'\t' -v md="$mode" -v fp="$T/d.pmap" -v fc="$cmap" -v pp="$T/d.ppairs" -v cp="$T/d.cpairs" -v fr="$T/d.cruns" -v fx="$T/d.fx" '
      FILENAME == pp { PS[$1 + 0] = $2; next }
      FILENAME == cp { CS[$1 + 0] = $2; next }
      FILENAME == fr { nr++; RUN[nr] = $0; next }
      FILENAME == fp || FILENAME == fc {
        sd = (FILENAME == fp) ? "P" : "C"
        fl = (md == "subject") ? $2 : "-"
        n = ++NR_[sd]; O[sd, n] = $1 + 0; F[sd, n] = fl
        if (sd == "P") PORD[$1 + 0] = n; else CORD[$1 + 0] = n
        next
      }
      FILENAME == fx { nf++; FN[nf] = $1; FCI[nf] = $2; next }
      END {
        np = NR_["P"] + 0; nc = NR_["C"] + 0
        for (j = 1; j <= np; j++) { k = F["P", j] SUBSEP PS[O["P", j]]; PK[j] = k; PC[k]++ }
        for (i = 1; i <= nc; i++) { k = F["C", i] SUBSEP CS[O["C", i]]; CK[i] = k; CC[k]++; CI[k] = i }
        for (i = 1; i <= nc; i++) if (!(PC[CK[i]] == 1 && CC[CK[i]] == 1)) OW[i] = 1
        for (f = 1; f <= nf; f++) {
          if (FN[f] != 1) { print "FULL\ta CRITICAL or MAJOR finding of the predecessor carries " FN[f] " citation lines"; exit }
          m = split(FCI[f], cc, ",")
          for (q = 1; q <= m; q++) {
            if (cc[q] !~ /^[0-9]+$/ || !((cc[q] + 0) in PORD)) { print "FULL\tthe predecessor cites ordinal " cc[q] ", outside its own ordinal map"; exit }
            k = PK[PORD[cc[q] + 0]]
            if (PC[k] == 1 && CC[k] == 1) OW[CI[k]] = 1
          }
        }
        # B1: a notarized run (this pass s own `part_run:`, the pieces of one cut table) is owed whole
        # when any member is owed. Nothing else widens.
        for (r = 1; r <= nr; r++) {
          m = split(RUN[r], rr, ","); hit = 0
          for (q = 1; q <= m; q++) if (OW[CORD[rr[q] + 0]]) hit = 1
          if (hit) for (q = 1; q <= m; q++) OW[CORD[rr[q] + 0]] = 1
        }
        for (i = 1; i <= nc; i++) if (OW[i]) print "O\t" O["C", i]
      }' "$T/d.ppairs" "$T/d.cpairs" "$T/d.cruns" "$T/d.pmap" "$cmap" "$T/d.fx" > "$T/d.res" || { D_FULL="the derivation over $(basename "$D_PRED") did not run"; return 0; }
    case "$(head -1 "$T/d.res")" in
      FULL*) D_FULL="$(head -1 "$T/d.res" | cut -f2-)"; return 0 ;;
    esac
    awk -F'\t' '$1 == "O" { print $2 }' "$T/d.res" > "$T/d.out"
    return 0
  fi
  pv="$(field "$T/d.px" artifact_sha)"
  d_pairs "$pv" > "$T/d.psha"
  [ -s "$T/d.psha" ] || { D_FULL="$(basename "$D_PRED") notarizes no <stem>=<sha> list"; return 0; }
  awk -F'\t' 'FILENAME == ARGV[1] { P[$1] = $2; next }
    { s = $1; sub(/\.md$/, "", s); print $1 "\t" ((s in P && P[s] == $2) ? "same" : "changed") }' \
    "$T/d.psha" "$csrc" > "$T/d.src" || return 1
  # ONE awk: the changed stories (by stem sha, keyed on story BASENAME, never on an ordinal) and the
  # open-finding stories (the stories the predecessor CRITICAL and MAJOR findings cite, through ITS
  # ordinal map, rendered onto the current one).
  awk -F'\t' -v fp="$T/d.pmap" -v fc="$cmap" -v fs="$T/d.src" -v fx="$T/d.fx" '
    FILENAME == fp || FILENAME == fc {
      sd = (FILENAME == fp) ? "P" : "C"
      { o = $1 + 0; g = $2; key = $2 }
      n = ++NR_[sd]; O[sd, n] = o; G[sd, n] = g; K[sd, n] = key
      if (sd == "P") PORD[o] = n; else CKEY[key] = n
      next
    }
    FILENAME == fs { GS[$1] = $2; next }
    FILENAME == fx { nf++; FN[nf] = $1; FCI[nf] = $2; next }
    END {
      nc = NR_["C"] + 0
      for (i = 1; i <= nc; i++) if (!(G["C", i] in GS) || GS[G["C", i]] != "same") CH[i] = 1
      for (f = 1; f <= nf; f++) {
        if (FN[f] != 1) { print "FULL\ta CRITICAL or MAJOR finding of the predecessor carries " FN[f] " citation lines"; exit }
        m = split(FCI[f], cc, ",")
        for (q = 1; q <= m; q++) {
          if (cc[q] !~ /^[0-9]+$/ || !((cc[q] + 0) in PORD)) { print "FULL\tthe predecessor cites ordinal " cc[q] ", outside its own ordinal map"; exit }
          j = PORD[cc[q] + 0]
          if (K["P", j] in CKEY) OP[CKEY[K["P", j]]] = 1
        }
      }
      for (i = 1; i <= nc; i++) if (CH[i] || OP[i]) print "O\t" O["C", i]
    }' "$T/d.pmap" "$cmap" "$T/d.src" "$T/d.fx" > "$T/d.res" || { D_FULL="the derivation over $(basename "$D_PRED") did not run"; return 0; }
  case "$(head -1 "$T/d.res")" in
    FULL*) D_FULL="$(head -1 "$T/d.res" | cut -f2-)"; return 0 ;;
  esac
  awk -F'\t' '$1 == "O" { print $2 }' "$T/d.res" > "$T/d.out"
}
# --derived-set <pass file>: the set pass M OWED, recomputed from pass M's own notarized record (its
# embedded map and its `<stem>=<sha>` list, or, for a document or subject pass, its `part_sha:` list).
# stdout `FROM\t<predecessor>`, then `FULL\t<why>` when the set fell to full width (derive_set names
# why), then one bare ordinal per line. Exit 0; 3 no predecessor (the first pass); 2 refused.
derived_set_main() {
  local pf="$1" b art m pv dm
  [ -f "$pf" ] || { printf 'REFUSED: %s is not a pass file\n' "$pf"; return 2; }
  T="$(mktemp -d "${TMPDIR:-/tmp}/merge-adversarial-shards.XXXXXX")" || { printf 'REFUSED: mktemp failed\n'; return 2; }
  trap 'rm -rf "$T"' EXIT
  # A RELATIVE operand may begin with `-`: dirname/basename take `--`, and the dir is entered as ./<dir>
  # (merge_locate's reason: a bare `cd -x…` reads an option, and CDPATH redirects a bare or `--` operand).
  SPRINT_DIR="$(dirname -- "$pf")"; case "$SPRINT_DIR" in /*) ;; *) SPRINT_DIR="./$SPRINT_DIR" ;; esac
  SPRINT_DIR="$(cd "$SPRINT_DIR" && pwd)" || return 2
  b="$(basename -- "$pf")"; art="${b%-adversarial-p*}"; m="${b##*-adversarial-p}"; m="${m%.md}"
  case "$m" in ""|*[!0-9]*) printf 'REFUSED: %s is not <artifact>-adversarial-p<M>.md\n' "$b"; return 2 ;; esac
  m=$((10#$m))
  d_map "$pf" > "$T/cmap" || return 2
  [ -s "$T/cmap" ] || { printf 'REFUSED: %s embeds no shard ordinal map; it is not a merged pass\n' "$b"; return 2; }
  CITE=stories; OTHER=""
  parse_shard "$pf" > "$T/cpx" || return 2
  pv="$(field "$T/cpx" artifact_sha)"
  if [ "$art" = requirements ]; then dm=subject
  elif [[ $(printf '%s' "$pv" | tr 'A-F' 'a-f') =~ ^[a-f0-9]{64}$ ]]; then dm=document
  else dm=files; fi
  case "$dm" in
    files)
      d_pairs "$pv" > "$T/cpairs"
      awk -F'\t' 'FILENAME == ARGV[1] { P[$1] = $2; next } { s = $2; sub(/\.md$/, "", s); print $2 "\t" ((s in P) ? P[s] : "-") }' \
        "$T/cpairs" "$T/cmap" > "$T/csrc" || return 2
      derive_set files "$SPRINT_DIR" "$art" "$m" "$T/cmap" "$T/csrc" || return 2
      # A pass that dispatched EVERY ordinal of its map was merged full width (FILES_FULL_WHY) and owes the
      # full map; any other set is an older engine's narrowed pass and owes the derivation above.
      if [ -n "$D_PRED" ] && [ -z "$D_FULL" ] \
        && [ "$(printf '%s\n' $(field "$T/cpx" shard_tool_use_ids) | awk -F"$PAIR_SEP" 'NF >= 2 && $1 ~ /^[0-9]+$/ && $2 != "" { print $1 + 0 }' | LC_ALL=C sort -n -u | tr '\n' ' ')" \
          = "$(cut -f1 "$T/cmap" | awk '{ print $1 + 0 }' | LC_ALL=C sort -n -u | tr '\n' ' ')" ]; then
        D_FULL="$FILES_FULL_WHY"
      fi ;;
    *)
      # Narrowed by part content (derive_set) from pass M's OWN `part_sha:`; reads no document bytes.
      d_era_load
      printf '%s\n%s\n' "$(field "$T/cpx" part_sha)" "$(field "$T/cpx" part_run)" > "$T/cpsha" || return 2
      derive_set "$dm" "$SPRINT_DIR" "$art" "$m" "$T/cmap" "$T/cpsha" "$b" || return 2 ;;
  esac
  [ -n "$D_PRED" ] || return 3
  printf 'FROM\t%s\n' "$(basename "$D_PRED")"
  if [ -n "$D_FULL" ]; then printf 'FULL\t%s\n' "$D_FULL"; cut -f1 "$T/cmap" | awk '{ print $1 + 0 }'
  else awk '{ print $1 + 0 }' "$T/d.out"; fi
  return 0
}

# ---- THE REPAIR-INTRODUCED CLASS (BL-1175 item 6) ------------------------------------------------
# A MAJOR of pass M is REPAIR-INTRODUCED when the repair that ran between the series predecessor (d_pred:
# the highest k < M, never any earlier pass) and pass M wrote every span it quotes. It is computed here,
# never taken from the adversary's label, and a finding that cannot be joined BLOCKS (fail closed).
#   SNAPSHOT   a convergence merge (never --elicitation, --dry-run or --repair-introduced) writes the bytes
#              it notarized to `<sprint dir>/adversarial-snapshots/<sha256>`, one per stem, only when the
#              sha256 of the copy equals the notarized sha; otherwise none. The directory is untracked (its
#              own `.gitignore` reads `*`). The join reads snapshots only, never git: a pass merged by an
#              older engine, a fresh clone or a deleted snapshot has none, so its successor joins nothing.
#   QUOTE      a finding carries one or more `quote:` lines (parse_shard's Q line), outside a fence, inside
#              its `### ` finding, the line opening at column 1 with `quote:`. Read: drop `quote:`, then any
#              whitespace, and any trailing whitespace; in files and subject mode the text up to the FIRST
#              `:` is <stem> (the artifact_sha stem: the story basename without `.md`, or the subject stem)
#              and one space after that `:` is dropped; in document mode the whole rest is the span. So
#              `quote: <stem>: <span>` (files, subject) and `quote: <span>` (document). The span is copied
#              VERBATIM from ONE line of pass M's artifact, never joining two, no surrounding quotes or
#              backticks, at least 20 bytes. A C/M finding with no quote line is never refused (the
#              rulebook arrives after the engine): it is UNJOINABLE.
#   NEW        a span is NEW iff it occurs exactly once in pass M's snapshot of its stem and 0 times in the
#              predecessor's snapshot of that stem (a stem absent from the predecessor: 0 times in every predecessor stem).
#              More than once in M, absent from M, an unknown stem or a span under 20 bytes: UNJOINABLE.
#   ALL RULE   a MAJOR is repair-introduced iff it carries a key (`<shard file>#<id>`, J3's key) and EVERY
#              quote is NEW. One old quote: not repair-introduced. One unjoinable quote, or none, or no
#              finding id: UNJOINABLE. CRITICALs are classed and printed too, and always block.
#   ABSENT     no predecessor (the first pass): r=0, nothing to join. A predecessor whose artifact_sha
#              names no sha, or ANY snapshot of pass M or of the predecessor absent or unreadable: EVERY
#              MAJOR is UNJOINABLE and the share below is not computed (never an absent file read as empty).
#   CEILING    per stem, the changed share = bytes of M words not in the predecessor (word multiset, a word a
#              run of non-blanks) / word bytes of M. Any stem above 15%: EVERY MAJOR of pass M counts
#              unjoined, and the merge says why. LIMIT: a multiset does not see order, so a repair that only
#              reorders words reads as 0 changed; the QUOTE test above still requires every span to be new.
#   MEASURE    the pass header names the measure its counts were taken under, `repair_share_measure: words`,
#              chosen BEFORE the join: a new pass takes words; a pass file already on disk keeps its own, and
#              one with no such line was measured by LINES (line multiset, each line with its newline) at 25%
#              and re-derives that way, with no line printed. The predecessor's measure is never read here.
#              A stem absent from the predecessor (a story added
#              between the passes) rewrote nothing: its H row reads 100% and it is never held to the ceiling;
#              a quote in such a stem is NEW only when it occurs 0 times in EVERY predecessor stem, so text a
#              rename or a move carried over reads OLD.
#   FORMULA    blocking = blocking_major, declared ONCE in validate-adversarial-convergence.sh beside
#              MAJOR_EXIT_CEILING and loaded here (ri_formula_load, as d_era_load loads era_resolve). A
#              failed load is r=0 -- today's rule, never an open exit -- and a NOTE says why.
#   HEADER     `findings_major_repair_introduced: <r>`, `findings_major_unjoined: <u>` and, when r > 0,
#              `repair_introduced_keys: <key> ...` (convergence axis, never on a first pass, which stays
#              byte-identical). A NOTE on stderr counts the C/M findings carrying no quote line (pass 2+).
#   --repair-introduced <pass file> re-derives the three from pass M's own bytes and the snapshots on disk
#              and writes nothing: `REPAIR-INTRODUCED\t<r>\t<u>\t<keys>` exit 0; `PENDING\t<why>` exit 3
#              when a snapshot is absent; exit 2 refused. Then the per-finding and per-stem rows.
#   Calibration of the 25% LINE ceiling, measured with ri_derive's own share loop on graph blobs (read-only):
#   the arm R header in validate-adversarial-convergence.sh.
#   CONFIRMING PASS   a pass inside the MAJOR ceiling only through the repair-introduced discount closes the
#              series only when its predecessor was PROVISIONAL (provisional_counts and provisional_pass,
#              declared beside blocking_major and loaded with it). Otherwise it is itself provisional: stamped
#              EXIT_CONDITION_NOT_MET, and the pass after it owes the full map (derive_set).
# THE SNAPSHOT LOCATION, declared once: `<sprint dir>/<RI_SNAPS>/<64-hex sha256>`, no extension.
RI_SNAPS=adversarial-snapshots
ri_formula_load() {
  local v n fn
  RI_FORMULA=0; RI_LOAD_WHY=""; RI_PROV=0; RI_MCEIL=""
  v="$(cd "$(dirname "$MERGE_SELF")" && pwd)/validate-adversarial-convergence.sh"
  [ -f "$v" ] || { RI_LOAD_WHY="$v is absent"; return 0; }
  n="$(grep -c '^blocking_major() {' "$v")" || n=0
  [ "$n" = 1 ] || { RI_LOAD_WHY="found $n 'blocking_major() {' definitions in $v (want exactly 1)"; return 0; }
  eval "$(awk 'index($0, "blocking_major() {") == 1 { on = 1 } on { print } on && /^}/ { exit }' "$v")"
  declare -F blocking_major > /dev/null || { RI_LOAD_WHY="blocking_major did not load from $v"; return 0; }
  RI_FORMULA=1
  # THE PROVISIONAL PREDICATE, from the same file. A failed load leaves RI_PROV 0: no pass is provisional.
  RI_MCEIL="$(sed -n 's/^MAJOR_EXIT_CEILING=\([0-9][0-9]*\)$/\1/p' "$v" | head -1)"
  [ -n "$RI_MCEIL" ] || return 0
  for fn in provisional_counts provisional_pass; do
    n="$(grep -c "^$fn() {" "$v")" || n=0
    [ "$n" = 1 ] || return 0
    eval "$(awk -v h="$fn() {" 'index($0, h) == 1 { on = 1 } on { print } on && /^}/ { exit }' "$v")"
    declare -F "$fn" > /dev/null || return 0
  done
  RI_PROV=1
}
# ri_hdr_get <file> <key> -> the first value of that key inside the file's provenance block.
ri_hdr_get() {
  awk -v k="$2:" '/SKILL_INVOCATION_PROVENANCE v1/ { i = 1; next } /SKILL_INVOCATION_PROVENANCE_END/ { i = 0 }
    i && index($0, k) == 1 { v = substr($0, length(k) + 1); sub(/^[ \t]+/, "", v); sub(/[ \t\r]+$/, "", v); print v; exit }' "$1" 2> /dev/null
}
# ri_measure_of <pass file> -> RI_MEASURE lines|words, the measure that pass's stored counts were taken under.
ri_measure_of() { if [ "$(ri_hdr_get "$1" repair_share_measure)" = words ]; then RI_MEASURE=words; else RI_MEASURE=lines; fi; }
# ri_pred_prov <pass file> -> 0 when that pass's HEADER reads provisional. Attestation is the caller's to ask: the
# merge asks it before it stamps, derive_set does not (a full-width pass is the safe answer).
ri_pred_prov() {
  local f="$1" mg=0
  [ -n "$f" ] && [ -f "$f" ] && [ "${RI_PROV:-0}" -eq 1 ] || return 1
  [ -z "$(ri_hdr_get "$f" shard_tool_use_ids)" ] || mg=1
  provisional_pass "$RI_MCEIL" "$mg" attested "$(ri_hdr_get "$f" repair_share_measure)" "$(ri_hdr_get "$f" verdict)" \
    "$(ri_hdr_get "$f" findings_critical)" "$(ri_hdr_get "$f" findings_major)" \
    "$(ri_hdr_get "$f" findings_major_underived)" "$(ri_hdr_get "$f" findings_major_repair_introduced)"
}
# ri_pairs <artifact_sha value> -> `<stem>\t<sha>` per pair; one bare sha256 (document mode) is stem `-`.
ri_pairs() {
  local x
  x="$(printf '%s' "$1" | tr 'A-F' 'a-f')"; x="${x#"${x%%[! ]*}"}"; x="${x%"${x##*[! ]}"}"
  if [[ $x =~ $RE_SHA ]]; then printf -- '-\t%s\n' "$x"; else d_pairs "$1"; fi
}
# ri_derive <text> <pass basename> <pass-M pairs file> <sprint dir> <artifact> <M> <pass-M snapshot dir>
#   -> RI_STATE first|derived|pending, RI_WHY, RI_R, RI_UNJ, RI_UNQ, RI_KEYS, RI_CEIL.
#   The predecessor's snapshots are read from <sprint dir>/adversarial-snapshots only. Reads RI_MEASURE (MEASURE
#   above), which the caller sets first; RI_CPCT is the ceiling percentage that measure carries.
ri_derive() {
  local txt="$1" pb="$2" np="$3" sd="$4" art="$5" m="$6" nd="$7" st sh miss="" allunj=0
  local ocite="$CITE" oother="$OTHER"
  RI_STATE=derived; RI_WHY=""; RI_R=0; RI_UNJ=0; RI_UNQ=0; RI_KEYS=""; RI_CEIL=""
  RI_CPCT=25; [ "$RI_MEASURE" != words ] || RI_CPCT=15
  CITE=stories; OTHER=""
  parse_shard "$txt" > "$T/ri.p" || { CITE="$ocite"; OTHER="$oother"; RI_STATE=pending; RI_WHY="$pb did not parse"; return 0; }
  : > "$T/ri.man"
  d_pred "$sd" "$art" "$m"
  if [ -z "$D_PRED" ]; then
    RI_STATE=first; allunj=1
  else
    CITE=stories; OTHER=""
    parse_shard "$D_PRED" > "$T/ri.pp" || miss="$miss $(basename "$D_PRED") did not parse;"
    ri_pairs "$(field "$T/ri.pp" artifact_sha)" > "$T/ri.o"
    [ -s "$np" ] || miss="$miss $pb names no artifact_sha;"
    [ -s "$T/ri.o" ] || miss="$miss $(basename "$D_PRED") names no artifact_sha;"
    while IFS="$(printf '\t')" read -r st sh; do
      if [ -f "$nd/$sh" ] && [ -r "$nd/$sh" ]; then printf 'N\t%s\t%s\n' "$st" "$nd/$sh" >> "$T/ri.man"
      else miss="$miss $pb $st snapshot $sh absent;"; fi
    done < "$np"
    while IFS="$(printf '\t')" read -r st sh; do
      if [ -f "$sd/$RI_SNAPS/$sh" ] && [ -r "$sd/$RI_SNAPS/$sh" ]; then printf 'O\t%s\t%s\n' "$st" "$sd/$RI_SNAPS/$sh" >> "$T/ri.man"
      else miss="$miss $(basename "$D_PRED") $st snapshot $sh absent;"; fi
    done < "$T/ri.o"
    if [ -n "$miss" ]; then RI_STATE=pending; RI_WHY="${miss# }"; allunj=1; : > "$T/ri.man"; fi
  fi
  CITE="$ocite"; OTHER="$oother"
  awk -v allunj="$allunj" -v pb="$pb" -v words="$([ "$RI_MEASURE" = words ] && echo 1 || echo 0)" -v cp="$RI_CPCT" \
    -v first="$([ "$RI_STATE" = first ] && echo 1 || echo 0)" '
    # wshare(<N stem>, <O stem>): the changed word bytes of the N stem into ch, its word bytes into tot. WC is the O
    # stem word multiset, built fresh per call, so the line counts (OC) are never touched.
    function wshare(ns_, os_,   i, j, n, w, WC) {
      ch = 0; tot = 0
      for (i = 1; i <= ON[os_]; i++) { n = split(OL[os_, i], w, " "); for (j = 1; j <= n; j++) WC[w[j]]++ }
      for (i = 1; i <= NN[ns_]; i++) {
        n = split(NL[ns_, i], w, " ")
        for (j = 1; j <= n; j++) { tot += length(w[j]); if (WC[w[j]] > 0) WC[w[j]]--; else ch += length(w[j]) }
      }
    }
    function occ(stem, span, side, cap,   i, n, s, p, c) {
      c = 0; n = (side == "N") ? NN[stem] : ON[stem]
      for (i = 1; i <= n; i++) {
        s = (side == "N") ? NL[stem, i] : OL[stem, i]
        while ((p = index(s, span)) > 0) { c++; if (c >= cap) return c; s = substr(s, p + 1) }
      }
      return c
    }
    FILENAME == ARGV[1] {
      split($0, a, "\t"); st = a[2]; n = 0
      while ((gs = (getline l < a[3])) > 0) { n++; if (a[1] == "N") NL[st, n] = l; else { OL[st, n] = l; OC[st, l]++ } }
      if (gs < 0) { bad = bad " " a[3] " unreadable;" }
      close(a[3])
      if (a[1] == "N") { NN[st] = n; ns[++nst] = st } else { ON[st] = n; if (!(st in OS)) osl[++nos] = st; OS[st] = 1 }
      next
    }
    $1 == "X" { fl[++nf] = $2; fsev[$2] = $3; next }
    $1 == "K" { kid[$2] = $4; next }
    $1 == "S" { sl[++nsl] = $2; sf[nsl] = $3; next }
    $1 == "Q" { v = $0; sub(/^Q [0-9]+ /, "", v); nq[$2]++; qv[$2, nq[$2]] = v; next }
    END {
      if (bad != "") { allunj = 1; print "E\t" bad }
      ceil = ""
      if (!allunj) {
        for (j = 1; j <= nst; j++) {
          st = ns[j]; ch = 0; tot = 0
          if (words) { if (st in OS) wshare(st, st); else { for (i = 1; i <= NN[st]; i++) { n = split(NL[st, i], w, " "); for (k = 1; k <= n; k++) tot += length(w[k]) } ch = tot } }
          else for (i = 1; i <= NN[st]; i++) {
            l = NL[st, i]; tot += length(l) + 1
            if ((st in OS) && OC[st, l] > 0) OC[st, l]--; else ch += length(l) + 1
          }
          print "H\t" st "\t" (tot > 0 ? int(ch * 1000 / tot) / 10 : 0) "%\t" ch "\t" tot
          if ((st in OS) && tot > 0 && ch * 100 > tot * cp) ceil = ceil " " st "=" int(ch * 1000 / tot) / 10 "%"
        }
        # A RENAMED story: a stem new in this pass is paired with the predecessor stem it shares the most lines with among
        # those this pass dropped, when it shares at least 20% of its own bytes by lines, and the same ceiling applies to the
        # pair (the new stem against the dropped stem it came from). An unrelated add plus drop that shares 20% or more of
        # its bytes by chance (boilerplate) reads as a rename: the false-positive shape.
        for (j = 1; j <= nst; j++) {
          st = ns[j]; if (st in OS) continue
          tot = 0; for (i = 1; i <= NN[st]; i++) tot += length(NL[st, i]) + 1
          best = ""; bm = 0
          for (k = 1; k <= nos; k++) {
            o = osl[k]; if ((o in NN) || (o in used)) continue
            split("", tc); m = 0
            for (i = 1; i <= NN[st]; i++) { l = NL[st, i]; tc[l]++; if ((o SUBSEP l) in OC && tc[l] <= OC[o, l]) m += length(l) + 1 }
            if (m > bm) { bm = m; best = o }
          }
          if (best == "" || tot == 0 || bm * 5 < tot) continue
          used[best] = 1; ch = tot - bm
          if (words) { wshare(st, best); if (tot == 0) continue }
          print "H\t" st "\t" int(ch * 1000 / tot) / 10 "%\t" ch "\t" tot
          if (ch * 100 > tot * cp) ceil = ceil " " st "=" int(ch * 1000 / tot) / 10 "%"
        }
      }
      if (ceil != "") print "C\t" substr(ceil, 2)
      doc = (nst == 1 && ns[1] == "-")
      for (f = 1; f <= nf; f++) {
        x = fl[f]; s = fsev[x]
        if (s != "CRITICAL" && s != "MAJOR") continue
        sh = pb
        for (i = 1; i <= nsl; i++) if (sl[i] + 0 < x + 0) sh = sf[i]
        key = (x in kid) ? sh "#" kid[x] : sh ":" x
        if (nq[x] + 0 == 0) unq++
        if (first) { print "F\t" key "\t" s "\tFIRST\tno predecessor"; continue }
        why = ""
        if (allunj) why = "a snapshot is absent"
        else if (ceil != "") why = "the " cp "% rewrite ceiling"
        else if (nq[x] + 0 == 0) why = "no quote line"
        else if (!(x in kid)) why = "no finding id"
        cls = (why == "") ? "NEW" : "UNJ"
        for (q = 1; cls != "UNJ" && q <= nq[x]; q++) {
          v = qv[x, q]
          if (doc) { st = "-"; sp = v }
          else { p = index(v, ":"); if (p < 2) { cls = "UNJ"; why = "quote " q " names no <stem>:"; break }
            st = substr(v, 1, p - 1); sp = substr(v, p + 1); if (substr(sp, 1, 1) == " ") sp = substr(sp, 2) }
          if (!(st in NN)) { cls = "UNJ"; why = "quote " q " stem " st " is not in artifact_sha"; break }
          if (length(sp) < 20) { cls = "UNJ"; why = "quote " q " is under 20 bytes"; break }
          c = occ(st, sp, "N", 2)
          if (c != 1) { cls = "UNJ"; why = "quote " q " occurs " (c > 1 ? "more than once" : "0 times") " in this pass"; break }
          if ((st in OS) && occ(st, sp, "O", 1) > 0) { cls = "OLD"; why = why " quote " q " predates the repair;" }
          else if (!(st in OS)) { for (j = 1; j <= nos; j++) if (occ(osl[j], sp, "O", 1) > 0) break
            if (j <= nos) { cls = "OLD"; why = why " quote " q " predates the repair (in " osl[j] ");" } }
        }
        if (cls == "NEW") why = "every quote written by the repair"
        print "F\t" key "\t" s "\t" cls "\t" why
        if (s != "MAJOR") continue
        if (cls == "UNJ") unj++
        else if (cls == "NEW") { nr++; print "K\t" key }
      }
      print "R\t" nr + 0; print "U\t" unj + 0; print "Q\t" unq + 0
    }' "$T/ri.man" "$T/ri.p" > "$T/ri.out" || { RI_STATE=pending; RI_WHY="the join did not run"
      RI_UNJ="$(awk '$1 == "X" && $3 == "MAJOR" { n++ } END { print n + 0 }' "$T/ri.p")"; return 0; } # none was placed
  RI_R="$(awk -F'\t' '$1 == "R" { print $2 }' "$T/ri.out")"
  RI_UNJ="$(awk -F'\t' '$1 == "U" { print $2 }' "$T/ri.out")"
  RI_UNQ="$(awk -F'\t' '$1 == "Q" { print $2 }' "$T/ri.out")"
  RI_KEYS="$(awk -F'\t' '$1 == "K" { printf " %s", $2 }' "$T/ri.out")"
  RI_CEIL="$(awk -F'\t' '$1 == "C" { print $2 }' "$T/ri.out")"
  if grep -q '^E' "$T/ri.out"; then RI_STATE=pending; RI_WHY="$(awk -F'\t' '$1 == "E" { print $2 }' "$T/ri.out")"; fi
  [ -n "$RI_R" ] || { RI_STATE=pending; RI_WHY="the join printed no count"; RI_R=0; RI_KEYS=""; }
  return 0
}
# ---- THE PAIRED CRITICAL ----------------------------------------------------------------------------
# One defect filed as a CRITICAL by a part shard and again by a cross shard is ONE defect. The two are paired,
# and counted once in findings_critical and findings_critical_prior_scope, only when ALL hold:
#   QUOTES     the part finding carries a `quote:` line and every one of its values is a value of the cross finding
#   ORDINAL    the cross finding cites the part's ordinal
#   TITLE      the headings after the severity word share at least 5 words and at least 0.25 of all their words (a
#              word: a run of 4 or more of [a-z0-9.-], lowercased)
#   SCOPE      both shards declare findings_critical_prior_scope equal to findings_critical, so one subtraction from
#              each merged count is right
#   ONE TO ONE each finding is in at most one pair; a part finding takes its closest unpaired title
# Anything unmet leaves both counted. Both findings stay in the body, and `findings_critical_paired: <n>` records how
# many were paired: a reader that counts headings adds it back, and so does the next pass's divergence comparison.
# Reads parse_shard's rows ($T/parse.<key>), and each heading by the line number its X row carries. -> PAIRED
pair_criticals() {
  local k f c p nx=0 np=0
  PAIRED=0; : > "$T/pq.in" || return 1
  for k in $ORDINALS $CROSS_KEYS; do
    c="$(digits "$(field "$T/parse.$k" findings_critical)")"; p="$(digits "$(field "$T/parse.$k" findings_critical_prior_scope)")"
    [ -n "$c" ] && [ "$c" -gt 0 ] && [ "$c" = "$p" ] || continue
    f="$(awk -F'\t' -v k="$k" '$1 == k { print $2; exit }' "$T/shards")"
    printf '%s\t%s\t%s\n' "$k" "$T/parse.$k" "$f" >> "$T/pq.in"
    case "$k" in cross|cross-*) nx=1 ;; *) np=1 ;; esac
  done
  [ "$nx" -eq 1 ] && [ "$np" -eq 1 ] || return 0
  awk -F'\t' '
    function words(h, set,   n, s) {
      n = 0; s = tolower(substr(h, index(h, "CRITICAL") + 8))
      while (match(s, /[a-z0-9.-]+/)) { if (RLENGTH >= 4) set[++n] = substr(s, RSTART, RLENGTH); s = substr(s, RSTART + RLENGTH) }
      return n
    }
    function overlap(a, b,   A, B, SA, SB, na, nb, i, sh, un) {
      na = words(T[a], A); nb = words(T[b], B); sh = 0; un = 0
      for (i = 1; i <= na; i++) if (!(A[i] in SA)) { SA[A[i]] = 1; un++ }
      for (i = 1; i <= nb; i++) if (!(B[i] in SB)) { SB[B[i]] = 1; if (B[i] in SA) sh++; else un++ }
      return (sh >= 5 && sh * 4 >= un) ? sh / un : 0
    }
    {
      key = $1; pf = $2; sf = $3; isx = (key ~ /^cross/); split("", at)
      while ((gs = (getline l < pf)) > 0) {
        if (l ~ /^X /) { split(l, x, " "); if (x[3] == "CRITICAL") { n++; X[n] = isx; K[n] = key; C[n] = "," x[5] ","; at[x[2]] = n } }
        else if (l ~ /^Q /) { m = substr(l, 3); p = index(m, " "); ln = substr(m, 1, p - 1); QL[pf, ln] = ++qn[pf, ln]; QV[pf, ln, qn[pf, ln]] = substr(m, p + 1) }
      }
      if (gs < 0) exit 1
      close(pf); r = 0
      while ((gs = (getline l < sf)) > 0) { r++; if (r in at) { T[at[r]] = l; NQ[at[r]] = qn[pf, r] + 0; for (q = 1; q <= qn[pf, r]; q++) { V[at[r], q] = QV[pf, r, q]; S[at[r], QV[pf, r, q]] = 1 } } }
      if (gs < 0) exit 1
      close(sf)
    }
    END {
      for (a = 1; a <= n; a++) {
        if (X[a] || NQ[a] == 0) continue
        best = 0; bo = 0
        for (b = 1; b <= n; b++) {
          if (!X[b] || (b in used)) continue
          hit = 0; m = split(C[b], cc, ","); for (i = 1; i <= m; i++) if (cc[i] != "" && cc[i] + 0 == K[a] + 0) hit = 1
          for (q = 1; hit && q <= NQ[a]; q++) if (!((b, V[a, q]) in S)) hit = 0
          if (!hit) continue
          o = overlap(a, b); if (o > bo) { bo = o; best = b }
        }
        if (best) { used[best] = 1; print K[a] "\t" T[a] "\t" K[best] "\t" T[best] }
      }
    }' "$T/pq.in" > "$T/pq.out" || return 1
  while IFS="$(printf '\t')" read -r k f c p; do
    PAIRED=$((PAIRED + 1))
    printf 'NOTE: one CRITICAL filed twice is counted once: shard %s "%s" and shard %s "%s"\n' "$k" "${f#\#\#\# }" "$c" "${p#\#\#\# }" >&2
  done < "$T/pq.out"
  return 0
}
# ri_stage <N pairs file> <dir>: copy each stem's bytes into <dir>/<sha> when the copy hashes to the notarized sha.
ri_stage() {
  local st sh src
  mkdir -p "$2" || return 0
  while IFS="$(printf '\t')" read -r st sh; do
    if [ -n "$DOCUMENT" ]; then src="$DOCUMENT"
    elif [ -n "$SUBJECT" ]; then src="$SUBJ_ROOT/$(awk -v s="$st" '$1 == "file:" && $2 == s { print $3; exit }' "$T/mfiles")"
    else src="$STORIES_DIR/$st.md"; fi
    [ -f "$src" ] || continue
    cp "$src" "$2/$sh.tmp" 2> /dev/null || continue
    if [ "$(sha_of "$2/$sh.tmp")" = "$sh" ]; then mv "$2/$sh.tmp" "$2/$sh"; else rm -f "$2/$sh.tmp"; fi
  done < "$1"
  return 0
}
# ri_publish <staged dir>: each staged snapshot into <sprint dir>/adversarial-snapshots, replacing a differing one.
# The directory is UNTRACKED: it carries its own `.gitignore` reading `*` (which ignores itself too), written
# only when absent and never overwritten, so the consumer's own .gitignore is never edited.
ri_publish() {
  local f d="$SPRINT_DIR/$RI_SNAPS"
  for f in "$1"/*; do
    [ -f "$f" ] || continue
    case "$f" in *.tmp) continue ;; esac
    mkdir -p "$d" 2> /dev/null
    [ -e "$d/.gitignore" ] || printf '*\n' > "$d/.gitignore" 2> /dev/null \
      || printf 'NOTE: %s/.gitignore was not written\n' "$d" >&2
    [ -f "$d/${f##*/}" ] && cmp -s "$f" "$d/${f##*/}" && continue
    { cp "$f" "$d/${f##*/}.tmp.$$" && mv "$d/${f##*/}.tmp.$$" "$d/${f##*/}"; } \
      || printf 'NOTE: snapshot %s was not written; the next pass of this series joins nothing\n' "${f##*/}" >&2
  done
  return 0
}
# --repair-introduced <pass file>: THE REPAIR-INTRODUCED CLASS re-derived from pass M's own bytes; writes nothing.
repair_introduced_main() {
  local pf="$1" b art m
  [ -f "$pf" ] || { printf 'REFUSED: %s is not a pass file\n' "$pf"; return 2; }
  T="$(mktemp -d "${TMPDIR:-/tmp}/merge-adversarial-shards.XXXXXX")" || { printf 'REFUSED: mktemp failed\n'; return 2; }
  trap 'rm -rf "$T"' EXIT
  SPRINT_DIR="$(dirname -- "$pf")"; case "$SPRINT_DIR" in /*) ;; *) SPRINT_DIR="./$SPRINT_DIR" ;; esac
  SPRINT_DIR="$(cd "$SPRINT_DIR" && pwd)" || return 2
  b="$(basename -- "$pf")"; art="${b%-adversarial-p*}"; m="${b##*-adversarial-p}"; m="${m%.md}"
  case "$m" in ""|*[!0-9]*) printf 'REFUSED: %s is not <artifact>-adversarial-p<M>.md\n' "$b"; return 2 ;; esac
  m=$((10#$m))
  CITE=stories; OTHER=""
  parse_shard "$pf" > "$T/rp" || return 2
  ri_pairs "$(field "$T/rp" artifact_sha)" > "$T/rn"
  ri_measure_of "$pf"
  ri_derive "$pf" "$b" "$T/rn" "$SPRINT_DIR" "$art" "$m" "$SPRINT_DIR/$RI_SNAPS"
  ri_formula_load
  if [ "$RI_FORMULA" -ne 1 ]; then
    printf 'NOTE: the blocking formula did not load (%s); repair-introduced reads 0, today'"'"'s rule\n' "$RI_LOAD_WHY" >&2
    RI_R=0; RI_KEYS=""
  fi
  # The status row first; then one `F\t<key>\t<severity>\tNEW|OLD|UNJ|FIRST\t<why>` per CRITICAL and MAJOR,
  # one `H\t<stem>\t<share>\t<changed bytes>\t<bytes>` per stem, and `C\t<stems over the ceiling>` when any is.
  if [ "$RI_STATE" = pending ]; then printf 'PENDING\t%s\n' "$RI_WHY"
  else printf 'REPAIR-INTRODUCED\t%s\t%s\t%s\n' "$RI_R" "$RI_UNJ" "${RI_KEYS# }"; fi
  [ ! -f "$T/ri.out" ] || awk -F'\t' '$1 == "F" || $1 == "H" || $1 == "C"' "$T/ri.out"
  [ "$RI_STATE" != pending ] || return 3
  return 0
}

# ---- THE PHASES, asked in process (core/fixtures/content-seal/merge-arms.sh). Each is a pure move of
# the lines that stood at its call site below; the call sites run them in the same order.
merge_locate() {
SHARD_DIR="${1%/}"
[ -d "$SHARD_DIR" ] || refuse "shard directory $SHARD_DIR does not exist; pass the directory partition-document.sh --shard-dir printed (s<N>/shards/<artifact>-p<M>)"
# A RELATIVE operand is entered as ./<dir>: a bare `cd -x/...` reads `-x` as an option, `cd -- -` goes to
# OLDPWD, and an exported CDPATH redirects both a bare and a `--` operand. `./` is immune to all three, so the
# cd enters the very directory `[ -d ]` tested; with CDPATH unset the resolved SHARD_DIR string is unchanged.
case "$SHARD_DIR" in /*) ;; *) SHARD_DIR="./$SHARD_DIR" ;; esac
SHARD_DIR="$(cd "$SHARD_DIR" && pwd)" || refuse "shard directory $1 is not enterable"
merge_place
}
# THE PLACEMENT GRAMMAR, on the path STRING alone: no existence test and no cd, so --check-shard-dir
# asks it at dispatch time, before the directory exists, with the same lines the merge runs.
merge_place() {
SHARD_BASE="$(basename -- "$SHARD_DIR")"
SHARDS_PARENT="$(dirname -- "$SHARD_DIR")"
[ "$(basename -- "$SHARDS_PARENT")" = "shards" ] \
  || refuse "$SHARD_DIR is not under a shards/ directory (placement: s<N>/shards/<artifact>-p<M>/)"
SPRINT_DIR="$(dirname -- "$SHARDS_PARENT")"
case "$(basename -- "$SPRINT_DIR")" in
  s[0-9]*) ;;
  *) refuse "$SPRINT_DIR is not a sprint directory s<N>; pass a shard dir at <state>/planning-artifacts/s<N>/shards/<artifact>-p<M>/" ;;
esac
}
merge_rec_paths() {
REC_PLAN="$(dirname -- "$SPRINT_DIR")"
[ "$(basename -- "$REC_PLAN")" = "planning-artifacts" ] \
  || refuse "$SPRINT_DIR is not under a planning-artifacts/ directory; each shard's writer is read from <state>/planning-artifacts/.artifact-writes.jsonl, so the shard dir is <state>/planning-artifacts/s<N>/shards/<artifact>-p<M>/"
REC_STATE="$(dirname -- "$REC_PLAN")"
REC_WRITES="$REC_PLAN/.artifact-writes.jsonl"
REC_SPAWNS="$REC_STATE/spawn-ledger.jsonl"
REC_PROBES="$REC_STATE/subagent-context.jsonl"
REC_PREFIX="$(basename -- "$REC_STATE")/planning-artifacts/$(basename -- "$SPRINT_DIR")/shards/$SHARD_BASE/"
}
# THE NAME GRAMMAR: <artifact>-p<M>, and THE SERIES STEM IS NOT THE ARTIFACT (header). Split in two so
# --check-shard-dir can tell a name the convergence merge never reads (no -p<M>: an elicitation dir,
# which other mergers read) from a -p<M> name the merge refuses.
merge_name_derive() {
ARTIFACT="$(printf '%s' "$SHARD_BASE" | sed -n 's/^\(.*[^-]\)-p\([0-9][0-9]*\)$/\1/p')"
PASS="$(printf '%s' "$SHARD_BASE" | sed -n 's/^\(.*[^-]\)-p\([0-9][0-9]*\)$/\2/p')"
}
merge_name() {
[ -n "$ARTIFACT" ] && [ -n "$PASS" ] || refuse "shard directory name $SHARD_BASE is not <artifact>-p<M>; pass a shard dir named <artifact>-p<M> (e.g. stories-p2)"
PASS=$((10#$PASS))
case "$ARTIFACT" in *-adversarial) refuse "shard directory $SHARD_BASE names the series, not the artifact: the dir is s<N>/shards/<artifact>-p<M>/ and this would write ${ARTIFACT}-adversarial-p$PASS.md (carry-over-evaluation.md: s<N>/shards/coe-p<M>/)" ;; esac
}
# --check-shard-dir <dir>... (BL-976): the DISPATCH-TIME answer, asked by ai-dlc-dispatch-guard.sh for
# every planning shard dir an adversary brief names. Each dir runs merge_place, merge_rec_paths'
# planning-artifacts test, merge_name_derive and merge_name -- the lines a merge of that dir runs first
# -- in a subshell, since refuse exits. One line per dir, tab-separated:
#   OK<TAB><dir>                   the merge's placement and name grammar accept it
#   SKIP<TAB><dir>                 no -p<M> suffix: not a convergence pass dir (an elicitation dir)
#   REFUSED<TAB><dir><TAB><text>   the merge's own refusal text, verbatim
# Exit 0 when no line is REFUSED, 1 when one is, 3 on a usage error; never 2, which is refuse's.
# NOT JUDGED HERE: what depends on the merge MODE (files mode's s<N>/<artifact>/ directory, the
# requirements series' --subject) or on the bytes (every later phase); a brief names neither.
check_shard_dirs() {
  local d o rc=0
  for d in "$@"; do
    o="$( SHARD_DIR="${d%/}"; merge_place; merge_rec_paths; merge_name_derive
          if [ -z "$ARTIFACT" ] || [ -z "$PASS" ]; then printf 'SKIP\n'; exit 0; fi
          merge_name; printf 'OK\n' )"
    case "$o" in
      OK) printf 'OK\t%s\n' "$d" ;;
      SKIP) printf 'SKIP\t%s\n' "$d" ;;
      *) printf 'REFUSED\t%s\t%s\n' "$d" "$(printf '%s' "${o#REFUSED: }" | tr '\t\n' '  ')"; rc=1 ;;
    esac
  done
  return "$rc"
}
merge_seal_path() { SEAL="$(cd "$(dirname "$1")" && pwd)/content-seal.sh"; }
merge_seal_phase() {
if [ -f "$SEAL" ]; then
  cut -f2 "$T/shards" | bash "$SEAL" --check "$REC_STATE" - > "$T/seal" 2> "$T/seal.err"; SEAL_RC=$?
  case "$SEAL_RC" in
    0) ;;
    1) while IFS= read -r _sl; do [ -n "$_sl" ] && collect "$_sl"; done < "$T/seal" ;;
    *) refuse "the content-seal check over $REC_WRITES did not run (exit $SEAL_RC): $(head -1 "$T/seal.err")" ;;
  esac
  phase_barrier
  # THE LAST TOOL WRITE (BL-669): a shard whose last agent/session seal row is the top-level session's
  # carries the lead's bytes, re-sealed. Program rows are skipped by content-seal.sh, so a --mark after
  # the session's Edit cannot hide it. One call over every shard, as --check.
  _us="$(printf '\037')"
  cut -f2 "$T/shards" | bash "$SEAL" --last-tool-row "$REC_STATE" - > "$T/ltr" 2> "$T/ltr.err" \
    || refuse "the content-seal last-tool-row read over $REC_WRITES did not run: $(head -1 "$T/ltr.err")"
  while IFS="$_us" read -r _lf _la _laid _lt _lts; do
    [ "$_la" = session ] && collect "$_lf was last written by the top-level session (${_lt:-tool} at ${_lts:-<no ts>}), which carries no agent_id; only an adversary writes an adversary shard, so the lead's bytes would merge as the adversary's -- re-dispatch the adversary for $(basename "$_lf") and merge with --rerun $(basename "$_lf")@<the re-dispatch's ISO start>"
  done < "$T/ltr"
  phase_barrier
elif [ -f "$REC_WRITES" ] && grep -qE '"actor":[[:space:]]*"(agent|session)"' "$REC_WRITES"; then
  refuse "$REC_WRITES carries content-seal rows but $SEAL is absent, so no shard's bytes can be compared with its seal; reinstall ai-dlc"
fi
}
merge_complete_scan() {
: > "$T/sc" || refuse "cannot stage the completion check"
while IFS="$(printf '\t')" read -r sk sf_; do
  # Y carries the marker's declared count (`findings=<n>`, `-` when absent), checked per shard below.
  if ends_in_marker "$sf_"; then
    printf 'Y\t%s\t%s\n' "$sk" "$(marker_n "$sf_")" >> "$T/sc"
  else printf 'N\t%s\t%s\n' "$sk" "$sf_" >> "$T/sc"; fi
done < "$T/shards"
if grep -q '^Y' "$T/sc" && grep -q '^N' "$T/sc"; then
  sc_bad="$(awk -F'\t' '$1 == "N" { print $3; exit }' "$T/sc")"
  refuse "$sc_bad does not end in 'seat-complete: ' while another shard in $SHARD_DIR does; that shard is unfinished (its last non-blank line must be 'seat-complete: <step> <adversary> <shard>')"
fi
}
merge_admission_phase() {
if grep -q '^Y' "$T/sc"; then
  [ -f "$SEAL" ] || refuse "a shard in $SHARD_DIR ends in 'seat-complete: ' and $SEAL is absent, so its marker cannot be admitted; reinstall ai-dlc"
  # The path list is staged in files with every producer's status checked: a failed read must never hand
  # the admission an empty or partial list, which it would answer with success.
  awk -F'\t' '$1 == "Y" { print $2 }' "$T/sc" > "$T/admit-keys" || refuse "cannot list the marked shards of $SHARD_DIR for the marker admission"
  : > "$T/admit-in" || refuse "cannot stage the marker admission input"
  while IFS= read -r _sk; do
    awk -F'\t' -v k="$_sk" '$1 == k { print $2; exit }' "$T/shards" >> "$T/admit-in" || refuse "cannot resolve the path of shard $_sk for the marker admission"
  done < "$T/admit-keys"
  # The count join: one resolved path per marked shard. A lookup that printed nothing for a key is not a failed
  # command, so the producer checks above cannot see it, and the admission would judge a shorter list.
  _nk="$(grep -c . "$T/admit-keys")" || _nk=0
  _ni="$(grep -c . "$T/admit-in")" || _ni=0
  [ "$_nk" = "$_ni" ] || refuse "the marker admission input holds $_ni path(s) for $_nk marked shard(s) in $SHARD_DIR; a shard's path was not resolved, so its marker was not admitted"
  bash "$SEAL" --admit-marker - < "$T/admit-in" > "$T/admit" 2>&1; _arc=$?
  case "$_arc" in
    0) ;;
    1) while IFS= read -r _al; do [ -n "$_al" ] && collect "$_al"; done < "$T/admit"; phase_barrier ;;
    *) refuse "the marker admission over $SHARD_DIR did not run (exit $_arc): $(head -1 "$T/admit")" ;;
  esac
fi
}
# THE MAIN, asked in process (core/fixtures/adversarial-shard-merge/lib.sh mx). The lines below are the
# script's top level, moved unchanged into one function; siblings are found from MERGE_SELF, which is $0
# when the script is run and the sourced file's path when it is sourced.
MERGE_SELF="${BASH_SOURCE[0]}"
# NOADM(P), THE NO-ADMISSIBLE-START PREDICATE (BL-946; see RE-DISPATCH in the header). awk text spliced
# into the two programs that ask it, both holding the shard dir's write rows as f[] (file under the
# dir), a[] (agent_id) and t[] (ts), 1..n. WRITERS(P) are the agents with a row on exact P; a writer's
# first row is taken over P alone and its last over P and `P.draft`. NOADM(P) holds iff P has two or
# more writers and none of them, W, has first(W) > last(o) for every other writer o: no --rerun start
# S can then sit after every other writer's last row and at or before one writer's first. noadm()
# leaves each writer's first and last in nfst[]/nlst[] for dwspans(), which lists them by first row,
# then agent id. An apostrophe never appears in this text: it is a single-quoted shell literal.
NOADM_AWK='
function noadm(p,    i, w, o, nw, ok) {
  split("", nfst); split("", nlst); nw = 0
  for (i = 1; i <= n; i++) {
    if (f[i] != p) continue
    if (!(a[i] in nfst)) { nw++; nfst[a[i]] = t[i] } else if (t[i] < nfst[a[i]]) nfst[a[i]] = t[i]
  }
  for (i = 1; i <= n; i++)
    if ((f[i] == p || f[i] == p ".draft") && (a[i] in nfst) && (!(a[i] in nlst) || t[i] > nlst[a[i]])) nlst[a[i]] = t[i]
  if (nw < 2) return 0
  for (w in nfst) {
    ok = 1
    for (o in nfst) if (o != w && !(nfst[w] > nlst[o])) ok = 0
    if (ok) return 0
  }
  return 1
}
function dwspans(    w, k, j, x, m, A, s) {
  m = 0; for (w in nfst) A[++m] = w
  for (k = 2; k <= m; k++) {
    x = A[k]
    for (j = k - 1; j >= 1 && (nfst[A[j]] > nfst[x] || (nfst[A[j]] == nfst[x] && A[j] > x)); j--) A[j + 1] = A[j]
    A[j + 1] = x
  }
  s = ""; for (k = 1; k <= m; k++) s = s (k > 1 ? ", " : "") A[k] " (" nfst[A[k]] ".." nlst[A[k]] ")"
  return s
}
'
merge_main() {

USAGE="usage: merge-adversarial-shards.sh [--dry-run] [--rerun <shard>.md@<ISO> ...] [--map | --document <path> | --subject <N> [--base <sha>] [--elicitation]] <planning>/s<N>/shards/<artifact>-p<M>"
MAP_ONLY=0; DOCUMENT=""; SUBJECT=""; SUBJ_BASE=""; ELICIT=0
# --rerun is taken out of the argument list wherever it sits, so the mode parse below is unchanged
# for every call that carries none. Each value is checked once the shard set is known.
RERUN=""; _rest=(); DMAP=0
while [ $# -gt 0 ]; do
  case "$1" in
    --rerun) [ $# -ge 2 ] || refuse "--rerun needs <shard>.md@<ISO>"
             RERUN="${RERUN}${2}
"; shift 2 ;;
    --dry-run) DRY=1; shift ;;
    # --derived-map is a flag on any mode (files, --document, --subject), taken out wherever it sits.
    --derived-map) DMAP=1; shift ;;
    *) _rest[${#_rest[@]}]="$1"; shift ;;
  esac
done
set -- ${_rest[@]+"${_rest[@]}"}
# The separator a pair is EMITTED with: `@` only when every reader installed beside this script
# accepts it, else `=`. Any absent or unreadable reader answers `=`. Siblings are found from $0,
# never from $VALIDATOR, so the answer is the installed tree's own.
pair_sep() {
  local d
  d="$(cd "$(dirname "$MERGE_SELF")" && pwd)" || { printf '='; return 0; }
  [ "$(grep -cxF "PAIR_SEP='[=@]'" "$d/validate-adversarial-convergence.sh" 2>/dev/null)" = 1 ] || { printf '='; return 0; }
  [ "$(grep -cxF "PAIR_SEP='[=@]'" "$d/partition-subject.sh" 2>/dev/null)" = 1 ] || { printf '='; return 0; }
  bash "$d/validate-provenance-block.sh" --accepts-at-pair >/dev/null 2>&1 || { printf '='; return 0; }
  printf '@'
}
# The E4 era token: one definition, era-token.sh beside this script.
AI_DLC_ERA_TOKEN=""; . "$(dirname "${BASH_SOURCE[0]}")/era-token.sh" 2>/dev/null || AI_DLC_ERA_TOKEN=""   # absent copy: no token written, no era judged
case "${1:-}" in
  -h|--help) awk 'NR > 1 && /^set -u/ { exit } NR > 1' "$MERGE_SELF"; exit 0 ;;
  --pair-sep)
    [ $# -eq 1 ] && [ -z "$RERUN" ] && [ "$DRY" -eq 0 ] || { printf '%s\n' "REFUSED: --pair-sep takes no other argument; pass it alone"; exit 2; }
    pair_sep; exit 0 ;;
  --check-header)
    # One shard, one header; exits here, before any sibling, VALIDATOR, subject or base is read.
    [ $# -eq 4 ] && [ "$3" = "--axis" ] || { printf '%s\n' "usage: merge-adversarial-shards.sh --check-header <shard-file> --axis convergence|elicitation"; exit 2; }
    [ -z "$RERUN" ] && [ "$DRY" -eq 0 ] || { printf '%s\n' "REFUSED: --check-header reads one shard; --rerun and --dry-run belong to a merge; drop them"; exit 2; }
    case "$4" in convergence|elicitation) ;; *) printf 'REFUSED: --axis takes convergence or elicitation (got %s)\n' "$4"; exit 2 ;; esac
    [ -f "$2" ] && [ -r "$2" ] || { printf 'REFUSED: %s is not a readable file; pass an existing shard or pass file\n' "$2"; exit 2; }
    CITE=stories; OTHER=""; ANY_DIVERGENT=0
    CH_P="$(mktemp "${TMPDIR:-/tmp}/merge-adversarial-shards.ch.XXXXXX")" || { printf '%s\n' "REFUSED: mktemp failed; make ${TMPDIR:-/tmp} writable (or set TMPDIR) and rerun"; exit 2; }
    parse_shard "$2" > "$CH_P" || { rm -f "$CH_P"; printf 'REFUSED: parsing %s did not run\n' "$2"; exit 2; }
    if check_header "$CH_P" "$2" "$4"; then rm -f "$CH_P"; exit 0; fi
    rm -f "$CH_P"; printf 'REFUSED: %s\n' "$HDR_MSG"; exit 1 ;;
  --check-keys)
    # A hand-written UNSHARDED pass file (one adversary wrote the pass itself, so no merge ran check_keys on it):
    # the same reservation and key rules, on the convergence axis. Prints KEYS-OK on success, so a run that checked
    # nothing never reads as one that passed.
    [ $# -eq 2 ] && [ -z "$RERUN" ] && [ "$DRY" -eq 0 ] || { printf '%s\n' "usage: merge-adversarial-shards.sh --check-keys <pass-file>"; exit 2; }
    [ -f "$2" ] && [ -r "$2" ] || { printf 'REFUSED: %s is not a readable file; pass an existing shard or pass file\n' "$2"; exit 2; }
    CITE=stories; OTHER=""; ANY_DIVERGENT=0
    CK_P="$(mktemp "${TMPDIR:-/tmp}/merge-adversarial-shards.ck.XXXXXX")" || { printf '%s\n' "REFUSED: mktemp failed; make ${TMPDIR:-/tmp} writable (or set TMPDIR) and rerun"; exit 2; }
    parse_shard "$2" > "$CK_P" || { rm -f "$CK_P"; printf 'REFUSED: parsing %s did not run\n' "$2"; exit 2; }
    # A MERGED pass carries the merge-written `shard_tool_use_ids: <key>=<id> ...` provenance field (the field arm N
    # reads; a `## Shard: ` line is typed text anyone can write and keys nothing), and its ids repeat across shards by
    # design: the merge ran check_keys on each shard, so the pass is skipped here (printed, never read as a pass of this
    # check). Check 24 arms K and N re-derive that field through the merge, so a hand-typed one fails there.
    if grep -qE '^shard_tool_use_ids:[[:space:]]+.*[A-Za-z0-9-]+=[A-Za-z0-9_]+' "$2"; then rm -f "$CK_P"; printf 'KEYS-SKIP: %s is a merged pass (the merge checked each shard)\n' "$2"; exit 0; fi
    # Forward-only: a series is judged only when it opened under the new engine, by era-token.sh's ai_dlc_era_open
    # (the one era resolve: the opening pass's shards/<stem>-p<k>/.era, written by partition-document.sh --shard-dir, a SERIAL pass's included; else the token line of the pass-1 file). A file named no `<stem>-adversarial-p<M>.md`,
    # or one whose series has neither a pass-1 shard dir nor a pass-1 file, is read for the line itself. Anything else
    # reads KEYS-SKIP pre-era, never a refusal.
    ck_dir="$(dirname "$2")"; ck_b="${2##*/}"; ck_stem=""; ck_m=""
    case "$ck_b" in *-adversarial-p[0-9]*.md) ck_stem="${ck_b%-adversarial-p*}"; ck_m="${ck_b##*-adversarial-p}"; ck_m="${ck_m%.md}" ;; esac
    ck_era=""
    if [ -n "$AI_DLC_ERA_TOKEN" ]; then
      if [ -n "$ck_stem" ] && ai_dlc_era_open "$ck_dir" "$ck_stem" "$ck_m"; then ck_era=1
      elif [ -z "$ck_stem" ] || { [ ! -d "$ck_dir/shards/${ck_stem}-p1" ] && [ ! -f "$ck_dir/${ck_stem}-adversarial-p1.md" ]; }; then
        grep -qxF -- "$AI_DLC_ERA_TOKEN" "$2" && ck_era=1
      fi
    fi
    if [ -z "$ck_era" ]; then
      rm -f "$CK_P"; printf 'KEYS-SKIP: %s pre-era (its series carries no era token)\n' "$2"; exit 0
    fi
    if check_reserved "$CK_P" "$2" && check_keys "$CK_P" "$2" convergence; then
      rm -f "$CK_P"; printf 'KEYS-OK: %s\n' "$2"; exit 0
    fi
    rm -f "$CK_P"; printf 'REFUSED: %s\n' "$HDR_MSG"; exit 1 ;;
  --check-shard-dir)
    [ $# -ge 2 ] && [ -z "$RERUN" ] && [ "$DRY" -eq 0 ] && [ "$DMAP" -eq 0 ] \
      || { printf '%s\n' "usage: merge-adversarial-shards.sh --check-shard-dir <planning>/s<N>/shards/<dir>..."; exit 3; }
    shift; check_shard_dirs "$@"; exit $? ;;
  --check-shard) check_shard_main "$@" ;;
  --map) MAP_ONLY=1; shift ;;
  --derived-set)
    [ $# -eq 2 ] && [ -z "$RERUN" ] && [ "$DRY" -eq 0 ] || { printf '%s\n' "usage: merge-adversarial-shards.sh --derived-set <planning>/s<N>/<artifact>-adversarial-p<M>.md"; exit 2; }
    derived_set_main "$2"; exit $? ;;
  --body-counts)
    # One line per pass file: `<file>\t<CRITICAL>\t<MAJOR>`, the finding headings of its body as parse_shard heads
    # them (the grammar check_counts holds every shard's header to). Check 24 reads it for an unattested pass.
    [ $# -ge 2 ] && [ -z "$RERUN" ] && [ "$DRY" -eq 0 ] || { printf '%s\n' "usage: merge-adversarial-shards.sh --body-counts <pass file>..."; exit 2; }
    shift; CITE=stories; OTHER=""
    for _bf in "$@"; do
      [ -f "$_bf" ] && [ -r "$_bf" ] || { printf 'REFUSED: %s is not a readable file; pass existing pass files\n' "$_bf"; exit 2; }
      parse_shard "$_bf" | awk -v f="$_bf" '$1 == "X" && $3 == "CRITICAL" { c++ } $1 == "X" && $3 == "MAJOR" { m++ }
        END { printf "%s\t%d\t%d\n", f, c, m }' || exit 2
    done
    exit 0 ;;
  --repair-introduced)
    [ $# -eq 2 ] && [ -z "$RERUN" ] && [ "$DRY" -eq 0 ] || { printf '%s\n' "usage: merge-adversarial-shards.sh --repair-introduced <planning>/s<N>/<artifact>-adversarial-p<M>.md"; exit 2; }
    repair_introduced_main "$2"; exit $? ;;
  --batch)
    # ONE start for a series' re-derivations (arms N and R of Check 24): each argument is `derived-set:<pass file>` or
    # `repair-introduced:<pass file>`, and the answer is, per argument in order, `@@BATCH <n>`, that mode's own output
    # (derived-set: stdout and stderr, as arm N reads it; repair-introduced: stdout only, as arm R reads it), then
    # `@@BATCH-END <rc>`, the exit status the single-file mode would have had. Each runs in its own subshell, so one
    # file's refusal ends only its own row. Exit 0 once every row is written, 2 on a malformed argument.
    [ $# -ge 2 ] && [ -z "$RERUN" ] && [ "$DRY" -eq 0 ] || { printf '%s\n' "usage: merge-adversarial-shards.sh --batch (derived-set|repair-introduced):<pass file>..."; exit 2; }
    shift
    for _ba in "$@"; do
      case "$_ba" in derived-set:?*|repair-introduced:?*) ;; *) printf 'REFUSED: --batch takes derived-set:<file> or repair-introduced:<file>, not %s\n' "$_ba"; exit 2 ;; esac
    done
    _bn=0
    for _ba in "$@"; do
      _bn=$((_bn + 1)); printf '@@BATCH %d\n' "$_bn"
      case "$_ba" in
        derived-set:*) ( derived_set_main "${_ba#*:}" ) 2>&1; _brc=$? ;;
        *) ( repair_introduced_main "${_ba#*:}" ) 2>/dev/null; _brc=$? ;;
      esac
      printf '@@BATCH-END %d\n' "$_brc"
    done
    exit 0 ;;
  --subject)
    [ $# -ge 2 ] || refuse "$USAGE"
    SUBJECT="${2#s}"; shift 2
    case "$SUBJECT" in ""|*[!0-9]*) refuse "--subject takes a sprint number (got '$SUBJECT')" ;; esac
    while [ $# -gt 1 ]; do
      case "$1" in
        --base) [ -n "${2:-}" ] || refuse "--base needs a value"; SUBJ_BASE="$2"; shift 2 ;;
        --elicitation) ELICIT=1; shift ;;
        *) break ;;
      esac
    done ;;
  --document)
    [ $# -ge 2 ] || refuse "$USAGE"
    DOCUMENT="$2"; shift 2
    [ -n "$DOCUMENT" ] && [ -f "$DOCUMENT" ] && [ -r "$DOCUMENT" ] || refuse "--document ${DOCUMENT:-<empty>} is not a readable file; pass the path of the document the shards were split from"
    # A RELATIVE operand may begin with `-`: dirname/basename take `--` and the dir is entered as ./<dir>.
    DOC_DIR="$(dirname -- "$DOCUMENT")"; case "$DOC_DIR" in /*) ;; *) DOC_DIR="./$DOC_DIR" ;; esac
    DOCUMENT="$(cd "$DOC_DIR" && pwd -P)/$(basename -- "$DOCUMENT")" || refuse "--document's directory is not enterable" ;;
esac
[ $# -eq 1 ] || refuse "$USAGE"
if [ "$DMAP" -eq 1 ]; then
  [ "$MAP_ONLY" -eq 0 ] || refuse "--derived-map and --map are two answers; pass one"
  MAP_ONLY=2
fi
# Computed once per run; every emitted `<stem><sep><sha>` pair below uses it.
PAIR_OUT='='; [ "$MAP_ONLY" -ne 0 ] || [ -n "$DOCUMENT" ] || PAIR_OUT="$(pair_sep)"
# The CITATION AXIS: the one line name a finding cites its unit by. A line of the OTHER axis is
# refused explicitly (below), never merely ignored -- ignored, a `stories:` line in a document
# shard is invisible, and the finding is then judged on whatever `sections:` line sits beside it.
# Files mode keeps no second axis, so its behaviour on every input is what it was before sections.
if [ -n "$DOCUMENT" ] || [ -n "$SUBJECT" ]; then CITE=sections; OTHER=stories; NOUN=section; else CITE=stories; OTHER=""; NOUN=story; fi
if [ -n "$SUBJECT" ]; then NOUN=part; fi
# The header axis check_header reads: elicitation carries no verdict, every other merge one.
if [ "$ELICIT" -eq 1 ]; then AXIS=elicitation; else AXIS=convergence; fi

merge_locate "$1"
if [ -n "$SUBJECT" ] && [ "$ELICIT" -eq 1 ]; then
  [ "$SHARD_BASE" = "requirements-elicitation" ] \
    || refuse "an elicitation merge reads s<N>/shards/requirements-elicitation/, not $SHARD_BASE; pass that directory, or drop --elicitation"
  ARTIFACT="requirements"; PASS=""
  OUT="$SPRINT_DIR/requirements-elicitation.md"
else
merge_name_derive
merge_name
OUT="$SPRINT_DIR/$ARTIFACT-adversarial-p$PASS.md"
fi
STORIES_DIR="$SPRINT_DIR/$ARTIFACT"
# B4: the requirements series is the SUBJECT's. A whole-PRD `--document` merge (or a files merge)
# into it would write a pass K3 then has to fail; refuse it here, before anything is read.
if [ -z "$SUBJECT" ] && [ "$ARTIFACT" = "requirements" ]; then
  refuse "$SHARD_BASE is the requirements subject's series; merge it with --subject <N>, never --document or files mode"
fi
# B4, by DOCUMENT as well as by name: in a sprint with a subject manifest, a `--document` merge of
# ANY file the manifest names (brief, SPEC, prd.md, architecture-impact.md) would write a
# `<stem>-adversarial-p<M>` series over a quarter of the subject under another name. Refuse it;
# the subject is merged with --subject. The manifest is rooted as arm K3 roots it: walk up from
# the sprint dir for the first `file:` row, then compare physical paths row by row.
if [ -n "$DOCUMENT" ] && [ -f "$SPRINT_DIR/requirements-subject.md" ]; then
  B4_MF="$SPRINT_DIR/requirements-subject.md"
  B4_FIRST="$(awk '/^file: / { print $3; exit }' "$B4_MF")"; B4_ROOT=""; B4_W="$(cd "$SPRINT_DIR" && pwd -P)"
  while [ -n "$B4_W" ] && [ "$B4_W" != "/" ]; do
    if [ -n "$B4_FIRST" ] && [ -f "$B4_W/$B4_FIRST" ]; then B4_ROOT="$B4_W"; break; fi
    B4_W="${B4_W%/*}"
  done
  # A manifest whose rows resolve under no parent names no file, so it refuses nothing here; the
  # subject merge itself refuses such a manifest when it is run.
  [ -n "$B4_ROOT" ] && while read -r b4_k b4_st b4_rel; do
    [ "$b4_k" = "file:" ] && [ -n "$b4_rel" ] && [ -f "$B4_ROOT/$b4_rel" ] || continue
    [ "$(cd "$(dirname "$B4_ROOT/$b4_rel")" && pwd -P)/${b4_rel##*/}" = "$DOCUMENT" ] \
      && refuse "--document $DOCUMENT is the '$b4_st' file of the requirements subject ($B4_MF); merge the subject with --subject $(basename "$SPRINT_DIR" | sed 's/^s//'), never one of its files by --document"
  done < "$B4_MF"
fi
if [ -n "$SUBJECT" ]; then
  [ "$ARTIFACT" = "requirements" ] || refuse "--subject merges s<N>/shards/requirements-p<M>/ or requirements-elicitation/, not $SHARD_BASE"
  [ "$(basename "$SPRINT_DIR")" = "s$SUBJECT" ] || refuse "$SHARD_DIR is not under s$SUBJECT/; --subject $SUBJECT names another sprint"
fi
if [ -z "$DOCUMENT" ] && [ -z "$SUBJECT" ]; then
  [ -d "$STORIES_DIR" ] || refuse "the artifact under review $STORIES_DIR is not a directory; a single-file artifact is sharded only by section, with --document"
fi

T="$(mktemp -d "${TMPDIR:-/tmp}/merge-adversarial-shards.XXXXXX")" || refuse "mktemp failed"
trap 'rm -rf "$T"' EXIT

if [ -n "$SUBJECT" ]; then
# ---- the ordinal map, derived from the subject partition under the MANIFEST's base ----------
# The manifest is found beside the series (s<N>/requirements-subject.md); partition-subject.sh
# reads the base and the four paths from it alone (--manifest), so this merge derives no root,
# no trunk and no base, and a missing manifest refuses rather than being written here.
SUBJ_PS="$(cd "$(dirname "$MERGE_SELF")" && pwd)/partition-subject.sh"
[ -f "$SUBJ_PS" ] || refuse "cannot read the subject partition: $SUBJ_PS is absent"
SUBJ_MF="$SPRINT_DIR/requirements-subject.md"
[ -f "$SUBJ_MF" ] || refuse "no subject manifest at $SUBJ_MF; the subject's first partition-subject.sh --map writes it"
SUBJ_MF="$(cd "$(dirname "$SUBJ_MF")" && pwd -P)/$(basename "$SUBJ_MF")"
if [ -n "$SUBJ_BASE" ]; then
  bash "$SUBJ_PS" --map "$SUBJECT" --manifest "$SUBJ_MF" --base "$SUBJ_BASE" > "$T/smap" 2> "$T/map.err"; prc=$?
else
  bash "$SUBJ_PS" --map "$SUBJECT" --manifest "$SUBJ_MF" > "$T/smap" 2> "$T/map.err"; prc=$?
fi
if [ "$prc" -eq 3 ]; then
  refuse "the sprint $SUBJECT subject maps to one part ($(head -1 "$T/smap")); a one-part subject is reviewed by one adversary and never merged"
fi
[ "$prc" -eq 0 ] || refuse "partition-subject.sh --map $SUBJECT exited $prc: $(head -1 "$T/map.err")"
cp "$T/smap" "$T/map" || refuse "cannot stage the ordinal map"
K="$(grep -c . "$T/map")" || K=0
[ "$K" -ge 2 ] || refuse "partition-subject.sh --map $SUBJECT printed $K part(s); a subject merge needs two or more"
W=${#K}
i=0
while IFS="$(printf '\t')" read -r o f a z h; do
  i=$((i + 1))
  case "$o" in ""|*[!0-9]*) refuse "partition-subject.sh --map printed ordinal '$o' on row $i" ;; esac
  [ "$((10#$o))" -eq "$i" ] || refuse "partition-subject.sh --map printed ordinal $o on row $i; ordinals run 1..K in order"
done < "$T/map"
subj_stems_build
SUBJ_SHA_LIST="$(awk -F'\t' -v sep="$PAIR_OUT" '{ printf " %s%s%s", $1, sep, $2 }' "$T/stems")"
elif [ -n "$DOCUMENT" ]; then
# ---- the ordinal map, derived from the partition of the document -------------------------
# partition-document.sh is the ONLY speller of the section grammar; its --map is read here and
# never re-derived, and never replaced by a listing of the shard directory -- a listing is the
# set of shards that ARRIVED, not the set that was owed.
PARTITION="$(cd "$(dirname "$MERGE_SELF")" && pwd)/partition-document.sh"
[ -f "$PARTITION" ] || refuse "cannot read the section partition: $PARTITION is absent"
bash "$PARTITION" --map "$DOCUMENT" > "$T/map" 2> "$T/map.err"; prc=$?
if [ "$prc" -eq 3 ]; then
  refuse "$DOCUMENT does not partition ($(grep -m1 '^SERIAL:' "$T/map" "$T/map.err" 2>/dev/null | sed 's/^[^:]*:SERIAL:/SERIAL:/')); a SERIAL document is reviewed by one adversary and never merged"
fi
[ "$prc" -eq 0 ] || refuse "partition-document.sh --map $DOCUMENT exited $prc: $(head -1 "$T/map") $(head -1 "$T/map.err")"
K="$(grep -c . "$T/map")" || K=0
[ "$K" -ge 2 ] || refuse "partition-document.sh --map $DOCUMENT printed $K part(s); a section merge needs two or more"
W=${#K}
i=0
while IFS="$(printf '\t')" read -r o a z h; do
  i=$((i + 1))
  case "$o" in ""|*[!0-9]*) refuse "partition-document.sh --map printed ordinal '$o' on row $i; want <ordinal>\\t<first>\\t<last>\\t<heading>" ;; esac
  [ "$((10#$o))" -eq "$i" ] || refuse "partition-document.sh --map printed ordinal $o on row $i; ordinals run 1..K in order"
done < "$T/map"
DOC_SHA="$(sha_of "$DOCUMENT")" || refuse "cannot hash $DOCUMENT"
[[ $DOC_SHA =~ ^[a-f0-9]{64}$ ]] || refuse "cannot hash $DOCUMENT"
else
files_map_build
fi
if [ "$MAP_ONLY" -eq 1 ]; then
  [ -z "$RERUN" ] || refuse "--rerun supersedes write-ledger rows at a merge; --map reads no ledger"
  [ "$DRY" -eq 0 ] || refuse "--dry-run checks a merge; --map reads no shard and writes nothing"
  cat "$T/map"; exit 0
fi
if [ "$MAP_ONLY" -eq 2 ]; then
  [ -z "$RERUN" ] || refuse "--rerun supersedes write-ledger rows at a merge; --derived-map reads no ledger"
  [ "$DRY" -eq 0 ] || refuse "--dry-run checks a merge; --derived-map reads no shard and writes nothing"
fi
# ---- THE PART DIGESTS (BL-911; header: THE DERIVED SET) ------------------------------------------
# A document or subject convergence pass notarizes `part_sha:`, one `<ordinal>=<sha256>` per map row in
# map order, sliced by partition-document.sh --part-sha exactly as --split cuts, from the bytes DOC_SHA
# (document) or the subject shas (subject) hashed: a document that moved refuses there, and a subject
# file that moved refuses below. The next pass's derived set joins against it; elicitation writes none.
# IN PROCESS: the sibling is SOURCED inside a subshell and its own pdoc_main answers --part-sha, so the
# slicing is that one implementation and no second program is started; the subshell keeps its
# functions (refuse, sha_of, map_of) and its exit out of this shell, and its stdout, stderr and exit
# status are the standalone mode's.
PART_SHA_LIST=""; PART_RUN_LIST=""
if [ "$ELICIT" -eq 0 ] && { [ -n "$DOCUMENT" ] || [ -n "$SUBJECT" ]; }; then
  PSD="$(cd "$(dirname "$MERGE_SELF")" && pwd)/partition-document.sh"
  [ -f "$PSD" ] || refuse "cannot read the part digests: $PSD is absent"
  if [ -n "$DOCUMENT" ]; then
    ( . "$PSD" && pdoc_main --part-sha "$DOCUMENT" --expect-sha "$DOC_SHA" ) > "$T/psha" 2> "$T/psha.err" \
      || refuse "partition-document.sh --part-sha $DOCUMENT failed: $(head -1 "$T/psha.err")"
  else
    _sb="$(awk '/REQUIREMENTS_SUBJECT v1/ { i = 1; next } /REQUIREMENTS_SUBJECT_END/ { i = 0 } i && index($0, "base: ") == 1 { print substr($0, 7); exit }' "$SUBJ_MF")"
    [ -n "$_sb" ] || refuse "$SUBJ_MF records no base; the subject's cut-table runs are read from its scoped maps"
    cut -f1-4 "$T/map" | ( . "$PSD" && pdoc_main --part-sha --rows "$SUBJ_ROOT" --scope-ref "$_sb" ) > "$T/psha" 2> "$T/psha.err" \
      || refuse "partition-document.sh --part-sha --rows failed: $(head -1 "$T/psha.err")"
    # $T/mfiles holds the manifest's `file: <stem> <path>` rows, SPACE-separated (partition-subject.sh
    # writes them so): default IFS, as subj_stems_build reads the same file. $T/stems is `<stem>\t<sha>`.
    while read -r _k _st _rel; do
      [ "$_k" = "file:" ] || continue
      _want=""
      while IFS=$'\t' read -r _s _h; do [ "$_s" = "$_st" ] && _want="$_h"; done < "$T/stems"
      [ "$(sha_of "$SUBJ_ROOT/$_rel")" = "$_want" ] \
        || refuse "$_rel moved while the subject's parts were hashed"
    done < "$T/mfiles"
  fi
  PART_SHA_LIST="$(awk -F'\t' 'FILENAME == ARGV[1] { O[++m] = $1; next }
    /^run:/ { next }
    { n++; p = index($0, "="); if (p < 2 || substr($0, 1, p - 1) != O[n]) { bad = 1; exit } printf " %s", $0 }
    END { if (bad || n != m) exit 1 }' "$T/map" "$T/psha")" \
    || refuse "partition-document.sh --part-sha printed other parts than the ordinal map ($(grep -c . "$T/psha") digests, $K rows)"
  # `part_run:` -- the cut-table runs the same program printed, `;`-joined, or `-` when none spans two parts.
  PART_RUN_LIST="$(awk '/^run:/ { printf "%s%s", (n++ ? ";" : ""), substr($0, 5) } END { if (!n) printf "-" }' "$T/psha")"
fi
if [ -n "$SUBJECT" ]; then UNIT_COUNT="part count of the sprint $SUBJECT subject"
elif [ -n "$DOCUMENT" ]; then UNIT_COUNT="part count of $DOCUMENT"; else UNIT_COUNT="story count of $STORIES_DIR"; fi
ORDINALS="$(cut -f1 "$T/map" | tr '\n' ' ')"
ORDINALS="${ORDINALS% }"
norm_ord() { # "003" -> 03 at width W; empty unless digits within 1..K
  case "$1" in ""|*[!0-9]*) return 0 ;; esac
  local n=$((10#$1))
  [ "$n" -ge 1 ] && [ "$n" -le "$K" ] || return 0
  printf '%0*d' "$W" "$n"
}
# ---- THE DERIVED SET (header: THE DERIVED SET) ---------------------------------------------
# Only where the installed rulebook above the sprint carries the era token, and never for elicitation.
# A first pass (no predecessor) keeps the full map and stamps nothing. Otherwise DERIVED_FROM names the
# predecessor; in document and subject mode ORDINALS becomes the derived set, and in files mode it stays
# the full map with FILES_FULL_WHY as its `full width:` reason. The map K, the cross groups and every
# notarized sha stay those of the FULL map.
DERIVED_FROM=""; DERIVED_FULL=""
d_era_load
if [ "$ELICIT" -eq 0 ] && d_era_bound "$SPRINT_DIR" "$ARTIFACT"; then
  if [ -n "$SUBJECT" ] || [ -n "$DOCUMENT" ]; then
    printf '%s\n%s\n' "$PART_SHA_LIST" "$PART_RUN_LIST" > "$T/dpsha" || refuse "cannot stage the derived set"
    if [ -n "$SUBJECT" ]; then _dm=subject; else _dm=document; fi
    derive_set "$_dm" "$SPRINT_DIR" "$ARTIFACT" "$PASS" "$T/map" "$T/dpsha" || refuse "the derived set did not run"
  else
    # Files (stories) mode is never narrowed: a pass after the first owes the full map, said so.
    D_FULL=""; d_pred "$SPRINT_DIR" "$ARTIFACT" "$PASS"
    [ -z "$D_PRED" ] || D_FULL="$FILES_FULL_WHY"
  fi
  if [ -n "$D_PRED" ]; then
    DERIVED_FROM="$(basename "$D_PRED")"
    if [ -n "$D_FULL" ]; then DERIVED_FULL="$D_FULL"
    else ORDINALS="$(awk -v w="$W" '{ printf "%s%0*d", (NR > 1 ? " " : ""), w, $1 }' "$T/d.out")"; fi
  fi
fi
if [ "$MAP_ONLY" -eq 2 ]; then
  [ -z "$DERIVED_FROM" ] || printf '# derived from %s%s\n' "$DERIVED_FROM" "${DERIVED_FULL:+ (full width: $DERIVED_FULL)}" >&2
  for _o in $ORDINALS; do awk -F'\t' -v k="$_o" '$1 == k' "$T/map"; done
  exit 0
fi

# ---- the cross groups, read from their one speller ----------------------------------------
# In EVERY mode the cross shards are the rows of `partition-document.sh --cross-groups <K>`, the
# sibling this merge already resolves for section mode. CROSS_KEYS is `cross` when the table has
# one row (K=2) and `cross-1 .. cross-<G>` otherwise; nothing here restates the construction.
XPART="$(cd "$(dirname "$MERGE_SELF")" && pwd)/partition-document.sh"
[ -f "$XPART" ] || refuse "cannot read the cross groups: $XPART is absent"
bash "$XPART" --cross-groups "$K" > "$T/groups" 2> "$T/groups.err"; grc=$?
[ "$grc" -eq 0 ] || refuse "partition-document.sh --cross-groups $K exited $grc: $(head -1 "$T/groups.err")"
G="$(grep -c . "$T/groups")" || G=0
[ "$G" -ge 1 ] || refuse "partition-document.sh --cross-groups $K printed no group"
i=0
RE_GROUP='^[0-9]+(,[0-9]+)+$'   # held in a variable for bash 3.2, as RE_ISO and RE_CITED are
while IFS="$(printf '\t')" read -r gg gl; do
  i=$((i + 1))
  [ "$gg" = "$i" ] && [[ $gl =~ $RE_GROUP ]] \
    || refuse "partition-document.sh --cross-groups $K printed row $i as '$gg	$gl'; want <g>\\t<ordinal,ordinal,...> with g = 1..G in order"
done < "$T/groups"
if [ "$G" -eq 1 ]; then XTABLE_KEYS="cross"
else XTABLE_KEYS="$(awk '{ printf "%scross-%d", (NR > 1 ? " " : ""), NR }' "$T/groups")"; fi
# THE DELIVERED SHAPE (header: SHARD FILES). XTABLE_KEYS is the table's grouped spelling and names
# what a `cross-<g>` may be; CROSS_KEYS, CROSS_FIRST and XG are the shape the set DELIVERED -- the
# table's until the staging reads a lone `cross.md`, then `cross`, `cross` and 1. Every set-level
# reader below reads these three, never G.
cross_shape() { # <grouped|lone>
  if [ "$1" = lone ]; then CROSS_KEYS="cross"; XG=1; else CROSS_KEYS="$XTABLE_KEYS"; XG="$G"; fi
  CROSS_FIRST="${CROSS_KEYS%% *}"
}
cross_shape grouped

# ---- the exit ceilings, read from their one declaration ----------------------------------
VALIDATOR="$(cd "$(dirname "$MERGE_SELF")" && pwd)/validate-adversarial-convergence.sh"
[ -f "$VALIDATOR" ] || refuse "cannot read the exit ceilings: $VALIDATOR is absent"
read_ceiling() { # $1 name -> the value, or empty unless declared exactly once as an integer
  local hits
  hits="$(grep -E "^$1=[0-9]+\$" "$VALIDATOR")" || return 0
  [ "$(printf '%s\n' "$hits" | wc -l | tr -d ' ')" = "1" ] || return 0
  printf '%s' "${hits#*=}"
}
MAJOR_CEIL="$(read_ceiling MAJOR_EXIT_CEILING)"
CRIT_CEIL="$(read_ceiling CRITICAL_EXIT_CEILING)"
# THE DISPATCH-ID GRAMMAR, read from the same declaration file as the ceilings, so arm K and this
# merge accept one set of id shapes (BL-597). A single-quoted ERE declared exactly once, else empty.
read_grammar() { # $1 name -> the quoted value, or empty unless declared exactly once
  local hits
  hits="$(grep -E "^$1='[^']+'\$" "$VALIDATOR")" || return 0
  [ "$(printf '%s\n' "$hits" | wc -l | tr -d ' ')" = "1" ] || return 0
  # The grep above fixed the form NAME='value': drop the name and `=`, then the two quotes.
  hits="${hits#*=}"; hits="${hits#?}"; printf '%s' "${hits%?}"
}
[ -n "$MAJOR_CEIL" ] && [ -n "$CRIT_CEIL" ] \
  || refuse "MAJOR_EXIT_CEILING / CRITICAL_EXIT_CEILING are not each declared exactly once as an integer in $VALIDATOR"

# ---- the shard set ------------------------------------------------------------------------
: > "$T/shards" || refuse "cannot stage the shard set"
# Dotfiles are not walked: no shard name begins with a dot, and a Finder `.DS_Store` (one exists
# in the reference consumer's _bmad-output) would otherwise refuse a healthy shard set.
for f in "$SHARD_DIR"/*; do
  [ -e "$f" ] || continue
  b="$(basename "$f")"
  [ -f "$f" ] || { collect "$f is not a regular file; the shard directory holds only <ordinal>.md and the cross shards ($CROSS_KEYS)"; continue; }
  # `<shard name>.draft` is the adversary's unfinished copy (the write ledger accepts it beside its
  # shard): judged by the shard name it hangs off, skipped when that is valid, never merged.
  bn="$b"; is_draft=0
  case "$b" in *.md.draft) bn="${b%.draft}"; is_draft=1 ;; esac
  case "$bn" in
    cross.md) key="cross" ;;
    cross-*.md)
      gn="${bn#cross-}"; gn="${gn%.md}"
      case "$gn" in ""|*[!0-9]*) collect "$f is not a shard name (<ordinal>.md, cross.md or cross-<g>.md)"; continue ;; esac
      key="cross-$((10#$gn))" ;;
    *.md)
      case "${bn%.md}" in ""|*[!0-9]*) collect "$f is not a shard name (<ordinal>.md, cross.md or cross-<g>.md)"; continue ;; esac
      key="$(norm_ord "${bn%.md}")"
      [ -n "$key" ] || { collect "$f names ordinal ${bn%.md}, outside 1..$K (the $UNIT_COUNT)"; continue; }
      if [ -n "$DERIVED_FROM" ] && [ "$is_draft" -eq 0 ]; then
        case " $ORDINALS " in *" $key "*) ;; *) collect "$f is shard $key, outside the derived set {$ORDINALS} this pass owes after $DERIVED_FROM (THE DERIVED SET: the parts the repair changed and the parts its CRITICAL and MAJOR findings cite); a pass after the first reviews the repair, not the whole subject -- remove the shard or re-derive with --derived-map"; continue ;; esac
      fi ;;
    *) collect "$f is not a shard name (<ordinal>.md, cross.md or cross-<g>.md)"; continue ;;
  esac
  if [ "$is_draft" -eq 1 ]; then
    # Only a draft of a shard this set OWES is skipped: `cross-9.md.draft` hangs off no shard.
    case " $ORDINALS cross $XTABLE_KEYS " in
      *" $key "*) printf 'NOTE: ignored draft %s\n' "$b" >&2 ;;
      *) collect "$f is a draft of $key, which is no shard of this set (the shards are: $ORDINALS and one cross.md or $XTABLE_KEYS)" ;;
    esac
    continue
  fi
  printf '%s\t%s\n' "$key" "$f" >> "$T/shards" || refuse "cannot stage the shard set"
done
cut -f1 "$T/shards" | sort | uniq -d > "$T/dups" || refuse "cannot stage the duplicate check"
while IFS= read -r dup; do
  [ -n "$dup" ] || continue
  collect "shard $dup was delivered more than once in $SHARD_DIR"
done < "$T/dups"
# The cross shards delivered are ONE of two shapes at any K: a lone `cross.md`, or EXACTLY the
# table's `cross-1..G` (`cross.md` again when G=1). A mix of the two, a `cross-<g>` the table does
# not print, and a partial `cross-<g>` set (the missing-shard loop) are each refused by name.
x_plain=0; x_num=0
while IFS="$(printf '\t')" read -r xk xf; do
  case "$xk" in
    cross) x_plain=1 ;;
    cross-*) x_num=1
      case " $XTABLE_KEYS " in *" $xk "*) ;; *) collect "$xf is $xk, which partition-document.sh --cross-groups $K does not print (the cross shards for K=$K are: $XTABLE_KEYS, or one cross.md)" ;; esac ;;
  esac
done < "$T/shards"
[ "$x_plain" -eq 1 ] && [ "$x_num" -eq 1 ] \
  && collect "$SHARD_DIR mixes cross.md with cross-<g>.md; a shard set is one cross shape or the other (for K=$K: one cross.md, or $XTABLE_KEYS)"
if [ "$x_plain" -eq 1 ]; then cross_shape lone; fi
x_alt=""; [ "$XTABLE_KEYS" = cross ] || [ "$CROSS_KEYS" = cross ] || x_alt=", or one cross.md in place of the groups"
for idx in $ORDINALS $CROSS_KEYS; do
  [ -n "$(awk -F'\t' -v k="$idx" '$1 == k { print; exit }' "$T/shards")" ] || collect "shard $idx is missing from $SHARD_DIR (expected: $ORDINALS and $CROSS_KEYS$x_alt)"
done
phase_barrier

# ---- the dispatch ids, DERIVED from the harness records (see THE DISPATCH ID in the header) ----
# After the set-level refusals above, so a duplicate, unknown or missing shard keeps its own
# message; before any shard is parsed. Writes $T/ids: one `<key>\t<derived id>` row per shard, in
# the shard-set order, the id EMPTY for a shard with no write-ledger row (refused per shard in the
# loop below, naming the file), or a single `REFUSE\t<reason>` row.
command -v jq >/dev/null 2>&1 \
  || refuse "jq is not on PATH; each shard's dispatch id is derived from the harness's JSON records and cannot be read without it"
merge_rec_paths
# ---- THE CONTENT SEAL (BL-530): a shard amended after its last sealed write is refused ---------
# `content-seal.sh`, beside this script, owns the sealed set, the row and the comparison; this site
# only hands it the shard files. Its seal rows (`kind: "content-seal"`) are read there with no
# agent_id filter, and every write-ledger read below keys on `kind == "artifact-write"`, so neither
# sees the other's rows. A shard with no seal row is not compared, so a tree written before the
# recorder existed merges as it did. With the sibling absent the merge refuses only when the ledger
# holds a TOOL seal row (`"actor":"agent"` or `"session"`; only seal rows carry `actor`); otherwise
# there is nothing it could have compared, and a program row alone is record-only.
merge_seal_path "$MERGE_SELF"
merge_seal_phase
# One jq per record. Write rows: `<file under the shard dir>\t<agent_id>\t<meta path, empty when
# the row carries no transcript_path>`.
: > "$T/wrows" && : > "$T/spawns" && : > "$T/probes" && : > "$T/metas" || refuse "cannot stage the harness records"
# ONE TREE (BL-596). The hook records `root`, the physical directory holding the state dir the write
# landed in, because the row's `path` is normalised and reads byte-identical for a worktree's or a
# clone's shard. A row under this shard dir whose root is another tree is refused by name, never
# silently dropped. A row with no `root` predates the field and is read as this tree's.
REC_ROOT="$(cd "$REC_STATE/.." 2>/dev/null && pwd -P)" || refuse "cannot resolve the tree holding $REC_STATE"
if [ -f "$REC_WRITES" ]; then
  OT="$(jq -rn --arg p "$REC_PREFIX" --arg r "$REC_ROOT" '
      first(inputs | select(type == "object") | select(.kind == "artifact-write")
        | select((.path // "") | type == "string" and startswith($p))
        | select((.root // "") | type == "string" and . != "" and . != $r)
        | [.path, (.agent_id // ""), (.ts // "" | tostring), .root] | @tsv)' "$REC_WRITES" 2>/dev/null)" \
    || refuse "the write ledger $REC_WRITES does not parse as JSON lines"
  if [ -n "$OT" ]; then
    IFS="$(printf '\t')" read -r _op _oa _ot _or <<< "$OT"
    refuse "${_op} carries a write-ledger row by agent ${_oa} at ${_ot} written under ${_or}, not this tree (${REC_ROOT}); a worktree's or a clone's write is not this tree's shard -- write the shard in this tree"
  fi
fi
if [ -f "$REC_WRITES" ]; then
  jq -rn --arg p "$REC_PREFIX" '[inputs | select(type == "object") | select(.kind == "artifact-write")
      | select((.path // "") | type == "string" and startswith($p)) | select((.agent_id // "") != "")
      | [(.path | ltrimstr($p)), .agent_id,
         (if (.transcript_path // "") == "" then ""
          else (.transcript_path | rtrimstr(".jsonl")) + "/subagents/agent-" + .agent_id + ".meta.json" end)]]
    | unique | .[] | @tsv' "$REC_WRITES" > "$T/wrows" 2>/dev/null \
    || refuse "the write ledger $REC_WRITES does not parse as JSON lines"
fi
# Every agent with a row in this shard dir, taken BEFORE --rerun narrows the rows, so a superseded
# writer is still one of them for the cross-dir check (ONE DISPATCH, ONE SHARD DIR, below).
cut -f2 "$T/wrows" | sort -u > "$T/wagents" || refuse "cannot stage the shard dir's writers"
if [ -f "$REC_SPAWNS" ]; then
  jq -rn '[inputs | select(type == "object") | select((.tool_use_id // "") | type == "string" and . != "")
      | [.tool_use_id, (.role // "" | tostring)]] | unique | .[] | @tsv' "$REC_SPAWNS" > "$T/spawns" 2>/dev/null \
    || refuse "the spawn ledger $REC_SPAWNS does not parse as JSON lines"
fi
if [ -f "$REC_PROBES" ]; then
  jq -rn '[inputs | select(type == "object") | select((.agent_id // "") != "" and (.tool_use_id // "") != "")
      | [.agent_id, .tool_use_id]] | unique | .[] | @tsv' "$REC_PROBES" > "$T/probes" 2>/dev/null \
    || refuse "the probe ledger $REC_PROBES does not parse as JSON lines"
fi
# ---- RE-RUN OF ONE SHARD (--rerun <shard>.md@<ISO>; see RE-DISPATCH in the header) ----------
# Without --rerun nothing here runs and $T/wrows is the jq output above, unchanged. With it, the
# rows are re-read WITH their ts, the superseded rows are dropped, and $T/wrows is rebuilt from what
# remains, so every refusal of the join below runs unchanged on the narrowed rows.
RR_LINES=""; RR_SUPERSEDED=0
if [ -n "$RERUN" ]; then
  RE_RR_ISO='^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$'
  printf '%s' "$RERUN" > "$T/rerun.in" && : > "$T/rspec" || refuse "cannot stage the re-run starts"
  while IFS= read -r _r; do
    [ -n "$_r" ] || continue
    case "$_r" in *@*) ;; *) refuse "--rerun ${_r} is not <shard>.md@<ISO>" ;; esac
    _rp="${_r%@*}"; _rs="${_r##*@}"
    [[ $_rs =~ $RE_RR_ISO ]] || refuse "--rerun ${_r}: the re-run start must be YYYY-MM-DDTHH:MM:SSZ (got '${_rs}')"
    [ -n "$(awk -F'\t' -v b="$_rp" '{ n = $2; sub(/.*\//, "", n) } n == b { print; exit }' "$T/shards")" ] \
      || refuse "--rerun ${_r}: ${_rp} is not a shard under ${SHARD_DIR}"
    [ -z "$(awk -F'\t' -v b="$_rp" '$1 == b { print; exit }' "$T/rspec")" ] \
      || refuse "--rerun names ${_rp} twice; one shard has one re-run start"
    printf '%s\t%s\n' "$_rp" "$_rs" >> "$T/rspec" || refuse "cannot stage the re-run starts"
  done < "$T/rerun.in"
  : > "$T/drows" || refuse "cannot stage the write ledger rows"
  if [ -f "$REC_WRITES" ]; then
    jq -rn --arg p "$REC_PREFIX" '[inputs | select(type == "object") | select(.kind == "artifact-write")
        | select((.path // "") | type == "string" and startswith($p)) | select((.agent_id // "") != "")
        | [(.path | ltrimstr($p)), .agent_id, (.ts // "" | tostring),
           (if (.transcript_path // "") == "" then ""
            else (.transcript_path | rtrimstr(".jsonl")) + "/subagents/agent-" + .agent_id + ".meta.json" end)
          ]] | .[] | @tsv' "$REC_WRITES" > "$T/drows" 2>/dev/null \
      || refuse "the write ledger $REC_WRITES does not parse as JSON lines"
  fi
  # Pass 1: a row on a re-run shard before its start is superseded, and its writer is a superseded
  # writer of that shard. Pass 2: every row a superseded writer has in the shard dir must be on that
  # shard or its `.draft` (OUT) and before the start (SAME). The first violation is the one refusal
  # printed, except that a SAME on a shard where NO start is admissible (NOADM, above) is not: the scan
  # goes on, so an OUT anywhere after it is still printed as OUT; with none, that shard is left
  # un-narrowed (DW), its rerun: line is dropped, and the join's two-dispatch test refuses it as
  # DOUBLE-WRITE.
  awk -F'\t' -v fr="$T/rspec" "$NOADM_AWK"'
    FILENAME == fr { S[$1] = $2; RP[++np] = $1; next }
    { n++; f[n] = $1; a[n] = $2; t[n] = $3; m[n] = $4 }
    END {
      for (i = 1; i <= n; i++) {
        p = f[i]
        if (!(p in S) || !(t[i] < S[p])) continue
        drop[i] = 1; sw[p, a[i]] = 1; sn[p]++
        if (!((p, a[i]) in sid)) { sid[p, a[i]] = 1; sids[p] = (p in sids) ? sids[p] " " a[i] : a[i] }
        if (!(p in sf) || t[i] < sf[p]) sf[p] = t[i]
        if (!(p in sl) || t[i] > sl[p]) sl[p] = t[i]
      }
      for (i = 1; i <= n; i++)
        for (q = 1; q <= np; q++) {
          p = RP[q]
          if (!((p, a[i]) in sw)) continue
          if (f[i] != p && f[i] != p ".draft") { print "OUT\t" p "\t" a[i] "\t" f[i] "\t" t[i]; exit }
          if (t[i] >= S[p]) {
            if ((p in dw) || noadm(p)) { dw[p] = 1; continue }
            print "SAME\t" p "\t" a[i] "\t" f[i] "\t" t[i]; exit
          }
        }
      for (i = 1; i <= n; i++) if ((i in drop) && (f[i] in dw)) delete drop[i]
      for (q = 1; q <= np; q++) {
        p = RP[q]; if (p in dw) continue
        ln = "rerun: " p " since " S[p]
        if (p in sn) { ln = ln "; superseded: " sids[p] " (" sn[p] " rows, " sf[p] ".." sl[p] ")"; ns += sn[p] }
        else ln = ln "; superseded: none"
        print "L\t" ln
      }
      print "N\t" ns + 0
      for (i = 1; i <= n; i++) if (!(i in drop)) print "K\t" f[i] "\t" a[i] "\t" m[i]
      for (i = 1; i <= n; i++) if (i in drop) print "S\t" f[i] "\t" a[i] "\t" m[i]
    }' "$T/rspec" "$T/drows" > "$T/rres" || refuse "the re-run narrowing over $REC_WRITES did not run"
  IFS="$(printf '\t')" read -r _k _a _b _c _d < "$T/rres"
  case "$_k" in
    OUT) refuse "--rerun ${_a}: ${_b} is a superseded writer of ${_a} and also wrote ${REC_PREFIX}${_c} at ${_d}, another file in the shard dir; it was not only ${_a}'s writer, so its earlier writes cannot be set aside" ;;
    SAME) refuse "--rerun ${_a}: ${_b} wrote ${REC_PREFIX}${_c} both before the re-run start and at ${_d}, after it; the re-run is a NEW dispatch, and its writer must not be one of the writers it supersedes" ;;
  esac
  RR_LINES="$(awk -F'\t' '$1 == "L" { print $2 }' "$T/rres")"
  RR_SUPERSEDED="$(awk -F'\t' '$1 == "N" { print $2 }' "$T/rres")"
  # A superseded row stays in $T/wrows tagged `S` in a fourth column: the join resolves its writer's
  # dispatch and role like any other (a non-adversary is refused), and only then sets it aside.
  awk -F'\t' 'BEGIN { OFS = "\t" } $1 == "K" { print $2, $3, $4 } $1 == "S" { print $2, $3, $4, "S" }' "$T/rres" | sort -u > "$T/wrows" \
    || refuse "cannot stage the narrowed write rows"
fi
# The meta files the rows name, read in one jq over those that exist; one that does not is absent
# from $T/metas and refused by name in the join.
read_metas() {
  local mp
  set --
  while IFS= read -r mp; do [ -n "$mp" ] && [ -f "$mp" ] && set -- "$@" "$mp"; done < "$T/mpaths"
  [ "$#" -gt 0 ] || return 0
  jq -r '[input_filename, (if type == "object" then (.toolUseId // "" | tostring) else "" end)] | @tsv' "$@"
}
cut -f3 "$T/wrows" | sort -u > "$T/mpaths" || refuse "cannot stage the meta paths"
read_metas > "$T/metas" 2>/dev/null || refuse "a subagent meta file named by $REC_WRITES does not parse as JSON"
# THE JOIN. One awk over the four tables and the shard set; it stops at the first refusal.
awk -F'\t' -v fm="$T/metas" -v fp="$T/probes" -v fs="$T/spawns" -v fw="$T/wrows" \
    -v lw="$REC_WRITES" -v ls="$REC_SPAWNS" -v lp="$REC_PROBES" '
  function no(m) { print "REFUSE\t" m; bad = 1; exit 3 }
  FILENAME == fm { meta[$1] = $2; next }
  FILENAME == fp {
    if (!($1 in probe)) probe[$1] = $2
    if (!(($1, $2) in sp)) { sp[$1, $2] = 1; pall[$1] = pall[$1] "\t" $2 }
    next
  }
  FILENAME == fs { role[$1] = (($1 in role) ? role[$1] "\t" : "") $2; next }
  FILENAME == fw {
    # A fourth column `S` marks a row --rerun superseded: its writer is resolved below like any
    # other, and is then set aside rather than counted as the shard dispatch.
    if ($4 == "S") { if (!(($1, $2) in ss)) { ss[$1, $2] = 1; sup[$1] = sup[$1] " " $2 } }
    else if (!(($1, $2) in sw)) { sw[$1, $2] = 1; wr[$1] = wr[$1] " " $2 }
    if ($3 != "" && !(($2, $3) in sm)) { sm[$2, $3] = 1; am[$2] = am[$2] "\t" $3 }
    next
  }
  {
    key = $1; sf = $2; b = sf; sub(/.*\//, "", b)
    nsup = (b in sup) ? split(substr(sup[b], 2), SA, " ") : 0
    if (!(b in wr) && nsup == 0) { print key "\t"; next }
    n = (b in wr) ? split(substr(wr[b], 2), A, " ") : 0
    for (i = 1; i <= nsup; i++) A[n + i] = SA[i]
    did = ""; two = ""
    for (i = 1; i <= n + nsup; i++) {
      a = A[i]; id = ""
      if (a in am) {
        m = split(substr(am[a], 2), M, "\t")
        for (j = 1; j <= m; j++) {
          if (!(M[j] in meta)) no(sf " was written by agent " a ", whose meta file " M[j] " is absent; its dispatch id cannot be derived")
          if (meta[M[j]] == "") no(sf " was written by agent " a ", whose meta file " M[j] " carries no toolUseId; its dispatch id cannot be derived")
          if (id != "" && id != meta[M[j]]) no(sf " was written by agent " a ", whose meta files name two dispatch ids (" id ", " meta[M[j]] ")")
          id = meta[M[j]]
        }
        # THE META FILE IS CORROBORATED BY THE PROBE LEDGER. The lead can Write a meta file; it
        # cannot Write the probe ledger (a guarded root), which ai-dlc-subagent-probe.sh fills at
        # SubagentStop from that same meta. No row: the writer has not stopped, so it has not delivered.
        # A CREDITED writer (i <= n) needs the row AND its agreement. A SUPERSEDED writer (i > n, set
        # aside by --rerun) is most often a stalled adversary that never reached SubagentStop, so it is
        # held to agreement only: a row it has must carry the meta id, and with none the meta alone
        # resolves its role, which the role loop below still requires to be adversary.
        if (i <= n || (a in probe)) {
        if (!(a in probe)) no(sf " was written by agent " a ", whose meta file names dispatch " id " but " lp " has no row for that agent; an adversary that has not stopped has not delivered -- if it has stopped, the probe hook recorded nothing for it: re-run the merge once the SubagentStop row for that agent lands, seconds after its seal; if the row stays absent, re-dispatch the shard and merge with --rerun " b "@<the re-dispatch dispatched-at>")
        if (pall[a] != "\t" id) { pl = pall[a]; gsub(/\t/, " ", pl); no(sf " was written by agent " a ", whose meta file names dispatch " id " but " lp " records" pl " for that agent; the meta file was rewritten after the agent stopped") }
        }
      } else if (a in probe) id = probe[a]
      else no(sf " was written by agent " a " in a row that predates transcript_path, and " lp " has no tool_use_id row for that agent; its dispatch id cannot be derived")
      if (!(id in role)) no(sf " was written by agent " a ", dispatch " id ", which has no row in " ls "; a dispatch the guard never recorded is not an adversary")
      r = split(role[id], R, "\t")
      for (j = 1; j <= r; j++) {
        if (i > n && R[j] != "adversary") no(sf " carries rows --rerun would supersede from agent " a ", dispatch " id ", dispatched as role " (R[j] == "" ? "<none>" : R[j]) "; a non-adversary write on a shard is a role violation, not a stale dispatch, and --rerun never sets it aside")
        if (R[j] != "adversary") no(sf " was written by agent " a ", dispatch " id ", dispatched as role " (R[j] == "" ? "<none>" : R[j]) "; only an adversary writes an adversary shard")
      }
      if (i > n) continue
      # TWO DISPATCHES are decided after EVERY writer of the shard is resolved, so a role violation or
      # an unstopped writer refuses with its own message first. The ids named are the first two
      # credited, as when this refused at the second. The shell then asks NOADM, which needs the ts.
      if (did != "" && two == "") two = did "\t" id
      did = id
    }
    if (two != "") { print "TWO\t" sf "\t" b "\t" two; bad = 1; exit 3 }
    if (did == "") { print key "\t"; next }
    if (did in used) no(sf " derives dispatch " did ", which also wrote shard " used[did] "; one dispatch delivered two shards")
    used[did] = key; print key "\t" did
  }' "$T/metas" "$T/probes" "$T/spawns" "$T/wrows" "$T/shards" > "$T/ids"
JOIN_RC=$?
# A refusal is the LAST line written (the awk exits on it), after any rows already joined.
JOIN_LAST="$(tail -1 "$T/ids")"
case "$JOIN_LAST" in REFUSE*) refuse "${JOIN_LAST#REFUSE	}" ;; esac
# TWO ADVERSARY DISPATCHES credited on one shard (BL-946). Read the ts of that shard's rows, and only
# here, in one jq: the join's own read carries none. NOADM -> DOUBLE-WRITE, naming every writer's span,
# the writer of the shard's last agent seal row ($T/ltr, the content-seal phase's read) and the remedy;
# otherwise the two-dispatch refusal, whose --rerun remedy then has a start that can pass.
case "$JOIN_LAST" in
  TWO*)
    IFS="$(printf '\t')" read -r _ _tf _tb _td1 _td2 <<< "$JOIN_LAST"
    jq -rn --arg p "$REC_PREFIX" --arg b "$_tb" '[inputs | select(type == "object") | select(.kind == "artifact-write")
        | select((.path // "") | type == "string" and startswith($p)) | select((.agent_id // "") != "")
        | (.path | ltrimstr($p)) as $f | select($f == $b or $f == $b + ".draft")
        | [$f, .agent_id, (.ts // "" | tostring)]] | .[] | @tsv' "$REC_WRITES" > "$T/two" 2>/dev/null \
      || refuse "the write ledger $REC_WRITES does not parse as JSON lines"
    _tw="$(awk -F'\t' -v b="$_tb" "$NOADM_AWK"'{ n++; f[n] = $1; a[n] = $2; t[n] = $3 }
        END { if (noadm(b)) print "NOADM " dwspans(); else print "SOME" }' "$T/two")" \
      || refuse "the no-admissible-start test over $REC_WRITES did not run"
    if [ "${_tw%% *}" = NOADM ]; then
      if [ ! -f "$SEAL" ]; then _tsl="$SEAL is absent, so no seal row says whose bytes are on disk"
      else
        _tsl="$(awk -F"$(printf '\037')" -v f="$_tf" '$1 == f && $2 == "agent" { print $3 }' "$T/ltr" 2>/dev/null | tail -1)"
        if [ -n "$_tsl" ]; then _tsl="its bytes on disk were last sealed by agent $_tsl"
        else _tsl="no agent seal row exists for $_tb, so no seal row says whose bytes are on disk"; fi
      fi
      refuse "DOUBLE-WRITE ${_tb}: ${_tf} was written by ${_tw#NOADM }; no --rerun ${_tb}@<ISO> start can pass, because a writer kept writing after another writer's first row (a stop directive not honored); ${_tsl} -- preserve ${_tb}'s current bytes, confirm every writer of ${_tb} has stopped, re-dispatch a NEW adversary for ${_tb}, and merge with --rerun ${_tb}@<that dispatch's dispatched-at>; if the new seat read the preserved bytes, the merged shard is not independent and that must be disclosed"
    fi
    refuse "${_tf} was written by more than one adversary dispatch (${_td1}, ${_td2}); one shard is one adversary -- after a re-dispatch, merge with --rerun <shard>.md@<the re-dispatch dispatched-at>" ;;
esac
[ "$JOIN_RC" -eq 0 ] || refuse "the dispatch-id join over $REC_WRITES did not run (awk exit $JOIN_RC)"
# ONE DISPATCH, ONE SHARD DIR. Every row of every agent that wrote in this dir -- a superseded
# writer included -- must sit under this dir: a row under ANOTHER `shards/<x>-p<M>/` (another pass,
# another artifact, another sprint) means one dispatch delivered for two merges, which the per-shard
# join above cannot see because it reads this dir's prefix only. Rows outside every `-p<M>` shard
# dir are not read, a row under `<state>/planning-artifacts/s<N>/rounds/` is not read (no merge reads
# `rounds/`), a file directly under `s<N>/shards/<x>-adversarial-p<M>/` is not read (merge_name refuses
# that dir, so no merge delivers it), and a `.draft` sibling in this dir is this dir. An elicitation round
# has no pass number, so only a convergence merge names the next-pass remedy.
if [ -s "$T/wagents" ] && [ -f "$REC_WRITES" ]; then
  XD="$(jq -rn --rawfile ag "$T/wagents" --arg p "$REC_PREFIX" '
      ($ag | split("\n") | map(select(. != "")) | map({key: ., value: 1}) | from_entries) as $A
      | first(inputs | select(type == "object") | select(.kind == "artifact-write")
        | select((.agent_id // "") | type == "string" and $A[.] == 1)
        | (.path // "") as $q | select($q | type == "string")
        | select($q | test("^[^/]+/planning-artifacts/s[0-9]+/rounds/") | not)
        | select($q | test("^[^/]+/planning-artifacts/s[0-9]+/shards/[^/]+-adversarial-p[0-9]+/[^/]+$") | not)
        | ($q | capture("^(?<d>.*/shards/[^/]+-p[0-9]+/)")? | .d) as $d
        | select($d != null and $d != $p)
        | [.agent_id, $q, (.ts // "" | tostring)] | @tsv)' "$REC_WRITES" 2>/dev/null)" \
    || refuse "the write ledger $REC_WRITES does not parse as JSON lines"
  if [ -n "$XD" ]; then
    IFS="$(printf '\t')" read -r _xa _xp _xt <<< "$XD"
    _xr=""
    [ "$ELICIT" -eq 1 ] || _xr=" -- no --rerun and no file deletion clears a ledger row: re-dispatch every shard of this pass to NEW adversaries under the next unused pass number, in the dir partition-document.sh --shard-dir prints for it, and merge that dir"
    refuse "agent ${_xa} wrote in ${REC_PREFIX} and also wrote ${_xp} at ${_xt}, under another shard dir; one dispatch delivers one shard of one pass, never shards for two merges${_xr}"
  fi
fi
# ---- the tolerance, read on EVERY merge (BL-598, BL-726) -----------------------------------
# One declaration, `BACKDATE_TOL_S` in validate-artifact-budget.sh, the BACKDATED arm's own
# tolerance. It binds a --rerun start to its dispatch's recorded time (below) and bounds every
# shard's invoked_at on both sides (THE INVOKED_AT BOUND, after the per-shard loop), so the sibling
# is required on every merge, not only under --rerun. Read here, after the --map, --check-header and
# --pair-sep exits, which never reach it.
RR_TOL_FILE="$(dirname "$VALIDATOR")/validate-artifact-budget.sh"
RR_TOL="$(grep -E '^BACKDATE_TOL_S=[0-9]+$' "$RR_TOL_FILE" 2>/dev/null)"
[ "$(printf '%s\n' "$RR_TOL" | grep -c .)" = 1 ] \
  || refuse "each shard's invoked_at is bounded by its recorded dispatch time and its own last write within BACKDATE_TOL_S, which is not declared exactly once as an integer in $RR_TOL_FILE"
RR_TOL="${RR_TOL#*=}"
# ---- the re-run start binds to a recorded dispatch time (BL-598) ---------------------------
# S is the re-dispatch's dispatched-at, so it must sit within the BACKDATED tolerance of every
# spawn-ledger row of the dispatch the join credited for that shard.
# A shard with no credited dispatch is left to its own per-shard refusal below.
if [ -n "$RERUN" ]; then
  while IFS="$(printf '\t')" read -r _rp _rs; do
    [ -n "$_rp" ] || continue
    _rk="$(awk -F'\t' -v b="$_rp" '{ n = $2; sub(/.*\//, "", n) } n == b { print $1; exit }' "$T/shards")"
    _rd="$(awk -F'\t' -v k="$_rk" '$1 == k { print $2; exit }' "$T/ids")"
    [ -n "$_rd" ] || continue
    _rb="$(jq -rn --arg id "$_rd" --arg s "$_rs" --argjson tol "$RR_TOL" '
        ($s | fromdateiso8601) as $se
        | [inputs | select(type == "object") | select(.tool_use_id == $id) | (.ts // "" | tostring)] as $t
        | if ($t | length) == 0 then "NONE"
          else ([$t[] | (try fromdateiso8601 catch null)] | if any(. == null) then "UNREADABLE\t" + ($t | join(" "))
                else (map(. - $se | if . < 0 then -. else . end) | max) as $d
                     | if $d > $tol then "FAR\t" + ($d | tostring) + "\t" + ($t | join(" ")) else "OK" end end) end' \
        "$REC_SPAWNS" 2>/dev/null)" || refuse "--rerun ${_rp}@${_rs}: the spawn ledger $REC_SPAWNS could not be read for dispatch ${_rd}'s recorded time"
    case "$_rb" in
      OK) ;;
      UNREADABLE*) refuse "--rerun ${_rp}@${_rs}: dispatch ${_rd}'s spawn-ledger ts is not ISO 8601 (${_rb#UNREADABLE	}); the start cannot be bound to it" ;;
      FAR*) _rf="${_rb#FAR	}"
            refuse "--rerun ${_rp}@${_rs}: the start is ${_rf%%	*} s from dispatch ${_rd}'s recorded dispatch time (${_rf#*	}) in $REC_SPAWNS, past BACKDATE_TOL_S=${RR_TOL}; the re-run start is that dispatch's dispatched-at, never a typed time" ;;
      *) refuse "--rerun ${_rp}@${_rs}: the start binding over $REC_SPAWNS did not run" ;;
    esac
  done < "$T/rspec"
fi
# A REAL self id: one of the harness's id shapes, read from the grammar's declaration (above). Only
# such a value is compared.
RE_REAL_TUID="$(read_grammar DISPATCH_ID_ERE)"
[ -n "$RE_REAL_TUID" ] || refuse "DISPATCH_ID_ERE is not declared exactly once as a single-quoted ERE in $VALIDATOR"

# ---- seat-complete (the belt; the join beat's --complete is the braces) --------------------
# If ANY shard's last non-blank line is the marker, every shard's must be. See the header.
merge_complete_scan
# THE MARKER ADMISSION (BL-750; content-seal.sh header "THE MARKER ADMISSION" owns the rule): every
# marked shard is handed to `content-seal.sh --admit-marker`, one call. A bare marker outside the
# legacy window, or a sha= marker whose digest is not the body above it, is REFUSED with its line. The
# sibling absent, or any exit but 0 and 1, refuses: an admission that could not run never acquits.
merge_admission_phase

# ---- per-shard parse ----------------------------------------------------------------------
# parse_shard, field, digits, RE_ISO and the header checks are defined above the argument parse
# (THE HEADER CHECK), because --check-header uses them and exits before anything below runs.
# The ordering KEY for an invoked_at RE_ISO accepted (sets AT_KEY). It is OWNED by the convergence
# validator, whose arm G orders passes by the same key, and taken from it here as its one-line
# definition -- never restated, so the merge's earliest-shard pick and arm G cannot disagree.
n_fn="$(grep -c '^at_key() {' "$VALIDATOR")" || n_fn=0
[ "$n_fn" = "1" ] || refuse "found ${n_fn} 'at_key() {' definitions in $VALIDATOR (want exactly 1)"
eval "$(grep -m1 '^at_key() {' "$VALIDATOR")"
RE_CITED='^[0-9]+(,[0-9]+)*$'
# resolve_artifact, sha_of and RE_SHA are defined above the argument parse (--check-shard uses them).

# same_set <file> <label> <ordinals, blank-separated> -> 0 when a column-0 `<label>:` line outside
# a fence in <file> cites exactly that set of ordinals (order, padding and repeats free).
same_set() {
  awk -v lab="$2:" -v want="$3" '
    BEGIN { n = split(want, w, /[ \t]+/); for (i = 1; i <= n; i++) if (w[i] != "") { W[w[i] + 0] = 1; nw++ } }
    f && $0 ~ /^[ \t]*(```+|~~~+)[ \t]*$/ { frr = $0; gsub(/[ \t]/, "", frr); if (substr(frr, 1, 1) == fc && length(frr) >= fln) { f = 0; next } }
    !f && /^[ \t]*(```+[^`]*|~~~+.*)$/ { f = 1; fc = ($0 ~ /^[ \t]*~/) ? "~" : "`"; frr = $0; sub(/^[ \t]*/, "", frr); match(frr, /^(```+|~~~+)/); fln = RLENGTH; next }
    f { next }
    /^## / { inf = ($0 ~ /^## Findings[ \t]*$/); next }
    !inf || index($0, lab) != 1 { next }
    { v = substr($0, length(lab) + 1); m = split(v, a, /[ ,\t]+/); delete G; ng = 0; ok = 1
      for (i = 1; i <= m; i++) if (a[i] ~ /^[0-9]+$/ && !((a[i] + 0) in G)) { G[a[i] + 0] = 1; ng++; if (!((a[i] + 0) in W)) ok = 0 }
      if (ok && ng == nw) { hit = 1; exit } }
    END { exit !hit }' "$1"
}

S_CRIT=0; S_PRIOR=0; S_MAJOR=0; S_UNDER=0; S_MINOR=0; WALL_LIST=""
ANY_DIVERGENT=0; EARLIEST=""; EARLIEST_KEY=""; SHA_LIST=""; ID_LIST=""; ALL_IDS=""; CROSS_ID=""; CROSS_ARTIFACT=""
SKILL=""; MODE=""; LEAD_ROLE=""; RESOLVES=""; RESOLVES_SET=0
: > "$T/body" && : > "$T/bnd" || refuse "cannot stage the merged body"

for key in $ORDINALS $CROSS_KEYS; do
  case "$key" in cross|cross-*) is_x=1 ;; *) is_x=0 ;; esac
  sf="$(awk -F'\t' -v k="$key" '$1 == k { print $2; exit }' "$T/shards")"
  P="$T/parse.$key"
  parse_shard "$sf" > "$P" || refuse "parsing $sf did not run"
  # THE HEADER CHECK (defined above the argument parse; --check-header runs the same functions).
  check_header_core "$P" "$sf" "$AXIS" || { collect "$HDR_MSG"; continue; }
  at_key "$at"
  if [ -z "$EARLIEST" ] || [[ "$AT_KEY" < "$EARLIEST_KEY" ]]; then EARLIEST="$at"; EARLIEST_KEY="$AT_KEY"; fi

  # The DERIVED id (the pre-pass above). The self-report is read only to be compared: a real-shaped
  # value that differs refuses; any other value is ignored and never written.
  tid="$(awk -F'\t' -v k="$key" '$1 == k { print $2; exit }' "$T/ids")"
  [ -n "$tid" ] || { collect "$sf has no row in $REC_WRITES; a shard written with Bash (or by the lead) has no harness record of its writer, so its dispatch id cannot be derived -- the adversary writes its shard with Write or Edit"; continue; }
  self="$(field "$P" tool_use_id)"
  if [[ $self =~ $RE_REAL_TUID ]] && [ "$self" != "$tid" ]; then
    { collect "$sf self-reports tool_use_id $self, but the harness records derive $tid for the dispatch that wrote it; the shard's id was written by someone else"; continue; }
  fi
  case " $ALL_IDS " in *" $tid "*) { collect "$sf repeats tool_use_id $tid of another shard; one dispatch delivered twice"; continue; } ;; esac
  ALL_IDS="$ALL_IDS $tid"
  ID_LIST="$ID_LIST $key=$tid"
  # THE INVOKED_AT BOUND is staged here, once the dispatch is credited, and resolved after the loop.
  printf '%s\t%s\t%s\t%s\n' "$key" "$sf" "$at" "$tid" >> "$T/bnd" || refuse "cannot stage the invoked_at bounds"

  # skill / mode / lead_role are batch-invariant: every shard ran the same evaluation.
  # Presence and value per shard are the header check's (hdr_role); agreement ACROSS shards is here.
  hdr_role "$P" "$sf" skill "$AXIS" || { collect "$HDR_MSG"; continue; }; val="$HDR_VAL"
  [ -z "$SKILL" ] || [ "$SKILL" = "$val" ] || { collect "$sf declares skill '$val' where another shard declares '$SKILL'"; continue; }
  SKILL="$val"
  hdr_role "$P" "$sf" mode "$AXIS" || { collect "$HDR_MSG"; continue; }; val="$HDR_VAL"
  [ -z "$MODE" ] || [ "$MODE" = "$val" ] || { collect "$sf declares mode '$val' where another shard declares '$MODE'"; continue; }
  MODE="$val"
  hdr_role "$P" "$sf" lead_role "$AXIS" || { collect "$HDR_MSG"; continue; }; val="$HDR_VAL"
  [ -z "$LEAD_ROLE" ] || [ "$LEAD_ROLE" = "$val" ] || { collect "$sf declares lead_role '$val' where another shard declares '$LEAD_ROLE'"; continue; }
  LEAD_ROLE="$val"
  rd="$(field "$P" resolves_divergence)"
  if [ -n "$rd" ]; then
    # Agreement is on the RECORD the value names (rd_same), not its spelling; the merged pass keeps the first shard's value.
    if [ "$RESOLVES_SET" -eq 1 ] && [ "$rd" != "$RESOLVES" ] && ! rd_same "$rd" "$RESOLVES"; then { collect "$sf resolves_divergence disagrees with another shard"; continue; }; fi
    [ "$RESOLVES_SET" -eq 1 ] || RESOLVES="$rd"; RESOLVES_SET=1
  fi

  # The wrong-axis guard. It runs BEFORE the one-citation count below, and on purpose: a finding
  # carrying one `sections:` line AND a `stories:` line has exactly one line of this axis, so the
  # count passes it and only this line refuses it.
  wrong="$(awk '$1 == "Y" { print $2 }' "$P")"
  [ "${wrong:-0}" = "0" ] || { collect "$sf:$wrong carries a '$OTHER:' line; a document merge cites sections only, and a finding citing both axes is never keyed on one of them"; continue; }

  # A finding opened with `## ` (the seat-file style) ends the `## Findings` section for this parse, so
  # the shard would merge as zero findings. It is refused wherever it sits, `## Findings` or not.
  hl="$(awk '$1 == "H" { print $2 }' "$P")"
  [ "${hl:-0}" = "0" ] || { collect "$sf:$hl opens a finding with \`## \`; findings are \`### \` headings inside \`## Findings\` (FINDING GRAMMAR in merge-adversarial-shards.sh), each severity word UPPERCASE"; continue; }

  if [ -n "$SUBJECT" ]; then
    # THE ARTIFACT CHECK (check_shard_artifact, above the argument parse; --check-shard runs it too).
    check_shard_artifact "$P" "$sf" "$key" "$is_x" || { collect "$HDR_MSG"; continue; }
    if [ "$key" = "$CROSS_FIRST" ]; then CROSS_ID="$tid"; CROSS_ARTIFACT="$art"; fi
  elif [ -n "$DOCUMENT" ]; then
    # Every shard -- cross included -- reviewed the WHOLE document's bytes, so every shard
    # notarizes the one whole-document sha and names the one document.
    sha="$(field "$P" artifact_sha)"
    [ "$sha" = "$DOC_SHA" ] || { collect "$sf notarizes ${sha:-<none>} but $DOCUMENT is $DOC_SHA on disk; the shard reviewed other bytes"; continue; }
    art="$(field "$P" artifact)"
    [ -n "$art" ] || { collect "$sf declares no artifact; a section shard names the document it reviewed"; continue; }
    resolve_artifact "$art"
    [ "$ART_ABS" = "$DOCUMENT" ] \
      || { collect "$sf names artifact '$art', which resolves to ${ART_ABS:-nothing}, not --document $DOCUMENT; the shard reviewed another file"; continue; }
    if [ "$key" = "$CROSS_FIRST" ]; then CROSS_ID="$tid"; CROSS_ARTIFACT="$art"; fi
    mt="$(date -u -r "$sf" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null)"
    [[ $mt =~ $RE_ISO ]] || { collect "cannot read the modification time of $sf"; continue; }
    WALL_LIST="$WALL_LIST $key=$at/$mt"
  elif [ "$is_x" -eq 1 ]; then
    check_shard_artifact "$P" "$sf" "$key" "$is_x" || { collect "$HDR_MSG"; continue; }
    if [ "$key" = "$CROSS_FIRST" ]; then CROSS_ID="$tid"; CROSS_ARTIFACT="$xa"
    else [ "$xa" = "$CROSS_ARTIFACT" ] || { collect "$sf (cross-story) names artifact '$xa' where $CROSS_FIRST names '$CROSS_ARTIFACT'"; continue; }; fi
  else
    check_shard_artifact "$P" "$sf" "$key" "$is_x" || { collect "$HDR_MSG"; continue; }
    SHA_LIST="$SHA_LIST ${sb%.md}${PAIR_OUT}$sha"
  fi

  # --- the partition ---
  while read -r tag line s nlines cited; do
    [ "$tag" = "X" ] || continue
    # THE CITE-LINE CHECK (check_cite_lines, above the argument parse; --check-shard runs it too).
    check_cite_lines "$sf" "$line" "$nlines" || { collect "$HDR_MSG"; continue; }
    [[ $cited =~ $RE_CITED ]] || { collect "$sf:$line $CITE: '$cited' is not <ordinal>[, <ordinal>...]"; continue; }
    distinct=""
    for c in $(printf '%s' "$cited" | tr ',' ' '); do
      o="$(norm_ord "$c")"
      [ -n "$o" ] || { collect "$sf:$line cites ordinal $c, outside 1..$K"; continue 2; }
      case " $distinct " in *" $o "*) ;; *) distinct="$distinct $o" ;; esac
    done
    set -- $distinct
    if [ "$is_x" -eq 1 ]; then
      [ $# -ge 2 ] || { collect "$sf:$line (cross-$NOUN shard) cites only$distinct; a cross-$NOUN finding cites two or more ordinals, a single-$NOUN one belongs to that $NOUN shard"; continue; }
      # THE OWNER RULE: the one group --cross-owner names, never any other that also covers it.
      own="$(bash "$XPART" --cross-owner "$K" "$(printf '%s' "${distinct# }" | tr ' ' ',')" 2> "$T/own.err")" \
        || { collect "partition-document.sh --cross-owner $K on$distinct failed: $(head -1 "$T/own.err")"; continue; }
      [ "$XG" -eq 1 ] && ownk="cross" || ownk="cross-$own"
      # A cross shard reads the whole document and may cite any ordinal, so a finding outside its
      # owner's shard is accepted -- unless the owner's shard carries the IDENTICAL cited set, the
      # one case the two are the same finding and would be summed twice.
      if [ "$ownk" != "$key" ]; then
        osf="$(awk -F'\t' -v k="$ownk" '$1 == k { print $2; exit }' "$T/shards")"
        ! same_set "$osf" "$CITE" "$distinct" \
          || { collect "$sf:$line ($key) cites$distinct, a finding owned by $ownk (partition-document.sh --cross-owner), whose shard carries the identical set; one finding is reported once, or the summed counts depend on the cover"; continue; }
      fi
    else
      [ $# -eq 1 ] && [ "$1" = "$key" ] \
        || { collect "$sf:$line (shard $key) cites$distinct; a per-ordinal shard reports only findings citing its own ordinal alone"; continue; }
    fi
  done < "$P"
  check_counts "$P" "$sf" || collect "$HDR_MSG"
  # The reservation, after the count check (a severity-less heading whose counts disagree is
  # refused on the count, as before) and before the marker count.
  check_reserved "$P" "$sf" || collect "$HDR_MSG"
  check_keys "$P" "$sf" "$AXIS" || collect "$HDR_MSG"
  scn="$(awk -F'\t' -v k="$key" '$1 == "Y" && $2 == k { print $3; exit }' "$T/sc")"
  check_marker "$P" "$sf" "$scn" || collect "$HDR_MSG"

  S_CRIT=$((S_CRIT + crit)); S_PRIOR=$((S_PRIOR + prior)); S_MAJOR=$((S_MAJOR + major))
  S_UNDER=$((S_UNDER + under)); S_MINOR=$((S_MINOR + minor))

  # --- the body, provenance block stripped ---
  # One header per cross GROUP: `cross-story` for a lone `cross` (the bytes before cross groups existed),
  # `cross-story group <g> (<ordinals>)` otherwise, so a reader sees which pairs each group saw.
  xh=""
  if [ "$is_x" -eq 1 ] && [ "$key" != "cross" ]; then
    xh=" group ${key#cross-} ($(awk -F'\t' -v g="${key#cross-}" '$1 == g { print $2; exit }' "$T/groups"))"
  fi
  if [ -n "$SUBJECT" ]; then
    if [ "$is_x" -eq 1 ]; then printf '\n## Shard: cross-part%s\n\n' "$xh" >> "$T/body" || refuse "cannot stage the merged body"
    else printf '\n## Shard: part %s\n\n' "$key" >> "$T/body" || refuse "cannot stage the merged body"; fi
  elif [ -n "$DOCUMENT" ]; then
    if [ "$is_x" -eq 1 ]; then printf '\n## Shard: cross-section%s\n\n' "$xh" >> "$T/body" || refuse "cannot stage the merged body"
    else printf '\n## Shard: section %s\n\n' "$key" >> "$T/body" || refuse "cannot stage the merged body"; fi
  elif [ "$is_x" -eq 1 ]; then printf '\n## Shard: cross-story%s\n\n' "$xh" >> "$T/body" || refuse "cannot stage the merged body"
  else printf '\n## Shard: story %s\n\n' "$key" >> "$T/body" || refuse "cannot stage the merged body"; fi
  # The provenance block and the seat-complete marker are both stripped: the merged file carries
  # one block of its own, and a marker inside it would read as the merge's own completion line.
  # check_header_core already refused a shard whose opening or closing count is not 1, and this copy drops
  # every line holding either marker, so no body line can open or close a second block. The bare token in
  # prose is no marker, and is copied.
  awk '/SKILL_INVOCATION_PROVENANCE v1/ { skip = 1; next }
       /SKILL_INVOCATION_PROVENANCE_END/ { skip = 0; next }
       !skip && !/^seat-complete: /' "$sf" >> "$T/body" || refuse "cannot stage the body of $sf"
done

# ---- THE INVOKED_AT BOUND (BL-726): a shard's start sits between its dispatch and its last write ----
# Every shard the loop credited, in every mode, resolved in ONE jq pass over both ledgers. EARLY: the
# invoked_at is earlier than the credited dispatch's EARLIEST spawn-ledger ts by more than the
# tolerance. LATE: it is later than the LAST write-ledger row the credited writers have on the shard
# by more than the tolerance. Epoch seconds, a `.<fraction>` stripped first (fromdateiso8601 refuses
# one). Each verdict REFUSES only when a spawn row of that dispatch carries `invoked_bound: true`,
# which ai-dlc-dispatch-guard.sh writes at PreToolUse and a shard cannot; a dispatch recorded by an
# older guard is LEGACY, printed as a WARN naming the shard and both times, and merges.
_us_sl="$REC_SPAWNS"; [ -f "$_us_sl" ] || _us_sl=/dev/null
_us_wl="$REC_WRITES"; [ -f "$_us_wl" ] || _us_wl=/dev/null
if [ -s "$T/bnd" ]; then
  jq -rn --rawfile bnd "$T/bnd" --rawfile wr "$T/wrows" --argjson tol "$RR_TOL" --arg p "$REC_PREFIX" \
      --arg ls "$REC_SPAWNS" --arg lw "$REC_WRITES" --slurpfile sl "$_us_sl" --slurpfile wl "$_us_wl" '
    def ep: if type == "string" then (sub("\\.[0-9]+Z$"; "Z") | try fromdateiso8601 catch null) else null end;
    def verdict($bound): if $bound then "REFUSE" else "WARN" end;
    def remedy($b): " -- re-dispatch the adversary for " + $b + ", which stamps invoked_at from date -u at its own start, and merge with --rerun " + $b + "@<the re-dispatch dispatched-at>";
    def legacy($bound): if $bound then "" else "; LEGACY: dispatch recorded with no invoked_bound key, by a guard older than this bound, so it merges unrefused" end;
    ($wr | split("\n") | map(select(. != "") | split("\t"))) as $W
    | $bnd | split("\n")[] | select(. != "") | split("\t") | . as [$k, $sf, $at, $tid]
    | ($sf | sub(".*/"; "")) as $b
    | ($at | ep) as $ae
    | [ $sl[] | select(type == "object" and .tool_use_id == $tid) ] as $R
    | ([ $R[] | select(.invoked_bound == true) ] | length > 0) as $bound
    | [ $W[] | select(.[0] == $b and (.[3] // "") != "S") | .[1] ] as $CA
    | [ $wl[] | select(type == "object" and .kind == "artifact-write" and (.path // "") == ($p + $b))
        | select((.agent_id // "") as $a | any($CA[]; . == $a)) ] as $WR
    | if $ae == null then
        # A stamp RE_ISO accepts and the calendar does not (hour 24, month 13) bounds nothing.
        verdict($bound) + "\t" + $sf + " invoked_at " + $at + " is not a calendar time, so it cannot be bounded by its dispatch " + $tid + remedy($b) + legacy($bound)
      else
      ( if ($R | length) == 0 then empty
        elif any($R[]; (.ts | ep) == null) then
          (if $bound then "REFUSE\t" + $sf + ": dispatch " + $tid + " carries a spawn-ledger ts that is not ISO 8601 (" + ([$R[] | .ts // "" | tostring] | join(" ")) + ") in " + $ls + "; its invoked_at cannot be bounded" else empty end)
        else ([ $R[] | {t: .ts, e: (.ts | ep)} ] | min_by(.e)) as $s
          | ($s.e - $ae) as $d
          | if ($s.e - $ae) > $tol then
              verdict($bound) + "\t" + $sf + " claims invoked_at " + $at + ", " + ($d | tostring) + " s before its dispatch " + $tid + " was recorded at " + $s.t + " in " + $ls + " (past BACKDATE_TOL_S=" + ($tol | tostring) + "); a shard is stamped when its adversary starts, never with a typed time or an earlier dispatch stamp" + remedy($b) + legacy($bound)
            else empty end
        end ),
      ( if ($WR | length) == 0 then empty
        elif any($WR[]; (.ts | ep) == null) then
          (if $bound then "REFUSE\t" + $sf + ": a write-ledger row of dispatch " + $tid + " on it carries a ts that is not ISO 8601 in " + $lw + "; its invoked_at cannot be bounded" else empty end)
        else ([ $WR[] | {t: .ts, e: (.ts | ep)} ] | max_by(.e)) as $w
          | ($ae - $w.e) as $d
          | if ($ae - $w.e) > $tol then
              verdict($bound) + "\t" + $sf + " claims invoked_at " + $at + ", " + ($d | tostring) + " s after its dispatch " + $tid + " last wrote it at " + $w.t + " in " + $lw + " (past BACKDATE_TOL_S=" + ($tol | tostring) + "); a shard is stamped when its adversary starts, never after its own last write" + remedy($b) + legacy($bound)
            else empty end
        end )
      end' > "$T/bres" 2> "$T/bres.err" \
    || refuse "the invoked_at bound over $REC_SPAWNS and $REC_WRITES did not run: $(head -1 "$T/bres.err")"
  while IFS="$(printf '\t')" read -r _bv _bm; do
    case "$_bv" in
      REFUSE) collect "$_bm" ;;
      WARN) printf 'WARN: %s\n' "$_bm" >&2 ;;
    esac
  done < "$T/bres"
fi

phase_barrier
# A files-mode merge after the first pass notarizes the disk sha of EVERY stem in ordinal order, so F4,
# REVERT_REPAIR and every sha_key reader see the whole artifact (its set is the full map, so each stem
# is also a dispatched shard, whose claim was already checked equal to its disk sha in the loop above).
if [ -n "$DERIVED_FROM" ] && [ -z "$DOCUMENT" ] && [ -z "$SUBJECT" ]; then
  SHA_LIST=""
  while IFS="$(printf '\t')" read -r _o _b; do
    _s="$(sha_of "$STORIES_DIR/$_b")" || refuse "story file $STORIES_DIR/$_b is unreadable"
    SHA_LIST="$SHA_LIST ${_b%.md}${PAIR_OUT}$_s"
  done < "$T/map"
fi

# THE REPAIR-INTRODUCED CLASS (header above): staged from the bytes this merge notarized, joined to the
# series predecessor's snapshots, and the blocking formula loaded from the validator. Convergence axis only.
RI_R=0; RI_UNJ=0; RI_KEYS=""; RI_STATE=""; RI_SNAP_WHY=""; RI_PROV=0; PAIRED=0
# THE MEASURE is chosen here, before the join: a pass file already on disk keeps the one its header names (none:
# lines), so a stored pass re-derives as it did; a new pass is measured by words.
RI_MEASURE=words; [ ! -f "$OUT" ] || ri_measure_of "$OUT"
# THE PAIRED CRITICAL (header of pair_criticals). Convergence axis only. A pass file already on disk with no pair
# line was summed, so it is summed again and an identical re-merge answers UNCHANGED.
if [ "$ELICIT" -eq 0 ] && { [ ! -f "$OUT" ] || [ -n "$(ri_hdr_get "$OUT" findings_critical_paired)" ]; }; then
  pair_criticals || refuse "pairing the CRITICAL findings of the part and cross shards did not run"
  S_CRIT=$((S_CRIT - PAIRED)); S_PRIOR=$((S_PRIOR - PAIRED))
fi
BLOCKING=$((S_MAJOR - S_UNDER))
if [ "$ELICIT" -eq 0 ]; then
  if [ -n "$SUBJECT" ]; then ri_pairs "$SUBJ_SHA_LIST" > "$T/ri.np"
  elif [ -n "$DOCUMENT" ]; then ri_pairs "$DOC_SHA" > "$T/ri.np"
  else ri_pairs "$SHA_LIST" > "$T/ri.np"; fi
  ri_stage "$T/ri.np" "$T/ri.snap"
  ri_derive "$T/body" "$(basename "$OUT")" "$T/ri.np" "$SPRINT_DIR" "$ARTIFACT" "$PASS" "$T/ri.snap"
  # A RE-MERGE AFTER A SNAPSHOT IS GONE (untracked: a fresh clone or another checkout has none). When the
  # stored pass already carries the three lines and this derivation is PENDING only because a snapshot is
  # absent or unreadable, the stored r, unjoined and keys stand, so an identical re-merge answers UNCHANGED --
  # but only when the stored pass is ATTESTED: the newest program row this merge wrote for it, at any root,
  # records its bytes (content-seal.sh --program-row). An unattested pass takes the unjoinable path and refuses.
  RI_SNAP_WHY=""; _ri_stood=0; _ri_att=""
  if [ "$RI_STATE" = pending ]; then
    case "$RI_WHY" in *"did not parse"*|*"names no artifact_sha"*|*"the join"*) ;;
      *" snapshot "*" absent;"*|*" unreadable;"*) RI_SNAP_WHY="$RI_WHY" ;; esac
  fi
  if [ -n "$RI_SNAP_WHY" ] && [ -f "$OUT" ]; then
    _ri_att="$(bash "$SEAL" --program-row "$REC_STATE" merge-adversarial-shards "$OUT" 2>/dev/null)" || _ri_att=""
    _ri_att="${_ri_att##*$'\t'}"
    [ "$_ri_att" = attested ] \
      || printf 'NOTE: %s is not attested (its newest program:merge-adversarial-shards row in the write ledger does not record its bytes: %s), so its stored repair-introduced counts do not stand\n' "$OUT" "${_ri_att:-unreadable}" >&2
  fi
  if [ -n "$RI_SNAP_WHY" ] && [ -f "$OUT" ] && [ "$_ri_att" = attested ]; then
    read -r _sr _su _sk < <(awk '/SKILL_INVOCATION_PROVENANCE v1/ { i = 1 } /SKILL_INVOCATION_PROVENANCE_END/ { i = 0 }
      i && sub(/^findings_major_repair_introduced: /, "") { r = $0 } i && sub(/^findings_major_unjoined: /, "") { u = $0 }
      i && sub(/^repair_introduced_keys:/, "") { k = $0 } END { print r " " u " " k }' "$OUT")
    if [[ $_sr =~ ^[0-9]+$ ]] && [[ $_su =~ ^[0-9]+$ ]]; then
      RI_R="$_sr"; RI_UNJ="$_su"; RI_KEYS="${_sk:+ $_sk}"; _ri_stood=1
      printf 'NOTE: %s stands as stored (findings_major_repair_introduced: %s): %s; arm R reports PENDING\n' "$OUT" "$RI_R" "${RI_SNAP_WHY%;}" >&2
    fi
  fi
  [ "$RI_STATE" != pending ] || [ "$_ri_stood" -eq 1 ] || printf 'NOTE: every MAJOR of this pass is unjoinable: %s\n' "$RI_WHY" >&2
  [ -z "$RI_CEIL" ] || printf 'NOTE: every MAJOR of this pass counts blocking: the repair rewrote more than %s%% of %s\n' "$RI_CPCT" "$RI_CEIL" >&2
  [ "${RI_UNQ:-0}" -eq 0 ] || [ "$RI_STATE" = first ] || printf 'NOTE: %s CRITICAL/MAJOR finding(s) carry no quote: line; each is unjoinable and blocks\n' "$RI_UNQ" >&2
  ri_formula_load
  if [ "$RI_FORMULA" -eq 1 ]; then
    blocking_major "$S_MAJOR" "$S_UNDER" "$RI_R"; BLOCKING="$BLOCKING_MAJOR"
  else
    printf 'NOTE: the blocking formula did not load (%s); repair-introduced reads 0, today'"'"'s rule\n' "$RI_LOAD_WHY" >&2
    RI_R=0; RI_KEYS=""
  fi
fi
if [ "$ANY_DIVERGENT" -eq 1 ]; then VERDICT="DIVERGENT_HARD_BLOCK"
elif [ "$S_CRIT" -le "$CRIT_CEIL" ] && [ "$BLOCKING" -le "$MAJOR_CEIL" ]; then VERDICT="EXIT_CONDITION_MET"
else VERDICT="EXIT_CONDITION_NOT_MET"; fi
# THE CONFIRMING PASS: a MET that rests on the repair-introduced discount stands only after a provisional
# predecessor, attested by its own program row. Otherwise this pass is the provisional one.
if [ "$VERDICT" = EXIT_CONDITION_MET ] && [ "$RI_PROV" -eq 1 ] && [ "$RI_MEASURE" = words ] \
  && provisional_counts "$MAJOR_CEIL" "$S_CRIT" "$S_MAJOR" "$S_UNDER" "$RI_R"; then
  d_pred "$SPRINT_DIR" "$ARTIFACT" "$PASS"; _pv_att=""; _pv_why=""
  if ri_pred_prov "$D_PRED"; then
    _pv_att="$(bash "$SEAL" --program-row "$REC_STATE" merge-adversarial-shards "$D_PRED" 2>/dev/null)" || _pv_att=""
    _pv_att="${_pv_att##*$'\t'}"
    _pv_why=" ($(basename "$D_PRED") reads provisional, but its newest program:merge-adversarial-shards row in the write ledger does not record its bytes: ${_pv_att:-unreadable}; so this pass is not its confirming pass)"
  fi
  if [ "$_pv_att" != attested ]; then
    VERDICT="EXIT_CONDITION_NOT_MET"
    printf 'NOTE: %s of the %s MAJOR(s) of this pass were written by the repair before it, and without that discount it is over the ceiling of %s%s: repair these MAJORs, then dispatch one full-width pass, which decides the exit\n' "$RI_R" "$S_MAJOR" "$MAJOR_CEIL" "$_pv_why" >&2
  fi
fi
# THE SUMMED DIVERGENCE (BL-670): arm C of the convergence validator, applied by the program that owns
# the summed prior-scope count, which no shard could see. Convergence axis only. A stamp needs
# S_PRIOR > PREV_CRIT >= 0, so a merge with S_PRIOR 0 reads no earlier pass and stays byte-identical.
# The series grammar (glob, exclusions, order_key) and the count reader (severity_count over
# block_field: the FIRST block's value) are the VALIDATOR's own definitions, extracted as at_key is.
DIV_LINE=""
if [ "$ELICIT" -eq 0 ] && [ "$ANY_DIVERGENT" -eq 0 ] && [ "$S_PRIOR" -gt 0 ]; then
  for _fn in order_key block_field severity_count; do
    n_fn="$(grep -c "^$_fn() {" "$VALIDATOR")" || n_fn=0
    [ "$n_fn" = "1" ] || refuse "found ${n_fn} '$_fn() {' definitions in $VALIDATOR (want exactly 1)"
    eval "$(awk -v h="$_fn() {" 'index($0, h) == 1 { on = 1 } on { print } on && /^}/ { exit }' "$VALIDATOR")"
  done
  _EXCL='      *-resolution-p*|*-repair-p*|*-repair-*) continue ;;'
  n_ex="$(grep -cF -- "$_EXCL" "$VALIDATOR")" || n_ex=0
  [ "$n_ex" = "1" ] || refuse "found ${n_ex} copies of the series exclusion line '${_EXCL#      }' in $VALIDATOR (want exactly 1); restated below, so the validator's exclusions have drifted"
  : > "$T/prev" || refuse "cannot stage the earlier passes"
  for _pf in "$SPRINT_DIR/$ARTIFACT-adversarial-p"*; do
    [ -f "$_pf" ] || continue
    # validate-adversarial-convergence.sh's EXCLUSIONS (its `--series` loop), restated: they are a
    # `case` inside that loop, not a function this script can extract.
    case "$(basename "$_pf")" in *-resolution-p*|*-repair-p*|*-repair-*) continue ;; esac
    _k="$(order_key "$_pf")"
    [ -n "$_k" ] && [ "$((10#$_k))" -lt "$PASS" ] && printf '%s\t%s\n' "$((10#$_k))" "$_pf" >> "$T/prev"
  done
  PREV_CRIT=""; PREV_FILE=""
  while IFS="$(printf '\t')" read -r _k _pf; do
    # A pass with no readable CRITICAL count is skipped, as arm C skips it when PREV_CRIT rolls.
    # A pair that pass counted once was two shard findings, so the comparison adds its pair count back.
    _c="$(severity_count "$_pf" CRITICAL)"
    [ -n "$_c" ] || continue
    _pq=""; [ -z "$(ri_hdr_get "$_pf" shard_tool_use_ids)" ] || _pq="$(digits "$(ri_hdr_get "$_pf" findings_critical_paired)")"
    PREV_CRIT="$((10#$_c + 10#${_pq:-0}))"; PREV_FILE="$_pf"; break
  done < <(sort -t "$(printf '\t')" -k1,1nr -k2,2 "$T/prev")
  if [ -n "$PREV_CRIT" ] && [ "$S_PRIOR" -gt "$PREV_CRIT" ]; then
    VERDICT="DIVERGENT_HARD_BLOCK"
    DIV_LINE="summed findings_critical_prior_scope $S_PRIOR > $(basename "$PREV_FILE") findings_critical $PREV_CRIT"
  fi
elif [ "$ANY_DIVERGENT" -eq 1 ]; then
  DIV_LINE="shard-declared"
fi

{
  if [ "$ELICIT" -eq 1 ]; then
  printf '# %s -- advanced elicitation (merged from %s shards)\n' "$ARTIFACT" "$(wc -l < "$T/shards" | tr -d ' ')"
  printf '\nMerged by merge-adversarial-shards.sh --elicitation; elicitation is not a convergence pass and carries no verdict.\n'
  else
  printf '# %s -- adversarial pass %s (merged from %s shards)\n' "$ARTIFACT" "$PASS" "$(wc -l < "$T/shards" | tr -d ' ')"
  printf '\nVerdict RECOMPUTED by merge-adversarial-shards.sh from the summed residue; shard verdicts are advisory.\n'
  if [ "${PASS:-}" = 1 ] && [ -n "$AI_DLC_ERA_TOKEN" ] && grep -qxF -- "$AI_DLC_ERA_TOKEN" "$SHARD_DIR/.era" 2>/dev/null; then
    printf '%s\n' "$AI_DLC_ERA_TOKEN"
  fi
  [ -z "$DIV_LINE" ] || printf 'DIVERGENT_HARD_BLOCK stamped by: %s.\n' "$DIV_LINE"
  fi
  printf '\n## Shard ordinal map\n\n```text\n'
  cat "$T/map"
  printf '```\n'
  cat "$T/body"
  printf '\n<!-- SKILL_INVOCATION_PROVENANCE v1\n'
  printf 'skill: %s\n' "$SKILL"
  printf 'invoked_at: %s\n' "$EARLIEST"
  printf 'tool_use_id: %s\n' "$CROSS_ID"
  printf 'shard_tool_use_ids:%s\n' "$ID_LIST"
  [ -z "$RR_LINES" ] || printf '%s\n' "$RR_LINES"
  printf 'mode: %s\n' "$MODE"
  printf 'lead_role: %s\n' "$LEAD_ROLE"
  printf 'artifact: %s\n' "$CROSS_ARTIFACT"
  if [ -n "$SUBJECT" ]; then
    printf 'artifact_sha:%s\n' "$SUBJ_SHA_LIST"
    [ -z "$PART_SHA_LIST" ] || printf 'part_sha:%s\npart_run: %s\n' "$PART_SHA_LIST" "$PART_RUN_LIST"
  elif [ -n "$DOCUMENT" ]; then
    printf 'artifact_sha: %s\n' "$DOC_SHA"
    printf 'part_sha:%s\npart_run: %s\n' "$PART_SHA_LIST" "$PART_RUN_LIST"
    printf 'shard_wall:%s\n' "$WALL_LIST"
  else
    printf 'artifact_sha:%s\n' "$SHA_LIST"
  fi
  printf 'findings_critical: %s\n' "$S_CRIT"
  printf 'findings_critical_prior_scope: %s\n' "$S_PRIOR"
  [ "$PAIRED" -eq 0 ] || printf 'findings_critical_paired: %s\n' "$PAIRED"
  printf 'findings_major: %s\n' "$S_MAJOR"
  printf 'findings_major_underived: %s\n' "$S_UNDER"
  if [ "$ELICIT" -eq 0 ] && [ "$RI_STATE" != first ]; then
    printf 'findings_major_repair_introduced: %s\n' "$RI_R"
    printf 'findings_major_unjoined: %s\n' "$RI_UNJ"
    [ "$RI_MEASURE" != words ] || printf 'repair_share_measure: words\n'
    [ -z "$RI_KEYS" ] || printf 'repair_introduced_keys:%s\n' "$RI_KEYS"
  fi
  printf 'findings_minor: %s\n' "$S_MINOR"
  [ "$RESOLVES_SET" -eq 1 ] && printf 'resolves_divergence: %s\n' "$RESOLVES"
  [ -z "$DERIVED_FROM" ] || printf 'shard_set_derived_from: %s\n' "$DERIVED_FROM"
  [ "$ELICIT" -eq 1 ] || printf 'verdict: %s\n' "$VERDICT"
  printf 'SKILL_INVOCATION_PROVENANCE_END -->\n'
} > "$T/out" || refuse "cannot stage the merged pass file"

# THE OLDER ENGINE'S PASS (BL-911). A document or subject pass merged before `part_sha:` and `part_run:`
# were notarized carries neither line in its provenance block. It is compared with this merge's output
# minus those two lines, so an identical re-merge answers as it did under that engine (UNCHANGED), never
# "differs": a live series is not wedged by the fields this release adds. A pass carrying either line in
# its block can never equal the stripped output (the stripped block holds neither, and the body copy drops every
# line holding a block marker, so there is no second block), so it matches only byte for byte.
# The same for a pass merged before THE REPAIR-INTRODUCED CLASS: its block carries none of the three lines
# this release adds, so it is compared with this output minus them (and minus part_* where those apply).
out_matches() {
  cmp -s "$T/out" "$OUT" && return 0
  awk '/SKILL_INVOCATION_PROVENANCE v1/ { i = 1 } /SKILL_INVOCATION_PROVENANCE_END/ { i = 0 } i && /^(findings_major_repair_introduced|findings_major_unjoined|repair_introduced_keys):/ { next } { print }' "$T/out" > "$T/out.ri" || return 1
  cmp -s "$T/out.ri" "$OUT" && return 0
  [ -n "$PART_SHA_LIST" ] || return 1
  awk '/SKILL_INVOCATION_PROVENANCE v1/ { i = 1 } /SKILL_INVOCATION_PROVENANCE_END/ { i = 0 } i && /^part_(sha|run):/ { next } { print }' "$T/out" > "$T/out.old" || return 1
  cmp -s "$T/out.old" "$OUT" && return 0
  awk '/SKILL_INVOCATION_PROVENANCE v1/ { i = 1 } /SKILL_INVOCATION_PROVENANCE_END/ { i = 0 } i && /^part_(sha|run):/ { next } { print }' "$T/out.ri" > "$T/out.old" || return 1
  cmp -s "$T/out.old" "$OUT"
}
DIFFERS="$OUT already exists and differs from this merge; a pass file is never overwritten"
[ -z "$RI_SNAP_WHY" ] || DIFFERS="$DIFFERS (the repair-introduced join of this merge is PENDING: $RI_SNAP_WHY)"
# A --rerun merge of a pass first merged plainly differs only by its `rerun:` lines: name that remedy.
if [ -n "$RR_LINES" ] && [ -e "$OUT" ] \
   && awk '/SKILL_INVOCATION_PROVENANCE v1/ { i = 1 } /SKILL_INVOCATION_PROVENANCE_END/ { i = 0 } i && /^rerun: / { next } { print }' "$T/out" > "$T/out.rr" \
   && cmp -s "$T/out.rr" "$OUT"; then
  DIFFERS="$DIFFERS: $OUT was merged without --rerun; re-merge it without --rerun"
fi
if [ "$DRY" -eq 1 ]; then
  # --dry-run writes nothing: an existing output that differs still refuses at once, as below.
  if [ -e "$OUT" ] && ! out_matches; then
    refuse "$DIFFERS"
  fi
  printf 'DRY-RUN: clean\n'; exit 0
fi
if [ -e "$OUT" ]; then
  if out_matches; then
    [ "$ELICIT" -eq 1 ] || ri_publish "$T/ri.snap"
    printf 'UNCHANGED: %s verdict=%s\n' "$OUT" "$VERDICT"; exit 0
  fi
  refuse "$DIFFERS"
fi
cp "$T/out" "$OUT.merge-tmp.$$" && mv "$OUT.merge-tmp.$$" "$OUT" || refuse "writing $OUT failed"
[ "$ELICIT" -eq 1 ] || ri_publish "$T/ri.snap"
# The program's own seal row: the pass file is outside the sealed set, and this row is its ATTESTATION
# (content-seal.sh, PROGRAM ROWS): Check 24 stops believing the pass's underived and repair-introduced counts
# once the newest such row records other bytes, and a later re-merge lets its stored counts stand only while
# that row records its bytes. LIMIT:
# the summed-divergence stamp reads an EARLIER pass's findings_critical with no attestation, so a Bash
# edit of that count can move the stamp. A failed append leaves the pass unattested.
[ -f "$SEAL" ] && { bash "$SEAL" --record "$REC_STATE" program:merge-adversarial-shards "$OUT" \
  || printf 'NOTE: the program seal row for %s was not appended\n' "$OUT" >&2; }
if [ "$ELICIT" -eq 1 ]; then
  printf 'MERGED: %s elicitation shards=%s critical=%s major=%s minor=%s (no verdict)%s\n' \
    "$OUT" "$(wc -l < "$T/shards" | tr -d ' ')" "$S_CRIT" "$S_MAJOR" "$S_MINOR" \
    "$([ -z "$RERUN" ] || printf ' superseded=%s' "$RR_SUPERSEDED")"
  exit 0
fi
printf 'MERGED: %s verdict=%s shards=%s critical=%s major=%s underived=%s blocking=%s ceiling=%s%s\n' \
  "$OUT" "$VERDICT" "$(wc -l < "$T/shards" | tr -d ' ')" "$S_CRIT" "$S_MAJOR" "$S_UNDER" "$BLOCKING" "$MAJOR_CEIL" \
  "$([ -z "$RERUN" ] || printf ' superseded=%s' "$RR_SUPERSEDED")"
exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
merge_main "$@"
