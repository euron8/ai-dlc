import json,re
R=[json.loads(l) for l in open("asks.jsonl")]
A=[r for r in R if r["kind"]=="ask"]
nq=0;unb=0;rec=0;both=0;neither=0
for r in A:
    if r["err"]: continue
    for q in r["qs"]:
        qt=q.get("question") or ""; opts=q.get("options",[])
        u="UNBADGED:" in qt; rc=any(o.get("label","").endswith("(Recommended)") for o in opts)
        nq+=1; unb+=u; rec+=rc; both+=(u and rc)
print("questions reaching operator",nq,"UNBADGED",unb,"with Recommended",rec,"both",both)
bad=0
for r in A:
    t=" ".join((q.get("question") or "") for q in r["qs"])
    if re.search(r"propos(e|al).*standing|standing ruling|SR-\d|\[STANDING",t): bad+=1; print("SR mention in ask",r["start"],t[:120])
print("asks with standing-ruling proposal/escape text:",bad)
# positive control: asks carrying 'Recommended' text
print("control asks with Recommended in any option:",sum(1 for r in A if any(o.get("label","").endswith("(Recommended)") for q in r["qs"] for o in q.get("options",[]))))
