# Apply rows: the rarer classes

Read on demand from `SKILL.md` step 7, when `apply` or `finish` prints a row a bullet below covers: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction. "Step N" means SKILL.md step N.

   - **A row whose detail begins `<i>/<n> ATOMIC` is one step of an ORDERED SEQUENCE.** Do every
     step of that subject in the printed order and commit them together. Do not reorder them, do
     not land one without the others, and do not treat the last step as the whole item. The order
     is a safety property, not a preference: an `override-retire` sequence writes the replacement
     configuration BEFORE deleting the entry, because deleting first re-imposes the core
     constraint the entry was widening onto a consumer whose artifacts already violate it, and
     the next gate then fails on a tree you just repaired. Each step states its own consequence.
   - `DECISION <detector>-refused` (`unregistered-drift`, `retired-tokens`,
     `retired-layer-passage`, `layer-drift`) — that detector refused, or could not write all of
     its rows, so its section is **NOT a finding of "none"**. The detail carries its exit and its
     own `REFUSED` line. Run the named script directly against this consumer, clear the cause
     that line names, and re-run the apply. Never dispose of it as "no drift".
   - `DECISION staging-refused` — the apply could not write one of its own staging files (a full
     or read-only `TMPDIR`, or a file-size limit), so the section that file feeds is **UNKNOWN,
     not clean**, and no row it would have produced was emitted. The detail names the section and
     the remedy that clears it. Under `--finish` the same row is a `WORKLIST` and withholds.

   - `TEMPLATE-JSON-MERGE` (from the template pre-classification) → run
     `t=$(mktemp); p=$(mktemp); git -C <dist> show "${theirs}:templates/settings.json.template" > "$t"; git -C <dist> show "${base}:templates/settings.json.template" > "$p"`
     then `reconcile/settings-merge.sh --consumer .claude/settings.json --template
     "$t" --prior-template "$p"`. `--template` is read with `-r` and
     `theirs` is a git ref, so a ref-qualified template path fails the read guard.
     **Do not hand-write the jq** — the script is the contract. It strips stale
     `ai-dlc-*.sh` hook blocks + appends the template's, and preserves user
     permissions/env/mcpServers/statusLine. It writes nothing into `env`: the
     `AI_DLC_MODEL_<FAMILY>_WINDOW` declarations the `model_window_needed` decisions row names
     are the operator's to add, and an existing value is never touched.
     `enabledPlugins` is additive-only with one retirement: the script removes the
     project's `context-mode@context-mode` entry when its value is exactly `true`
     (context-mode is a user-level install, so every user of the project needs
     `claude plugin install context-mode@context-mode --scope user`), never a
     `false` and never any other plugin; the rest of the consumer's
     `enabledPlugins` is preserved in full. `--check` prints one `enabledPlugins:`
     line when the retirement will fire; it runs only when the template wires
     hooks, so uninstall never retires.
     `apply.sh` hands this back too, as a `WORKLIST template-json-merge` row that withholds
     the re-stamp, after running `settings-merge.sh` on a copy of the file: a copy that
     changes means the merge is owed, a copy that does not means it is done and no row is
     printed. The same test runs on every pull, whether or not the range changed the
     template, so any fill the merge owes reaches the file; the row then quotes the
     `enabledPlugins:`, `settings-merge: filled` and `settings-merge: replaced` lines the merge prints, and
     each `enabledPlugins:` and `settings-merge: replaced` line is recorded as a decisions row (kind
     `settings-relay`, evidence the line). A file that is
     owed is recorded on a `template:` line, and `--finish` re-checks it by running
     `settings-merge.sh` on a copy again, which must change nothing, or it prints
     `WORKLIST finish-template-json-unmerged` and withholds. The deliberate-no-op exit is
     deleting that file's own `template:` line; while the copy still changes, the next
     pull asks again. A fill is declined for good in the file itself: a role key by
     declaring it in the consumer's role (a key held at the prior template's value is
     replaced by the new template's, so decline that by giving it any other value, or
     by deleting the file's `template:` line, which clears it for good because the next
     pull's prior is the new value), a plugin by setting it `false`,
     `bashOutputMaxChars` by declaring a number. These have no such opt-out, because
     the merge always restores them: an edited or reordered ai-dlc hook block, a
     template role or `aiDlcModels` key the consumer deleted, and the file's event-key
     order and formatting. A file `settings-merge.sh` refuses (not a JSON object, a key
     of the wrong type) raises no row, and no fill reaches it until it is fixed; a
     refusal the engine causes still prints `DECISION template-json-refused`.
