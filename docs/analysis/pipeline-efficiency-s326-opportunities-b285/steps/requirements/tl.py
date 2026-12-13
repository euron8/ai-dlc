import json
rows=[]
for l in open('/private/tmp/claude-501/s/585330788598/scratchpad/out/spawns.jsonl'):
    x=json.loads(l)
    if x['sprint']==325 and x['step'] in('requirements','pre-step','unjoined'):
        rows.append(x)
rows.sort(key=lambda x:x['start'])
for x in rows: print(x['start'][5:16],x['end'][11:16],x['step'][:4],x['role'][:11],x['minutes'],x['usd'],x['description'][:60],x['sess'][:6])
