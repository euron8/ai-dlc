import sys, json, collections, re
sys.path.insert(0,'.')
from lib import *
from t1lib import dol, D5
def rc(r, nbytes, ci):
    a,b,c,d=r['p']; w=D5.get(r['model'],0); n=len(r['calls'])
    return (nbytes/2.5)*(w+max(0,n-1-ci)*c)/1e6
for s in (324,325,326):
    R=load(s); dup=0.0; nd=0; nsp=0; byf=collections.Counter(); whole=0.0
    for r in R:
        seen=set(); hit=False
        for t in r['tools']:
            if t[0]!='Read' or t[5]: continue
            k=(t[1],t[2],t[3])
            if k in seen:
                dup+=rc(r,t[4] or 0,t[6]); nd+=1; hit=True; byf[t[1].split('/')[-1]]+=rc(r,t[4] or 0,t[6])
            seen.add(k)
        nsp+=hit
    print(f's{s}: identical (path,offset,limit) re-reads inside one spawn: {nd} reads in {nsp} spawns, carried $5m {dup:.1f}; top {byf.most_common(4)}')
