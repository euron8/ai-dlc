import json,collections
c=collections.defaultdict(lambda:[0,0,0.0])
for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl'):
    x=json.loads(l)
    if x['sprint'] in(325,326):
        k=(x['sprint'],x['step'],x['role'])
        c[k][0]+=1;c[k][1]+=x['minutes'];c[k][2]+=x['usd']
for k in sorted(c):
    if 'req' in k[1] or 'pre' in k[1] or 'unj' in k[1] or 'elic' in k[1] or 'disc' in k[1]: print(k,c[k][0],round(c[k][1]),round(c[k][2],1))
