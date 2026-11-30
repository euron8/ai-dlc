import sys,os,re,json; sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import pickle, collections
from fam import fam
calls, ivs, res, comps, flows, order = pickle.load(open("lib.pkl","rb"))
t=collections.defaultdict(lambda:[0.0,0.0,0.0,0.0])
for u,s,st,d,cls,mid,sk,ty,det in ivs:
    if mid is None: continue
    x=t[mid]
    if d<=300:
        x[0]+=d
        if sk=="model": x[2]+=d
        elif sk.startswith("tool:"): x[3]+=d
    else: x[1]+=d
PAT=[("ai-dlc scripts/rules/skills",r"scripts/ai-dlc|\.claude/(skills|rules|hooks|schemas)|core/|ai-dlc-"),
 ("sprint artifacts s32x",r"implementation-artifacts|planning-artifacts|_bmad-output|gate-log|gate-adjudication|pipeline-snapshot|docs/(reviews|escalations|plans)"),
 ("shard/review files",r"shards|reviews/|\.part-"),
 ("tmp/tasks outputs",r"/tmp/|/tasks/|\.output|scratchpad"),
 ("git worktrees",r"graph-s32|worktree"),
 ("src/tests/contracts",r"src/|tests?/|contracts?/|packages/|apps/|\.ts|\.py|\.sol")]
for sp in (323,324):
    g=collections.defaultdict(lambda:[0,0.0])
    tot=0
    for m,c in calls.items():
        if c["s"]!=sp or c["cls"]!="other": continue
        f=fam(c)
        if f[0]!="Bash" or not f[1].startswith("sh:") or f[1][3:] not in("grep","ls","sed","cat","head","tail","wc","find"): continue
        tus=[b for b in c["b"] if b[0]=="tu"]; s=tus[0][3]; tot+=1
        k="other/unmatched"
        for name,p in PAT:
            if re.search(p,s): k=name; break
        g[k][0]+=1; g[k][1]+=t[m][0]
    print("s%d cls=other Bash read commands %d"%(sp,tot))
    for k,v in sorted(g.items(), key=lambda kv:-kv[1][0]): print("   %-30s %5d %.2fh"%(k,v[0],v[1]/3600))
