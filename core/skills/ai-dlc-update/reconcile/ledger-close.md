# Ledger: the CLOSE-CANDIDATE status, defect filing, PUSH-REFUSED entries

Read on demand from `SKILL.md` step 3f and step 8, before `deliver`: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction. The first bullet is step 3f's; the rest are step 8's. "Step N" means SKILL.md step N; the push-drain, re-run, close, disposition, rotate and Commit bullets they cite are SKILL.md step 8's.

   - `CLOSE-CANDIDATE` → the innovation is now present upstream / the defect no longer
     reproduces. **Report-only; never blocks `apply`** (a close touches no core and cannot
     lose data). The operator confirms and annotates at step 8 — the tool never edits the
     ledger, exactly as `HARD-CORE-DRIFT-ABSORBED` never reverts a file itself.

   - **Drain the defects this run found in UPSTREAM's own tooling** into the same ledger,
     one entry each, with a `verify:` line. Every other drain here moves a CONSUMER
     artifact; this is the other source, and it had no path. A pull is the best detector
     of these defects — it is the only context that runs `reconcile/*` end-to-end against
     real divergence — and what it finds otherwise lands in `reconcile-report.md` under a
     follow-ups heading that nothing re-reads and the next pull sets aside (step 5: a new
     pull restarts the report). A refusal, a status
     with no actor, a remedy that cannot be executed, a check that passed vacuously: file
     it. Filing it is not the same as fixing it, and this step never fixes upstream. A defect first
     found at Push, Open a PR or Merge (the delivery push runs the consumer's pre-push) is
     drained the same way and committed onto the same branch before the PR is merged.
   - **Every filed defect CITES the command that found it.** One literal command and its
     decisive output line — the discipline `steps/discovery.md` already imposes on the
     prior-decision search, where a zero-hit pass is valid ONLY if the command is shown. A
     claim about WHY a detector emitted a row is an INFERENCE, not a finding: label it as one,
     or verify it and cite that. The mechanical region is rendered and `--verify`'d precisely
     so detector output cannot be narrated; the prose AROUND it had no such rule, and that is
     where the wrong headline finding of each of the last two pulls came from — one filed
     against a checker that was correctly obeying an over-wide declaration, one calling a
     token inside a historical anecdote a second live vocabulary. Both were grep hits rendered
     as conclusions without reading the surrounding line. A third was a CORRECTION derived
     from the three refs already loaded rather than from the history, and it was wrong too.
   - **An entry whose every live block reads `PUSH-REFUSED`** in this run's
     `push-drain.sh` output can never close on its receipt, because upstream will never ship
     what it declined. Annotate it by hand with `**CLOSED AS REJECTED — BY DESIGN, adjudicated
     <date>**`, the same manual `Edit` and never automatic, as the close bullet above requires.
     Do this only when every block of the entry's extension is refused; one `PUSH-CANDIDATE`
     block leaves the entry open.
