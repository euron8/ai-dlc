import json,glob,os,re,collections
T=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
for f in glob.glob(T+"*.jsonl")+glob.glob(T+"*/subagents/**/*.jsonl",recursive=True):
    for l in open(f,errors="replace"):
        if "_dispatch-protocol.md" not in l or '"Read"' not in l:continue
        d=json.loads(l);ts=d.get("timestamp","")
        if not("2026-12-12T19:47"<=ts<="2026-12-23T06"):continue
        for c in d["message"]["content"]:
            if isinstance(c,dict) and c.get("type")=="tool_use" and c["name"]=="Read" and c["input"].get("file_path","").endswith("_dispatch-protocol.md"):
                print("READ",f[len(T):][:8],ts,c["input"].get("offset"),c["input"].get("limit"),"sub" if "/" in f[len(T):] else "lead")
S=[json.loads(l) for l in open("/private/tmp/claude-501/s/993211726063/scratchpad/out/spawns.jsonl")]
for sp in (325,326,327):
    a=[s for s in S if s["sprint"]==sp and (sp!=327 or s["start"]>="2026-12-12T19:47")]
    c=collections.Counter(s["role"] for s in a)
    print(sp,"total",len(a),"roles dev/qa/code/adjud/adv",{r:n for r,n in c.items() if r.startswith(("dev","qa","code","gate","advers"))})
    print(sp,"dev by step",dict(collections.Counter(s["step"] for s in a if s["role"].startswith("dev"))))
    print(sp,"desc-regex gate[- ]?[123]",sum(1 for s in a if re.search(r"gate[- ]?[123]\b",s["description"],re.I)),
      "gate-validation[implementation] spawns",sum(1 for s in a if s["step"]=="gate-validation[implementation]"))
for s in S:
    if s["sprint"]==327 and s["step"]=="unjoined":print("unjoined",s["role"],s["description"],s["start"][:16],s["sess"])
