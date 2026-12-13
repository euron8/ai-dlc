tokens reader scratch (s325/s326 vs s323/s324). Run each as: python3 -I <file> from this directory.
extract_spawn.py (re-pointed at ../out) -> s323..s326.jsonl per-spawn call/tool/shape records (run_ex.sh drove it).
lib.py / t1lib.py: roll.py prices; 5m = 1.25 x input, 1h = table cw.
t1.py -> t1.out totals/role/step/model; t8.py -> t8.out fixed first-request $ (reproduces BL-1187: s325 186.9/801.8, s326 82.5/534.7).
tab.py: per-role/step/role-model $ for 323-326. top.py: top spawns. bind.py: model bound per role.
m1.py (5m) / m1h.py (1h): first-request component split (skills list, project block, role contract, tools, other), first-call cache hits credited at read rate.
m2.py: Skill uses by role and skill name. m3.py: Read results carried, by file; m4.py: in-spawn duplicate reads.
m5.py: opus roles repriced at sonnet (UPPER BOUND), cache-expiry rewrites, 1h-tier net, $ and token split.
m6.py, m10.py: ops / escalated / analyst spawn detail. m7.py: midpoint-reset bound. m8.py: s326 hosted lead dollars.
m9.py: first-call sibling cache share, step x role. m11.py: role-file reads. m12.py: Agent/ToolSearch/ctx_execute defs. m13.py: expiry rewrites by role. m14.py: 4.9 KB block.
peek.py / peek2.py: one first request opened (skills list = 30,026 of 34,969 B in the tail system-reminder; tool def sizes).
