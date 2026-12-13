import json,collections
rows=[json.loads(l) for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl')]
for sp in (324,325,326):
    tot=collections.defaultdict(lambda:[0,0.0,0.0])
    for d in rows:
        if d['sprint']==sp and 'retro' in d['step'] and d['step'] in('retro','gate-validation[retro]'):
            print(sp,d['step'][:22],d['role'],d['model_ran'],d['description'][:42],d['start'][11:19],'%.1f min'%d['minutes'],d['calls'],'$%.2f'%d['usd'])
            t=tot[d['step']]; t[0]+=1;t[1]+=d['minutes'];t[2]+=d['usd']
    print(sp,dict(tot))
