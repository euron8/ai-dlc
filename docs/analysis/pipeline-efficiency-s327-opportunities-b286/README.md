# Evidence for the s327 pipeline-efficiency analysis (batch 286)

The report is [`../pipeline-efficiency-s327-opportunities-b286.md`](../pipeline-efficiency-s327-opportunities-b286.md).
This directory holds what it rests on.

- `findings/` — each reader's findings, recovered verbatim from its transcript with
  `docs/analysis/pipeline-efficiency-s324-opportunities-b273/scripts/recover.py`. One file per reader. A reader's
  figures are its own; where two readers disagree the report says which it uses.
- `steps/<reader>/` — the scripts each reader wrote, its `README.txt` naming them, and its small result tables
  (`.out`). `.sh` scripts are stored as `.sh.txt`.
- `findings/eff-recordreads.md` and `steps/record-reads/` — a reading taken after the report was written, for the
  builder of the round digest: what the lead took from finding and repair records. Its scripts are the instrument for
  a later sprint's comparison.
- `steps/reconcile/roll.txt` — the extraction's roll table at the pin, as shipped; `roll_local_v_defaults.txt` — the
  same with the three local model names priced (the source of the $1,120 and $1,016 token-equivalent figures).
- `scripts/extract.sh.txt` — the extraction, control and all-off chains as run. `scripts/PREAMBLE.md` — the brief every
  reader received.

Not kept: the extraction output itself (about 290 MiB), every reader table that quotes transcript, question or commit
text (the operator-wait span listings, the ask listings, the commit listings), and the reconcile reader's per-switch
variants. A reader's `README.txt` or findings file may name such a file; it is rebuilt by the scripts beside it from
the consumer's transcripts, which are not in this repository.

Paths inside the scripts name the scratch directory of the run that produced them and the consumer checkout on the
measuring machine. `scripts/PREAMBLE.md` was written before the readers ran; where it and the report differ (it gives
no pull count; the report counts seven pulls on Dec 22 to 23) the report is the later reading.

Pins: `EXTRACT_WIN_END=2026-12-23T06:00:00Z`; ai-dlc `origin/main` read for "implemented" at `32812dc6d` (0.1368.0);
graph read only, its installed engine 0.1365.0 at the pin and 0.1350.0 for every s327 pipeline round.
