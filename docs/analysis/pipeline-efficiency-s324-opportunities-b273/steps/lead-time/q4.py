import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, datetime as dt
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
def T(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
# denial heads for any tool, per sprint
for sp in (323,324):
    h=collections.Counter(); hn=collections.Counter()
    for m,c in calls.items():
        if c["s"]!=sp: continue
        for b in c["b"]:
            if b[0]!="tu": continue
            r=res.get(b[2])
            if r and r["err"]:
                key=re.sub(r"[0-9]+","N",r["head"][:70]); h[(b[1],key)]+=1
    print("== s%d error heads"%sp, sum(h.values()))
    for k,v in h.most_common(22): print("  ",v,k)
