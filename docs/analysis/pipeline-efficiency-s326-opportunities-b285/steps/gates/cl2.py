import json,collections,sys
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
agg=collections.defaultdict(lambda:[0.0,0])
for l in open(O+'classes.jsonl'):
    r=json.loads(l)
    if r['sprint'] in (324,325,326) and r['step'].startswith('gate-validation[') and r['step']!='gate-validation[implementation]':
        a=agg[(r['sprint'],r['step'][16:-1],r['cls'])]; a[0]+=r['active']/60; a[1]+=r['calls']
for k in sorted(agg):
    if agg[k][0]>=3: print(k,round(agg[k][0]),agg[k][1])
