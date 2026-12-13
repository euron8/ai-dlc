route-handoff-session scratch (s324-s326 lead transcripts, read-only; extraction ../out pin 2026-12-12T20:00:00Z). Run each as python3 -I <script>.
ev.py, start.py, start2.py, recov.py, recov2.py, snap.py, hand.py : copies of the s324 reader's scripts, paths and sprint sets changed; hand.py end marker now also handoff-run.sh finish
recov_cap.py   recovery windows capped at 600 s (idle gaps apart)      sess.py   lead sessions per sprint
snaptime.py    snapshot-update calls: run and gap+run minutes by op    slow.py/slow2.py/slow3.py/res.py  slow (>10 s) calls, bare vs compound, raw results
commits.py     git commit calls by class (contlog, snapshot, other)    contread.py  reads of the continuation log
startprod.py   resume start to first productive call                   startreads.py KB and minutes read at start
handcls.py     handoff minutes by call class     trig.py  what triggered each handoff     closeseq.py  retro merge -> pause flag
tail.py, said.py  dump a session tail / assistant text                 cls.py, dollars.py  extractor classes, hours and dollars
refuse.py      snapshot-update refusals (counts valid; keyword class fuzzy)    subread.py  subagent reads of snapshot
