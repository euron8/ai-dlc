import sys, collections
sys.path.insert(0,'.')
from lib import *
from t1lib import dol, D5
# midpoint-reset bound: for spawns whose last-call context > T, replace second half's context by (ctx_i - ctx_mid + F0) ; add rewrite of (F0 + 10K summary) at write rate
for T in (150000,250000):
  for s in (324,325,326):
    R=load(s); sav=0.0; n=0; tot=0.0
    for r in R:
        cs=r['calls']
        if len(cs)<20: continue
        ctx=[c[1]+c[2]+c[3] for c in cs]
        if ctx[-1]<T: continue
        a,b,c,d=r['p']; w=D5.get(r['model'],0); m=len(cs)//2; F0=ctx[0]
        red=0.0
        for i in range(m,len(cs)):
            red+= max(0, ctx[m]-F0-10000)*c/1e6
        cost=(F0+10000)*w/1e6
        g=red-cost
        if g>0: sav+=g; n+=1; tot+=dol(r,'5m')
    print(f'T={T//1000}K s{s}: spawns {n} (their $ {tot:.1f}); midpoint-reset bound saves {sav:.1f} (UPPER BOUND, ignores handoff quality and output)')
