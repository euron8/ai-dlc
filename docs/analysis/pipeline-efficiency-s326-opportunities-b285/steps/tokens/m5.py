import sys, json, collections
from datetime import datetime
sys.path.insert(0,'.')
from lib import *
from t1lib import dol, D5
def ts(x): return datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
def sonnet5(r):
    return (r['i']*2 + r['o']*10 + r['cr']*0.2 + r['cw']*2.5)/1e6
for s in (324,325,326):
    R=load(s)
    tot5=sum(dol(r,'5m') for r in R)
    ob=collections.defaultdict(lambda:[0,0.0,0.0,0,0.0])
    for r in R:
        if r['model']!='opus': continue
        x=ob[r['role']]; x[0]+=1; x[1]+=dol(r,'5m'); x[2]+=sonnet5(r); x[3]+=len(r['calls']); x[4]+=r['o']
    print(f'=== s{s} opus roles: spawns, $5m opus, same tokens at sonnet price, saving (UPPER BOUND), out Mtok')
    T=[0,0,0]
    for k,v in sorted(ob.items(), key=lambda kv:-kv[1][1]):
        print(f'  {k:26s} {v[0]:4d} {v[1]:7.1f} {v[2]:7.1f} {v[1]-v[2]:7.1f}  out {v[4]/1e6:.2f}M calls {v[3]}')
        T[0]+=v[1];T[1]+=v[2]
    print(f'  ALL opus {T[0]:.1f} -> {T[1]:.1f}; saving {T[0]-T[1]:.1f} of {tot5:.1f} ({100*(T[0]-T[1])/tot5:.0f}%)')
    # price-table sensitivity: opus cr 0.2 -> 0.4
    cro=sum(r['cr'] for r in R if r['model']=='opus')/1e6
    print(f'  opus cache-read Mtok {cro:.0f}: if opus cr were 0.4 not 0.2, opus $ +{cro*0.2:.1f}')
    # cache expiry
    n=0;tok=0;d_exp=0.0;d_prem=0.0
    for r in R:
        a,b,c,d=r['p']; w5=D5.get(r['model'],0); cs=r['calls']
        for i in range(1,len(cs)):
            gap=ts(cs[i][0])-ts(cs[i-1][0]); ctxp=cs[i-1][1]+cs[i-1][2]+cs[i-1][3]
            if gap>300 and cs[i][2]>0.8*ctxp and ctxp>20000:
                n+=1; tok+=cs[i][2]; d_exp+=cs[i][2]*(w5-c)/1e6
        d_prem+=r['cw']*(d-w5)/1e6
    print(f'  cache-expiry rewrites (gap>300s, rewrote >80% ctx): {n}, {tok/1e6:.1f}M tok, excess over read ${d_exp:.1f} (5m); 1h-tier premium on all writes +${d_prem:.1f}; net of 1h = {d_prem-d_exp:+.1f}')
    # shares
    ci=sum(r['i']*r['p'][0] for r in R)/1e6; cw=sum(r['cw']*D5.get(r['model'],0) for r in R)/1e6; cr=sum(r['cr']*r['p'][2] for r in R)/1e6; out=sum(r['o']*r['p'][1] for r in R)/1e6
    print(f'  $5m split: in {ci:.1f} write {cw:.1f} read {cr:.1f} out {out:.1f}  (shares {100*ci/tot5:.0f}/{100*cw/tot5:.0f}/{100*cr/tot5:.0f}/{100*out/tot5:.0f}%)')
    tin=sum(r['i'] for r in R); tw=sum(r['cw'] for r in R); tr=sum(r['cr'] for r in R)
    print(f'  token shares: miss(in) {100*tin/(tin+tw+tr):.2f}% write {100*tw/(tin+tw+tr):.1f}% read {100*tr/(tin+tw+tr):.1f}%  per-spawn mean calls {sum(len(r["calls"]) for r in R)/len(R):.1f}; mean $ {tot5/len(R):.2f}; $/story(10) {tot5/10:.1f}; spawns/story {len(R)/10:.1f}')
