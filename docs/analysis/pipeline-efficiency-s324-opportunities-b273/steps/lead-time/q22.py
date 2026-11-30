import json,collections,re
A=collections.defaultdict(lambda:[0,0])
for l in open("x/rec.jsonl"):
    e=json.loads(l)
    if e.get("ty")=="user" and (e.get("tx") or "").startswith("Base directory for this"):
        k=(e["s"],re.sub(r"\s+"," ",e["tx"])[:90]); A[k][0]+=1; A[k][1]+=e.get("sz",0)
for k,v in sorted(A.items(), key=lambda kv:(kv[0][0] or 0,-kv[1][1])):
    if k[0] in (323,324): print(k[0],v[0],"x avg %.0f KB"%(v[1]/v[0]/1000),k[1])
