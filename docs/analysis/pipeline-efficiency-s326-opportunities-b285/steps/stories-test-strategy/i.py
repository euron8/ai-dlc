import json,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
r=sorted([x for x in sp if x['sprint']==326 and x['start']<'2026-12-11T00:00'],key=lambda x:x['start'])
print(len(r),'spawns before 12-11;', collections.Counter(x['step'] for x in r))
for x in r: print(x['start'][5:16],x['end'][11:16],x['step'][:22],x['role'][:10],round(x['usd'],2),x['description'][:55])
