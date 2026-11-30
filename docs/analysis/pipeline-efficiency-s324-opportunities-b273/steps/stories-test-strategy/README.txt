Scripts (python3 -I, inputs out.efQCR6 or graph git/transcripts) and outputs:
b1.py -> b1.out  spawns/segs by sprint+step
b2.py -> s323.rows s324.rows  per-spawn listing of stories step
b3.py -> b3.out  steps.csv split for stories steps
b4.py -> b4-32x.out  round clusters (wall, width, $, tail)
b6/b7/b8.py -> stories-family spawns filed outside the step label
b9.py -> b9.out  party seat wall/median
b10.py -> b10.out  spawns by role
cnt.py -> cnt.out  findings by severity and dispositions per round dir (graph c3e9dadf0)
calls.py -> calls.out  executed lead calls per round window
g2.py -> g2/g3/g4.out  executed Bash calls matching tool names
lead.py, humans.py, tr.py  transcript readers; lead1.out = party record-join failure
sum.sh -> sum.out  $ per round range of s324.rows
k1/k2.sh -> k1/k2.out  core file:line checks
step-0.1174/0.1235/0.1281.md and diffs  step file versions
