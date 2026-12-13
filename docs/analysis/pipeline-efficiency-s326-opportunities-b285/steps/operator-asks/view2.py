import json,re
R=[json.loads(l) for l in open("asks.jsonl")]
A=[r for r in R if r["kind"]=="ask"]
def ansparts(a):
    return re.findall(r'"="(.*?)"(?=,\s*"|\.\s*You|$)',a.replace("\n"," "))
for i,r in enumerate(A,1):
    if i<=15: continue
    print(f"#{i} s{r['sprint']} {r['start'][5:16]} {r['sess'][:6]} {r['step']} {r['wait']/60:.1f}m e{int(r['err'])}")
    for q in r["qs"]:
        qt=(q.get("question") or "").replace("\n"," ")
        ub="UNB" if "UNBADGED:" in qt else ""
        rec=[o["label"][:40] for o in q.get("options",[]) if o.get("label","").endswith("(Recommended)")]
        print("  Q:",ub,(q.get("header") or "")[:25],"|",qt[:230])
        print("   O:"," // ".join((o.get("label") or "")[:45] for o in q.get("options",[])))
    ap=ansparts(r["ans"])
    print("  A:",(" || ".join(x[:170] for x in ap)) if ap else r["ans"][:300].replace("\n"," "))
