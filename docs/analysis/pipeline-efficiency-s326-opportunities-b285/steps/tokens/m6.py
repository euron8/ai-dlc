import sys, json, collections, statistics
from datetime import datetime
sys.path.insert(0,'.')
from lib import *
from t1lib import dol, D5
def ts(x): return datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
for s,role in ((325,'ops'),(326,'ops'),(326,'code-reviewer-escalated'),(326,'analyst'),(325,'dev-escalated'),(326,'dev-escalated')):
    R=[r for r in load(s) if r['role']==role]
    print(f'=== s{s} {role}: n {len(R)} $5m {sum(dol(r,"5m") for r in R):.1f} calls {sum(len(r["calls"]) for r in R)}')
    tc=collections.Counter(); 
    for r in R:
        for t in r['tools']: tc[t[0]]+=1
    print('   tools',tc.most_common(6))
    cr=sum(r['cr']*r['p'][2] for r in R)/1e6; out=sum(r['o']*r['p'][1] for r in R)/1e6; cw=sum(r['cw']*D5.get(r['model'],0) for r in R)/1e6
    print(f'   $: read {cr:.1f} write {cw:.1f} out {out:.1f}; think tokens {sum(r["th"] for r in R)/1e6:.2f}M of out {sum(r["o"] for r in R)/1e6:.2f}M')
    gaps=[];ctxs=[];nlong=0;ncalls=0
    for r in R:
        cs=r['calls']
        for i in range(1,len(cs)):
            g=ts(cs[i][0])-ts(cs[i-1][0]); gaps.append(g); ncalls+=1
            if g>120: nlong+=1
        ctxs+= [c[1]+c[2]+c[3] for c in cs]
    print(f'   mean ctx/call {statistics.mean(ctxs)/1e3:.0f}K, median gap {statistics.median(gaps):.0f}s, calls after gap>120s {nlong}/{ncalls}, sum gap-hours {sum(gaps)/3600:.1f}')
    for r in sorted(R,key=lambda r:-dol(r,'5m'))[:3]:
        cs=r['calls']; print('   top spawn $%.1f calls %d min %.0f ctx start %.0fK end %.0fK'%(dol(r,'5m'),len(cs),(ts(cs[-1][0])-ts(cs[0][0]))/60,(cs[0][1]+cs[0][2]+cs[0][3])/1e3,(cs[-1][1]+cs[-1][2]+cs[-1][3])/1e3))
