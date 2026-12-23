import json,glob,os,re,collections
T=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
LO,HI="2026-12-12T19:47","2026-12-23T06:00"
PAT={"retro doc s326":r"docs/retro/s326/retro\.md","retro-artifacts s326":r"retro-artifacts/s326","party transcript s326":r"retro[\w./-]*s326[\w./-]*party|party[\w./-]*s326[\w./-]*retro|s326[\w./-]*retro[\w./-]*transcript",
"next-inputs":r"next-inputs|next-sprint-inputs|next-sprint[\w-]*s32[67]","audit-anchors":r"audit-anchors\.md","push-candidate ledger (control)":r"push-candidate","deferral falsifiers/table s326":r"s326[\w./-]*(falsifiers|closeout-tables)","NEG":r"ZZQ-never-9x"}
hits=collections.defaultdict(list);la=collections.Counter();deny=collections.Counter();ex=collections.defaultdict(list)
for f in glob.glob(T+"*.jsonl")+glob.glob(T+"*/subagents/**/*.jsonl",recursive=True):
    k=f[len(T):];sid=k[:8];uses={};res={}
    for l in open(f,errors="replace"):
        try:d=json.loads(l)
        except Exception:continue
        ts=d.get("timestamp","")
        if not(LO<=ts<=HI):continue
        c0=(d.get("message") or {}).get("content")
        if not isinstance(c0,list):continue
        for c in c0:
            if not isinstance(c,dict):continue
            if c.get("type")=="tool_use":uses[c["id"]]=(c["name"],c.get("input",{}),ts)
            elif c.get("type")=="tool_result":res[c["tool_use_id"]]=(bool(c.get("is_error")),json.dumps(c.get("content"))[:600])
    for i,(n,inp,ts) in uses.items():
        if i not in res:continue
        err,txt=res[i]
        if n=="ListAgents":
            la["calls"]+=1
            if err:la["err"]+=1
            if "back-to-back" in txt or "listagents-poll" in txt:la["denied_by_hook"]+=1
        if n=="Bash" and "commit-inflight" in txt:deny["commit-inflight text"]+=1
        if err:continue
        if n not in("Read","Bash","Grep","Agent"):continue
        s=inp.get("file_path","") if n=="Read" else (inp.get("command","") if n=="Bash" else (inp.get("path","")+" "+inp.get("pattern","") if n=="Grep" else inp.get("prompt","")))
        for name,p in PAT.items():
            if re.search(p,s):
                hits[name].append((sid,ts,n))
                if len(ex[name])<3:ex[name].append((sid,ts[:16],n,re.search(".{0,60}(?:"+p+").{0,40}",s,re.S).group(0).replace("\n"," ")))
for name in PAT:print(name,len(hits[name]),"sessions",len({h[0] for h in hits[name]}),"Read",sum(h[2]=="Read" for h in hits[name]),ex[name])
print("ListAgents",dict(la),"deny",dict(deny))
