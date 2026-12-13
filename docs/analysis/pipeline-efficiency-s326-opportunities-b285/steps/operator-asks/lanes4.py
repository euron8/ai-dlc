import pickle,json,bisect,datetime as dt
def ts(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
U=pickle.load(open("lanes.pkl","rb"))
A=[json.loads(l) for l in open("asks.jsonl")]; A=[r for r in A if r["kind"]=="ask" and not r["err"]]
def cover(Ls,a,b):
    B=set()
    for L in Ls:
        i=bisect.bisect_left(L,a)
        while i<len(L) and L[i]<=b: B.add(int((L[i]-a)//60)); i+=1
    return len(B)
import collections
C=collections.Counter(); S=collections.defaultdict(float)
for r in A:
    a,b=ts(r["start"]),ts(r["end"]); w=(b-a)/60
    own=[v[3] for v in U.values() if v[1].startswith(r["sess"]) and v[0]=="sub"]
    oth=[v[3] for v in U.values() if not v[1].startswith(r["sess"])]
    co=cover(own,a,b); cx=cover(oth,a,b)
    C[(r["sprint"],"asks")]+=1; S[(r["sprint"],"wait_min")]+=w
    if co>0: C[(r["sprint"],"own-sub active in span")]+=1
    S[(r["sprint"],"own-sub active min")]+=min(co,w)
    if cx>0: C[(r["sprint"],"other-session active in span")]+=1
    S[(r["sprint"],"other-session active min")]+=min(cx,w)
for k in sorted(C): print(k,C[k])
for k in sorted(S): print(k,round(S[k],1))
