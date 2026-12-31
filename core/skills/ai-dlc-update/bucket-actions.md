# Per-bucket apply actions (step 7)

Read on demand from `SKILL.md` step 7, for the rows the apply hands back: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction. "Step N" means SKILL.md step N; the files named here without a path are beside SKILL.md.

   **Flagged-block checkpoint (mid-apply, every block, not just conflicts).**
   Before executing a block's mechanical bucket action, check whether it (or
   its file, if flagged at file grain) carries `needs_operator_confirmation:
   true` from `classify-block.md` — this is orthogonal to bucket; a
   `domain-local` or `innovation` block can still need one. Being inside an
   authorized `apply` run on the step-6 branch does NOT waive this. When you reach
   such a block, answer its specific question yourself, by what you recommend, before you act on it: a `blend`
   is written as its `note:` says, and a `judgment` is decided. The block carries the decision in its `action:` and `note:`, and the driver
   records it. Never silently fall through to the
   bucket's default action. Applies identically in untangle's 7u (`untangle.md`).
   - apply-bucket blocks → write theirs into ours (path-mapped). If the file
     declares a setup site (`setup-sites.md`), run the **mask/reinject
     transform** (`mask-reinject.md`) instead of a blind overwrite: extract the
     consumer's live values at each declared site before writing theirs, then
     reinject them at the same sites afterward. A blind overwrite blanks the
     consumer's real ownership paths and deploy commands back to `{placeholder}` tokens.
   - `UPSTREAM-ONLY-ADD+SETUP-TOKENS->SUBSTITUTE` → **a NEW core file carrying
     setup-substitution sites. mask/reinject CANNOT do this one**: a file the
     consumer does not have yet has no live values to extract. A blind copy leaves
     `{token}` on a live line, and the leftover-token gate then blocks delivery.
     Substitute BEFORE the write: for each site declared on
     that path, **decide it yourself**: take the value the
     consumer already uses for its nearest-equivalent role and record it as a decisions row (a new
     team-role's model and effort are not such a site: they come from its
     `aiDlcRoles` entry, never from the role file). Then write theirs with those values substituted in.
   - keep/domain-local/innovation blocks → leave ours; for domain-local, layer
     theirs' non-conflicting additions; for innovation, append to the
     push-candidate ledger. **The push asymmetry between those two is a
     decision, not a default, and it is the same one the untangle bucket list
     makes in `untangle.md`.** Before leaving a block as domain-local, answer the
     dependency question against `theirs`: does any core text at the block's
     hook target — a gate, a breach message, a budget row, a cross-reference —
     presuppose the machinery being kept local? If it does, core is incomplete
     without the block; treat it as innovation and append it to the ledger.
     A block left domain-local is the positive claim that nothing core does.
   - conflicts → apply the side, or the blend, that the block's `action:` names.
   - `UPSTREAM-DELETED` files (upstream removed the file, consumer untouched vs base) →
     `scripts/ai-dlc/go/ai-dlc-update pull apply` removes the path itself, only when the working-tree file
     still equals the base blob, and records a decisions
     row. In any other state the file stays, and the driver records `kept`. A `UPSTREAM-DELETED-NOOP` path (consumer already lacks it) is a
     silent noop. A `UPSTREAM-DELETED+consumer-modified` path stays: the consumer's
     modifications may be an un-pushed innovation worth preserving as an extension. Its row says that the release does not use it
     and how to give it up; the operator does that, or tells you to.
   - `ORPHANED-RELOCATED` files (this distribution moved where it ships a subtree; the copy left
     at the old consumer path still matches what was written there) → the apply removes
     the stale copy only when the working-tree file equals that blob, and records it; any other
     state leaves it, recorded as `kept`. `ORPHANED-UNKNOWN` and `ORPHANED-RELOCATED+consumer-modified` are **never deleted** by
     the pull: both stay, recorded as `kept`. An `ORPHANED-RELOCATED+consumer-modified` copy whose core file the release
     still ships is held by `pull finish` until the release's change is merged into it or its `classify:`
     line is taken out of `.claude/.ai-dlc-applying`, with the `classify-hashes:` number lowered.
   - `NOT-PLACED->CLASSIFY` files → the update program that ran knows no place for that file in a project, and the
     row's project path is empty: write nothing, remove nothing, dispatch no classify agent for it, and report it by
     name. The same holds when the release deleted the file.
   - `TEMPLATE-PROSE-MERGE` files (from step 3, listed by name in the report
     region's "Template pre-classification" section) → run the template transform of
     `mask-reinject.md`. On anchor-drift, STOP and ask the operator where the
     value goes; never best-effort-place a preserved value.
     The apply hands each such file back as a `WORKLIST template-prose-merge` row, which
     withholds the re-stamp, and records the file as the pull found it on a `template:` line
     (under a `template-hashes:` line) in `.claude/.ai-dlc-applying`.
     `scripts/ai-dlc/go/ai-dlc-update pull finish` re-checks the
     record: the file's bytes or its mode must have moved, or it prints
     `WORKLIST finish-template-unmerged` and withholds. A file deleted since the record clears
     it, because a deletion is a disposition. To keep the file as it is, delete that file's
     own `template:` line AND lower the number on the `template-hashes:` line by one; a marker
     whose number and lines differ is refused (exit 2).
   - A `semantic-merge` file you decide to keep as it is (common for `BOTH-ADDED`) → delete that file's own `classify:`
     line in `.claude/.ai-dlc-applying` AND lower the number on the `classify-hashes:` line by one, then run the finish
     again. Never remove the marker itself.
     A file with values filled in at setup has a `filled:` line under `filled-hashes:` in place of that one.
     Where the finish says `finish-filled-unrecorded`, the marker has neither line: do what its row says, and do not run the apply again for that row.
