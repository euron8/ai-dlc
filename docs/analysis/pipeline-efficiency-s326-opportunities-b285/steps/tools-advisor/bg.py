"""Background Bash commands in lead transcripts s324-326: launch->task-notification duration, by family; and the part with no agent alive."""
import json,glob,os,re,collections,datetime as dt,bisect
def T(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
ROOT=os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
SC="/private/tmp/claude-501/s/585330788598/scratchpad/out"
ED=[(T(l.split("\t")[1]),int(l.split("\t")[0])) for l in open(SC+"/edges.tsv") if l[0].isdigit()]
def sprint_of(t):
    x=T(t)
    for e,n in ED:
        if x<e: return n
iv=sorted((T(x["start"]),T(x["end"])) for x in map(json.loads,open(SC+"/spawns.jsonl")) if x.get("start") and x.get("end"))
U=[]
for a,b in iv:
    if U and a<=U[-1][1]: U[-1][1]=max(U[-1][1],b)
    else: U.append([a,b])
starts=[u[0] for u in U]
def solo(a,b):
    cov=0; i=bisect.bisect_right(starts,b)
    for k in range(max(0,i-50),i):
        lo=max(a,U[k][0]); hi=min(b,U[k][1])
        if hi>lo: cov+=hi-lo
    return max(0,b-a-cov)
def fam(c):
    m=re.search(r"([\w.-]+\.sh)\b",c)
    if re.search(r"pytest",c): return "pytest"
    if m:
        s=m.group(1)
        if s=="pull.sh":
            m2=re.search(r"pull\.sh\s+([\w-]+)",c); return "pull.sh "+(m2.group(1) if m2 else "")
        return s
    m=re.search(r"git (?:-C \S+ )?(push|fetch|merge|pull|rebase|commit|worktree)",c)
    if m: return "git "+m.group(1)
    m=re.search(r"(sleep|until|while|for|python3?|bash|gh \w+ ?\w*|curl)\b",c)
    return m.group(1) if m else c.split()[0][:20] if c.split() else "?"
import glob
res=collections.defaultdict(list)
for p in glob.glob(ROOT+"/*.jsonl"):
    uses={}; notes={}
    for l in open(p,errors="replace"):
        if '"timestamp"' not in l: continue
        if "run_in_background" not in l and "<task-notification>" not in l: continue
        try: r=json.loads(l)
        except: continue
        t=r.get("timestamp")
        if not t or t>"2026-12-12T20:00:00Z": continue
        if r.get("type")=="assistant":
            for c in r["message"].get("content") or []:
                if isinstance(c,dict) and c.get("type")=="tool_use" and c["name"]=="Bash" and (c.get("input") or {}).get("run_in_background"):
                    uses[c["id"]]=(t,c["input"].get("command",""))
        elif r.get("type")=="user":
            c=r.get("message",{}).get("content")
            if isinstance(c,str) and "<task-notification>" in c:
                m=re.search(r"<tool-use-id>(\S+?)</tool-use-id>",c)
                if m and m.group(1) not in notes: notes[m.group(1)]=t
    for uid,(t,cmd) in uses.items():
        s=sprint_of(t)
        if s not in (324,325,326): continue
        if uid in notes:
            d=T(notes[uid])-T(t)
            res[s].append((fam(cmd),d,solo(T(t),T(notes[uid])),cmd))
        else: res[s].append((fam(cmd),None,0,cmd))
for s in (324,325,326):
    L=res[s]; done=[x for x in L if x[1] is not None]
    print(f"== s{s}: bg Bash launched {len(L)}, with notification {len(done)}; total duration {sum(x[1] for x in done)/3600:.2f} h (overlapping bg cmds double count); no-agent part {sum(x[2] for x in done)/3600:.2f} h")
    a=collections.defaultdict(lambda:[0,0.0,0.0])
    for f,d,so,c in done:
        a[f][0]+=1;a[f][1]+=d;a[f][2]+=so
    for f,v in sorted(a.items(),key=lambda kv:-kv[1][2])[:10]:
        print(f"   {f[:40]:40} n={v[0]:4d} dur {v[1]:7.0f}s mean {v[1]/v[0]:6.0f}s  no-agent {v[2]:7.0f}s")
