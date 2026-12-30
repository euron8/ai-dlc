# Ledger: the CLOSE-CANDIDATE status, defect filing, PUSH-REFUSED entries

Read on demand from `SKILL.md` step 3f and step 8, before `deliver`: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction. The first bullet is step 3f's; the rest are step 8's. "Step N" means SKILL.md step N; the push-drain, re-run, close, disposition, rotate and Commit bullets they cite are SKILL.md step 8's.

   - `CLOSE-CANDIDATE` → the innovation is now present upstream / the defect no longer
     reproduces. **Report-only; never blocks the apply** (a close touches no core and cannot
     lose data). The operator confirms and annotates at step 8 — the program never edits the
     ledger for a close, exactly as `HARD-CORE-DRIFT-ABSORBED` never reverts a file itself.

   - **Drain the defects this run found in UPSTREAM's own tooling** into the same ledger,
     one entry each, with a `verify:` line: a refusal, a status with no actor, a remedy that
     cannot be executed, a check that passed vacuously. A finding left only in
     `reconcile-report.md` is lost, because a new pull restarts the report (step 5). Filing it
     is not the same as fixing it, and this step never fixes upstream. A defect first
     found at Push, Open a PR or Merge (the delivery push runs the consumer's pre-push) is
     drained the same way and committed onto the same branch before the PR is merged.
   - **Every filed defect CITES the command that found it.** One literal command and its
     decisive output line. A claim about WHY a detector emitted a row is an INFERENCE, not a
     finding: label it as one, or verify it and cite that. Read the line around a search hit
     before you call it a defect, and derive a correction from the history, not only from the
     refs already loaded.
   - **An entry whose every live block reads `PUSH-REFUSED`** in this run's
     `scripts/ai-dlc/go/ai-dlc-update ledger drain` output can never close on its receipt, because upstream will never ship
     what it declined. Annotate it by hand with `**CLOSED AS REJECTED — BY DESIGN, adjudicated
     <date>**`, the same manual `Edit` and never automatic, as the close bullet above requires.
     An entry with `Block digest:` lines is judged by the rows of those digests: do this only when each of them has a row and every such
     row reads `PUSH-REFUSED`. For an entry without such a line, do this only when
     every block of its extension is refused; one `PUSH-CANDIDATE` block leaves it open.
