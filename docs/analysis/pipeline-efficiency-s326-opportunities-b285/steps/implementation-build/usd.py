import json,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
t=collections.Counter()
for l in open(O+'spawns.jsonl'):
    r=json.loads(l); t[r['sprint']]+=r['usd']
print({k:round(v,1) for k,v in t.items() if k>=323})
