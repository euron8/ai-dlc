Copies of the b285 route-handoff scripts retargeted to ../out (pin 2026-12-23T06:00Z), sprint 327 added. Run python3 -I <script>.
ev.py -> ev.jsonl (110 sessions; fb59fa3a forced to pipeline); sess/start2/startprod/startreads: start minutes, first productive, KB
recov.py pipeline, recov_cap.py, recov2.py: compaction windows; comp.py: compaction duration and time to first productive action
fill.py -> fill.txt: context growth by source (api-request-blob and prompt_snapshot dropped)
hand.py, handcls.py, handcls_each.py: handoff windows; res327.py <sess8> "DD HH:MM:SS": raw call and result
snaptime.py, snap.py, slow3.py, refuse.py, err.py: snapshot writes; commits.py, chore.py: commits
cls.py, dollars.py: extractor classes; engaged.py: help calls, stop hooks, pause touches
Inline ctx_execute probes (recovery-window call classes, commit latency, step-chunk repeats) are not saved as files.
