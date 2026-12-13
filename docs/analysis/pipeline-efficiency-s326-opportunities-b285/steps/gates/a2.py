import json
O='/private/tmp/claude-501/s/585330788598/scratchpad/out/'
for l in open(O+'spawns.jsonl'):
    r=json.loads(l)
    if r['sprint'] in (325,326) and r['step'] in ('implementation','gate-validation[implementation]'):
        print(r['sprint'],r['start'][5:16],r['end'][11:16],r['role'],r['step'][-16:],'|',r['description'][:60],'|',round(r['usd'] or 0,2))
