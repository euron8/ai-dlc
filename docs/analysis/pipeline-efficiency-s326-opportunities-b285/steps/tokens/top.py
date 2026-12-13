import sys, json, collections
sys.path.insert(0,'.')
from lib import *
from t1lib import dol
desc={}
for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl'):
    d=json.loads(l); desc[d['unit']]=(d['description'],d['minutes'])
for s in (325,326):
    R=load(s); R.sort(key=lambda r:-dol(r,'5m'))
    tot=sum(dol(r,'5m') for r in R)
    print('--- s%d top 18 spawns of %d, total %.1f'%(s,len(R),tot))
    for r in R[:18]:
        print('%7.1f %-22s %-36s %-7s calls %3d min %5.1f %s'%(dol(r,'5m'),r['role'],r['step'][:36],r['model'],len(r['calls']),desc[r['unit']][1],desc[r['unit']][0][:60]))
    cum=0
    for k,n in ((10,0),(30,0),(60,0)):
        print('top',k,'share %.1f%%'%(100*sum(dol(r,'5m') for r in R[:k])/tot))
