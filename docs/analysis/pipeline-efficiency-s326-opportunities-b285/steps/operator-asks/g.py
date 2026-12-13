import glob,os,re,json,collections
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
W0="2026-11-29T22:01:02Z"; E=[("2026-12-08T00:28:00.308Z",325),("2026-12-12T19:46:46.494Z",326)]
def sp(t):
    for e,n in E:
        if t<e: return n
toks={"AskUserQuestion_tooluse":'"name":"AskUserQuestion"',"askshape_deny":"ask-shape: question","standing_deny":"standing ruling","SR-":"SR-","DECIDED_AUTONOMOUSLY":"DECIDED_AUTONOMOUSLY","pending-decision":"pending-decision","proceed-on-rec":"proceeding on the recommendation","operator-standing-rulings":"operator-standing-rulings","paused.flag":"pipeline-paused.flag"}
C=collections.Counter()
for p in glob.glob(ROOT+"/*.jsonl"):
    if os.path.getmtime(p)<1.7e9+0: pass
    for l in open(p,errors="replace"):
        if '"timestamp":"' not in l: continue
        m=re.search(r'"timestamp":"([^"]+)"',l); 
        if not m or m.group(1)<W0 or m.group(1)>"2026-12-12T19:46:47Z": continue
        s=sp(m.group(1))
        for k,t in toks.items():
            if t in l: C[(s,k)]+=1
for k in sorted(C): print(k,C[k])
