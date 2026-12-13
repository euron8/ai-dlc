import json
for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/units.jsonl'):
    x=json.loads(l)
    if x.get('kind')=='lead' and x['sprint'] in(325,326): print(x['unit'][:8],x['sprint'],x['first'][:16],x['last'][:16],x['compactions'],x['humans'],list(x['skills'].items())[:4])
