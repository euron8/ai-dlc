import glob,os,json,collections
R=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
n=collections.Counter(); files=0; ex=[]
for p in glob.glob(R+"*/subagents/*.jsonl"):
    files+=1
    for l in open(p,errors="replace"):
        if "advisor" not in l or '"tool_use"' not in l: continue
        try: r=json.loads(l)
        except: continue
        t=r.get("timestamp","")
        if not ("2026-11-29T22:01:02"<=t[:19]<="2026-12-12T19:46:46"): continue
        for b in (r.get("message",{}).get("content") or []):
            if isinstance(b,dict) and b.get("type") in("tool_use","server_tool_use") and "advisor" in b.get("name",""):
                n[(t[:10],b["name"])]+=1; ex.append((p.split("/")[-1],t))
print(files,"subagent files; advisor tool_use in window:",sum(n.values()),dict(n)); print(ex[:3])
# control: any tool_use in a subagent file in window
c=0
for p in glob.glob(R+"*/subagents/*.jsonl")[:50]:
    for l in open(p,errors="replace"):
        if '"tool_use"' in l: c+=1
print("control tool_use lines (first 50 files)",c)
