step-deploy scratch. Inputs: out.efQCR6 (reading), graph transcripts 666051b8 (s324), 64926214 (s323), e444bf13 (s322), 4f12d1d9/df56108b (s321).
tx.py        compact timeline of a transcript window -> tt*.txt (s324: tt.txt, atext.txt = assistant text lines)
ev.py        paired tool calls with seconds -> e666/e323/e322/e321a/e321b .calls.tsv, .humans.txt
win.py       per-window stats: tool counts, AskUserQuestion waits, advisor, git push, commits
bgpush.py    git push duration (tool use to task notice)
gapcls.py    wall of a window split by what the lead waited for (human, bash-bg, agent, lead)
gaps.py      gaps over a threshold
phases.py    per-phase minutes and calls for s324
q1.py q2.py q3.py   steps.csv rows; segs and spawns; lead class split (excludes mislabeled session 422c8903)
reads.py     Reads of step files in a window
ask.py       full AskUserQuestion text at a timestamp
g_*.md core_dv.md   graph (7e25809cb) and core copies of the step and extensions; bl1189/bl972/bl1167.txt backlog entries; pvc0.md first PVC; gl324.md gate log at 7e25809cb
