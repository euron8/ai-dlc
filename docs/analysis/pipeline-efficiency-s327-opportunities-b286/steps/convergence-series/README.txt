passes.py -> passes.txt : per-pass spawns, wall, dollars (1h and 5m cache write), in-session minutes (needs ../out)
asks.py -> asks.txt ; asks2.py -> asks2.txt : AskUserQuestion waits and answers in s327 lead transcripts
find.py <width> <sev> <bodychars> <passfile...> : findings by severity from the merged pass files ; m1-m3.txt, req.txt, st.txt are its output
diffs.py : repair commit byte changes (stdout)
ri.py, ri2.py : line share vs word share per story, and NEW/OLD quote join between pass snapshots (stdout; ri2 stops on architecture)
gp.md vac.sh merge.sh gen.sh : the engine files at 0.1350.0 (4b24df9fa)
