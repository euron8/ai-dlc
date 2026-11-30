import json,os,collections
D=os.path.dirname(os.path.abspath(__file__))
bg=json.load(open(D+'/bg.json')); rows=json.load(open(D+'/rows.json'))
from datetime import datetime
R={r['unit'][:8]:r for r in json.load(open(D+'/sess.json'))}
def p(x): return datetime.fromisoformat(x.replace('Z','+00:00'))
ph=collections.defaultdict(float); n=collections.Counter(); sess_with=collections.Counter()
print('deliver/apply minutes per driver pull (notification-timed; 0.0 = no notification timing)')
for r in rows:
    if r['name']<'P04': continue
    d=collections.defaultdict(float)
    for s in r['sessions']:
        for k,(c,m) in bg[s].items(): d[k]+=m
    ph['deliver']+=d['pull.sh deliver']; ph['apply']+=d['pull.sh apply']; ph['dry-run']+=d['pull.sh dry-run']
    ph['gate']+=d['pull.sh gate']; ph['selfpush']+=d['self-update-push.sh']; ph['gitpush']+=d['git push']; ph['finish']+=d['pull.sh finish']
    ph['resolve']+=d['pull.sh resolve']; ph['ghpr']+=sum(v for k,v in d.items() if k.startswith('gh pr'))
    print(r['name'],'deliver %.1f apply %.1f dry %.1f gate %.1f selfpush %.1f gitpush %.1f'%(d['pull.sh deliver'],d['pull.sh apply'],d['pull.sh dry-run'],d['pull.sh gate'],d['self-update-push.sh'],d['git push']), 'act %.0f'%r['act'])
print({k:round(v,1) for k,v in ph.items()})
