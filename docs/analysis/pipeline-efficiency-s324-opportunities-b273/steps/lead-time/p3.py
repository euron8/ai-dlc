import json,glob,os,re,sys
R=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
for pre in sys.argv[1:]:
    p=glob.glob(R+pre+"*.jsonl")[0]
    prev=None
    for i,l in enumerate(open(p,errors="replace")):
        try: r=json.loads(l)
        except Exception: continue
        s=l
        if r.get("type")=="assistant":
            m=(r.get("message") or {}).get("model")
            if m!=prev:
                print(pre[:8],i,r.get("timestamp"),"model",prev,"->",m); prev=m
        if re.search(r"/model|set model|model(Name)?\"?: ?\"(deepseek|qwen)|Set model to|switch.{0,20}model|local-command-stdout",s[:4000]) and r.get("type")!="assistant":
            c=json.dumps(r.get("message") or r.get("content") or r)[:300]
            if "model" in c.lower(): print("   ",i,r.get("timestamp"),r.get("type"),c)
