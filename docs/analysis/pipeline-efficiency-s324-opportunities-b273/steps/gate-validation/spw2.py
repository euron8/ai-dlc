import json,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
rows=[json.loads(l) for l in open(O+'spawns.jsonl')]
agg=collections.defaultdict(lambda:[0,0.0,0.0])
for r in rows:
    if r['sprint'] in (321,322,323,324) and r['step'].startswith('gate-validation[') and 'implementation' not in r['step'] and 'pre-step' not in r['step']:
        k=(r['sprint'],r['step'][16:-1],r['role'])
        a=agg[k]; a[0]+=1; a[1]+=r['minutes']; a[2]+=r['usd']
print('sprint gate role n agent_min usd')
for k in sorted(agg): print(*k, agg[k][0], round(agg[k][1],1), round(agg[k][2],2))
t=collections.defaultdict(lambda:[0,0.0,0.0])
for k,v in agg.items():
    for i in range(3): t[(k[0],k[2])][i]+=v[i]
print('--- by sprint,role')
for k in sorted(t): print(*k, t[k][0], round(t[k][1],1), round(t[k][2],2))
print('--- steps seen for 324 adjudicators')
c=collections.Counter((r['step'],r['description'][:40]) for r in rows if r['sprint']==324 and r['role']=='gate-adjudicator')
for k,v in sorted(c.items()): print(k,v)
