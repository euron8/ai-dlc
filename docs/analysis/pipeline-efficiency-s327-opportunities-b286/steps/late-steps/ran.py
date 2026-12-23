import json,glob,os,re,collections
T=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph/")
LO,HI="2026-12-12T19:47","2026-12-23T06:00"
STEPS=["implementation.md","_dispatch-protocol.md","sprint-review.md","deploy-validate.md","retro.md","stories-test-strategy.md"]
reads=collections.Counter();sets=collections.Counter();bashm=collections.Counter();rs=collections.defaultdict(set);ss=collections.defaultdict(set)
nfiles=0;detail=[]
for f in glob.glob(T+"*.jsonl"):
    uses={};res={};seen=False
    for l in open(f,errors="replace"):
        try:d=json.loads(l)
        except Exception:continue
        ts=d.get("timestamp","")
        m=d.get("message")
        if not isinstance(m,dict) or not isinstance(m.get("content"),list):continue
        if not(LO<=ts<=HI):continue
        seen=True
        for c in m["content"]:
            if not isinstance(c,dict):continue
            if c.get("type")=="tool_use":uses[c["id"]]=(c["name"],c.get("input",{}),ts)
            elif c.get("type")=="tool_result":res[c["tool_use_id"]]=bool(c.get("is_error"))
    if not seen:continue
    nfiles+=1;sid=os.path.basename(f)[:8]
    for i,(n,inp,ts) in uses.items():
        if i not in res or res[i]:continue
        for s in STEPS:
            pat=r"(?<![\w-])"+re.escape(s)
            if n=="Read" and inp.get("file_path","").endswith("/steps/"+s):reads[s]+=1;rs[s].add(sid)
            if n=="Bash":
                cmd=inp.get("command","")
                if re.search(r"current_step_file[\s=\"':]+[^\s\"']*"+pat,cmd):sets[s]+=1;ss[s].add(sid);
                elif "steps/"+s in cmd:bashm[s]+=1;detail.append((s,sid,ts,cmd[:160]))
print("lead files with in-window messages",nfiles)
for s in STEPS:print(s,"Read",reads[s],len(rs[s]),"set_step",sets[s],len(ss[s]),"other-bash-mentions",bashm[s])
for d in detail:
    if d[0]!="stories-test-strategy.md":print(d)
S=[json.loads(l) for l in open("/private/tmp/claude-501/s/993211726063/scratchpad/out/spawns.jsonl")]
a=[s for s in S if s["sprint"]==327 and s["start"]>=LO]
print("s327 spawns",len(a),collections.Counter(s["role"] for s in a))
print("by step",collections.Counter(s["step"] for s in a))
g=[s for s in a if re.search(r"gate[- ]?[123]\b",s["description"],re.I)]
print("desc gate-1/2/3",len(g),[(s["step"],s["role"],s["description"],s["start"]) for s in g][:12])
dq=[s for s in a if s["role"].startswith(("dev","qa","code-rev","gate-adj"))]
print("dev/qa/review/adj",[(s["step"],s["role"],s["description"][:60],s["start"][:16]) for s in dq][:40])
