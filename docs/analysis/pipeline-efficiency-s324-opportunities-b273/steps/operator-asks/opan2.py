import json, collections, datetime as dt, glob, os, sys, bisect
D="/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad"
H=D+"/hand-asks.hxydSK"
ev=[json.loads(l) for l in open(H+"/ex/oplog.jsonl")]
units=[json.loads(l) for l in open(H+"/ex/units.jsonl")]
bucket={}
for u in units:
    if u["kind"]!="lead": continue
    bucket[u["sess"]]="pipeline" if any(k.split("|",1)[0]!="pre-step" for k in (u.get("tok") or {})) else "not-pipeline"
E=[e for e in ev if e["sprint"]==324]
c=collections.Counter()
for e in E: c[(e["cls"],bucket.get(e["sess"],"?"))]+=e["gap"]
print("s324 op h by class x bucket",{k:round(v/3600,2) for k,v in c.items()})
print("pipeline total",round(sum(v for k,v in c.items() if k[1]=="pipeline")/3600,2),"not-pipeline",round(sum(v for k,v in c.items() if k[1]!="pipeline")/3600,2))
# control for s323
c3=collections.Counter()
for e in ev:
    if e["sprint"]==323: c3[bucket.get(e["sess"],"?")]+=e["gap"]
print("s323 by bucket h",{k:round(v/3600,2) for k,v in c3.items()})
# within-span active (gap<=300) in pause and ask
for cl in ("ask","pause","human"):
    a=sum(e["gap"] for e in E if e["cls"]==cl and e["gap"]<=300); b=sum(e["gap"] for e in E if e["cls"]==cl and e["gap"]>300)
    print(cl,"events<=300s total min",round(a/60,1),"events>300s min",round(b/60,1))
# union across sessions
iv=sorted((e["t0"],e["t1"]) for e in E if e["gap"]>0)
u=0;cur=None
for a,b in iv:
    if cur is None: cur=[a,b]
    elif a<=cur[1]: cur[1]=max(cur[1],b)
    else: u+=cur[1]-cur[0]; cur=[a,b]
u+=cur[1]-cur[0]
print("sum h",round(sum(e["gap"] for e in E)/3600,2),"union wall-clock h",round(u/3600,2))
# operator events: human prompts + AskUserQuestion answers in ALL projects
W0="2026-11-19T00:00:00Z";W1="2026-11-30T00:00:00Z"
def ts(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
def human(r):
    if r.get("type")!="user" or r.get("toolUseResult") is not None or r.get("isMeta") or r.get("isCompactSummary"): return False
    c=r.get("message",{}).get("content")
    if isinstance(c,list):
        if any(isinstance(x,dict) and x.get("type")=="tool_result" for x in c): return False
        c=" ".join(x.get("text","") for x in c if isinstance(x,dict))
    if not isinstance(c,str): return False
    s=c.lstrip()
    return not s.startswith(("<task-notification","<system-reminder","<local-command","Caveat:","<teammate-message","<cross-session","<command-","[Request interrupted"))  and bool(s)
opev=[]
for p in glob.glob(os.path.expanduser("~/.claude/projects/*/*.jsonl")):
    if os.path.getmtime(p)<ts("2026-11-19T00:00:00Z"): continue
    askids=set()
    for l in open(p,errors="replace"):
        if '"type":"user"' not in l and 'AskUserQuestion' not in l: continue
        try:r=json.loads(l)
        except: continue
        t=r.get("timestamp")
        if not t or t<W0 or t>W1 or r.get("isSidechain"): continue
        if human(r): opev.append((ts(t),"prompt",os.path.basename(os.path.dirname(p))[-12:]))
        m=r.get("message") or {}
        if r.get("type")=="assistant" and isinstance(m.get("content"),list):
            for b in m["content"]:
                if b.get("type")=="tool_use" and b.get("name")=="AskUserQuestion": askids.add(b["id"])
        if r.get("type")=="user" and isinstance(m.get("content"),list):
            for b in m["content"]:
                if b.get("type")=="tool_result" and b.get("tool_use_id") in askids: opev.append((ts(t),"answer",os.path.basename(os.path.dirname(p))[-12:]))
opev.sort(); T=[x[0] for x in opev]
print("operator events",len(opev),collections.Counter(x[1] for x in opev))
spans=json.load(open(H+"/spans324.json"))
asks=[s for s in spans if s["cls"]=="ask"]
tz=dt.timezone(dt.timedelta(hours=-5))
def lh(t): return dt.datetime.fromtimestamp(t,tz)
rows=[]
for s in asks:
    t0,t1=s["t0"],s["t1"]
    # operator events strictly inside (t0, t1-5s) excluding this ask's own answer
    i=bisect.bisect_right(T,t0+1); j=bisect.bisect_left(T,t1-5)
    inside=T[i:j]
    first_present=inside[0] if inside else t1
    rows.append(dict(t0=t0,t1=t1,gap=s["gap"],sess=s["sess"][:6],present_during=bool(inside),absent_min=(first_present-t0)/60,
                     tail_min=(t1-first_present)/60))
json.dump(rows,open(H+"/presence.json","w"))
long=[r for r in rows if r["gap"]>1800]
print("asks",len(rows),"min",round(sum(r["gap"] for r in rows)/60),"; >30min asks",len(long),round(sum(r["gap"] for r in long)/60),"min")
print(">30min asks with no operator event in any project before the answer:",sum(1 for r in long if not r["present_during"]),"min",round(sum(r["gap"] for r in long if not r["present_during"])/60))
print("absent minutes (t0 to first operator event or answer), all asks:",round(sum(r["absent_min"] for r in rows)),"; of which in asks >30min:",round(sum(r["absent_min"] for r in long)))
# waking vs night for absent segment of long asks: minutes of absent interval that fall 07:00-23:00 local vs 23:00-07:00
def band(a,b):
    wake=night=0.0; t=a
    while t<b:
        nt=min(b,t+60); h=lh(t).hour; 
        if 7<=h<23: wake+=nt-t
        else: night+=nt-t
        t=nt
    return wake/60,night/60
W=N=0
for r in long:
    w,n=band(r["t0"],r["t0"]+r["absent_min"]*60); W+=w; N+=n
print("absent minutes in asks>30m: waking(07-23 local)",round(W),"night(23-07)",round(N))
# answered within X min of first operator event
for X in (5,10,15):
    k=[r for r in long if (r["t1"]-(r["t0"]+r["absent_min"]*60))/60<=X]
    print(f"asks>30m answered within {X} min of first operator event: {len(k)} of {len(long)}; their waiting minutes {round(sum(r['gap'] for r in k)/60)}; absent min {round(sum(r['absent_min'] for r in k))}")
# overnight
night=[s for s in spans if s["gap"]>3600]
print("spans>1h:",len(night),round(sum(s["gap"] for s in night)/3600,2),"h")
def covers(a,b,hr): # any local hour hr o'clock instant within
    t=a
    while t<b:
        if lh(t).hour==hr and lh(t).minute==0: return True
        t+=60
    return False
ovn=[s for s in spans if s["gap"]>3600 and covers(s["t0"],s["t1"],3)]
print("spans>1h spanning local 03:00:",len(ovn),round(sum(s["gap"] for s in ovn)/3600,2),"h")
ov2=[s for s in spans if s["gap"]>3*3600]
print("spans>3h:",len(ov2),round(sum(s["gap"] for s in ov2)/3600,2),"h; all classes")
for s in ovn: print("  ovn",s["cls"],round(s["gap"]/60),lh(s["t0"]).strftime("%m-%d %H:%M"),"->",lh(s["t1"]).strftime("%H:%M"),s["sess"][:6])
