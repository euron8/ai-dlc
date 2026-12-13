"""Lead foreground tool time while NO subagent is alive (per spawns.jsonl start/end), s324-s326; by family.
Excludes AskUserQuestion (operator wait). Yield/Monitor/Agent listed separately."""
import json, re, collections, datetime as dt
def T(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
SC="/private/tmp/claude-501/s/585330788598/scratchpad/out"
iv=[]
for l in open(SC+"/spawns.jsonl"):
    x=json.loads(l)
    if x.get("start") and x.get("end"): iv.append((T(x["start"]),T(x["end"]),x["sprint"]))
iv.sort()
# union
U=[]
for a,b,_ in iv:
    if U and a<=U[-1][1]: U[-1][1]=max(U[-1][1],b)
    else: U.append([a,b])
import bisect
starts=[u[0] for u in U]
def solo_overlap(a,b):
    """seconds of [a,b] with no agent alive"""
    tot=b-a; i=bisect.bisect_right(starts,b)
    cov=0
    for k in range(max(0,i-50),i):
        s,e=U[k]
        lo=max(a,s); hi=min(b,e)
        if hi>lo: cov+=hi-lo
    return max(0,tot-cov)
def fam(c):
    c=c.strip()
    m=re.search(r"([\w.-]+\.sh)\b",c)
    if re.search(r"pytest",c): return "pytest"
    if m: return m.group(1)
    m=re.search(r"git (?:-C \S+ )?(push|fetch|merge|pull|rebase|commit|log|diff|status|worktree|add|checkout|show|branch|rev-parse|ls-remote|stash|cherry-pick|reset)",c)
    if m: return "git "+m.group(1)
    m=re.search(r"(sleep|until|while|for|gh \w+ ?\w*|python3?|bash|curl|aws|jq)\b",c)
    return m.group(1) if m else (c.split()[0][:20] if c.split() else "?")
R=[json.loads(l) for l in open("calls.jsonl")]
for S in (324,325,326):
    agg=collections.defaultdict(lambda:[0,0.0,0.0,0])
    totl=0; tots=0
    for r in R:
        if r["sprint"]!=S or r["kind"]!="lead" or r["tool"]=="AskUserQuestion": continue
        if r["lat"]<2: continue
        so=solo_overlap(r["t0"],r["t1"])
        k=r["tool"]+":"+(fam(r["cmd"]) if r["tool"]=="Bash" else ("bg" if r.get("bg") else ""))
        a=agg[k]; a[0]+=1; a[1]+=r["lat"]; a[2]+=so; a[3]+= (1 if so>=5 else 0)
        totl+=r["lat"]; tots+=so
    print(f"== s{S}: lead tool calls >=2s (excl AskUser): total {totl/3600:.2f} h; of which with no agent alive {tots/3600:.2f} h")
    for k,v in sorted(agg.items(),key=lambda kv:-kv[1][2])[:22]:
        print(f"   {k[:44]:44} n={v[0]:4d} total {v[1]:7.0f}s  solo(no agent) {v[2]:7.0f}s  calls>=5s solo {v[3]}")
