import sys, collections
from datetime import datetime
sys.path.insert(0,'.')
from lib import *
from t1lib import D5
def ts(x): return datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
for s in (325,326):
    c=collections.Counter(); d=collections.Counter(); gaps=[]
    for r in load(s):
        a,b,cr,cw1=r['p']; w=D5.get(r['model'],0); cs=r['calls']
        for i in range(1,len(cs)):
            g=ts(cs[i][0])-ts(cs[i-1][0]); ctxp=cs[i-1][1]+cs[i-1][2]+cs[i-1][3]
            if g>300 and cs[i][2]>0.8*ctxp and ctxp>20000:
                c[(r['role'],r['step'].split('[')[0])]+=1; d[(r['role'],r['step'].split('[')[0])]+=cs[i][2]*(w-cr)/1e6; gaps.append(g/60)
    print(s,sum(c.values()),'median gap min %.0f'%sorted(gaps)[len(gaps)//2],[(k,v,round(d[k],1)) for k,v in c.most_common(6)])
