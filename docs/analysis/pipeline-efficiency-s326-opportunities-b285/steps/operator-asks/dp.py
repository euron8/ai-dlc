import glob,os,re
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
n=0;files=0;ctrl=0
for p in glob.glob(ROOT+"/*.jsonl"):
    if os.path.getmtime(p)<1.7645e9: continue  # approx 2026-11-29
    f=0
    for l in open(p,errors="replace"):
        if "DECISION PENDING — DP-" in l or "DECISION PENDING \\u2014 DP-" in l: n+=1; f=1
        if '"name":"AskUserQuestion"' in l: ctrl+=1
    files+=f
print("lines with DECISION PENDING DP- heading:",n,"files",files,"control AskUserQuestion lines",ctrl)
