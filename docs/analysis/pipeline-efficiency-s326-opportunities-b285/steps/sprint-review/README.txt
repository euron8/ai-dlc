sprint-review reader scratch (run each as: python3 -I <file> <args>)
a.py      spawns by step/role per sprint 324-326 (reads ../out/spawns.jsonl, segs.jsonl)
tl.py     lead transcript timeline (human texts, Agent dispatches, key Bash) -> tl326.txt, tl325.txt
full.py   print full Bash commands matching a regex in a time window -> ra.txt (Recent Activity lines)
(tl326.txt, tl325.txt and ra.txt are transcript text and are not committed; re-run the scripts to re-create them.)
integ.py / integ325.py  sprint-integration-check invocations + task-notification result per run
party.py  party-seat finding counts by severity (git show main:_bmad-output/party-mode/s<N>)
act.py    lead-active minutes per phase window (gaps <=300 s), reconciles to extractor within 0.25 h
cnt.py bk.py use.py use2.py  message / tool / bookkeeping counts; extension-load controls
