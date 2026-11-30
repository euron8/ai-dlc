import json, glob, os, datetime as dt, collections
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def ts(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
W0=ts("2026-11-20T04:17:36Z"); W1=ts("2026-11-29T22:00:00Z")
H="/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-asks.hxydSK"
def times(p):
    out=[]
    for l in open(p,errors="replace"):
        i=l.find('"timestamp":"')
        if i<0: continue
        t=l[i+13:i+37].split('"')[0]
        try: x=ts(t)
        except: continue
        if W0<=x<=W1: out.append(x)
    return sorted(out)
def ivals(tt,gap=300):
    iv=[]
    for x in tt:
        if iv and x-iv[-1][1]<=gap: iv[-1][1]=x
        else: iv.append([x,x])
    return iv
lead={}; sub={}
for p in glob.glob(ROOT+"/*.jsonl"):
    if os.path.getmtime(p)<W0: continue
    tt=times(p)
    if tt: lead[os.path.basename(p)[:6]]=(ivals(tt),os.path.basename(p)[:-6])
subiv=[]
for p in glob.glob(ROOT+"/*/subagents/*.jsonl"):
    if os.path.getmtime(p)<W0: continue
    subiv+=ivals(times(p))
def overlap(iv,a,b):
    return sum(max(0,min(y,b)-max(x,a)) for x,y in iv)
def union(ivs):
    ivs=sorted(ivs); out=[]
    for x,y in ivs:
        if out and x<=out[-1][1]: out[-1][1]=max(out[-1][1],y)
        else: out.append([x,y])
    return out
SU=union([list(x) for x in subiv])
spans=json.load(open(H+"/spans324.json"))
res=[]
for s in spans:
    a,b=s["t0"],s["t1"]
    me=s["sess"][:6]
    other=[k for k,(iv,_) in lead.items() if k!=me and overlap(iv,a,b)>0]
    oth_min=sum(overlap(iv,a,b) for k,(iv,_) in lead.items() if k!=me)/60
    sub_min=overlap(SU,a,b)/60
    res.append(dict(cls=s["cls"],sess=me,gap=s["gap"]/60,n_other_leads=len(other),other_lead_min=oth_min,any_sub_min=sub_min))
json.dump(res,open(H+"/cross.json","w"))
asks=[r for r in res if r["cls"]=="ask"]
tot=sum(r["gap"] for r in asks)
print("asks",len(asks),"min",round(tot))
print("ask minutes with ANY subagent anywhere in graph active (union):",round(sum(r["any_sub_min"] for r in asks)),"of",round(tot),"=",round(100*sum(r["any_sub_min"] for r in asks)/tot,1),"%")
print("ask minutes covered by another lead session being active:",round(sum(r["other_lead_min"] for r in asks)))
print("asks with another lead active >=10 min:",sum(1 for r in asks if r["other_lead_min"]>=10),"minutes of those asks",round(sum(r["gap"] for r in asks if r["other_lead_min"]>=10)))
long=[r for r in asks if r["gap"]>60]
print("asks >60 min:",len(long),"each (gap,otherlead_min,any_sub_min):")
for r in sorted(long,key=lambda r:-r["gap"]): print("  ",round(r["gap"]),round(r["other_lead_min"]),round(r["any_sub_min"]),r["sess"])
