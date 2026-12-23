import json,glob,os,re,collections
T=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
vals=collections.Counter()
files=glob.glob(T+"*.jsonl")+glob.glob(T+"*/subagents/**/*.jsonl",recursive=True)
hit=collections.defaultdict(list);first={}
for f in files:
    k=f[len(T):]
    for l in open(f,errors="replace"):
        try:d=json.loads(l)
        except Exception:continue
        ts=d.get("timestamp","")
        if not("2026-12-12T19:47"<=ts<="2026-12-23T06"):continue
        m=d.get("message")
        if not isinstance(m,dict):continue
        c0=m.get("content")
        if d.get("type")=="user" and isinstance(c0,str) and len(first.setdefault(k,[]))<3:first[k].append((ts,c0[:400].replace("\n"," ")))
        if not isinstance(c0,list):continue
        for c in c0:
            if not isinstance(c,dict):continue
            if c.get("type")=="tool_use" and c.get("name")=="Bash":
                cmd=c["input"].get("command","")
                if "/" not in k:
                    for v in re.findall(r"--set\s+[\"']?current_step_file[= ]+[\"']?([\w./-]+)",cmd):vals[v]+=1
            if c.get("type")=="tool_result":
                s=json.dumps(c.get("content",""))
                for h in ["8d62338b9","5dcc75091","9cfa543a4","5d8dddd0c"]:
                    if re.search(r"\[[\w/.-]+ "+h[:8],s):hit[h].append((k[:90],ts,"commit"))
                    elif h[:8] in s and len(hit[h])<3:hit[h].append((k[:90],ts,"seen"))
print("current_step_file values",vals)
for h,v in hit.items():print(h,[x for x in v if x[2]=="commit"][:2],v[:2])
want={x[0].split("/")[0][:8] for v in hit.values() for x in v}
for k,v in first.items():
    if "/" not in k and k[:8] in want:print(k[:8],v)
