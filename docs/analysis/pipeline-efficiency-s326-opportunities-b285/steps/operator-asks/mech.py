import json,re,datetime as dt
def ts(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
R=[json.loads(l) for l in open("asks.jsonl")]
A=[r for r in R if r["kind"]=="ask"]
OP=[json.loads(l) for l in open("ex/oplog.jsonl")]
def ansparts(a):
    return re.findall(r'"="(.*?)"(?=,\s*"|\.\s*You|$)',a.replace("\n"," "))
out=[]
for i,r in enumerate(A,1):
    st=ts(r["start"]); en=ts(r["end"])
    # oplog records of this session inside the span
    sp=[o for o in OP if o["sess"]==r["sess"] or o["sess"].startswith(r["sess"])]
    sp=[o for o in sp if o["cls"]=="ask" and st-2<=o["t0"] and o["t1"]<=en+2]
    step=sp[0]["step"] if sp else "?"
    opw=sum(o["gap"] for o in sp)
    ap=ansparts(r["ans"]); qs=r["qs"]
    per=[]
    for j,q in enumerate(qs):
        opts=[o.get("label","") for o in q.get("options",[])]
        rec=[o for o in opts if o.endswith("(Recommended)")]
        unb="UNBADGED:" in (q.get("question") or "")
        a=ap[j] if j<len(ap) else None
        took=None
        if a is not None:
            m=[o for o in opts if a.strip()==o.strip()]
            took = ("rec" if m and m[0].endswith("(Recommended)") else ("nonrec" if m else "other"))
        per.append(dict(rec=bool(rec),unb=unb,took=took))
    out.append(dict(n=i,sprint=r["sprint"],start=r["start"],sess=r["sess"][:6],step=step,wait=r["wait"],opw=opw,err=r["err"],per=per,nq=len(qs)))
json.dump(out,open("mech.json","w"))
for o in out:
    print(o["n"],o["sprint"],o["start"][5:16],o["sess"],o["step"],round(o["wait"]/60,1),round(o["opw"]/60,1),int(o["err"]),"".join(("R" if p["rec"] else ("U" if p["unb"] else "-"))+(":"+(p["took"] or "?")[:3]) + " " for p in o["per"]))
