import json,collections
R=[json.loads(l) for l in open("asks.jsonl")]
A=[r for r in R if r["kind"]=="ask"]
for s in (325,326):
    a=[r for r in A if r["sprint"]==s]; print(s,len(a),sum(len(r["qs"]) for r in a),round(sum(r["wait"] for r in a)/3600,2),"err",sum(r["err"] for r in a))
P=[r for r in R if r["kind"]=="prompt"]
for s in (325,326):
    a=[r for r in P if r["sprint"]==s]; print("prompt",s,len(a),round(sum(r["wait"] for r in a)/3600,2))
