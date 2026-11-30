import json, collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
agg=collections.defaultdict(lambda:[0.0,0.0,0])
for l in open(O+'classes.jsonl'):
    r=json.loads(l)
    if r['sprint'] in (321,322,323,324) and r['step'] in ('implementation','gate-validation[implementation]'):
        k=(r['sprint'],r['step'][:4],r['cls'])
        a=agg[k]; a[0]+=r['active']/60; a[1]+=r['gap']/60; a[2]+=r['calls']
print('sprint step cls active_min gap_min calls')
for k in sorted(agg):
    a=agg[k]; print(*k, round(a[0],1), round(a[1],1), a[2])
