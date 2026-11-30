import json, sys, collections, re
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
sp=int(sys.argv[1]); steps=sys.argv[2].split(',')
rows=[]
for l in open(O+'spawns.jsonl'):
    d=json.loads(l)
    if d.get('sprint')==sp and d.get('step') in steps and 'role' in d: rows.append(d)
rows.sort(key=lambda d:d['start'])
for d in rows:
    print(d['start'][5:19], d['end'][11:19], '%5.1f'%d['minutes'], '%6.2f'%d['usd'], d['role'][:14].ljust(14), d['model_ran'][:6], (d['description'] or '')[:60])
