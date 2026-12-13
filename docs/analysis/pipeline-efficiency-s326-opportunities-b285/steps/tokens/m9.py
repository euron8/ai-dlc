import sys, collections, statistics
sys.path.insert(0,'.')
from lib import *
from t1lib import dol, D5
for s in (324,325,326):
    R=[r for r in load(s) if r['calls']]
    F=sum(r['calls'][0][1]+r['calls'][0][2]+r['calls'][0][3] for r in R); C0=sum(r['calls'][0][3] for r in R)
    hit=sum(1 for r in R if r['calls'][0][3]>0)
    print(f's{s}: first-request tokens {F/1e6:.1f}M, served by cache read {100*C0/F:.1f}%, spawns with any first-call hit {hit}/{len(R)}={100*hit/len(R):.0f}%')
    byr=collections.defaultdict(lambda:[0,0,0])
    for r in R:
        c=r['calls'][0]; x=byr[r['role']]; x[0]+=1; x[1]+=c[3]; x[2]+=c[1]+c[2]+c[3]
    print('   first-call hit share by role:', {k:round(100*v[1]/v[2]) for k,v in sorted(byr.items(), key=lambda kv:-kv[1][0])[:10]})
    tr=[r for r in R if len(r['calls'])<=3]
    print(f'   spawns <=3 calls: {len(tr)} ${sum(dol(r,"5m") for r in tr):.1f}')
for s in (325,326):
    R=load(s); g=collections.defaultdict(list)
    for r in R: g[(r['step'].split('[')[0]+('[g]' if '[' in r['step'] else ''),r['role'])].append(r)
    print(f'=== s{s} step x role top 14: n $5m calls/spawn median')
    for k,v in sorted(g.items(), key=lambda kv:-sum(dol(r,'5m') for r in kv[1]))[:14]:
        print(f'  {k[0]:28s} {k[1]:24s} n {len(v):3d} ${sum(dol(r,"5m") for r in v):6.1f} med calls {statistics.median(len(r["calls"]) for r in v):.0f}')
