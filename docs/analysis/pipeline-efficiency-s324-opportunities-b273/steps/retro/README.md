# step-retro scratch (graph s324 retro, read-only)
run1.sh -> tl_s321..s324.tsv (per-tool-call timelines via the repo's timeline.py)
phases_s324.py -> phases_s324.out; phases_s323.py (reused; tl_s323.tsv trimmed to 01:36, full copy tl_s323_full.tsv) -> control 161.6 min
stats.py -> stats.out (calls, errors, agents, pushes, retro.md reads)
comp.py -> compaction counts per window (s324 2, s323 7, s322 7, s321 1)
count2.py -> executed pattern counts (count.py buggy, ignore); res.py -> tool results by time (open.out, gate1.out, c.out)
readers_all.py -> readers.out (S322/S323 lines excluded the wrong session)
tail.py -> tail.out (final messages, compaction markers)
retro324.md = copy of graph docs/retro/s324/retro.md at 4a66b7ce2
findings.md = full findings
Not reproduced from a script file: steps.csv dollar split and the spawns list (run inline in ctx_execute; formulas in findings.md).
