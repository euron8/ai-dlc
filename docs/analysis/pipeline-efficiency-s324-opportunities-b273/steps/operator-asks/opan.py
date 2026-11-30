import json, collections, datetime as dt, glob, os, sys
D="/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad"
H="%s/hand-asks.hxydSK"%D
ev=[json.loads(l) for l in open(H+"/ex/oplog.jsonl")]
tot=collections.defaultdict(lambda: collections.Counter())
for e in ev: tot[e["sprint"]][e["cls"]]+=e["gap"]
print("== oplog by sprint/class (h), mine")
for s in sorted(tot): print(s,{k:round(v/3600,2) for k,v in tot[s].items()}, "sum",round(sum(tot[s].values())/3600,2))
# control: segs op_wait per sprint, reading vs mine
def segsum(p):
    c=collections.Counter()
    for l in open(p):
        r=json.loads(l); c[r["sprint"]]+=r["op_wait"]
    return c
a=segsum(D+"/out.efQCR6/segs.jsonl"); b=segsum(H+"/ex/segs.jsonl")
for s in (323,324): print("CTRL segs op_wait h reading",round(a[s]/3600,3),"mine",round(b[s]/3600,3),"oplog",round(sum(tot[s].values())/3600,3))
# spans for s324
E=[e for e in ev if e["sprint"]==324]
E.sort(key=lambda e:(e["sess"],e["t0"]))
spans=[]
for e in E:
    if spans and spans[-1]["sess"]==e["sess"] and spans[-1]["cls"]==e["cls"] and abs(e["t0"]-spans[-1]["t1"])<1.0:
        s=spans[-1]; s["t1"]=e["t1"]; s["gap"]+=e["gap"]; s["n"]+=1
    else: spans.append(dict(sess=e["sess"],cls=e["cls"],t0=e["t0"],t1=e["t1"],gap=e["gap"],n=1,step=e["step"]))
json.dump(spans,open(H+"/spans324.json","w"))
print("spans",len(spans),collections.Counter(s["cls"] for s in spans))
for cl in ("ask","pause","human"):
    g=[s["gap"] for s in spans if s["cls"]==cl]
    print(cl,len(g),round(sum(g)/3600,2),"h; >1h:",sum(x>3600 for x in g),round(sum(x for x in g if x>3600)/3600,2),"h; median min",round(sorted(g)[len(g)//2]/60,1) if g else 0)
def loc(t): return dt.datetime.fromtimestamp(t,dt.timezone(dt.timedelta(hours=-5))).strftime("%m-%d %H:%M")
print("== ten longest")
for s in sorted(spans,key=lambda s:-s["gap"])[:10]:
    print(s["cls"],round(s["gap"]/60),"min",loc(s["t0"]),"->",loc(s["t1"]),"local",s["sess"][:6],s["step"])
json.dump(spans,open(H+"/spans324.json","w"))
