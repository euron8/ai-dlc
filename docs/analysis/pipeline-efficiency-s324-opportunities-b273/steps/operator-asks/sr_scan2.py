import glob, json, os, re, collections, datetime as dt
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
W0,W1="2026-11-20T04:17:36Z","2026-11-29T22:00:00Z"
toks=["standing-rulings","operator-standing-rulings","Standing ruling proposal","matches SR-","DP-324","DECISION PENDING","not SR-","Pending decision:"]
c=collections.Counter(); first={}
for p in glob.glob(ROOT+"/*.jsonl")+glob.glob(ROOT+"/*/subagents/*.jsonl"):
    if os.path.getmtime(p) < dt.datetime(2026,11,20).timestamp(): continue
    sub="sub" if "/subagents/" in p else "lead"
    for l in open(p,errors="replace"):
        try: t=json.loads(l).get("timestamp")
        except: continue
        if not t or t<W0 or t>W1: continue
        for k in toks:
            if k in l:
                c[(k,sub,json.loads(l).get("type"))]+=1; first.setdefault(k,(t,os.path.basename(p)[:8]))
for k,v in sorted(c.items()): print(k,v)
print(first)
