import json,collections
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
r=[json.loads(l) for l in open(O+'spawns.jsonl')]
print(len(r)); print(r[0])
c=collections.Counter((x['sprint'],x['step'],x['role']) for x in r if x['sprint'] in (325,326))
for k,v in sorted(c.items(),key=str): print(k,v)
