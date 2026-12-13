import sys, json, collections
sys.path.insert(0,'.')
from lib import *
from t1lib import dol
desc={}
for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl'):
    d=json.loads(l); desc[d['unit']]=d['description']
for s,role in ((326,'code-reviewer-escalated'),(326,'code-reviewer'),(326,'analyst'),(325,'code-reviewer-escalated')):
    R=[r for r in load(s) if r['role']==role]
    print('===',s,role,len(R))
    for r in sorted(R,key=lambda r:-dol(r,'5m'))[:7]:
        print('  $%.1f calls %3d %s | %s'%(dol(r,'5m'),len(r['calls']),r['step'][:30],desc[r['unit']][:80]))
