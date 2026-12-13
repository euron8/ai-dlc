import pickle,json,datetime as dt
def ts(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
U=pickle.load(open("lanes.pkl","rb"))
R=[json.loads(l) for l in open("asks.jsonl")]
A=[r for r in R if r["kind"]=="ask"]
import bisect
def cover(rec_lists,a,b):
    B=set()
    for L in rec_lists:
        i=bisect.bisect_left(L,a); 
        while i<len(L) and L[i]<=b:
            B.add(int((L[i]-a)//60)); i+=1
    return len(B)
res=[]
for n,r in enumerate(A,1):
    a=ts(r["start"]); b=ts(r["end"]); w=(b-a)/60
    if w<20: continue
    own=[v[3] for v in U.values() if v[1].startswith(r["sess"]) and v[0]=="sub"]
    holder=[v[3] for v in U.values() if v[1].startswith(r["sess"]) and v[0]=="lead"]
    other=[v[3] for v in U.values() if not v[1].startswith(r["sess"])]
    oth_units=sum(1 for L in other if cover([L],a,b)>0)
    res.append((n,r["sprint"],r["start"][5:16],round(w,1),cover(holder,a,b),cover(own,a,b),cover(other,a,b),oth_units))
print("n sprint start wait_min holder_min own-sub_min otherSession_min otherUnits")
for x in res: print(*x)
# control: a window with known activity: 1h after ask 1 start
a=ts(A[3]["start"]); print("control active window, any-unit minutes in 60min after s325 ask4:",cover([v[3] for v in U.values()],a,a+3600))
