import glob,json,os
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
p=glob.glob(ROOT+"/*/subagents/agent-a3b3*.jsonl")[0]
for l in open(p,errors="replace"):
    if "did not check" in l:
        r=json.loads(l)
        for x in (r.get("message") or {}).get("content") or []:
            if isinstance(x,dict) and x.get("type")=="tool_result":
                c=x.get("content"); c=c if isinstance(c,str) else json.dumps(c)
                i=c.find("did not check"); print(r.get("timestamp"), c[max(0,i-60):i+700]); break
        break
