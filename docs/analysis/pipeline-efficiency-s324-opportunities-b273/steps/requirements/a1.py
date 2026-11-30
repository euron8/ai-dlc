import json,collections,sys
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
sp=[json.loads(l) for l in open(O+'spawns.jsonl')]
steps=('requirements','research-requirements','gate-validation[requirements]')
for s in (321,322,323,324):
    print('== sprint',s)
    d=collections.defaultdict(lambda:[0,0.0,0.0,0.0])
    for x in sp:
        if x['sprint']==s and x['step'] in steps:
            k=(x['step'],x['role'],x['model_ran'])
            d[k][0]+=1;d[k][1]+=x['minutes'];d[k][2]+=x['usd'];d[k][3]+=x['out']
    for k,v in sorted(d.items()):
        print(k,'n=%d min=%.1f usd=%.1f out=%d'%tuple(v))
    print('total n=%d usd=%.1f'%(sum(v[0] for v in d.values()),sum(v[2] for v in d.values())))
print('== s324 requirements spawns in time order')
rows=sorted([x for x in sp if x['sprint']==324 and x['step'] in steps],key=lambda x:x['start'])
for x in rows:
    print(x['start'][5:16],x['end'][5:16],'%5.1f'%x['minutes'],'%5.2f'%x['usd'],x['role'],x['model_ran'],x['step'][:4],x['description'][:70])
