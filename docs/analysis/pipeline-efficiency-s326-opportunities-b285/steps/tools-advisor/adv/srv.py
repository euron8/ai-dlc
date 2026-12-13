"""Server-side advisor tool (name 'advisor', server_tool_use) in lead and subagent transcripts, s325/s326 window.
Per call: ts_use, ts_result (advisor_tool_result), advisor_message iteration tokens (measured) and model. Dedup by message id."""
import glob,os,json,collections,datetime as dt
def T(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
ED=[(T(l.split("\t")[1]),int(l.split("\t")[0])) for l in open("/private/tmp/claude-501/s/585330788598/scratchpad/out/edges.tsv") if l[0].isdigit()]
def sp(t):
    x=T(t)
    for e,n in ED:
        if x<e: return n
SPW={}
for l in open("/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl"):
    x=json.loads(l); SPW[x["unit"]]=x
R=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
rows=[]; files=0
for p in glob.glob(R+"*.jsonl")+glob.glob(R+"*/subagents/*.jsonl"):
    kind="sub" if "/subagents/" in p else "lead"; base=os.path.basename(p)[:-6]
    uses={}; ress={}; usage={}; model={}
    for l in open(p,errors="replace"):
        if "advisor" not in l: continue
        try: r=json.loads(l)
        except: continue
        t=r.get("timestamp","")
        if not("2026-11-29T22:01:02"<=t[:19]<="2026-12-12T19:46:46"): continue
        m=r.get("message") or {}
        if not isinstance(m,dict): continue
        c=m.get("content")
        if not isinstance(c,list): continue
        for b in c:
            if not isinstance(b,dict): continue
            if b.get("type")=="server_tool_use" and b.get("name")=="advisor": uses[b["id"]]=(t,m.get("id"))
            elif b.get("type")=="advisor_tool_result":
                ress[b["tool_use_id"]]=(t,(b.get("content") or {}).get("type"), len(json.dumps(b.get("content"))))
        if m.get("id") and (m.get("usage") or {}).get("iterations"): usage[m["id"]]=m["usage"]; model[m["id"]]=m.get("model")
    for uid,(t,mid) in uses.items():
        u=usage.get(mid) or {}
        it=[i for i in u.get("iterations",[]) if i.get("type")=="advisor_message"]
        ai=it[0] if it else {}
        rs=ress.get(uid)
        rows.append(dict(kind=kind,unit=base,role=(SPW.get(base) or {}).get("role","lead") if kind=="sub" else "lead",sprint=sp(t),ts=t,secs=(T(rs[0])-T(t)) if rs else None,rtype=rs[1] if rs else None,
            host=model.get(mid),ain=ai.get("input_tokens"),aout=ai.get("output_tokens"),acr=ai.get("cache_read_input_tokens"),acw=ai.get("cache_creation_input_tokens"),amodel=ai.get("model"),ctxuse=(u.get("input_tokens") or 0)+(u.get("cache_read_input_tokens") or 0)+(u.get("cache_creation_input_tokens") or 0)))
json.dump(rows,open("srv.json","w"))
print(len(rows))
for S in (325,326):
  for kind in("lead","sub"):
    g=[r for r in rows if r["sprint"]==S and r["kind"]==kind]
    if not g: print(S,kind,0); continue
    meas=[r for r in g if r["ain"] is not None]
    cost=sum((r["ain"] or 0)/1e6*4+(r["aout"] or 0)/1e6*20+(r["acr"] or 0)/1e6*0.2+(r["acw"] or 0)/1e6*5 for r in meas)
    secs=[r["secs"] for r in g if r["secs"] is not None]
    print(f"s{S} {kind}: calls {len(g)} with usage {len(meas)}; redacted {sum(1 for r in g if r['rtype']=='advisor_redacted_result')}; advisor in {sum(r['ain'] or 0 for r in meas)/1e6:.2f}M out {sum(r['aout'] or 0 for r in meas)/1e6:.2f}M cr {sum(r['acr'] or 0 for r in meas)/1e6:.2f}M; measured advisor USD (opus list, cw 5m) {cost:.0f}; secs total {sum(secs):.0f} = {sum(secs)/3600:.2f} h median {sorted(secs)[len(secs)//2] if secs else 0:.0f}")
    print("    models",collections.Counter(r["host"] for r in g).most_common(4),"advisor models",collections.Counter(r["amodel"] for r in g).most_common(3))
