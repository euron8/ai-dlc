# hand-tokens scratch (s324 vs s323 tokens and subagent dollars). findings.md holds the report.
extract_spawn.py, lib.py, t1lib.py: per-spawn extraction (s323.jsonl, s324.jsonl) and shared pricing (1h/5m/tier).
t1.py -> t1.out totals by role/step/model. t2.py -> t2.out epochs, first request, role-file reads.
t3.py -> t3.out top cells/spawns, API errors, duplicates, split bound (its "compaction signal" line is unreliable; discarded).
t4.py -> t4.out first-request composition. t5.py -> t5.out skills-list residual and Skill-disallow bound. t6.py -> t6.out Skill names used.
t7.py -> t7.out cache expiry and 1h tier net. t8.py -> t8.out fixed-context $ and project block. t9.py -> t9.out Reads per epoch.
t10.py, t11.py, t12.py -> role-file read $ and 0.1276 effect. t13.py -> lead context. t14.py -> embedded contract $. t15.py -> 16 KB bound.
t16.py -> sibling first-call cache hits. t17.py -> lead tokens, hooks, opus mix. a3b.py -> a3b_323.out/a3b_324.out sibling bound.
All re-run from files; figures in findings.md reproduce from these outputs (CLAUDE.md sizes, role-key commits, story branch counts came from git commands in graph, not scripts).
