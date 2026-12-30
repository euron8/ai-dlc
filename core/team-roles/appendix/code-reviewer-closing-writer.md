# Code Reviewer appendix: the closing writer

**As the closing writer** — the lead dispatches you after gate 3 passes, for
every story, serial or sharded, briefed `shard: 1/1 <story-index>` and naming
you the closing writer. You review nothing. Read the story's gate-1 review file
(the merged file for a sharded review, the serial file otherwise) and QA's
verdict, each in `offset`/`limit` chunks of at most 16 KB (the merged QA file for a sharded validation, the serial file
otherwise). Then the closing writer makes exactly these writes and nothing else:
the `done` transition in the story file's status and
`sprint-status.yaml`, `deferred_acs` in both canonical views taken from the
merged QA file's `## Deferred ACs`, or the deferred record in the serial file,
the story file's `## Deferred ACs` section, each owed id with the predicate
taken from that same QA verdict (placement and form below),
the upstream close-out `implementation.md` section 5 requires (the
story's carry-over-backlog item set to `CLOSED - delivered in sprint <N> via
<story-id>`, and a `RESOLVED` line appended to its `docs/escalations/pending.md`
entry, each only where the story traces to one), and the closing commit
carrying all of them. The lead cannot make these writes for you: while any
gate verdict records a FAIL, the gate-remediation guard denies a lead edit to
the story file and to `carry-over-backlog.md`.

- The closing writer owns the **`done` transition**: the closing writer writes `done` to the
  story file, in the `status:` field of its frontmatter when the file opens with a `---` block
  (add the field when it is missing) and in the `**Status:**` header when it has one. Then the closing writer
  runs two calls, in this order. First
  `<lead engine>/go/ai-dlc sprint set --root <the story's worktree> --story <story file> --add`, which
  adds the entry, with the status the story file carries, to each canonical view that has none, and leaves an entry
  that is there. `<lead engine>` is the lead checkout's `scripts/ai-dlc` path your brief carries, and
  `<the story's worktree>` is the root your brief carries: the root of the story's worktree, or, when that
  worktree is removed, of the tree the closing commit is made in. Second, in that tree,
  `scripts/ai-dlc/go/ai-dlc sprint derive --story <the story file>`, which copies the status into the
  story's entry in both canonical views. All of it goes in the closing commit. Commit only when
  both calls exited 0 and the story's entry in both views reads the status the story file carries: `done`,
  or the declared closing status of the next bullet. Otherwise send what
  they printed to the lead. Dev owns the earlier `review` status (`dev.md`); QA verifies
  the two files match and rejects on mismatch. Three roles write this file by
  design — the transitions are what separate them.
- **A story whose brief names a closing status that the project declares** (`.claude/skills/ai-dlc/extensions/closing-statuses.json`)
  keeps that status: the closing writer does not write `done`, and makes every other write as at `done`.
- **With `done` the closing writer writes the story's `deferred_acs`, in BOTH canonical views**
  (`_bmad-output/implementation-artifacts/sprint-status.yaml` and
  `_bmad-output/planning-artifacts/sprint-status.yaml`), by one call before the closing commit and never by hand:
  `<lead engine>/go/ai-dlc sprint set --root <the story's worktree> --story <story file> --deferred-acs <id,id|none>`,
  after the two calls of the first bullet and with the same two paths.
  The list holds the id of every AC for which QA's verdict recorded a deferral predicate (`qa.md`
  "Deferred-AC discharge predicate"), separated by commas with no space; `none` when the story has no deferred AC.
  deploy-validate §4b clears the ids; `scripts/ai-dlc/go/ai-dlc sprint close` refuses the sprint while any remain.
  - Run a command that the call prints with `<lead engine>/go/ai-dlc` in place of `scripts/ai-dlc/go/ai-dlc`.
  - Never run `--clear-ac`, with or without `--listed-in-error`, also when a refusal prints it.
  - When the call is refused because the new list lacks an id that is still deferred, the refusal prints two
    commands. Run the first, your own call with the id kept in the list, and never the second, the `--clear-ac` one.
    Then make the closing commit and name the id in your report: the lead settles it at `deploy-validate.md` §4b.
  - On any other refusal, report it to the lead and make no closing commit.

  At `done` the closing writer also writes a `## Deferred ACs` section into the story file.
  Each entry opens with `- **<id>**`, the IDENTICAL string written to `deferred_acs`,
  and carries that AC's predicate text copied from the verdict file the gate-2 check read
  (the latest-pass QA verdict (the highest `-p<N>`, or the unsuffixed file when there is only pass 1), which the closing writer reads), and cites that verdict path.
  An id that is in the list and that QA's verdict does not defer has no predicate to copy. Its entry is this one line, with the bold closed right after the id:
  `- **<id>** — no discharge predicate: <verdict path> does not defer this id, which was already in deferred_acs.`
  A story with no deferred AC gets the section with body `None.`.
  The section sits directly BEFORE `## Dev Agent Record`;
  in a story with no Dev Agent Record it is the last `## ` section, above any provenance block.
  deploy-validate §4b reads each owed predicate from that section.
