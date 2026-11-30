import json,glob,os,sys
R=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
pre,a,b=sys.argv[1:4]
p=glob.glob(R+pre+"*.jsonl")[0]
for i,l in enumerate(open(p,errors="replace")):
    try: r=json.loads(l)
    except Exception: continue
    t=r.get("timestamp") or ""
    if not (a<=t<=b) or r.get("type")!="user": continue
    c=(r.get("message") or {}).get("content")
    if isinstance(c,str) and not c.startswith("<"): print(i,t,c[:260].replace("\n"," "))
    elif isinstance(c,str) and "command-name" in c: print(i,t,c[:200].replace("\n"," "))
