import json,collections
R=[json.loads(l) for l in open("calls.jsonl")]
for S in (325,326):
    Y=[r for r in R if r["sprint"]==S and r["kind"]=="lead" and r["tool"]=="Yield"]
    print("s",S,"Yield n",len(Y),"total s",round(sum(r["lat"] for r in Y)))
    for r in sorted(Y,key=lambda r:-r["lat"])[:8]:
        print(round(r["lat"]),r["ts"][:19],r["cmd"][:100].replace("\n"," "),"|",r["head"][:160].replace("\n"," "))
