import json
T=json.load(open("table.json"))
T2=sorted(T,key=lambda r:-r[4])
for s in (325,326):
    t=[r for r in T if r[1]==s]; tot=sum(r[4] for r in t)
    tt=sorted(t,key=lambda r:-r[4])
    print("s",s,"asks",len(t),"total min",round(tot,1),"n>=60:",sum(r[4]>=60 for r in t),round(sum(r[4] for r in t if r[4]>=60),1),"top5",round(sum(r[4] for r in tt[:5]),1),"top10",round(sum(r[4] for r in tt[:10]),1))
    for r in tt[:12]: print("  ",r)
# recommendation-capable: rec marked classes
for s in (325,326):
    t=[r for r in T if r[1]==s]
    y=sum(r[4] for r in t if r[7]=="Y"); print(s,"waits on asks that marked a rec and took it/ or repeat:",round(y,1),"min",round(y/60,2),"h of",round(sum(r[4] for r in t)/60,2))
