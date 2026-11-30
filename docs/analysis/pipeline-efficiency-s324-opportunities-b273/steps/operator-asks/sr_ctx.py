import glob, json, os, re
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
W0,W1="2026-11-20T04:17:36Z","2026-11-29T22:00:00Z"
for p in glob.glob(ROOT+"/*.jsonl")+glob.glob(ROOT+"/*/subagents/*.jsonl"):
    sub="sub" if "/subagents/" in p else "lead"
    for l in open(p,errors="replace"):
        try: r=json.loads(l)
        except: continue
        t=r.get("timestamp")
        if not t or t<W0 or t>W1: continue
        if r.get("type") in ("assistant",) and ("standing-rulings" in l or "DECISION PENDING" in l):
            m=re.search(r".{160}(standing-rulings|DECISION PENDING).{240}",l)
            print(t,sub,os.path.basename(p)[:6],r.get("type"),(m.group(0) if m else "")[:420].replace("\\n"," "))
