import json, collections, sys
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
c=collections.defaultdict(lambda:[0,0.0,0.0,None,None])
for l in open(O+'spawns.jsonl'):
    d=json.loads(l)
    if 'step' not in d or 'role' not in d: continue
    k=(d['sprint'],d['step'])
    r=c[k]; r[0]+=1; r[1]+=d['usd']; r[2]+=d['minutes']
    r[3]=min(r[3],d['start']) if r[3] else d['start']
    r[4]=max(r[4],d['end']) if r[4] else d['end']
for k in sorted(c):
    if k[0]>=321: print(k, c[k][0], round(c[k][1],1), round(c[k][2],1), c[k][3], c[k][4])
print('--- lead segs by step')
c2=collections.defaultdict(lambda:[0,0,0,0,None,None])
for l in open(O+'segs.jsonl'):
    d=json.loads(l)
    if d.get('kind')!='lead' or d['sprint']<321: continue
    k=(d['sprint'],d['step']); r=c2[k]; r[0]+=1; r[1]+=d['active']; r[2]+=d['op_wait']; r[3]+=d['agent_wait']
    r[4]=min(r[4],d['first']) if r[4] else d['first']; r[5]=max(r[5],d['last']) if r[5] else d['last']
for k in sorted(c2): print(k,[round(x,0) if isinstance(x,float) else x for x in c2[k]])
