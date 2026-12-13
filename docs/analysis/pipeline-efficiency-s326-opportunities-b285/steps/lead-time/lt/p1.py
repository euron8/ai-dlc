import sys,os; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, statistics as S
from lib import grp
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
SPS=(323,324,325,326)
t=collections.defaultdict(lambda:[0.0,0.0,0.0,0.0]) # act gap model tool per mid
for u,s,st,d,cls,mid,sk,ty,det in ivs:
    if mid is None: continue
    x=t[mid]
    if d<=300:
        x[0]+=d
        if sk=="model": x[2]+=d
        elif sk.startswith("tool:"): x[3]+=d
    else: x[1]+=d
# overall per sprint
print("== per sprint: calls, model h, tool h, compactions, median gap min, per story n/a")
cs=collections.defaultdict(list)
for c in comps:
    if c.get("cs"): continue
    cs[c["s"]].append(c)
for sp in SPS:
    cl=[c for c in calls.values() if c["s"]==sp]
    mh=sum(t[m][2] for m,c in calls.items() if c["s"]==sp)/3600
    th=sum(t[m][3] for m,c in calls.items() if c["s"]==sp)/3600
    ah=sum(t[m][0] for m,c in calls.items() if c["s"]==sp)/3600
    ncs=len(cs[sp])
    # gaps per unit
    by=collections.defaultdict(list)
    for c in cs[sp]: by[c["u"]].append(c["f"])
    gaps=[]
    for u,fs in by.items():
        fs.sort(); gaps+= [(b-a)/60 for a,b in zip(fs,fs[1:])]
    pre=[c.get("preTokens") for c in cs[sp] if c.get("preTokens")]
    mods=collections.Counter(c["model"] for c in cl)
    print(sp,"calls",len(cl),"active h %.1f model %.1f tool %.1f"%(ah,mh,th),"compactions",ncs,"med gap min %.1f"%(S.median(gaps) if gaps else 0),"preTokens med",int(S.median(pre)) if pre else None, dict(mods))
# per step group
print("== per step (grp base step)")
def sb(st): return st.split("[")[0]
for sp in (323,324,325,326):
    agg=collections.defaultdict(lambda:[0,0.0,0.0,0.0,0,0])
    for m,c in calls.items():
        if c["s"]!=sp: continue
        k=sb(c["step"]); a=agg[k]; a[0]+=1; a[1]+=t[m][2]; a[2]+=t[m][3]; a[3]+=t[m][0]; a[5]+=c["uu"][3]
    for c in cs[sp]:
        agg[sb(c["st"])][4]+=1
    print("-- s%d"%sp)
    for k,a in sorted(agg.items(), key=lambda kv:-kv[1][0]):
        print("  %-30s calls %5d model %.2fh tool %.2fh active %.2fh comp %3d out %.2fMtok"%(k,a[0],a[1]/3600,a[2]/3600,a[3]/3600,a[4],a[5]/1e6))
# step-wise median gap between compactions
for sp in (323,324,325,326):
    byst=collections.defaultdict(list)
    for u in set(c["u"] for c in cs[sp]):
        l=sorted([c for c in cs[sp] if c["u"]==u], key=lambda c:c["f"])
        for a,b in zip(l,l[1:]): byst[sb(b["st"])].append((b["f"]-a["f"])/60)
    print("-- median gap min by step s%d"%sp, {k:(len(v),round(S.median(v),1)) for k,v in byst.items()})
# model speed
print("== s per 1k out tokens by model and context band")
def band(c):
    ctx=c["uu"][0]+c["uu"][1]+c["uu"][2]
    return "<80k" if ctx<80000 else "80-120k" if ctx<120000 else "120-160k" if ctx<160000 else "160-200k" if ctx<200000 else ">200k"
for sp in (323,324,325,326):
    g=collections.defaultdict(lambda:[0,0.0,0,[]])
    for m,c in calls.items():
        if c["s"]!=sp or t[m][2]<=0: continue
        for k in ((c["model"],),(c["model"],band(c)),("ALL",),("ALL",band(c))):
            a=g[k]; a[0]+=1; a[1]+=t[m][2]; a[2]+=c["uu"][3]; a[3].append(t[m][2])
    print("-- s%d"%sp)
    for k,a in sorted(g.items(), key=lambda kv:str(kv[0])):
        print("  %-40s n %5d model h %.2f out %.2fM s/1k out %.2f median call %.1fs"%(k,a[0],a[1]/3600,a[2]/1e6,a[1]/max(a[2],1)*1000,S.median(a[3])))
