import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, statistics as S, bisect
from fam import path_family
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
cs=collections.defaultdict(list)
for c in comps:
    if c.get("cs"): continue
    cs[(c["u"],c["s"])].append(c)
cidx=collections.defaultdict(list)
for c in comps:
    if c.get("cs"): continue
    cidx[c["u"]].append(c["ci"])
for u in cidx: cidx[u].sort()
for sp in (321,322,323,324):
    L=[c for c in comps if not c.get("cs") and c["s"]==sp]
    pre=[c["preTokens"] for c in L if c.get("preTokens")]; post=[c["postTokens"] for c in L if c.get("postTokens")]; dur=[c["durationMs"]/1000 for c in L if c.get("durationMs") is not None]
    print("s%d compactions %d preTokens median %d p10 %d p90 %d | postTokens median %d | summarizer s median %.1f (n>5s %d)"%(sp,len(L),S.median(pre),sorted(pre)[len(pre)//10],sorted(pre)[9*len(pre)//10],S.median(post),S.median(dur),sum(1 for d in dur if d>5)))
# fill per cycle
def cyc(u,ci): return bisect.bisect_right(cidx.get(u,[]),ci)
for sp in (323,324):
    cycles=set(); agg=collections.Counter(); cnt=collections.Counter()
    for (u,s,ci,kind,name,summ,sz) in flows:
        if s!=sp: continue
        k=cyc(u,ci); cycles.add((u,k))
        if kind=="res":
            key="res:"+name
            if name=="Read":
                p=summ.split(" |")[0]; fam=path_family(p)
                if fam=="step-file": key="res:Read step-file "+os.path.basename(p)
                else: key="res:Read "+fam
            elif name and name.endswith("ctx_execute"): key="res:ctx_execute"
            elif name and "ctx_search" in name: key="res:ctx_search"
        elif kind=="att": key="att:"+name
        else: key="utext:"+("agent-notification" if name.startswith("Another Claude") else "stop-hook" if name.startswith("Stop hook") else "other")
        agg[key]+=sz or 0; cnt[key]+=1
    n=len(cycles)
    print("== s%d context fill per (unit,cycle) n=%d  total KB/cycle %.0f"%(sp,n,sum(agg.values())/n/1000))
    for k,v in agg.most_common(24): print("   %-52s %7.1f KB/cycle  (%d items, %.1f/cycle)"%(k[:52],v/n/1000,cnt[k],cnt[k]/n))
    # by tool agg
    bt=collections.Counter()
    for k,v in agg.items(): bt[k.split(" ")[0] if k.startswith("res:Read") else k]+=v
    print("   -- Read step-file total %.1f KB/cycle; Read all %.1f"%(sum(v for k,v in agg.items() if k.startswith("res:Read step-file"))/n/1000, sum(v for k,v in agg.items() if k.startswith("res:Read"))/n/1000))
