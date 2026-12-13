import sys
sys.path.insert(0,'.')
from lib import *
from t1lib import D5
def cc(r,tokens,rate):
    c0=r['calls'][0]; a,b,cr,cw1=r['p']; w=cw1 if rate=='1h' else D5.get(r['model'],0); F=c0[1]+c0[2]+c0[3]
    ef=(c0[1]*a+c0[2]*w+c0[3]*cr)/max(F,1); n=len(r['calls']); return tokens*(ef+(n-1)*cr)/1e6
for s in (325,326):
    R=[r for r in load(s) if r['calls']]
    print(s,len(R),'4.9KB deferred-tools/env/advisor block: 5m $%.1f 1h $%.1f ; plus 2.2KB 3 small blocks'%(sum(cc(r,4900/2.5,'5m') for r in R),sum(cc(r,4900/2.5,'1h') for r in R)))
