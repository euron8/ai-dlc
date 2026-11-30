import json
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
for l in open(O+'spawns.jsonl'):
    x=json.loads(l)
    if x['sprint']==324 and '2026-11-23T20:30'<=x['start']<='2026-11-23T23:20':
        print(x['start'][11:19],x['end'][11:19],x['role'][:10],x['minutes'],x['usd'],x['description'][:40])
