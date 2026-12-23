import pickle,re,collections,glob,os,json
C,ids,inp,out,T=pickle.load(open("s327.pkl","rb"))
pf=[i for i in inp if "pipeline-paused.flag" in inp[i][1].get("command","") and "rm " in inp[i][1].get("command","")]
# what preceded: last user-role text before each rm, per session
prev=collections.Counter()
for p in glob.glob(os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/*.jsonl")):
    last=None
    for line in open(p,errors="replace"):
        if '"type":"user"' not in line and '"tool_use"' not in line and '"type":"attachment"' not in line: continue
        r=json.loads(line); m=r.get("message") or {}; c=m.get("content")
        if r.get("type")=="user":
            t=c if isinstance(c,str) else " ".join(x.get("text","") for x in (c or []) if isinstance(x,dict) and x.get("type")=="text")
            if t.strip():
                last=("task-notification" if "<task-notification>" in t[:200] else "compaction summary" if t.startswith("This session is being") else "teammate" if "<teammate-message" in t[:200] else "operator/other: "+t[:12])
        if r.get("type")=="assistant" and isinstance(c,list):
            for x in c:
                if isinstance(x,dict) and x.get("type")=="tool_use" and x.get("id") in pf: prev[last if not (last or "").startswith("operator") else "operator/other"]+=1
print(len(pf), prev.most_common(8))
