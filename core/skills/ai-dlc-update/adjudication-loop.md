# The adjudication loop (step 7: `HARD-*`, `override-readopt` and layer rows)

Read on demand from `SKILL.md` steps 3 and 7, when the driver hands you one of these rows: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction. "Step N" means SKILL.md step N. Every command runs from the project's root.

## The `HARD-*` and `override-readopt` rows

   Work the rows **one at a time**. For each:

   **(1) Build the evidence.** For an override, run
   `scripts/ai-dlc/go/ai-dlc-update apply readopt --theirs <theirs> <override>`. It prints the core section's
   `base_sha..theirs` diff, the override's stated `reason:`, the superseded
   core lines still sitting in the body, and the lines core ADDED to the shadowed
   section that the body does not carry. It does not print the body: open the override file and read it. Read both
   line lists: a purely additive upstream
   change leaves the first empty and the second full. `NOT COMPARED` means that section could not be compared and
   prints no lists, so an absent list there is not an empty one. Exit 0 means it printed, whatever it found; exit 2 means it
   could not.

   **(2) Decide, against that evidence, and say which and why in ONE sentence:**
   - upstream's change makes the override redundant → **retire**
   - the override's `reason:` still holds AND upstream changed the shadowed text →
     **readopt**
   - the override's `reason:` still holds AND upstream changed only text this override
     does not depend on (e.g. a prose edit elsewhere in the section) →
     **reaffirm**

   **(3) DO IT.**
   - **readopt** → `scripts/ai-dlc/go/ai-dlc-update pull merge <base> <theirs> <override>`.
     This is a three-way merge (base =
     core@`base_sha`, ours = the override body, theirs = core@`theirs`): it applies
     upstream's change and keeps the consumer's delta. **Never hand-edit the body when
     the merge can do it.** On CONFLICT, markers are left in the body and that is the one
     place a human is required; present the conflict hunk, nothing else.
     On `PENDING merge pointer-stub` nothing was written and
     no readopt is available: **retire**, and file the rows upstream as the refusal row says.
   - **`HARD-UNREGISTERED-CORE-DRIFT`** → `scripts/ai-dlc/go/ai-dlc-update pull register-drift <base> <theirs> <core-rel-path>`.
     It authors the `overrides/` entry from the
     consumer's own sections, anchors it to real headings, stamps `base_sha` at **base**
     (where the delta forked from, NOT the sha being pulled), and reverts core.
     **Then write the `reason:` line, which it leaves as `TODO`** — write one from the
     diff and record it as a decisions row.
     **Of a file with values filled in at setup, the revert takes the values too** (see below): note each value before
     the command, and put each back in its place right after it.
     If the delta merely **duplicates an existing override**, do not register a second
     one: revert core and say which override already carries it.
     - **It refuses a file the layer system has no grain for**: a **hook**, and
       **`skills/ai-dlc-setup/*` or `schemas/*`**, which have no heading an override could shadow. The pull still
       reports them. The dispositions are: keep the
       consumer's version (accept per-entry, and it re-reports every pull), or upstream it.
       Reverting destroys the divergence; say so before anyone chooses it.
     - **On every other refusal core was NOT reverted and the
       edit is still in place.** Never revert core to get
       past one; that deletes the edit the refusal kept. Exit 2 means a step could not run: clear what
       its message names and run the same command again; if it repeats, register by hand. When it says the override
       was written and core was not reverted, remove nothing and run it again to finish.
     - **A refusal that is a verdict on the file (exit 1) refuses again until the file changes.** Do what the
       message says: for a DELETED core heading, put the heading back with a body stating the retirement, then run it
       again; for an edit outside any uniquely named section, move the edit into a
       uniquely named `##` / `###` section, or upstream it; for an existing override or a path in the way,
       clear the path or fix the heading first.
     - **When no section differs**, nothing is written: the delta is outside every heading.
       Check the row's status before you conclude anything:
       if it is `HARD-CORE-DRIFT-ABSORBED`, the disposition below applies. Otherwise say
       so, and let the operator keep it (it will report every pull) or upstream it.
   - **`HARD-CORE-BEHIND`** → **the copy is stale; the remedy is TAKE THEIRS.** Do not
     register it as drift. Read the residual
     the detail names —
     `git --git-dir="$(git rev-parse --git-common-dir)/ai-dlc-dist" show "${ancestor}:<core-path>" | diff - <consumer-path>` —
     and dispose of THAT, not of the base-relative diff. When the residual is
     already absorbed upstream by another route, take theirs and say which
     upstream mechanism now carries each piece. If part of it is genuinely still consumer-only,
     that part — not the whole file — is the override candidate.
     **Of a file with values filled in at setup, taking theirs deletes the values too** (see below).
     **A recurring per-entry acceptance on a `HARD-` row is the signal to check for this**: an
     acceptance excludes the file from the apply, which freezes it and makes the next pull's diff larger.
   - **`HARD-CORE-DRIFT-ABSORBED`** → **upstream took this change; the remedy is a REVERT,
     not an override.** The consumer's added lines are
     already present in core at `theirs`. Revert with the
     command the row hands you.
     **Before you propose it, prove nothing is destroyed**: diff ours against theirs and
     confirm no consumer-only guard, path, flag, or exit code exists in ours that theirs
     lacks. If something does, it is a genuine consumer delta: escalate it as such and do not revert. This is the
     one `HARD-*` row whose
     resolution DELETES consumer text, so its decisions row carries the diff as its evidence.
   - **A file with values filled in at setup** (`setup-sites.md`: `dev.md`, `qa.md`, `deploy-validate.md`,
     `implementation.md`), whichever `HARD-*` row it has → **a revert deletes the ownership paths and the deploy and
     smoke commands with the rest**: a release's copy has a `{token}` in each place. When its text is the release's at
     `theirs` but for the values, it has no `HARD-*` row. When it has one, first compare it with `theirs` and look for the lines
     that are neither the release's nor a value. When they are few, move or remove those lines by hand and
     write no copy over the file. When you do write a release's copy, do it as `mask-reinject.md` says: note each value before,
     put each back in its place right after, and never commit the file between the two. Say in the decisions row which
     values the file holds afterwards.

   **(4) Record THAT ONE disposition** as a decisions row: the verdict, its one-line reason,
   and the evidence you used, `decider` = `model`. It is not asked: the operator's merge of
   the update PR approves it.
   The merge of a pull the operator pre-approved (step 8) approves it too.

   **(5) Stamp**, the outcome after the override:
   - `scripts/ai-dlc/go/ai-dlc-update apply readopt-stamp --theirs <theirs> <override> readopt`
   - `scripts/ai-dlc/go/ai-dlc-update apply readopt-stamp --theirs <theirs> <override> reaffirm --note "<the reason it still holds>"`
   - `scripts/ai-dlc/go/ai-dlc-update apply readopt-stamp --theirs <theirs> <override> retire`

   `STAMPED  <name>: …` or `RETIRED  <name> deleted` is the success line. A refusal is exit 1 with a
   `REFUSED  <name>: …` line. `readopt` and `reaffirm` are both refused while conflict markers
   remain, and `readopt` also while superseded core text remains. `reaffirm` needs `--note` with the real reason. `readopt` and
   `reaffirm` are both refused while a shadowed section is a load-pointer stub
   (`OVERRIDE-SHADOWS-POINTER-STUB`); `retire` is not.

   **(6) After the last row, re-check, and require ZERO outstanding `HARD-*` rows.** Do not carry forward your memory of having
   discussed them: the re-run is the evidence.
   - Before the apply has written, run `scripts/ai-dlc/go/ai-dlc-update pull apply` again with the same arguments: a
     row it still prints is still owed.
   - After the apply has written, run `scripts/ai-dlc/go/ai-dlc-update apply gates --base <base> --theirs <theirs>`, with
     the PULL's `<base>`, and judge only the `GATE hard-blockers` line and the rows under it. Do not use the exit
     code: it covers all five gates, so other open work can make it 1 while `hard-blockers` reads PASS. Do not
     take `PASS` for a zero either: read `hard=` on that line. It must be 0, or every `HARD-*` row under the line one
     the operator accepted for that path. The command writes
     nothing, so run it as often as you need before the finish. A `degenerate=` count above 0, or
     a `DRIFT-RANGE-DEGENERATE` row, means the layer check compared a release with itself and said nothing: run it again
     with the pull's base. `UNDECIDED` is never a zero.

## The layer conformance adjudication

   **Dispose of every `WORKLIST extension-reread` row.** The apply hands back one per `EXTENSION-HOOK-DRIFT`: the
   core file the extension
   hooks changed, and nothing can locate what to
   re-merge. Read the entry against the new core text and record a verdict per entry —
   **still-additive**, **contradicts-core**, or **retire** — with the evidence of that read:
   `read.entry_line` and `read.core_line`, each ONE line copied verbatim from what you read (the
   entry's body, never its frontmatter, and the core text the blocking row names for its clause), at
   least 20 characters with at least 10 letters or digits, and not
   a heading. A verdict without them does not clear the row.

   **ORDER: make every edit this pull prescribes for the entry FIRST, then read the digest from a
   fresh run, then record.** The digest covers the entry's bytes, so an edit after the record spends it and the row
   comes back under a new key.

   `HARD-LAYER-ADJUDICATION-MISSING` (**LC-A1**) is printed for every such row with
   no recorded verdict, and a `HARD-` status blocks the apply. Write one JSON object per line into
   `_bmad-output/ai-dlc-update/layer-adjudication-register.jsonl`, shape in
   `.claude/schemas/layer-adjudication-register.json`, copying `clause` AND `subject_digest`
   **verbatim from the row's `[adjudication-key clause=<C> subject_digest=<D> read=<R>]` fragment**
   — one row per adjudicated subject. The `clause` below is an illustration and never the value to reuse:

   ```json
   {"clause":"LC-E4","entry":".claude/skills/ai-dlc/extensions/checks/gate-validation-domain.md","subject_digest":"<copied from the row>","verdict":"still-additive","recorded_utc":"<now, UTC>","reason":"core's change was to the gate-type enum; this entry adds a check row and does not restate it","read":{"entry_line":"<one line of the entry, verbatim>","core_line":"<one line of the core text the row names, verbatim>"}}
   ```

   **Where `core_line` comes from depends on the clause**, and the blocking row says which:
   LC-E4 / LC-E6, an added or removed line of the range diff of the hooked file (marker
   stripped); LC-E14, a line of the declared `extends:` span at base or theirs; LC-O15, a line of
   the shadowed section at the entry's `base_sha` or at theirs; LC-E19, a line of the matched core
   section at theirs. A record that exists and does not clear says so in the row's
   `read=` token (`no-read-evidence`, `entry-line-absent`, `core-line-absent`; `unrecorded` for
   none; `core-text-unread` when the core text could not be read): append a NEW record with `read`, never edit
   the old one.
   **The register line is the ONE record of an extension or layer verdict**: `pull deliver`
   renders its decisions row from it, so append no decisions row for it.

   **To read a key again, a cleared one included**, run
   `scripts/ai-dlc/go/ai-dlc-update classify --only adjudicable --base <base> --theirs <theirs>` with the PULL's
   `<base>`. It prints every keyed subject: entry, target, `subject_digest`, the recorded verdict if there is one,
   `(recorded, not clearing: <which half>)` where a record does not clear, and the clause ids. Its closing line,
   `DETECTOR`, `adjudicable`, `ran` or `refused`, and the row count, is no subject. With `<base>` equal to
   `<theirs>` the subjects keyed on the change are missing and nothing says so. **Never withhold the register to make the
   block fire again.** A register that cannot be read makes the detector refuse (exit 2, a `DETECTOR-REFUSED` line in the
   report): clear that cause first.

   **If the verdict leaves work OWED, declare it — do not write it into `reason`.** Add an `owed` object (`id`,
   `what`, optional `closes_when`)
   and a later row discharges it by naming the id in `closes_owed`; the register is append-only,
   so a debt is never closed by editing the row that opened it.

   ```json
   {"clause":"LC-E4","entry":"…","subject_digest":"…","verdict":"still-additive","recorded_utc":"…","reason":"…","read":{"entry_line":"…","core_line":"…"},"owed":{"id":"OWED-921-SPLIT","what":"split Check 921 into an overrides/ entry shadowing core Check 20","closes_when":"after this pull's apply"}}
   ```

   **Run `scripts/ai-dlc/go/ai-dlc check layer-debt` and put its `OPEN`, `UNDECLARED` and
   ``CONTRADICTS-CORE WITHOUT AN `owed` `` lists in the report, every pull.** `OPEN` is what this
   consumer owes; `UNDECLARED` is rows whose prose reads like an
   obligation while declaring none. An entry on the third list needs a later row that declares its `owed`: its
   digest expires when the entry or its core file moves, and `owed` is the only handle that survives that.

   A verdict is spent the next time the entry or the core file it hooks moves. Changing your mind under one key
   has to be declared: a second record stating a different verdict needs
   `supersedes` and a `reason`, or it is `HARD-REGISTER-CONTRADICTION` (**LC-A2**).

   `contradicts-core` is the verdict no detector reaches: `EXTENSION-RESTATES-CORE` is printed when an extension
   COPIES a core section, and an extension that
   asserts the opposite of core in its own words matches nothing. This re-read is that check.

   **After the apply, verify against the RENDERED pipeline, never against core alone.** For every override you
   re-adopted, search the
   OVERRIDE for the new clause: that is the text the lead obeys, because resolution is `overrides > extensions > core`.

## An owed derivation

   To close an open row of `_bmad-output/ai-dlc-update/owed-derivations.tsv`, append
   `REPOINTED<TAB><old file:line><TAB><new file:line><TAB>$ <new command>` to that record, or re-record the fence in
   place with the sentence it supports. The reader derives it again on every read.

## After core is in place: labels and check adoption

   Neither of these blocks the apply.

   **Offer the catalog relabel.** Run `scripts/ai-dlc/go/ai-dlc-update apply relabel --theirs <theirs> --write`. Exit 0 is not
   "nothing to do": a `WORKLIST relabel` row is a heading to label by hand, and a `NOTE relabel-not-compared` row is
   something that was not compared. Do what each says. Exit 2 means it did not finish, and it is not
   "nothing to label": each `RESOLVED` row it printed is a label that was written, and with no such row nothing was. Clear
   the cause it names and run the same command again.
   Then run `scripts/ai-dlc/go/ai-dlc check layer-entries` and report its
   errors and warnings in the apply summary.

   **Offer the extension-check adoption.** Run
   `scripts/ai-dlc/go/ai-dlc-update apply adopt-checks`. Decide each entry's `gate_types:` from the
   check's own text, record it as a decisions row, and apply it one entry at a time:
   `scripts/ai-dlc/go/ai-dlc-update apply adopt-checks --entry <path> --gate-types <list> --write`. Never guess the
   list. Run `scripts/ai-dlc/go/ai-dlc check gate-manifest` afterwards and report its verdict in the
   apply summary.
