import json,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
sg=[json.loads(l) for l in open(O+'segs.jsonl')]
print('s326 steps (lead segs):',sorted(collections.Counter(x['step'] for x in sg if x['sprint']==326).items()))
print('control s325 has step:',sum(1 for x in sg if x['sprint']==325 and x['step']=='stories-test-strategy'))
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
print('s326 spawn roles',collections.Counter((x['step'],x['role']) for x in sp if x['sprint']==326).most_common(8))
# s325 timeline of step spawns by hour + role/desc clusters
r=sorted([x for x in sp if x['sprint']==325 and x['step']=='stories-test-strategy'],key=lambda x:x['start'])
import itertools
cl=[];cur=[r[0]]
for x in r[1:]:
    if x['start']>cur[-1]['end'] and (x['start'][:16]>max(y['end'] for y in cur)[:16]) and False: pass
    cur.append(x)
for x in r: print(x['start'][5:16],x['end'][11:16],x['role'][:9],round(x['usd'],1),x['description'][:60])
