import json,datetime
def T(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00'))
sp=[json.loads(l) for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl')]
for sprint,a,b,step in [(325,'2026-12-01T02:32:31','2026-12-01T05:03:56','carry-over-evaluation'),(324,None,None,'carry-over-evaluation')]:
    iv=sorted((T(s['start']),T(s['end'])) for s in sp if s['sprint']==sprint and s['step']==step)
    cov=0;cur=None
    for s,e in iv:
        if cur is None: cur=[s,e]
        elif s<=cur[1]: cur[1]=max(cur[1],e)
        else: cov+=(cur[1]-cur[0]).total_seconds(); cur=[s,e]
    cov+=(cur[1]-cur[0]).total_seconds()
    print(sprint,'n',len(iv),'union spawn minutes %.1f'%(cov/60),'first',iv[0][0].isoformat()[5:19],'last',max(e for s,e in iv).isoformat()[5:19])
