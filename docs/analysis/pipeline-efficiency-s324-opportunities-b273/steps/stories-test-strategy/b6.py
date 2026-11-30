import json, re, collections
O='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/'
pat=re.compile(r'strateg|\bts p|5\.9|5-9|story p|stories|elicit|party|epic|\bpass [2-5]\b|p[2-5] (adv|shard|repair|cross)',re.I)
rows=[]
for l in open(O+'spawns.jsonl'):
    d=json.loads(l)
    if d.get('sprint')==324 and 'role' in d and d['step']!='stories-test-strategy' and pat.search(d.get('description') or '') and d['start']>='2026-11-24T20:00':
        rows.append(d)
rows.sort(key=lambda d:d['start'])
for d in rows:
    print(d['start'][5:19], d['end'][11:19], '%5.1f'%d['minutes'], '%6.2f'%d['usd'], d['step'][:22].ljust(22), d['role'][:10].ljust(10), (d['description'] or '')[:62])
print(len(rows), round(sum(d['usd'] for d in rows),1))
