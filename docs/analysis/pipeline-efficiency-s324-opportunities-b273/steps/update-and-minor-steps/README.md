step-update-minor scratch. Run each with `python3 -I <file>` (EXTRACT_WIN_END not needed; reads out.efQCR6).
sess.py -> sess.json/sess.txt (per-session executed calls, asks, spawns, pushes). sess_n.py (SPR=322|323) -> sess322/323.json; base.py -> base.txt (baseline).
table.py -> rows.json/table.txt (28 pulls, totals); final.py -> final.txt (per-pull table); delta.py -> delta.txt (regression, trend); cnt.py, asks.py, humans.py, tools.py -> *.txt.
bg.py -> bg.json/bg.txt (script durations); phase.py -> phase.txt. timeline.py <sess> -> tl_*.txt.
skillsize.sh -> skillsize.txt (SKILL.md/pull.sh size per release). minor.py/minor2.py/minor3.py -> minor*.txt (minor steps). chk.py -> chk.txt.
findings.md = complete findings. All figures in findings.md were produced by these outputs; table.py ran before final.py wall figure (span sums) was added, so wall in table.txt differs for multi-session pulls; final.txt is authoritative.
