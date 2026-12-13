import json
R=[json.loads(l) for l in open("asks.jsonl")]
A=[r for r in R if r["kind"]=="ask"]
for i,r in enumerate(A,1):
    print(f"#{i} s{r['sprint']} {r['start'][5:16]} {r['sess'][:6]} {r['step']} wait={r['wait']/60:.1f}m err={int(r['err'])}")
    for q in r["qs"]:
        print("  Q:",(q.get("header") or "")[:30],"|",(q.get("question") or "")[:420].replace("\n"," "))
        print("  O:"," // ".join((o.get("label") or "")[:70] for o in q.get("options",[])))
    print("  A:",r["ans"][:350].replace("\n"," "))
