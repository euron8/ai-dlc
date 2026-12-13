import pickle,json,bisect
U=pickle.load(open("lanes.pkl","rb"))
OP=[json.loads(l) for l in open("ex/oplog.jsonl")]
def cover(Ls,a,b):
    B=set()
    for L in Ls:
        i=bisect.bisect_left(L,a)
        while i<len(L) and L[i]<=b: B.add(int((L[i]-a)//60)); i+=1
    return len(B)
# merge pause span pieces: consecutive pause records same unit
sel=[o for o in OP if o["sprint"] in(325,326) and o["cls"] in("human","pause") and o["gap"]>=1800]
sel.sort(key=lambda o:o["t0"])
for o in sel:
    a,b=o["t0"],o["t1"]
    own=[v[3] for v in U.values() if v[1].startswith(o["sess"][:8]) and v[0]=="sub"]
    oth=[v[3] for v in U.values() if not v[1].startswith(o["sess"][:8])]
    print(o["sprint"],o["cls"],o["iso"][5:16],o["sess"][:6],o["step"],round(o["gap"]/60,1),"own-sub min",cover(own,a,b),"other-session min",cover(oth,a,b))
