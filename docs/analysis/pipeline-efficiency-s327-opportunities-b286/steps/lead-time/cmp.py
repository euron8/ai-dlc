import pickle,re,collections
calls,ivs,res,comps,flows,order=pickle.load(open("lib.pkl","rb"))
T=collections.defaultdict(float)
for u,s,st,d,cls,mid,sk,ty,det,f in ivs:
    if mid and d<=300: T[mid]+=d
for sp in (324,325,326,327):
    g=collections.defaultdict(set); n=collections.Counter()
    for m,c in calls.items():
        if c["s"]!=sp: continue
        for b in c["b"]:
            if b[0]!="tu": continue
            n["tooluse"]+=1
            name,summ=b[1],b[3]
            if (re.search(r"\.sh[^\n;|&]* (--help|-h)\b",summ) or (name=="Read" and "/scripts/ai-dlc/" in summ) or (name=="Bash" and re.search(r"\b(grep|sed|awk|head|cat)\b[^|;]*(scripts/ai-dlc/|\.claude/hooks/)",summ))): g["engine-source/help"].add(m)
            if name=="ListAgents": g["ListAgents"].add(m)
            if "pipeline-paused.flag" in summ: g["pause-flag"].add(m)
            if "wait-for-deliverable" in summ: g["wait"].add(m)
            if "snapshot-update.sh" in summ: g["snapshot-update"].add(m)
            if name=="Read" and re.search(r"/steps/|SKILL\.md|digest",summ): g["step/skill/digest Read"].add(m)
    ncall=sum(1 for c in calls.values() if c["s"]==sp)
    print(sp,"calls",ncall,{k:(len(v),round(sum(T[x] for x in v)/3600,2)) for k,v in g.items()})
