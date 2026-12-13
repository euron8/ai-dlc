import json,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
c=collections.defaultdict(lambda:[0,0.0,0.0])
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint'] in (324,325,326) and ('gate' in r['step'] or r['step']=='implementation'):
        k=(r['sprint'],r['step'],r['role']); c[k][0]+=1;c[k][1]+=r['usd'] or 0;c[k][2]+=r['minutes'] or 0
for k in sorted(c): print(k,c[k][0],round(c[k][1],1),round(c[k][2],1))
