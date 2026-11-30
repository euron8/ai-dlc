import json,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
W=[x for x in sp if x['sprint']==324 and '2026-11-23T01:58'<=x['start']<='2026-11-23T16:00']
d=collections.defaultdict(lambda:[0,0.0,0.0])
for x in W:
    k=x['step'];d[k][0]+=1;d[k][1]+=x['minutes'];d[k][2]+=x['usd']
for k,v in d.items(): print(k,'n=%d min=%.1f usd=%.2f'%tuple(v))
print('--- non-requirements-labelled in window')
for x in sorted(W,key=lambda x:x['start']):
    if x['step'] not in ('requirements','gate-validation[requirements]'):
        print(x['start'][11:16],x['step'],x['role'],x['description'][:40],x['minutes'],x['usd'])
# all s324 sessions' step segments between those times
segs=[json.loads(l) for l in open(O+'segs.jsonl')]
print('--- lead segs in window')
for s in segs:
    if s['sprint']==324 and s['kind']=='lead' and '2026-11-23T01:50'<=s['first']<='2026-11-23T16:10':
        print(s['first'][5:16],s['last'][5:16],s['step'],'act=%.0f'%s['active'],s['sess'][:8])
