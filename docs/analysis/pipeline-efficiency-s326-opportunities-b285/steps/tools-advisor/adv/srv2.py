import json,collections,datetime as dt
def T(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
SC="/private/tmp/claude-501/s/585330788598/scratchpad/out"
SP=[json.loads(l) for l in open(SC+"/spawns.jsonl")]
iv=[(T(x["start"]),T(x["end"]),x["unit"]) for x in SP if x.get("start") and x.get("end")]
ev=[]
for a,b,u in iv: ev.append((a,1,u)); ev.append((b,-1,u))
ev.sort()
# build width timeline: list of (t0,t1,alive set size, the sole unit if 1)
tl=[]; alive=set(); last=None
for t,d,u in ev:
    if last is not None and t>last: tl.append((last,t,len(alive),next(iter(alive)) if len(alive)==1 else None))
    if d==1: alive.add(u)
    else: alive.discard(u)
    last=t
rows=json.load(open("srv.json"))
import bisect
starts=[x[0] for x in tl]
def solo_secs(a,b,unit):
    s=0.0
    i=max(0,bisect.bisect_right(starts,a)-1)
    while i<len(tl) and tl[i][0]<b:
        t0,t1,n,u=tl[i]
        if n==1 and u==unit: s+=max(0,min(b,t1)-max(a,t0))
        i+=1
    return s
by=collections.defaultdict(lambda:[0,0.0,0.0,0.0,0.0])
tot=collections.defaultdict(lambda:[0,0.0,0.0,0.0])
price=lambda r:(r["ain"] or 0)/1e6*4+(r["aout"] or 0)/1e6*20+(r["acr"] or 0)/1e6*.2+(r["acw"] or 0)/1e6*5
for r in rows:
    if r["secs"] is None: continue
    a=T(r["ts"]); b=a+r["secs"]
    so=solo_secs(a,b,r["unit"]) if r["kind"]=="sub" else 0
    k=(r["sprint"],r["kind"],r["role"] if r["kind"]=="sub" else "lead")
    x=by[k]; x[0]+=1; x[1]+=r["secs"]; x[2]+=so; x[3]+=price(r); x[4]+= (1 if r["ain"] is not None else 0)
    y=tot[(r["sprint"],r["kind"])]; y[0]+=1; y[1]+=r["secs"]; y[2]+=so; y[3]+=price(r)
for k,v in sorted(tot.items()): print(k,"calls",v[0],"agent-hours",round(v[1]/3600,2),"of which that agent was the ONLY agent alive (wall clock)",round(v[2]/3600,2),"h; measured USD",round(v[3]))
for S in (325,326):
    print("== by role s",S)
    for k,v in sorted(((k,v) for k,v in by.items() if k[0]==S and k[1]=="sub"),key=lambda kv:-kv[1][1])[:12]:
        print(f"  {k[2]:22} calls {v[0]:4d} (usage {int(v[4])}) agent-h {v[1]/3600:5.2f} solo-h {v[2]/3600:5.2f} measured USD {v[3]:6.0f} per call ${v[3]/max(1,v[4]):.2f}")
