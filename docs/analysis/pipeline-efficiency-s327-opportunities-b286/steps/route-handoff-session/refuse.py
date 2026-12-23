#!/usr/bin/env python3 -I
"""snapshot-update.sh calls whose tool_result is_error or starts with a refusal: class by first line keyword; count and gap+run minutes (gap capped 600). Raw transcripts, pipeline sessions."""
import json, glob, re, collections
from datetime import datetime
O='/private/tmp/claude-501/s/993211726063/scratchpad/out/'
R='/Users/n8/.claude/projects/-Users-n8-git-graph/'
T=lambda s: datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
U=[json.loads(l) for l in open(O+'units.jsonl')]
def keyw(t):
    t=t.lower()
    for k,p in (('budget','over budget|budget|ceiling'),('lock','lock timeout'),('stamp','stamp|future'),('absent-row','no such row|not found|absent|no row'),('usage','usage|unknown op|unrecognized')):
        if re.search(p,t): return k
    return 'other'
for sp in (324,325,326,327):
    c=collections.Counter(); m=collections.Counter(); tot=0; ok=0
    for u in U:
        if u['kind']!='lead' or u['sprint']!=sp or 'ai-dlc' not in u['skills']: continue
        f=R+u['sess']+'.jsonl'
        pend={}; prev=None
        for l in open(f):
            try: r=json.loads(l)
            except Exception: continue
            ts=r.get('timestamp'); mm=r.get('message')
            if not ts or not isinstance(mm,dict) or not isinstance(mm.get('content'),list): continue
            t=T(ts)
            for b in mm['content']:
                if b.get('type')=='tool_use' and b['name']=='Bash' and 'snapshot-update' in str(b['input'].get('command','')):
                    pend[b['id']]=(t, (t-prev) if prev else 0)
                elif b.get('type')=='tool_result' and b.get('tool_use_id') in pend:
                    t0,gap=pend.pop(b['tool_use_id']); tot+=1
                    cc=b.get('content'); txt=cc if isinstance(cc,str) else ' '.join(x.get('text','') for x in cc if isinstance(x,dict)) if isinstance(cc,list) else ''
                    if b.get('is_error') or re.match(r'\s*snapshot-update: (refus|REFUS|error|ERROR|FAIL)',txt):
                        k=keyw(txt[:300]); c[k]+=1; m[k]+=(min(gap,600)+t-t0)/60
                    else: ok+=1
            prev=t
    print('s%d snapshot-update results %d, refused/errored %d: counts %s, gap+run min %s'%(sp,tot,sum(c.values()),dict(c),{k:round(v,1) for k,v in m.items()}))
