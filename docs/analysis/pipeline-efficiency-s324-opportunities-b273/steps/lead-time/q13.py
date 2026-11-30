import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
t=collections.defaultdict(lambda:[0.0,0.0,0.0,0.0])
for u,s,st,d,cls,mid,sk,ty,det in ivs:
    if mid is None: continue
    x=t[mid]
    if d<=300:
        x[0]+=d
        if sk=="model": x[2]+=d
        elif sk.startswith("tool:"): x[3]+=d
    else: x[1]+=d
U=collections.defaultdict(collections.Counter)
H=collections.defaultdict(lambda:collections.defaultdict(float))
for m,c in calls.items():
    if c["s"]!=324: continue
    u=c["u"][:8]; U[u]["calls"]+=1
    tus=[b for b in c["b"] if b[0]=="tu"]
    if not tus: U[u]["textonly"]+=1; H[u]["textonly_act"]+=t[m][0]
    if any(b[1]=="Yield" for b in tus): U[u]["yield"]+=1; H[u]["yield_act"]+=t[m][0]
    if any(b[1] and "advisor" in b[1] for b in tus): U[u]["advisor"]+=1
    H[u]["act"]+=t[m][0]
for (u,s,ci,kind,name,summ,sz) in flows:
    if s==324 and kind=="utext" and name.startswith("Stop hook"): U[u[:8]]["stophook"]+=1
    if s==324 and kind=="utext" and name.startswith("<task-notification>"): U[u[:8]]["tasknotif"]+=1
for u,c in sorted(U.items(), key=lambda kv:-kv[1]["calls"]):
    print(u,dict(c),"act %.1fh textonly-act %.2fh yield-act %.2fh"%(H[u]["act"]/3600,H[u]["textonly_act"]/3600,H[u]["yield_act"]/3600))
