#!/usr/bin/env python3 -I
import json,glob
f=glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/e0e421e9*.jsonl')[0]
pend={}
for l in open(f):
    try:r=json.loads(l)
    except Exception: continue
    m=r.get('message')
    if not isinstance(m,dict) or not isinstance(m.get('content'),list): continue
    for b in m['content']:
        if b.get('type')=='tool_use' and b['name']=='Bash' and 'snapshot-update' in str(b['input'].get('command','')): pend[b['id']]=(r.get('timestamp') or '2000-01-01T00:00:00Z',b['input'].get('command','')[:80],b['input'].get('timeout'),b['input'].get('run_in_background'))
        if b.get('type')=='tool_result' and b.get('tool_use_id') in pend:
            t0,c,to,bg=pend[b['tool_use_id']]
            from datetime import datetime
            ts=r.get('timestamp')
            if not ts: continue
            d=(datetime.fromisoformat(ts.replace('Z','+00:00'))-datetime.fromisoformat(t0.replace('Z','+00:00'))).total_seconds()
            if d>250: print(t0[5:19],round(d),'timeout',to,'bg',bg,'err',b.get('is_error'),str(b.get('content'))[:300])
