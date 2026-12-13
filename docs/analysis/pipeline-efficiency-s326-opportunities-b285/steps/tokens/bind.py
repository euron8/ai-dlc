import json, collections
c=collections.Counter()
for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl'):
    d=json.loads(l)
    if d['sprint'] in (325,326): c[(d['role'],d['model_bound'],d['effort_bound'],d['model_ran'])]+=1
for k,v in sorted(c.items(),key=lambda kv:str(kv[0])): print(k,v)
