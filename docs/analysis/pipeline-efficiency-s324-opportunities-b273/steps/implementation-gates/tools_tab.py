import json,collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
a=collections.defaultdict(lambda:[0,0.0,0])
for l in open(O+'tools.jsonl'):
    r=json.loads(l)
    if r['sprint'] in (323,324) and r['kind']=='lead' and r['step'] in ('gate-validation[implementation]','implementation'):
        k=(r['sprint'],r['step'][:4],r['tool'])
        a[k][0]+=1; a[k][1]+=r['lat']; a[k][2]+=r['bytes']
for k in sorted(a,key=lambda k:(k[0],k[1],-a[k][0])):
    v=a[k]
    if v[0]>=15: print(*k,v[0],round(v[1]/60,1),'min_lat',round(v[2]/1024),'KB')
