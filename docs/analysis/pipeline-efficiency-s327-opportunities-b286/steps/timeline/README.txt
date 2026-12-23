TIMELINE reader, batch 286 (pin 2026-12-23T06:00Z). Run each with python3 -I; all read graph/transcripts only.
log.txt   graph commits all refs since 12-12T19:40Z, UTC
gaps.py   -> gaps.out  per lead session: calls, model, compact summaries, commands, gaps > 30 min
asks.py   -> asks.out  every AskUserQuestion, wait hours, options, subagent activity inside the wait
cal.py    -> cal.out   calendar decomposition, per update session, per UTC day, per round
Step totals and the s324/s325 comparison: inline python over ../out/segs.jsonl and ../out/leadmodel.csv.
