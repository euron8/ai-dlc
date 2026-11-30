import json,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
c=collections.defaultdict(lambda:[0,0.0,0.0,0.0])
for l in open(O+'spawns.jsonl'):
    x=json.loads(l)
    if x['sprint']==324 and '2026-11-23T17:10'<=x['start'][:16]<'2026-11-23T17:26' and x['role']!='general-purpose':
        a=c[x['role']];a[0]+=1;a[1]+=x['minutes'];a[2]+=x['usd'];a[3]=max(a[3],x['minutes'])
for k,v in c.items(): print(k,v[0],round(v[1],1),round(v[2],1),'max',round(v[3],1))
