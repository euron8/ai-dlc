import json
for l in open('spawns.jsonl'):
    d=json.loads(l)
    if d['sprint'] in (325,326) and 'deploy' in d['step']:
        print(d['unit'][:20],d['sess'],d['sprint'],d['step'],d['role'],d['model_ran'],d['description'][:70],d['start'][5:19],d['minutes'],d['calls'],d['usd'])
