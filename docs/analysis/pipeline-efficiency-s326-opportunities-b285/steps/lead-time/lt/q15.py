import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, statistics as S
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
def model_at(u,ci):
    o=order[u]
    for i in range(min(ci,len(o))-1,-1,-1):
        mm=calls[o[i]]["model"]
        if mm and not mm.startswith("<"): return mm
    return None
for sp in (323,324):
    g=collections.defaultdict(list)
    for c in comps:
        if c.get("cs") or c["s"]!=sp: continue
        mdl=model_at(c["u"],c["ci"])
        g[mdl].append(c)
    ncalls=collections.Counter(c["model"] for c in calls.values() if c["s"]==sp)
    for mdl,l in g.items():
        pre=[c["preTokens"] for c in l if c.get("preTokens")]
        gaps=[]
        by=collections.defaultdict(list)
        for c in l: by[c["u"]].append(c["f"])
        for u,fs in by.items():
            fs.sort(); gaps+=[(b-a)/60 for a,b in zip(fs,fs[1:])]
        print("s%d %-12s compactions %3d preTokens median %6d post median %6d | calls %5d | calls/compaction %.0f | median gap min %.1f"%(sp,mdl,len(l),S.median(pre),S.median([c["postTokens"] for c in l if c.get("postTokens")]),ncalls[mdl],ncalls[mdl]/len(l),S.median(gaps) if gaps else -1))
