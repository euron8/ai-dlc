import json, sys
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
roles=sys.argv[1].split(',')
sp=int(sys.argv[2])
rows=[json.loads(l) for l in open(O+'spawns.jsonl')]
rows=[r for r in rows if r['sprint']==sp and r['role'] in roles and r['step'] in ('implementation','gate-validation[implementation]')]
rows.sort(key=lambda r:r['start'])
for r in rows:
    print(r['start'][5:16],r['end'][11:16],r['step'][:4],r['role'][:8],r['minutes'],r['usd'],(r['description'] or '')[:70])
