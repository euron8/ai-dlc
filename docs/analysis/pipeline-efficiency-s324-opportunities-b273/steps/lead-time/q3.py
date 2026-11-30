import sys,os,re; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections, datetime as dt
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
n=0; byu=collections.Counter(); first=None; last=None; ex=[]
for m,c in calls.items():
    for b in c["b"]:
        if b[0]=="tu" and b[1]=="Yield":
            byu[c["u"][:8]]+=1; n+=1
            first=min(first or c["t0"],c["t0"]); last=max(last or c["t0"],c["t0"])
            if len(ex)<5: ex.append((b[3][:200], (res.get(b[2]) or {}).get("head"), c["step"], c["s"]))
print(n, dict(byu), dt.datetime.fromtimestamp(first,dt.UTC), dt.datetime.fromtimestamp(last,dt.UTC))
for e in ex: print(e)
# next-call latency after a Yield: result bytes
sz=[ (res[b[2]]["b"]) for m,c in calls.items() for b in c["b"] if b[0]=="tu" and b[1]=="Yield" and b[2] in res]
print("Yield result bytes sum",sum(sz),"n",len(sz))
