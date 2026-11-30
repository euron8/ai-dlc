make_dump.py / run_dump.sh : copy of extract.py plus per-record dump recs.jsonl; runs defaults (dump_on.*) and all-off (dump_off.*). segs/units cmp-identical to out.efQCR6 / outoff.yzxEqK.
agg.py     : rows.pkl + control (a) vs steps.csv (agg.out).
tables.py  : per-step tables (tables.out); nosnap_cmp.py reuses it for the counterfactual runs.
run_nosnap.sh / run_fix.sh : counterfactual extractions (snapshot-declaration path off; quoted SET mentions skipped).
mention.py : counts SET matches inside quotes vs bare. boundary.py, peek.py, peek2.py: locate the s323 deploy->retro flip.
waits.py, ctx.py, extra.py, overnight.py, ctrl.py, pause.py : items 6 and 7 (waits.py prints sessions, reasons, top gaps, cap table, update sessions).
run_roll.sh : roll.py with FALLBACK/STORIES for s324 (roll_fb.txt) plus the unpatched control (roll_orig.txt == committed roll.txt).
verify2.py, v3.py, u323.py, updsub.py, spawncheck.py : verification of the lead's inputs and spawn counts.
