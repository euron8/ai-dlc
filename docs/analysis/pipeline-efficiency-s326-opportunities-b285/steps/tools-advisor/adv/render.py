import json,re,datetime as dt
def T(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
ED=[(T(l.split("\t")[1]),int(l.split("\t")[0])) for l in open("/private/tmp/claude-501/s/585330788598/scratchpad/out/edges.tsv") if l[0].isdigit()]
def sp(t):
    x=T(t)
    for e,n in ED:
        if x<e: return n
S=json.load(open("dossiers.json"))
ok=[r for r in S if "adv" in r]
print(len(ok))
meta=[]
chunks=[[],[],[]]
for k,r in enumerate(ok):
    pre=r["pre"]
    says=[l for l in pre if l.startswith(("SAY","THINK"))][-3:]
    tools=[l for l in pre if not l.startswith(("SAY","THINK"))]
    t=re.sub(r"^advisor-mcp consulted \(model \w+, session transcript\) \| ","",r["adv"]["text"] or "")
    out=[f"### R-{k:02d} s{sp(r['cts'])} {r['sess'][:8]}#{r['n']} compact@{r['cts'][5:19]} advisor_ln={r['adv']['ln']} secs={r['adv']['secs']} pop={r['pop']} denied_before={r['denied']}"]
    for l in says: out.append("  LEAD-BEFORE: "+l[:500])
    out.append("  TOOLS-BEFORE(%d): "%len(tools)+" | ".join(x[:70] for x in tools[:8])[:600])
    out.append("  ADVICE: "+re.sub(r"\s+"," ",t)[:2200])
    for l in r["post"]:
        out.append("  AFTER: "+l[:300])
    chunks[k%3].append("\n".join(out))
    meta.append(dict(k=k,sess=r["sess"],ln=r["adv"]["ln"],sprint=sp(r["cts"]),secs=r["adv"]["secs"]))
for i,c in enumerate(chunks):
    open(f"dossier_part{i+1}.txt","w").write("\n\n".join(c)+"\n"); print(i+1,len(c),sum(len(x) for x in c))
json.dump(meta,open("rmeta.json","w"))
