# step-carryover scratch (read-only analysis; run python3 -I)
- rounds.py -> rounds.out: spawns, agent-min, $ at 1h and 5m cache write per sprint/part; role table; steps.csv rows; lead class minutes. Reproduces the part B and elapsed tables.
- pick.sh -> pick.out, d.sh -> d.out: git log -S on step-file phrases and diffs of 0.1192/0.1199/0.1218/0.1229 (build versions).
- timeline.py (reused from the s323 steps dir) -> tl_5ccc/5eb6/0277/d912.txt; f_*.txt are the human/say/agent/ask lines of each.
- windows.py (reused) -> w_5ccc.txt, w_5eb6.txt, w_0277.txt: active / operator / other minutes per window.
- cnt.py: findings by severity per round. disp.py: repair dispositions. titles.py -> t_p1/t_p2/t_el.txt: MAJOR titles.
- ovl.py: token-overlap uniqueness per seat/round and downstream. fence.py: document size and derived-fence bytes per commit.
- Not reproduced: none. Figures taken from ctx_execute inline runs were re-run in rounds.py before reporting.
