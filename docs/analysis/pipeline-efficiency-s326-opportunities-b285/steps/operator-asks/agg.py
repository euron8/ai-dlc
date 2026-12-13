import json,collections
R=[json.loads(l) for l in open("ex/oplog.jsonl")]
C=collections.defaultdict(lambda:[0,0.0])
for r in R:
    c=C[(r["sprint"],r["cls"])]; c[0]+=1; c[1]+=r["gap"]
for k in sorted(C): print(k, C[k][0], round(C[k][1]/3600,2))
for s in (325,326):
    rs=sorted([r for r in R if r["sprint"]==s],key=lambda r:-r["gap"])
    print("s",s,"total",round(sum(r["gap"] for r in rs)/3600,2),"n",len(rs))
    tot=sum(r["gap"] for r in rs)
    for n in (5,10,15,20): print(" top",n,round(sum(r["gap"] for r in rs[:n])/3600,2))
    print(" >1h:",sum(1 for r in rs if r["gap"]>3600), round(sum(r["gap"] for r in rs if r["gap"]>3600)/3600,2))
    for r in rs[:25]: print(" ",r["iso"][:16],r["sess"][:8],r["cls"],r["step"],round(r["gap"]/60,1),"min")
