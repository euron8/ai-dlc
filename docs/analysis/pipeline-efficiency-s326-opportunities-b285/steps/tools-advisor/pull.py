import json,collections,re
R=[json.loads(l) for l in open("calls.jsonl")]
P=[r for r in R if r["sprint"]==325 and r["kind"]=="lead" and r["tool"]=="Bash" and "pull.sh" in r["cmd"]]
print(len(P),"bg",sum(1 for r in P if r["bg"]))
c=collections.Counter(re.sub(r"[0-9a-f]{7,}|\d+","N",r["cmd"])[:150] for r in P)
for k,v in c.most_common(6): print(v,k)
for r in P[:3]: print(r["cmd"][:300].replace("\n"," | "),"->",r["head"][:200].replace("\n"," "))
