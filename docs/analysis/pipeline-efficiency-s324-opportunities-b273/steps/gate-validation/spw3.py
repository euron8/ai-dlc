import json,collections,re
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
rows=[json.loads(l) for l in open(O+'spawns.jsonl')]
ga=[r for r in rows if r['role']=='gate-adjudicator' and r['sprint'] in (321,322,323,324)]
imp=re.compile(r'\d[-.]\d|gate-3|g3|gate 3|implementation|story gate',re.I)
agg=collections.defaultdict(lambda:[0,0.0,0.0,0.0])
for r in ga:
    if imp.search(r['description']) : continue
    # bucket by day
    k=(r['sprint'],r['step'].replace('gate-validation[','').rstrip(']'),r['start'][:10])
    a=agg[k]; a[0]+=1; a[1]+=r['minutes']; a[2]+=r['usd']; a[3]=max(a[3],r['minutes'])
print('sprint step day n agent_min usd maxshard_min')
tot=collections.defaultdict(lambda:[0,0.0,0.0])
for k in sorted(agg):
    v=agg[k]; print(*k,v[0],round(v[1],1),round(v[2],2),round(v[3],1))
    for i in range(3): tot[k[0]][i]+=v[i]
print({k:[round(x,2) for x in v] for k,v in tot.items()})
# 324 impl adjudicators
imps=[r for r in rows if r['role']=='gate-adjudicator' and r['sprint']==324 and imp.search(r['description'])]
print('324 impl-labelled gate-adjudicators',len(imps),round(sum(r['minutes'] for r in imps),1),round(sum(r['usd'] for r in imps),2))
