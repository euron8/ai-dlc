import json
M=json.load(open("mech.json"))
A=[json.loads(l) for l in open("asks.jsonl")]; A=[r for r in A if r["kind"]=="ask"]
import collections
C=collections.defaultdict(lambda:[0,0.0])
for o,r in zip(M,A):
    if o["err"]: k="denied (not asked)"
    else:
        rc=[any(x.get("label","").lower().endswith("(recommended)") for x in q.get("options",[])) for q in r["qs"]]
        k="all questions badged" if all(rc) else ("some badged" if any(rc) else "no question badged (all UNBADGED)")
    C[(o["sprint"],k)][0]+=1; C[(o["sprint"],k)][1]+=o["wait"]/60
for k in sorted(C): print(k,C[k][0],round(C[k][1],1),"min")
