import json, datetime as dt, collections, re
S='/private/tmp/claude-501/s/993211726063/scratchpad/out/'
def t(s): return dt.datetime.fromisoformat(s.replace('Z','+00:00'))
segs=[json.loads(l) for l in open(S+'segs.jsonl')]
sp=[json.loads(l) for l in open(S+'spawns.jsonl')]
# step labels present in s327 window
for sprint in (327,):
    c=collections.defaultdict(lambda:[0,0.0])
    for x in sp:
        if x['sprint']==sprint and x['start']>='2026-12-15T20:00':
            c[x['step']][0]+=1; c[x['step']][1]+=x['usd']
    for k,v in sorted(c.items(),key=lambda a:-a[1][1]): print(sprint,k,v[0],round(v[1],1))
    print('--segs')
    c=collections.defaultdict(lambda:[0,0.0,0,0])
    for x in segs:
        if x['sprint']==sprint and x['first']>='2026-12-15T20:00' and x['kind']=='lead':
            c[x['step']][0]+=1;c[x['step']][1]+=x['active']/3600;c[x['step']][2]+=x['op_wait']/3600;c[x['step']][3]+=x['agent_wait']/3600
    for k,v in c.items(): print(k,v[0],[round(z,2) for z in v[1:]])
