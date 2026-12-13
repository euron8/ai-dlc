import json,collections
c=collections.defaultdict(lambda:[0,0.0,0.0])
for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl'):
    d=json.loads(l)
    if d['sprint'] in(323,324,325,326) and ('architecture' in d['step'] or 'ui-direction' in d['step']):
        k=(d['sprint'],d['step'],d['role']);c[k][0]+=1;c[k][1]+=d['minutes'];c[k][2]+=d['usd']
for k in sorted(c):print(k,c[k][0],round(c[k][1],1),round(c[k][2],1))
