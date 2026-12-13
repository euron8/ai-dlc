import json,collections
for sp in (324,325,326):
    n=0;mi=0;u=0;by=collections.defaultdict(lambda:[0,0,0])
    for l in open('spawns.jsonl'):
        d=json.loads(l)
        if d['sprint']==sp and d['step']=='deploy-validate':
            n+=1;mi+=d['minutes'];u+=d['usd'];b=by[(d['role'],d['model_ran'])];b[0]+=1;b[1]+=d['minutes'];b[2]+=d['usd']
    print(sp,n,round(mi,1),round(u,2),{k:(v[0],round(v[1],1),round(v[2],2)) for k,v in by.items()})
