import json, sys
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
a,b=sys.argv[1],sys.argv[2]
rows=[]
for l in open(O+'spawns.jsonl'):
    d=json.loads(l)
    if d.get('sprint')==324 and 'role' in d and a<=d['start']<=b: rows.append(d)
rows.sort(key=lambda d:d['start'])
for d in rows:
    print(d['start'][5:19], d['end'][11:19], '%5.1f'%d['minutes'], '%6.2f'%d['usd'], d['step'][:20].ljust(20), d['role'][:10].ljust(10), (d['description'] or '')[:62])
print(len(rows), round(sum(d['usd'] for d in rows),1))
