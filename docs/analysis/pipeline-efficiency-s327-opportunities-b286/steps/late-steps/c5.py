import json,glob,os,re
T=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
files=glob.glob(T+"*.jsonl")+glob.glob(T+"*/subagents/**/*.jsonl",recursive=True)
out={}
for f in files:
    k=f[len(T):]
    for l in open(f,errors="replace"):
        if "run-exec-health" not in l:continue
        try:d=json.loads(l)
        except Exception:continue
        ts=d.get("timestamp","")
        if not("2026-12-22T18"<=ts<="2026-12-23T02"):continue
        c0=(d.get("message") or {}).get("content")
        if not isinstance(c0,list):
            if d.get("type")=="user" and isinstance(c0,str):print("USER",k[:8],ts,c0[:600].replace("\n"," "))
            continue
        for c in c0:
            if isinstance(c,dict) and c.get("type")=="tool_use":
                s=json.dumps(c.get("input"))
                if re.search(r"git [^\"]*commit|gh pr (create|merge)|AskUserQuestion",s+c.get("name","")) or c.get("name") in("Edit","Write"):
                    out.setdefault(k,[]).append((ts,c["name"],s[:220]))
for k,v in out.items():
    print(k[:100],len(v));
    for x in v[:6]:print("  ",x)
