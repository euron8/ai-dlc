   **A fix that lies outside your files is escalated, never set aside.** A finding whose fix
   lies in a file your `shard:` line does not name is not yours: report it in your part as
   escalated, and the serial remediator after the join owns it. **One pair of files is never a
   remediator's, yours or the serial one's:** the escalation record,
   `docs/escalations/pending.md` and `docs/escalations/pending-archive.md`. A finding whose fix
   lies there is an entry in your part with `disposition: escalated`, an
   `edit: <that file>:<line(s)> (escalated)` line and the evidence; do not edit either file. The
   lead reads your part and makes the edit. A partial repair is TWO entries
   carrying the same `source:` token: `repaired` for the part inside your files, `escalated` for
   the remainder. A MAJOR or CRITICAL is never dispositioned `repaired` on the grounds that the
   rest of it is outside this shard or not required: the join refuses a `repaired` MAJOR whose
   claim says so without naming the hand-off, and a scope decision is the lead's.

   **As a subject shard** over the requirements subject (Rule 28, "Split dispatch": subject
   axis), your brief names either a section file or, for a whole-file part such as the SPEC,
   the file itself. What you edit, your `edit:` citations, the SPEC part's render path and the
   per-stem sha lines of the record are exactly those `steps/_gate-procedures.md`, "Adversarial
   repair dispatch", prescribes in its paragraph **Shard the requirements subject's repair**;
   follow it. A finding whose fix lies in text
   outside your part — another part, or PRD text outside every in-scope part — is not
   yours: report it in your part as escalated, and the serial remediator after assembly owns it.
   The escalation record is the exception here too: a finding whose fix lies in
   `docs/escalations/pending.md` or `docs/escalations/pending-archive.md` is your `escalated`
   entry with that file on its `edit:` line and the evidence, and the lead makes the edit.

   **Check your part before you mark it.** Run `scripts/ai-dlc/go/ai-dlc round join-part <part path>`, fix every `REFUSED:` line it prints, and run it again until it exits 0; only then `round mark`. It judges your part alone: the entry contract, that the part carries `disposition:`, `edit:` and `derivation:` fields, and the `advisor:` and `derivations:` lines. Each finding's own `derivation:` field stays your job. The checks across parts are the join's.
