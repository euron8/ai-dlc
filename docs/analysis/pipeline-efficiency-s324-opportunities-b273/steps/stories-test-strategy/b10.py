import json, collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
for sp in (323,324):
    c=collections.Counter(); u=collections.Counter(); m=collections.Counter()
    for l in open(O+'spawns.jsonl'):
        d=json.loads(l)
        if d.get('sprint')==sp and d.get('step') in ('stories-test-strategy','gate-validation[stories-test-strategy]') and 'role' in d:
            r=d['role']; c[r]+=1; u[r]+=d['usd']; m[d['model_ran']]+=d['usd']
    print(sp,sum(c.values()),round(sum(u.values()),1))
    for r in c: print('   ',r.ljust(16),c[r],round(u[r],1))
    print('   by model',{k:round(v,1) for k,v in m.items()})
