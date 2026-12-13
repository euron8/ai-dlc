import json,glob,os,datetime as dt
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
def ts(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
def iso(x): return dt.datetime.fromtimestamp(x,dt.timezone.utc).strftime("%m-%dT%H:%M:%S")
OP=[json.loads(l) for l in open("ex/oplog.jsonl")]
sel=[o for o in OP if o["sprint"] in (325,326) and o["cls"] in("human","pause") and o["gap"]>=900]
sel.sort(key=lambda o:o["t0"])
def txt(c):
    if isinstance(c,str): return c
    if isinstance(c,list): return " ".join(x.get("text","") for x in c if isinstance(x,dict) and x.get("type")=="text")
    return ""
for o in sel:
    p=ROOT+"/"+o["unit"]+".jsonl"
    prev=None; nxt=None; lastas=None
    for l in open(p,errors="replace"):
        try:r=json.loads(l)
        except: continue
        t=r.get("timestamp")
        if not t: continue
        tt=ts(t)
        if tt<=o["t0"]+0.01 and r.get("type")=="assistant":
            c=(r.get("message") or {}).get("content")
            tx=txt(c)
            if tx.strip(): lastas=tx
        if abs(tt-o["t1"])<0.01 and nxt is None:
            m=r.get("message") or {}
            nxt=txt(m.get("content")) if r.get("type")=="user" else json.dumps(r.get("attachment") or {})[:600]
    print("=== s%d %s %s sess=%s step=%s gap=%.1f min  t0=%s t1=%s"%(o["sprint"],o["cls"],o["iso"][:16],o["sess"][:6],o["step"],o["gap"]/60,iso(o["t0"]),iso(o["t1"])))
    print("  LAST-AS:",(lastas or "")[-500:].replace("\n"," "))
    print("  HUMAN:",(nxt or "")[:350].replace("\n"," "))
