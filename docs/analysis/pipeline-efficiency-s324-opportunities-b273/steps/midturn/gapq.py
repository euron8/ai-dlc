import json,datetime,sys
S='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/units.jsonl'
R='/Users/n8/.claude/projects/-Users-n8-git-graph/'
WIN={323:('2026-11-12T13:45:38','2026-11-20T04:17:36'),324:('2026-11-20T04:17:36','2026-11-29T22:00:00')}
T=lambda s: datetime.datetime.fromisoformat(s.replace('Z','+00:00')).timestamp()
rows=[]
for u in map(json.loads,open(S)):
    if u['kind']!='lead' or u['sprint'] not in (323,324): continue
    lo,hi=WIN[u['sprint']]
    recs=[]
    for l in open(R+u['sess']+'.jsonl'):
        try:d=json.loads(l)
        except: continue
        if d.get('timestamp'): recs.append(d)
    for i,d in enumerate(recs):
        a=d.get('attachment')
        if d.get('type')=='attachment' and isinstance(a,dict) and a.get('type')=='queued_command' and (a.get('origin') or {}).get('kind')=='human':
            ts=d['timestamp'][:19]
            if not (lo<=ts<=hi): continue
            t=T(d['timestamp'])
            # previous record with a message/assistant or user type (skip bookkeeping types)
            def real(x): return x.get('type') in ('assistant','user')
            pj=next((j for j in range(i-1,-1,-1) if real(recs[j])),None)
            nj=next((j for j in range(i+1,len(recs)) if real(recs[j])),None)
            gp=t-T(recs[pj]['timestamp']) if pj is not None else None
            gn=T(recs[nj]['timestamp'])-t if nj is not None else None
            # was the previous assistant record a turn-end (no tool_use in last content)?
            rows.append((u['sprint'],u['sess'][:8],ts,round(gp,1) if gp is not None else None,round(gn,1) if gn is not None else None,recs[pj].get('type') if pj is not None else None,str(a['prompt'])[:30]))
json.dump(rows,open(sys.argv[1]+'/gapq.json','w'))
import collections
for sp in (323,324):
    r=[x for x in rows if x[0]==sp]
    print(sp,'n',len(r),'prev gap>=20s',sum(1 for x in r if x[3] is not None and x[3]>=20),'>=300s',sum(1 for x in r if x[3] is not None and x[3]>=300),'next gap>=20s',sum(1 for x in r if x[4] is not None and x[4]>=20),'>=300s',sum(1 for x in r if x[4] is not None and x[4]>=300), 'neg prev',sum(1 for x in r if x[3] is not None and x[3]<0))
    print([ (x[2][5:16],x[3],x[4]) for x in r if (x[3] or 0)>=20 or (x[4] or 0)>=20])
