import json,collections,re
R=[json.loads(l) for l in open("calls.jsonl")]
L=sorted([r for r in R if r["sprint"]==325 and r["kind"]=="lead"],key=lambda r:r["t0"])
agg=collections.defaultdict(lambda:[0,0.0]); ex={}
for i,r in enumerate(L):
    if r["tool"]!="Yield": continue
    # most recent prior tool call that was bg (Bash bg or Agent bg) 
    k="?"
    for p in reversed(L[max(0,i-12):i]):
        if p.get("bg") or p["tool"]=="Agent":
            m=re.search(r"([\w.-]+\.sh)",p["cmd"]); k=p["tool"]+":"+(m.group(1) if m else p["cmd"][:30].replace("\n"," ")); break
    a=agg[k]; a[0]+=1; a[1]+=r["lat"]
for k,v in sorted(agg.items(),key=lambda kv:-kv[1][1])[:12]: print(round(v[1]),v[0],k)
