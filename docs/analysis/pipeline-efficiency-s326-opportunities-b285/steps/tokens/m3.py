import sys, json, collections, re
sys.path.insert(0,'.')
from lib import *
from t1lib import dol, D5
def rc(r, nbytes, ci):
    a,b,c,d=r['p']; w=D5.get(r['model'],0); n=len(r['calls'])
    return (nbytes/2.5)*(w+max(0,n-1-ci)*c)/1e6
def norm(p):
    p=re.sub(r'/Users/n8/git/graph/','',p or '')
    p=re.sub(r'\.claude/worktrees/[^/]+/','',p)
    p=re.sub(r'sprint-3\d\d','sprint-N',p); p=re.sub(r's3\d\d-','sN-',p)
    return p
for s in (324,325,326):
    R=load(s)
    F=collections.defaultdict(lambda:[set(),0,0.0,0,0])  # spawns, bytes, $, reads, denied
    tot=0.0; totb=0; nread=0
    for r in R:
        for t in r['tools']:
            if t[0]!='Read': continue
            nread+=1
            if t[5]: 
                F[norm(t[1])][4]+=1; continue
            b=t[4] or 0
            f=F[norm(t[1])]; f[0].add(r['unit']); f[1]+=b; f[2]+=rc(r,b,t[6]); f[3]+=1
            tot+=rc(r,b,t[6]); totb+=b
    print(f'=== s{s}: Read calls {nread}, ok-result MB {totb/1e6:.1f}, carried $5m {tot:.1f} ({100*tot/sum(dol(r,"5m") for r in R):.1f}% of subagent $)')
    rows=sorted(F.items(), key=lambda kv:-kv[1][2])[:14]
    for k,v in rows: print(f'  ${v[2]:6.1f} spawns {len(v[0]):3d} reads {v[3]:4d} MB {v[1]/1e6:5.2f} denied {v[4]:3d}  {k[:95]}')
    # files read by >=5 distinct spawns, sum $
    multi=[(k,v) for k,v in F.items() if len(v[0])>=5]
    print(f'  files read by >=5 spawns: {len(multi)}, $ {sum(v[2] for k,v in multi):.1f}')
    # prefix class
    cl=collections.Counter()
    for k,v in F.items():
        c='team-roles' if 'team-roles/' in k else 'skills/ai-dlc' if 'skills/ai-dlc' in k else '_bmad-output' if '_bmad-output' in k else 'docs' if k.startswith('docs/') else 'other'
        cl[c]+=v[2]
    print('  by class $:',{k:round(v,1) for k,v in cl.most_common()})
    den=sum(v[4] for v in F.values()); print('  denied Reads total',den)
